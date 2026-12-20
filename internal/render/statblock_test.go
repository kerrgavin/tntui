package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/model"
)

type monsterFixture struct {
	Edition model.Edition   `json:"edition"`
	Body    json.RawMessage `json:"body"`
}

// loadMonster reads testdata/monsters/<name>.json and its lair file, if any.
// Fixtures are SRD entries exported from the built packs, or invented ones
// (-homebrew, and the lairs): nothing else from a book belongs in testdata.
func loadMonster(t *testing.T, name string) (*body.Monster, StatBlockOptions) {
	t.Helper()
	read := func(file string, v any) (model.Edition, bool) {
		raw, err := os.ReadFile(filepath.Join("testdata", "monsters", file))
		if err != nil {
			return 0, false
		}
		var f monsterFixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(f.Body, v); err != nil {
			t.Fatal(err)
		}
		return f.Edition, true
	}
	var m body.Monster
	ed, ok := read(name+".json", &m)
	if !ok {
		t.Fatalf("missing fixture %s", name)
	}
	opt := StatBlockOptions{Edition: ed}
	var lg body.LegendaryGroup
	if _, ok := read(name+".lair.json", &lg); ok {
		opt.LegendaryGroup = &lg
	}
	return &m, opt
}

var statBlockFixtures = []string{"goblin-mm", "goblin-warrior-xmm", "lich-mm", "adult-red-dragon-xmm", "vessarine-homebrew"}

func TestStatBlockGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range statBlockFixtures {
		m, opt := loadMonster(t, name)
		for _, w := range []int{60, 100} {
			d := r.StatBlock(m, opt, w)
			golden(t, "statblock_"+name+"_"+fmtInt(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide: %q", name, w, i, tw, l)
				}
			}
		}
		golden(t, "statblock_"+name+"_100.styled.golden", r.StatBlock(m, opt, 100).String())
	}
}

func TestStatBlockNarrow(t *testing.T) {
	r := NewRenderer()
	for _, name := range statBlockFixtures {
		m, opt := loadMonster(t, name)
		for _, w := range []int{0, 1, 10, 30} {
			d := r.StatBlock(m, opt, w)
			if w == 0 && len(d.Lines) != 0 {
				t.Errorf("%s: width 0 should render nothing", name)
			}
		}
	}
}

func TestStatBlockHelpers(t *testing.T) {
	ac := acText([]body.ArmorClass{{AC: 15, From: []string{"natural armor"}}, {AC: 18, Condition: "with {@spell mage armor}", Braces: true}})
	if ac != "15 (natural armor; 18 with {@spell mage armor})" {
		t.Errorf("ac = %q", ac)
	}
	if got := alignList([]string{"L", "NX", "C", "N", "G"}); got != "any non-evil alignment" {
		t.Errorf("alignment = %q", got)
	}
	res := immRes([]body.DamageMod{{Type: "fire"}, {Type: "poison"}, {Note: "from nonmagical attacks", Cond: true, List: []body.DamageMod{{Type: "bludgeoning"}, {Type: "piercing"}, {Type: "slashing"}}}}, false, false, false)
	if res != "fire, poison; bludgeoning, piercing, and slashing from nonmagical attacks" {
		t.Errorf("immRes = %q", res)
	}
	if got := gearText([]body.Gear{{Item: "dagger|xphb"}, {Item: "javelin|xphb", Quantity: 3}}); got != "{@item Dagger|xphb}, three {@item Javelin|xphb|Javelins}" {
		t.Errorf("gear = %q", got)
	}
	skilled := &body.Monster{Skills: []body.Bonus{{Name: "perception", Value: "+4"}}}
	if got := skillsText(skilled, true); got != "{@skill Perception|XPHB} {@skillCheck perception +4}" {
		t.Errorf("2024 skills = %q", got)
	}
	if got := skillsText(skilled, false); got != "{@skill Perception} {@skillCheck perception +4}" {
		t.Errorf("2014 skills = %q", got)
	}
	m := &body.Monster{Speed: []body.Speed{{Mode: "fly", Number: 50, Condition: "(hover)"}}}
	if got := speedText(m, false); got != "0 ft., fly 50 ft. (hover)" {
		t.Errorf("speed = %q", got)
	}
}
