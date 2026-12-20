package builder

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tntui/internal/model"
)

// decode parses JSON the way ReadJSON does (numbers as json.Number).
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

// normal re-encodes v so values compare independent of number types.
func normal(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func newStore(es ...*RawEntity) *Store {
	s := &Store{byKey: map[string]*RawEntity{}}
	for _, e := range es {
		s.add(e)
	}
	return s
}

func monster(t *testing.T, js string) *RawEntity {
	m := decode(t, js)
	return &RawEntity{Kind: model.KindMonster, Name: m["name"].(string), Source: m["source"].(string), Data: m}
}

const goblin = `{"name": "Goblin", "source": "MM", "page": 166, "srd": true, "hp": {"average": 7},
	"environment": ["forest"], "trait": [{"name": "Nimble Escape", "entries": ["x"]}],
	"action": [{"name": "Scimitar", "entries": ["a"]}, {"name": "Shortbow", "entries": ["b"]}],
	"languages": ["Common", "Goblin"]}`

func TestModes(t *testing.T) {
	tests := []struct {
		name string
		mod  string // the _mod object
		want string // expected value of the "check" property path, as JSON
		path string
	}{
		{"prependArr", `{"action": {"mode": "prependArr", "items": {"name": "Multiattack"}}}`,
			`["Multiattack", "Scimitar", "Shortbow"]`, "action.names"},
		{"appendArr", `{"action": [{"mode": "appendArr", "items": [{"name": "Bite"}]}]}`,
			`["Scimitar", "Shortbow", "Bite"]`, "action.names"},
		{"appendArr creates", `{"reaction": {"mode": "appendArr", "items": {"name": "Parry"}}}`,
			`["Parry"]`, "reaction.names"},
		{"appendIfNotExistsArr", `{"languages": {"mode": "appendIfNotExistsArr", "items": ["Goblin", "Orc"]}}`,
			`["Common", "Goblin", "Orc"]`, "languages"},
		{"replaceArr by name", `{"action": {"mode": "replaceArr", "replace": "Scimitar", "items": [{"name": "Club"}, {"name": "Dagger"}]}}`,
			`["Club", "Dagger", "Shortbow"]`, "action.names"},
		{"replaceArr by regex", `{"action": {"mode": "replaceArr", "replace": {"regex": "^short", "flags": "i"}, "items": {"name": "Sling"}}}`,
			`["Scimitar", "Sling"]`, "action.names"},
		{"replaceArr by index", `{"languages": {"mode": "replaceArr", "replace": {"index": 0}, "items": "Draconic"}}`,
			`["Draconic", "Goblin"]`, "languages"},
		{"replaceArr string", `{"languages": {"mode": "replaceArr", "replace": "Goblin", "items": "Orc"}}`,
			`["Common", "Orc"]`, "languages"},
		{"replaceOrAppendArr miss", `{"action": {"mode": "replaceOrAppendArr", "replace": "Bite", "items": {"name": "Bite"}}}`,
			`["Scimitar", "Shortbow", "Bite"]`, "action.names"},
		{"insertArr", `{"action": {"mode": "insertArr", "index": 1, "items": {"name": "Club"}}}`,
			`["Scimitar", "Club", "Shortbow"]`, "action.names"},
		{"insertArr -1", `{"action": {"mode": "insertArr", "index": -1, "items": {"name": "Club"}}}`,
			`["Scimitar", "Shortbow", "Club"]`, "action.names"},
		{"removeArr names", `{"action": {"mode": "removeArr", "names": "Scimitar"}}`,
			`["Shortbow"]`, "action.names"},
		{"removeArr force", `{"action": {"mode": "removeArr", "names": ["Nope", "Shortbow"], "force": true}}`,
			`["Scimitar"]`, "action.names"},
		{"removeArr items", `{"languages": {"mode": "removeArr", "items": "Common"}}`,
			`["Goblin"]`, "languages"},
		{"setProp under prop", `{"hp": {"mode": "setProp", "prop": "average", "value": 12}}`,
			`12`, "hp.average"},
		{"setProp root", `{"_": {"mode": "setProp", "prop": "speed.fly", "value": 30}}`,
			`30`, "speed.fly"},
		{"remove", `{"trait": "remove"}`, `null`, "trait"},
		{"star applies to entry props", `{"*": {"mode": "removeArr", "names": "Nimble Escape", "force": true}}`,
			`[]`, "trait.names"},
		{"ordinary props before star", `{"*": {"mode": "removeArr", "names": "Club", "force": true}, "action": {"mode": "appendArr", "items": {"name": "Club"}}}`,
			`["Scimitar", "Shortbow"]`, "action.names"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := monster(t, goblin)
			cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Goblin", "source": "MM", "_mod": `+tt.mod+`}}`)
			if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
				t.Fatalf("problems: %v", probs)
			}
			got := pick(cp.Data, tt.path)
			if !reflect.DeepEqual(normal(t, got), normal(t, decode(t, `{"v":`+tt.want+`}`)["v"])) {
				t.Errorf("%s = %s, want %s", tt.path, mustJSON(got), tt.want)
			}
			if _, ok := cp.Data["_copy"]; ok {
				t.Error("_copy left in result")
			}
		})
	}
}

