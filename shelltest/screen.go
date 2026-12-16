package shelltest

import (
	"errors"
	"fmt"
	"strconv"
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

func (o *terminalOutput) csi(raw string, final byte) []byte {
	if final == 'm' {
		switch raw {
		case ">4", ">4;0", ">4;1", ">4;2":
			return nil
		}
	}

	if final == 'u' && isKeyboardProtocolCSI(raw) {
		return nil
	}
	if final == 'q' {
		parameters, found := strings.CutSuffix(raw, " ")
		if found {
			params, ok := parseCSIParameters(parameters)
			if ok && len(params) <= 1 {
				return nil
			}
		}
	}

	var private byte
	if raw != "" && (raw[0] == '?' || raw[0] == '>' || raw[0] == '!') {
		private = raw[0]
		raw = raw[1:]
	}
	query := final == 'n' || final == 't' || final == 'c'
	params, ok := parseCSIParameters(raw)
	if !ok {
		if query {
			o.replyFailedLocked(errUnsupportedQuerySyntax)
		} else {
			o.markUnavailable()
		}
		return nil
	}
	if private != 0 && !query {
		if private != '?' {
			o.markUnavailable()
			return nil
		}
		if final != 'h' && final != 'l' {
			o.markUnavailable()
			return nil
		}
	}
	var minimum int
	limit := 1
	switch final {
	case 'H', 'f', 'r':
		limit = 2
	case 's', 'u':
		limit = 0
	case 'm':
		limit = len(params)
	case 'h', 'l':
		minimum = 1
		limit = len(params)
	}
	if len(params) < minimum || len(params) > limit {
		if query {
			o.replyFailedLocked(errUnsupportedQueryParameters)
		} else {
			o.markUnavailable()
		}
		return nil
	}
	value := func(index, fallback int) int {
		if index >= len(params) || params[index] == 0 {
			return fallback
		}
		return params[index]
	}
	grid := o.active()
	switch final {
	case 'A':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = o.moveRowUp(grid.row, amount)
	case 'B':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = o.moveRowDown(grid.row, amount)
	case 'e':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = addWithin(grid.row, amount, terminalRows-1)
	case 'C', 'a':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.column = addWithin(grid.column, amount, terminalColumns-1)
	case 'D':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.column = subtractWithin(grid.column, amount)
	case 'E':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = o.moveRowDown(grid.row, amount)
		grid.column = 0
	case 'F':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = o.moveRowUp(grid.row, amount)
		grid.column = 0
	case 'G', '`':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.column = zeroBasedWithin(amount, terminalColumns-1)
	case 'd':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = zeroBasedWithin(amount, terminalRows-1)
	case 'H', 'f':
		o.pendingWrap = false
		amount := value(0, 1)
		grid.row = zeroBasedWithin(amount, terminalRows-1)
		column := value(1, 1)
		grid.column = zeroBasedWithin(column, terminalColumns-1)
	case 'J':
		mode := value(0, 0)
		// Xterm resets deferred autowrap only through ED2 (ClearScreen).
		// ED0/ED1 erase cells but preserve the pending wrap; ED3 is a no-op on
		// the visible grid. Match that concrete reference rather than mixing
		// terminal behaviors.
		if mode == terminalEraseAll {
			o.pendingWrap = false
		}
		o.eraseDisplay(mode)
	case 'K':
		// EL0/EL1/EL2 erase cells but leave deferred autowrap pending.
		mode := value(0, 0)
		if mode != 0 && mode != 1 && mode != terminalEraseAll {
			o.markUnavailable()
			break
		}
		grid.eraseLine(mode)
	case 'm':
		for i := 0; i < len(params); i++ {
			switch params[i] {
			case terminalSGRConceal:
				o.markUnavailable()
			case terminalSGRForeground, terminalSGRBackground, terminalSGRUnderlineColor:
				if i+1 >= len(params) {
					o.markUnavailable()
					break
				}
				switch params[i+1] {
				case terminalSGRIndexedColor:
					i += 2
				case terminalSGRTrueColor:
					i += 4
				default:
					o.markUnavailable()
				}
				if i >= len(params) {
					o.markUnavailable()
				}
			}
		}
	case 'q': // LED/cursor style.

	case 'r':
		top := value(0, 1) - 1
		bottom := value(1, terminalRows) - 1
		if top < 0 {
			o.markUnavailable()
			break
		}
		if bottom >= terminalRows {
			o.markUnavailable()
			break
		}
		if top >= bottom {
			o.markUnavailable()
			break
		}
		o.invalidateSavedGeometry()
		o.scrollTop = top
		o.scrollBottom = bottom
		o.pendingWrap = false
		grid.row = 0
		grid.column = 0
	case 's':
		defaultGeometry := o.fullScreenGeometry()
		grid.saved = o.snapshotCursor(grid, defaultGeometry)
	case 'u':
		o.pendingWrap = grid.saved.pendingWrap
		grid.row, grid.column = grid.saved.row, grid.saved.column
		o.clampCursor()
	case '@':
		o.pendingWrap = false
		count := value(0, 1)
		grid.insertCharacters(count)
	case 'P':
		o.pendingWrap = false
		count := value(0, 1)
		grid.deleteCharacters(count)
	case 'X':
		o.pendingWrap = false
		count := value(0, 1)
		grid.eraseCharacters(count)
	case 'L':
		count := value(0, 1)
		o.insertLines(count)
	case 'M':
		count := value(0, 1)
		o.deleteLines(count)
	case 'S':
		count := value(0, 1)
		o.scrollUp(grid, count)
	case 'T':
		count := value(0, 1)
		o.scrollDown(grid, count)
	case 'h', 'l':
		if private != '?' {
			o.markUnavailable()
			break
		}
		set := final == 'h'
		for _, mode := range params {
			switch mode {
			case 1:
				continue
			case privateModeAutowrap:
				if o.autowrap != set {
					o.invalidateSavedGeometry()
				}
				o.autowrap = set

			case privateModeAlternate, privateModeAlternateClear, privateModeAlternateCursor:
				o.setAlternate(mode, set)
			case privateModeCursorBlink, privateModeCursorVisibility, privateModeBracketedPaste, privateModeMouseX10, privateModeMouseButton, privateModeMouseAny, privateModeFocus, privateModeMouseUTF8, privateModeMouseSGR, privateModeMouseURXVT, privateModeMeta8Bit:
				// Cursor, paste, focus, mouse, and keyboard-input modes do not change retained screen text.
			default:
				o.markUnavailable()
			}
		}
	case 'n':
		if private != 0 {
			o.replyFailedLocked(errUnsupportedPrivateStatusQuery)
			break
		}
		switch value(0, 0) {
		case terminalStatusReport:
			return []byte("\x1b[0n")
		case terminalCursorReport:
			if !o.available {
				o.replyFailedLocked(errCursorUnavailable)
				break
			}
			reply := fmt.Appendf(nil, "\x1b[%d;%dR", grid.row+1, grid.column+1)
			return reply
		default:
			o.replyFailedLocked(errUnsupportedStatusQuery)
		}
	case 't':
		if private != 0 {
			o.replyFailedLocked(errUnsupportedGeometryQuery)
			break
		}
		if value(0, 0) != terminalGeometryReport {
			o.replyFailedLocked(errUnsupportedGeometryQuery)
			break
		}
		reply := fmt.Appendf(nil, "\x1b[8;%d;%dt", terminalRows, terminalColumns)
		return reply
	case 'c':
		o.replyFailedLocked(errUnsupportedAttributesQuery)
	default:
		o.markUnavailable()
	}
	return nil
}

func isKeyboardProtocolCSI(raw string) bool {
	if raw == "" {
		return false
	}
	if !strings.ContainsRune("?=><", rune(raw[0])) {
		return false
	}
	_, ok := parseCSIParameters(raw[1:])
	return ok
}

func parseCSIParameters(raw string) ([]int, bool) {
	if raw == "" {
		return nil, true
	}
	count := strings.Count(raw, ";") + 1
	values := make([]int, count)
	var index int
	for part := range strings.SplitSeq(raw, ";") {
		if part != "" {
			for _, r := range part {
				if r < '0' || r > '9' {
					return nil, false
				}
			}
			value, err := strconv.Atoi(part)
			if err != nil {
				return nil, false
			}
			values[index] = value
		}
		index++
	}
	return values, true
}

var (
	errUnsupportedQuerySyntax        = errors.New("shelltest: unsupported terminal query syntax")
	errUnsupportedQueryParameters    = errors.New("shelltest: unsupported terminal query parameters")
	errUnsupportedPrivateStatusQuery = errors.New("shelltest: unsupported private terminal status query")
	errCursorUnavailable             = errors.New("shelltest: terminal cursor position is unavailable")
	errUnsupportedStatusQuery        = errors.New("shelltest: unsupported terminal status query")
	errUnsupportedGeometryQuery      = errors.New("shelltest: unsupported terminal geometry query")
	errUnsupportedAttributesQuery    = errors.New("shelltest: unsupported terminal device-attributes query")
)

type terminalCell struct {
	text         string
	continuation bool
	// glyph identifies the two cells owned by one wide glyph. Both the leading
	// cell and its continuation carry the same non-zero identifier, so a split,
	// shifted, or overwritten half can never pair with an unrelated half. Zero
	// means the cell is not part of a wide glyph.
	glyph uint64
}

func (c terminalCell) blank() bool {
	return !c.continuation && (c.text == "" || c.text == " ")
}

type savedCursor struct {
	row             int
	column          int
	pendingWrap     bool
	defaultGeometry bool
}

type terminalGrid struct {
	cells  [terminalRows][terminalColumns]terminalCell
	row    int
	column int
	saved  savedCursor
}

func (g *terminalGrid) insertCharacters(count int) {
	count = min(max(count, 0), terminalColumns-g.column)
	if count == 0 {
		return
	}
	row := g.row
	start := g.column
	end := start + count
	copy(g.cells[row][end:], g.cells[row][start:terminalColumns-count])
	clear(g.cells[row][start:end])

	g.repairRow(row)
}

func (g *terminalGrid) deleteCharacters(count int) {
	count = min(max(count, 0), terminalColumns-g.column)
	if count == 0 {
		return
	}
	row := g.row
	start := g.column
	copy(g.cells[row][start:], g.cells[row][start+count:])
	clear(g.cells[row][terminalColumns-count:])

	g.repairRow(row)
}

func (g *terminalGrid) eraseCharacters(count int) {
	count = min(max(count, 0), terminalColumns-g.column)
	if count == 0 {
		return
	}
	clear(g.cells[g.row][g.column : g.column+count])

	g.repairRow(g.row)
}

// cellConsistent checks the exact two-cell identity of a wide glyph.
// An ordinary cell has no glyph identity and needs no partner.
func (g *terminalGrid) cellConsistent(row, column int) bool {
	cells := &g.cells[row]
	cell := cells[column]
	if cell.continuation {
		if column == 0 {
			return false
		}
		if cell.glyph == 0 {
			return false
		}
		previous := cells[column-1]
		return !previous.continuation && previous.glyph == cell.glyph
	}
	if cell.glyph == 0 {
		return true
	}
	if column+1 == terminalColumns {
		return false
	}
	next := cells[column+1]
	return next.continuation && next.glyph == cell.glyph
}

// repairRow removes half of any wide glyph that an edit separated from its
// partner. A retained half would otherwise render a plausible but false screen.
func (g *terminalGrid) repairRow(row int) {
	for column := range terminalColumns {
		if !g.cellConsistent(row, column) {
			g.cells[row][column] = terminalCell{}
		}
	}
}

func (g *terminalGrid) rowConsistent(row int) bool {
	for column := range terminalColumns {
		if !g.cellConsistent(row, column) {
			return false
		}
	}
	return true
}

// Visibility requires a consistent entire grid, even after finding text.
func (g *terminalGrid) visible() (bool, bool) {
	for row := range terminalRows {
		if !g.rowConsistent(row) {
			return false, false
		}
	}
	for row := range terminalRows {
		for _, cell := range g.cells[row] {
			if cell.continuation {
				continue
			}
			if strings.TrimSpace(cell.text) != "" {
				return true, true
			}
		}
	}
	return false, true
}

func (g *terminalGrid) shiftUp(top, bottom, count int) {
	height := bottom - top + 1
	count = max(count, 0)
	count = min(count, height)
	if count == 0 {
		return
	}
	end := bottom + 1
	copy(g.cells[top:end-count], g.cells[top+count:end])
	clear(g.cells[end-count : end])
}

func (g *terminalGrid) shiftDown(top, bottom, count int) {
	height := bottom - top + 1
	count = max(count, 0)
	count = min(count, height)
	if count == 0 {
		return
	}
	end := bottom + 1
	copy(g.cells[top+count:end], g.cells[top:end-count])
	clear(g.cells[top : top+count])
}

func (g *terminalGrid) lines() []string {
	lines := make([]string, terminalRows)
	for row := range terminalRows {
		if !g.rowConsistent(row) {
			// Never publish a screen assembled from a broken wide glyph.
			return nil
		}
		rendered := g.line(row)
		lines[row] = strings.TrimRight(rendered, " ")
	}
	end := len(lines)
	for end > 0 && lines[end-1] == "" {
		end--
	}
	clear(lines[end:])
	return lines[:end]
}

// line renders one row with spaces for blank cells and without trimming.
func (g *terminalGrid) line(row int) string {
	var builder strings.Builder
	builder.Grow(terminalColumns)
	for column := range terminalColumns {
		if g.cells[row][column].continuation {
			continue
		}
		if g.cells[row][column].text == "" {
			builder.WriteByte(' ')
		} else {
			builder.WriteString(g.cells[row][column].text)
		}
	}
	return builder.String()
}

// The control owner admits erase modes before calling this grid operation.
func (g *terminalGrid) eraseLine(mode int) {
	start, end := g.column, terminalColumns
	switch mode {
	case 0:
	case 1:
		start, end = 0, min(g.column+1, terminalColumns)
	case terminalEraseAll:
		start = 0
	}
	clear(g.cells[g.row][start:end])
	g.repairRow(g.row)
}

type terminalBoundary struct {
	completionBoundary

	frame        string
	armed        bool
	startedArmed bool
	matched      int
	seen         bool
	premature    bool
	lines        []string
}

// observeBoundary runs under output.mu at the exact complete marker position.
func (o *terminalOutput) observeBoundary() {
	if !o.boundary.armed {
		o.boundary.premature = true
		return
	}
	if !o.boundary.startedArmed {
		o.boundary.premature = true
		return
	}
	if o.boundary.seen {
		return
	}
	o.boundary.seen = true
	if o.state == terminalGround {
		o.boundary.lines = o.lines()
	}
}

// consumeStream locates the controller delimiter in the ordered byte stream,
// independently of the presentation parser's ability to recognize a control
// sequence. Parse through each delimiter before taking its detached snapshot.
// The parser treats the complete private OSC as presentation-neutral; an
// unfinished or contradictory surrounding control leaves presentation unavailable.
func (o *terminalOutput) consumeStream(data []byte) [][]byte {
	frame := o.boundary.frame
	var replies [][]byte
	var start int
	for index, value := range data {
		// ESC occurs only at the start of the private delimiter. It is also
		// the only possible overlapping prefix after a mismatch.
		if value == terminalEscapeByte {
			o.boundary.matched = 1
			o.boundary.startedArmed = o.boundary.armed
			continue
		}
		if o.boundary.matched == 0 {
			continue
		}
		if value != frame[o.boundary.matched] {
			o.boundary.matched = 0
			continue
		}
		o.boundary.matched++
		if o.boundary.matched != len(frame) {
			continue
		}
		parsed := o.consume(data[start : index+1])
		replies = append(replies, parsed...)
		start = index + 1
		o.observeBoundary()
		o.boundary.matched = 0
	}
	parsed := o.consume(data[start:])
	replies = append(replies, parsed...)
	return replies
}
