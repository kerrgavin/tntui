package main

import (
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/testutil"
)

// T76 acceptance: a 5etools homebrew file with monsters and spells imports
// with 0 problems and loads in the catalog the app uses. A _copy of a
// book's monster resolves against the 5etools data.
func TestImport5etools(t *testing.T) {
	data := testutil.DataDir(t)
	dir := t.TempDir()
	out := runOK(t, "import-5etools", "testdata/homebrew.json", "--out", dir, "--data", data)
	if !strings.Contains(out, "BogBrew.pack: 2 monster, 1 spell, 2 encountertable") || !strings.Contains(out, "0 problems") {
		t.Fatalf("import:\n%s", out)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	frog, ok := cat.Resolve(model.Ref{Kind: model.KindMonster, Name: "Bog Frog", Source: "BogBrew"})
	if !ok {
		t.Fatal("no Bog Frog")
	}
	e := cat.Entity(frog)
	if m := e.Pack.Manifest; m.CreatedBy != pack.CreatedByImport || !m.Homebrew() || !m.IsLocked() || cat.Mine(frog) {
		t.Errorf("manifest %+v", m)
	}
	if e.Row.Edition != model.EditionClassic || cat.SourceBadge("BogBrew") != "BOG" {
		t.Errorf("row %+v, badge %s", e.Row, cat.SourceBadge("BogBrew"))
	}
	var m body.Monster
	if err := cat.Body(frog, &m); err != nil {
		t.Fatal(err)
	}
	var traits []string
	for _, tr := range m.Traits {
		if e, ok := tr.(entries.Entries); ok {
			traits = append(traits, e.Name)
		}
	}
	if strings.Join(traits, ",") != "Amphibious,Standing Leap,Bog Born" || m.CR == nil || m.CR.CR != "1/4" {
		t.Errorf("Bog Frog: traits %v, CR %+v", traits, m.CR)
	}
	gas, ok := cat.Resolve(model.Ref{Kind: model.KindSpell, Name: "Swamp Gas", Source: "BogBrew"})
	if !ok {
		t.Fatal("no Swamp Gas")
	}
	var sp body.Spell
	if err := cat.Body(gas, &sp); err != nil {
		t.Fatal(err)
	}
	if len(sp.Classes) != 2 || sp.Classes[0].Name != "Druid" {
		t.Errorf("Swamp Gas classes %+v", sp.Classes)
	}

	// Its encounter tables come in too, one entry each (T87).
	for name, rows := range map[string]int{"Bog Encounters (Levels 1–4)": 2, "Bog Encounters (Levels 5–10)": 1} {
		id, ok := cat.Resolve(model.Ref{Kind: model.KindEncounterTable, Name: name, Source: "BogBrew"})
		var tb body.EncounterTable
		if !ok || cat.Body(id, &tb) != nil || len(tb.Rows) != rows || tb.Rows[len(tb.Rows)-1].Max != 100 {
			t.Errorf("%s: %v, %+v", name, ok, tb)
		}
	}

	// Importing again replaces the pack; a pack it didn't import is kept.
	runOK(t, "import-5etools", "testdata/homebrew.json", "--out", dir, "--data", data)
	other := t.TempDir()
	runOK(t, "new", "BogBrew", "--dir", other, "--name", "Mine", "--edition", "2014", "--data", other)
	if e := runErr(t, "import-5etools", "testdata/homebrew.json", "--out", other, "--data", data); !strings.Contains(e, "not overwriting") {
		t.Errorf("clash: %s", e)
	}
}

// T76: without the 5etools data, entries copied from the books are
// reported and skipped, and the rest imports.
func TestImport5etoolsNoData(t *testing.T) {
	dir := t.TempDir()
	out := runOK(t, "import-5etools", "testdata/homebrew.json", "--out", dir, "--data", "")
	for _, want := range []string{"BogBrew.pack: 1 monster, 1 spell", "Bog Frog|BogBrew: _copy target Giant Frog|MM not found", "2 problems"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
}
