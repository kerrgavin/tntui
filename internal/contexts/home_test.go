package contexts

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/tui"
)

// homeApp is the app as tntui starts it: on the home screen.
func homeApp(t *testing.T, w, h int) *tui.App {
	t.Helper()
	a := tui.New(Registry(envFrom(t, brewDir(t))))
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

// T84 acceptance: the app opens on home; Enter on Spells opens :spells,
// and :home comes back with Spells still chosen.
func TestHomeOpensFirst(t *testing.T) {
	a := homeApp(t, 140, 40)
	if got := a.Context().Name(); got != "home" {
		t.Fatalf("opens on %q", got)
	}
	scr := screen(a)
	screenHas(t, scr, "Home", "m Monsters", "s Spells", "d DM Screen", "Tools", "New homebrew", "Sources",
		"In your sources", "By book: ", "Yours: 1 in Brew", ":monsters (:mon) · m from here")
	if row := lineWith(scr, "m Monsters"); !strings.Contains(row, "Stat blocks") {
		t.Errorf("monsters row: %q", row)
	}
	typeKeys(a, "j", "enter")
	if got := a.Context().Name(); got != "spells" {
		t.Fatalf("enter on Spells opened %q", got)
	}
	typeKeys(a, ":home", "enter")
	if got := a.Context().Name(); got != "home" {
		t.Fatalf(":home opened %q", got)
	}
	screenHas(t, screen(a), "Spells", ":spells (:sp) · s from here")
	// Ctrl-o goes back to spells, and again to home: opening is a jump.
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if got := a.Context().Name(); got != "spells" {
		t.Errorf("ctrl+o went to %q", got)
	}
}

// T84 acceptance: a letter opens its screen straight from home; / filters
// the menu, and Enter on a single match opens it.
func TestHomeLettersAndFilter(t *testing.T) {
	a := homeApp(t, 140, 40)
	typeKeys(a, "c")
	if got := a.Context().Name(); got != "classes" {
		t.Fatalf("c opened %q", got)
	}
	typeKeys(a, ":home", "enter", "/", "invoc")
	scr := screen(a)
	screenHas(t, scr, "Options", "Invocations")
	if strings.Contains(scr, "Monsters") {
		t.Errorf("the filter kept Monsters:\n%s", scr)
	}
	typeKeys(a, "enter")
	if got := a.Context().Name(); got != "options" {
		t.Errorf("enter on the one match opened %q", got)
	}
	// The New homebrew tool opens the command bar at :new.
	typeKeys(a, ":home", "enter", "G", "k", "enter")
	screenHas(t, screen(a), ":new ")
}

// T84 acceptance: turning a book off changes the counts and the details.
func TestHomeFollowsSources(t *testing.T) {
	a := homeApp(t, 140, 40)
	before := lineWith(screen(a), "m Monsters")
	screenHas(t, screen(a), "Yours: 1 in Brew")
	typeKeys(a, ":sources", "enter", "/bob", "enter", " ", "esc", "esc")
	after := lineWith(screen(a), "m Monsters")
	if before == after {
		t.Errorf("the monsters count didn't change: %q", after)
	}
	screenHas(t, screen(a), "Yours: none yet")
}
