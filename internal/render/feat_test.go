package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// featFixtures: Grappler in both editions, an origin feat, an Epic Boon, a
// complex prerequisite with a table (Lantern Adept) and an ability increase
// merged into a list of items (Gift of the Tide).
var featFixtures = []string{"grappler-phb", "grappler-xphb", "alert-xphb", "boon-of-combat-prowess-xphb",
	"lantern-adept-homebrew", "gift-of-the-tide-homebrew"}

func TestFeatCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range featFixtures {
		var ft body.Feat
		loadFixture(t, "feats", name, &ft)
		for _, w := range []int{40, 80} {
			d := r.FeatCard(&ft, w)
			golden(t, "feat_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "feat_"+name+"_80.styled.golden", r.FeatCard(&ft, 80).String())
	}
}
