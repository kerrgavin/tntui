package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// levelFeatures lists a class's (and subclass's) features by level, as the
// classes context does from the bodies.
func levelFeatures(cls *body.Class, sub *body.Subclass) [21][]LevelFeature {
	var out [21][]LevelFeature
	for _, f := range cls.Features {
		out[f.Level] = append(out[f.Level], LevelFeature{Name: f.Name})
	}
	if sub != nil {
		for _, f := range sub.Features {
			out[f.Level] = append(out[f.Level], LevelFeature{Name: f.Name, Subclass: true})
		}
	}
	return out
}

func TestClassTableGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	var fighter, wizard, warlock, sorcerer body.Class
	var dm body.Subclass
	loadFixture(t, "classes", "fighter-xphb", &fighter)
	loadFixture(t, "classes", "wizard-xphb", &wizard)
	loadFixture(t, "classes", "warlock-xphb", &warlock)
	loadFixture(t, "classes", "sorcerer-xphb", &sorcerer)
	loadFixture(t, "classes", "drillmaster-homebrew", &dm)
	cases := []struct {
		name string
		cls  *body.Class
		sub  *body.Subclass
	}{{"fighter-xphb", &fighter, nil}, {"fighter-xphb-drillmaster", &fighter, &dm}, {"wizard-xphb", &wizard, nil},
		// T50: the Warlock's invocations are already a table column; the
		// Sorcerer's metamagic count is added.
		{"warlock-xphb", &warlock, nil}, {"sorcerer-xphb", &sorcerer, nil}}
	for _, tc := range cases {
		for _, w := range []int{40, 80, 120} {
			d := r.ClassTable(tc.cls, tc.sub, levelFeatures(tc.cls, tc.sub), w)
			if len(d.Lines) != 22 {
				t.Errorf("%s at %d: %d lines", tc.name, w, len(d.Lines))
			}
			golden(t, "classtable_"+tc.name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", tc.name, w, i, tw)
				}
			}
		}
		golden(t, "classtable_"+tc.name+"_80.styled.golden", r.ClassTable(tc.cls, tc.sub, levelFeatures(tc.cls, tc.sub), 80).String())
	}
}

func TestClassOverviewAndFeatureGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range []string{"fighter-xphb", "fighter-phb"} {
		var c body.Class
		loadFixture(t, "classes", name, &c)
		golden(t, "classoverview_"+name+"_80.golden", r.ClassOverview(&c, 80).Plain())
	}
	var f body.SubclassFeature
	loadFixture(t, "classes", "drill-training-homebrew", &f)
	for _, w := range []int{40, 80} {
		d, starts := r.Features([]FeatureText{{Name: f.Name, Level: f.Level, From: "Drillmaster", Entries: f.Entries}}, true, w)
		if len(starts) != 1 || starts[0] != 0 {
			t.Errorf("starts %v", starts)
		}
		golden(t, "feature_drill-training-homebrew_"+fmtInt(w)+".golden", d.Plain())
	}
}

func TestTruncateSegs(t *testing.T) {
	segs := []Seg{{Text: "Fighting Style"}, {Text: ", "}, {Text: "Second Wind"}}
	for w := 1; w <= 30; w++ {
		got := truncateSegs(segs, w)
		n := 0
		for _, s := range got {
			n += textWidth(s.Text)
		}
		if n > w {
			t.Errorf("width %d: %d cells", w, n)
		}
	}
	if got := truncate("Fighter Subclass", 16); got != "Fighter Subclass" {
		t.Errorf("truncate fit: %q", got)
	}
	if got := truncate("Fighter Subclass", 10); got != "Fighter S…" {
		t.Errorf("truncate: %q", got)
	}
}
