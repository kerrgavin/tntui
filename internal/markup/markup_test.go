package markup

import (
	"reflect"
	"testing"

	"tntui/internal/model"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want []Segment
	}{
		{"", nil},
		{"plain", []Segment{Text("plain")}},
		{"{@h}5 damage", []Segment{Tag{Name: "h"}, Text("5 damage")}},
		{"a {@spell fireball} b", []Segment{Text("a "), Tag{Name: "spell", Text: "fireball"}, Text(" b")}},
		{"{@b {@spell fireball|xphb}} x", []Segment{Tag{Name: "b", Text: "{@spell fireball|xphb}"}, Text(" x")}},
		{"broken {@spell fireball", []Segment{Text("broken {@spell fireball")}},
		{"stray } and { braces", []Segment{Text("stray } and { braces")}},
	}
	for _, tt := range tests {
		if got := Parse(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Parse(%q)\n got %#v\nwant %#v", tt.in, got, tt.want)
		}
	}
}

func TestArgsRespectNesting(t *testing.T) {
	tag := Tag{Name: "note", Text: "see {@spell fireball|xphb|boom} | second |"}
	want := []string{"see {@spell fireball|xphb|boom}", "second", ""}
	if got := tag.Args(); !reflect.DeepEqual(got, want) {
		t.Errorf("Args() = %q, want %q", got, want)
	}
}

func TestLink(t *testing.T) {
	tests := []struct {
		tag        string
		wantRef    model.Ref
		wantText   string
		followable bool
	}{
		{"{@spell fireball}", model.Ref{Kind: model.KindSpell, Name: "fireball", Source: "PHB"}, "fireball", true},
		{"{@creature barlgura||barlguras}", model.Ref{Kind: model.KindMonster, Name: "barlgura", Source: "MM"}, "barlguras", true},
		{"{@action Opportunity Attack|XPHB|Opportunity Attacks}", model.Ref{Kind: model.KindAction, Name: "Opportunity Attack", Source: "XPHB"}, "Opportunity Attacks", true},
		{"{@variantrule Emanation [Area of Effect]|XPHB|Emanation}", model.Ref{Kind: model.KindVariantRule, Name: "Emanation [Area of Effect]", Source: "XPHB"}, "Emanation", true},
		{"{@item chain shirt|phb}", model.Ref{Kind: model.KindItem, Name: "chain shirt", Source: "phb"}, "chain shirt", true},
		{"{@classFeature Wild Shape|Druid|XPHB|2|XPHB}", model.ClassFeatureRef("Wild Shape", "Druid", "XPHB", 2, "XPHB"), "Wild Shape", true},
		{"{@classFeature Divine Sense|Paladin||1}", model.ClassFeatureRef("Divine Sense", "Paladin", "PHB", 1, "PHB"), "Divine Sense", true},
		{"{@subclassFeature Circle Forms|Druid|XPHB|Moon|XPHB|3|XPHB}", model.SubclassFeatureRef("Circle Forms", "Druid", "XPHB", "Moon", "XPHB", 3, "XPHB"), "Circle Forms", true},
		{"{@subclass Armorer|Artificer|EFA|EFA}", model.SubclassRef("Armorer", "Artificer", "EFA", "EFA"), "Armorer", true},
		{"{@class Cleric|PHB|Knowledge domain|Knowledge}", model.Ref{Kind: model.KindClass, Name: "Cleric", Source: "PHB"}, "Knowledge domain", true},
		{"{@deity Chemosh|Dragonlance}", model.Ref{Name: "Chemosh"}, "Chemosh", false},
		{"{@filter supernatural charm|rewards|type=charm}", model.Ref{}, "supernatural charm", false},
		{"{@quickref Vision and Light||2||heavily obscured}", model.Ref{Name: "Vision and Light"}, "heavily obscured", false},
	}
	for _, tt := range tests {
		tag := Parse(tt.tag)[0].(Tag)
		l, ok := tag.Link()
		if !ok {
			t.Errorf("%s: not a link", tt.tag)
			continue
		}
		if l.Ref != tt.wantRef {
			t.Errorf("%s: ref = %#v, want %#v", tt.tag, l.Ref, tt.wantRef)
		}
		if l.Display != tt.wantText {
			t.Errorf("%s: display = %q, want %q", tt.tag, l.Display, tt.wantText)
		}
		if l.Followable() != tt.followable {
			t.Errorf("%s: followable = %v, want %v", tt.tag, l.Followable(), tt.followable)
		}
	}
	if _, ok := (Tag{Name: "b", Text: "x"}).Link(); ok {
		t.Error("style tag reported as link")
	}
}

