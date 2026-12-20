package contexts

import (
	"testing"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newBackgrounds(tb testing.TB) (*tui.App, *Backgrounds) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":bg", "enter")
	return a, a.Context().(*Backgrounds)
}

func TestBackgroundsListAndCards(t *testing.T) {
	a, g := newBackgrounds(t)
	typeKeys(a, "/acolyte", "enter")
	screenHas(t, screen(a), "Backgrounds /acolyte", "│Acolyte", "Insight, Religion", "Magic Initiate",
		"Feat: [Magic Initiate] (Cleric)", "▸PHB'24 · PHB'14")
	typeKeys(a, "v")
	screenHas(t, screen(a), "Feature: Shelter of the Faithful.", "PHB'24 · ▸PHB'14")
	// A prerequisite shows under the name.
	g.Focus(model.Ref{Kind: model.KindBackground, Name: "Gate Warden", Source: "SatO"})
	screenHas(t, screen(a), "Prerequisite: Planescape Campaign")
	// Facets.
	if res, _ := g.search("feat:alert"); len(res) < 2 {
		t.Errorf("feat:alert: %d results", len(res))
	}
	if res, _ := g.search("skill:stealth ed:2024"); len(res) < 2 {
		t.Errorf("skill:stealth ed:2024: %d results", len(res))
	}
}

// From a 2024 background, its feat link opens the feat; {@background}
// links open the background.
func TestBackgroundLinks(t *testing.T) {
	a, g := newBackgrounds(t)
	g.Focus(model.Ref{Kind: model.KindBackground, Name: "Acolyte", Source: "XPHB"})
	a.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, a, &g.b.Detail.Pager, model.Ref{Kind: model.KindFeat, Name: "Magic Initiate", Source: "XPHB"})
	typeKeys(a, "enter")
	if a.Context().Name() != "feats" {
		t.Fatalf("followed to %q", a.Context().Name())
	}
	screenHas(t, screen(a), "Magic Initiate")

	b, _ := newApp(t, 120, 30)
	follow(b, model.Ref{Kind: model.KindBackground, Name: "soldier", Source: "PHB"}) // {@background soldier}
	if b.Context().Name() != "backgrounds" {
		t.Fatalf("followed to %q", b.Context().Name())
	}
	screenHas(t, screen(b), "Soldier · Player's Handbook (2014)")
}
