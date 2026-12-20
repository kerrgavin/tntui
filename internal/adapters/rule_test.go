package adapters

import (
	"testing"

	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

// TestRealRules: every variant rule, action, sense and skill converts, the
// 2014 and 2024 versions are grouped, and the rule links in monsters and
// spells ({@action Disengage}, {@sense darkvision}, {@skill Stealth}) all
// resolve.
func TestRealRules(t *testing.T) {
	data := testutil.DataDir(t)
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{Monsters{}, &Spells{}, Rules{}}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	counts := map[model.Kind]int{}
	for _, e := range res.Store.All() {
		switch e.Kind {
		case model.KindVariantRule, model.KindAction, model.KindSense, model.KindSkill:
			if _, _, err := (Rules{}).Convert(e); err != nil {
				t.Errorf("%s: %v", e.Ref(), err)
			}
			counts[e.Kind]++
		}
	}
	if counts[model.KindVariantRule] < 245 || counts[model.KindAction] < 48 || counts[model.KindSense] < 8 || counts[model.KindSkill] < 36 {
		t.Errorf("counts %v", counts)
	}
	for _, ref := range []model.Ref{{Kind: model.KindAction, Name: "Hide", Source: "PHB"},
		{Kind: model.KindSense, Name: "Darkvision", Source: "PHB"}, {Kind: model.KindSkill, Name: "Stealth", Source: "PHB"}} {
		e, ok := res.Store.Get(ref)
		if !ok || len(e.SameAs) == 0 || e.SameAs[0].Source != "XPHB" {
			t.Errorf("%v is not grouped with XPHB", ref)
		}
	}
	// The generated rules (gendata-variantrules.json) are the 2024 DMG's.
	for _, name := range []string{"Milestones", "Alien Technology"} {
		e, ok := res.Store.Get(model.Ref{Kind: model.KindVariantRule, Name: name, Source: "DMG"})
		if !ok || len(e.SameAs) == 0 || e.SameAs[0].Source != "XDMG" {
			t.Errorf("%s|DMG is not grouped with XDMG", name)
		}
	}
	for _, m := range res.Text.Missing {
		switch m.Target.Kind {
		case model.KindVariantRule, model.KindAction, model.KindSense, model.KindSkill:
			t.Errorf("link to %v does not resolve", m.Target)
		}
	}
	for _, k := range []model.Kind{model.KindAction, model.KindSense, model.KindSkill, model.KindVariantRule} {
		if res.Text.NotBuilt[k] != 0 {
			t.Errorf("%d %s links counted as not built", res.Text.NotBuilt[k], k)
		}
	}
	if res.Text.Resolved < 20000 {
		t.Errorf("only %d links resolve", res.Text.Resolved)
	}
}
