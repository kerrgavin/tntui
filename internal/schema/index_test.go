package schema

import (
	"reflect"
	"slices"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// T63: a row is a function of its body. Re-indexing every official body
// gives the row the builder stored, and every facet key is documented.
func TestRealIndex(t *testing.T) {
	n := 0
	eachBody(t, func(stored pack.IndexRow, b any) {
		n++
		row := pack.IndexRow{Kind: stored.Kind, Parents: stored.Parents}
		Index(&row, b)
		if row.Page != stored.Page || !sameStrings(row.Aliases, stored.Aliases) || !sameFacets(row.Facets, stored.Facets) {
			t.Errorf("%v: re-indexed page %d, aliases %v, facets %v\n  stored page %d, aliases %v, facets %v",
				stored.Ref(), row.Page, row.Aliases, row.Facets, stored.Page, stored.Aliases, stored.Facets)
		}
		for _, f := range row.Facets {
			if !slices.ContainsFunc(facetDocs[stored.Kind], func(d FacetDoc) bool { return d.Key == f.Key }) {
				t.Errorf("%v: facet %q isn't documented for %s", stored.Ref(), f.Key, stored.Kind)
			}
		}
	})
	t.Logf("%d rows", n)
}

func sameStrings(a, b []string) bool { return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b) }

func sameFacets(a, b []pack.Facet) bool { return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b) }

// An entry written by hand, with no 5etools data behind it, gets its
// columns and filters from its body alone.
func TestIndexHomebrew(t *testing.T) {
	m := &body.Monster{Name: "Bog Lurker", Source: "HB", Page: 3, Size: []string{"L"},
		Type: body.CreatureType{Type: "monstrosity"}, Alignment: []body.Alignment{{Codes: []string{"N"}}},
		CR: &body.ChallengeRating{CR: "4"}, Environments: []string{"swamp"}, Aliases: []string{"Mire Lurker"},
		Legendary: entries.Nodes{entries.Text("…")}}
	row := pack.IndexRow{Kind: model.KindMonster}
	Index(&row, m)
	want := map[string][]string{"cr": {"4"}, "size": {"L"}, "type": {"monstrosity"}, "align": {"N"},
		"env": {"swamp"}, "flag": {"legendary"}}
	if len(row.Facets) != len(want) || row.Page != 3 || !slices.Equal(row.Aliases, []string{"Mire Lurker"}) {
		t.Errorf("row: page %d, aliases %v, facets %v", row.Page, row.Aliases, row.Facets)
	}
	for k, v := range want {
		if got := row.Facet(k); !slices.Equal(got, v) {
			t.Errorf("facet %s = %v, want %v", k, got, v)
		}
	}

	of := &body.OptionalFeature{Name: "Mire Step", Source: "HB", FeatureTypes: []string{"EI"}, Type: "Eldritch Invocation",
		Level: 5, PrereqClasses: []string{"ranger"}}
	row = pack.IndexRow{Kind: model.KindOptionalFeature}
	Index(&row, of)
	for k, v := range map[string][]string{"type": {"invocation"}, "ftype": {"ei"}, "class": {"warlock", "ranger"}, "level": {"5"}} {
		if got := row.Facet(k); !slices.Equal(got, v) {
			t.Errorf("optional feature facet %s = %v, want %v", k, got, v)
		}
	}
}
