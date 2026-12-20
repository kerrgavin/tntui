package builder

import (
	"reflect"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// Links outside the release become their display text, nested tags and
// links inside it untouched (T54).
func TestPlainOutside(t *testing.T) {
	in := map[string]bool{
		model.Ref{Kind: model.KindSpell, Name: "Fireball", Source: "PHB"}.Key():         true,
		model.Ref{Kind: model.KindBaseItem, Name: "Leather Armor", Source: "PHB"}.Key(): true,
	}
	for _, tc := range []struct {
		in, want string
		n        int
	}{
		{"cast {@spell fireball} now", "cast {@spell fireball} now", 0},
		{"cast {@spell meteor swarm} now", "cast meteor swarm now", 1},
		{"{@spell Bigby's Hand|PHB|the hand}", "the hand", 1},
		{"{@item leather armor|phb}", "{@item leather armor|phb}", 0}, // a base item, via LinkKinds
		{"{@b {@spell meteor swarm} and {@spell fireball}}", "{@b meteor swarm and {@spell fireball}}", 1},
		{"{@damage 2d6} {@dc 15}", "{@damage 2d6} {@dc 15}", 0},
		{"no tags", "no tags", 0},
	} {
		got, n := plainOutside(tc.in, in)
		if got != tc.want || n != tc.n {
			t.Errorf("plainOutside(%q) = %q, %d; want %q, %d", tc.in, got, n, tc.want, tc.n)
		}
	}
}

// Links to renamed entries show the SRD's name, and still lead to the
// book's; a link with words of its own keeps them.
func TestRenameLinks(t *testing.T) {
	renamed := map[string]string{model.Ref{Kind: model.KindSpell, Name: "Melf's Acid Arrow", Source: "PHB"}.Key(): "Acid Arrow"}
	for in, want := range map[string]string{
		"cast {@spell Melf's acid arrow}":                  "cast {@spell Melf's acid arrow||Acid Arrow}",
		"{@spell melf's acid arrow|PHB} twice":             "{@spell melf's acid arrow|PHB|acid arrow} twice",
		"{@b {@spell Melf's Acid Arrow|PHB}}":              "{@b {@spell Melf's Acid Arrow|PHB|Acid Arrow}}",
		"{@spell Melf's Acid Arrow|PHB|it}":                "{@spell Melf's Acid Arrow|PHB|it}",
		"{@spell fireball}, {@damage 2d6} and plain text.": "{@spell fireball}, {@damage 2d6} and plain text.",
	} {
		if got, _ := renameLinks(in, renamed); got != want {
			t.Errorf("renameLinks(%q) = %q, want %q", in, got, want)
		}
	}
}

// SRD packs leave out what a flagged entry's body holds from the books:
// variant boxes, later books' additions, and lists of things outside it.
func TestTrimSRD(t *testing.T) {
	in := map[string]bool{
		model.Ref{Kind: model.KindClass, Name: "Wizard", Source: "PHB"}.Key():        true,
		model.SubclassRef("Fiend", "Warlock", "PHB", "PHB").Key():                    true,
		model.Ref{Kind: model.KindBaseItem, Name: "Longsword", Source: "PHB"}.Key():  true,
		model.Ref{Kind: model.KindItem, Name: "+1 Longsword", Source: "DMG"}.Key():   true,
		model.Ref{Kind: model.KindItem, Name: "+1 Laser Rifle", Source: "DMG"}.Key(): false,
	}
	ed := SRDEditions["5.1"]
	box := entries.Nodes{entries.Text("A box.")}

	m, rat := &body.Monster{Name: "Hill Giant", Variants: box}, &body.Monster{Name: "Giant Rat", Variants: box}
	trimSRD(ed, "Hill Giant", m, in)
	trimSRD(ed, "Giant Rat", rat, in)
	if m.Variants != nil || rat.Variants == nil {
		t.Errorf("variants: Hill Giant %v, Giant Rat %v", m.Variants, rat.Variants)
	}

	it := &body.Item{AdditionalEntries: box, Entries: entries.Nodes{entries.List{Items: entries.Nodes{
		entries.Text("{@item Longsword|PHB} ({@item +1 Longsword|DMG})"),
		entries.Text("{@item Laser Rifle|DMG} ({@item +1 Laser Rifle|DMG})"),
	}}}}
	trimSRD(ed, "+1 Weapon", it, in)
	if l := it.Entries[0].(entries.List); len(l.Items) != 1 || it.AdditionalEntries != nil {
		t.Errorf("item: %+v", it)
	}

	sp := &body.Spell{
		Classes: []body.SpellClass{{Name: "Wizard", Source: "PHB"}, {Name: "Wizard", Source: "PHB", DefinedIn: []string{"TCE"}},
			{Name: "Artificer", Source: "TCE"}},
		Subclasses: []body.SpellSubclass{{Class: "Warlock", ClassSource: "PHB", ShortName: "Fiend", Source: "PHB"},
			{Class: "Cleric", ClassSource: "PHB", ShortName: "Light", Source: "PHB"}},
	}
	trimSRD(ed, "Fireball", sp, in)
	if len(sp.Classes) != 1 || len(sp.Subclasses) != 1 {
		t.Errorf("spell: %+v, %+v", sp.Classes, sp.Subclasses)
	}

	f := &body.ClassFeature{Entries: entries.Nodes{entries.Text("The feature."),
		entries.Entries{Name: "Later", Children: entries.Nodes{entries.Text("{@i 3rd-level paladin optional feature}")}}}}
	trimSRD(ed, "Sacred Oath", f, in)
	if len(f.Entries) != 1 {
		t.Errorf("feature: %+v", f.Entries)
	}

	if !srdBaseOutside(&RawEntity{Data: map[string]any{specBaseKey: "Laser Rifle|DMG"}}, in) ||
		srdBaseOutside(&RawEntity{Data: map[string]any{specBaseKey: "Longsword|PHB"}}, in) || srdBaseOutside(&RawEntity{}, in) {
		t.Error("srdBaseOutside")
	}
}

func TestOmission(t *testing.T) {
	o := omission{sections: []string{"Box"}, paragraphs: []string{"Long ago"}, sentences: []string{"Cut this"}}
	got := o.cut(entries.Nodes{
		entries.Text("Long ago, in a book. It went on."),
		entries.Text("One. Cut this one. Three."),
		entries.Entries{Name: "Kept", Children: entries.Nodes{entries.Text("Four. Cut this one."), entries.Inset{Name: "Box"}}},
	})
	want := entries.Nodes{
		entries.Text("One. Three."),
		entries.Entries{Name: "Kept", Children: entries.Nodes{entries.Text("Four.")}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Lists lose the items that only link outside the release, and tables take
// the SRD's rows.
func TestTrimLists(t *testing.T) {
	in := map[string]bool{model.Ref{Kind: model.KindItem, Name: "Dice Set", Source: "PHB"}.Key(): true}
	it := &body.Item{Group: []string{"Dice Set|PHB", "Dragonchess Set|PHB"}, Entries: entries.Nodes{
		entries.Text("{@item Dragonchess Set|PHB}"), // not in a list: plain text later
		entries.List{Items: entries.Nodes{entries.Text("{@item Dice Set|PHB}"), entries.Text("{@item Dragonchess Set|PHB}"),
			entries.Text("a {@item Dragonchess Set|PHB}")}},
	}}
	trimSRD(SRDEditions["5.1"], "Gaming Set", it, in)
	if len(it.Group) != 1 || len(it.Entries) != 2 || len(it.Entries[1].(entries.List).Items) != 2 {
		t.Errorf("group %v, entries %+v", it.Group, it.Entries)
	}

	table := entries.Nodes{entries.Table{Rows: []entries.Nodes{{entries.Text("1"), entries.Text("{@creature Beholder}")}}}}
	o := omission{cells: map[string]string{"Beholder": "Basilisk"}}
	if got := o.cut(table)[0].(entries.Table).Rows[0][1]; got != entries.Text("Basilisk") {
		t.Errorf("cell %v", got)
	}
	o = omission{table: [][2]string{{"1-2", "Empty"}, {"3", "Xorn"}}}
	if got := o.cut(table)[0].(entries.Table).Rows; len(got) != 2 || got[1][1] != entries.Text("Xorn") {
		t.Errorf("rows %v", got)
	}
	if got := (omission{table: [][2]string{}}).cut(table); len(got) != 0 {
		t.Errorf("a table the SRD leaves out: %v", got)
	}
}

func TestParseSRD(t *testing.T) {
	for in, want := range map[string]int{"5.1": 1, "5.2": 1, "both": 2} {
		eds, err := ParseSRD(in)
		if err != nil || len(eds) != want {
			t.Errorf("ParseSRD(%q) = %d, %v", in, len(eds), err)
		}
	}
	if _, err := ParseSRD("5.0"); err == nil {
		t.Error("ParseSRD(5.0) succeeded")
	}
}

func TestSRDFlag(t *testing.T) {
	for _, tc := range []struct {
		data map[string]any
		in   bool
		name string
	}{
		{map[string]any{"srd": true}, true, ""},
		{map[string]any{"srd": "Arcane Hand"}, true, "Arcane Hand"},
		{map[string]any{"inherits": map[string]any{"srd": true}}, true, ""},
		{map[string]any{"srd52": true}, false, ""},
		{map[string]any{}, false, ""},
	} {
		in, name := srdFlag(&RawEntity{Data: tc.data}, "srd")
		if in != tc.in || name != tc.name {
			t.Errorf("srdFlag(%v) = %v, %q", tc.data, in, name)
		}
	}
	parent := model.Ref{Kind: model.KindMonster, Name: "Balor", Source: "MM"}
	if in, _ := srdFlag(&RawEntity{Data: map[string]any{"srd": true}, VersionOf: &parent}, "srd"); in {
		t.Error("a _versions variant counts as SRD")
	}
}
