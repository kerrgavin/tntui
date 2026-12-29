package editor

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// textArea edits several lines of text in the form (T70), soft-wrapped at
// spaces to its width. Up and down move by screen line.
type textArea struct {
	lines [][]rune
	row   int // cursor: line and rune within it
	col   int
	goal  int  // the column up/down aim for; -1 none
	top   int  // first screen line drawn
	width int  // as last drawn
	code  bool // a script: see code.go
}

func newTextArea(s string) *textArea {
	s = strings.TrimRight(s, "\n")
	t := &textArea{goal: -1, width: 40}
	for _, l := range strings.Split(s, "\n") {
		t.lines = append(t.lines, []rune(l))
	}
	t.row = len(t.lines) - 1
	t.col = len(t.lines[t.row])
	return t
}

// Value is the text, ending in a newline unless empty.
func (t *textArea) Value() string {
	var parts []string
	for _, l := range t.lines {
		parts = append(parts, string(l))
	}
	s := strings.Join(parts, "\n")
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s + "\n"
}

// Update edits; it reports whether the text changed.
func (t *textArea) Update(k tea.KeyPressMsg) bool {
	line := t.lines[t.row]
	keepGoal := false
	changed := true
	switch k.String() {
	case "left", "ctrl+b":
		changed = false
		if t.col > 0 {
			t.col--
		} else if t.row > 0 {
			t.row--
			t.col = len(t.lines[t.row])
		}
	case "right", "ctrl+f":
		changed = false
		if t.col < len(line) {
			t.col++
		} else if t.row < len(t.lines)-1 {
			t.row++
			t.col = 0
		}
	case "up", "ctrl+p":
		changed, keepGoal = false, true
		t.vertical(-1)
	case "down", "ctrl+n":
		changed, keepGoal = false, true
		t.vertical(1)
	case "pgup":
		changed, keepGoal = false, true
		for range 10 {
			t.vertical(-1)
		}
	case "pgdown":
		changed, keepGoal = false, true
		for range 10 {
			t.vertical(1)
		}
	case "home", "ctrl+a":
		changed = false
		t.col = 0
	case "end", "ctrl+e":
		changed = false
		t.col = len(line)
	case "ctrl+home":
		changed = false
		t.row, t.col = 0, 0
	case "ctrl+end":
		changed = false
		t.row = len(t.lines) - 1
		t.col = len(t.lines[t.row])
	case "enter":
		// The new line keeps the indentation: the text form nests by it.
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		indent = min(indent, t.col)
		if t.code && opensRe.MatchString(withoutComment(line[:t.col])) {
			indent += codeIndent
		}
		rest := append([]rune(strings.Repeat(" ", indent)), line[t.col:]...)
		t.lines[t.row] = append([]rune(nil), line[:t.col]...)
		t.lines = append(t.lines[:t.row+1], append([][]rune{rest}, t.lines[t.row+1:]...)...)
		t.row++
		t.col = indent
	case "tab":
		t.insert([]rune("  "))
	case "shift+tab":
		n := min(indentOf(line), codeIndent)
		t.lines[t.row] = line[n:]
		t.col = max(t.col-n, 0)
		changed = n > 0
	case "backspace", "ctrl+h":
		switch {
		case t.code && t.col > 0 && t.col%codeIndent == 0 && indentOf(line) >= t.col:
			t.lines[t.row] = append(line[:t.col-codeIndent], line[t.col:]...)
			t.col -= codeIndent
		case t.col > 0:
			t.lines[t.row] = append(line[:t.col-1], line[t.col:]...)
			t.col--
		case t.row > 0:
			prev := t.lines[t.row-1]
			t.col = len(prev)
			t.lines[t.row-1] = append(prev, line...)
			t.lines = append(t.lines[:t.row], t.lines[t.row+1:]...)
			t.row--
		default:
			changed = false
		}
	case "delete", "ctrl+d":
		switch {
		case t.col < len(line):
			t.lines[t.row] = append(line[:t.col], line[t.col+1:]...)
		case t.row < len(t.lines)-1:
			t.lines[t.row] = append(line, t.lines[t.row+1]...)
			t.lines = append(t.lines[:t.row+1], t.lines[t.row+2:]...)
		default:
			changed = false
		}
	case "ctrl+w":
		i := t.col
		for i > 0 && unicode.IsSpace(line[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(line[i-1]) {
			i--
		}
		t.lines[t.row] = append(line[:i], line[t.col:]...)
		changed = i != t.col
		t.col = i
	case "ctrl+u":
		t.lines[t.row] = line[t.col:]
		changed = t.col > 0
		t.col = 0
	case "ctrl+k":
		t.lines[t.row] = line[:t.col]
		changed = t.col < len(line)
	default:
		if k.Text == "" {
			return false
		}
		t.insert([]rune(k.Text))
		if t.code {
			t.reindent()
		}
	}
	if !keepGoal {
		t.goal = -1
	}
	return changed
}

func (t *textArea) insert(rs []rune) {
	line := t.lines[t.row]
	nl := make([]rune, 0, len(line)+len(rs))
	nl = append(append(append(nl, line[:t.col]...), rs...), line[t.col:]...)
	t.lines[t.row] = nl
	t.col += len(rs)
}

// paste inserts text that may have several lines at the cursor.
func (t *textArea) paste(s string) {
	tab := " "
	if t.code {
		tab = "  "
	}
	s = strings.ReplaceAll(s, "\t", tab)
	for i, l := range strings.Split(s, "\n") {
		if i > 0 { // no indentation added, as enter does
			line := t.lines[t.row]
			rest := append([]rune(nil), line[t.col:]...)
			t.lines[t.row] = append([]rune(nil), line[:t.col]...)
			t.lines = slices.Insert(t.lines, t.row+1, rest)
			t.row, t.col = t.row+1, 0
		}
		t.insert([]rune(l))
	}
	t.goal = -1
}

// segment is one screen line: a part [start, end) of a text line.
type segment struct{ line, start, end int }

// wrapLine splits a line into screen lines of at most w cells, breaking
// after spaces where it can.
func wrapLine(l []rune, w int) [][2]int {
	if len(l) == 0 {
		return [][2]int{{0, 0}}
	}
	var out [][2]int
	start := 0
	for start < len(l) {
		width, end, lastSpace := 0, start, -1
		for end < len(l) {
			cw := max(ansi.StringWidth(string(l[end])), 1)
			if width+cw > w {
				break
			}
			if l[end] == ' ' {
				lastSpace = end
			}
			width += cw
			end++
		}
		if end < len(l) && lastSpace > start {
			end = lastSpace + 1
		}
		if end == start { // a character wider than the line
			end++
		}
		out = append(out, [2]int{start, end})
		start = end
	}
	return out
}

func (t *textArea) segments(w int) []segment {
	var out []segment
	for i, l := range t.lines {
		for _, se := range wrapLine(l, w) {
			out = append(out, segment{i, se[0], se[1]})
		}
	}
	return out
}

// cursorSeg is the screen line holding the cursor. A cursor at a wrap
// point belongs to the next screen line, except at the end of the line.
func cursorSeg(segs []segment, row, col int) int {
	for i, s := range segs {
		if s.line != row {
			continue
		}
		last := i+1 == len(segs) || segs[i+1].line != row
		if col >= s.start && (col < s.end || last) {
			return i
		}
	}
	return 0
}

func (t *textArea) vertical(dir int) {
	segs := t.segments(t.width)
	i := cursorSeg(segs, t.row, t.col)
	if t.goal < 0 {
		t.goal = t.col - segs[i].start
	}
	j := i + dir
	if j < 0 || j >= len(segs) {
		return
	}
	s := segs[j]
	t.row = s.line
	t.col = min(s.start+t.goal, s.end)
	if last := j+1 == len(segs) || segs[j+1].line != s.line; !last && t.col == s.end {
		t.col = s.end - 1
	}
}

// gutter is how wide what's left of the text is: a mark, and in a script
// the line's number.
func (t *textArea) gutter() int {
	if t.code {
		return 3 + len(strconv.Itoa(len(t.lines)))
	}
	return 2
}

// goTo puts the cursor on a line, from 0, after its indentation.
func (t *textArea) goTo(line int) {
	t.row = max(min(line, len(t.lines)-1), 0)
	t.col, t.goal = indentOf(t.lines[t.row]), -1
}

// View draws the area in w cells by h lines. marks holds text lines (from
// 1) to flag in the gutter, with parse problems, and doubts those with
// something odd.
func (t *textArea) View(w, h int, marks, doubts map[int]bool) []string {
	w = max(w-t.gutter(), 4)
	t.width = w
	segs := t.segments(w)
	cur := cursorSeg(segs, t.row, t.col)
	if cur < t.top {
		t.top = cur
	}
	if cur >= t.top+h {
		t.top = cur - h + 1
	}
	t.top = max(min(t.top, len(segs)-h), 0)
	var out []string
	for i := t.top; i < len(segs) && i < t.top+h; i++ {
		s := segs[i]
		gutter := "  "
		if s.start == 0 && marks[s.line+1] {
			gutter = problem.Render("⚠ ")
		} else if s.start == 0 && doubts[s.line+1] {
			gutter = doubt.Render("? ")
		}
		text := t.lines[s.line][s.start:s.end]
		if t.code {
			n := ""
			if s.start == 0 {
				n = strconv.Itoa(s.line + 1)
			}
			gutter += dim.Render(fmt.Sprintf("%*s ", t.gutter()-3, n))
			at := -1
			if i == cur {
				at = t.col - s.start
			}
			out = append(out, gutter+drawCode(text, codeStyles(t.lines[s.line])[s.start:s.end], at))
			continue
		}
		if i != cur {
			out = append(out, gutter+string(text))
			continue
		}
		var b strings.Builder
		col := t.col - s.start
		for j, r := range text {
			if j == col {
				b.WriteString(selStyle.Render(string(r)))
			} else {
				b.WriteRune(r)
			}
		}
		if col >= len(text) {
			b.WriteString(selStyle.Render(" "))
		}
		out = append(out, gutter+b.String())
	}
	return out
}
