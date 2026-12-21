package contexts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// T90 acceptance: how many of the books' rows say how many of everything
// they name. Going down means the reader got worse.
func TestFromTextBooks(t *testing.T) {
	env := envFrom(t, packsDir(t))
	rows, sure := 0, 0
	for i := range env.Catalog.Entities {
		id := catalog.EntityID(i)
		if env.Catalog.Entity(id).Row.Kind != model.KindEncounterTable {
			continue
		}
		var b body.EncounterTable
		if err := env.Catalog.Body(id, &b); err != nil {
			t.Fatal(err)
		}
		for _, r := range b.Rows {
			refs := markup.Refs(r.Text, model.KindMonster)
			if len(refs) == 0 {
				continue
			}
			cs, guessed := encounter.FromText(r.Text)
			named := map[string]bool{}
			for _, c := range cs {
				named[c.Monster.Key()] = true
				if _, _, ok := encounter.Average(c.Count); !ok {
					t.Errorf("%s %d: count %q", b.Name, r.Min, c.Count)
				}
			}
			if len(named) != len(refs) {
				t.Errorf("%s %d: %d creatures of %d: %s", b.Name, r.Min, len(named), len(refs), r.Text)
			}
			if rows++; len(guessed) == 0 {
				sure++
			}
		}
	}
	share := float64(sure) / float64(rows)
	t.Logf("%d of %d rows read without a guess: %.1f%%", sure, rows, share*100)
	if share < 0.96 {
		t.Errorf("only %.1f%% of rows read without a guess", share*100)
	}
}

func campEncounter(t *testing.T, dir, name string) (body.Encounter, bool) {
	t.Helper()
	p, err := store.Open(filepath.Join(dir, "Camp.pack"))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(model.Ref{Kind: model.KindEncounter, Name: name, Source: "Camp"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return body.Encounter{}, false
	}
	return *e.Body.(*body.Encounter), true
}

// refilter replaces the list's filter.
func refilter(a *tui.App, f string) {
	typeKeys(a, "/")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, f, "enter")
}

func counts(e body.Encounter) string {
	var out []string
	for _, c := range e.Creatures {
		out = append(out, strings.TrimSpace(c.Count+" "+c.Monster.Name+"|"+c.Monster.Source))
	}
	return strings.Join(out, ", ")
}

// T90 acceptance: adding monsters never leaves :monsters.
func TestAddMonsters(t *testing.T) {
	dir := encounterDir(t, goblinCave())
	a := appFrom(envFrom(t, dir), 150, 40)
	reloadable(a)
	typeKeys(a, ":monsters", "enter", "/goblin boss", "enter", "a")
	screenHas(t, screen(a), "Add Goblin Boss to which encounter?", "Cave Mouth · Chapter 2 / Goblin Caves (Camp)")
	typeKeys(a, "aqua", "esc") // the letters are the search's; esc adds nothing
	if a.Context().Name() != "monsters" || strings.Contains(screen(a), "which encounter") {
		t.Fatalf("esc left the question up\n%s", screen(a))
	}

	typeKeys(a, "a", "Road Ambush")
	screenHas(t, screen(a), "+ New encounter: Road Ambush")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Goblin Boss added to Road Ambush (1) · 200 XP", "A chooses another")
	typeKeys(a, "a", "a")
	screenHas(t, screen(a), "Goblin Boss added to Road Ambush (3) · 600 XP")
	// The printing shown is the one added.
	typeKeys(a, "v", "a")
	refilter(a, "ogre")
	typeKeys(a, "a")
	if a.Context().Name() != "monsters" {
		t.Fatalf("in %s", a.Context().Name())
	}
	e, _ := campEncounter(t, dir, "Road Ambush")
	if got := counts(e); got != "3 Goblin Boss|XMM, Goblin Boss|MM, Ogre|XMM" {
		t.Errorf("Road Ambush: %s", got)
	}

	// A picks another one, starting on the one in use.
	typeKeys(a, "A")
	screenHas(t, screen(a), "▸ Road Ambush (Camp)")
	typeKeys(a, "cave", "enter", "a")
	if e, _ := campEncounter(t, dir, "Cave Mouth"); counts(e) != "Goblin Boss|MM, 11 Goblin|MM, 2 Ogre|XMM" {
		t.Errorf("Cave Mouth: %s", counts(e))
	}

	// A run of adds is one backup: ~2~ is from before the first.
	p, err := store.Open(filepath.Join(dir, "Camp.pack") + ".~2~")
	if err != nil {
		t.Fatal(err)
	}
	if p.Len() != 1 {
		t.Errorf("the second backup has %d entries, want the pack as it was", p.Len())
	}
	if _, err := os.Stat(filepath.Join(dir, "Camp.pack") + ".~3~"); err == nil {
		t.Error("more backups than encounters added to")
	}

	// One that's gone is asked for again.
	typeKeys(a, ":encounters", "enter")
	p, _ = store.Open(filepath.Join(dir, "Camp.pack"))
	p.Delete(model.Ref{Kind: model.KindEncounter, Name: "Cave Mouth", Source: "Camp"})
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	typeKeys(a, ":monsters", "enter", "a")
	screenHas(t, screen(a), "not added to Cave Mouth: it's no longer in Camp.pack")
	if _, ok := campEncounter(t, dir, "Cave Mouth"); ok {
		t.Error("the deleted encounter came back")
	}
	typeKeys(a, "a")
	screenHas(t, screen(a), "to which encounter?")
}

