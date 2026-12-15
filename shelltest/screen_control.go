package shelltest

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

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
