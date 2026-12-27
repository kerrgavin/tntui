package contexts

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/render"
)

// kin is what a species' or background's variants have in common:
// "Dragonborn" for "Dragonborn (Gem; Amethyst)" and "Dragonborn; Black".
func kin(name string) string {
	if rest, ok := strings.CutPrefix(name, "Baldur's Gate "); ok && rest != "" {
		return "Baldur's Gate"
	}
	if i := strings.IndexAny(name, ";("); i > 0 {
		return strings.TrimSpace(name[:i])
	}
	return name
}

// grouped puts entries with three or more variants behind one row, which
// opens a list of them. A search looks through them all.
func grouped(key string, all func(b *builder) []buildRow) func(b *builder) []buildRow {
	return func(b *builder) []buildRow {
		rows := all(b)
		if strings.TrimSpace(b.filter) != "" {
			return rows
		}
		of := func(r buildRow) string {
			if r.top || !r.has || len(r.cells) < 3 {
				return ""
			}
			return kin(r.cells[1])
		}
		count, varied := map[string]int{}, map[string]bool{}
		for _, r := range rows {
			if k := of(r); k != "" {
				count[k]++
				varied[k] = varied[k] || k != r.cells[1]
			}
		}
		var out []buildRow
		at := map[string]int{}
		for _, r := range rows {
			k := of(r)
			if k == "" || count[k] < 3 || !varied[k] {
				out = append(out, r)
				continue
			}
			if i, ok := at[k]; ok {
				if r.cells[0] == markOn { // the group has the card of what's chosen
					out[i].cells[0], out[i].id = markOn, r.id
				}
				continue
			}
			at[k] = len(out)
			out = append(out, buildRow{head: r.head, id: r.id, has: true, cells: []string{r.cells[0], k, fmt.Sprintf("%d kinds ›", count[k])},
				pick: func() tea.Cmd {
					cmd := b.open(buildStep{key: key, title: k, one: true, hint: "enter chooses · / searches · esc back", help: noHelp,
						value: func(*builder) string { return "" },
						rows: func(b *builder) []buildRow {
							return slices.DeleteFunc(all(b), func(r buildRow) bool { return of(r) != k })
						}})
					b.toChosen()
					return cmd
				}})
		}
		return out
	}
}

// toChosen puts the cursor on what's chosen, in a list with one answer.
func (b *builder) toChosen() {
	b.load()
	for i, r := range b.rows {
		if b.step().one && len(r.cells) > 0 && r.cells[0] == markOn {
			b.choices.Cursor = i
			return
		}
	}
}

// levelCard is what a class and its subclass give at a level.
func (b *builder) levelCard(cl character.Class, level int) func(w int) render.Doc {
	return func(w int) render.Doc {
		var fs []render.FeatureText
		if r, err := model.ParseRef(model.KindClass, cl.Class); err == nil {
			if cb, ok := character.Lookup[body.Class](b.cat(), r); ok {
				for _, f := range cb.Features {
					if f.Level == level {
						ft := render.FeatureText{Name: f.Name, Level: level}
						if fb, ok := character.Lookup[body.ClassFeature](b.cat(), f.Ref); ok {
							ft.Entries = fb.Entries
						}
						fs = append(fs, ft)
					}
				}
			}
		}
		if r, ok := cl.SubclassRef(); ok {
			if sb, ok := character.Lookup[body.Subclass](b.cat(), r); ok {
				for _, f := range sb.Features {
					if f.Level == level {
						ft := render.FeatureText{Name: f.Name, Level: level, From: sb.Name}
						if fb, ok := character.Lookup[body.SubclassFeature](b.cat(), f.Ref); ok {
							ft.Entries = fb.Entries
						}
						fs = append(fs, ft)
					}
				}
			}
		}
		if len(fs) == 0 {
			return render.Doc{Lines: []string{"No new features at this level."}}
		}
		doc, _ := b.c.env.Renderer.Features(fs, true, w)
		return doc
	}
}
