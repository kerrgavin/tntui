package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// backgroundFixtures: a 2014 background with a feature, its 2024 version,
// another 2024 one, and one with a prerequisite, a choice of skills and
// captioned tables.
var backgroundFixtures = []string{"acolyte-phb", "acolyte-xphb", "soldier-xphb", "lamplighter-homebrew"}

func TestBackgroundCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range backgroundFixtures {
		var bg body.Background
		loadFixture(t, "backgrounds", name, &bg)
		for _, w := range []int{40, 80} {
			d := r.BackgroundCard(&bg, w)
			golden(t, "background_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "background_"+name+"_80.styled.golden", r.BackgroundCard(&bg, 80).String())
	}
}
