package builder

import (
	"strings"
	"testing"

	"tntui/internal/model"
)

func entity(t *testing.T, kind model.Kind, js string) *RawEntity {
	t.Helper()
	m := decode(t, js)
	ref, err := RefOf(kind, m)
	if err != nil {
		t.Fatal(err)
	}
	return &RawEntity{Kind: kind, Name: ref.Name, Source: ref.Source, Data: m}
}

func overrides(t *testing.T, yaml string) *Overrides {
	t.Helper()
	o, err := ParseOverrides([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func problemText(ps []Problem) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.String() + "\n")
	}
	return b.String()
}

func TestSignals(t *testing.T) {
	mon := model.KindMonster
	goblin := entity(t, mon, `{"name": "Goblin", "source": "MM", "reprintedAs": ["Goblin Warrior|XMM"]}`)
	warrior := entity(t, mon, `{"name": "Goblin Warrior", "source": "XMM"}`)
	medusaMM := entity(t, mon, `{"name": "Medusa", "source": "MM"}`)
	medusaMOT := entity(t, mon, `{"name": "Medusa", "source": "MOT"}`)
	medusaMOT.CopiedFrom = &model.Ref{Kind: mon, Name: "Medusa", Source: "MM"}
	wurmGGR := entity(t, mon, `{"name": "Wurm", "source": "GGR"}`)
	wurmPSK := entity(t, mon, `{"name": "Wurm", "source": "PSK"}`)
	wurmPSK.CopiedFrom = &model.Ref{Kind: mon, Name: "Purple Worm", Source: "MM"}
	zarielA := entity(t, mon, `{"name": "Zariel", "source": "MTF"}`)
	zarielB := entity(t, mon, `{"name": "Zariel", "source": "CoA"}`)
	rogue := entity(t, mon, `{"name": "Rogue", "source": "AAA"}`)
	rogue2 := entity(t, mon, `{"name": "Rogue", "source": "BBB"}`)
	grapple := entity(t, model.KindAction, `{"name": "Grapple", "source": "PHB", "reprintedAs": [{"uid": "Unarmed Strike|XPHB", "tag": "variantrule"}, {"uid": "Falling|XPHB", "tag": "hazard"}]}`)
	strike := entity(t, model.KindVariantRule, `{"name": "Unarmed Strike", "source": "XPHB", "edition": "one"}`)
	net := entity(t, model.KindBaseItem, `{"name": "Net", "source": "PHB", "reprintedAs": [{"uid": "Net|XPHB", "tag": "item"}, "Missing|XPHB"]}`)
	netNew := entity(t, model.KindBaseItem, `{"name": "Net", "source": "XPHB"}`)
	flame := entity(t, model.KindMagicVariant, `{"name": "Flame Tongue", "inherits": {"source": "DMG"}}`)
	flameNew := entity(t, model.KindMagicVariant, `{"name": "Flame Tongue", "inherits": {"source": "XDMG"}}`)
	sub := entity(t, model.KindSubclass, `{"name": "Champion", "shortName": "Champion", "className": "Fighter", "classSource": "PHB", "source": "PHB",
		"reprintedAs": ["Champion|Fighter|XPHB|XPHB"]}`)
	subNew := entity(t, model.KindSubclass, `{"name": "Champion", "shortName": "Champion", "className": "Fighter", "classSource": "XPHB", "source": "XPHB"}`)

	s := newStore(goblin, warrior, medusaMM, medusaMOT, wurmGGR, wurmPSK, zarielA, zarielB, rogue, rogue2,
		grapple, strike, net, netNew, flame, flameNew, sub, subNew)
	o := overrides(t, `
reprints:
  - {kind: magicvariant, from: [DMG], to: XDMG, why: reprinted}
group:
  - {refs: ["monster:Zariel|MTF", "monster:Zariel|CoA"], why: same devil}
  - {refs: ["monster:Ghost|ZZZ"], why: stale}
separate:
  - {refs: ["monster:Wurm|GGR", "monster:Wurm|PSK"], why: different}
  - {refs: ["baseitem:Net|PHB", "baseitem:Net|XPHB"], why: wrong on purpose}
`)
	probs := SetSignals(s, nil, o)
	groups := versionGroups(s)
	same := func(a, b *RawEntity) bool { return groups[a.Ref().Key()] == groups[b.Ref().Key()] }

	for _, c := range []struct {
		a, b *RawEntity
		want bool
	}{
		{goblin, warrior, false}, {medusaMOT, medusaMM, true}, {wurmPSK, wurmGGR, false},
		{zarielA, zarielB, true}, {grapple, strike, false}, {net, netNew, true},
		{flame, flameNew, true}, {sub, subNew, true}, {rogue, rogue2, false},
	} {
		if got := same(c.a, c.b); got != c.want {
			t.Errorf("%s ~ %s = %v, want %v", c.a.Ref(), c.b.Ref(), got, c.want)
		}
	}
	// A reprint under another name links forward instead of grouping (T57).
	for _, c := range []struct{ from, to *RawEntity }{{goblin, warrior}, {grapple, strike}} {
		if len(c.from.UpdatedAs) != 1 || c.from.UpdatedAs[0].Key() != c.to.Ref().Key() {
			t.Errorf("%s updated as %v, want %s", c.from.Ref(), c.from.UpdatedAs, c.to.Ref())
		}
	}
	if len(sub.UpdatedAs) != 0 || len(net.UpdatedAs) != 0 {
		t.Errorf("same-name reprints have UpdatedAs: %v %v", sub.UpdatedAs, net.UpdatedAs)
	}
	if strike.Edition != model.EditionOne || goblin.Edition != model.EditionUnknown {
		t.Errorf("editions: explicit field should win, none without a catalog: %v %v", strike.Edition, goblin.Edition)
	}

	text := problemText(probs)
	for _, want := range []string{
		"Ghost|ZZZ: override names an entity that doesn't exist",
		"separate from Net|PHB, but the data links them",
		"reprintedAs Missing|XPHB: no such item",
		"same name, not linked and not in the overrides: Rogue|AAA, Rogue|BBB",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing problem %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Falling") {
		t.Errorf("links to unmodelled kinds should be ignored:\n%s", text)
	}
	if n := strings.Count(text, "\n"); n != 4 {
		t.Errorf("%d problems, want 4:\n%s", n, text)
	}
}

