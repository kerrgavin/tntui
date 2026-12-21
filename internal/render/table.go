package render

import (
	"strings"

	"tntui/internal/entries"
)

const colGap = 2 // spaces between table columns

type align uint8

const (
	alignLeft align = iota
	alignCenter
	alignRight
)

func colAlign(style string) align {
	switch {
	case strings.Contains(style, "text-center"):
		return alignCenter
	case strings.Contains(style, "text-right"):
		return alignRight
	}
	return alignLeft
}

// table lays out a table: caption, labels, a rule, rows, footnotes. Column
// widths start at each column's natural width; when the table is too wide,
// every column gets at least its longest word and the rest of the space
// goes to the columns that want it most, in proportion. Cells wrap.
func (r *Renderer) table(t entries.Table, depth, width int) []Line {
	ncol := len(t.ColLabels)
	for _, row := range t.Rows {
		ncol = max(ncol, len(row))
	}
	var out []Line
	if t.Caption != "" {
		out = append(out, r.Paragraph(t.Caption, Caption, width)...)
	}
	if ncol == 0 {
		return out
	}
	aligns := make([]align, ncol)
	for i := range aligns {
		if i < len(t.ColStyles) {
			aligns[i] = colAlign(t.ColStyles[i])
		}
	}

	// cell renders cell c of a row (labels are row -1) at width w.
	cell := func(row, c, w int) []Line {
		if row < 0 {
			if c < len(t.ColLabels) {
				return r.Paragraph(t.ColLabels[c], TableHead, w)
			}
			return nil
		}
		cells := t.Rows[row]
		if c >= len(cells) {
			return nil
		}
		switch n := cells[c].(type) {
		case entries.Text, entries.RollCell, entries.Dice, entries.Bonus, entries.RefEntry, entries.Link:
			return Wrap(r.inlineNode(n), w)
		default:
			return r.block(n, depth+1, w, true)
		}
	}
	first := 0
	if len(t.ColLabels) == 0 {
		first = 0
	} else {
		first = -1
	}

	// Natural and minimum widths.
	const huge = 1 << 20
	nat := make([]int, ncol)
	minw := make([]int, ncol)
	for row := first; row < len(t.Rows); row++ {
		for c := 0; c < ncol; c++ {
			for _, l := range cell(row, c, huge) {
				nat[c] = max(nat[c], l.Width)
				for _, w := range splitWords(l.Segs) {
					minw[c] = max(minw[c], w.width)
				}
			}
		}
	}
	widths := allocate(nat, minw, width-colGap*(ncol-1))

	addRow := func(row int) {
		cols := make([][]Line, ncol)
		height := 0
		for c := 0; c < ncol; c++ {
			cols[c] = cell(row, c, widths[c])
			height = max(height, len(cols[c]))
		}
		for i := 0; i < height; i++ {
			var l Line
			for c := 0; c < ncol; c++ {
				if c > 0 {
					l.Pad(l.Width + colGap)
				}
				start := l.Width
				if i < len(cols[c]) {
					cl := cols[c][i]
					switch aligns[c] {
					case alignCenter:
						l.Pad(start + (widths[c]-cl.Width)/2)
					case alignRight:
						l.Pad(start + widths[c] - cl.Width)
					}
					l.Append(cl)
				}
				if c < ncol-1 {
					l.Pad(start + widths[c])
				}
			}
			out = append(out, l)
		}
	}
	if first < 0 {
		addRow(-1)
		var rule Line
		for c := 0; c < ncol; c++ {
			if c > 0 {
				rule.AddText(strings.Repeat(" ", colGap), 0)
			}
			rule.AddText(strings.Repeat("─", max(widths[c], 1)), Border)
		}
		out = append(out, rule)
	}
	for row := range t.Rows {
		addRow(row)
	}
	if len(t.Footnotes) > 0 {
		out = append(out, r.blocks(t.Footnotes, depth+1, width, true)...)
	}
	return out
}

// allocate chooses column widths summing to at most avail (or to the
// columns' count when even that does not fit).
func allocate(nat, minw []int, avail int) []int {
	n := len(nat)
	w := make([]int, n)
	sumNat, sumMin := 0, 0
	for i := range nat {
		nat[i] = max(nat[i], 1)
		minw[i] = min(max(minw[i], 1), nat[i])
		sumNat += nat[i]
		sumMin += minw[i]
	}
	avail = max(avail, n)
	switch {
	case sumNat <= avail:
		copy(w, nat)
	case sumMin <= avail:
		copy(w, minw)
		extra := avail - sumMin
		want := sumNat - sumMin
		given := 0
		for i := range w {
			add := extra * (nat[i] - minw[i]) / want
			w[i] += add
			given += add
		}
		// Hand out the rounding remainder to columns still short.
		for i := 0; given < extra; i = (i + 1) % n {
			if w[i] < nat[i] {
				w[i]++
				given++
			}
		}
	default:
		given := 0
		for i := range w {
			w[i] = max(1, avail*minw[i]/sumMin)
			given += w[i]
		}
		for i := 0; given < avail; i = (i + 1) % n {
			w[i]++
			given++
		}
	}
	return w
}
