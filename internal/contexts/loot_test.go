package contexts

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/tui"
)

func newLoot(tb testing.TB, w, h int) (*tui.App, *Loot) {
	tb.Helper()
	a, m := newApp(tb, w, h)
	if _, ok := m.env.Catalog.Resolve(model.Ref{Kind: model.KindLootTable, Name: "Magic Item Table B", Source: "DMG"}); !ok {
		tb.Skip("the packs have no loot tables; run make packs")
	}
	typeKeys(a, ":loot", "enter")
	return a, a.Context().(*Loot)
}

func lootNames(l *Loot, filter string) []string {
	l.SetFilter(filter)
	rs, _ := l.search(filter)
	var out []string
	for _, r := range rs {
		row := l.env.Catalog.Entity(r.Entity).Row
		out = append(out, row.Name+"|"+row.Source)
	}
	return out
}

// T95 acceptance: find Table B, type the roll, and the item's card is
// beside it.
func TestLootRoll(t *testing.T) {
	a, l := newLoot(t, 150, 40)
	typeKeys(a, "/table b", "enter", "enter", "45")
	screenHas(t, screen(a), "Magic Item Table B · Dungeon Master's Guide (2014)", "Roll 45█", " Potion of Growth  DMG'14 p187 ⧉2", "Potion, Uncommon")
	if got := l.rowTitle(); got != "Roll 45–49" {
		t.Errorf("45: %s", got)
	}
	typeKeys(a, "j")
	screenHas(t, screen(a), "d100 · magic items · 2014")
	// A row naming several items has a card for each.
	l.SetFilter("table g")
	a.Update(tui.FocusPaneMsg("table"))
	typeKeys(a, "31")
	screenHas(t, screen(a), "Chain Mail of Resistance: [Chain Mail of Acid Resistance]", " 1 of ")
	typeKeys(a, "n")
	if l.cards.cur != 0 {
		t.Errorf("n: card %d", l.cards.cur)
	}
}

// T95 acceptance: a 2014 hoard's row leads to Magic Item Table A, ready for
// the next roll, and back to the hoard at the same row.
func TestLootHoard(t *testing.T) {
	a, l := newLoot(t, 150, 40)
	typeKeys(a, "/hoard cr:3 ed:2014", "enter", "enter", "38")
	if l.table == nil || l.table.Name != "Treasure Hoard: Challenge 0–4" || l.rowTitle() != "Roll 37–44" {
		t.Fatalf("hoard: %v %s", l.table, l.rowTitle())
	}
	screenHas(t, screen(a), "• 6d6 × 100 cp, 3d6 × 100 sp, 2d6 × 10 gp", "37–44  2d6 [10 gp gems]; roll 1d6 times on [Magic Item")
	keysR(a, "enter", "]", "]", "enter") // the row's second link
	if l.table == nil || l.table.Name != "Magic Item Table A" || a.Focused() != "table" {
		t.Fatalf("followed to %v, %s", l.table, a.Focused())
	}
	typeKeys(a, "7", "3")
	screenHas(t, screen(a), "Roll 73█")
	keysR(a, "esc") // closes the prompt
	if l.table.Name != "Magic Item Table A" || l.rowTitle() != "Roll 71–90" {
		t.Fatalf("esc closed more than the prompt: %s %s", l.table.Name, l.rowTitle())
	}
	keysR(a, "esc")
	if l.table == nil || l.table.Name != "Treasure Hoard: Challenge 0–4" || l.rowTitle() != "Roll 37–44" {
		t.Errorf("back: %v %s", l.table, l.rowTitle())
	}
}

// T95: an item's "Found On:" opens the table at the item's row.
func TestLootFoundOn(t *testing.T) {
	a, l := newLoot(t, 150, 40)
	keysR(a, ":items", "enter", "/bag of holding", "enter", "3", "G", "[", "enter")
	if a.Context().Name() != "loot" || l.table == nil || l.table.Name != "Implements - Uncommon" {
		t.Fatalf("followed to %s %v", a.Context().Name(), l.table)
	}
	if text := l.table.Rows[l.row].Text; !strings.Contains(text, "Bag of Holding") {
		t.Errorf("row %s: %s", l.rowTitle(), text)
	}
	// From :loot's own card too.
	l.SetFilter("arcana - uncommon")
	a.Update(tui.FocusPaneMsg("table"))
	for i, r := range l.table.Rows {
		if strings.Contains(r.Text, "Bag of Holding") {
			l.setRow(i)
		}
	}
	keysR(a, "tab", "G", "[", "enter") // digits on the table are rolls
	if l.table == nil || l.table.Name != "Implements - Uncommon" || !strings.Contains(l.table.Rows[l.row].Text, "Bag of Holding") {
		t.Errorf("from :loot: %v %s", l.table, l.rowTitle())
	}
}

