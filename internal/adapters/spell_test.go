package adapters

import (
	"encoding/json"
	"reflect"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/testutil"
)

func TestConvertSpellShapes(t *testing.T) {
	sp := convertSpell(decode(t, `{
		"name": "Test", "source": "XPHB", "page": 1, "level": 0, "school": "N", "meta": {"ritual": true},
		"time": [{"number": 1, "unit": "reaction", "condition": "which you take when hit"}],
		"range": {"type": "cone", "distance": {"type": "self"}},
		"components": {"v": true, "m": {"text": "a diamond worth 300+ GP", "cost": 30000, "consume": "optional"}},
		"duration": [{"type": "timed", "duration": {"type": "minute", "amount": 10, "upTo": true}, "concentration": true}, {"type": "permanent", "ends": ["dispel"]}],
		"entries": ["Hello"], "entriesHigherLevel": [{"type": "entries", "name": "Cantrip Upgrade", "entries": ["more"]}],
		"scalingLevelDice": {"label": "necrotic damage", "scaling": {"1": "1d8", "11": "3d8", "5": "2d8", "17": "4d8"}},
		"spellAttack": ["R"]
	}`))
	checks := map[string]any{
		"time":     sp.Time,
		"range":    sp.Range,
		"comp":     sp.Components,
		"duration": sp.Duration,
		"scaling":  sp.ScalingDice,
		"ritual":   sp.Ritual,
	}
	want := map[string]string{
		"time":     `[{"number":1,"unit":"reaction","condition":"which you take when hit"}]`,
		"range":    `{"type":"cone","distance":"self"}`,
		"comp":     `{"v":true,"m":"a diamond worth 300+ GP","mCost":30000,"mConsume":"optional"}`,
		"duration": `[{"type":"timed","amount":10,"unit":"minute","upTo":true,"concentration":true},{"type":"permanent","ends":["dispel"]}]`,
		"scaling":  `[{"label":"necrotic damage","steps":[{"level":1,"dice":"1d8"},{"level":5,"dice":"2d8"},{"level":11,"dice":"3d8"},{"level":17,"dice":"4d8"}]}]`,
		"ritual":   `true`,
	}
	for k, v := range checks {
		if got := asJSON(v); got != want[k] {
			t.Errorf("%s:\n got %s\nwant %s", k, got, want[k])
		}
	}
	row := pack.IndexRow{Kind: model.KindSpell}
	schema.Index(&row, sp)
	wantFacets := map[string][]string{"level": {"0"}, "school": {"necromancy"}, "time": {"reaction"}, "range": {"self", "cone"},
		"comp": {"v", "m", "costly"}, "flag": {"ritual", "concentration", "scaling", "attack"}}
	for k, v := range wantFacets {
		if got := row.Facet(k); !reflect.DeepEqual(got, v) {
			t.Errorf("facet %s = %v, want %v", k, got, v)
		}
	}
}

// TestRealSpells builds every spell through the pipeline: all convert,
// have no unknown entry nodes, survive a JSON round trip, and the spot
// checks hold. The built packs also link Fireball's two versions.
func TestRealSpells(t *testing.T) {
	data := testutil.DataDir(t)
	ad := &Spells{}
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad}}
	out := t.TempDir()
	res, err := b.Build(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	spells := map[model.Ref]*body.Spell{}
	unknown, noClass := 0, 0
	for _, e := range res.Store.All() {
		_, bd, err := ad.Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		sp := bd.(*body.Spell)
		raw, _ := json.Marshal(sp)
		var back body.Spell
		if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(&back, sp) {
			t.Errorf("%s: JSON round trip changes the body (%v)", e.Ref(), err)
		}
		for _, ns := range []entries.Nodes{sp.Entries, sp.HigherLevel} {
			entries.Walk(ns, func(n entries.Node) bool {
				if _, ok := n.(entries.Unknown); ok {
					unknown++
				}
				return true
			})
		}
		if len(sp.Time) == 0 || sp.Range.Type == "" || len(sp.Duration) == 0 {
			t.Errorf("%s: missing time, range or duration", e.Ref())
		}
		if len(sp.Classes) == 0 && len(sp.Subclasses) == 0 {
			noClass++
		}
		spells[e.Ref()] = sp
	}
	if len(spells) < 1000 {
		t.Errorf("only %d spells", len(spells))
	}
	if unknown > 0 {
		t.Errorf("%d unknown entry nodes", unknown)
	}
	t.Logf("%d spells, %d with no class or subclass list", len(spells), noClass)

	get := func(name, src string) *body.Spell {
		sp := spells[model.Ref{Kind: model.KindSpell, Name: name, Source: src}]
		if sp == nil {
			t.Fatalf("missing %s|%s", name, src)
		}
		return sp
	}
	hasClass := func(sp *body.Spell, name, src string) bool {
		for _, c := range sp.Classes {
			if c.Name == name && c.Source == src && !c.Variant {
				return true
			}
		}
		return false
	}
	fb := get("Fireball", "PHB")
	if fb.Level != 3 || fb.School != "V" || fb.Range.Amount != 150 || fb.Components.M == "" || !hasClass(fb, "Wizard", "PHB") || len(fb.HigherLevel) == 0 {
		t.Errorf("Fireball|PHB: %s", asJSON(fb))
	}
	fbx := get("Fireball", "XPHB")
	if !hasClass(fbx, "Sorcerer", "XPHB") || !hasClass(fbx, "Wizard", "XPHB") || len(fbx.Subclasses) == 0 {
		t.Errorf("Fireball|XPHB classes: %s / %s", asJSON(fbx.Classes), asJSON(fbx.Subclasses))
	}
	eb := get("Eldritch Blast", "XPHB")
	if eb.Level != 0 || !hasClass(eb, "Warlock", "XPHB") || len(eb.SpellAttack) == 0 {
		t.Errorf("Eldritch Blast|XPHB: %s", asJSON(eb))
	}
	wish := get("Wish", "PHB")
	if wish.Level != 9 || !wish.Components.V || wish.Components.S || !hasClass(wish, "Sorcerer", "PHB") || !hasClass(wish, "Wizard", "PHB") {
		t.Errorf("Wish|PHB: %s", asJSON(wish))
	}

	cat, err := catalog.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	id, ok := cat.Resolve(model.Ref{Kind: model.KindSpell, Name: "Fireball", Source: "PHB"})
	if !ok {
		t.Fatal("Fireball|PHB not in the packs")
	}
	var srcs []string
	for _, v := range cat.Group(cat.GroupOf(id)) {
		srcs = append(srcs, cat.Entity(v).Row.Source)
	}
	if !reflect.DeepEqual(srcs, []string{"XPHB", "PHB"}) {
		t.Errorf("Fireball versions: %v", srcs)
	}
}
