package sources

import (
	"sort"
	"testing"

	"tntui/internal/model"
	"tntui/internal/testutil"
)

func fixture(t *testing.T) *Catalog {
	t.Helper()
	books := []rawSource{
		{ID: "PHB", Name: "Player's Handbook (2014)", Published: "2014-08-19", Group: "core"},
		{ID: "XPHB", Name: "Player's Handbook (2024)", Published: "2024-09-17", Group: "core"},
		{ID: "EGW", Name: "Explorer's Guide to Wildemount", Published: "2020-03-17", Group: "setting"},
		{ID: "PS-Z", Name: "Plane Shift: Zendikar", Published: "2016-04-27", Group: "setting-alt"},
		{ID: "NEW", Name: "Mystery", Published: "2030-01-01", Group: "brand-new-group"},
	}
	advs := []rawSource{
		{ID: "CoS", Name: "Curse of Strahd", Published: "2016-03-15", Group: "supplement"},
		{ID: "TftYP-AtG", Name: "Against the Giants", Published: "2017-04-04", Group: "supplement", ParentSource: "TftYP"},
		{ID: "DD", Name: "Dangerous Designs", Published: "2020-03-17", Group: "supplement", ParentSource: "EGW"},
	}
	c, err := build(books, advs)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClassification(t *testing.T) {
	c := fixture(t)
	tests := []struct {
		id      string
		kind    model.SourceKind
		edition model.Edition
		pack    string
	}{
		{"PHB", model.SourceRulebook, model.EditionClassic, "PHB"},
		{"xphb", model.SourceRulebook, model.EditionOne, "XPHB"}, // case-insensitive; date on the boundary
		{"CoS", model.SourceAdventure, model.EditionClassic, "CoS"},
		{"TftYP-AtG", model.SourceAdventure, model.EditionClassic, "TftYP"}, // parent from extraSources
		{"DD", model.SourceAdventure, model.EditionClassic, "EGW"},          // adventure printed in a rulebook
		{"PSZ", model.SourceRulebook, model.EditionClassic, "PSZ"},          // alias of PS-Z
		{"UATheMysticClass", model.SourcePlaytest, model.EditionClassic, "UATheMysticClass"},
		{"MisMV2", model.SourceRulebook, model.EditionOne, "MisMV2"},
		{"NEW", model.SourceUnknown, model.EditionOne, "NEW"}, // unknown books.json group
	}
	for _, tt := range tests {
		info, ok := c.Lookup(tt.id)
		if !ok {
			t.Errorf("%s: not found", tt.id)
			continue
		}
		if info.Kind != tt.kind || info.Edition != tt.edition {
			t.Errorf("%s: kind %v edition %v, want %v %v", tt.id, info.Kind, info.Edition, tt.kind, tt.edition)
		}
		if got := c.PackID(tt.id); got != tt.pack {
			t.Errorf("PackID(%s) = %s, want %s", tt.id, got, tt.pack)
		}
	}
	if info, _ := c.Lookup("PSZ"); info.ID != "PSZ" || info.Name != "Plane Shift: Zendikar" {
		t.Errorf("alias should keep its id and borrow metadata: %#v", info)
	}
	if got := c.PackID("Nope"); got != "Nope" {
		t.Errorf("unknown source should map to itself, got %s", got)
	}
}

func TestUnknown(t *testing.T) {
	c := fixture(t)
	got := c.Unknown([]string{"PHB", "Nope", "NEW", "Nope", "psz"})
	if want := []string{"NEW", "Nope"}; !equal(got, want) {
		t.Errorf("Unknown() = %v, want %v", got, want)
	}
}

func TestExtraSourceDuplicateIsAnError(t *testing.T) {
	if _, err := build([]rawSource{{ID: "TftYP", Name: "x", Group: "supplement"}}, nil); err == nil {
		t.Error("an extra source that appears in books.json should be an error")
	}
}

// TestSurveyMVPData checks every source used by MVP entities is classified.
func TestSurveyMVPData(t *testing.T) {
	c, err := Load(testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, f := range testutil.MVPFiles(t) {
		root, _ := testutil.ReadJSON(t, f).(map[string]any)
		for _, v := range root {
			arr, _ := v.([]any)
			for _, e := range arr {
				m, _ := e.(map[string]any)
				src, _ := m["source"].(string)
				if inh, ok := m["inherits"].(map[string]any); ok && src == "" {
					src, _ = inh["source"].(string)
				}
				if src != "" {
					used[src] = true
				}
			}
		}
	}
	ids := make([]string, 0, len(used))
	for id := range used {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if unknown := c.Unknown(ids); len(unknown) > 0 {
		t.Errorf("unclassified sources: %v", unknown)
	}
	kinds := map[model.SourceKind]int{}
	packs := map[string]bool{}
	for _, id := range ids {
		info, _ := c.Lookup(id)
		kinds[info.Kind]++
		packs[c.PackID(id)] = true
	}
	t.Logf("%d sources with MVP content → %d packs; by kind: %v", len(ids), len(packs), kinds)
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
