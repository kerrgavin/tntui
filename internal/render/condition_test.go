package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// conditionFixtures: Grappled and Exhaustion in both editions (Exhaustion
// differs most), a status, and diseases with and without a type.
var conditionFixtures = []struct{ name, kind string }{
	{"grappled-phb", "Condition"}, {"grappled-xphb", "Condition"}, {"exhaustion-phb", "Condition"},
	{"exhaustion-xphb", "Condition"}, {"concentration-xphb", "Status"}, {"sight-rot-dmg", "Disease"},
	{"cackle-fever-xdmg", "Disease"},
}

func TestConditionCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, f := range conditionFixtures {
		var c body.Condition
		loadFixture(t, "conditions", f.name, &c)
		for _, w := range []int{40, 80} {
			d := r.ConditionCard(&c, f.kind, w)
			golden(t, "condition_"+f.name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", f.name, w, i, tw)
				}
			}
		}
		golden(t, "condition_"+f.name+"_80.styled.golden", r.ConditionCard(&c, f.kind, 80).String())
	}
}
