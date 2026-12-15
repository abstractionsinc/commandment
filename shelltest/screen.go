package shelltest

import (
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

const (
	terminalRows                = 48
	terminalColumns             = 160
	terminalPendingLimit        = 4096
	terminalCellTextLimit       = 256
	terminalQueryResponseLimit  = 64
	terminalDiagnosticTailLimit = 4096
	terminalEscapeByte          = 0x1b
	terminalNullByte            = 0x00
	terminalBellByte            = 0x07
	terminalTabWidth            = 8
	terminalDoubleCellWidth     = 2
	privateModeAutowrap         = 7
	privateModeCursorBlink      = 12
	privateModeAlternate        = 47
	privateModeAlternateClear   = 1047
	privateModeAlternateCursor  = 1049
	privateModeCursorVisibility = 25
	privateModeMouseX10         = 1000
	privateModeMouseButton      = 1002
	privateModeMouseAny         = 1003
	privateModeFocus            = 1004
	privateModeMouseUTF8        = 1005
	privateModeMouseSGR         = 1006
	privateModeMouseURXVT       = 1015
	privateModeMeta8Bit         = 1034
	privateModeBracketedPaste   = 2004
	terminalStatusReport        = 5
	terminalCursorReport        = 6
	terminalGeometryReport      = 18
	terminalEraseAll            = 2
	terminalEraseScrollback     = 3
)

const (
	terminalCSIFinalStart     = 0x40
	terminalDeleteByte        = 0x7f
	terminalFileSeparator     = 0x1c
	terminalGroupSeparator    = 0x1d
	terminalRecordSeparator   = 0x1e
	terminalUnitSeparator     = 0x1f
	terminalSGRConceal        = 8
	terminalSGRForeground     = 38
	terminalSGRBackground     = 48
	terminalSGRUnderlineColor = 58
	terminalSGRIndexedColor   = 5
	terminalSGRTrueColor      = 2
)

type terminalParserState uint8

const (
	terminalGround terminalParserState = iota
	terminalEscape
	terminalEscapeIntermediate
	terminalCSI
	terminalOSC
	terminalStringControl
)

// terminalGeometry is the shared cell-writing geometry. A detached editor
// frame can use it without acquiring a stream, parser or reply transaction.
type terminalGeometry struct {
	nextGlyph    uint64
	available    bool
	autowrap     bool
	pendingWrap  bool
	scrollTop    int
	scrollBottom int
}

type terminalOutput struct {
	terminalGeometry

	boundary        terminalBoundary
	mu              sync.Mutex
	changed         chan struct{}
	generation      uint64
	primary         terminalGrid
	alternate       terminalGrid
	alternateActive bool
	state           terminalParserState
	pending         []byte
	pendingUTF8     []byte
	pendingGrapheme string
	controlDiscard  bool
	stringEscaped   bool
	tail            []byte
	tailTruncated   bool
	repliesPending  bool
	replyFailure    error
}

// consumeReadLocked publishes the parser result before the native reply
// transaction. The session owns proof admission and the actual reply writes.
func (o *terminalOutput) consumeReadLocked(data []byte) ([][]byte, error) {
	o.appendTail(data)
	replies := o.consumeStream(data)
	if o.replyFailure != nil {
		replies = nil
	}
	o.generation++
	if len(replies) != 0 {
		o.repliesPending = true
	}
	return replies, o.replyFailure
}

func (o *terminalOutput) notify() {
	select {
	case o.changed <- struct{}{}:
	default:
	}
}

func (o *terminalOutput) finishReplies() {
	o.mu.Lock()
	o.repliesPending = false
	// Completion is a new readiness event even when it produced no screen
	// bytes: a quiet interval must begin after the last required reply.
	o.generation++
	o.mu.Unlock()
	o.notify()
}

func (o *terminalOutput) consume(data []byte) [][]byte {
	var replies [][]byte
	for index := 0; index < len(data); {
		value := data[index]
		if o.state == terminalCSI || o.state == terminalEscapeIntermediate || o.state == terminalEscape {
			if value == 0x18 || value == 0x1a || value == terminalEscapeByte {
				o.markUnavailable()
				o.pending = o.pending[:0]
				o.controlDiscard = false
				o.state = terminalGround
				if value == terminalEscapeByte {
					o.state = terminalEscape
				}
				index++
				continue
			}
		}
		switch o.state {
		case terminalGround:
			if value == terminalEscapeByte {
				o.flushPrintableBoundary()
				o.state = terminalEscape
				index++
				continue
			}
			if value < 0x20 || value == 0x7f {
				o.flushPrintableBoundary()
				o.control(value)
				index++
				continue
			}
			start := index
			for index < len(data) && data[index] >= 0x20 && data[index] != 0x7f {
				index++
			}
			o.consumePrintable(data[start:index])
		case terminalEscape:
			switch value {
			case '[':
				o.state = terminalCSI
				o.pending = o.pending[:0]
			case ']':
				o.state = terminalOSC
				o.pending = o.pending[:0]
				o.stringEscaped = false
			case 'P', '^', '_', 'X':
				o.markUnavailable()
				o.state = terminalStringControl
				o.pending = o.pending[:0]
				o.stringEscaped = false
			case '(', ')', '*', '+':
				o.pending = append(o.pending[:0], value)
				o.state = terminalEscapeIntermediate
			case '7':
				grid := o.active()
				defaultGeometry := o.fullScreenGeometry()
				grid.saved = o.snapshotCursor(grid, defaultGeometry)
				if !grid.saved.defaultGeometry {
					o.markUnavailable()
				}
				o.state = terminalGround
			case '8':
				grid := o.active()
				if !grid.saved.defaultGeometry {
					o.markUnavailable()
				}
				o.pendingWrap = grid.saved.pendingWrap
				grid.row, grid.column = grid.saved.row, grid.saved.column
				o.clampCursor()
				o.state = terminalGround
			case 'D':
				grid := o.active()
				o.pendingWrap = false
				o.lineFeed(grid)
				o.state = terminalGround
			case 'E':
				grid := o.active()
				o.pendingWrap = false
				o.lineFeed(grid)
				grid.column = 0
				o.state = terminalGround
			case 'M':
				o.pendingWrap = false
				o.reverseIndex()
				o.state = terminalGround
			case 'c':
				o.reset()
				o.state = terminalGround
			case '=', '>':
				o.state = terminalGround
			default:
				o.markUnavailable()
				if value >= 0x20 && value <= 0x2f {
					o.pending = o.pending[:0]
					o.controlDiscard = true
					o.state = terminalEscapeIntermediate
				} else {
					o.state = terminalGround
				}
			}
			index++
		case terminalEscapeIntermediate:
			switch {
			case value >= 0x20 && value <= 0x2f:
				o.markUnavailable()
				o.controlDiscard = true
			case value >= 0x30 && value <= 0x7e:
				switch {
				case o.controlDiscard:
					// Presentation was already invalidated when discarding began.
				case len(o.pending) != 1:
					o.markUnavailable()
				case value != 'B':
					o.markUnavailable()
				}
				o.pending = o.pending[:0]
				o.controlDiscard = false
				o.state = terminalGround
			default:
				o.markUnavailable()
				o.controlDiscard = true
			}
			index++
		case terminalCSI:
			if value < 0x20 || value > 0x7e {
				o.markUnavailable()
				o.controlDiscard = true
				index++
				continue
			}
			if value >= terminalCSIFinalStart {
				if !o.controlDiscard {
					raw := string(o.pending)
					reply := o.csi(raw, value)
					if len(reply) != 0 {
						replies = append(replies, reply)
					}
				}
				o.pending = o.pending[:0]
				o.controlDiscard = false
				o.state = terminalGround
				index++
				continue
			}
			if o.controlDiscard {
				index++
				continue
			}
			if len(o.pending) >= terminalPendingLimit {
				o.markUnavailable()
				o.pending = o.pending[:0]
				o.controlDiscard = true
				index++
				continue
			}
			o.pending = append(o.pending, value)
			index++
		case terminalOSC, terminalStringControl:
			if value == 0x07 && o.state == terminalOSC {
				o.finishOSC()
				o.state = terminalGround
				o.pending = o.pending[:0]
				o.controlDiscard = false
				o.stringEscaped = false
				index++
				continue
			}
			if o.stringEscaped {
				if value == '\\' {
					if o.state == terminalOSC {
						o.finishOSC()
					}
					o.state = terminalGround
					o.pending = o.pending[:0]
					o.controlDiscard = false
					o.stringEscaped = false
					index++
					continue
				}
				o.stringEscaped = false
				o.markUnavailable()
				o.controlDiscard = true
			}
			if value == terminalEscapeByte {
				o.stringEscaped = true
				index++
				continue
			}
			if o.controlDiscard {
				index++
				continue
			}
			if len(o.pending) >= terminalPendingLimit {
				o.markUnavailable()
				o.pending = o.pending[:0]
				o.controlDiscard = true
			} else {
				o.pending = append(o.pending, value)
			}
			index++
		default:
			panic("shelltest: invalid terminal parser state")
		}
	}
	return replies
}

func (o *terminalOutput) control(value byte) {
	grid := o.active()
	switch value {
	case '\r':
		o.pendingWrap = false
		grid.column = 0
	case '\n', '\v', '\f':
		o.pendingWrap = false
		o.lineFeed(grid)
	case '\b':
		o.pendingWrap = false
		if grid.column > 0 {
			grid.column--
		}
	case '\t':
		if o.pendingWrap {
			// Xterm's default (non-curses) tab preserves the deferred wrap and
			// column; the next printable realizes the wrap.
			break
		}
		next := min(((grid.column/terminalTabWidth)+1)*terminalTabWidth, terminalColumns-1)
		grid.column = next
	case terminalNullByte, terminalBellByte, terminalDeleteByte, terminalFileSeparator, terminalGroupSeparator, terminalRecordSeparator, terminalUnitSeparator: // No retained cell or geometry effect.
	default:
		o.markUnavailable()
	}
}

func (o *terminalOutput) consumePrintable(data []byte) {
	if len(data) == 0 {
		return
	}
	combined := data
	if len(o.pendingUTF8) != 0 {
		combined = make([]byte, 0, len(o.pendingUTF8)+len(data))
		combined = append(combined, o.pendingUTF8...)
		combined = append(combined, data...)
		o.pendingUTF8 = o.pendingUTF8[:0]
	}

	var decoded strings.Builder
	decoded.Grow(len(combined))
	for len(combined) != 0 {
		if !utf8.FullRune(combined) {
			o.pendingUTF8 = append(o.pendingUTF8[:0], combined...)
			break
		}
		r, size := utf8.DecodeRune(combined)
		if r == utf8.RuneError && size == 1 {
			o.markUnavailable()
			combined = combined[1:]
			continue
		}
		if r >= 0x80 && r <= 0x9f {
			o.markUnavailable()
		} else {
			decoded.Write(combined[:size])
		}
		combined = combined[size:]
	}
	if decoded.Len() == 0 {
		return
	}

	decodedText := decoded.String()
	text := o.pendingGrapheme + decodedText
	o.pendingGrapheme = ""
	iterator := graphemes.FromString(text)
	grid := o.active()
	var last string
	for iterator.Next() {
		cluster := iterator.Value()
		if last != "" {
			width, ok := o.admitGrapheme(last)
			if ok {
				owned := strings.Clone(last)
				o.writeCluster(grid, owned, width)
			}
		}
		last = cluster
	}
	if last == "" {
		return
	}
	if len(last) > terminalCellTextLimit {
		o.markUnavailable()
		return
	}
	o.pendingGrapheme = strings.Clone(last)
}

func (o *terminalOutput) flushPrintableBoundary() {
	if len(o.pendingUTF8) != 0 {
		o.markUnavailable()
		o.pendingUTF8 = o.pendingUTF8[:0]
	}
	if o.pendingGrapheme == "" {
		return
	}
	cluster := o.pendingGrapheme
	o.pendingGrapheme = ""
	width, ok := o.admitGrapheme(cluster)
	if ok {
		grid := o.active()
		o.writeCluster(grid, cluster, width)
	}
}

// admitGrapheme establishes the width or invalidates the current geometry.
func (g *terminalGeometry) admitGrapheme(cluster string) (int, bool) {
	if !g.available {
		return 0, false
	}
	width, ok := graphemeWidth(cluster)
	if !ok {
		g.markUnavailable()
	}
	return width, ok
}

// A single grapheme is not necessarily a single terminal glyph. Without a
// selected terminal shaping contract, only single-code-point widths in the
// unambiguous positive cell domain establish presentation.
func graphemeWidth(cluster string) (int, bool) {
	r, size := utf8.DecodeRuneInString(cluster)
	if size == 0 || size != len(cluster) {
		return 0, false
	}
	return glyphWidth(r)
}

func glyphWidth(r rune) (int, bool) {
	if runewidth.IsAmbiguousWidth(r) {
		return 0, false
	}
	var condition runewidth.Condition
	width := condition.RuneWidth(r)
	return width, width > 0 && width <= terminalDoubleCellWidth
}

// writeCluster retains owned glyph text. Borrowed text is detached after admission.
func (g *terminalGeometry) writeCluster(grid *terminalGrid, cluster string, width int) {
	if g.pendingWrap {
		g.pendingWrap = false
		if g.autowrap {
			g.lineFeed(grid)
			grid.column = 0
		}
	}
	if width == terminalDoubleCellWidth && grid.column == terminalColumns-1 {
		if !g.autowrap {
			g.markUnavailable()
			return
		}

		g.lineFeed(grid)
		grid.column = 0
	}
	cell := terminalCell{
		text: cluster,
	}
	if width == terminalDoubleCellWidth {
		g.nextGlyph++
		glyph := g.nextGlyph
		cell.glyph = glyph
		grid.cells[grid.row][grid.column+1] = terminalCell{
			continuation: true,
			glyph:        glyph,
		}
	}
	grid.cells[grid.row][grid.column] = cell
	grid.repairRow(grid.row)
	if grid.column+width >= terminalColumns {
		grid.column = terminalColumns - 1
		g.pendingWrap = g.autowrap
		return
	}
	grid.column += width
}

func (o *terminalOutput) finishOSC() {
	if o.controlDiscard {
		return
	}
	text := string(o.pending)
	if text == o.boundary.marker {
		return
	}
	code, payload, ok := strings.Cut(text, ";")
	if !ok {
		switch code {
		case "104", "110", "111", "112":
			return
		}
		o.markUnavailable()
		return
	}
	switch code {
	case "0", "1", "2", "7", "8", "133", "633":
	case "4", "10", "11", "12", "104", "110", "111", "112":
		for field := range strings.SplitSeq(payload, ";") {
			if field == "?" {
				o.replyFailedLocked(errUnsupportedColorQuery)
				return
			}
		}
	default:
		o.markUnavailable()
	}
}

func (o *terminalOutput) fullScreenGeometry() bool {
	return o.autowrap && o.scrollTop == 0 && o.scrollBottom == terminalRows-1
}

func (o *terminalOutput) active() *terminalGrid {
	if o.alternateActive {
		return &o.alternate
	}
	return &o.primary
}

// Margin-relative cursor motion stops at the relevant margin only when
// moving toward it. VPR is separately screen-relative.
func (o *terminalOutput) moveRowUp(row, count int) int {
	var limit int
	if row >= o.scrollTop {
		limit = o.scrollTop
	}
	offset := subtractWithin(row-limit, count)
	return limit + offset
}

func (o *terminalOutput) moveRowDown(row, count int) int {
	limit := terminalRows - 1
	if row <= o.scrollBottom {
		limit = o.scrollBottom
	}
	return addWithin(row, count, limit)
}

func (o *terminalOutput) snapshotCursor(grid *terminalGrid, defaultGeometry bool) savedCursor {
	cursor := savedCursor{
		row:             grid.row,
		column:          grid.column,
		pendingWrap:     o.pendingWrap,
		defaultGeometry: defaultGeometry,
	}
	return cursor
}

// Geometry changes invalidate both retained cursor proofs, regardless of
// which screen is currently active.
func (o *terminalOutput) invalidateSavedGeometry() {
	o.primary.saved.defaultGeometry = false
	o.alternate.saved.defaultGeometry = false
}

func (o *terminalOutput) setAlternate(mode int, active bool) {
	cursorMode := mode == privateModeAlternateCursor
	if !cursorMode && active == o.alternateActive {
		return
	}
	defaultGeometry := o.fullScreenGeometry() && !o.pendingWrap
	if !defaultGeometry {
		o.markUnavailable()
	}
	grid := o.active()
	row, column := grid.row, grid.column
	switch mode {
	case privateModeAlternateCursor:
		// Mode 1049 combines the buffer operation with DECSC/DECRC. The saved
		// cursor remains an independent effect even if an intervening 47 or
		// 1047 mode already returned to the primary buffer.
		if active {
			o.primary.saved = o.snapshotCursor(grid, defaultGeometry)
			// 1049 clears the alternate buffer, even on repeated entry.
			o.alternate = terminalGrid{}
		} else {
			if !o.primary.saved.defaultGeometry {
				o.markUnavailable()
			}
			row, column = o.primary.saved.row, o.primary.saved.column
			o.pendingWrap = o.primary.saved.pendingWrap
		}
	case privateModeAlternateClear:
		if !active && o.alternateActive {
			// 1047 clears the alternate buffer only when leaving it.
			o.alternate = terminalGrid{}
		}
	}
	o.alternateActive = active
	if !cursorMode || active {
		o.pendingWrap = false
	}
	grid = o.active()
	grid.row, grid.column = row, column
	o.scrollTop = 0
	o.scrollBottom = terminalRows - 1
}

func (o *terminalOutput) reset() {
	o.primary = terminalGrid{}
	o.alternate = terminalGrid{}
	o.alternateActive = false
	o.autowrap = true
	o.pendingWrap = false
	o.scrollTop = 0
	o.scrollBottom = terminalRows - 1
	o.pending = o.pending[:0]
	o.pendingUTF8 = o.pendingUTF8[:0]
	o.pendingGrapheme = ""
	o.controlDiscard = false
}

func (g *terminalGeometry) lineFeed(grid *terminalGrid) {
	if grid.row == g.scrollBottom {
		g.scrollUp(grid, 1)
		return
	}
	if grid.row < terminalRows-1 {
		grid.row++
	}
}

func (o *terminalOutput) reverseIndex() {
	grid := o.active()
	if grid.row == o.scrollTop {
		o.scrollDown(grid, 1)
		return
	}
	if grid.row > 0 {
		grid.row--
	}
}

func (g *terminalGeometry) scrollUp(grid *terminalGrid, count int) {
	grid.shiftUp(g.scrollTop, g.scrollBottom, count)
}

func (g *terminalGeometry) scrollDown(grid *terminalGrid, count int) {
	grid.shiftDown(g.scrollTop, g.scrollBottom, count)
}

func (o *terminalOutput) eraseDisplay(mode int) {
	grid := o.active()
	switch mode {
	case 0:
		grid.eraseLine(0)
		clear(grid.cells[grid.row+1:])
	case 1:
		grid.eraseLine(1)
		clear(grid.cells[:grid.row])
	case terminalEraseAll:
		clear(grid.cells[:])
	case terminalEraseScrollback:
		// No scrollback is retained, so erasing it leaves the visible grid
		// untouched. Clearing the grid here would fabricate an empty screen.
	default:
		o.markUnavailable()
	}
}

// addWithin advances value by delta and clamps to limit without letting a
// maximum-integer CSI parameter overflow the addition.
func addWithin(value, delta, limit int) int {
	if delta >= limit-value {
		return limit
	}
	return value + delta
}

// subtractWithin retreats value by delta and clamps to zero without letting a
// maximum-integer CSI parameter overflow the subtraction.
func subtractWithin(value, delta int) int {
	if delta >= value {
		return 0
	}
	return value - delta
}

// zeroBasedWithin converts a one-based CSI position to a zero-based index and
// clamps it to limit.
func zeroBasedWithin(value, limit int) int {
	if value <= 1 {
		return 0
	}
	return min(value-1, limit)
}

func (o *terminalOutput) insertLines(count int) {
	grid := o.active()
	if grid.row < o.scrollTop || grid.row > o.scrollBottom {
		return
	}
	grid.column = 0
	o.pendingWrap = false
	grid.shiftDown(grid.row, o.scrollBottom, count)
}

func (o *terminalOutput) deleteLines(count int) {
	grid := o.active()
	if grid.row < o.scrollTop || grid.row > o.scrollBottom {
		return
	}
	grid.column = 0
	o.pendingWrap = false
	grid.shiftUp(grid.row, o.scrollBottom, count)
}

func (o *terminalOutput) clampCursor() {
	grid := o.active()
	grid.row = min(max(grid.row, 0), terminalRows-1)
	grid.column = min(max(grid.column, 0), terminalColumns-1)
}

// lines requires output.mu. The caller establishes the observation point.
func (o *terminalOutput) lines() []string {
	if o.replyFailure != nil {
		return nil
	}
	if !o.available {
		return nil
	}
	grid := o.active()
	return grid.lines()
}

func (o *terminalOutput) currentGeneration() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.generation
}

