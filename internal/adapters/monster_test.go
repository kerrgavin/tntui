package adapters

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func asJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestConvertMonsterShapes(t *testing.T) {
	m := convertMonster(decode(t, `{
		"name": "Werewolf", "source": "XMM", "page": 330, "size": ["M"],
		"type": {"type": "monstrosity", "tags": ["shapechanger", {"tag": "dwarf", "prefix": "Hill", "prefixHidden": true}], "swarmSize": "T"},
		"alignment": [{"alignment": ["C", "E"], "chance": 70}, {"special": "any"}],
		"ac": [12, {"ac": 16, "from": ["{@item plate armor|xphb}"]}, {"ac": 18, "condition": "with {@spell mage armor}", "braces": true}, {"special": "varies"}],
		"hp": {"average": 71, "formula": "11d8 + 22"},
		"speed": {"walk": 30, "fly": {"number": 60, "condition": "(hybrid form only)"}, "canHover": true,
			"alternate": {"walk": [{"number": 40, "condition": "in wolf form"}]}, "choose": {"from": ["climb", "swim"], "amount": 20, "note": "(DM's choice)"}},
		"initiative": {"proficiency": 1},
		"str": 15, "dex": 13, "con": 14, "int": {"special": "—"}, "wis": 11, "cha": 10,
		"save": {"wis": "+3", "str": "+5"},
		"skill": {"stealth": "+4", "perception": "+4", "other": [{"oneOf": {"arcana": "+7", "history": "+7"}}], "special": "see below"},
		"senses": ["darkvision 60 ft."], "passive": 14,
		"resist": ["cold", {"resist": ["bludgeoning", {"resist": ["fire"], "note": "inner"}], "note": "from nonmagical attacks", "cond": true}, {"special": "spells"}],
		"conditionImmune": [{"conditionImmune": ["charmed"], "preNote": "While masked:"}],
		"languages": ["Common"], "cr": {"cr": "5", "lair": "6", "xpLair": 2300},
		"gear": ["dagger|xphb", {"item": "javelin|xphb", "quantity": 3}],
		"trait": [{"name": "Regeneration", "entries": ["It regains 10 HP."]}],
		"action": [{"name": "Bite", "entries": ["{@atkr m} {@hit 5}"]}],
		"legendaryActions": 2, "legendaryGroup": {"name": "Wolf", "source": "XMM"},
		"spellcasting": [{"type": "spellcasting", "name": "Spellcasting", "ability": "cha", "displayAs": "action", "will": ["{@spell light}"]}],
		"isNpc": true, "_copy_templates": [{"name": "Drow", "source": "PHB"}]
	}`))
	checks := map[string]any{
		"short":      []any{m.ShortName, m.ShortNameTitle},
		"type":       m.Type,
		"alignment":  m.Alignment,
		"ac":         m.AC,
		"speed":      []any{m.Speed, m.SpeedNote},
		"init":       m.Initiative,
		"abilities":  m.Abilities,
		"saves":      m.Saves,
		"skills":     []any{m.Skills, m.SkillsOneOf, m.SkillSpecial},
		"resist":     m.Resist,
		"condImmune": m.ConditionImmune,
		"cr":         m.CR,
		"gear":       m.Gear,
		"misc":       []any{m.Passive, m.LegendaryActions, m.LegendaryGroup, m.IsNPC, m.Templates, m.Spellcasting[0].DisplayAs},
	}
	want := map[string]string{
		"short":      `["the werewolf","The werewolf"]`,
		"type":       `{"type":"monstrosity","tags":[{"tag":"shapechanger"},{"tag":"dwarf","prefix":"Hill","prefixHidden":true}],"swarmSize":"T"}`,
		"alignment":  `[{"codes":["C","E"],"chance":70},{"special":"any"}]`,
		"ac":         `[{"ac":12},{"ac":16,"from":["{@item plate armor|xphb}"]},{"ac":18,"cond":"with {@spell mage armor}","braces":true},{"special":"varies"}]`,
		"speed":      `[[{"mode":"walk","n":30},{"mode":"fly","n":60,"cond":"(hybrid form only)","hover":true},{"mode":"walk","n":40,"cond":"in wolf form","alt":true},{"mode":"choose","n":20,"choose":["climb","swim"]}],"(DM's choice)"]`,
		"init":       `{"proficiency":1}`,
		"abilities":  `[{"score":15},{"score":13},{"score":14},{"special":"—"},{"score":11},{"score":10}]`,
		"saves":      `[{"name":"str","value":"+5"},{"name":"wis","value":"+3"}]`,
		"skills":     `[[{"name":"perception","value":"+4"},{"name":"stealth","value":"+4"}],[[{"name":"arcana","value":"+7"},{"name":"history","value":"+7"}]],"see below"]`,
		"resist":     `[{"type":"cold"},{"note":"from nonmagical attacks","cond":true,"list":[{"type":"bludgeoning"},{"note":"inner","list":[{"type":"fire"}]}]},{"special":"spells"}]`,
		"condImmune": `[{"pre":"While masked:","list":[{"type":"charmed"}]}]`,
		"cr":         `{"cr":"5","lair":"6","xpLair":2300}`,
		"gear":       `[{"item":"dagger|xphb"},{"item":"javelin|xphb","qty":3}]`,
		"misc":       `["14",2,{"Kind":"legendarygroup","Name":"Wolf","Source":"XMM"},true,["Drow|PHB"],"action"]`,
	}
	for k, v := range checks {
		if got := asJSON(v); got != want[k] {
			t.Errorf("%s:\n got  %s\n want %s", k, got, want[k])
		}
	}
	if len(m.Traits) != 1 || len(m.Actions) != 1 {
		t.Errorf("traits/actions not converted: %v %v", m.Traits, m.Actions)
	}
}

