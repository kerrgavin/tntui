package contexts

import (
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/dice"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// rowPicker is a table's rows on a screen where the DM types what they
// rolled (T88, T95): the chosen row, kept in view, and the roll being
// typed, or rolled here.
type rowPicker struct {
	ranges [][2]int // each row's rolls, from–to
	moved  func()   // after the chosen row changes

	row    int
	offset int // first line of the rows shown
	height int
	roll   string    // the number being typed; "" when not
	asking bool      // the roll prompt is shown
	typed  time.Time // when its last digit was
	now    func() time.Time
}

type rowsDoc struct {
	doc    render.Doc
	plain  []string
	starts []int
}

// pick starts over with a table's rows.
func (p *rowPicker) pick(ranges [][2]int) {
	p.ranges, p.row, p.offset = ranges, 0, 0
}

func (p *rowPicker) setRow(i int) {
	if len(p.ranges) == 0 {
		return
	}
	if i = min(max(i, 0), len(p.ranges)-1); i != p.row {
		p.row = i
		if p.moved != nil {
			p.moved()
		}
	}
}

func (p *rowPicker) moveRow(k tea.KeyPressMsg) {
	n := len(p.ranges)
	if n == 0 {
		return
	}
	half := max(n/4, 1)
	if p.height > 0 {
		half = max(p.height/4, 1) // rows are often two lines
	}
	switch {
	case key.Matches(k, tui.ListKeys.Down):
		p.setRow(p.row + 1)
	case key.Matches(k, tui.ListKeys.Up):
		p.setRow(p.row - 1)
	case key.Matches(k, tui.ListKeys.Top), k.String() == "g":
		p.setRow(0)
	case key.Matches(k, tui.ListKeys.Bottom):
		p.setRow(n - 1)
	case key.Matches(k, tui.ListKeys.HalfDown):
		p.setRow(p.row + half)
	case key.Matches(k, tui.ListKeys.HalfUp):
		p.setRow(p.row - half)
	case key.Matches(k, tui.ListKeys.PageDown):
		p.setRow(p.row + 2*half)
	case key.Matches(k, tui.ListKeys.PageUp):
		p.setRow(p.row - 2*half)
	}
}

// rollPause is how long after a digit the next one starts a new roll: less
// than it takes to pick up the dice and roll again.
const rollPause = 2 * time.Second

// typeRoll adds a digit to the roll and goes to its row. After a pause it
// starts a new roll; so does a digit that takes the number past the dice,
// with as much of the end as fits: 8, then 1 4, is 14. On a d100, 00 is 100.
func (p *rowPicker) typeRoll(d string) {
	if len(p.ranges) == 0 {
		return
	}
	last := p.ranges[len(p.ranges)-1][1]
	if now := p.now(); now.Sub(p.typed) > rollPause {
		p.roll, p.typed = "", now
	} else {
		p.typed = now
	}
	p.roll, p.asking = p.roll+d, true
	n := rollNumber(p.roll, last)
	for n > last && len(p.roll) > 1 {
		p.roll = p.roll[1:]
		n = rollNumber(p.roll, last)
	}
	p.goRoll(n)
}

// goRoll goes to the row holding a roll.
func (p *rowPicker) goRoll(n int) {
	for i, r := range p.ranges {
		if n >= r[0] && n <= max(r[1], r[0]) {
			p.setRow(i)
			return
		}
	}
}

// rollTable rolls a table's dice, when enter comes on the prompt with
// nothing typed.
func (p *rowPicker) rollTable(env *Env, text string) tea.Cmd {
	d, err := dice.Parse(text)
	if err != nil {
		return tui.Status(err.Error())
	}
	r, line := env.rolls.roll(d.String(), d)
	p.goRoll(r.Total)
	return tui.Status(line)
}

func rollNumber(s string, last int) int {
	if s == "00" && last == 100 {
		return 100
	}
	n, _ := strconv.Atoi(s)
	return n
}

// rowsView draws head (or the roll being typed), then the table's lines,
// with the chosen row highlighted and in view.
func (p *rowPicker) rowsView(d rowsDoc, head string, w, h int, focused bool) string {
	if p.asking {
		head = filterOn.Render("Roll " + p.roll + "█")
		if p.roll == "" {
			head += filterLabel.Render(" enter rolls it")
		}
	}
	lines := []string{ansi.Truncate(head, w, "…")}
	n := max(h-1, 1)
	p.height = n
	if len(p.ranges) == 0 {
		for i := 0; i < min(n, len(d.doc.Lines)); i++ {
			lines = append(lines, d.doc.Lines[i])
		}
		return strings.Join(lines, "\n")
	}
	first, end := d.starts[p.row], d.starts[p.row+1]
	if end > p.offset+n {
		p.offset = end - n
	}
	p.offset = max(min(p.offset, first, len(d.doc.Lines)-n), 0)
	if p.row == 0 { // the first row brings what's above the rows
		p.offset = max(min(p.offset, end-n), 0)
	}
	if p.row == len(p.ranges)-1 { // the last row brings the footnotes
		p.offset = max(min(len(d.doc.Lines)-n, first), 0)
	}
	for i := p.offset; i < min(p.offset+n, len(d.doc.Lines)); i++ {
		l := d.doc.Lines[i]
		if i >= first && i < end {
			pl := d.plain[i] + strings.Repeat(" ", max(w-ansi.StringWidth(d.plain[i]), 0))
			if focused {
				l = tableSel.Render(pl)
			} else {
				l = tableBlur.Render(pl)
			}
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}
