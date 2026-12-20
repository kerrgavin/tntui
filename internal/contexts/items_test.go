package contexts

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newItems(tb testing.TB) (*tui.App, *Items) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":it", "enter")
	return a, a.Context().(*Items)
}

func TestItemsLongswordVersions(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, ":items", "enter", "/longsword", "enter")
	s := snap(t, tm)
	expect(t, s, "XPHB", "Items /longsword", "Martial Weapon, Melee Weapon", "[Versatile] (1d10)", "Mastery: Sap",
		"▸PHB'24 · PHB'14")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "PHB", "Martial weapon, melee weapon", "[versatile] (1d10)", "PHB'24 · ▸PHB'14")
}

func TestItemsListAndCards(t *testing.T) {
	a, it := newItems(t)
	typeKeys(a, "/bag of holding", "enter")
	screenHas(t, screen(a), "│Bag of Holding ", "wondrous", "uncommon", "Wondrous Item, Uncommon")
	// A specific magic weapon is an item of its own (T45), with the base
	// weapon's stats and both editions.
	typeKeys(a, "esc", "/+1 longsword", "enter") // esc clears the applied filter
	if id, ok := it.b.Current(); !ok || it.env.Catalog.Entity(id).Row.Ref() != (model.Ref{Kind: model.KindItem, Name: "+1 Longsword", Source: "XDMG"}) {
		t.Errorf("+1 longsword shows %v", it.env.Catalog.Entity(id).Row.Ref())
	}
	screenHas(t, screen(a), "Weapon ([Longsword]), Uncommon", "1d8 Slashing", "You have a +1 bonus to attack", "▸DMG'24 · DMG'14")
	// The generic variant lists the base items it applies to.
	typeKeys(a, "esc", "/+1 weapon", "enter")
	if id, ok := it.b.Current(); !ok || it.env.Catalog.Entity(id).Row.Name != "+1 Weapon" {
		t.Errorf("+1 weapon shows %v", it.env.Catalog.Entity(id).Row.Ref())
	}
	screenHas(t, screen(a), "Generic Variant, Uncommon", "Base items.", "[Battleaxe] ([+1 Battleaxe])")
	// Item properties and masteries have their own cards.
	it.Focus(model.Ref{Kind: model.KindItemMastery, Name: "Sap", Source: "XPHB"})
	screenHas(t, screen(a), "Weapon mastery property", "[Disadvantage] on its next attack roll")
	it.Focus(model.Ref{Kind: model.KindItemProperty, Name: "Versatile", Source: "XPHB"})
	screenHas(t, screen(a), "Item property (V)")
}

func screenHas(t *testing.T, scr string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(scr, w) {
			t.Errorf("screen lacks %q:\n%s", w, scr)
			return
		}
	}
}

func TestItemsFacets(t *testing.T) {
	_, it := newItems(t)
	cat := it.env.Catalog
	check := func(query string, min int, ok func(row func(string) []string) bool) {
		t.Helper()
		res, _ := it.search(query)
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
	check("rarity:legendary type:weapon", 20, func(f func(string) []string) bool {
		return has(f("rarity"), "legendary") && has(f("type"), "weapon")
	})
	check("type:wondrous attune:no", 100, func(f func(string) []string) bool {
		return has(f("type"), "wondrous item") && has(f("attune"), "no")
	})
	check("is:attune rarity:very", 50, func(f func(string) []string) bool {
		return has(f("flag"), "attune") && has(f("rarity"), "very rare")
	})
	check("attune:by", 50, func(f func(string) []string) bool { return has(f("attune"), "by") })
	check("type:armor magic:mundane", 10, func(f func(string) []string) bool {
		return has(f("type"), "armor") && has(f("magic"), "mundane")
	})
	check("value:<50 type:martial", 10, func(f func(string) []string) bool {
		v := f("value")
		n, err := strconv.ParseFloat(v[0], 64)
		return err == nil && n < 50 && has(f("type"), "martial weapon")
	})
	check("is:sentient", 30, func(f func(string) []string) bool { return has(f("flag"), "sentient") })
}

// BenchmarkItemsKey: j through the items list, opening each card.
func BenchmarkItemsKey(b *testing.B) {
	a, it := newItems(b)
	a.Render()
	j := tea.KeyPressMsg{Code: 'j', Text: "j"}
	last, _ := it.b.List.Selected()
	for b.Loop() {
		a.Update(j)
		if r, _ := it.b.List.Selected(); r.Group == last.Group {
			typeKeys(a, "gg")
		}
		last, _ = it.b.List.Selected()
		a.Render()
	}
}

// BenchmarkItemsTypeFilter: typing "+1 long" into the items filter.
func BenchmarkItemsTypeFilter(b *testing.B) {
	a, _ := newItems(b)
	typeKeys(a, "/")
	word := "+1 long"
	i := 0
	for b.Loop() {
		if i == len(word) {
			b.StopTimer()
			for range word {
				a.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
			i = 0
			b.StartTimer()
		}
		r := rune(word[i])
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		a.Render()
		i++
	}
}
