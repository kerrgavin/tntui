package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
)

const threeSpells = `# Three spells for Bob's Bestiary, typed by hand.
spell:
  - name: Zap
    level: 1
    school: V
    time: [{number: 1, unit: action}]
    range: {type: point, distance: feet, amount: 60}
    components: {v: true, s: true}
    duration: [{type: instant}]
    entries: |
      A bolt of light strikes a creature you can see within range. It takes {@damage 2d6} Radiant
      damage.

      **Overload.** If you roll a 6, the bolt arcs to another creature.
    tags: [playtest]
  - name: Fizzle
    level: 0
    school: T
    time: [{number: 1, unit: bonus}]
    range: {type: point, distance: self}
    components: {s: true}
    duration: [{type: timed, amount: 1, unit: round}]
    entries: A weaker {@spell Zap|Brew}. It deals no damage.
  - name: Spark Ward
    level: 2
    school: A
    time: [{number: 1, unit: reaction, condition: "when you take lightning damage"}]
    range: {type: point, distance: self}
    components: {v: true}
    duration: [{type: instant}]
    entries: |
      - You take half the damage.
      - The next {@spell Zap|Brew} you cast deals {@damage 1d6} extra damage.
`

// T75 acceptance: a hand-written file of 3 spells imports into a pack and
// loads in the catalog the app uses; export reads back the same.
func TestImportHandWritten(t *testing.T) {
	dir := t.TempDir()
	writeTestPack(t, dir)
	runOK(t, "new", "Brew", "--dir", dir, "--name", "Bob's Bestiary", "--abbrev", "BB", "--edition", "2024", "--data", dir)
	file := filepath.Join(dir, "spells.yaml")
	if err := os.WriteFile(file, []byte(threeSpells), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := runOK(t, "import", file, "--dir", dir, "--into", "Brew"); !strings.Contains(out, "imported 3 entries into") {
		t.Errorf("import: %s", out)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	id, ok := cat.Resolve(model.Ref{Kind: model.KindSpell, Name: "Zap", Source: "Brew"})
	if !ok {
		t.Fatal("Zap isn't in the catalog")
	}
	var zap body.Spell
	if err := cat.Body(id, &zap); err != nil {
		t.Fatal(err)
	}
	if len(zap.Entries) != 2 || cat.Entity(id).Row.Edition != model.EditionOne || len(zap.Tags) != 1 {
		t.Errorf("Zap: %+v, row %+v", zap, cat.Entity(id).Row)
	}
	if f := cat.Entity(id).Row.Facet("level"); len(f) != 1 || f[0] != "1" {
		t.Errorf("level facet %v", f)
	}

	// Export, change the file, import it again: the changed spell replaces the old.
	out := runOK(t, "export", "Brew", "--dir", dir)
	for _, want := range []string{"pack:\n  id: Brew", "spell:\n  - name: Fizzle", "entries: A weaker {@spell Zap|Brew}.", "**Overload.** If you roll"} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %q:\n%s", want, out)
		}
	}
	out = strings.Replace(out, "A weaker {@spell Zap|Brew}.", "A feeble {@spell Zap|Brew}.", 1)
	if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	runOK(t, "import", file, "--dir", dir) // into the file's pack: Brew
	if got := runOK(t, "export", "Brew", "--dir", dir, "--kind", "spell", "--json"); !strings.Contains(got, `"A feeble {@spell Zap|Brew}. It deals no damage."`) ||
		strings.Count(got, `"source": "Brew"`) != 3 {
		t.Errorf("after reimport:\n%s", got)
	}
}

// T75 acceptance: problems name the file, line and field, and nothing is
// imported.
func TestImportProblems(t *testing.T) {
	dir := t.TempDir()
	writeTestPack(t, dir)
	runOK(t, "new", "Brew", "--dir", dir, "--name", "Bob's Bestiary", "--edition", "2024", "--data", dir)
	file := filepath.Join(dir, "bad.yaml")
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Types and unknown fields, found while reading.
	write(strings.Replace(strings.Replace(threeSpells, "level: 2", "level: two", 1), "school: T", "scool: T", 1))
	e := runErr(t, "import", file, "--dir", dir, "--into", "Brew")
	for _, want := range []string{file + ":18: spell Fizzle: scool: unknown field", file + ":25: spell Spark Ward: level: want a whole number, not \"two\"", "2 problems; nothing imported"} {
		if !strings.Contains(e, want) {
			t.Errorf("lacks %q:\n%s", want, e)
		}
	}
	// Entries text, at its own line.
	write(strings.Replace(threeSpells, "      - The next", "        - The next", 1))
	if e = runErr(t, "import", file, "--dir", dir, "--into", "Brew"); !strings.Contains(e, file+":33: spell Spark Ward: entries: unexpected indentation") {
		t.Errorf("entries text:\n%s", e)
	}
	// Values and links, found when checking.
	write(strings.NewReplacer("school: V", "school: Q", "The next {@spell Zap|Brew}", "The next {@spell Zorp|Brew}").Replace(threeSpells))
	e = runErr(t, "import", file, "--dir", dir, "--into", "Brew")
	for _, want := range []string{file + ":5: spell Zap: school: \"Q\" isn't one of", file + ":31: spell Spark Ward: entries[0].items[1]: {@spell Zorp|Brew} doesn't lead"} {
		if !strings.Contains(e, want) {
			t.Errorf("lacks %q:\n%s", want, e)
		}
	}
	if out := runOK(t, "export", "Brew", "--dir", dir); strings.Contains(out, "spell:") {
		t.Errorf("something was imported:\n%s", out)
	}
	// A locked pack is refused.
	runOK(t, "lock", "Brew", "--dir", dir)
	write(threeSpells)
	if e = runErr(t, "import", file, "--dir", dir, "--into", "Brew"); !strings.Contains(e, "locked") {
		t.Errorf("locked: %s", e)
	}
}

// Whoever imports somebody's pack hears that it has scripts, and a broken
// one is refused.
func TestImportScripts(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "new", "Brew", "--name", "Brew", "--edition", "2024", "--dir", dir)
	file := filepath.Join(dir, "brew.yaml")
	write := func(name, script string) {
		text := "feat:\n  - name: " + name + "\n    source: Brew\n    entries: You glow.\n    script: |\n      " + script + "\n"
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Glow", `function character.sheet(c) c:bonus("ac", 1) end`)
	if out := runOK(t, "import", file, "--dir", dir, "--into", "Brew"); !strings.Contains(out, "1 of them has a script") || !strings.Contains(out, "-no-scripts") {
		t.Errorf("not said:\n%s", out)
	}
	write("Dull", "-- Nothing the sheet counts.")
	if out := runOK(t, "import", file, "--dir", dir, "--into", "Brew"); strings.Contains(out, "script") {
		t.Errorf("a comment is a script:\n%s", out)
	}
	write("Broken", "function character.shet(c) end")
	if e := runErr(t, "import", file, "--dir", dir, "--into", "Brew"); !strings.Contains(e, "there's no character.shet to define") {
		t.Errorf("not refused:\n%s", e)
	}
}