func TestClassFeatureRefMatchesData(t *testing.T) {
	// A tag that omits sources must produce the same key as the full form.
	short, _ := Parse("{@classFeature Action Surge|Fighter||2}")[0].(Tag).Link()
	full := model.ClassFeatureRef("Action Surge", "Fighter", "PHB", 2, "PHB")
	if short.Ref.Key() != full.Key() {
		t.Errorf("keys differ: %q vs %q", short.Ref.Key(), full.Key())
	}
	if full.DisplayName() != "Action Surge" {
		t.Errorf("DisplayName() = %q", full.DisplayName())
	}
}

func TestPlain(t *testing.T) {
	tests := []struct{ in, want string }{
		// Real stat-block and spell lines.
		{"{@atk mw} {@hit 4} to hit, reach 5 ft., one target. {@h}5 ({@damage 1d6 + 2}) slashing damage.",
			"Melee Weapon Attack: +4 to hit, reach 5 ft., one target. Hit: 5 (1d6 + 2) slashing damage."},
		{"{@atk mw,rw} {@hit 6} to hit", "Melee or Ranged Weapon Attack: +6 to hit"},
		{"{@atkr m} {@hit 4}, reach 5 ft. {@h}", "Melee Attack Roll: +4, reach 5 ft. Hit: "},
		{"{@atkr m,r} {@hit 4}", "Melee or Ranged Attack Roll: +4"},
		{"{@actSave dex} {@dc 15}, each creature. {@actSaveFail} 10 damage. {@actSaveSuccess} Half damage.",
			"Dexterity Saving Throw: DC 15, each creature. Failure: 10 damage. Success: Half damage."},
		{"{@actSaveFail 1} x {@actSaveFailBy 5} y {@actSaveSuccessOrFail} z", "First Failure: x Failure by 5 or More: y Failure or Success: z"},
		{"{@actTrigger} a {@actResponse} b {@actResponse d}", "Trigger: a Response: b Response—"},
		{"Fire Breath {@recharge 5}", "Fire Breath (Recharge 5–6)"},
		{"Fire Breath {@recharge}", "Fire Breath (Recharge 6)"},
		{"{@recharge 4|m}", "Recharge 4–6"},
		{"{@hit -1} and {@d20 0}", "-1 and +0"},
		{"{@dc 18|the DC}", "DC the DC"},
		{"{@damage 2d6;3d6}", "2d6/3d6"},
		{"{@dice 1d4 + summonSpellLevel}", "1d4 + the spell's level"},
		{"{@scaledamage 8d6|3-9|1d6}", "1d6"},
		{"{@chance 40|40 percent|40% summoning chance}", "40 percent"},
		{"{@chance 25}", "25 percent"},
		{"{@ability str 20}", "20 (+5)"},
		{"{@ability dex 7}", "7 (-2)"},
		{"{@skillCheck acrobatics 6}", "+6"},
		{"{@b {@spell fireball|xphb|Big Boom}} now", "Big Boom now"},
		{"{@color ♦|#ff0000}", "♦"},
		{"{@tip Die Size|Psionic Energy Die Size}", "Die Size"},
		{"{@5etools feat|feats.html}", "feat"},
		{"{@unknownTag first|second}", "first"},
	}
	for _, tt := range tests {
		if got := Plain(tt.in); got != tt.want {
			t.Errorf("Plain(%q)\n got %q\nwant %q", tt.in, got, tt.want)
		}
	}
}

func BenchmarkPlainStatBlockLine(b *testing.B) {
	line := "{@atk mw} {@hit 4} to hit, reach 5 ft., one target. {@h}5 ({@damage 1d6 + 2}) slashing damage plus 3 ({@damage 1d6}) fire damage, and the target is {@condition grappled|XPHB} (escape {@dc 12})."
	for i := 0; i < b.N; i++ {
		_ = Plain(line)
	}
}
