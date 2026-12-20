package adapters

import (
	"testing"

	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

// TestRealConditions: every condition, disease and status converts, 2014
// and 2024 versions are grouped, and the condition and status links in
// monsters and spells all resolve.
func TestRealConditions(t *testing.T) {
	data := testutil.DataDir(t)
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{Monsters{}, &Spells{}, Conditions{}}}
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
		case model.KindCondition, model.KindDisease, model.KindStatus:
			if _, _, err := (Conditions{}).Convert(e); err != nil {
				t.Errorf("%s: %v", e.Ref(), err)
			}
			counts[e.Kind]++
		}
	}
	if counts[model.KindCondition] < 30 || counts[model.KindDisease] < 29 || counts[model.KindStatus] < 5 {
		t.Errorf("counts %v", counts)
	}
	for _, name := range []string{"Grappled", "Exhaustion"} {
		e, ok := res.Store.Get(model.Ref{Kind: model.KindCondition, Name: name, Source: "PHB"})
		if !ok || len(e.SameAs) == 0 || e.SameAs[0].Source != "XPHB" {
			t.Errorf("%s|PHB is not grouped with XPHB", name)
		}
	}
	for _, m := range res.Text.Missing {
		switch m.Target.Kind {
		case model.KindCondition, model.KindDisease, model.KindStatus:
			t.Errorf("link to %v does not resolve", m.Target)
		}
	}
	for _, k := range []model.Kind{model.KindCondition, model.KindStatus} {
		if n := res.Text.NotBuilt[k]; n != 0 {
			t.Errorf("%d %s links counted as not built", n, k)
		}
	}
}
