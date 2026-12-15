package shelltest

import (
	"strings"
	"unicode"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// editorFrame is a detached view of one settled terminal generation. It
// retains the cell and position facts needed to project a literal edit, not
// another live parser or a logical editor buffer.
type editorFrame struct {
	terminalGeometry

	generation uint64
	grid       terminalGrid
	alternate  bool
}

type editorPosition struct {
	row, column int
	pendingWrap bool
	alternate   bool
}

// editorInsertion retains the projected physical position and whether the
// following glyph must wrap over a non-input padding cell.
type editorInsertion struct {
	position    editorPosition
	widePadding bool
}

// observeFrame distinguishes a stale generation from a current but
// unavailable frame. Pending text is resolved only on the detached grid.
func (o *terminalOutput) observeFrame(generation uint64) (*editorFrame, bool) {
	frame, pending, current := o.snapshotFrame(generation)
	if frame == nil {
		return nil, current
	}
	if pending != "" {
		width, ok := frame.admitGrapheme(pending)
		if ok {
			frame.writeCluster(&frame.grid, pending, width)
		}
	}
	if !frame.available {
		return nil, true
	}
	return frame, true
}

// snapshotFrame owns the coherent live observation; grapheme projection is detached.
func (o *terminalOutput) snapshotFrame(generation uint64) (*editorFrame, string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation != generation {
		return nil, "", false
	}
	if o.repliesPending {
		return nil, "", false
	}
	if o.replyFailure != nil {
		return nil, "", true
	}
	if !o.available {
		return nil, "", true
	}
	if o.state != terminalGround {
		return nil, "", true
	}
	if len(o.pendingUTF8) != 0 {
		return nil, "", true
	}
	grid := *o.active()
	frame := &editorFrame{
		terminalGeometry: o.terminalGeometry,
		generation:       generation,
		grid:             grid,
		alternate:        o.alternateActive,
	}
	return frame, o.pendingGrapheme, true
}

func (f *editorFrame) position() editorPosition {
	result := editorPosition{
		row:         f.grid.row,
		column:      f.grid.column,
		pendingWrap: f.pendingWrap,
		alternate:   f.alternate,
	}
	return result
}

// editorCheckpoint relates a count of grapheme movements to a physical
// insertion boundary. A terminal column alone cannot establish this count.
type editorCheckpoint struct {
	steps     int
	insertion editorInsertion
}

// editorEdit retains only the checkpoints needed to verify the edit's extent,
// possible wide-wrap padding, and requested split. It owns no live state.
type editorEdit struct {
	text        *editorFrame
	checkpoints []editorCheckpoint
	split       editorCheckpoint
	redrawRow   int
	redrawStart int
}

// projectInput derives the visible edit and navigation checkpoints in one
// grapheme traversal. A split inside a cluster, ambiguous width, overwrite,
// or scroll that loses evidence makes the edit unprovable.
func (f *editorFrame) projectInput(text string, split int) (editorEdit, bool) {
	projection := *f
	var edit editorEdit
	position := f.position()
	insertion := editorInsertion{
		position: position,
	}
	point := editorCheckpoint{
		insertion: insertion,
	}
	var previous editorCheckpoint
	var previousSpace, afterPadding, boundary bool
	var consumed int

	iterator := graphemes.FromString(text)
	for iterator.Next() {
		cluster := iterator.Value()
		width, ok := graphemeWidth(cluster)
		if !ok {
			return editorEdit{}, false
		}
		if strings.ContainsFunc(cluster, unicode.IsControl) {
			return editorEdit{}, false
		}
		if !projection.canPlace(width) {
			return editorEdit{}, false
		}
		// A literal last-column space and an unused padding cell before a
		// wide glyph can produce identical visible frames. Verify the
		// navigation count after a glyph that wraps over padding or before a
		// wide glyph preceded by a literal last-column space.
		position := point.insertion.position
		var widePadding, spaceWrap bool
		if width == terminalDoubleCellWidth {
			if position.pendingWrap {
				spaceWrap = previousSpace
			} else {
				widePadding = position.column == terminalColumns-1
			}
		}
		point.insertion.widePadding = widePadding
		if point.steps == 0 || spaceWrap || afterPadding {
			edit.checkpoints = append(edit.checkpoints, point)
		}
		if consumed == split {
			edit.split = point
			boundary = true
		}
		previous = point
		owned := strings.Clone(cluster)
		projection.writeCluster(&projection.grid, owned, width)
		consumed += len(cluster)
		position = projection.position()
		insertion = editorInsertion{
			position: position,
		}
		point = editorCheckpoint{
			steps:     point.steps + 1,
			insertion: insertion,
		}
		previousSpace = cluster == " "
		afterPadding = widePadding
	}
	if consumed == split {
		edit.split = point
		boundary = true
	}
	if !boundary {
		return editorEdit{}, false
	}
	// The penultimate point distinguishes a shorter edit that saturates
	// early at the end. The final point establishes the exact expected end.
	if point.steps != 0 && edit.checkpoints[len(edit.checkpoints)-1].steps != previous.steps {
		edit.checkpoints = append(edit.checkpoints, previous)
	}
	edit.checkpoints = append(edit.checkpoints, point)
	edit.text = &projection
	edit.redrawRow = f.grid.row
	edit.redrawStart = f.rightDisplayStart(&projection)
	return edit, true
}

func (f *editorFrame) canPlace(width int) bool {
	row, column := f.grid.row, f.grid.column
	wrap := f.pendingWrap
	if !wrap {
		wrap = width == terminalDoubleCellWidth && column == terminalColumns-1
	}
	if wrap {
		if !f.autowrap {
			return false
		}
		if row >= f.scrollBottom {
			return false
		}
		row++
		column = 0
	}
	if !f.autowrap && column+width >= terminalColumns {
		return false
	}
	for index := column; index < column+width; index++ {
		if !f.grid.cells[row][index].blank() {
			return false
		}
	}
	return true
}

// insertionPoint identifies a deferred wrap with its realized next-row
// position only when the transition does not scroll away visible evidence.
// An ordinary cursor on the last cell is not a deferred wrap.
func (p editorPosition) insertionPoint(scrollBottom int) editorPosition {
	if !p.pendingWrap {
		return p
	}
	if p.column != terminalColumns-1 {
		return p
	}
	if p.row >= scrollBottom {
		return p
	}
	p.row++
	p.column = 0
	p.pendingWrap = false
	return p
}

func (i editorInsertion) matches(actual, projected *editorFrame) bool {
	got, want := actual.position(), i.position
	if got == want {
		return true
	}
	// Only the projected edit can authorize a wrap equivalence. An ordinary
	// next-row position (for example, after the startup prompt) cannot make
	// a deferred wrap on the preceding row an acceptable substitute.
	if !want.pendingWrap && !i.widePadding {
		return false
	}
	// The following glyph may leave the final cell unused. Only the
	// projection's literal suffix boundary can establish that padding;
	// an actual input space at the edge is not interchangeable with it.
	if i.widePadding {
		want.pendingWrap = true
	}
	observed := got.insertionPoint(actual.scrollBottom)
	expected := want.insertionPoint(projected.scrollBottom)
	return observed == expected
}

func (f *editorFrame) rightDisplayStart(text *editorFrame) int {
	row := f.grid.row
	if row != text.grid.row {
		return terminalColumns
	}
	if text.pendingWrap {
		return terminalColumns
	}
	if f.grid.cells[row][terminalColumns-1].blank() {
		return terminalColumns
	}
	for column := f.grid.column; column < terminalColumns; column++ {
		if !f.grid.cells[row][column].blank() {
			if column > text.grid.column {
				return column
			}
			break
		}
	}
	return terminalColumns
}
