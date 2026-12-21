package editor

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// lineInput edits one line of text: arrows, home/end (ctrl+a/e),
// backspace, delete, ctrl+w (word) and ctrl+u (to the start).
type lineInput struct {
	r   []rune
	pos int
}

func newLineInput(s string) *lineInput {
	r := []rune(s)
	return &lineInput{r: r, pos: len(r)}
}

func (l *lineInput) Value() string { return string(l.r) }

func (l *lineInput) Update(k tea.KeyPressMsg) {
	switch k.String() {
	case "left", "ctrl+b":
		l.pos = max(l.pos-1, 0)
	case "right", "ctrl+f":
		l.pos = min(l.pos+1, len(l.r))
	case "home", "ctrl+a":
		l.pos = 0
	case "end", "ctrl+e":
		l.pos = len(l.r)
	case "backspace", "ctrl+h":
		if l.pos > 0 {
			l.r = append(l.r[:l.pos-1], l.r[l.pos:]...)
			l.pos--
		}
	case "delete", "ctrl+d":
		if l.pos < len(l.r) {
			l.r = append(l.r[:l.pos], l.r[l.pos+1:]...)
		}
	case "ctrl+w":
		i := l.pos
		for i > 0 && unicode.IsSpace(l.r[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(l.r[i-1]) {
			i--
		}
		l.r = append(l.r[:i], l.r[l.pos:]...)
		l.pos = i
	case "ctrl+u":
		l.r = l.r[l.pos:]
		l.pos = 0
	default:
		if k.Text != "" {
			ins := []rune(k.Text)
			l.r = append(l.r[:l.pos], append(ins, l.r[l.pos:]...)...)
			l.pos += len(ins)
		}
	}
}

// View draws the line in width cells with the cursor shown, scrolled to
// keep the cursor in view.
func (l *lineInput) View(width int) string {
	width = max(width, 2)
	start := 0
	if l.pos >= width {
		start = l.pos - width + 1
	}
	var b strings.Builder
	for i := start; i <= len(l.r) && ansi.StringWidth(b.String()) < width; i++ {
		c := " "
		if i < len(l.r) {
			c = string(l.r[i])
		}
		if i == l.pos {
			b.WriteString(selStyle.Render(c))
		} else {
			b.WriteString(c)
		}
	}
	return b.String()
}
