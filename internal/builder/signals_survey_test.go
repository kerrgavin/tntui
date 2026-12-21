package builder

import (
	"testing"

	"tntui/internal/model"
)

// TestSignalsSurvey runs SetSignals on the real data with the shipped
// overrides. Any problem means the overrides need a decision (or the code
// a fix): a new same-name case, a stale override or a dangling link.
func TestSignalsSurvey(t *testing.T) {
	store, cat := loadMVP(t)
	o, err := DefaultOverrides()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range SetSignals(store, cat, o) {
		t.Error(p)
	}
	groups := versionGroups(store)
	ref := func(kind model.Kind, s string) model.Ref {
		r, err := model.ParseRef(kind, s)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := store.Get(r); !ok {
			t.Fatalf("%s not loaded", r)
		}
		return r
	}
	same := func(a, b model.Ref) bool { return groups[a.Key()] == groups[b.Key()] }
	mon := model.KindMonster
	checks := []struct {
		a, b model.Ref
		want bool
		why  string
	}{
		{ref(mon, "Goblin|MM"), ref(mon, "Goblin Warrior|XMM"), false, "renamed: updatedAs, not a version"},
		{ref(mon, "Goblin Boss|MM"), ref(mon, "Goblin Boss|XMM"), true, "reprintedAs"},
		{ref(mon, "Medusa|MOT"), ref(mon, "Medusa|MM"), true, "same-name _copy"},
		{ref(mon, "Wurm|PSK"), ref(mon, "Wurm|GGR"), false, "override: separate"},
		{ref(mon, "Wurm|PSK"), ref(mon, "Wurm|PSZ"), true, "override: group"},
		{ref(mon, "Zariel|CoA"), ref(mon, "Zariel|MTF"), true, "override: group"},
		{ref(mon, "Aberrant Spirit (Slaad)|TCE"), ref(mon, "Aberrant Spirit (Slaad)|XPHB"), true, "variants of linked parents"},
		{ref(model.KindLegendaryGroup, "Red Dragon|MM"), ref(model.KindLegendaryGroup, "Red Dragon|XMM"), true, "lairs of linked monsters"},
		{ref(model.KindMagicVariant, "Flame Tongue|DMG"), ref(model.KindMagicVariant, "Flame Tongue|XDMG"), true, "reprint rule"},
		{ref(model.KindAction, "Grapple|PHB"), ref(model.KindVariantRule, "Unarmed Strike|XPHB"), false, "renamed cross-kind"},
		{ref(mon, "Expert|DC"), ref(mon, "Expert|SDW"), false, "sidekick templates"},
	}
	for _, c := range checks {
		if got := same(c.a, c.b); got != c.want {
			t.Errorf("%s ~ %s: same group = %v, want %v (%s)", c.a, c.b, got, c.want, c.why)
		}
	}
	for _, e := range store.All() {
		if e.VersionOf != nil && groups[e.Ref().Key()] == groups[e.VersionOf.Key()] {
			t.Errorf("variant %s is in its parent's version group (D18)", e.Ref())
		}
	}
	editions := map[model.Edition]int{}
	for _, e := range store.All() {
		editions[e.Edition]++
	}
	if editions[model.EditionUnknown] > 0 {
		t.Errorf("%d entities without an edition", editions[model.EditionUnknown])
	}
	t.Logf("%d entities, %d version groups; editions %v", len(store.All()), countGroups(groups), editions)
}

func countGroups(groups map[string]int) int {
	seen := map[int]bool{}
	for _, g := range groups {
		seen[g] = true
	}
	return len(seen)
}