// Filters, the order of the list, and sources.
func TestLootFilters(t *testing.T) {
	a, l := newLoot(t, 150, 40)
	all := lootNames(l, "")
	if len(all) < 120 {
		t.Errorf("%d tables", len(all))
	}
	before := func(x, y string) {
		if i, j := slices.Index(all, x), slices.Index(all, y); i < 0 || j < 0 || i > j {
			t.Errorf("%s (%d) should come before %s (%d)", x, i, y, j)
		}
	}
	before("Wyrmling Dragon Hoard|FTD", "Ancient Dragon Hoard|FTD")
	before("Treasure Hoard: Challenge 5–10|XDMG", "Treasure Hoard: Challenge 11–16|XDMG")
	before("Treasure Hoard: Challenge 17+|XDMG", "Individual Treasure: Challenge 0–4|XDMG")
	before("Arcana - Common|XDMG", "Arcana - Legendary|XDMG")
	before("Arcana - Very Rare|XDMG", "Armaments - Common|XDMG")
	before("10 GP Gemstones|XDMG", "100 GP Gemstones|XDMG")
	before("Magic Item Table I|DMG", "10 GP Gemstones|XDMG")
	if got := lootNames(l, "group:hoard cr:7 ed:2014"); strings.Join(got, ",") != "Treasure Hoard: Challenge 5–10|DMG" {
		t.Errorf("cr:7: %v", got)
	}
	if got := lootNames(l, `has:"bag of holding" ed:2014`); !slices.Contains(got, "Magic Item Table B|DMG") {
		t.Errorf("has: %v", got)
	}
	if got := lootNames(l, "group:trinkets"); len(got) < 40 {
		t.Errorf("trinkets: %d", len(got))
	}
	// T95 acceptance: turning the DMG off hides its tables.
	sourcesOff(l.env, "DMG")
	l.Refresh()
	for _, n := range lootNames(l, "") {
		if strings.HasSuffix(n, "|DMG") {
			t.Errorf("DMG off: %s", n)
		}
	}
	screenHas(t, screen(a), "Loot tables")
}

// Every row of every table draws, with a card per item.
func TestLootAllRows(t *testing.T) {
	_, l := newLoot(t, 150, 40)
	rs, _ := l.search("")
	rows, cards := 0, 0
	for _, r := range rs {
		l.b.Focus(l.env.Catalog.Entity(r.Entity).Ref())
		l.sync()
		if l.table == nil {
			t.Fatalf("%v: no table", l.env.Catalog.Entity(r.Entity).Ref())
		}
		for i := range max(len(l.table.Rows), 1) {
			l.setRow(i)
			rows++
			d, ok := l.cards.doc(60)
			if !ok || len(d.starts) != len(d.ids) || slices.Contains(d.ids, noEntity) {
				t.Fatalf("%s row %d: %d items, %d cards", l.table.Name, i, len(d.ids), len(d.starts))
			}
			cards += len(d.ids)
		}
		if v := l.View("table", 50, 20, true); v == "" {
			t.Errorf("%s: no table drawn", l.table.Name)
		}
	}
	if rows < 2000 || cards < 1000 {
		t.Errorf("%d rows, %d cards", rows, cards)
	}
}

// In 80 columns the list still tells the challenges apart.
func TestLootNarrow(t *testing.T) {
	a, _ := newLoot(t, 80, 24)
	typeKeys(a, "/treasure hoard ed:2024", "enter")
	screenHas(t, screen(a), "Treasure Hoard", "0–4", "5–10", "11–16", "17+")
}

// BenchmarkLootRow: j in Magic Item Table B, showing the next row's card.
func BenchmarkLootRow(b *testing.B) {
	a, l := newLoot(b, 160, 40)
	typeKeys(a, "/table b", "enter", "enter")
	j := tea.KeyPressMsg{Code: 'j', Text: "j"}
	for b.Loop() {
		if l.row == len(l.table.Rows)-1 {
			l.setRow(0)
			l.cards.drop()
		}
		a.Update(j)
		a.Render()
	}
}

// keysR types keys, drawing the screen before each, as the program does:
// links are found as they're drawn.
func keysR(a *tui.App, keys ...string) {
	for _, k := range keys {
		a.Render()
		typeKeys(a, k)
	}
	a.Render()
}

