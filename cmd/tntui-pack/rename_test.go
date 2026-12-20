package main

import (
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

func putMonster(t *testing.T, dir, id, name, text string, sameAs ...model.Ref) {
	t.Helper()
	p, err := store.Open(filepath.Join(dir, id+".pack"))
	if err != nil {
		t.Fatal(err)
	}
	b := &body.Monster{Name: name, Source: id, Type: body.CreatureType{Type: "fey"},
		Traits: entries.Nodes{entries.Entries{Name: "Note", Children: entries.Nodes{entries.Text(text)}}}}
	if err := p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindMonster, Name: name, Source: id, SameAs: sameAs}, Body: b}); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
}

// T68 acceptance: renaming X → Y in pack A keeps links to X in pack B
// working and the version group intact; Y resolves too; the links are
// rewritten, and the report counts them.
func TestRenameKeepsLinks(t *testing.T) {
	dir := t.TempDir()
	writeTestPack(t, dir) // MM, with a Goblin
	for _, id := range []string{"Brew", "Lore"} {
		runOK(t, "new", id, "--dir", dir, "--name", id, "--edition", "2024", "--data", dir)
	}
	goblin := model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "MM"}
	putMonster(t, dir, "Brew", "Goblin Queen", "Rules {@creature Goblin|MM|goblins}.", goblin)
	putMonster(t, dir, "Brew", "Goblin Page", "Serves the {@creature Goblin Queen|Brew}.")
	putMonster(t, dir, "Lore", "Scout", "Spies for {@creature Goblin Queen|Brew|the queen}, see {@creature goblin queen|brew}.")
	old := model.Ref{Kind: model.KindMonster, Name: "Goblin Queen", Source: "Brew"}
	renamed := model.Ref{Kind: model.KindMonster, Name: "Goblin Empress", Source: "Brew"}

	// Without the rewrite, the old links still lead to her.
	runOK(t, "rename", "--dir", dir, "--no-links", "Brew", "monster", "Goblin Queen", "Goblin Empress")
	check := func(c *catalog.Catalog) {
		t.Helper()
		x, okX := c.Resolve(old)
		y, okY := c.Resolve(renamed)
		g, _ := c.Resolve(goblin)
		if !okX || !okY || x != y || c.Entity(x).Row.Name != "Goblin Empress" {
			t.Fatalf("resolve: old %v, new %v", okX, okY)
		}
		if c.GroupOf(x) != c.GroupOf(g) {
			t.Error("version group with the MM Goblin lost")
		}
	}
	c, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	check(c)
	c.Close()

	// Renaming again, with the rewrite: links by the ref name and by the
	// previous name both change.
	out := runOK(t, "rename", "--dir", dir, "Brew", "monster", "Goblin Empress", "Goblin Tsarina")
	if !strings.Contains(out, `its ref name stays "Goblin Queen"`) || !strings.Contains(out, "Updated 3 links in 2 packs: Brew.pack 1, Lore.pack 2") {
		t.Errorf("report:\n%s", out)
	}
	renamed.Name = "Goblin Tsarina"
	c, err = catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	x, ok := c.Resolve(old)
	if !ok || c.Entity(x).Row.Name != "Goblin Tsarina" {
		t.Fatal("old ref lost after the second rename")
	}
	scout, _ := c.Resolve(model.Ref{Kind: model.KindMonster, Name: "Scout", Source: "Lore"})
	var b body.Monster
	if err := c.Body(scout, &b); err != nil {
		t.Fatal(err)
	}
	text := entries.Print(b.Traits)
	if !strings.Contains(text, "{@creature Goblin Tsarina|Brew|the queen}, see {@creature Goblin Tsarina|brew}") {
		t.Errorf("Scout's text: %s", text)
	}
	if y, ok := c.Resolve(renamed); !ok || y != x {
		t.Error("new name doesn't resolve")
	}
	if out := runOK(t, "rename", "--dir", dir, "Brew", "monster", "Goblin Tsarina", "Goblin Tsarina II"); !strings.Contains(out, "Updated 3 links") {
		t.Errorf("third rename: %s", out)
	}
	if e := runErr(t, "rename", "--dir", dir, "Brew", "monster", "Nobody", "X"); !strings.Contains(e, `no monster named "Nobody"`) {
		t.Errorf("missing: %s", e)
	}
	if e := runErr(t, "rename", "--dir", dir, "MM", "monster", "Goblin", "Gob"); !strings.Contains(e, "locked") {
		t.Errorf("locked: %s", e)
	}
}
