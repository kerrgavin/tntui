package contexts

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newTables(tb testing.TB, w, h int) (*tui.App, *Tables) {
	tb.Helper()
	a, m := newApp(tb, w, h)
	if _, ok := m.env.Catalog.Resolve(model.Ref{Kind: model.KindEncounterTable, Name: "Forest Encounters (Levels 5–10)", Source: "XGE"}); !ok {
		tb.Skip("the packs have no encounter tables; run make packs")
	}
	typeKeys(a, ":tables", "enter")
	return a, a.Context().(*Tables)
}

// sourcesOff turns on every source but those named.
func sourcesOff(env *Env, off ...string) {
	var on []string
	for _, s := range env.Catalog.Sources() {
		if !slices.Contains(off, s.ID) {
			on = append(on, s.ID)
		}
	}
	env.Catalog.SetEnabledSources(on)
}

// T88 acceptance: find the forest table, type the roll, and every creature
// in the row has its stat block, in the table's own printing.
func TestTablesRoll(t *testing.T) {
	a, tb := newTables(t, 150, 40)
	typeKeys(a, "/forest level:5", "enter", "enter", "8")
	scr := screen(a)
	screenHas(t, scr, "Forest Encounters (Levels 5–10) · XGE", "Roll 8█", "1 [goblin boss] with 3d6 [goblins]", " Goblin Boss  MM'14 p166 ⧉2 ", " 1 of 2 │")
	typeKeys(a, "n", "n")
	screenHas(t, screen(a), " Goblin  MM'14 p166 ", " 2 of 2 │", "d100 · levels 5–10 · forest · 2014 rules", "Newer version: [Goblin Warrior] MM'25")
	typeKeys(a, "N", "v")
	screenHas(t, screen(a), " Goblin Boss  MM'25") // the 2024 printing
	if strings.Contains(screen(a), " Goblin Boss  MM'14") {
		t.Error("v kept the 2014 Goblin Boss")
	}

	// Numbers go to the row holding them; one past the dice starts over.
	for _, tc := range []struct{ keys, title string }{{"73", "Roll 72–73"}, {"00", "Roll 100"}, {"5", "Roll 5"}, {"05", "Roll 5"},
		{"100", "Roll 100"}, {"8814", "Roll 14–15"}, {"0", "Roll 1"}} {
		typeKeys(a, "gg", "r", tc.keys)
		if got := tb.rowTitle(); got != tc.title {
			t.Errorf("typed %s: %s, want %s", tc.keys, got, tc.title)
		}
	}
	// After a pause, a digit is a new roll: 14, then 8, isn't 48.
	at := time.Now()
	tb.now = func() time.Time { return at }
	typeKeys(a, "r", "14")
	at = at.Add(3 * time.Second)
	typeKeys(a, "8")
	if got := tb.rowTitle(); got != "Roll 8" || a.Focused() != "table" {
		t.Errorf("14, a pause, 8: %s in %s", got, a.Focused())
	}
}

// Digits are the table's only while it has the focus.
func TestTablesPanes(t *testing.T) {
	a, tb := newTables(t, 150, 40)
	typeKeys(a, "4")
	if a.Focused() != "detail" {
		t.Errorf("4 from the list focused %s", a.Focused())
	}
	typeKeys(a, "r", "3")
	if a.Focused() != "table" || tb.row != 2 {
		t.Errorf("r 3: pane %s, row %d", a.Focused(), tb.row)
	}
	typeKeys(a, "esc", "esc")
	if a.Focused() != "list" {
		t.Errorf("esc esc: %s", a.Focused())
	}
	// The last row shows the footnotes under it.
	typeKeys(a, "/wildspace", "enter", "enter", "G")
	screenHas(t, screen(a), "Creatures marked with an asterisk", "attitude")
	// A jump and back keeps the table and row.
	typeKeys(a, ":monsters", "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if a.Context().Name() != "tables" || tb.row != len(tb.table.Rows)-1 {
		t.Errorf("ctrl+o: %s, row %d", a.Context().Name(), tb.row)
	}
}

// Filters: level, environment, a creature by any word of its name, edition
// and source; tables run by level, not "1, 11, 17, 5".
func TestTablesFilters(t *testing.T) {
	a, tb := newTables(t, 150, 40)
	names := func(filter string) []string {
		tb.SetFilter(filter)
		rs, _ := tb.search(filter)
		var out []string
		for _, r := range rs {
			out = append(out, tb.env.Catalog.Entity(r.Entity).Row.Name)
		}
		return out
	}
	if got := strings.Join(names("env:forest src:XGE"), "; "); got !=
		"Forest Encounters (Levels 1–4); Forest Encounters (Levels 5–10); Forest Encounters (Levels 11–16); Forest Encounters (Levels 17–20)" {
		t.Errorf("forest: %s", got)
	}
	if n := len(names("")); n != 119 {
		t.Errorf("%d tables", n)
	}
	if got := names("level:12 env:urban"); len(got) != 1 || got[0] != "Urban Encounters (Levels 11–16)" {
		t.Errorf("level:12 env:urban: %v", got)
	}
	if got := names(`has:boss env:forest level:5`); len(got) != 1 { // "goblin boss", by its second word
		t.Errorf("has:boss: %v", got)
	}
	if got := names("ed:2024"); len(got) != 8 {
		t.Errorf("2024: %d tables", len(got))
	}
	// T88 acceptance: turning a book off hides its tables. A creature whose
	// book is off still has its stat block.
	names("forest level:5")
	sourcesOff(tb.env, "MM")
	tb.Refresh()
	screenHas(t, screen(a), "Forest")
	typeKeys(a, "r", "8")
	screenHas(t, screen(a), " Goblin Boss  MM'14")
	sourcesOff(tb.env, "MM", "XGE")
	tb.Refresh()
	if got := names("src:XGE"); len(got) != 0 {
		t.Errorf("XGE off: %v", got)
	}
}

// Every row of every table draws, with a stat block per creature.
func TestTablesAllRows(t *testing.T) {
	_, tb := newTables(t, 150, 40)
	rs, _ := tb.search("")
	rows, blocks := 0, 0
	for _, r := range rs {
		tb.b.Focus(tb.env.Catalog.Entity(r.Entity).Ref())
		tb.sync()
		for i := range tb.table.Rows {
			tb.setRow(i)
			rows++
			d, ok := tb.blocks.doc(60)
			if !ok || len(d.starts) != len(d.ids) || slices.Contains(d.ids, noEntity) {
				t.Fatalf("%s row %d: %d creatures, %d blocks", tb.table.Name, i, len(d.ids), len(d.starts))
			}
			blocks += len(d.ids)
		}
	}
	if rows < 2400 || blocks < 2500 {
		t.Errorf("%d rows, %d stat blocks", rows, blocks)
	}
}

// BenchmarkTablesRow: j in a table, showing the next row's stat blocks.
func BenchmarkTablesRow(b *testing.B) {
	a, tb := newTables(b, 160, 40)
	typeKeys(a, "/forest level:5", "enter", "enter")
	j := tea.KeyPressMsg{Code: 'j', Text: "j"}
	for b.Loop() {
		if tb.row == len(tb.table.Rows)-1 {
			tb.setRow(0)
			tb.blocks.drop()
		}
		a.Update(j)
		a.Render()
	}
}

// In 80 columns the list still tells the levels apart.
func TestTablesNarrow(t *testing.T) {
	a, _ := newTables(t, 80, 24)
	typeKeys(a, "/forest src:XGE", "enter")
	screenHas(t, screen(a), "Forest", "1–4", "5–10", "11–16", "17–20")
}
