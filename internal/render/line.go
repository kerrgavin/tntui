package render

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/model"
)

// Seg is a run of text with one style and, optionally, a link target.
// Layout works on segments until Finish turns lines into styled strings, so
// link positions survive wrapping, indentation and table layout.
type Seg struct {
	Text  string
	Style Style
	Link  *model.Ref
}

// Line is one output line of segments.
type Line struct {
	Segs  []Seg
	Width int // display cells
}

// textWidth returns the display width of s in terminal cells.
func textWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return ansi.StringWidth(s)
		}
	}
	return len(s)
}

// Add appends a segment, merging it into the previous one when the style
// and link match.
func (l *Line) Add(s Seg) {
	if s.Text == "" {
		return
	}
	l.Width += textWidth(s.Text)
	if n := len(l.Segs); n > 0 {
		last := &l.Segs[n-1]
		if last.Style == s.Style && sameLink(last.Link, s.Link) {
			last.Text += s.Text
			return
		}
	}
	l.Segs = append(l.Segs, s)
}

// AddText appends plain text in a style.
func (l *Line) AddText(text string, st Style) { l.Add(Seg{Text: text, Style: st}) }

// Append appends every segment of other.
func (l *Line) Append(other Line) {
	for _, s := range other.Segs {
		l.Add(s)
	}
}

// Pad pads the line with spaces to width w.
func (l *Line) Pad(w int) {
	if l.Width < w {
		l.Add(Seg{Text: strings.Repeat(" ", w-l.Width)})
	}
}

// Plain returns the line's text without styles.
func (l Line) Plain() string {
	var b strings.Builder
	for _, s := range l.Segs {
		b.WriteString(s.Text)
	}
	return b.String()
}

func sameLink(a, b *model.Ref) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// TextLine returns a line holding one segment.
func TextLine(text string, st Style) Line {
	var l Line
	l.AddText(text, st)
	return l
}

// prefixed returns lines with first prepended to the first line and rest to
// the others.
func prefixed(lines []Line, first, rest Line) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		var nl Line
		nl.Append(p)
		nl.Append(l)
		out[i] = nl
	}
	return out
}

// indent prefixes every line with n spaces.
func indent(lines []Line, n int) []Line {
	p := TextLine(strings.Repeat(" ", n), 0)
	return prefixed(lines, p, p)
}

// addStyle adds st to every segment of lines.
func addStyle(lines []Line, st Style) []Line {
	for i := range lines {
		segs := make([]Seg, len(lines[i].Segs))
		for j, s := range lines[i].Segs {
			s.Style |= st
			segs[j] = s
		}
		lines[i].Segs = segs
	}
	return lines
}
