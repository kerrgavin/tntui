package contexts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/tui"
)

// encounterDir is the full packs with a homebrew pack, "Camp" (2024 rules),
// holding encounters.
func encounterDir(tb testing.TB, es ...*body.Encounter) string {
	tb.Helper()
	dir := tb.TempDir()
	full := packsDir(tb)
	files, err := filepath.Glob(filepath.Join(full, "*.pack"))
	if err != nil {
		tb.Fatal(err)
	}
	for _, f := range files {
		if err := os.Symlink(f, filepath.Join(dir, filepath.Base(f))); err != nil {
			tb.Fatal(err)
		}
	}
	m := pack.Manifest{ID: "Camp", Name: "My Campaign", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByApp, SchemaVersion: schema.Version,
		Sources: []model.SourceInfo{{ID: "Camp", Name: "My Campaign", Abbrev: "CAMP", Kind: model.SourceRulebook, Edition: model.EditionOne}}}
	m.SetLocked(false)
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		tb.Fatal(err)
	}
	for _, e := range es {
		e.Source = "Camp"
		row := pack.IndexRow{Kind: model.KindEncounter, Name: e.Name, Source: "Camp", Edition: model.EditionOne}
		schema.Index(&row, e)
		if err := w.AddEntity(row, e); err != nil {
			tb.Fatal(err)
		}
	}
	if err := w.WriteFile(filepath.Join(dir, "Camp.pack")); err != nil {
		tb.Fatal(err)
	}
	return dir
}

func creature(name, source, count, note string) body.EncounterCreature {
	return body.EncounterCreature{Monster: model.Ref{Kind: model.KindMonster, Name: name, Source: source}, Count: count, Note: note}
}

func goblinCave() *body.Encounter {
	return &body.Encounter{Name: "Cave Mouth", Location: "Chapter 2 / Goblin Caves", Rules: "2014", Level: 5, Characters: 4,
		Creatures: []body.EncounterCreature{creature("Goblin Boss", "MM", "", "on the ledge"), creature("Goblin", "MM", "11", "")},
		Setup:     entries.Nodes{entries.Text("The stream runs out of a cave. The goblins know {@spell fog cloud|phb}.")},
		Tactics:   entries.Nodes{entries.Text("The boss hides behind the others.")}}
}

func newEncounters(tb testing.TB, w, h int, es ...*body.Encounter) (*tui.App, *Encounters) {
	tb.Helper()
	a := appFrom(envFrom(tb, encounterDir(tb, es...)), w, h)
	typeKeys(a, ":encounters", "enter")
	return a, a.Context().(*Encounters)
}

// T89 acceptance: of a Goblin Boss and 11 Goblins, the stat block beside the
// notes is the one highlighted.
func TestEncountersRun(t *testing.T) {
	a, c := newEncounters(t, 160, 60, goblinCave(),
		&body.Encounter{Name: "Empty Room", Location: "Chapter 10 / Crypt"},
		&body.Encounter{Name: "On the Road"},
		&body.Encounter{Name: "Ambush", Location: "Chapter 2 / Goblin Caves", Level: 3, Difficulty: "low",
			Creatures: []body.EncounterCreature{creature("Ogre", "XMM", "3", "")}})
	scr := screen(a)
	// By location, "Chapter 2" before "Chapter 10"; those without one first.
	var order []string
	for _, l := range strings.Split(scr, "\n") {
		for _, n := range []string{"On the Road", "Chapter 2 / Goblin Caves", "Ambush", "Cave Mouth", "Chapter 10 / Crypt", "Empty Room"} {
			if strings.HasPrefix(l, "│"+n+" ") {
				order = append(order, n)
			}
		}
	}
	if got := strings.Join(order, ", "); got != "On the Road, Chapter 2 / Goblin Caves, Ambush, Cave Mouth, Chapter 10 / Crypt, Empty Room" {
		t.Errorf("list: %s\n%s", got, scr)
	}
	typeKeys(a, "j", "j", "enter")
	scr = screen(a)
	screenHas(t, scr, " encounters › Cave Mouth │", "Rules 2014", "Built for 4 characters of level 5",
		"Difficulty Medium (calculated)", "XP 750 · adjusted 2,250 (×3 for 12 monsters)", " 1  Goblin Boss MM'14 · CR 1 · 200 XP · on the ledge",
		"11  Goblin MM'14 · CR 1/4 · 50 XP", "Setup ──", "[fog cloud]", "Tactics ──",
		"4 Goblin Boss · MM'14 p166 ⧉2 · 1 of 2", "Redirect Attack.")
	one := func(has, not string) {
		t.Helper()
		scr := screen(a)
		if n := strings.Count(scr, "Nimble Escape."); n != 1 || !strings.Contains(scr, has) || strings.Contains(scr, not) {
			t.Errorf("want only %q (%d stat blocks):\n%s", has, n, scr)
		}
	}
	one("Redirect Attack.", "Challenge 1/4")
	typeKeys(a, "j")
	screenHas(t, screen(a), "4 Goblin ×11 · MM'14 p166 · 2 of 2")
	one("Challenge 1/4", "Redirect Attack.")
	// The next one starts from its top, however far down the last one was.
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 18})
	typeKeys(a, "enter", "jjjjj")
	if a.Focused() != "detail" || c.blocks.pager.Offset() == 0 {
		t.Errorf("enter, j: pane %s, offset %d", a.Focused(), c.blocks.pager.Offset())
	}
	screenHas(t, screen(a), " encounters › Cave Mouth › Goblin │")
	typeKeys(a, "n") // around to the first
	screenHas(t, screen(a), " encounters › Cave Mouth › Goblin Boss │", "Armor Class 17")
	typeKeys(a, "N", "N", "esc")
	if c.sel != 0 || a.Focused() != "encounter" {
		t.Errorf("N, N, esc: creature %d in %s", c.sel, a.Focused())
	}
	// Past the last creature, j scrolls the notes, and k comes back up.
	typeKeys(a, "jjjjjjjjjj")
	screenHas(t, screen(a), "The boss hides behind the others.")
	typeKeys(a, "kkkkkkkkkkkkk")
	if c.sel != 0 || c.card.Offset() != 0 {
		t.Errorf("k back up: creature %d, offset %d", c.sel, c.card.Offset())
	}
	// A link in the notes is followed, and esc comes back.
	typeKeys(a, "jjjjjjjjjj", "]", "enter")
	if a.Context().Name() != "spells" {
		t.Fatalf("followed a link to %s", a.Context().Name())
	}
	typeKeys(a, "esc")
	if a.Context().Name() != "encounters" || a.Focused() != "encounter" || c.enc.e.Name != "Cave Mouth" {
		t.Errorf("back in %s %s on %s", a.Context().Name(), a.Focused(), c.enc.e.Name)
	}
}

