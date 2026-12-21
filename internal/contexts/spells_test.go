package contexts

import (
	"strings"
	"testing"

	"tntui/internal/model"
)

func TestSpellsFireballVersions(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, ":sp", "enter", "/fireb", "enter")
	s := snap(t, tm)
	expect(t, s, "XPHB", "Spells /fireb", "Level 3 Evocation", "Using a Higher-Level Spell Slot.", "▸PHB'24 · PHB'14")
	rows := 0
	for _, l := range strings.Split(s.screen, "\n") {
		if strings.HasPrefix(l, "│Fireball ") { // list rows are in the leftmost pane
			rows++
			if !strings.Contains(l, "⧉2") {
				t.Errorf("Fireball row lacks ⧉2: %q", l)
			}
		}
	}
	if rows != 1 {
		t.Errorf("%d Fireball rows, want 1:\n%s", rows, s.screen)
	}
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "PHB", "3rd-level evocation", "At Higher Levels.", "PHB'24 · ▸PHB'14")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "XPHB")
}

func TestSpellsFacets(t *testing.T) {
	_, s := newSpells(t)
	cat := s.env.Catalog
	check := func(query string, min int, ok func(row func(string) []string) bool) {
		t.Helper()
		res, _ := s.search(query)
		if len(res) < min {
			t.Errorf("%q: %d results, want at least %d", query, len(res), min)
		}
		for _, r := range res {
			row := cat.Entity(r.Entity).Row
			if !ok(row.Facet) {
				t.Errorf("%q matched %s|%s (%v)", query, row.Name, row.Source, row.Facets)
				return
			}
		}
	}
	has := func(vs []string, v string) bool { return contains(vs, v) }
	check("lvl:3 class:wizard", 20, func(f func(string) []string) bool {
		return has(f("level"), "3") && has(f("class"), "wizard")
	})
	check("is:ritual", 30, func(f func(string) []string) bool { return has(f("flag"), "ritual") })
	check("is:conc school:evo", 10, func(f func(string) []string) bool {
		return has(f("flag"), "concentration") && has(f("school"), "evocation")
	})
	check("lvl:0 class:warlock", 5, func(f func(string) []string) bool { return has(f("level"), "0") && has(f("class"), "warlock") })
	check("comp:costly", 30, func(f func(string) []string) bool { return has(f("comp"), "costly") })
}

func TestSpellsClassesPaneAndFocus(t *testing.T) {
	a, s := newSpells(t)
	typeKeys(a, "/wish", "enter")
	scr := screen(a)
	for _, want := range []string{"Classes: Evoker (WoW), Mage (WoW), Sorcerer,", "Wish · Player's Handbook (2024)", "│Wish                    9 Conj"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	typeKeys(a, "/", "lvl:", "enter") // incomplete filter: ignored, no error
	typeKeys(a, "/", "zz", "esc")
	s.Focus(model.Ref{Kind: model.KindSpell, Name: "Fireball", Source: "PHB"})
	if id, _ := s.b.Current(); s.env.Catalog.Entity(id).Row.Source != "PHB" {
		t.Errorf("Focus(Fireball|PHB) shows %+v", s.env.Catalog.Entity(id).Row.Ref())
	}
}
