package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/model"
)

func TestTemplates(t *testing.T) {
	tpl := Templates{model.KindMonster: {
		decode(t, `{"name": "Drow", "source": "PHB", "apply": {
			"_root": {"speed": {"walk": 30}, "alignment": ["C", "E"]},
			"_mod": {
				"_": {"mode": "addSenses", "senses": [{"type": "darkvision", "range": 120}, {"type": "blindsight", "range": 10}]},
				"languages": {"mode": "appendIfNotExistsArr", "items": "Elvish"},
				"trait": {"mode": "appendArr", "items": {"name": "Fey Ancestry", "entries": ["<$title_short_name$> can't be charmed. DC <$spell_dc__cha$>, <$to_hit__str$> to hit, 1d6<$damage_mod__str$> (<$damage_avg__3.5+str$>), <$unknown__x$>"]}}
			}}}`),
	}}
	base := monster(t, `{"name": "Bandit", "source": "MM", "cr": "1/8", "str": 11, "cha": 14, "speed": {"walk": 25},
		"senses": ["darkvision 60 ft.", "blindsight 30 ft."], "languages": ["Common"]}`)
	cp := monster(t, `{"name": "Drow Bandit", "source": "XX", "alignment": ["N"], "_copy": {"name": "Bandit", "source": "MM",
		"_templates": [{"name": "drow", "source": "phb"}],
		"_mod": {"languages": {"mode": "appendArr", "items": "Undercommon"}}}}`)
	if probs := ResolveCopies(newStore(base, cp), tpl); len(probs) > 0 {
		t.Fatal(probs)
	}
	d := cp.Data
	checks := map[string]string{
		"speed":           `{"walk":30}`,                                // root overrides inherited
		"alignment":       `["N"]`,                                      // but not the copy's own
		"senses":          `["darkvision 120 ft.","blindsight 30 ft."]`, // raised, not lowered
		"languages":       `["Common","Undercommon","Elvish"]`,          // own mods before template mods
		"_copy_templates": `[{"name":"drow","source":"phb"}]`,
		"trait":           `[{"entries":["The drow bandit can't be charmed. DC 12, +2 to hit, 1d6 (3), <$unknown__x$>"],"name":"Fey Ancestry"}]`,
	}
	for k, want := range checks {
		if got := mustJSON(d[k]); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
}

func TestTemplateModes(t *testing.T) {
	tests := []struct {
		name, base, mod, key, want string
	}{
		{"scalarAddHit", `{"action": [{"name": "Bite", "entries": ["{@hit 4} to hit, {@hit -1}"]}]}`,
			`{"action": {"mode": "scalarAddHit", "scalar": 2}}`, "action", `[{"entries":["{@hit 6} to hit, {@hit 1}"],"name":"Bite"}]`},
		{"scalarAddDc", `{"trait": [{"name": "X", "entries": ["{@dc 13|text} or {@dc 9}"]}]}`,
			`{"trait": {"mode": "scalarAddDc", "scalar": 1}}`, "trait", `[{"entries":["{@dc 14} or {@dc 10}"],"name":"X"}]`},
		{"scalarAddProp", `{"save": {"dex": "+2", "con": "-3"}, "hp": {"average": 10}}`,
			`{"save": {"mode": "scalarAddProp", "prop": "*", "scalar": 2}, "hp": {"mode": "scalarAddProp", "prop": "average", "scalar": 5}}`, "save", `{"con":"-1","dex":"+4"}`},
		{"scalarMultProp floor", `{"hp": {"average": 15}}`,
			`{"hp": {"mode": "scalarMultProp", "prop": "average", "scalar": 0.5, "floor": true}}`, "hp", `{"average":7}`},
		{"scalarMultXp plain cr", `{"cr": "2"}`, `{"_": {"mode": "scalarMultXp", "scalar": 1.5, "floor": true}}`, "cr", `{"cr":"2","xp":675}`},
		{"scalarMultXp with xp", `{"cr": {"cr": "2", "xp": 500}}`, `{"_": {"mode": "scalarMultXp", "scalar": 2}}`, "cr", `{"cr":"2","xp":1000}`},
		{"maxSize", `{"size": ["H", "M", "L"]}`, `{"_": {"mode": "maxSize", "max": "L"}}`, "size", `["M","L"]`},
		{"maxSize none fit", `{"size": ["G"]}`, `{"_": {"mode": "maxSize", "max": "L"}}`, "size", `["L"]`},
		{"prefixSuffixStringProp", `{"type": {"type": "humanoid"}}`,
			`{"type": {"mode": "prefixSuffixStringProp", "prop": "type", "prefix": "half-", "suffix": "!"}}`, "type", `{"type":"half-humanoid!"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := monster(t, `{"name": "Base", "source": "MM", `+strings.TrimPrefix(tt.base, "{"))
			cp := monster(t, `{"name": "Copy", "source": "XX", "_copy": {"name": "Base", "source": "MM", "_mod": `+tt.mod+`}}`)
			if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
				t.Fatal(probs)
			}
			if got := mustJSON(cp.Data[tt.key]); got != tt.want {
				t.Errorf("%s = %s, want %s", tt.key, got, tt.want)
			}
		})
	}
}

func TestShortName(t *testing.T) {
	tests := []struct {
		ent          string
		lower, title string
	}{
		{`{"name": "Bandit Captain"}`, "the bandit captain", "The bandit captain"},
		{`{"name": "Adult Red Dragon"}`, "the dragon", "The dragon"},
		{`{"name": "Ancient Blue Dracolich, the Terror"}`, "the dracolich", "The dracolich"},
		{`{"name": "Gundren Rockseeker", "isNamedCreature": true}`, "Gundren", "Gundren"},
		{`{"name": "Captain Xendros", "isNamedCreature": true, "shortName": "Xendros"}`, "Xendros", "Xendros"},
		{`{"name": "Horned Sister", "isNamedCreature": true, "shortName": "the horned sister"}`, "the horned sister", "The Horned Sister"},
		{`{"name": "Booyahg Slave", "shortName": "Goblin"}`, "the goblin", "The goblin"},
		{`{"name": "The Weevil", "isNamedCreature": true, "shortName": true}`, "The Weevil", "The Weevil"},
	}
	for _, tt := range tests {
		e := decode(t, tt.ent)
		if got := shortName(e, false); got != tt.lower {
			t.Errorf("short_name(%s) = %q, want %q", tt.ent, got, tt.lower)
		}
		if got := shortName(e, true); got != tt.title {
			t.Errorf("title_short_name(%s) = %q, want %q", tt.ent, got, tt.title)
		}
	}
}

func TestEvalMath(t *testing.T) {
	tests := map[string]float64{"2.5+3": 5.5, "3.5+-1": 2.5, "2*3+4": 10, "2+3*4": 14, "10/4": 2.5, "-2*-3": 6, "1-2-3": -4}
	for in, want := range tests {
		if got, err := evalMath(in); err != nil || got != want {
			t.Errorf("evalMath(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := evalMath("2+"); err == nil {
		t.Error("evalMath(2+) should fail")
	}
}

func TestLoadTemplatesResolvesCopies(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "bestiary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bestiary", "template.json"), []byte(`{"monsterTemplate": [
		{"name": "Mountain Dwarf", "source": "PHB", "page": 20, "apply": {"_root": {"speed": {"walk": 25}, "type": "dwarf"}}},
		{"name": "Hill Dwarf", "source": "PHB", "_copy": {"name": "Mountain Dwarf", "source": "PHB",
			"_mod": {"_": {"mode": "setProp", "prop": "apply._root.type", "value": "hill dwarf"}}}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tpl, err := LoadTemplates(dir)
	if err != nil {
		t.Fatal(err)
	}
	hill, ok := tpl.find(model.KindMonster, "Hill Dwarf", "PHB")
	if !ok || mustJSON(hill["apply"]) != `{"_root":{"speed":{"walk":25},"type":"hill dwarf"}}` || hill["page"] != nil {
		t.Errorf("Hill Dwarf = %s", mustJSON(hill))
	}
	if empty, err := LoadTemplates(t.TempDir()); err != nil || len(empty) != 0 {
		t.Errorf("missing template.json: %v %v", empty, err)
	}
}
