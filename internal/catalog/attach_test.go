package catalog

import (
	"strconv"
	"testing"

	"tntui/internal/model"
	"tntui/internal/pack"
)

func classRow(name, src string) pack.IndexRow {
	return pack.IndexRow{Kind: model.KindClass, Name: name, Source: src}
}

func subclassRow(short, className, classSrc, src string) pack.IndexRow {
	r := model.SubclassRef(short, className, classSrc, src)
	return pack.IndexRow{Kind: model.KindSubclass, Name: short, RefName: r.Name, Source: src,
		Parents: []model.Ref{{Kind: model.KindClass, Name: className, Source: classSrc}}}
}

func featureRow(name, className, classSrc string, level int, src string) pack.IndexRow {
	r := model.ClassFeatureRef(name, className, classSrc, level, src)
	return pack.IndexRow{Kind: model.KindClassFeature, Name: name, RefName: r.Name, Source: src,
		Parents: []model.Ref{{Kind: model.KindClass, Name: className, Source: classSrc}},
		Facets:  []pack.Facet{{Key: "level", Values: []string{strconv.Itoa(level)}}}}
}

func TestAttachments(t *testing.T) {
	dir := t.TempDir()
	writeSourcePack(t, dir, src("PHB", model.SourceRulebook, 2014, ""),
		classRow("Fighter", "PHB"),
		subclassRow("Champion", "Fighter", "PHB", "PHB"),
		featureRow("Action Surge", "Fighter", "PHB", 2, "PHB"),
		featureRow("Second Wind", "Fighter", "PHB", 1, "PHB"),
		featureRow("Action Surge", "Fighter", "PHB", 17, "PHB"))
	writeSourcePack(t, dir, src("XGE", model.SourceRulebook, 2017, ""),
		subclassRow("Samurai", "Fighter", "PHB", "XGE"),
		// A subclass of a class whose pack isn't loaded.
		subclassRow("Way of the Drunken Master", "Monk", "PHB", "XGE"))
	writeSourcePack(t, dir, src("TCE", model.SourceRulebook, 2020, ""),
		subclassRow("Psi Warrior", "Fighter", "PHB", "TCE"),
		featureRow("Martial Versatility", "Fighter", "PHB", 4, "TCE"))
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fighter, _ := c.Resolve(model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "PHB"})
	names := func(ids []EntityID) []string {
		var out []string
		for _, id := range ids {
			r := c.Entity(id).Row
			out = append(out, r.Name+"|"+r.Source)
		}
		return out
	}
	check := func(what string, got []EntityID, want ...string) {
		t.Helper()
		g := names(got)
		if len(g) != len(want) {
			t.Errorf("%s: got %v, want %v", what, g, want)
			return
		}
		for i := range g {
			if g[i] != want[i] {
				t.Errorf("%s: got %v, want %v", what, g, want)
				return
			}
		}
	}
	check("subclasses", c.Children(fighter, model.KindSubclass), "Champion|PHB", "Psi Warrior|TCE", "Samurai|XGE")
	check("features", c.Children(fighter, model.KindClassFeature),
		"Second Wind|PHB", "Action Surge|PHB", "Martial Versatility|TCE", "Action Surge|PHB")
	if n := len(c.Children(fighter, model.KindUnknown)); n != 7 {
		t.Errorf("all children: %d", n)
	}
	if o := names(c.Orphans()); len(o) != 1 || o[0] != "Way of the Drunken Master|XGE" {
		t.Errorf("orphans %v", o)
	}
	samurai, _ := c.Resolve(model.SubclassRef("Samurai", "Fighter", "PHB", "XGE"))
	if p := c.Parents(samurai); len(p) != 1 || p[0] != fighter {
		t.Errorf("Samurai parents %v", p)
	}
	// Disabling a source hides its children; enabling it brings them back.
	c.SetEnabledSources([]string{"PHB", "TCE"})
	check("subclasses without XGE", c.Children(fighter, model.KindSubclass), "Champion|PHB", "Psi Warrior|TCE")
	c.SetEnabledSources([]string{"PHB"})
	check("features without TCE", c.Children(fighter, model.KindClassFeature),
		"Second Wind|PHB", "Action Surge|PHB", "Action Surge|PHB")
	c.SetEnabledSources(nil)
	check("subclasses again", c.Children(fighter, model.KindSubclass), "Champion|PHB", "Psi Warrior|TCE", "Samurai|XGE")
}

func TestRealAttachments(t *testing.T) {
	c, err := Load(realPacks(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fighter, ok := c.Resolve(model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "PHB"})
	if !ok {
		t.Fatal("no Fighter|PHB")
	}
	subs := map[string]bool{}
	for _, id := range c.Children(fighter, model.KindSubclass) {
		r := c.Entity(id).Row
		subs[r.Name+"|"+r.Source] = true
	}
	for _, want := range []string{"Battle Master|PHB", "Samurai|XGE", "Psi Warrior|TCE", "Echo Knight|EGW"} {
		if !subs[want] {
			t.Errorf("Fighter|PHB lacks %s (has %v)", want, subs)
		}
	}
	c.SetEnabledSources([]string{"PHB", "TCE"})
	for _, id := range c.Children(fighter, model.KindSubclass) {
		if s := c.Entity(id).Row.Source; s == "XGE" {
			t.Errorf("XGE subclass shown with XGE disabled")
		}
	}
	c.SetEnabledSources(nil)
	bm, _ := c.Resolve(model.SubclassRef("Battle Master", "Fighter", "PHB", "PHB"))
	feats := c.Children(bm, model.KindSubclassFeature)
	if len(feats) < 5 || rowLevel(c.Entity(feats[0]).Row.Facet("level")) != 3 {
		t.Errorf("Battle Master features: %d", len(feats))
	}
	t.Logf("%d orphans", len(c.Orphans()))
	for i, id := range c.Orphans() {
		if i < 5 {
			r := c.Entity(id).Row
			t.Logf("orphan %s|%s -> %v", r.Name, r.Source, r.Parents)
		}
	}
}

func BenchmarkBuildAttachments(b *testing.B) {
	c, err := Load(realPacks(b))
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	for b.Loop() {
		c.buildAttachments()
	}
}
