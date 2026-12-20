package contexts

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/tui"
)

// lairDir is brewDir with an imported, locked pack "Bog" holding a Mire
// Dragon (the SRD Goblin's stats) and its legendary group.
func lairDir(t *testing.T) string {
	t.Helper()
	dir := brewDir(t)
	srd, err := catalog.Load(srdDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer srd.Close()
	gid, ok := srd.Resolve(model.Ref{Kind: model.KindMonster, Name: "Goblin Warrior", Source: "SRD52"})
	if !ok {
		t.Fatal("no Goblin Warrior in the SRD")
	}
	var mon body.Monster
	if err := srd.Body(gid, &mon); err != nil {
		t.Fatal(err)
	}
	m := pack.Manifest{ID: "Bog", Name: "Creatures of the Bog", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByImport,
		SchemaVersion: schema.Version,
		Sources:       []model.SourceInfo{{ID: "Bog", Name: "Creatures of the Bog", Abbrev: "BOG", Kind: model.SourceRulebook, Edition: model.EditionOne}}}
	m.SetLocked(true)
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		t.Fatal(err)
	}
	mon.Name, mon.Source, mon.Page = "Mire Dragon", "Bog", 0
	mon.LegendaryGroup = &model.Ref{Kind: model.KindLegendaryGroup, Name: "Mire Dragon", Source: "Bog"}
	lg := body.LegendaryGroup{Name: "Mire Dragon", Source: "Bog", LairActions: entries.Nodes{entries.Text("The mud rises.")}}
	for _, e := range []struct {
		row  pack.IndexRow
		body any
	}{
		{pack.IndexRow{Kind: model.KindMonster, Name: mon.Name, Source: "Bog", Edition: model.EditionOne}, &mon},
		{pack.IndexRow{Kind: model.KindLegendaryGroup, Name: lg.Name, Source: "Bog", Edition: model.EditionOne}, &lg},
	} {
		schema.Index(&e.row, e.body)
		if err := w.AddEntity(e.row, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.WriteFile(filepath.Join(dir, "Bog.pack")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// T83 acceptance: a monster made from a book's dragon gets its own lair,
// a new group based on the book's; the book's dragon keeps its own.
func TestEditorLairFromMonster(t *testing.T) {
	a := appFrom(envFrom(t, lairDir(t)), 160, 50)
	reloadable(a)
	typeKeys(a, "/mire dragon", "enter")
	screenHas(t, screen(a), "Lair Actions", "The mud rises.")
	ctrlE(a)
	screenHas(t, screen(a), "A new monster based on it")
	typeKeys(a, "j", "enter")
	field(t, a, "Lair and region")
	screenHas(t, screen(a), "Mire Dragon (Bog)  (lair act", "ctrl+e edit the lair")
	ctrlE(a)
	screenHas(t, screen(a), "New lair · Mire Dragon (copy) · Brew (based on Mire Dra", "The mud rises.")
	field(t, a, "Lair actions")
	typeKeys(a, "enter", "The bog swallows you. ", "esc")
	ctrlS(a)
	scr := screen(a)
	screenHas(t, scr, "New monster · Mire Dragon (copy)", "Mire Dragon (copy) (Brew)", "The bog swallows you.")
	ctrlS(a)
	screenHas(t, screen(a), "Mire Dragon (copy)", "Lair Actions", "The bog swallows you.")

	// The book's dragon keeps its lair.
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &model.Ref{Kind: model.KindMonster, Name: "Mire Dragon", Source: "Bog"}})
	scr = screen(a)
	if !strings.Contains(scr, "The mud rises.") || strings.Contains(scr, "The bog swallows") {
		t.Errorf("the book's dragon:\n%s", scr)
	}

	// Your own lair is edited in place; esc goes back to the monster.
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &model.Ref{Kind: model.KindMonster, Name: "Mire Dragon (copy)", Source: "Brew"}})
	ctrlE(a)
	field(t, a, "Lair and region")
	ctrlE(a)
	screenHas(t, screen(a), "Edit lair · Mire Dragon (copy) · Brew", "esc go back")
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Edit monster · Mire Dragon (copy) · Brew")
}

// T83 acceptance: :new lair makes a group a monster form can pick.
func TestEditorNewLair(t *testing.T) {
	a := appFrom(envFrom(t, lairDir(t)), 160, 50)
	reloadable(a)
	typeKeys(a, ":new lair", "enter")
	screenHas(t, screen(a), "New lair · New Lair · Brew", "What the lair does.")
	setField(t, a, "Name", "Goblin Court")
	ctrlS(a)
	screenHas(t, screen(a), "Goblin Court is a lair no monster uses yet")
	typeKeys(a, "/goblin queen", "enter")
	ctrlE(a)
	field(t, a, "Lair and region")
	screenHas(t, screen(a), "(ctrl+e makes one)")
	typeKeys(a, "enter", "goblin court", "enter")
	ctrlS(a)
	screenHas(t, screen(a), "Goblin Queen", "Lair Actions", "What the lair does.")
	// A link to the lair opens the queen.
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &model.Ref{Kind: model.KindLegendaryGroup, Name: "Goblin Court", Source: "Brew"}})
	screenHas(t, screen(a), "Goblin Queen", "What the lair does.")
}

// T85 acceptance: l goes to the lair part of a monster's card, from the
// list too; for a monster without one it says so.
func TestLairKey(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	typeKeys(a, "/dracolich", "enter")
	if strings.Contains(screen(a), "Sapping Mist") {
		t.Fatal("the lair is already on screen: the test shows nothing")
	}
	typeKeys(a, "l")
	screenHas(t, screen(a), "Regional Effects ─", "Sapping Mist", "Soul Drain")
	if f := a.Focused(); f != "detail" {
		t.Errorf("focus on %q", f)
	}
	typeKeys(a, "g", "g")
	screenHas(t, screen(a), "Huge or Gargantuan Undead")

	// From the lore too, and at another width.
	typeKeys(a, "L", "l")
	a.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	screenHas(t, screen(a), "Sapping Mist")

	// 2014 monsters have lair actions as well.
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &model.Ref{Kind: model.KindMonster, Name: "Adult Red Dragon", Source: "MM"}})
	typeKeys(a, "l")
	screenHas(t, screen(a), "Lair Actions ─")

	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "MM"}})
	typeKeys(a, "l")
	screenHas(t, screen(a), "Goblin has no lair actions or regional effects")

	// l is still a letter in a search.
	typeKeys(a, "/lich")
	screenHas(t, screen(a), "/lich")
}
