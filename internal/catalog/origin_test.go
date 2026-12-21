package catalog

import (
	"time"

	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/model"
	"tntui/internal/pack"
)

func writeManifest(t *testing.T, dir string, m pack.Manifest, rows ...pack.IndexRow) {
	t.Helper()
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := w.AddEntity(r, body{Name: r.Name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.WriteFile(filepath.Join(dir, m.ID+".pack")); err != nil {
		t.Fatal(err)
	}
}

// T65: a homebrew pack's sources are in the homebrew group whatever the
// pack says, sort after official ones, and badge with their abbreviation.
func TestHomebrewSources(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, pack.Manifest{ID: "MM", Sources: []model.SourceInfo{{ID: "MM", Name: "Monster Manual", Group: "core", Kind: model.SourceRulebook}}},
		mon("Goblin", "MM"))
	writeManifest(t, dir, pack.Manifest{ID: "AaBrew", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "AaBrew", Name: "Aaron's Bestiary", Abbrev: "AB", Group: "core", Kind: model.SourceRulebook}}},
		mon("Goblin King", "AaBrew"))
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	top := c.TopSources()
	if len(top) != 2 || top[0].ID != "MM" || top[1].ID != "AaBrew" || !top[1].Homebrew() || top[0].Homebrew() {
		t.Errorf("top sources %+v", top)
	}
	if got := c.SourceBadge("AaBrew") + " " + c.SourceBadge("MM"); got != "AB MM'14" {
		t.Errorf("badges %q", got)
	}
}

// T65: a new pack id must be well formed and new.
func TestCheckNewPackID(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, pack.Manifest{ID: "TftYP", Sources: []model.SourceInfo{{ID: "TftYP-AtG", Name: "Against the Giants"}}})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	known := func(id string) bool { return strings.EqualFold(id, "XGE") }
	for id, want := range map[string]string{
		"MyBrew":    "",
		"my_brew-2": "",
		"tftyp":     "taken by TftYP.pack",
		"TFTYP-ATG": "the id of source Against the Giants",
		"xge":       "a published source",
		"":          "use letters",
		"a b":       "use letters",
		"-x":        "use letters",
		"../evil":   "use letters",
	} {
		err := c.CheckNewPackID(id, known)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: %v", id, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: got %v, want %q", id, err, want)
		}
	}
}

// T73: a homebrew version of a book's entry is the default of its group
// while "my versions first" is on, and the book's when it's off.
func TestPreferMine(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, pack.Manifest{ID: "MM", Sources: []model.SourceInfo{{ID: "MM", Name: "Monster Manual", Group: "core", Kind: model.SourceRulebook}}},
		mon("Goblin", "MM"))
	mine := mon("Goblin", "Brew")
	mine.SameAs = []model.Ref{{Kind: model.KindMonster, Name: "Goblin", Source: "MM"}}
	writeManifest(t, dir, pack.Manifest{ID: "Brew", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Bob's Book", Kind: model.SourceAdventure}}}, mine)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	book, _ := c.Resolve(model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "MM"})
	g := c.GroupOf(book)
	def := func() string {
		id, _ := c.Default(g)
		return c.Entity(id).Row.Source
	}
	if len(c.Group(g)) != 2 || !c.PreferMine() || def() != "Brew" {
		t.Errorf("group %v, prefer mine %v, default %s", c.Group(g), c.PreferMine(), def())
	}
	c.SetPreferMine(false)
	if def() != "MM" {
		t.Errorf("book first: default %s", def())
	}
	fresh, err := c.Reload(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	fresh.CopyFilter(c)
	if fresh.PreferMine() {
		t.Error("a reload forgot book first")
	}
}

// T76: a pack imported from someone's 5etools homebrew isn't the user's,
// and the book's version comes before it, however new it is.
func TestImportedHomebrewAfterBooks(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, pack.Manifest{ID: "MM", Sources: []model.SourceInfo{{ID: "MM", Name: "Monster Manual", Group: "core", Kind: model.SourceRulebook,
		Published: time.Date(2014, 9, 30, 0, 0, 0, 0, time.UTC)}}}, mon("Goblin", "MM"))
	theirs := mon("Goblin", "Bog")
	theirs.SameAs = []model.Ref{{Kind: model.KindMonster, Name: "Goblin", Source: "MM"}}
	writeManifest(t, dir, pack.Manifest{ID: "Bog", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByImport,
		Sources: []model.SourceInfo{{ID: "Bog", Name: "Creatures of the Bog", Kind: model.SourceRulebook,
			Published: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}}}, theirs)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	book, _ := c.Resolve(model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "MM"})
	imported, _ := c.Resolve(model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "Bog"})
	if c.Mine(imported) {
		t.Error("an imported pack counts as the user's")
	}
	for _, mine := range []bool{true, false} {
		c.SetPreferMine(mine)
		if id, _ := c.Default(c.GroupOf(book)); id != book {
			t.Errorf("prefer mine %v: default %s", mine, c.Entity(id).Row.Source)
		}
	}
}
