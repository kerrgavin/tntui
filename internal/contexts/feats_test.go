package contexts

import (
	"strconv"
	"testing"

	"tntui/internal/tui"
)

func newFeats(tb testing.TB) (*tui.App, *Feats) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":ft", "enter")
	return a, a.Context().(*Feats)
}

func TestFeatsGreatWeaponMasterVersions(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, ":feats", "enter", "/great weapon", "enter")
	s := snap(t, tm)
	expect(t, s, "XPHB", "Feats /great weapon", "General Feat (Prerequisites: Level 4+, Strength 13+)",
		"Heavy Weapon Mastery.", "▸PHB'24 · PHB'14")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "PHB", "momentum empower your strikes", "PHB'24 · ▸PHB'14")
}

func TestFeatsListColumns(t *testing.T) {
	a, _ := newFeats(t)
	typeKeys(a, "/great weapon", "enter")
	screenHas(t, screen(a), "│Great Weapon Master", "Lvl 4, Str 13+", "PHB'24 ⧉2")
	typeKeys(a, "esc", "/elven accuracy", "enter")
	screenHas(t, screen(a), "Elf/Half-Elf", "Prerequisite: Elf or half-elf")
}

func TestFeatsFacets(t *testing.T) {
	_, f := newFeats(t)
	cat := f.env.Catalog
	check := func(query string, min int, ok func(row func(string) []string) bool) {
		t.Helper()
		res, _ := f.search(query)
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
	check("cat:origin", 20, func(f func(string) []string) bool { return has(f("category"), "origin") })
	check("cat:epic", 20, func(f func(string) []string) bool { return has(f("category"), "epic boon") })
	check("level:>=19", 20, func(f func(string) []string) bool {
		n, err := strconv.Atoi(f("level")[0])
		return err == nil && n >= 19
	})
	check("ability:str cat:general", 10, func(f func(string) []string) bool {
		return has(f("ability"), "str") && has(f("category"), "general")
	})
	check("requires:species", 15, func(f func(string) []string) bool { return has(f("requires"), "species") })
	check("requires:none ed:2014", 30, func(f func(string) []string) bool { return has(f("requires"), "none") })
	check("is:repeatable", 3, func(f func(string) []string) bool { return has(f("flag"), "repeatable") })
}
