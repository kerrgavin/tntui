package contexts

import (
	"testing"

	"tntui/internal/model"
)

func TestRulesHideVersions(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, ":rules", "enter", "/hide", "enter")
	expect(t, snap(t, tm), "XPHB", "Rules /hide", "DC 15 Dexterity ([Stealth]) check", "▸PHB'24 · PHB'14")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "PHB", "1 action", "PHB'24 · ▸PHB'14")
}

func TestRulesKinds(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	typeKeys(a, ":ru", "enter")
	r := a.Context().(*Rules)
	typeKeys(a, "/cover", "enter")
	screenHas(t, screen(a), "│Cover ", "rule", "Core Rule")
	kindsOf := func(q string) map[model.Kind]int {
		res, _ := r.search(q)
		out := map[model.Kind]int{}
		for _, x := range res {
			out[r.env.Catalog.Entity(x.Entity).Row.Kind]++
		}
		return out
	}
	if k := kindsOf("k:skill"); len(k) != 1 || k[model.KindSkill] < 18 {
		t.Errorf("k:skill: %v", k)
	}
	if k := kindsOf("-k:rule"); k[model.KindVariantRule] != 0 || k[model.KindAction] == 0 {
		t.Errorf("-k:rule: %v", k)
	}
	if k := kindsOf("k:monster"); k[model.KindMonster] != 0 || len(k) != 4 {
		t.Errorf("k:monster: %v", k)
	}
	if k := kindsOf("time:bonus"); len(k) != 1 || k[model.KindAction] == 0 {
		t.Errorf("time:bonus: %v", k)
	}
}