// TestRealMonsters runs the adapter over the real data through copy
// resolution, version expansion and signals, and checks that every body
// converts, has no unknown entry nodes and survives a JSON round trip.
func TestRealMonsters(t *testing.T) {
	data := testutil.DataDir(t)
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{Monsters{}}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	var monsters, unknown int
	for _, e := range res.Store.All() {
		_, bd, err := (Monsters{}).Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		raw, err := json.Marshal(bd)
		if err != nil {
			t.Fatalf("%s: %v", e.Ref(), err)
		}
		if e.Kind != model.KindMonster {
			continue
		}
		monsters++
		var back body.Monster
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("%s: %v", e.Ref(), err)
		}
		if !reflect.DeepEqual(&back, bd) {
			want := reflect.ValueOf(bd).Elem()
			got := reflect.ValueOf(back)
			for i := 0; i < want.NumField(); i++ {
				if !reflect.DeepEqual(want.Field(i).Interface(), got.Field(i).Interface()) {
					t.Errorf("%s: field %s changes in a JSON round trip: %#v -> %#v", e.Ref(), want.Type().Field(i).Name, want.Field(i).Interface(), got.Field(i).Interface())
				}
			}
		}
		m := bd.(*body.Monster)
		for _, ns := range []entries.Nodes{m.Traits, m.Actions, m.Bonus, m.Reactions, m.Legendary, m.Mythic, m.Variants} {
			entries.Walk(ns, func(n entries.Node) bool {
				if _, ok := n.(entries.Unknown); ok {
					unknown++
				}
				return true
			})
		}
		if m.Name != e.Name || m.Source != e.Source || m.Type.Type == "" && m.Type.Choose == nil {
			t.Errorf("%s: body is missing its name, source or type", e.Ref())
		}
	}
	if unknown > 0 {
		t.Errorf("%d unknown entry nodes", unknown)
	}
	t.Logf("%d monsters converted; %d packs", monsters, len(res.Packs))
}
