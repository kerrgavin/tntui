package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
)

func loadFixture(t *testing.T, dir, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(f.Body, v); err != nil {
		t.Fatal(err)
	}
}

// itemFixtures: a weapon, armor, a wondrous item, a generic variant, an item
// group, a vehicle and specific variants (T45: both editions of a weapon, a
// generic with a damage-type template, a shield, a classic variant and
// ammunition).
var itemFixtures = []string{"longsword-xphb", "plate-armor-phb", "bag-of-holding-dmg", "flame-tongue-xdmg",
	"musical-instrument-xphb", "cloud-barge-homebrew", "plus1-longsword-xdmg", "plus1-longsword-dmg",
	"flame-tongue-greatsword-xdmg", "plus2-shield-xdmg", "vicious-rapier-dmg", "plus1-arrow-xdmg"}

func TestItemCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range itemFixtures {
		var it body.Item
		loadFixture(t, "items", name, &it)
		for _, w := range []int{40, 80} {
			d := r.ItemCard(&it, w)
			golden(t, "item_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "item_"+name+"_80.styled.golden", r.ItemCard(&it, 80).String())
	}
	var p body.ItemProperty
	loadFixture(t, "items", "versatile-xphb", &p)
	golden(t, "item_versatile-xphb_80.golden", r.PropertyCard(&p, 80).Plain())
}
