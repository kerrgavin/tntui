package render

import (
	"strings"
	"testing"
)

func TestSemantic(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme()}
	show := func(s string) string {
		var l Line
		for _, sg := range r.Inline(s, 0) {
			l.Add(sg)
		}
		return Finish([]Line{l}, r.Theme).String()
	}
	for _, tc := range []struct{ in, want string }{
		// Damage: one type takes its amount and "damage" along.
		{"Hit: 13 ({@damage 2d10 + 2}) Fire damage.", "Hit: <fire>13 (</><dice,fire>2d10 + 2</><fire>) Fire damage</>."},
		{"taking {@damage 8d6} fire damage", "taking <dice,fire>8d6</><fire> fire damage</>"},
		{"takes 10 cold damage", "takes <cold>10 cold damage</>"},
		{"an extra 1d6 psychic damage", "an extra <psychic>1d6 psychic damage</>"},
		// Several types: each word in its colour, nothing else.
		{"22 ({@damage 4d10}) acid, cold, or fire damage", "22 (<dice>4d10</>) <acid>acid</>, <cold>cold</>, or <fire>fire</> damage"},
		// A type word not followed by "damage" stays plain.
		{"resistant to fire and immune to {@spell fire bolt}", "resistant to fire and immune to <link,spell>[fire bolt]</>"},
		{"half as much damage", "half as much damage"},
		// Checks.
		{"must succeed on a {@dc 15} Constitution saving throw", "must succeed on a <dice,check>DC 15</><check> Constitution saving throw</>"},
		{"a DC 13 Wisdom (Perception) check", "a <check>DC 13 Wisdom (Perception) check</>"},
		// A linked skill keeps its link colour; the rest is a check.
		{"a DC 15 Dexterity ({@skill Stealth}) check", "a <check>DC 15 Dexterity (</><link>[Stealth]</><check>) check</>"},
		{"makes a Dexterity saving throw", "makes a <check>Dexterity saving throw</>"},
		{"disadvantage on Dexterity ({@skill Stealth}) checks.", "disadvantage on <check>Dexterity (</><link>[Stealth]</><check>) checks</>."},
		{"{@hit 4} to hit, reach 5 ft.", "<dice,check>+4</><check> to hit</>, reach 5 ft."},
		// Action economy.
		{"as a bonus action on each of its turns", "as a <action>bonus action</> on each of its turns"},
		{"It can take 3 Legendary Actions (Costs 2 Actions)", "It can take 3 <action>Legendary Actions</> (<action>Costs 2 Actions</>)"},
		{"Fireball (2/Day Each)", "Fireball (<action>2/Day Each</>)"},
		{"take the {@action Disengage} action", "take the <link,action>[Disengage]</> action"},
		// Links by kind.
		{"{@creature goblin} with a {@item longsword|phb}, {@condition poisoned}", "<link,creature>[goblin]</> with a <link,item>[longsword]</>, <link,condition>[poisoned]</>"},
		{"see {@variantrule cover|xphb}", "see <link>[cover]</>"},
	} {
		if got := show(tc.in); got != tc.want {
			t.Errorf("%q\n got %s\nwant %s", tc.in, got, tc.want)
		}
	}
	// Headings and labels keep their colour.
	if got := Finish([]Line{{Segs: r.Inline("Bonus Actions", Heading2)}}, r.Theme).String(); got != "<h2>Bonus Actions</>" {
		t.Errorf("heading: %s", got)
	}
}

func TestDamageWords(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme()}
	l := Line{Segs: markDamageWords(r.Inline("cold, poison; bludgeoning from nonmagical attacks", 0))}
	if got := Finish([]Line{l}, r.Theme).String(); got != "<cold>cold</>, <poison>poison</>; <bludgeoning>bludgeoning</> from nonmagical attacks" {
		t.Error(got)
	}
}

func TestLegend(t *testing.T) {
	got := MarkerTheme().Legend(40)
	want := []string{
		"<dice>dice</>",
		"<check>+4 to hit, DC 15, Dexterity saving throw</>",
		"<action>bonus action, reaction, 3/Day</>",
		"<link,spell>[spell]</>  <link,creature>[creature]</>  <link,item>[item]</>  <link,condition>[condition]</>",
		"<link,action>[action]</>  <link>[other link]</>",
		"<acid>acid</>  <bludgeoning>bludgeoning</>  <cold>cold</>  <fire>fire</>  <force>force</>",
	}
	for i, w := range want {
		if i >= len(got) || got[i] != w {
			t.Fatalf("legend line %d:\n got %q\nwant %q", i, got, w)
		}
	}
	// The default theme leaves physical damage uncoloured, so its legend omits it.
	for _, l := range DefaultTheme().Legend(200) {
		if strings.Contains(l, "slashing") {
			t.Error("slashing in the legend")
		}
	}
}