// Holding the key down loses nothing, and the last message is the last add's.
func TestAddMonstersFast(t *testing.T) {
	dir := encounterDir(t, &body.Encounter{Name: "Horde"})
	a := appFrom(envFrom(t, dir), 150, 40)
	reloadable(a)
	typeKeys(a, ":monsters", "enter", "/goblin boss", "enter", "a", "enter")
	// Each key arrives before the reload the one before asked for is done.
	var cmds []tea.Cmd
	for range 10 {
		_, cmd := a.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		cmds = append(cmds, cmd)
	}
	var later []tea.Cmd
	for _, cmd := range cmds {
		if _, c := a.Update(cmd()); c != nil {
			later = append(later, c)
		}
	}
	if len(later) != 1 {
		t.Errorf("%d reloads started at once, want 1", len(later))
	}
	for len(later) > 0 {
		m := later[0]()
		later = later[1:]
		if b, ok := m.(tea.BatchMsg); ok {
			later = append(later, b...)
		} else if m != nil {
			if _, c := a.Update(m); c != nil {
				later = append(later, c)
			}
		}
	}
	screenHas(t, screen(a), "Goblin Boss added to Horde (11) · 2,200 XP")
	if e, _ := campEncounter(t, dir, "Horde"); counts(e) != "11 Goblin Boss|XMM" {
		t.Errorf("saved %s", counts(e))
	}
}

func TestAddMonstersNowhere(t *testing.T) {
	a := appFrom(envFrom(t, packsDir(t)), 150, 40)
	typeKeys(a, ":monsters", "enter", "a")
	screenHas(t, screen(a), "no unlocked homebrew pack", ":new pack")
}