func TestEncountersFilters(t *testing.T) {
	_, c := newEncounters(t, 160, 40, goblinCave(),
		&body.Encounter{Name: "Ambush", Location: "Chapter 2 / Road", Level: 3, Difficulty: "low", Tags: []string{"undead"},
			Creatures: []body.EncounterCreature{creature("Ogre", "XMM", "3", "")}},
		&body.Encounter{Name: "Lost", Creatures: []body.EncounterCreature{creature("Nobody", "Gone", "2", "")}})
	for filter, want := range map[string]string{
		"":                  "Lost; Cave Mouth; Ambush",
		"loc:cave":          "Cave Mouth",
		"location:chapter":  "Cave Mouth; Ambush",
		"level:3":           "Ambush",
		"difficulty:medium": "Cave Mouth", // worked out
		"difficulty:low":    "Ambush",     // the user's
		"-difficulty:low":   "Lost; Cave Mouth",
		"has:boss":          "Cave Mouth",
		"#undead":           "Ambush",
		"amb":               "Ambush",
	} {
		rs, _ := c.search(filter)
		var got []string
		for _, r := range rs {
			got = append(got, c.env.Catalog.Entity(r.Entity).Row.Name)
		}
		if s := strings.Join(got, "; "); s != want {
			t.Errorf("%q: %s, want %s", filter, s, want)
		}
	}
	// A monster whose book isn't loaded is named, and left out of the XP.
	id, _ := c.env.Catalog.Resolve(model.Ref{Kind: model.KindEncounter, Name: "Lost", Source: "Camp"})
	i := c.info(id)
	doc, _ := c.env.Renderer.EncounterCard(i.e, i.info, 70)
	c.b.Focus(model.Ref{Kind: model.KindEncounter, Name: "Lost", Source: "Camp"})
	if s := c.View("detail", 80, 10, true); !strings.Contains(s, "Its stat block is in Gone") {
		t.Errorf("stat block: %s", s)
	}
	if s := doc.Plain(); !strings.Contains(s, "2  Nobody Gone · not in the packs loaded") || !strings.Contains(s, "Not in the XP Nobody") {
		t.Errorf("card:\n%s", s)
	}
}