func TestDerivedLinks(t *testing.T) {
	mon := model.KindMonster
	a := entity(t, mon, `{"name": "Spirit", "source": "TCE", "reprintedAs": ["Spirit|XPHB"], "legendaryGroup": {"name": "Spirit Lair", "source": "TCE"}}`)
	b := entity(t, mon, `{"name": "Spirit", "source": "XPHB", "legendaryGroup": {"name": "Spirit Lair 2024", "source": "XPHB"}}`)
	va := entity(t, mon, `{"name": "Spirit (Fly)", "source": "TCE"}`)
	vb := entity(t, mon, `{"name": "Spirit (Fly)", "source": "XPHB"}`)
	vc := entity(t, mon, `{"name": "Spirit (Swim)", "source": "XPHB"}`)
	for _, v := range []*RawEntity{va, vb, vc} {
		parent := a.Ref()
		if v.Source == "XPHB" {
			parent = b.Ref()
		}
		v.VersionOf = &parent
	}
	la := entity(t, model.KindLegendaryGroup, `{"name": "Spirit Lair", "source": "TCE"}`)
	lb := entity(t, model.KindLegendaryGroup, `{"name": "Spirit Lair 2024", "source": "XPHB"}`)
	s := newStore(a, b, va, vb, vc, la, lb)
	if probs := SetSignals(s, nil, &Overrides{}); len(probs) > 0 {
		t.Fatal(problemText(probs))
	}
	groups := versionGroups(s)
	if groups[va.Ref().Key()] != groups[vb.Ref().Key()] {
		t.Error("same-named variants of linked parents should be linked")
	}
	if groups[vc.Ref().Key()] == groups[vb.Ref().Key()] || groups[va.Ref().Key()] == groups[a.Ref().Key()] {
		t.Error("variants must not join other variants or their parent (D18)")
	}
	if groups[la.Ref().Key()] != groups[lb.Ref().Key()] {
		t.Error("legendary groups of linked monsters should be linked, whatever their names")
	}
}

func TestParseOverridesErrors(t *testing.T) {
	for _, bad := range []string{
		`group: [{refs: ["monster:X|Y"]}]`,                 // no why
		`group: [{refs: ["X|Y"], why: w}]`,                 // no kind
		`group: [{refs: ["dragon:X|Y"], why: w}]`,          // unknown kind
		`group: [{refs: [], why: w}]`,                      // no refs
		`reprints: [{kind: item, from: [A], why: w}]`,      // no to
		`group: [{refs: [monster:Training: X|Y], why: w}]`, // unquoted ": " makes a map
	} {
		if _, err := ParseOverrides([]byte(bad)); err == nil {
			t.Errorf("ParseOverrides(%s) should fail", bad)
		}
	}
	if _, err := DefaultOverrides(); err != nil {
		t.Errorf("built-in overrides: %v", err)
	}
}

func TestUnlink(t *testing.T) {
	mon := model.KindMonster
	a := entity(t, mon, `{"name": "Mastiff", "source": "VGM", "reprintedAs": ["Mastiff Alpha|MPMM"]}`)
	b := entity(t, mon, `{"name": "Mastiff Alpha", "source": "MPMM"}`)
	c := entity(t, mon, `{"name": "Other", "source": "MPMM"}`)
	s := newStore(a, b, c)
	o := overrides(t, `unlink:
  - {refs: ["monster:Mastiff|VGM", "monster:Mastiff Alpha|MPMM"], why: wrong link}
  - {refs: ["monster:Mastiff|VGM", "monster:Other|MPMM"], why: not linked at all}`)
	probs := SetSignals(s, nil, o)
	if len(a.SameAs) != 0 {
		t.Errorf("link not dropped: %v", a.SameAs)
	}
	if text := problemText(probs); !strings.Contains(text, "unlink: the data doesn't link Mastiff|VGM and Other|MPMM") {
		t.Errorf("stale unlink not reported:\n%s", text)
	}
	if _, err := ParseOverrides([]byte(`unlink: [{refs: ["monster:A|B"], why: w}]`)); err == nil {
		t.Error("unlink with one ref should fail")
	}
}