// T90 acceptance: row 8 of XGE's forest table becomes 1 Goblin Boss and 3d6
// Goblins.
func TestEncounterFromRow(t *testing.T) {
	dir := encounterDir(t)
	// A second pack, so it asks which.
	m := pack.Manifest{ID: "Two", Name: "Second", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByApp, SchemaVersion: schema.Version,
		Sources: []model.SourceInfo{{ID: "Two", Name: "Second", Abbrev: "TWO", Kind: model.SourceRulebook, Edition: model.EditionClassic}}}
	m.SetLocked(false)
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFile(filepath.Join(dir, "Two.pack")); err != nil {
		t.Fatal(err)
	}
	a := appFrom(envFrom(t, dir), 170, 50)
	reloadable(a)
	typeKeys(a, ":tables", "enter", "/forest level:5", "enter", "a")
	screenHas(t, screen(a), "enter moves into the table")
	typeKeys(a, "enter", "8", "a")
	screenHas(t, screen(a), "New encounter in which pack?", "My Campaign (Camp)", "Second (Two)")
	typeKeys(a, "esc")
	if a.Context().Name() != "tables" {
		t.Fatalf("esc went to %s", a.Context().Name())
	}
	typeKeys(a, "a", "g", "enter") // the first: Camp
	screenHas(t, screen(a), "New encounter · Goblin Boss and Goblin · Camp", "Rules 2014", "Built for 4 characters of level 5",
		"1  Goblin Boss MM'14", "3d6  Goblin MM'14", "(about 10)", "Setup ──")
	ctrlS(a)
	e, ok := campEncounter(t, dir, "Goblin Boss and Goblin")
	if !ok || counts(e) != "Goblin Boss|MM, 3d6 Goblin|MM" || e.Rules != "2014" || e.Level != 5 {
		t.Errorf("saved %v %+v", ok, e)
	}
	if a.Context().Name() != "encounters" {
		t.Errorf("after saving: %s", a.Context().Name())
	}

	// Counts the text doesn't give are pointed out, until they're typed.
	typeKeys(a, ":tables", "enter")
	refilter(a, "urban level:12")
	typeKeys(a, "enter")
	tb := a.Context().(*Tables)
	for i, r := range tb.table.Rows {
		if strings.Contains(r.Text, "all on {@creature riding horse") {
			tb.setRow(i)
		}
	}
	typeKeys(a, "a", "enter")
	screenHas(t, screen(a), "Bandit Captain, Bandit and more", "(1? the table doesn't say)", "the table doesn't say how many: Riding Horse")
}

// T96 acceptance: adding two items from :loot puts both in the encounter's
// treasure, without leaving :loot; an item from :items goes there too.
func TestAddTreasure(t *testing.T) {
	dir := encounterDir(t, goblinCave())
	a := appFrom(envFrom(t, dir), 150, 40)
	reloadable(a)
	typeKeys(a, ":loot", "enter")
	l := a.Context().(*Loot)
	if _, ok := l.env.Catalog.Resolve(model.Ref{Kind: model.KindLootTable, Name: "Magic Item Table B", Source: "DMG"}); !ok {
		t.Skip("the packs have no loot tables; run make packs")
	}
	l.SetFilter("table b")
	a.Update(tui.FocusPaneMsg("table"))
	keysR(a, "66", "a")
	screenHas(t, screen(a), "Add Bag of Holding to which encounter?")
	keysR(a, "cave", "enter")
	screenHas(t, screen(a), "Bag of Holding added to Cave Mouth's treasure")
	if strings.Contains(screen(a), " XP") {
		t.Errorf("XP on the status line\n%s", screen(a))
	}
	// The next goes straight in; on the cards, it's the card's item.
	keysR(a, "45", "tab", "a")
	screenHas(t, screen(a), "Potion of Growth added to Cave Mouth's treasure")
	if a.Context().Name() != "loot" {
		t.Fatalf("in %s", a.Context().Name())
	}
	// A hoard's row goes in as it is. (The reload made a new :loot.)
	l = a.Context().(*Loot)
	l.SetFilter("hoard cr:3 ed:2014")
	a.Update(tui.FocusPaneMsg("table"))
	keysR(a, "70", "a")
	keysR(a, ":items", "enter", "/longsword", "enter", "a")
	screenHas(t, screen(a), "Longsword added to Cave Mouth's treasure")
	e, _ := campEncounter(t, dir, "Cave Mouth")
	var got []string
	for _, n := range e.Treasure {
		got = append(got, fmt.Sprint(n))
	}
	want := []string{"{@item Bag of Holding}", "{@item Potion of Growth|DMG}",
		"{@dice 2d4} {@lootTable 25 gp Art Objects|DMG|25 gp art objects}; roll {@dice 1d4} times on {@lootTable Magic Item Table B|DMG}"}
	if len(got) != 4 || strings.Join(got[:3], "\n") != strings.Join(want, "\n") || !strings.HasPrefix(got[3], "{@item Longsword|") {
		t.Errorf("treasure:\n%s", strings.Join(got, "\n"))
	}
}
