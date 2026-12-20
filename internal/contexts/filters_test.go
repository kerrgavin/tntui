package contexts

import (
	"strings"
	"testing"
)

// listRow is the list pane's row (the left pane) for name.
func listRow(scr, name string) string {
	for _, l := range strings.Split(scr, "\n") {
		left, _, _ := strings.Cut(l, "││")
		if strings.HasPrefix(left, "│"+name+" ") {
			return left
		}
	}
	return ""
}

// T40: e cycles both → 2024 → 2014; with 2014 only the Goblin shows
// instead of the Goblin Warrior, and the ⧉ badge counts enabled versions.
func TestEditionToggle(t *testing.T) {
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/medusa", "enter")
	cat := m.env.Catalog
	// badge is the ⧉N the shown group should carry now.
	badge := func() string {
		r, _ := m.b.List.Selected()
		return m.b.Badge(r.Group)
	}
	enabledVersions := func() int {
		r, _ := m.b.List.Selected()
		n := 0
		for _, id := range cat.Group(r.Group) {
			if cat.EntityEnabled(id) {
				n++
			}
		}
		return n
	}
	scr := screen(a)
	screenHas(t, scr, "2014 & 2024 · all sources")
	both := enabledVersions()
	if row := listRow(scr, "Medusa"); !strings.HasSuffix(strings.TrimSpace(row), badge()) || both < 3 {
		t.Errorf("both editions: %q, %d versions", row, both)
	}
	typeKeys(a, "e")
	scr = screen(a)
	screenHas(t, scr, "2024 only · all sources", "showing 2024 only")
	if n := enabledVersions(); n >= both || n < 1 {
		t.Errorf("2024 only: %d of %d versions enabled", n, both)
	}
	if row := listRow(scr, "Medusa"); row == "" || !strings.Contains(row, "MM'25") ||
		(badge() != "" && !strings.HasSuffix(strings.TrimSpace(row), badge())) {
		t.Errorf("2024 only: row %q, badge %q", row, badge())
	}
	typeKeys(a, "e")
	scr = screen(a)
	screenHas(t, scr, "2014 only")
	id, _ := m.b.Current()
	if r := cat.Entity(id).Row; r.Name != "Medusa" || r.Source != "MM" {
		t.Errorf("2014 only shows %s|%s", r.Name, r.Source)
	}
	if row := listRow(scr, "Medusa"); row == "" || !strings.Contains(row, "MM'14") ||
		(badge() != "" && !strings.HasSuffix(strings.TrimSpace(row), badge())) {
		t.Errorf("2014 only: row %q, badge %q", row, badge())
	}
	typeKeys(a, "e")
	screenHas(t, screen(a), "2014 & 2024")
	id, _ = m.b.Current()
	if r := cat.Entity(id).Row; r.Source != "MM" {
		// Back to both: the version being looked at stays.
		t.Errorf("both again shows %s|%s, want the 2014 Medusa kept", r.Name, r.Source)
	}
}

// T40: disabling XGE in the picker removes its subclasses from the
// classes context, in place.
func TestSourcePickerXGE(t *testing.T) {
	a, _ := newClasses(t, 160, 40)
	typeKeys(a, "/fighter", "enter")
	screenHas(t, screen(a), "Samurai", "Arcane Archer")
	typeKeys(a, ":sources", "enter")
	scr := screen(a)
	screenHas(t, scr, "Sources", "Rulebooks", "[x] AI ")
	typeKeys(a, "/xanathar", "enter")
	screenHas(t, screen(a), "[x] XGE", "/xanathar")
	typeKeys(a, " ")
	scr = screen(a)
	screenHas(t, scr, "[ ] XGE")
	if !strings.Contains(scr, "· 122/123 sources") {
		t.Errorf("header count:\n%s", scr)
	}
	typeKeys(a, "esc", "esc") // clear the filter, close
	scr = screen(a)
	if strings.Contains(scr, "Samurai") {
		t.Error("XGE subclass still listed")
	}
	screenHas(t, scr, "Arcane Archer", "2014 & 2024 · ")
	// None, then all.
	typeKeys(a, ":src", "enter", "n")
	screenHas(t, screen(a), "0/")
	typeKeys(a, "a", "esc")
	scr = screen(a)
	screenHas(t, scr, "all sources", "Samurai")
}
