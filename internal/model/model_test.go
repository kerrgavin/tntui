package model

import (
	"errors"
	"testing"
)

func TestParseRef(t *testing.T) {
	tests := []struct {
		name string
		kind Kind
		in   string
		want Ref
	}{
		{"name and source", KindSpell, "Fireball|XPHB", Ref{KindSpell, "Fireball", "XPHB"}},
		{"missing source uses default", KindSpell, "fireball", Ref{KindSpell, "fireball", "PHB"}},
		{"empty source uses default", KindMonster, "goblin|", Ref{KindMonster, "goblin", "MM"}},
		{"extra segments ignored", KindSpell, "fireball|xphb|the big boom", Ref{KindSpell, "fireball", "xphb"}},
		{"display text with empty source", KindItem, "longsword||a sword", Ref{KindItem, "longsword", "DMG"}},
		{"whitespace trimmed", KindCondition, "  prone | XPHB ", Ref{KindCondition, "prone", "XPHB"}},
		{"case preserved", KindMonster, "Goblin Warrior|xmm", Ref{KindMonster, "Goblin Warrior", "xmm"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRef(tt.kind, tt.in)
			if err != nil {
				t.Fatalf("ParseRef(%q) error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseRef(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseRefEmptyName(t *testing.T) {
	for _, in := range []string{"", "|PHB", "   |PHB"} {
		if _, err := ParseRef(KindSpell, in); !errors.Is(err, ErrEmptyRefName) {
			t.Errorf("ParseRef(%q) error = %v, want ErrEmptyRefName", in, err)
		}
	}
}

func TestRefKeyIsCaseInsensitive(t *testing.T) {
	a, _ := ParseRef(KindSpell, "Fireball|XPHB")
	b, _ := ParseRef(KindSpell, "fireball|xphb")
	if a.Key() != b.Key() {
		t.Errorf("keys differ: %q vs %q", a.Key(), b.Key())
	}
	if want := "spell:fireball|xphb"; a.Key() != want {
		t.Errorf("Key() = %q, want %q", a.Key(), want)
	}
	c := Ref{KindMonster, "Fireball", "XPHB"}
	if a.Key() == c.Key() {
		t.Errorf("keys of different kinds must differ: %q", a.Key())
	}
}

func TestDefaultSources(t *testing.T) {
	want := map[Kind]string{
		KindMonster: "MM", KindLegendaryGroup: "MM",
		KindSpell: "PHB", KindFeat: "PHB", KindCondition: "PHB", KindStatus: "PHB",
		KindAction: "PHB", KindSense: "PHB", KindSkill: "PHB",
		KindClass: "PHB", KindSubclass: "PHB", KindClassFeature: "PHB", KindSubclassFeature: "PHB",
		KindItem: "DMG", KindBaseItem: "DMG", KindMagicVariant: "DMG",
		KindDisease: "DMG", KindVariantRule: "DMG",
		KindItemProperty: "PHB", KindItemMastery: "XPHB", KindOptionalFeature: "PHB", KindSpecies: "PHB", KindBackground: "PHB", KindReference: "XDMG", KindMonsterTemplate: "MM",
		KindEncounter: "DMG", KindEncounterTable: "DMG", KindLootTable: "DMG",
	}
	for _, k := range Kinds() {
		w, ok := want[k]
		if !ok {
			t.Errorf("kind %s has no expected default source in this test", k)
			continue
		}
		if got := k.DefaultSource(); got != w {
			t.Errorf("%s.DefaultSource() = %q, want %q", k, got, w)
		}
	}
}

func TestKindRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Kinds() {
		if seen[k.String()] {
			t.Errorf("duplicate kind name %q", k)
		}
		seen[k.String()] = true
		got, ok := ParseKind(k.String())
		if !ok || got != k {
			t.Errorf("ParseKind(%q) = %v, %v", k.String(), got, ok)
		}
	}
	if _, ok := ParseKind("dragon"); ok {
		t.Error("ParseKind accepted an unknown kind")
	}
	if Kind(200).String() != "unknown" {
		t.Error("out-of-range kind should stringify as unknown")
	}
}

func TestSourceKindRank(t *testing.T) {
	order := []SourceKind{SourceUnknown, SourcePlaytest, SourceAdventure, SourceRulebook}
	for i := 1; i < len(order); i++ {
		if order[i].Rank() <= order[i-1].Rank() {
			t.Errorf("%s should rank above %s", order[i], order[i-1])
		}
	}
}

func TestParseEdition(t *testing.T) {
	for in, want := range map[string]Edition{"classic": EditionClassic, "ONE": EditionOne} {
		if got, ok := ParseEdition(in); !ok || got != want {
			t.Errorf("ParseEdition(%q) = %v, %v", in, got, ok)
		}
	}
	if _, ok := ParseEdition("2024"); ok {
		t.Error("ParseEdition accepted an unknown value")
	}
	if EditionOne.Label() != "2024" || EditionClassic.Label() != "2014" {
		t.Error("unexpected edition labels")
	}
}

func TestEnumTextRoundTrip(t *testing.T) {
	for _, e := range []Edition{EditionUnknown, EditionClassic, EditionOne} {
		b, _ := e.MarshalText()
		var got Edition
		if err := got.UnmarshalText(b); err != nil || got != e {
			t.Errorf("edition %v round-tripped to %v (%v)", e, got, err)
		}
	}
	for _, k := range []SourceKind{SourceUnknown, SourcePlaytest, SourceAdventure, SourceRulebook} {
		b, _ := k.MarshalText()
		var got SourceKind
		if err := got.UnmarshalText(b); err != nil || got != k {
			t.Errorf("source kind %v round-tripped to %v (%v)", k, got, err)
		}
	}
}

func TestCR(t *testing.T) {
	for cr, want := range map[string]int{"0": 2, "1/4": 2, "4": 2, "5": 3, "8": 3, "9": 4, "17": 6, "21": 7, "30": 9} {
		if pb, ok := CRToPB(cr); !ok || pb != want {
			t.Errorf("CRToPB(%s) = %d %v, want %d", cr, pb, ok, want)
		}
	}
	if xp, ok := CRToXP("1/4"); !ok || xp != 50 {
		t.Errorf("CRToXP(1/4) = %d", xp)
	}
	if _, ok := CRToPB("Unknown"); ok {
		t.Error("Unknown CR has no PB")
	}
}
