package render

import (
	"fmt"
	"strings"

	"tntui/internal/body"
)

// LoreCard renders an entity's lore (T52): its name, a rule, the lore
// entries, then a dim note of the pictures left out. A nil lore says so.
func (r *Renderer) LoreCard(name string, l *body.Lore, width int) Doc {
	return Finish(r.LoreCardLines(name, l, width), r.theme())
}

// LoreCardLines: see LoreCard.
func (r *Renderer) LoreCardLines(name string, l *body.Lore, width int) []Line {
	if width < 1 {
		return nil
	}
	out := Wrap(r.Inline(name, Accent|Bold), width)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	if l == nil {
		return append(out, Wrap(r.Inline("No lore for this entry.", Dim), width)...)
	}
	if len(l.Entries) == 0 {
		out = append(out, Wrap(r.Inline("No lore text.", Dim), width)...)
	} else {
		out = append(out, r.blocks(l.Entries, 2, width, false)...)
	}
	if l.Images > 0 {
		note := "1 image (not shown)."
		if l.Images > 1 {
			note = fmt.Sprintf("%d images (not shown).", l.Images)
		}
		out = append(out, Line{})
		out = append(out, Wrap(r.Inline(note, Dim), width)...)
	}
	return out
}
