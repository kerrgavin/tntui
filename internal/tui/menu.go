package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// Menu draws a short list of fixed rows as a List draws its results (the
// home screen, T84): columns, the chosen row highlighted, and headings
// between groups of rows. The context owns the rows and the cursor.
type Menu struct {
	Columns []Column
	// Rows hold one cell per column. Headings[i], if set, is drawn as a
	// dim line before row i.
	Rows     [][]string
	Headings map[int]string
	Cursor   int
	// Filter is shown above the rows while set or typed (Filtering).
	Filter    string
	Filtering bool

	offset int // first line drawn
}

// View draws the menu in a w×h pane, scrolled to keep the cursor shown.
func (m *Menu) View(w, h int, focused bool) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	l := List{Columns: m.Columns}
	var top []string
	if m.Filtering || m.Filter != "" {
		f := "/" + m.Filter
		if m.Filtering {
			f += "█"
		}
		count := listCount.Render(" " + strconv.Itoa(len(m.Rows)))
		top = append(top, spread(listFilter.Render(f), count, w, lipgloss.NewStyle()))
	}
	if len(m.Rows) == 0 {
		return strings.Join(append(top, listCount.Render("no matches")), "\n")
	}
	cols, widths := l.layout(w)
	var lines []string
	at := 0 // the cursor's line
	for i, cells := range m.Rows {
		if hd := m.Headings[i]; hd != "" {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, listHead.Render(formatRow([]shownCol{{Column{}, 0}}, []int{w}, []string{hd}, w)))
		}
		picked := make([]string, len(cols))
		for j, c := range cols {
			if c.idx < len(cells) {
				picked[j] = cells[c.idx]
			}
		}
		row := formatRow(cols, widths, picked, w)
		if i == m.Cursor {
			at = len(lines)
			if focused {
				row = listSelected.Render(row)
			} else {
				row = listSelBlur.Render(row)
			}
		}
		lines = append(lines, row)
	}
	room := max(h-len(top), 1)
	if at < m.offset {
		m.offset = at
	}
	if at >= m.offset+room {
		m.offset = at - room + 1
	}
	m.offset = max(min(m.offset, len(lines)-room), 0)
	end := min(m.offset+room, len(lines))
	return strings.Join(append(top, lines[m.offset:end]...), "\n")
}
