package character

import (
	"strings"
	"testing"
)

func TestScaled(t *testing.T) {
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Ranger|XPHB", Level: 5}, {Class: "Druid|XPHB", Level: 2}}
	c.Abilities = Scores{10, 10, 10, 10, 16, 8}
	s := c.Compute(load(t, "srd-packs"))
	for _, tc := range []struct {
		text  string
		level int
		want  int
		ok    bool
	}{
		{"5 + five times your ranger level (the lamp has a number of Hit Dice [d8s] equal to your ranger level)", 0, 30, true},
		{"4 plus four times your Ranger level", 0, 24, true},
		{"13 plus your Wisdom modifier", 0, 16, true},
		{"13 + PB (natural armor)", 0, 16, true},
		{"3 times your level", 0, 21, true},
		{"40 + 10 for each spell level above 4th", 6, 60, true},
		{"11 + the spell's level + 2 (Bright only)", 4, 15, true},
		{"5 + 10 per spell level", 2, 25, true},
		{"20 (Dim only) or 30 (Bright and Hot only) + 5 for each spell level above 2", 3, 0, false},
		{"half of its summoner's", 0, 0, false},
	} {
		if n, ok := s.scaled(tc.text, tc.level); ok != tc.ok || ok && n != tc.want {
			t.Errorf("%s: %d, %v", tc.text, n, ok)
		}
	}
}

func TestCompanion(t *testing.T) {
	c := New("x", "2024")
	c.Companions = []Companion{{Creature: "Owl|XMM", Name: "Hoot"}, {Name: "Mule", HP: 11}, {Creature: "Lamp Folk|NOPE"}}
	cat := load(t, "srd-packs")
	s := c.Compute(cat)
	owl, mule, lost := s.Companions[0], s.Companions[1], s.Companions[2]
	if owl.AC == "" || owl.MaxHP < 1 || owl.Ref == nil || mule.MaxHP != 11 || lost.MaxHP != 0 || lost.Label() != "Lamp Folk" {
		t.Errorf("%+v %+v %+v", owl, mule, lost)
	}
	mule.TempHP = 3
	mule.Hurt(5)
	if mule.Left() != 9 || mule.TempHP != 0 || c.Companions[1].Damage != 2 {
		t.Errorf("%+v", c.Companions[1])
	}
	data, err := c.Encode(cat)
	if err != nil || !strings.Contains(string(data), "creature: Owl|XMM") {
		t.Fatalf("%v\n%s", err, data)
	}
	back, err := Parse(data)
	if err != nil || len(back.Companions) != 3 || back.Companions[1].Damage != 2 {
		t.Errorf("%v %+v", err, back)
	}
	if mule.Heal(99); mule.Left() != 11 {
		t.Errorf("healed to %d", mule.Left())
	}
	mule.Hurt(50)
	if s.LongRest(); mule.Left() != 11 {
		t.Errorf("rested at %d", mule.Left())
	}
}
