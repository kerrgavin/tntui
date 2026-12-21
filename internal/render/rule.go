package render

import (
	"strings"

	"tntui/internal/body"
)

// RuleCard renders a variant rule, action, sense or skill: the name, an
// italic subtitle (rule type, action time or skill ability; kind when there
// is none), the entries, and "See also" for actions.
func (r *Renderer) RuleCard(ru *body.Rule, kind string, width int) Doc {
	if ru == nil || width < 1 {
		return Doc{}
	}
	out := Wrap(r.Inline(ru.Name, Accent|Bold), width)
	sub := ru.Subtitle
	if sub == "" {
		sub = kind
	}
	if sub != "" {
		out = append(out, Wrap(r.Inline(sub, Italic), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(ru.Entries, 2, width, false)...)
	if len(ru.SeeAlso) > 0 {
		out = append(out, Line{})
		segs := append([]Seg{{Text: "See also:", Style: Bold}, {Text: " "}}, r.Inline(strings.Join(ru.SeeAlso, ", "), 0)...)
		out = append(out, hang(segs, width, 2)...)
	}
	return Finish(out, r.theme())
}