// pick reads a dotted path; a final ".names" maps an array to its names.
func pick(m map[string]any, path string) any {
	parts := strings.Split(path, ".")
	if parts[len(parts)-1] == "names" {
		arr, _ := m[parts[0]].([]any)
		names := []any{}
		for _, el := range arr {
			names = append(names, nameOf(el))
		}
		return names
	}
	v, _ := getPath(m, parts)
	return v
}

// mustJSON encodes v compactly, without escaping <, > and &.
func mustJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

func TestInheritance(t *testing.T) {
	base := monster(t, goblin)
	cp := monster(t, `{"name": "Boss", "source": "XX", "hp": {"average": 20}, "languages": null,
		"_copy": {"name": "Goblin", "source": "MM", "_preserve": {"page": true}}}`)
	ResolveCopies(newStore(base, cp), nil)
	d := cp.Data
	if d["page"] == nil || d["srd"] != nil || d["environment"] != nil {
		t.Errorf("page should be preserved, srd and environment dropped: %v", mustJSON(d))
	}
	if _, ok := d["languages"]; ok {
		t.Error("explicit null should delete the inherited property")
	}
	if mustJSON(d["hp"]) != `{"average":20}` || d["trait"] == nil {
		t.Errorf("own fields should win and others be inherited: %v", mustJSON(d))
	}
	if cp.CopiedFrom == nil || cp.CopiedFrom.Name != "Goblin" {
		t.Errorf("CopiedFrom = %v", cp.CopiedFrom)
	}
	// The base must not share structure with the copy.
	d["trait"].([]any)[0].(map[string]any)["name"] = "changed"
	if nameOf(base.Data["trait"].([]any)[0]) != "Nimble Escape" {
		t.Error("copy shares structure with its base")
	}
}

func TestChainsCyclesAndMissing(t *testing.T) {
	base := monster(t, goblin)
	mid := monster(t, `{"name": "Mid", "source": "XX", "_copy": {"name": "Goblin", "source": "MM",
		"_mod": {"action": {"mode": "appendArr", "items": {"name": "Bite"}}}}}`)
	top := monster(t, `{"name": "Top", "source": "XX", "_copy": {"name": "mid", "source": "xx",
		"_mod": {"action": {"mode": "removeArr", "names": "Scimitar"}}}}`)
	a := monster(t, `{"name": "A", "source": "XX", "_copy": {"name": "B", "source": "XX"}}`)
	b := monster(t, `{"name": "B", "source": "XX", "_copy": {"name": "A", "source": "XX"}}`)
	lost := monster(t, `{"name": "Lost", "source": "XX", "_copy": {"name": "Nobody", "source": "XX"}}`)
	later := monster(t, `{"name": "Later", "source": "XX", "_copy": {"name": "Goblin", "source": "MM",
		"_templates": [{"name": "Drow", "source": "MTF"}]}}`)

	// Order the chain child first to check bases resolve on demand.
	probs := ResolveCopies(newStore(top, mid, base, a, b, lost, later), nil)
	if got := mustJSON(pick(top.Data, "action.names")); got != `["Shortbow","Bite"]` {
		t.Errorf("chained copy actions = %s", got)
	}
	msgs := map[string]string{}
	for _, p := range probs {
		msgs[p.Ref.Name] = p.Msg
	}
	for name, want := range map[string]string{"A": "unresolved", "B": "cycle through A", "Lost": "not found", "Later": "templates not found: Drow|MTF"} {
		if !strings.Contains(msgs[name], want) {
			t.Errorf("%s: problem %q, want it to mention %q", name, msgs[name], want)
		}
	}
	if _, ok := later.Data["_copy"]; !ok {
		t.Error("an unresolved copy should keep its raw data")
	}
}

func TestModErrorsAreReported(t *testing.T) {
	base := monster(t, goblin)
	cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Goblin", "source": "MM",
		"_mod": {"action": [{"mode": "replaceArr", "replace": "Nope", "items": {"name": "X"}},
			{"mode": "appendArr", "items": {"name": "Y"}}]}}}`)
	probs := ResolveCopies(newStore(base, cp), nil)
	if len(probs) != 1 || !strings.Contains(probs[0].Msg, "replaceArr") {
		t.Errorf("problems = %v", probs)
	}
	if got := mustJSON(pick(cp.Data, "action.names")); got != `["Scimitar","Shortbow","Y"]` {
		t.Errorf("later mods should still apply: %s", got)
	}
}

func TestRefOfClassKinds(t *testing.T) {
	c := decode(t, `{"name": "Thing", "source": "TCE", "className": "Fighter", "classSource": "PHB",
		"subclassShortName": "Champion", "subclassSource": "PHB", "level": 3, "shortName": "Champ"}`)
	tests := map[model.Kind]string{
		model.KindSubclass:        "Champ|Fighter|PHB",
		model.KindSubclassFeature: "Thing|Fighter|PHB|Champion|PHB|3",
		model.KindClassFeature:    "Thing|Fighter|PHB|3",
		model.KindMonster:         "Thing",
	}
	mv := decode(t, `{"name": "Vorpal", "inherits": {"source": "DMG"}}`)
	if ref, _ := RefOf(model.KindMagicVariant, mv); ref.Source != "DMG" {
		t.Errorf("magic variant source should fall back to inherits: %v", ref)
	}
	for kind, want := range tests {
		ref, err := RefOf(kind, c)
		if err != nil || ref.Name != want || ref.Source != "TCE" {
			t.Errorf("%v: %v %v, want %s|TCE", kind, ref, err, want)
		}
	}
}
