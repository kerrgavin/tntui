package contexts

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"tntui/internal/model"
	"tntui/internal/tui"
)

// selectLink presses ] until the detail's selected link is want.
func selectLink(t *testing.T, a *tui.App, p *tui.Pager, want model.Ref) {
	t.Helper()
	for range 300 {
		a.Render() // the pager finds links in the Doc it last drew
		typeKeys(a, "]")
		if ref, ok := p.Link(); ok && ref.Key() == want.Key() {
			return
		}
	}
	t.Fatalf("no link to %v", want)
}

// follow sends a FollowMsg and runs the command it returns, as the
// program would.
func follow(a *tui.App, ref model.Ref) {
	if _, cmd := a.Update(tui.FollowMsg{Ref: ref}); cmd != nil {
		a.Update(cmd())
	}
	a.Render()
}

func spellRef(name, src string) model.Ref {
	return model.Ref{Kind: model.KindSpell, Name: name, Source: src}
}

// The T38 walk-through: Lich → Power Word Kill → Esc returns to the Lich
// with the same scroll position.
func TestFollowLinkAndBack(t *testing.T) {
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/lich", "enter")
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &m.b.Detail.Pager, spellRef("Power Word Kill", "XPHB"))
	offset := m.b.Detail.Offset()
	lich, _ := m.b.Current()
	if offset == 0 {
		t.Log("the link is on the first page; scroll position is still checked")
	}
	typeKeys(a, "enter")
	if a.Context().Name() != "spells" {
		t.Fatalf("followed to %q", a.Context().Name())
	}
	s := a.Context().(*Spells)
	id, _ := s.b.Current()
	if r := s.env.Catalog.Entity(id).Ref(); r.Key() != spellRef("Power Word Kill", "XPHB").Key() {
		t.Errorf("showing %v", r)
	}
	if bc := a.Breadcrumbs(); bc != "monsters › Lich › spells › Power Word Kill" {
		t.Errorf("breadcrumbs %q", bc)
	}
	scr := screen(a)
	screenHas(t, scr, "monsters › Lich › spells › Power Word Kill", "Power Word Kill")
	if f := a.Focused(); f != "detail" {
		t.Errorf("focus %q after following", f)
	}
	typeKeys(a, "esc")
	if a.Context().Name() != "monsters" {
		t.Fatalf("back to %q", a.Context().Name())
	}
	if id, _ := m.b.Current(); id != lich {
		t.Errorf("back on a different monster")
	}
	if m.b.Detail.Offset() != offset || a.Focused() != "detail" {
		t.Errorf("offset %d (want %d), focus %q", m.b.Detail.Offset(), offset, a.Focused())
	}
	if ref, ok := m.b.Detail.Link(); !ok || ref.Name != "Power Word Kill" {
		t.Errorf("link selection lost: %v", ref)
	}
	if bc := a.Breadcrumbs(); bc != "monsters" {
		t.Errorf("breadcrumbs after back %q", bc)
	}
}

// Links open the exact version the tag names.
func TestFollowExactVersion(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	for _, src := range []string{"XPHB", "PHB", "XPHB"} {
		follow(a, spellRef("Fireball", src))
		s := a.Context().(*Spells)
		id, _ := s.b.Current()
		if got := s.env.Catalog.Entity(id).Row.Source; got != src {
			t.Errorf("Fireball|%s shows %s", src, got)
		}
	}
	// Same-context hops come back to the version left.
	if bc := a.Breadcrumbs(); !strings.HasSuffix(bc, " › spells › Fireball › spells › Fireball › spells › Fireball") {
		t.Errorf("breadcrumbs %q", bc)
	}
	typeKeys(a, "esc")
	s := a.Context().(*Spells)
	id, _ := s.b.Current()
	if got := s.env.Catalog.Entity(id).Row.Source; got != "PHB" {
		t.Errorf("back to Fireball|%s, want PHB", got)
	}
}

func TestFollowUnresolved(t *testing.T) {
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/goblin", "enter")
	before, _ := m.b.Current()
	follow(a, spellRef("No Such Spell", "XPHB"))
	if a.Context().Name() != "monsters" || a.Breadcrumbs() != "monsters" {
		t.Errorf("moved to %q (%q)", a.Context().Name(), a.Breadcrumbs())
	}
	if id, _ := m.b.Current(); id != before {
		t.Error("selection changed")
	}
	if f, _ := m.b.List.Filter(); f != "goblin" {
		t.Errorf("filter %q", f)
	}
	screenHas(t, screen(a), "not loaded: No Such Spell (XPHB)")
	// A lair opens the first monster that has it (T83).
	follow(a, model.Ref{Kind: model.KindLegendaryGroup, Name: "Red Dragon", Source: "XMM"})
	if b := a.Breadcrumbs(); !strings.HasSuffix(b, "Red Dragon") {
		t.Errorf("a lair link went to %q", b)
	}
}

// Into the classes context and back; the command bar starts a new trail.
func TestFollowIntoClasses(t *testing.T) {
	a, _ := newApp(t, 160, 40)
	follow(a, model.ClassFeatureRef("Action Surge", "Fighter", "XPHB", 2, "XPHB"))
	c, ok := a.Context().(*Classes)
	if !ok || c.row != 2 || a.Focused() != "detail" {
		t.Fatalf("context %q focus %q", a.Context().Name(), a.Focused())
	}
	if bc := a.Breadcrumbs(); !strings.HasSuffix(bc, "classes › Fighter L2") {
		t.Errorf("breadcrumbs %q", bc)
	}
	typeKeys(a, ":sp", "enter")
	if bc := a.Breadcrumbs(); bc != "spells" {
		t.Errorf("breadcrumbs after : %q", bc)
	}
	typeKeys(a, "esc") // no trail: nothing happens
	if a.Context().Name() != "spells" {
		t.Error("esc left the context")
	}
}

