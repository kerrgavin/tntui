package contexts

import (
	"testing"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newConditions(tb testing.TB) (*tui.App, *Conditions) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":co", "enter")
	return a, a.Context().(*Conditions)
}

func TestConditionsExhaustionVersions(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, ":conditions", "enter", "/exhaus", "enter")
	expect(t, snap(t, tm), "XPHB", "Conditions /exhaus", "D20 Tests Affected.", "▸PHB'24 · PHB'14")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "PHB", "lead to a special condition called exhaustion", "PHB'24 · ▸PHB'14")
}

func TestConditionsListAndKinds(t *testing.T) {
	a, c := newConditions(t)
	screenHas(t, screen(a), "│Blinded ", "condition")
	res, _ := c.search("k:disease")
	if len(res) < 20 {
		t.Errorf("k:disease: %d results", len(res))
	}
	for _, r := range res {
		if k := c.env.Catalog.Entity(r.Entity).Row.Kind; k != model.KindDisease {
			t.Errorf("k:disease found a %s", k)
		}
	}
	if res, _ := c.search("k:monster goblin"); len(res) != 0 {
		t.Errorf("k:monster leaked %d results into conditions", len(res))
	}
	typeKeys(a, "/concentration", "enter")
	screenHas(t, screen(a), "status", "Status")
	c.Focus(model.Ref{Kind: model.KindDisease, Name: "Cackle Fever", Source: "XDMG"})
	screenHas(t, screen(a), "Magical Contagion")
}
