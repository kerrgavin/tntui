package contexts

import (
	"testing"

	"tntui/internal/body"
	"tntui/internal/model"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// T60: the 2014 templates are listed in :monsters, and every example and
// related creature they name exists.
func TestMonsterTemplatesListed(t *testing.T) {
	a, m := newApp(t, 140, 40)
	typeKeys(a, "/shadow dragon", "enter")
	screenHas(t, screen(a), "│Shadow Dragon Template ", " template ")

	rs, _ := m.search("type:template")
	if len(rs) != 4 {
		t.Fatalf("type:template: %d results", len(rs))
	}
	for _, r := range rs {
		var tm body.MonsterTemplate
		if err := m.env.Catalog.Body(r.Entity, &tm); err != nil {
			t.Fatal(err)
		}
		for _, ref := range append(tm.Examples, tm.Related...) {
			if _, ok := m.env.Catalog.Resolve(ref); !ok {
				t.Errorf("%s: %v doesn't resolve", tm.Name, ref)
			}
		}
	}
	// Edition filters apply: 2024 only hides the 2014 templates.
	m.env.Catalog.SetEdition(model.EditionOne)
	if rs := m.env.Index.Search(search.Query{Kinds: []model.Kind{model.KindMonsterTemplate}}); len(rs) != 0 {
		t.Errorf("2024 only: %d templates", len(rs))
	}
}

// The card links to the sample creature and the 2025 stat blocks, and
// they link back; following and esc return.
func TestMonsterTemplateLinks(t *testing.T) {
	a, m := newApp(t, 140, 50)
	typeKeys(a, "/shadow dragon template", "enter")
	screenHas(t, screen(a), "Shadow Dragon Template · Monster Manual (2014), p. 84", "Living Shadow.",
		"Example: [Young Red Shadow Dragon] MM'14",
		"2025 stat blocks: [Shadow Dragon] MM'25 · [Juvenile Shadow Dragon] MM'25")
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &m.b.Detail.Pager, model.Ref{Kind: model.KindMonster, Name: "Young Red Shadow Dragon", Source: "MM"})
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Young Red Shadow Dragon · Monster Manual (2014)", "Template: [Shadow Dragon Template] MM'14")
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Shadow Dragon Template · Monster Manual (2014)")

	for _, tc := range []struct{ search, line string }{
		{"/half-dragon", "Related template: [Half-Dragon Template] MM'14"},
		{"/adult blue dracolich", "Template: [Dracolich Template] MM'14"},
		{"/quaggoth spore servant", "Template: [Spore Servant Template] MM'14"},
	} {
		b, _ := newApp(t, 140, 40)
		typeKeys(b, tc.search, "enter")
		screenHas(t, screen(b), tc.line)
	}
}
