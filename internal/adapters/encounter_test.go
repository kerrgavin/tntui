package adapters

import (
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/encounter"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
	"tntui/internal/testutil"
)

// T87: every table of encounters.json and the books' list builds, whole.
func TestRealEncounterTables(t *testing.T) {
	es, err := builder.LoadAdapter(EncounterTables{}, testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	bySource := map[string]int{}
	tables := map[string]*body.EncounterTable{}
	rows := 0
	for i := range es {
		_, b, err := EncounterTables{}.Convert(&es[i])
		if err != nil {
			t.Fatal(err)
		}
		tb := b.(*body.EncounterTable)
		key := tb.Name + "|" + tb.Source
		if tables[key] != nil {
			t.Errorf("two tables named %s", key)
		}
		tables[key] = tb
		bySource[tb.Source]++
		rows += len(tb.Rows)
		for _, p := range schema.Validate(model.KindEncounterTable, tb, schema.Options{}) {
			t.Errorf("%s: %v", key, p)
		}
		if tb.Page == 0 && tb.Source != "FRAiF" && tb.Source != "AATM" && tb.Source != "EFA" {
			t.Errorf("%s: no page", key)
		}
		for j, r := range tb.Rows[1:] { // the rows follow on, with no gaps
			if r.Min != tb.Rows[j].Max+1 || r.Max < r.Min {
				t.Errorf("%s: %d–%d follows %d", key, r.Min, r.Max, tb.Rows[j].Max)
			}
		}
		if n, _, ok := encounter.Average(tb.Dice); !ok || n == 0 {
			t.Errorf("%s: dice %q", key, tb.Dice)
		}
	}
	for src, want := range map[string]int{"XGE": 42, "BGG": 18, "FRAiF": 7, "SatO": 7, "MPP": 5 + 14, "DMG": 4, "BAM": 3,
		"AATM": 3, "GoS": 3, "EFA": 1, "EGW": 4, "MaBJoV": 4, "ERLW": 4} {
		if bySource[src] != want {
			t.Errorf("%s: %d tables, want %d", src, bySource[src], want)
		}
	}
	if len(es) != 93+26 || rows < 2400 {
		t.Errorf("%d tables, %d rows", len(es), rows)
	}

	forest := tables["Forest Encounters (Levels 5–10)|XGE"]
	if forest == nil {
		t.Fatal("no XGE forest table")
	}
	last := forest.Rows[len(forest.Rows)-1]
	if len(forest.Rows) != 63 || forest.Dice != "d100" || last.Max != 100 || forest.LevelMin != 5 || forest.LevelMax != 10 ||
		strings.Join(forest.Environments, ",") != "forest" {
		t.Errorf("forest: %d rows, %s, to %d, levels %d–%d, %v", len(forest.Rows), forest.Dice, last.Max, forest.LevelMin, forest.LevelMax, forest.Environments)
	}
	var names []string
	for _, r := range markup.Refs(forest.Rows[7].Text, model.KindMonster) {
		names = append(names, r.String())
	}
	if got := strings.Join(names, ", "); forest.Rows[7].Min != 8 || got != "goblin boss|MM, goblin|MM" {
		t.Errorf("row 8: %+v, %s", forest.Rows[7], got)
	}
	for _, n := range []string{"Sigil Hive Ward Encounters|SatO", "Chaotic Planar Encounters|MPP", "Airborne Encounters|EFA",
		"Ten-Towns Encounters|FRAiF", "Eiselcross Encounters (Levels 17–20)|EGW", "Outlands Encounters: Fey|MPP",
		"Lower Sharn Street Events|ERLW", "Urban Encounters|DMG"} {
		if tables[n] == nil {
			t.Errorf("no %s", n)
		}
	}
	if a := tables["Astral Sea Encounters|BAM"]; a == nil || a.Rows[0].Attitude == "" || len(a.Footnotes) == 0 {
		t.Errorf("Astral Sea: %+v", a)
	}
}
