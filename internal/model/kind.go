package model

import "strings"

// Kind is the type of an entity, such as a monster or a spell.
type Kind uint8

// Entity kinds. KindUnknown is the zero value and never names a real entity.
const (
	KindUnknown Kind = iota
	KindMonster
	KindLegendaryGroup
	KindSpell
	KindItem
	KindBaseItem
	KindMagicVariant
	KindFeat
	KindCondition
	KindDisease
	KindStatus
	KindVariantRule
	KindAction
	KindSense
	KindSkill
	KindClass
	KindSubclass
	KindClassFeature
	KindSubclassFeature
	KindItemProperty
	KindItemMastery
	// KindOptionalFeature (invocations, maneuvers, …) is not built yet
	// (Phase 1.5); it exists so links to it are counted.
	KindOptionalFeature
	// KindSpecies is a species (a race in the 2014 books), or a subrace
	// merged with its race, "Elf (High)" (T46). New kinds go at the end:
	// pack files store a kind's number.
	KindSpecies
	// KindBackground is a character background (T48).
	KindBackground
	// KindReference is a DM screen section (T53): rules tables gathered
	// from the books, one entity per section.
	KindReference
	// KindMonsterTemplate is a template that modifies a stat block, e.g.
	// the 2014 Shadow Dragon Template (T60).
	KindMonsterTemplate
	// KindEncounter is a prepared encounter (T86).
	KindEncounter
	// KindEncounterTable is a random encounter table (T86).
	KindEncounterTable
	// KindLootTable is a treasure table: a hoard, magic items, gems (T93).
	KindLootTable

	numKinds // keep last
)

type kindInfo struct {
	name  string // stable machine name, used in pack files and refs
	short string // short display label
	// defaultSource is the source 5etools assumes when a reference omits it,
	// e.g. {@spell fireball} means fireball|PHB. Taken from the tag classes'
	// defaultSource in 5etools-src/js/render.js.
	defaultSource string
}

var kinds = [numKinds]kindInfo{
	KindUnknown:         {"unknown", "?", ""},
	KindMonster:         {"monster", "mon", "MM"},
	KindLegendaryGroup:  {"legendarygroup", "leg", "MM"},
	KindSpell:           {"spell", "spell", "PHB"},
	KindItem:            {"item", "item", "DMG"},
	KindBaseItem:        {"baseitem", "item", "DMG"},
	KindMagicVariant:    {"magicvariant", "var", "DMG"},
	KindFeat:            {"feat", "feat", "PHB"},
	KindCondition:       {"condition", "cond", "PHB"},
	KindDisease:         {"disease", "dis", "DMG"},
	KindStatus:          {"status", "stat", "PHB"},
	KindVariantRule:     {"variantrule", "rule", "DMG"},
	KindAction:          {"action", "act", "PHB"},
	KindSense:           {"sense", "sense", "PHB"},
	KindSkill:           {"skill", "skill", "PHB"},
	KindClass:           {"class", "class", "PHB"},
	KindSubclass:        {"subclass", "sub", "PHB"},
	KindClassFeature:    {"classfeature", "feat", "PHB"},
	KindSubclassFeature: {"subclassfeature", "feat", "PHB"},
	KindItemProperty:    {"itemproperty", "prop", "PHB"},
	KindItemMastery:     {"itemmastery", "mast", "XPHB"},
	KindOptionalFeature: {"optionalfeature", "opt", "PHB"},
	KindSpecies:         {"species", "spc", "PHB"},
	KindBackground:      {"background", "bg", "PHB"},
	KindReference:       {"reference", "ref", "XDMG"},
	KindMonsterTemplate: {"monstertemplate", "tmpl", "MM"},
	KindEncounter:       {"encounter", "enc", "DMG"},
	KindEncounterTable:  {"encountertable", "table", "DMG"},
	KindLootTable:       {"loottable", "loot", "DMG"},
}

// Kinds returns every real kind (excluding KindUnknown), in declaration order.
func Kinds() []Kind {
	out := make([]Kind, 0, numKinds-1)
	for k := KindUnknown + 1; k < numKinds; k++ {
		out = append(out, k)
	}
	return out
}

// Valid reports whether k is a real kind.
func (k Kind) Valid() bool { return k > KindUnknown && k < numKinds }

func (k Kind) info() kindInfo {
	if k >= numKinds {
		return kinds[KindUnknown]
	}
	return kinds[k]
}

// String returns the stable machine name, e.g. "monster".
func (k Kind) String() string { return k.info().name }

// Short returns a short display label, e.g. "mon".
func (k Kind) Short() string { return k.info().short }

// DefaultSource returns the source assumed when a reference of this kind
// omits one.
func (k Kind) DefaultSource() string { return k.info().defaultSource }

// ParseKind parses a machine name as returned by Kind.String. It is
// case-insensitive.
func ParseKind(s string) (Kind, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for k := KindUnknown + 1; k < numKinds; k++ {
		if kinds[k].name == s {
			return k, true
		}
	}
	return KindUnknown, false
}

// MarshalText implements encoding.TextMarshaler.
func (k Kind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler. Unrecognised names
// decode as KindUnknown.
func (k *Kind) UnmarshalText(b []byte) error {
	*k, _ = ParseKind(string(b))
	return nil
}

// LinkKinds are the kinds a link of kind k may resolve to, in order: its
// own, then for {@item} base items and magic variants (a link names an
// item without saying which of the three lists it's in).
func LinkKinds(k Kind) []Kind {
	if k == KindItem {
		return itemLinkKinds
	}
	if int(k) >= len(allKinds) {
		return []Kind{k}
	}
	return allKinds[k : k+1 : k+1] // capped: appending copies
}

var itemLinkKinds = []Kind{KindItem, KindBaseItem, KindMagicVariant}

// allKinds[k] == k, so LinkKinds can return a one-kind slice without
// allocating.
var allKinds = func() []Kind {
	ks := make([]Kind, numKinds+1)
	for i := range ks {
		ks[i] = Kind(i)
	}
	return ks
}()
