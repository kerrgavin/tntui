package textpack

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

// T86: encounters and their tables survive the store and the YAML export,
// and their rows get the facets lists and filters use.
func TestEncounterRoundTrip(t *testing.T) {
	m := pack.Manifest{ID: "Brew", Name: "Brew", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Brew", Abbrev: "Brew", Kind: model.SourceRulebook}}}
	mon := func(n string) model.Ref { return model.Ref{Kind: model.KindMonster, Name: n, Source: "MM"} }
	enc := &body.Encounter{Name: "Cave Mouth", Source: "Brew", Location: "Chapter 2 / Goblin Caves", Rules: "2014",
		Level: 3, Characters: 5, Difficulty: "hard",
		Creatures: []body.EncounterCreature{{Monster: mon("Goblin Boss")}, {Monster: mon("Goblin"), Count: "3d6", Note: "on the ledge"}},
		Setup:     entries.Nodes{entries.Text("A {@condition prone} guard snores.")}, Tags: []string{"Ambush"}}
	tbl := &body.EncounterTable{Name: "Hills", Source: "Brew", Environments: []string{"hill"}, LevelMin: 5, LevelMax: 7, Dice: "d12 + d8",
		Rows: []body.EncounterRow{{Min: 2, Max: 10, Text: "1 {@creature goblin boss} with {@b {@dice 3d6} {@creature goblin||goblins}}"},
			{Min: 11, Max: 20, Text: "See {@encounter Cave Mouth|Brew}.", Attitude: "{@dice 1d12}"}}, Footnotes: []string{"Roll at dusk."}}

	dir := t.TempDir()
	from := filepath.Join(dir, "a.pack")
	p, err := store.Create(from, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []store.Entity{
		{Row: pack.IndexRow{Kind: model.KindEncounter, Name: enc.Name, Source: "Brew"}, Body: enc},
		{Row: pack.IndexRow{Kind: model.KindEncounterTable, Name: tbl.Name, Source: "Brew"}, Body: tbl}} {
		if err := p.Put(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	p, err = store.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	facets := map[string][]string{}
	for _, e := range p.Entities() {
		for _, f := range e.Row.Facets {
			facets[e.Row.Kind.String()+" "+f.Key] = f.Values
		}
	}
	for k, want := range map[string][]string{
		"encounter creature": {"goblin boss", "goblin"}, "encounter level": {"3"}, "encounter rules": {"2014"},
		"encounter difficulty": {"hard"}, "encounter location": {"chapter 2 / goblin caves"}, "encounter tags": {"ambush"},
		"encountertable creature": {"goblin boss", "goblin"}, "encountertable level": {"5", "6", "7"}, "encountertable env": {"hill"},
	} {
		if !slices.Equal(facets[k], want) {
			t.Errorf("%s: %q, want %q", k, facets[k], want)
		}
	}

	var buf bytes.Buffer
	if err := Export(&buf, p.Manifest, p.Entities(), ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	f, ps := Read("a.yaml", buf.Bytes())
	if len(ps) > 0 {
		t.Fatalf("%v\n%s", ps, buf.String())
	}
	to := filepath.Join(dir, "b.pack")
	q, err := store.Create(to, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, ps := Apply(q, f, Options{}); len(ps) > 0 {
		t.Fatalf("%v", ps)
	}
	if n := q.Len(); n != 2 {
		t.Fatalf("%d entries", n)
	}
	if err := q.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	compare(t, from, to)
}
