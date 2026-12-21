package entries

import (
	"reflect"
	"strings"
	"testing"
)

// Fixtures are trimmed copies of real 5etools data.
func TestDecode(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Nodes
	}{
		{
			"text and named entries",
			`["Plain {@b text}.", {"type": "entries", "name": "Nimble Escape", "entries": ["The goblin can take the {@action Disengage} action."]}]`,
			Nodes{
				Text("Plain {@b text}."),
				Entries{Name: "Nimble Escape", Children: Nodes{Text("The goblin can take the {@action Disengage} action.")}},
			},
		},
		{
			"itemSpell (a species' innate spells)",
			`[{"type": "itemSpell", "name": "At will:", "entry": "{@spell nondetection} (self only)"}]`,
			Nodes{Text("At will: {@spell nondetection} (self only)")},
		},
		{
			"untyped name+entries object",
			`[{"name": "Healer", "entries": ["Burney has the benefits of the {@feat healer} feat."]}]`,
			Nodes{Entries{Name: "Healer", Children: Nodes{Text("Burney has the benefits of the {@feat healer} feat.")}}},
		},
		{
			"section, inline, options, variants",
			`[{"type": "section", "name": "Ch", "entries": ["a"]},
			  {"type": "inline", "entries": ["b"]},
			  {"type": "options", "count": 2, "entries": ["c"]},
			  {"type": "variantInner", "name": "V", "entries": ["d"]},
			  {"type": "variantSub", "name": "S", "entries": ["e"]}]`,
			Nodes{
				Entries{Style: StyleSection, Name: "Ch", Children: Nodes{Text("a")}},
				Entries{Style: StyleInline, Children: Nodes{Text("b")}},
				Entries{Style: StyleOptions, Count: 2, Children: Nodes{Text("c")}},
				Entries{Style: StyleVariantInner, Name: "V", Children: Nodes{Text("d")}},
				Entries{Style: StyleVariantSub, Name: "S", Children: Nodes{Text("e")}},
			},
		},
		{
			"insets and quote",
			`[{"type": "inset", "name": "Sidebar", "entries": ["x"]},
			  {"type": "insetReadaloud", "entries": ["y"]},
			  {"type": "quote", "entries": ["z"], "by": "Volo", "from": "Volo's Guide"}]`,
			Nodes{
				Inset{Name: "Sidebar", Children: Nodes{Text("x")}},
				Inset{Style: InsetReadAloud, Children: Nodes{Text("y")}},
				Quote{Children: Nodes{Text("z")}, By: "Volo", From: "Volo's Guide"},
			},
		},
		{
			"list with item and itemSub",
			`[{"type": "list", "style": "list-hang-notitle", "columns": 2, "items": [
				"plain",
				{"type": "item", "name": "Sword.", "entry": "Sharp."},
				{"type": "itemSub", "name": "Hilt.", "entries": ["Ornate."]}]}]`,
			Nodes{List{Style: "list-hang-notitle", Columns: 2, Items: Nodes{
				Text("plain"),
				ListItem{Name: "Sword.", Children: Nodes{Text("Sharp.")}},
				ListItem{Name: "Hilt.", Sub: true, Children: Nodes{Text("Ornate.")}},
			}}},
		},
		{
			"table with roll cells, numbers, dice and bonuses",
			`[{"type": "table", "caption": "Rage", "colLabels": ["d4", "Card", "Dmg", "Bonus", "Speed"], "colStyles": ["col-2 text-center", "col-10"],
			  "rows": [
				[{"type": "cell", "roll": {"exact": 1}, "entry": "Ace of hearts"}, "x", {"type": "dice", "toRoll": [{"number": 1, "faces": 6}], "rollable": true}, {"type": "bonus", "value": 2}, {"type": "bonusSpeed", "value": 10}],
				[{"type": "cell", "roll": {"min": 2, "max": 4, "pad": true}, "entry": "Other"}, 7]
			  ],
			  "footnotes": ["note"]}]`,
			Nodes{Table{
				Caption: "Rage", ColLabels: []string{"d4", "Card", "Dmg", "Bonus", "Speed"}, ColStyles: []string{"col-2 text-center", "col-10"},
				Rows: []Nodes{
					{RollCell{Min: 1, Max: 1, Entry: Nodes{Text("Ace of hearts")}}, Text("x"), Dice{Terms: []DiceTerm{{Number: 1, Faces: 6}}}, Bonus{Value: 2}, Bonus{Value: 10, Speed: true}},
					{RollCell{Min: 2, Max: 4, Pad: true, Entry: Nodes{Text("Other")}}, Text("7")},
				},
				Footnotes: Nodes{Text("note")},
			}},
		},
		{
			"refs, image, statblock, formula, link",
			`[{"type": "refSubclassFeature", "subclassFeature": "Combat Superiority|Fighter||Battle Master||3"},
			  {"type": "refOptionalfeature", "optionalfeature": "Agonizing Blast"},
			  {"type": "refClassFeature", "classFeature": "Rage|Barbarian||1"},
			  {"type": "image", "href": {"type": "internal", "path": "items/x.webp"}, "title": "X", "credit": "Artist"},
			  {"type": "statblock", "tag": "creature", "name": "Goblin", "source": "MM"},
			  {"type": "abilityDc", "name": "Spell", "attributes": ["wis"]},
			  {"type": "abilityAttackMod", "name": "Spell", "attributes": ["int", "wis"]},
			  {"type": "link", "text": "site", "href": {"type": "external", "url": "https://example.com"}}]`,
			Nodes{
				RefEntry{Tag: "subclassFeature", Target: "Combat Superiority|Fighter||Battle Master||3"},
				RefEntry{Tag: "optionalfeature", Target: "Agonizing Blast"},
				RefEntry{Tag: "classFeature", Target: "Rage|Barbarian||1"},
				Image{Href: "items/x.webp", Title: "X", Credit: "Artist"},
				Statblock{Tag: "creature", Name: "Goblin", Source: "MM"},
				AbilityFormula{Name: "Spell", Attributes: []string{"wis"}},
				AbilityFormula{Name: "Spell", Attributes: []string{"int", "wis"}, Attack: true},
				Link{Text: "site", Href: "https://example.com"},
			},
		},
		{
			"spellcasting",
			`[{"type": "spellcasting", "name": "Innate Spellcasting", "headerEntries": ["h"], "ability": "cha", "displayAs": "action",
			   "will": ["{@spell light}"], "daily": {"1e": ["{@spell fly}"], "3e": ["{@spell bless}"]},
			   "spells": {"1": {"slots": 4, "spells": ["{@spell shield}"]}, "0": {"spells": ["{@spell mage hand}"]}},
			   "hidden": ["will"]}]`,
			Nodes{Spellcasting{
				Name: "Innate Spellcasting", Header: Nodes{Text("h")}, Ability: "cha", DisplayAs: "action",
				Hidden: []string{"will"}, Will: []string{"{@spell light}"},
				Uses: []SpellUses{
					{Freq: "daily", Key: "3e", Spells: []string{"{@spell bless}"}},
					{Freq: "daily", Key: "1e", Spells: []string{"{@spell fly}"}},
				},
				Levels: []SpellLevel{
					{Level: 0, Spells: []string{"{@spell mage hand}"}},
					{Level: 1, Slots: 4, Spells: []string{"{@spell shield}"}},
				},
			}},
		},
		{
			"unknown type is preserved",
			`[{"type": "gallery", "images": []}]`,
			Nodes{Unknown{Type: "gallery", Raw: `{"images":[],"type":"gallery"}`}},
		},
		{
			"single non-array value",
			`"just text"`,
			Nodes{Text("just text")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decode mismatch\n got: %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestDecodeInvalidJSON(t *testing.T) {
	if _, err := Decode([]byte(`[`)); err == nil {
		t.Error("expected an error for invalid JSON")
	}
}

func TestWalk(t *testing.T) {
	nodes, _ := Decode([]byte(`[{"type": "entries", "name": "A", "entries": [
		{"type": "list", "items": ["x", {"type": "item", "name": "B", "entry": "y"}]},
		{"type": "table", "rows": [[{"type": "cell", "roll": {"exact": 1}, "entry": "z"}]]}]}]`))
	var texts []string
	Walk(nodes, func(n Node) bool {
		if s, ok := n.(Text); ok {
			texts = append(texts, string(s))
		}
		return true
	})
	if want := []string{"x", "y", "z"}; !reflect.DeepEqual(texts, want) {
		t.Errorf("texts = %v, want %v", texts, want)
	}

	var visited int
	Walk(nodes, func(Node) bool { visited++; return false })
	if visited != 1 {
		t.Errorf("returning false should skip children; visited %d nodes", visited)
	}
}

func TestSpellListHiddenEntries(t *testing.T) {
	sc := SpellcastingFromMap(map[string]any{
		"will":  []any{"{@spell light}", map[string]any{"entry": "{@spell wish}", "hidden": true}, map[string]any{"entry": "{@spell fly}"}},
		"daily": map[string]any{"1e": []any{map[string]any{"entry": "{@spell gate}", "hidden": true}}},
	})
	if len(sc.Will) != 2 || sc.Will[1] != "{@spell fly}" {
		t.Errorf("will = %v", sc.Will)
	}
	if len(sc.Uses) != 1 || sc.Uses[0].Spells != nil {
		t.Errorf("uses = %#v (hidden-only lists should be nil)", sc.Uses)
	}
}

// Grouped headers: the last colLabelRows row labels the columns (T53).
func TestTableColLabelRows(t *testing.T) {
	ns, err := Decode([]byte(`[{"type": "table", "colLabelRows": [["", {"type": "cellHeader", "entry": "Difficulty", "width": 2}], ["Level", "Low", {"type": "cellHeader", "entry": "High"}]], "rows": [["1", "50", "100"]]}]`))
	if err != nil || len(ns) != 1 {
		t.Fatal(err, ns)
	}
	tb, ok := ns[0].(Table)
	if !ok || strings.Join(tb.ColLabels, "|") != "Level|Low|High" {
		t.Errorf("labels %q", tb.ColLabels)
	}
}