func (o *terminalOutput) quietState() (uint64, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.generation, !o.repliesPending
}

func (o *terminalOutput) failure() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.replyFailure
}

func (o *terminalOutput) diagnosticTail() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.diagnosticTailLocked()
}

func (o *terminalOutput) diagnosticTailLocked() string {
	if !o.tailTruncated {
		return string(o.tail)
	}
	const marker = truncationMarker + "\n"
	const limit = terminalDiagnosticTailLimit - len(marker)
	start := max(0, len(o.tail)-limit)
	result := marker + string(o.tail[start:])
	return result
}

func (o *terminalOutput) appendTail(data []byte) {
	if len(data) >= terminalDiagnosticTailLimit {
		o.tailTruncated = o.tailTruncated || len(o.tail) != 0 || len(data) > terminalDiagnosticTailLimit
		o.tail = append(o.tail[:0], data[len(data)-terminalDiagnosticTailLimit:]...)
		return
	}
	if len(o.tail)+len(data) > terminalDiagnosticTailLimit {
		o.tailTruncated = true
		drop := len(o.tail) + len(data) - terminalDiagnosticTailLimit
		copy(o.tail, o.tail[drop:])
		o.tail = o.tail[:len(o.tail)-drop]
	}
	o.tail = append(o.tail, data...)
}

func (g *terminalGeometry) markUnavailable() {
	g.available = false
}

func (o *terminalOutput) replyFailed(err error) {
	o.mu.Lock()
	o.replyFailedLocked(err)
	o.mu.Unlock()
	o.notify()
}

func (o *terminalOutput) replyFailedLocked(err error) {
	if o.replyFailure == nil {
		o.replyFailure = err
	}
}

var errUnsupportedColorQuery = errors.New("shelltest: unsupported terminal color query")
