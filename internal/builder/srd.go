package builder

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
)

// SRD packs (T54, PLAN D10): content of the System Reference Document,
// which is licensed CC-BY-4.0 and so may be shared. 5etools flags each
// SRD entity with srd (SRD 5.1) or srd52 (SRD 5.2), true or the name the
// SRD gives it ("Arcane Hand" for Bigby's Hand).
//
// An SRD entity is a copy of the book entity under the SRD's own source
// (SRD51, SRD52). It keeps the book entity's ref name, so links and
// composite refs (subclasses, features) still name it, and the catalog
// resolves a ref to a book the SRD covers (PHB, MM, …) through the SRD
// pack when the book isn't loaded. Its SameAs names the book entity, so
// with the book's pack loaded too the two are versions of one row (D12).
// Links to content outside the SRD become plain text.

// SRDEdition is one SRD release.
type SRDEdition struct {
	Flag    string // 5etools flag: "srd" or "srd52"
	Info    model.SourceInfo
	License string
}

// SRDEditions are the SRD releases, by the name --srd takes.
var SRDEditions = map[string]SRDEdition{
	"5.1": {Flag: "srd", Info: model.SourceInfo{ID: "SRD51", Name: "System Reference Document 5.1", Abbrev: "SRD5.1",
		Published: time.Date(2023, 1, 27, 0, 0, 0, 0, time.UTC), Group: "srd", Kind: model.SourceRulebook,
		Edition: model.EditionClassic},
		License: "This work includes material taken from the System Reference Document 5.1 (\"SRD 5.1\") by " +
			"Wizards of the Coast LLC and available at https://dnd.wizards.com/resources/systems-reference-document. " +
			"The SRD 5.1 is licensed under the Creative Commons Attribution 4.0 International License available " +
			"at https://creativecommons.org/licenses/by/4.0/legalcode."},
	"5.2": {Flag: "srd52", Info: model.SourceInfo{ID: "SRD52", Name: "System Reference Document 5.2", Abbrev: "SRD5.2",
		Published: time.Date(2025, 4, 22, 0, 0, 0, 0, time.UTC), Group: "srd", Kind: model.SourceRulebook,
		Edition: model.EditionOne},
		License: "This work includes material from the System Reference Document 5.2 (\"SRD 5.2\") by " +
			"Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd. The SRD 5.2 is licensed under " +
			"the Creative Commons Attribution 4.0 International License, available at " +
			"https://creativecommons.org/licenses/by/4.0/legalcode."},
}

// ParseSRD turns --srd's value ("5.1", "5.2" or "both") into editions.
func ParseSRD(s string) ([]SRDEdition, error) {
	switch s {
	case "5.1", "5.2":
		return []SRDEdition{SRDEditions[s]}, nil
	case "both":
		return []SRDEdition{SRDEditions["5.1"], SRDEditions["5.2"]}, nil
	}
	return nil, fmt.Errorf("--srd takes 5.1, 5.2 or both, not %q", s)
}

// srdFlag returns e's flag for an SRD release: whether it's in it and the
// name the SRD gives it, if different. Generic magic variants keep their
// flags in "inherits".
//
// _versions variants (Balor (Summoner), …) are left out: they inherit the
// parent's flag through _preserve, but the flag is the parent's, and the
// parent's card already holds the variant's text.
func srdFlag(e *RawEntity, flag string) (in bool, name string) {
	if e.VersionOf != nil {
		return false, ""
	}
	v, ok := e.Data[flag]
	if !ok {
		if inh, _ := e.Data["inherits"].(map[string]any); inh != nil {
			v = inh[flag]
		}
	}
	switch v := v.(type) {
	case bool:
		return v, ""
	case string:
		return v != "", v
	}
	return false, ""
}

// SRDSummary counts what the SRD stage kept and dropped.
type SRDSummary struct {
	Entities     map[string]int // per SRD source
	Renamed      int
	DroppedLinks int // links to content outside the SRD, made plain text
}

