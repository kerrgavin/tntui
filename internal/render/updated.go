package render

import "tntui/internal/model"

// VersionLink is one printing of an entity under another name: a newer
// one (T57) or an earlier one (T59).
type VersionLink struct {
	Ref   model.Ref
	Name  string
	Badge string // "XMM'25"
}

// versionLines is "Label: [Name] Badge · [Name] Badge", wrapped; the label
// is plural for several links.
func versionLines(label string, links []VersionLink, width int) []Line {
	if len(links) == 0 {
		return nil
	}
	if len(links) > 1 {
		label += "s"
	}
	segs := []Seg{{Text: label + ": ", Style: Dim}}
	for i, n := range links {
		if i > 0 {
			segs = append(segs, Seg{Text: " · ", Style: Dim})
		}
		ref := n.Ref
		st := Link | linkRole(ref.Kind)
		segs = append(segs, Seg{Text: "[", Style: st, Link: &ref}, Seg{Text: n.Name, Style: st, Link: &ref},
			Seg{Text: "]", Style: st, Link: &ref}, Seg{Text: " " + n.Badge, Style: Dim})
	}
	return Wrap(segs, width)
}

// WithVersionLinks puts lines above a rendered card that link to its
// printings under other names: "Newer version: [Priest Acolyte] XMM'25"
// and "Earlier version: [Goblin] MM'14".
func (r *Renderer) WithVersionLinks(newer, earlier []VersionLink, card Doc, width int) Doc {
	if width < 1 {
		return card
	}
	lines := append(versionLines("Newer version", newer, width), versionLines("Earlier version", earlier, width)...)
	if len(lines) == 0 {
		return card
	}
	d := Finish(lines, r.theme())
	d.Append(card)
	return d
}

// WithLinks puts "Label: [Name] Badge · …" above a rendered card, e.g.
// "Template: [Shadow Dragon Template] MM'14" (T60).
func (r *Renderer) WithLinks(label string, links []VersionLink, card Doc, width int) Doc {
	if width < 1 || len(links) == 0 {
		return card
	}
	d := Finish(versionLines(label, links, width), r.theme())
	d.Append(card)
	return d
}
