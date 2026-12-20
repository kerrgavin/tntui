package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// ruleFixtures: Hide in both editions, Cover, an action with "See also",
// a sense and a skill.
var ruleFixtures = []struct{ name, kind string }{
	{"hide-phb", "Action"}, {"hide-xphb", "Action"}, {"cover-xphb", "Rule"}, {"grapple-phb", "Action"},
	{"darkvision-xphb", "Sense"}, {"stealth-xphb", "Skill"},
}

func TestRuleCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, f := range ruleFixtures {
		var ru body.Rule
		loadFixture(t, "rules", f.name, &ru)
		for _, w := range []int{40, 80} {
			d := r.RuleCard(&ru, f.kind, w)
			golden(t, "rule_"+f.name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", f.name, w, i, tw)
				}
			}
		}
		golden(t, "rule_"+f.name+"_80.styled.golden", r.RuleCard(&ru, f.kind, 80).String())
	}
}
