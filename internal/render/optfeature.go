package render

import (
	"strings"

	"tntui/internal/body"
)

// OptionalFeatureCard renders an optional feature (T49).
func (r *Renderer) OptionalFeatureCard(of *body.OptionalFeature, width int) Doc {
	return Finish(r.OptionalFeatureCardLines(of, width), r.theme())
}

// OptionalFeatureCardLines lays out an optional feature as 5etools does:
// the name, the prerequisite and cost lines, the entries, then a dim type
// note.
func (r *Renderer) OptionalFeatureCardLines(of *body.OptionalFeature, width int) []Line {
	if of == nil || width < 1 {
		return nil
	}
	out := Wrap(r.Inline(of.Name, Accent|Bold), width)
	if of.Prerequisite != "" {
		out = append(out, Wrap(r.Inline(of.Prerequisite, Italic), width)...)
	}
	if of.Cost != "" {
		out = append(out, Wrap(r.Inline(of.Cost, 0), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(of.Entries, 2, width, false)...)
	if of.Type != "" {
		out = append(out, Line{})
		out = append(out, Wrap(r.Inline("Type: "+of.Type, Dim), width)...)
	}
	return out
}
