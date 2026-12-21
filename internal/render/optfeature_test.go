package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// optFeatureFixtures: an invocation in both editions, a maneuver (with a
// cost), metamagic (with a cost), an infusion and a fighting style shared
// by four classes.
var optFeatureFixtures = []string{"agonizing-blast-phb", "agonizing-blast-xphb", "answering-cut-homebrew",
	"quickened-spell-xphb", "tempered-plate-homebrew", "dueling-phb"}

func TestOptionalFeatureCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range optFeatureFixtures {
		var of body.OptionalFeature
		loadFixture(t, "optfeatures", name, &of)
		for _, w := range []int{40, 80} {
			d := r.OptionalFeatureCard(&of, w)
			golden(t, "optfeature_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "optfeature_"+name+"_80.styled.golden", r.OptionalFeatureCard(&of, 80).String())
	}
}
