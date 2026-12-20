package adapters

import (
	"strconv"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/schema"
	"tntui/internal/testutil"
)

// T94: the books' loot tables build, whole, with rows that follow on.
func TestRealLootTables(t *testing.T) {
	es, err := builder.LoadAdapter(LootTables{}, testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]*body.LootTable{}
	bySource, byGroup := map[string]int{}, map[string]int{}
	for i := range es {
		_, b, err := LootTables{}.Convert(&es[i])
		if err != nil {
			t.Fatal(err)
		}
		tb := b.(*body.LootTable)
		key := tb.Name + "|" + tb.Source
		if tables[key] != nil {
			t.Errorf("two tables named %s", key)
		}
		tables[key] = tb
		bySource[tb.Source]++
		byGroup[tb.Group]++
		for _, p := range schema.Validate(model.KindLootTable, tb, schema.Options{}) {
			t.Errorf("%s: %v", key, p)
		}
		if tb.Page == 0 {
			t.Errorf("%s: no page", key)
		}
		if len(tb.Rows) == 0 {
			continue
		}
		if tb.Rows[0].Min != 1 {
			t.Errorf("%s: starts at %d", key, tb.Rows[0].Min)
		}
		for j, r := range tb.Rows[1:] { // the rows follow on, with no gaps
			if r.Min != tb.Rows[j].Max+1 || r.Max < r.Min {
				t.Errorf("%s: %d–%d follows %d", key, r.Min, r.Max, tb.Rows[j].Max)
			}
		}
		if last := tb.Rows[len(tb.Rows)-1].Max; tb.Dice != "d"+itoa(last) {
			t.Errorf("%s: dice %s, rows to %d", key, tb.Dice, last)
		}
		for _, r := range tb.Rows {
			if strings.TrimSpace(r.Text) == "" {
				t.Errorf("%s: row %d is empty", key, r.Min)
			}
		}
	}
	t.Logf("%d tables: %v, %v", len(es), bySource, byGroup)
	for g, want := range map[string]int{"hoard": 8 + 4, "individual": 8, "magic items": 9 + 20 + 4, "gems": 12 + 4, "art objects": 10 + 4 + 20} {
		if byGroup[g] != want {
			t.Errorf("%s: %d tables, want %d", g, byGroup[g], want)
		}
	}
	if byGroup["trinkets"] < 40 {
		t.Errorf("%d trinket tables", byGroup["trinkets"])
	}

	b := tables["Magic Item Table B|DMG"]
	if b == nil || len(b.Rows) == 0 || b.Rows[len(b.Rows)-1].Max != 100 {
		t.Fatalf("Table B: %+v", b)
	}
	for roll, want := range map[int]string{
		1:  "{@item Potion of Greater Healing}",
		23: "{@item Potion of Resistance}",
		30: "{@item +1 Ammunition}",
	} {
		if got := rowFor(b, roll); got != want {
			t.Errorf("Table B, %d: %q, want %q", roll, got, want)
		}
	}
	g := tables["Magic Item Table G|DMG"]
	for roll, want := range map[int]string{
		12: "Figurine of Wondrous Power (d8: 1 {@item Figurine of Wondrous Power, Bronze Griffon};",
		31: "Chain Mail of Resistance: {@item Chain Mail of Acid Resistance}, ",
	} {
		if got := rowFor(g, roll); !strings.HasPrefix(got, want) {
			t.Errorf("Table G, %d: %q, want %q…", roll, got, want)
		}
	}
	hoard := tables["Treasure Hoard: Challenge 0–4|DMG"]
	if hoard == nil || hoard.CRMin != 0 || hoard.CRMax != 4 || len(hoard.Always) != 1 ||
		hoard.Always[0] != "{@dice 6d6 × 100} cp, {@dice 3d6 × 100} sp, {@dice 2d6 × 10} gp" {
		t.Fatalf("hoard: %+v", hoard)
	}
	for roll, want := range map[int]string{
		1:  "—",
		7:  "{@dice 2d6} {@lootTable 10 gp Gemstones|DMG|10 gp gems}",
		37: "{@dice 2d6} {@lootTable 10 gp Gemstones|DMG|10 gp gems}; roll {@dice 1d6} times on {@lootTable Magic Item Table A|DMG}",
	} {
		if got := rowFor(hoard, roll); got != want {
			t.Errorf("hoard, %d: %q, want %q", roll, got, want)
		}
	}
	if top := tables["Treasure Hoard: Challenge 17+|DMG"]; top == nil || top.CRMin != 17 || top.CRMax != 30 {
		t.Errorf("17+: %+v", top)
	}
	if x := tables["Individual Treasure: Challenge 5–10|XDMG"]; x == nil || len(x.Rows) != 0 || len(x.Always) != 1 || x.Always[0] != "{@dice 2d8 × 10} GP" {
		t.Errorf("2024 individual: %+v", x)
	}
	if x := tables["Treasure Hoard: Challenge 5–10|XDMG"]; x == nil || len(x.Always) != 2 || !strings.HasPrefix(x.Always[1], "{@dice 1d3} magic items") {
		t.Errorf("2024 hoard: %+v", x)
	}
	if x := tables["Individual Treasure: Challenge 0–4|DMG"]; x == nil || rowFor(x, 96) != "{@dice 1d6} pp" {
		t.Errorf("2014 individual: %+v", x)
	}
	if gems := tables["10 gp Gemstones|DMG"]; gems == nil || gems.Dice != "d12" || len(gems.Rows) != 12 {
		t.Errorf("gems: %+v", gems)
	}
	if w := tables["Wyrmling Dragon Hoard|FTD"]; w == nil || len(w.Always) != 5 || !strings.Contains(w.Always[2], "{@lootTable Wyrmling Dragon Hoard Gems|FTD}") {
		t.Errorf("wyrmling: %+v", w)
	}
	if m := tables["Wyrmling Dragon Hoard Magic Items|FTD"]; m == nil || m.Rows[0].Text != "Common minor item ({@lootTable Magic Item Table A|DMG})" {
		t.Errorf("wyrmling magic items: %+v", m)
	}
	if red := tables["Red Dragon Art Objects|FTD"]; red == nil || red.Dice != "d12" || len(red.Rows) != 12 {
		t.Errorf("red: %+v", red)
	}
	for _, n := range []string{"Trinkets|PHB", "Trinkets|XPHB", "Gothic Trinkets|CoS", "Feywild Trinkets|WBtW", "Aerenal Trinkets|ERLW", "Arcana - Rare|XDMG",
		"Dragon Hoard Mundane Items|FTD", "25 GP Art Objects|XDMG"} {
		if tables[n] == nil {
			t.Errorf("no %s", n)
		}
	}
}

func rowFor(t *body.LootTable, roll int) string {
	for _, r := range t.Rows {
		if r.Min <= roll && roll <= r.Max {
			return r.Text
		}
	}
	return ""
}

func itoa(n int) string { return strconv.Itoa(n) }
