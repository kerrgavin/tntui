package render

import (
	"strconv"
	"strings"

	"tntui/internal/body"
)

// ReferenceCard renders a DM screen section (T53): its name, then each
// part under a dim line saying where it's from ("XDMG'24 p30 · Running
// the Game › Resolving Outcomes"). badge labels a source.
func (r *Renderer) ReferenceCard(ref *body.Reference, badge func(source string) string, width int) Doc {
	return Finish(r.ReferenceCardLines(ref, badge, width), r.theme())
}

// ReferenceCardLines: see ReferenceCard.
func (r *Renderer) ReferenceCardLines(ref *body.Reference, badge func(source string) string, width int) []Line {
	if ref == nil || width < 1 {
		return nil
	}
	out := Wrap(r.Inline(ref.Name, Accent|Bold), width)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	last := ""
	for i, p := range ref.Parts {
		if i > 0 {
			out = append(out, Line{})
		}
		from := badge(p.Source)
		if p.Page > 0 {
			from += " p" + strconv.Itoa(p.Page)
		}
		if len(p.Path) > 0 {
			from += " · " + strings.Join(p.Path, " › ")
		}
		if from != last { // glossary entries from one page say it once
			out = append(out, Wrap(r.Inline(from, Dim), width)...)
			last = from
		}
		out = append(out, r.blocks(p.Entries, 2, width, false)...)
	}
	return out
}