// From the user's review of T95: nothing is shown twice. A table with
// nothing to look up has no pane beside it; a hoard without rows shows the
// tables it links, not its own lines again.
func TestLootNoRepeats(t *testing.T) {
	a, l := newLoot(t, 200, 40)
	l.SetFilter("trinkets src:PHB")
	a.Update(tui.FocusPaneMsg("table"))
	if l.lookups || strings.Contains(screen(a), "Roll 1 ") {
		t.Errorf("trinkets: a pane beside them\n%s", screen(a))
	}
	typeKeys(a, "enter")
	if a.Focused() != "table" {
		t.Errorf("enter on trinkets went to %s", a.Focused())
	}
	l.SetFilter("wyrmling dragon hoard")
	a.Update(tui.FocusPaneMsg("table"))
	if l.table == nil || l.table.Name != "Wyrmling Dragon Hoard" {
		t.Fatalf("%v", l.table)
	}
	scr := screen(a)
	if n := strings.Count(scr, "12d6 × 100 cp"); n != 1 {
		t.Errorf("the coins are shown %d times\n%s", n, scr)
	}
	d, _ := l.cards.doc(60)
	var names []string
	for _, id := range d.ids {
		names = append(names, l.env.Catalog.Entity(id).Row.Name)
	}
	if got := strings.Join(names, ", "); got != "Dragon Hoard Mundane Items, Wyrmling Dragon Hoard Gems, Wyrmling Dragon Hoard Art Objects, Wyrmling Dragon Hoard Magic Items" {
		t.Errorf("cards: %s", got)
	}
	// A 2014 hoard's row shows the gem table and Magic Item Table A.
	l.SetFilter("hoard cr:3 ed:2014")
	a.Update(tui.FocusPaneMsg("table"))
	typeKeys(a, "38")
	screenHas(t, screen(a), " 10 gp Gemstones  DMG'14 p134 ⧉2", " 1 of 2", "Azurite")
}

// T96 acceptance: a 2024 monster's treasure themes link their tables, and
// every such link resolves.
func TestTreasureThemes(t *testing.T) {
	a, l := newLoot(t, 150, 40)
	cat := l.env.Catalog
	n := 0
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		if cat.Entity(id).Row.Kind != model.KindMonster || cat.Entity(id).Row.Source != "XMM" {
			continue
		}
		for _, s := range l.env.statBlock(id, 100).Links {
			if s.Ref.Kind != model.KindLootTable {
				continue
			}
			n++
			if _, ok := cat.Linked(s.Ref); !ok {
				t.Errorf("%s: %v doesn't resolve", cat.Entity(id).Row.Name, s.Ref)
			}
		}
	}
	if n < 400 {
		t.Errorf("only %d treasure links", n)
	}
	warden, _ := cat.Resolve(model.Ref{Kind: model.KindMonster, Name: "Centaur Warden", Source: "XMM"})
	links := map[string]model.Ref{}
	for _, s := range l.env.statBlock(warden, 100).Links {
		if s.Ref.Kind == model.KindLootTable {
			links[s.Ref.Name] = s.Ref
		}
	}
	for name, want := range map[string]string{
		"Individual Treasure: Challenge 5–10": "Individual Treasure: Challenge 5–10",
		"Armaments - Common":                  "Armaments - Common",
	} {
		ref, ok := links[name]
		if !ok {
			t.Fatalf("Centaur Warden links %v, not %s", links, name)
		}
		follow(a, ref)
		if l, ok := a.Context().(*Loot); !ok || l.table == nil || l.table.Name != want {
			t.Errorf("following %s: %s", name, a.Context().Name())
		}
	}
}

// T96 acceptance: an encounter with a CR 7 creature links the Challenge
// 5–10 tables of its rules, and its creatures' themes.
func TestEncounterLootTables(t *testing.T) {
	_, l := newLoot(t, 150, 40)
	env := l.env
	for _, tc := range []struct {
		rules, source string
	}{{"2014", "DMG"}, {"2024", "XDMG"}} {
		e := &body.Encounter{Name: "Lair", Rules: tc.rules, Level: 5, Characters: 4,
			Creatures: []body.EncounterCreature{creature("Young Black Dragon", "XMM", "", ""), creature("Goblin Warrior", "XMM", "3", "")}}
		info := encounter.NewMonsters(env.Catalog).Info(e, model.EditionOne)
		doc, _ := env.Renderer.EncounterCard(e, info, 120)
		var got []string
		for _, s := range doc.Links {
			if s.Ref.Kind == model.KindLootTable {
				got = append(got, s.Ref.Name+"|"+s.Ref.Source)
				if _, ok := env.Catalog.Linked(s.Ref); !ok {
					t.Errorf("%v doesn't resolve", s.Ref)
				}
			}
		}
		want := "Individual Treasure: Challenge 5–10|" + tc.source + ", Treasure Hoard: Challenge 5–10|" + tc.source +
			", Implements - Common|XDMG, Relics - Common|XDMG"
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: %s", tc.rules, strings.Join(got, ", "))
		}
		if s := doc.Plain(); !strings.Contains(s, "Loot tables [Individual 5–10] · [Hoard 5–10] · themes [Implements], [Relics]") {
			t.Errorf("%s:\n%s", tc.rules, s)
		}
	}
}
