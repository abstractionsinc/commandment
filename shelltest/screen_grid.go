package shelltest

import "strings"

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
