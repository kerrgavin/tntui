package contexts

import (
	"os"
	"path/filepath"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// brewDir links the SRD 5.2 pack into a directory with a small homebrew
// pack, "Brew" (abbreviation BB), holding one monster.
func brewDir(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	if err := os.Symlink(filepath.Join(srdDir(tb), "SRD52.pack"), filepath.Join(dir, "SRD52.pack")); err != nil {
		tb.Fatal(err)
	}
	m := pack.Manifest{ID: "Brew", Name: "Bob's Bestiary", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByApp,
		SchemaVersion: schema.Version,
		Sources:       []model.SourceInfo{{ID: "Brew", Name: "Bob's Bestiary", Abbrev: "BB", Kind: model.SourceRulebook, Edition: model.EditionOne}}}
	m.SetLocked(false)
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		tb.Fatal(err)
	}
	b := body.Monster{Name: "Goblin Queen", Source: "Brew", Size: []string{"S"}, Type: body.CreatureType{Type: "fey"},
		Traits: entries.Nodes{entries.Entries{Name: "Regal", Children: entries.Nodes{entries.Text("The queen is regal.")}}}}
	row := pack.IndexRow{Kind: model.KindMonster, Name: b.Name, Source: "Brew", Edition: model.EditionOne}
	schema.Index(&row, &b)
	if err := w.AddEntity(row, &b); err != nil {
		tb.Fatal(err)
	}
	if err := w.WriteFile(filepath.Join(dir, "Brew.pack")); err != nil {
		tb.Fatal(err)
	}
	return dir
}

// T65 acceptance: homebrew sources appear in their own group in
// :sources, and badges show their abbreviation.
func TestHomebrewSourcesGroup(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 140, 40)
	typeKeys(a, "/goblin queen")
	screenHas(t, screen(a), "Goblin Queen", "BB")
	typeKeys(a, "esc", ":sources", "enter")
	screenHas(t, screen(a), "Rulebooks", "SRD5.2", "Homebrew", "[x] BB      Bob's Bestiary")
}

// T76: an imported 5etools homebrew pack is someone else's book: Ctrl-e
// offers your own version or a copy.
func TestEditorImportedPack(t *testing.T) {
	dir := brewDir(t)
	m := pack.Manifest{ID: "Bog", Name: "Creatures of the Bog", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByImport,
		SchemaVersion: schema.Version,
		Sources:       []model.SourceInfo{{ID: "Bog", Name: "Creatures of the Bog", Abbrev: "BOG", Kind: model.SourceRulebook, Edition: model.EditionClassic}}}
	m.SetLocked(true)
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		t.Fatal(err)
	}
	b := body.Monster{Name: "Bog Lurker", Source: "Bog", Size: []string{"M"}, Type: body.CreatureType{Type: "monstrosity"}}
	row := pack.IndexRow{Kind: model.KindMonster, Name: b.Name, Source: "Bog", Edition: model.EditionClassic}
	schema.Index(&row, &b)
	if err := w.AddEntity(row, &b); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFile(filepath.Join(dir, "Bog.pack")); err != nil {
		t.Fatal(err)
	}
	env := envFrom(t, dir)
	a := appFrom(env, 160, 50)
	typeKeys(a, "/bog lurker", "enter")
	ctrlE(a)
	screenHas(t, screen(a), "Bog Lurker is from BOG, imported homebrew. Make your own version",
		"Your version, in Bob's Bestiary (Brew)", "A new monster based on it")
}
