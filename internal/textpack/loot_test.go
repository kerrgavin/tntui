package textpack

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

// T93: loot tables survive the store and the YAML export, get the facets
// lists and filters use, and their rows link to items and other tables.
func TestLootRoundTrip(t *testing.T) {
	m := pack.Manifest{ID: "Brew", Name: "Brew", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Brew", Abbrev: "Brew", Kind: model.SourceRulebook}}}
	hoard := &body.LootTable{Name: "Dragon's Pile", Source: "Brew", Page: 3, Group: "hoard", CRMin: 0, CRMax: 4,
		Always: []string{"6d6 × 100 cp, 3d6 × 100 sp"}, Dice: "d100", Footnotes: []string{"Roll once."}, Tags: []string{"Dragons"},
		Rows: []body.LootRow{{Min: 1, Max: 6, Text: "Nothing else"},
			{Min: 7, Max: 100, Text: "A {@item Bag of Holding|DMG} and {@item potion of healing|dmg|two potions}; roll {@dice 1d4} times on {@lootTable Shinies|Brew}"}}}
	shinies := &body.LootTable{Name: "Shinies", Source: "Brew", Group: "magic items", LevelMin: 1, LevelMax: 4, Dice: "d4",
		Rows: []body.LootRow{{Min: 1, Max: 4, Text: "{@item Bag of Holding|DMG}"}}}
	coins := &body.LootTable{Name: "Pocket Change", Source: "Brew", Group: "individual", CRMin: 17, CRMax: 30, Always: []string{"2d6 × 1,000 gp"}}

	dir := t.TempDir()
	from := filepath.Join(dir, "a.pack")
	p, err := store.Create(from, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*body.LootTable{hoard, shinies, coins} {
		if err := p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindLootTable, Name: b.Name, Source: "Brew"}, Body: b}); err != nil {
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
			facets[e.Row.Name+" "+f.Key] = f.Values
		}
	}
	for k, want := range map[string][]string{
		"Dragon's Pile group": {"hoard"}, "Dragon's Pile cr": {"0", "1/8", "1/4", "1/2", "1", "2", "3", "4"},
		"Dragon's Pile item": {"bag of holding", "potion of healing"}, "Dragon's Pile tags": {"dragons"},
		"Shinies level": {"1", "2", "3", "4"}, "Shinies group": {"magic items"},
		"Pocket Change cr": {"17", "18", "19", "20", "21", "22", "23", "24", "25", "26", "27", "28", "29", "30"},
	} {
		if !slices.Equal(facets[k], want) {
			t.Errorf("%s: %q, want %q", k, facets[k], want)
		}
	}
	if got := markup.Refs(hoard.Rows[1].Text, model.KindLootTable); len(got) != 1 || got[0] != (model.Ref{Kind: model.KindLootTable, Name: "Shinies", Source: "Brew"}) {
		t.Errorf("the row's table links: %v", got)
	}
	for b, want := range map[*body.LootTable]string{hoard: "0–4", coins: "17+", shinies: ""} {
		if got := b.Challenge(); got != want {
			t.Errorf("%s: challenge %q, want %q", b.Name, got, want)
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
	if n := q.Len(); n != 3 {
		t.Fatalf("%d entries", n)
	}
	if err := q.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	compare(t, from, to)
}
