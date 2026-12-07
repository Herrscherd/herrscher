package termpaint

import "strings"

type tableRow struct {
	cells []string
	span  bool
	spill bool
}

// Table lays painted cells out in columns two cells apart, with the Right columns aligned to the right.
type Table struct {
	Right map[int]bool
	rows  []tableRow
}

// Add appends a row of cells.
func (t *Table) Add(cells ...string) {
	t.rows = append(t.rows, tableRow{cells: cells})
}

// Spill appends a row of cells whose widths are left out of the columns.
func (t *Table) Spill(cells ...string) {
	t.rows = append(t.rows, tableRow{cells: cells, spill: true})
}

// Span appends a line written as it is, between the rows.
func (t *Table) Span(line string) {
	t.rows = append(t.rows, tableRow{cells: []string{line}, span: true})
}

// Width is the number of cells the columns of the table take, gaps included.
func (t *Table) Width() int {
	widths := t.widths()
	total := 0
	for _, width := range widths {
		total += width
	}
	return total + columnGap*max(len(widths)-1, 0)
}

// Lines renders the table, one string per row, without trailing spaces.
func (t *Table) Lines() []string {
	widths := t.widths()
	lines := make([]string, 0, len(t.rows))
	for _, row := range t.rows {
		if row.span {
			lines = append(lines, row.cells[0])
			continue
		}
		lines = append(lines, t.line(row.cells, widths))
	}
	return lines
}

func (t *Table) line(cells []string, widths []int) string {
	var line strings.Builder
	start := 0
	for column, cell := range cells {
		target := start
		if t.Right[column] {
			target += max(columnWidth(widths, column)-Width(cell), 0)
		}
		if column > 0 {
			target = max(target, Width(line.String())+columnGap)
		}
		line.WriteString(strings.Repeat(" ", max(target-Width(line.String()), 0)))
		line.WriteString(cell)
		start += columnWidth(widths, column) + columnGap
	}
	return strings.TrimRight(line.String(), " ")
}

func columnWidth(widths []int, column int) int {
	if column < len(widths) {
		return widths[column]
	}
	return 0
}

func (t *Table) widths() []int {
	var widths []int
	for _, row := range t.rows {
		if row.span {
			continue
		}
		for column, cell := range row.cells {
			if column == len(widths) {
				widths = append(widths, 0)
			}
			if !row.spill {
				widths[column] = max(widths[column], Width(cell))
			}
		}
	}
	return widths
}
