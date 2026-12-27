package builder

import (
	"strings"
	"testing"
	"time"

	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

type testBody struct {
	Text   string
	Nodes  entries.Nodes
	Spells []string
}

func TestScanText(t *testing.T) {
	row := func(kind model.Kind, name, src string) pack.IndexRow {
		return pack.IndexRow{Kind: kind, Name: name, Source: src}
	}
	groups := map[string][]converted{
		"MM": {
			{row(model.KindMonster, "Goblin", "MM"), &testBody{
				Text: "{@b see {@creature hobgoblin}} and {@creature Goblin|mm|goblins}, {@creature Bugbear|MM}",
				Nodes: entries.Nodes{
					entries.Entries{Children: entries.Nodes{entries.Text("{@creature bugbear} {@wibble x}")}},
					entries.Unknown{Type: "mystery", Raw: `{"x": "{@creature nope}"}`},
				},
				Spells: []string{"{@spell fireball}"},
			}, nil, nil, nil},
			{row(model.KindMonster, "Hobgoblin", "MM"), &testBody{Text: "{@item longsword|phb}"}, nil, nil, nil},
			{row(model.KindBaseItem, "Longsword", "PHB"), &testBody{}, nil, nil, nil},
		},
	}
	s := scanText(groups, nil)
	if s.Links != 6 || s.Resolved != 3 {
		t.Errorf("links %d resolved %d, want 6 and 3", s.Links, s.Resolved)
	}
	if len(s.Missing) != 1 || s.Missing[0].Target.Name != "Bugbear" || s.Missing[0].Count != 2 || len(s.Missing[0].From) != 1 {
		t.Errorf("missing = %+v", s.Missing)
	}
	if s.NotBuilt[model.KindSpell] != 1 || len(s.NotBuilt) != 1 {
		t.Errorf("not built = %v", s.NotBuilt)
	}
	if s.UnknownTags["wibble"] != 1 || s.UnknownNodes["mystery"] != 1 {
		t.Errorf("unknown tags %v nodes %v", s.UnknownTags, s.UnknownNodes)
	}

	var b strings.Builder
	res := &Result{
		Packs:    []PackSummary{{ID: "MM", Entities: map[model.Kind]int{model.KindMonster: 2}}},
		Problems: []Problem{{Stage: "copy", Ref: model.Ref{Kind: model.KindMonster, Name: "X", Source: "MM"}, Msg: "missing"}, {Stage: "odd", Msg: "other"}},
		Text:     s,
	}
	if err := WriteReport(&b, res, time.Second); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1 packs (0.00 MB), 2 problems", "| monster | 2 |  |", "| Bugbear\\|MM | monster | 2 | Goblin\\|MM |",
		"### Unresolved `_copy` entries (1)", "- [copy] monster X|MM: missing", "### Stage odd (1)",
		"| wibble | 1 |", "| mystery | 1 |", "| spell | 1 |",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, b.String())
		}
	}
}