// T89 acceptance: an encounter is made in the app, its XP follows the
// rules, an overridden difficulty stays and can be cleared.
func TestEditorEncounter(t *testing.T) {
	a := appFrom(envFrom(t, encounterDir(t)), 170, 50)
	reloadable(a)
	typeKeys(a, ":encounters", "enter")
	screenHas(t, screen(a), "No encounters yet.", ":new encounter")
	typeKeys(a, ":new encounter", "enter")
	screenHas(t, screen(a), "New encounter", "(2024, like the pack)", "(needs a level and creatures worth XP)")
	setField(t, a, "Name", "Cave Mouth")
	setField(t, a, "Location", "Chapter 2 / Goblin Caves")
	setField(t, a, "Built for level", "5")
	field(t, a, "Creatures")
	typeKeys(a, "enter", "goblin boss") // straight to choosing a monster
	screenHas(t, screen(a), "Goblin Boss (MM'25, MM'14) · CR 1")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "(MM'25 · CR 1 · 200 XP)")
	typeKeys(a, "o", "goblin warrior", "enter", "j", "enter", "11", "enter")
	screenHas(t, screen(a), "11  Goblin Warrior MM'25", "XP 750", "Difficulty Low (calculated)")

	// The rules change the labels and the XP line, not the monsters.
	pick := func(label, option string) {
		t.Helper()
		field(t, a, label)
		typeKeys(a, "enter", "k", "k", "k", "k", "k", "k") // it opens on the current value
		for range 8 {
			if strings.Contains(screen(a), "▸ "+option) {
				break
			}
			typeKeys(a, "j")
		}
		typeKeys(a, "enter")
	}
	pick("Rules", "2014 rules")
	screenHas(t, screen(a), "Rules 2014", "XP 750 · adjusted 2,250 (×3 for 12 monsters)", "Difficulty Medium (calculated)", "Goblin Warrior MM'25")
	// v on a creature takes its other printing.
	field(t, a, "Creatures")
	typeKeys(a, "j", "j", "v")
	screenHas(t, screen(a), "(MM'14 · CR 1 · 200 XP)", "Goblin Boss MM'14")
	pick("Difficulty", "Deadly")
	screenHas(t, screen(a), "Difficulty Deadly (yours; calculated Medium)")
	// Your word for it stays when the rules change, though 2024 has no
	// "deadly" of its own.
	pick("Rules", "2024 rules")
	screenHas(t, screen(a), "Difficulty Deadly (yours; calculated Low)")
	pick("Rules", "2014 rules")
	ctrlS(a)
	if a.Context().Name() != "encounters" {
		t.Fatalf("saved into %s\n%s", a.Context().Name(), screen(a))
	}
	screenHas(t, screen(a), " encounters › Cave Mouth │", "Difficulty Deadly (yours; calculated Medium)", "4 Goblin Boss · MM'14 p166")
	c := a.Context().(*Encounters)
	if ed := c.env.Catalog.Entity(c.id).Row.Edition; ed != model.EditionClassic {
		t.Errorf("its edition is %s", ed.Label())
	}

	ctrlE(a)
	field(t, a, "Difficulty")
	typeKeys(a, "x")
	field(t, a, "Rules")
	typeKeys(a, "x")
	ctrlS(a)
	screenHas(t, screen(a), "Rules 2024", "Difficulty Low (calculated)")
	c = a.Context().(*Encounters)
	if ed := c.env.Catalog.Entity(c.id).Row.Edition; ed != model.EditionOne {
		t.Errorf("after clearing the rules its edition is %s", ed.Label())
	}

	// One with no creatures saves and reads well; its location is offered.
	typeKeys(a, ":new encounter", "enter")
	setField(t, a, "Name", "Empty Room")
	field(t, a, "Location")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Chapter 2 / Goblin Caves")
	typeKeys(a, "enter")
	ctrlS(a)
	screenHas(t, screen(a), " encounters › Empty Room │", "None.", "No creatures in it yet")

	// A creature without a monster can't be saved.
	ctrlE(a)
	field(t, a, "Creatures")
	typeKeys(a, "enter", "esc")
	ctrlS(a)
	screenHas(t, screen(a), "Edit encounter", "required")
}

// Copying keeps the rules an encounter follows.
func TestEditorCopyEncounter(t *testing.T) {
	a, _ := newEncounters(t, 160, 50, goblinCave())
	reloadable(a)
	typeKeys(a, ":copy", "enter")
	screenHas(t, screen(a), "Cave Mouth (copy)", "Rules 2014")
	ctrlS(a)
	screenHas(t, screen(a), " encounters › Cave Mouth (copy) │", "Rules 2014")
}

func TestNaturalCompare(t *testing.T) {
	want := []string{"", "Chapter 2", "Chapter 2 / B", "chapter 10", "Road"}
	for i := range want {
		for j := range want {
			if got := naturalCompare(want[i], want[j]); (got < 0) != (i < j) || (got == 0) != (i == j) {
				t.Errorf("%q vs %q: %d", want[i], want[j], got)
			}
		}
	}
}

// BenchmarkEncountersOpen: :encounters with 200 of them, XP and all.
func BenchmarkEncountersOpen(b *testing.B) {
	var es []*body.Encounter
	for i := range 200 {
		e := goblinCave()
		e.Name = fmt.Sprintf("Cave %d", i)
		es = append(es, e)
	}
	env := envFrom(b, encounterDir(b, es...))
	for b.Loop() {
		a := appFrom(env, 150, 40)
		typeKeys(a, ":encounters", "enter")
		a.Render()
	}
}
