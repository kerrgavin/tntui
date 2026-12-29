package editor

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/render"
)

// scrollBox is a box of text over the form: the help, or what a script does
// to a character. It scrolls when there's more than fits.
type scrollBox struct {
	lines func(w int) []string // the text, for a width
	foot  string               // beside what the keys do, if anything
	pager int
	shown int // how many lines fit, as last drawn
	total int
}

// key scrolls; it reports whether the box stays. A box that shows
// everything closes on any key.
func (b *scrollBox) key(k tea.KeyPressMsg) bool {
	if b.total <= b.shown {
		return false
	}
	switch k.String() {
	case "down", "j":
		b.pager++
	case "up", "k":
		b.pager--
	case "pgdown", "ctrl+d", "space":
		b.pager += b.shown
	case "pgup", "ctrl+u":
		b.pager -= b.shown
	case "home", "g":
		b.pager = 0
	case "end", "G":
		b.pager = b.total
	default:
		return false
	}
	b.pager = max(min(b.pager, b.total-b.shown), 0)
	return true
}

func (b *scrollBox) view(w, h int) string {
	lines := b.lines(max(w, 10))
	b.total, b.shown = len(lines), max(h-2, 1)
	b.pager = max(min(b.pager, b.total-b.shown), 0)
	hint := "any key closes"
	if b.total > b.shown {
		hint = "↑/↓ scroll · esc closes"
	}
	if b.foot != "" && ansi.StringWidth(b.foot+" · "+hint) <= w {
		hint = b.foot + " · " + hint
	}
	// As wide as its widest line, so it keeps its size while it scrolls.
	wide := 0
	for _, l := range lines {
		wide = max(wide, ansi.StringWidth(l))
	}
	foot := ansi.Truncate(hint, w, "…")
	foot = dim.Render(foot) + strings.Repeat(" ", max(wide-ansi.StringWidth(foot), 0))
	out := append([]string(nil), lines[b.pager:min(b.pager+b.shown, b.total)]...)
	return strings.Join(append(out, "", foot), "\n")
}

// wrapHanging wraps the lines that are too wide, their other lines
// indented. Those lose their styles.
func wrapHanging(lines []string, w int) []string {
	var out []string
	for _, l := range lines {
		if ansi.StringWidth(l) <= w {
			out = append(out, l)
			continue
		}
		for i, x := range render.Wrap([]render.Seg{{Text: ansi.Strip(l)}}, max(w-2, 10)) {
			if i > 0 {
				out = append(out, "  "+x.Plain())
			} else {
				out = append(out, x.Plain())
			}
		}
	}
	return out
}
