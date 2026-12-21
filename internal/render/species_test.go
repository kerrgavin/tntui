package render

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

// speciesFixtures: a merged subrace, a 2024 species, a nameless subrace
// that took its race's name, its 2024 reprint, a version, and a base race.
var speciesFixtures = []string{"elf-high-phb", "elf-xphb", "dragonborn-phb", "dragonborn-xphb",
	"emberkin-ash-soul-homebrew", "elf-phb"}

func TestSpeciesCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range speciesFixtures {
		var sp body.Species
		loadFixture(t, "species", name, &sp)
		for _, w := range []int{40, 80} {
			d := r.SpeciesCard(&sp, w)
			golden(t, "species_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "species_"+name+"_80.styled.golden", r.SpeciesCard(&sp, 80).String())
	}
}
