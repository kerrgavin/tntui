package contexts

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
	"tntui/internal/tui"
)

// shown names the current context and entity: "monsters Lich|XMM".
func shown(a *tui.App) string {
	s := a.Context().Name()
	if bc, ok := a.Context().(browsing); ok {
		b := bc.browser()
		if id, ok := b.Current(); ok {
			r := b.Cat.Entity(id).Row
			s += " " + r.Name + "|" + r.Source
		}
	}
	return s
}

func ctrl(a *tui.App, r rune) {
	a.Update(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl})
	a.Render()
}

// Three hops (a search, a followed link, a context switch), then back and
// forth with Ctrl-o / Ctrl-i, through the real program loop.
func TestJumplistThreeHops(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, "/lich", "enter")
	lich := snapUntil(t, tm, func(s snapshot) bool { return s.current.Name == "Lich" })
	// Hop 2: follow a link to Fireball (XPHB).
	tm.Send(tui.FollowMsg{Ref: model.Ref{Kind: model.KindSpell, Name: "Fireball", Source: "XPHB"}})
	snapUntil(t, tm, func(s snapshot) bool { return s.current.Name == "Fireball" })
	// Hop 3: switch to feats and search there.
	sendKeys(tm, ":feats", "enter")
	firstFeat := snapUntil(t, tm, func(s snapshot) bool { return s.current.Kind == model.KindFeat }).current.Name
	sendKeys(tm, "/alert", "enter")
	snapUntil(t, tm, func(s snapshot) bool { return s.current.Name == "Alert" })

	back := func() { tm.Send(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}) }
	fwd := func() { tm.Send(tea.KeyPressMsg{Code: 'i', Mod: tea.ModCtrl}) }
	want := func(what, name string) snapshot {
		t.Helper()
		return snapUntil(t, tm, func(s snapshot) bool { return s.current.Name == name })
	}
	back()
	want("back from the feat search", firstFeat)
	back()
	want("back from the context switch", "Fireball")
	back()
	s := want("back from the link", "Lich")
	if s.screen != lich.screen {
		t.Errorf("the Lich screen differs after Ctrl-o:\n%s\n---\n%s", lich.screen, s.screen)
	}
	fwd()
	want("forward", "Fireball")
	fwd()
	fwd()
	want("forward to the end", "Alert")
}

func TestJumplistDropsForward(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	typeKeys(a, "/goblin warrior", "enter")
	follow(a, spellRef("Fireball", "XPHB"))
	follow(a, spellRef("Shield", "XPHB"))
	ctrl(a, 'o')
	ctrl(a, 'o')
	if got := shown(a); got != "monsters Goblin Warrior|XMM" {
		t.Fatalf("after two Ctrl-o: %s", got)
	}
	follow(a, spellRef("Sleep", "XPHB")) // a new jump from the middle
	ctrl(a, 'i')
	if got := shown(a); got != "spells Sleep|XPHB" {
		t.Errorf("forward entries kept: %s", got)
	}
	screenHas(t, screen(a), "at the end of the jumplist")
	ctrl(a, 'o')
	if got := shown(a); got != "monsters Goblin Warrior|XMM" {
		t.Errorf("back: %s", got)
	}
	ctrl(a, 'n') // the Ctrl-i fallback
	if got := shown(a); got != "spells Sleep|XPHB" {
		t.Errorf("ctrl+n: %s", got)
	}
	typeKeys(a, ":jumps", "enter")
	screenHas(t, screen(a), "Jumps", "▸ spells › Sleep", "monsters › Goblin Warrior")
	typeKeys(a, "x")
	if s := screen(a); contains([]string{s}, "Jumps") {
		t.Error("overlay still open")
	}
}
