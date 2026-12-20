// Package render turns entries trees and inline tags into wrapped, styled
// terminal text, and provides layouts such as stat blocks and spell cards.
//
// Layout works on Lines of styled segments (Seg). Finish converts them to a
// Doc: one styled string per line plus the positions of link spans, so the
// TUI can move between and follow links.
package render

import (
	"strings"

	"tntui/internal/model"
)

// Doc is rendered text: styled lines and the links within them.
type Doc struct {
	Lines []string // each a styled (ANSI) string
	Links []LinkSpan
	plain []string
}

// LinkSpan locates a link: line index and the cell range [Start, End).
type LinkSpan struct {
	Line, Start, End int
	Ref              model.Ref
}

// Finish renders lines with a theme into a Doc. Adjacent segments linking
// to the same target form one span.
func Finish(lines []Line, t *Theme) Doc {
	d := Doc{Lines: make([]string, len(lines)), plain: make([]string, len(lines))}
	var b strings.Builder
	for i, l := range lines {
		b.Reset()
		col := 0
		for _, s := range l.Segs {
			w := textWidth(s.Text)
			b.WriteString(t.render(s.Style, s.Text))
			if s.Link != nil {
				if n := len(d.Links); n > 0 && d.Links[n-1].Line == i && d.Links[n-1].End == col && d.Links[n-1].Ref == *s.Link {
					d.Links[n-1].End += w
				} else {
					d.Links = append(d.Links, LinkSpan{Line: i, Start: col, End: col + w, Ref: *s.Link})
				}
			}
			col += w
		}
		d.Lines[i] = strings.TrimRight(b.String(), " ")
		d.plain[i] = strings.TrimRight(l.Plain(), " ")
	}
	return d
}

// String joins the styled lines.
func (d Doc) String() string { return strings.Join(d.Lines, "\n") }

// Plain returns the text without styling.
func (d Doc) Plain() string { return strings.Join(d.plain, "\n") }

// Append adds other's lines after d's, shifting its links.
func (d *Doc) Append(other Doc) {
	off := len(d.Lines)
	d.Lines = append(d.Lines, other.Lines...)
	d.plain = append(d.plain, other.plain...)
	for _, l := range other.Links {
		l.Line += off
		d.Links = append(d.Links, l)
	}
}