// srdGroups turns the converted book entities into SRD packs, one per
// edition: flagged entities only, under the SRD source, renamed where the
// SRD renames them, without lore or text the SRD doesn't print (trimSRD),
// and with links outside the SRD made plain text.
func (b *Builder) srdGroups(groups map[string][]converted) (map[string][]converted, SRDSummary) {
	out := map[string][]converted{}
	sum := SRDSummary{Entities: map[string]int{}}
	for _, ed := range b.SRD {
		var items []converted
		in := map[string]bool{} // book refs (and aliases) in this release
		covers := map[string]bool{}
		renamed := map[string]string{} // book ref → the SRD's name
		ids := sortedKeys(groups)
		for _, id := range ids {
			for _, c := range groups[id] {
				if ok, _ := srdFlag(c.raw, ed.Flag); ok && c.row.Kind == model.KindBaseItem {
					in[c.row.Ref().Key()] = true
				}
			}
		}
		for _, id := range ids {
			for _, c := range groups[id] {
				ok, name := srdFlag(c.raw, ed.Flag)
				if !ok || srdBaseOutside(c.raw, in) {
					continue
				}
				row := c.row
				orig := row.Ref()
				in[orig.Key()] = true
				for _, a := range row.Aliases {
					in[model.Ref{Kind: row.Kind, Name: a, Source: row.Source}.Key()] = true
				}
				covers[row.Source] = true
				row.SameAs = append([]model.Ref{orig}, row.SameAs...)
				row.Source = ed.Info.ID
				row.Page = 0 // the book's page, not the SRD's
				row.Facets = append(row.Facets[:0:0], row.Facets...)
				oldName := row.Name
				if name != "" && name != row.Name {
					if row.RefName == "" {
						row.RefName = row.Name
					}
					row.Name = name
					renamed[orig.Key()] = name
					sum.Renamed++
				}
				body, err := copyBody(c.body)
				if err != nil {
					continue // bodies round-trip through JSON in every pack
				}
				if row.Name != oldName {
					renameBody(body, oldName, row.Name)
				}
				items = append(items, converted{row: row, body: body, raw: c.raw, effects: c.effects})
			}
		}
		for i := range items {
			trimSRD(ed, items[i].row.Name, items[i].body, in)
			if sp, ok := items[i].body.(*body.Spell); ok { // its class facets follow the lists trimmed
				row := items[i].row
				schema.Index(&row, sp)
				row.Page = 0
				items[i].row = row
			}
			sum.DroppedLinks += schema.RewriteText(items[i].body, func(s string) (string, int) {
				return plainOutside(s, in)
			})
			schema.RewriteText(items[i].body, func(s string) (string, int) { return renameLinks(s, renamed) })
			if it, ok := items[i].body.(*body.Item); ok {
				it.LootTables = slices.DeleteFunc(it.LootTables, func(t string) bool { // "Found On" (T94)
					name, src, _ := strings.Cut(t, "|")
					if src == "" {
						src = model.KindLootTable.DefaultSource()
					}
					if !inRelease(model.Ref{Kind: model.KindLootTable, Name: name, Source: src}, in) {
						sum.DroppedLinks++
						return true
					}
					return false
				})
			}
			trimScript(&items[i], in)
			if m, ok := items[i].body.(*body.Monster); ok && len(m.Treasure) > 0 && !inRelease(lootTheme, in) {
				m.Treasure = nil // its themes link the 2024 DMG's tables (T96); the SRD prints none
			}
		}
		out[ed.Info.ID] = items
		sum.Entities[ed.Info.ID] = len(items)
		b.srdCovers[ed.Info.ID] = sortedKeys(covers)
	}
	return out, sum
}

// lootTheme is a table 2024 monsters' treasure themes link.
var lootTheme = model.Ref{Kind: model.KindLootTable, Name: "Arcana - Common", Source: "XDMG"}

// copyBody deep-copies a body through JSON (its pack encoding), so SRD
// edits don't touch a body another pack shares.
func copyBody(body any) (any, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	t := reflect.TypeOf(body)
	if t.Kind() == reflect.Pointer {
		v := reflect.New(t.Elem())
		err = json.Unmarshal(raw, v.Interface())
		return v.Interface(), err
	}
	v := reflect.New(t)
	err = json.Unmarshal(raw, v.Interface())
	return v.Elem().Interface(), err
}

// renameBody sets a body's Name field from old to name.
func renameBody(body any, old, name string) {
	v := reflect.ValueOf(body)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	if f := v.FieldByName("Name"); f.IsValid() && f.CanSet() && f.Kind() == reflect.String && f.String() == old {
		f.SetString(name)
	}
}

// plainOutside replaces the followable links in s whose targets aren't in
// the release (book ref keys) by their display text, and counts them.
func plainOutside(s string, in map[string]bool) (string, int) {
	if !strings.Contains(s, "{@") {
		return s, 0
	}
	var b strings.Builder
	n := 0
	for _, seg := range markup.Parse(s) {
		switch seg := seg.(type) {
		case markup.Text:
			b.WriteString(string(seg))
		case markup.Tag:
			if seg.Class() == markup.ClassLink {
				if l, ok := seg.Link(); ok && l.Followable() && !inRelease(l.Ref, in) {
					inner, m := plainOutside(l.Display, in)
					b.WriteString(inner)
					n += 1 + m
					continue
				}
			}
			inner, m := plainOutside(seg.Text, in)
			n += m
			b.WriteString("{@" + seg.Name)
			if inner != "" {
				b.WriteString(" " + inner)
			}
			b.WriteString("}")
		}
	}
	return b.String(), n
}

// renameLinks makes links to entries the SRD renames show its name
// ("Acid Arrow"), where they showed the book's ("Melf's Acid Arrow").
func renameLinks(s string, renamed map[string]string) (string, int) {
	if !strings.Contains(s, "{@") {
		return s, 0
	}
	var b strings.Builder
	n := 0
	for _, seg := range markup.Parse(s) {
		tag, ok := seg.(markup.Tag)
		if !ok {
			b.WriteString(string(seg.(markup.Text)))
			continue
		}
		text, m := renameLinks(tag.Text, renamed)
		if l, ok := tag.Link(); ok && l.Followable() && strings.EqualFold(l.Display, l.Ref.Name) {
			for _, k := range model.LinkKinds(l.Ref.Kind) {
				name := renamed[model.Ref{Kind: k, Name: l.Ref.Name, Source: l.Ref.Source}.Key()]
				if name == "" {
					continue
				}
				if l.Display == strings.ToLower(l.Display) {
					name = strings.ToLower(name) // 2014 text links in lower case
				}
				text = tag.Arg(0) + "|" + tag.Arg(1) + "|" + name
				m++
				break
			}
		}
		n += m
		b.WriteString("{@" + tag.Name)
		if text != "" {
			b.WriteString(" " + text)
		}
		b.WriteString("}")
	}
	return b.String(), n
}

// inRelease reports whether a link's target (any kind of its family, as
// the catalog resolves it) is in the release.
func inRelease(r model.Ref, in map[string]bool) bool {
	for _, k := range model.LinkKinds(r.Kind) {
		r.Kind = k
		if in[r.Key()] {
			return true
		}
	}
	return false
}
