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

func loadSpell(t *testing.T, name string) (*body.Spell, model.Edition) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "spells", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Edition model.Edition   `json:"edition"`
		Body    json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	var sp body.Spell
	if err := json.Unmarshal(f.Body, &sp); err != nil {
		t.Fatal(err)
	}
	return &sp, f.Edition
}

var spellFixtures = []string{"fireball-phb", "fireball-xphb", "fire-bolt-phb", "hollow-chime-homebrew", "detect-magic-phb", "find-familiar-xphb"}

func TestSpellCardGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for _, name := range spellFixtures {
		sp, ed := loadSpell(t, name)
		for _, w := range []int{40, 80} {
			d := r.SpellCard(sp, ed, w)
			classes := r.SpellClassDoc(sp, w)
			golden(t, "spell_"+name+"_"+fmtInt(w)+".golden", d.Plain()+"\n\n"+classes.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, tw)
				}
			}
		}
		golden(t, "spell_"+name+"_80.styled.golden", r.SpellCard(sp, ed, 80).String())
	}
}

func TestSpellParts(t *testing.T) {
	sp := &body.Spell{Level: 2, School: "A", Ritual: true,
		Time:     []body.CastTime{{Number: 1, Unit: "action"}, {Number: 8, Unit: "hour", Note: "Enrichment"}},
		Duration: []body.SpellPeriod{{Type: "timed", Amount: 1, Unit: "hour", Concentration: true}, {Type: "permanent", Ends: []string{"dispel", "trigger"}}},
	}
	tests := []struct{ got, want string }{
		{spellLevelSchool(sp, false), "2nd-level abjuration (ritual)"},
		{spellLevelSchool(sp, true), "Level 2 Abjuration"},
		{spellTime(sp, false), "1 action or 8 hours (Enrichment)"},
		{spellTime(sp, true), "Action, 8 hours (Enrichment), or Ritual"},
		{spellDuration(sp.Duration, false), "{@status Concentration}, up to 1 hour or Until dispelled or triggered (see below)"},
		{spellRange(body.SpellRange{Type: "cone", Distance: "feet", Amount: 15}, false), "Self (15-foot cone)"},
		{spellRange(body.SpellRange{Type: "sphere", Distance: "feet", Amount: 10}, false), "Self (10-foot radius)"},
		{spellRange(body.SpellRange{Type: "cone", Distance: "feet", Amount: 15}, true), "Self"},
		{spellRange(body.SpellRange{Type: "point", Distance: "miles", Amount: 1}, false), "1 mile"},
		{spellComponents(&body.Spell{Level: 3, Components: body.Components{V: true, R: true, HasM: true}}), "V, M, R (3 gp)"},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