func TestLinkHighlight(t *testing.T) {
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/lich", "enter")
	a.Update(tui.FocusPaneMsg("detail"))
	a.Render()
	typeKeys(a, "]")
	ref, ok := m.b.Detail.Link()
	if !ok {
		t.Fatal("no link selected")
	}
	if !strings.Contains(a.Render(), "\x1b[7m") {
		t.Errorf("no reverse-video highlight for %v", ref)
	}
	a.Render()
	typeKeys(a, "[")
	if _, ok := m.b.Detail.Link(); !ok {
		t.Error("[ from the first link dropped the selection")
	}
	// gd follows too.
	want, _ := m.b.Detail.Link()
	typeKeys(a, "gd")
	if a.Context().Name() == "monsters" || !strings.HasSuffix(a.Breadcrumbs(), want.Name) {
		t.Errorf("gd: %q", a.Breadcrumbs())
	}
}

// The same walk-through through the real program loop (teatest): the
// screen after Esc is the screen before following.
func TestFollowLinkTeatest(t *testing.T) {
	// Count the ] presses to the link without the program.
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/lich", "enter")
	a.Update(tui.FocusPaneMsg("detail"))
	presses := 0
	for ; presses < 300; presses++ {
		a.Render()
		if ref, ok := m.b.Detail.Link(); ok && ref.Name == "Power Word Kill" {
			break
		}
		typeKeys(a, "]")
	}

	tm := startApp(t)
	sendKeys(tm, "/lich", "enter")
	tm.Send(tui.FocusPaneMsg("detail"))
	for range presses {
		sendKeys(tm, "]")
		snap(t, tm) // let a frame draw, as between keystrokes
	}
	before := snap(t, tm)
	sendKeys(tm, "enter")
	// Following runs through commands, which the program runs
	// concurrently: wait for the result.
	s := snapUntil(t, tm, func(s snapshot) bool {
		return s.current.Name == "Power Word Kill" && strings.Contains(s.screen, "› Power Word Kill")
	})
	expect(t, s, "XPHB", "monsters › Lich › spells › Power Word Kill", "Power Word Kill")
	sendKeys(tm, "esc")
	after := snapUntil(t, tm, func(s snapshot) bool { return s.current.Name == "Lich" })
	if after.screen != before.screen {
		t.Errorf("screen after esc differs:\n%s\n---\n%s", before.screen, after.screen)
	}
}

// snapUntil probes until ok holds (or fails after a few seconds).
func snapUntil(t *testing.T, tm *teatest.TestModel, ok func(snapshot) bool) snapshot {
	t.Helper()
	var s snapshot
	for range 500 {
		if s = snap(t, tm); ok(s) {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met; screen:\n%s", s.screen)
	return s
}

// T57: a reprint under another name keeps its own entry, whose card links
// to the newer printings.
func TestNewerVersionLinks(t *testing.T) {
	a, m := newApp(t, 140, 30)
	typeKeys(a, "/drow", "enter")
	scr := screen(a)
	screenHas(t, scr, "│Drow ", "│Drow of Lolth", "Drow · Monster Manual (2014)",
		"Newer versions: [Priest Acolyte] MM'25 · [Drow of Lolth] FRAiF")
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &m.b.Detail.Pager, model.Ref{Kind: model.KindMonster, Name: "Priest Acolyte", Source: "XMM"})
	typeKeys(a, "enter")
	// The newer card links back to both MM entries that point at it (T59).
	screenHas(t, screen(a), "Priest Acolyte · Monster Manual (2025)", "Earlier versions: [Acolyte] MM'14 · [Drow] MM'14")
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Drow · Monster Manual (2014)")

	// The 2014 high elf is its own species again, pointing at the 2024 elf.
	b, _ := newApp(t, 140, 30)
	typeKeys(b, ":race", "enter", "/elf (high)", "enter")
	screenHas(t, screen(b), "│Elf (High)", "Elf (High) · Player's Handbook (2014)", "Newer version: [Elf] PHB'24")
}

// T59: Goblin Warrior links back to the 2014 Goblin, and following it
// shows the Goblin with its forward link.
func TestEarlierVersionLinks(t *testing.T) {
	a, m := newApp(t, 140, 30)
	typeKeys(a, "/goblin warrior", "enter")
	screenHas(t, screen(a), "Goblin Warrior · Monster Manual (2025)", "Earlier version: [Goblin] MM'14")
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &m.b.Detail.Pager, model.Ref{Kind: model.KindMonster, Name: "Goblin", Source: "MM"})
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Goblin · Monster Manual (2014)", "Newer version: [Goblin Warrior] MM'25")
	// With 2014 only, the back link's target is hidden, and so is the line.
	b, _ := newApp(t, 140, 30)
	typeKeys(b, "/goblin warrior", "enter", "e")
	if strings.Contains(screen(b), "Earlier version") {
		t.Error("2024 only still shows the earlier 2014 version")
	}
}

// {@item leather armor|phb} names a base item: following it opens the item
// (found while testing T54; it said "not loaded").
func TestFollowItemLinkToBaseItem(t *testing.T) {
	a, m := newApp(t, 140, 40)
	m.b.SetFilter("goblin")
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &m.b.Detail.Pager, model.Ref{Kind: model.KindItem, Name: "leather armor", Source: "phb"})
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Leather Armor · Player's Handbook (2014)")
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Goblin · Monster Manual (2014)")
}
