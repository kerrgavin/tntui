package entries

import (
	"encoding/json"
	"reflect"
	"testing"

	"tntui/internal/testutil"
)

// allTypes covers every node type.
const allTypes = `[
	"text {@b bold}",
	{"type": "entries", "name": "A", "entries": ["a", {"type": "options", "count": 2, "entries": ["o"]}]},
	{"type": "inset", "name": "I", "entries": ["i"]},
	{"type": "quote", "entries": ["q"], "by": "B"},
	{"type": "list", "style": "s", "columns": 2, "items": ["x", {"type": "itemSub", "name": "N", "entry": "y"}]},
	{"type": "table", "caption": "C", "colLabels": ["d6", "x"], "colStyles": ["a", "b"], "rows": [
		[{"type": "cell", "roll": {"min": 1, "max": 3}, "entry": "c"}, {"type": "dice", "toRoll": [{"number": 2, "faces": 6, "modifier": 1}]}],
		[{"type": "bonus", "value": -1}, {"type": "bonusSpeed", "value": 10}]], "footnotes": ["f"]},
	{"type": "refClassFeature", "classFeature": "Rage|Barbarian||1"},
	{"type": "image", "href": {"type": "internal", "path": "p"}},
	{"type": "statblock", "tag": "creature", "name": "Goblin", "source": "MM"},
	{"type": "abilityDc", "name": "Spell", "attributes": ["wis"]},
	{"type": "link", "text": "t", "href": {"type": "external", "url": "u"}},
	{"type": "spellcasting", "name": "S", "headerEntries": ["h"], "will": ["w"], "daily": {"1e": ["d"]}, "spells": {"1": {"slots": 2, "spells": ["s"]}}},
	{"type": "somethingNew", "x": 1}
]`

func roundTrip(t *testing.T, in Nodes) Nodes {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Nodes
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	return out
}

func TestJSONRoundTrip(t *testing.T) {
	in, err := Decode([]byte(allTypes))
	if err != nil {
		t.Fatal(err)
	}
	if out := roundTrip(t, in); !reflect.DeepEqual(in, out) {
		t.Errorf("round trip mismatch\n in: %#v\nout: %#v", in, out)
	}
	if out := roundTrip(t, nil); out != nil {
		t.Errorf("nil round-tripped to %#v", out)
	}
}

func TestJSONTextIsPlainString(t *testing.T) {
	b, _ := json.Marshal(Nodes{Text("hi"), Entries{Name: "N"}})
	if want := `["hi",{"t":"entries","name":"N"}]`; string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestJSONUnknownTypeTag(t *testing.T) {
	var ns Nodes
	if err := json.Unmarshal([]byte(`[{"t":"nope"}]`), &ns); err == nil {
		t.Error("expected an error for an unknown type tag")
	}
}

// TestJSONRoundTripMVPData round-trips every entries tree in the MVP data.
func TestJSONRoundTripMVPData(t *testing.T) {
	trees := 0
	for _, file := range testutil.MVPFiles(t) {
		var visit func(v any)
		visit = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				for k, child := range v {
					if k == "_copy" || k == "_versions" {
						continue
					}
					if entryFields[k] {
						in := FromValue(child)
						if out := roundTrip(t, in); !reflect.DeepEqual(in, out) {
							t.Fatalf("%s: round trip mismatch for %q", file, k)
						}
						trees++
						continue
					}
					visit(child)
				}
			case []any:
				for _, c := range v {
					visit(c)
				}
			}
		}
		visit(testutil.ReadJSON(t, file))
	}
	t.Logf("round-tripped %d entries trees", trees)
}
