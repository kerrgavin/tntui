package contexts

import (
	"strconv"
	"testing"

	"tntui/internal/model"
)

func TestOptionsContext(t *testing.T) {
	a, _ := newApp(t, 140, 30)
	for _, cmd := range []string{":options", ":opt"} {
		typeKeys(a, cmd, "enter")
		if a.Context().Name() != "options" {
			t.Fatalf("%s opened %q", cmd, a.Context().Name())
		}
	}
	o := a.Context().(*Options)
	typeKeys(a, "/agonizing", "enter")
	screenHas(t, screen(a), "Options /agonizing", "│Agonizing Blast", "Invocation", "Level 2+ Warlock",
		"Agonizing Blast · Player's Handbook (2024)", "Type: Eldritch Invocation")

	// What a 5th-level warlock can take.
	cat := o.env.Catalog
	res, _ := o.search("type:invocation level:<=5")
	if len(res) < 30 {
		t.Errorf("type:invocation level:<=5: %d results", len(res))
	}
	for _, r := range res {
		row := &cat.Entity(r.Entity).Row
		n, _ := strconv.Atoi(row.Facet("level")[0])
		if n > 5 || row.Facet("type")[0] != "invocation" {
			t.Errorf("%s: level %v type %v", row.Ref(), row.Facet("level"), row.Facet("type"))
		}
	}
	for q, min := range map[string]int{"type:maneuver": 20, "type:metamagic": 10, "consumes:\"sorcery point\"": 10,
		"type:\"fighting style\" class:paladin": 5, "type:infusion": 10} {
		if res, _ := o.search(q); len(res) < min {
			t.Errorf("%s: %d results, want at least %d", q, len(res), min)
		}
	}
}

// {@optfeature} links open the context on the linked version.
func TestFollowOptFeatureLink(t *testing.T) {
	a, _ := newApp(t, 140, 30)
	follow(a, model.Ref{Kind: model.KindOptionalFeature, Name: "riposte", Source: "PHB"})
	if a.Context().Name() != "options" {
		t.Fatalf("followed to %q", a.Context().Name())
	}
	screenHas(t, screen(a), "Riposte · Player's Handbook (2014)", "Cost: 1 Superiority Die", "Type: Maneuver, Battle Master")
}
