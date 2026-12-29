// Package schema defines the content schema of packs (PLAN D19, T61): which
// body type each kind uses, the schema version, and how bodies from older
// versions are upgraded. docs/content-schema.md is the written spec; its
// generated sections come from this package (see spec_test.go).
package schema

import (
	"errors"
	"fmt"
	"reflect"
	"sort"

	"tntui/internal/body"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Version is the content schema version this build writes and reads.
// Changing a body, the entries nodes or the markup in a way older packs
// don't follow means bumping it and adding a migration (migrate.go).
//
//	1  T61
//	2  T86: encounters and encounter tables
//	3  T93: loot tables
//	4  scripts in place of effects
const Version = 4

// ErrNewer is returned for a pack whose content is newer than this build
// understands.
var ErrNewer = errors.New("built by a newer tntui")

// Of returns a manifest's schema version; packs from before T61 have none
// and are version 1.
func Of(m pack.Manifest) int {
	if m.SchemaVersion == 0 {
		return 1
	}
	return m.SchemaVersion
}

// Check reports whether this build can read a pack's content.
func Check(m pack.Manifest) error {
	if v := Of(m); v > Version {
		return fmt.Errorf("%w (content schema %d; this tntui reads up to %d)", ErrNewer, v, Version)
	}
	return nil
}

// bodyTypes maps each kind to its body type in package body.
var bodyTypes = map[model.Kind]reflect.Type{
	model.KindMonster:         reflect.TypeFor[body.Monster](),
	model.KindLegendaryGroup:  reflect.TypeFor[body.LegendaryGroup](),
	model.KindSpell:           reflect.TypeFor[body.Spell](),
	model.KindItem:            reflect.TypeFor[body.Item](),
	model.KindBaseItem:        reflect.TypeFor[body.Item](),
	model.KindMagicVariant:    reflect.TypeFor[body.Item](),
	model.KindFeat:            reflect.TypeFor[body.Feat](),
	model.KindCondition:       reflect.TypeFor[body.Condition](),
	model.KindDisease:         reflect.TypeFor[body.Condition](),
	model.KindStatus:          reflect.TypeFor[body.Condition](),
	model.KindVariantRule:     reflect.TypeFor[body.Rule](),
	model.KindAction:          reflect.TypeFor[body.Rule](),
	model.KindSense:           reflect.TypeFor[body.Rule](),
	model.KindSkill:           reflect.TypeFor[body.Rule](),
	model.KindClass:           reflect.TypeFor[body.Class](),
	model.KindSubclass:        reflect.TypeFor[body.Subclass](),
	model.KindClassFeature:    reflect.TypeFor[body.ClassFeature](),
	model.KindSubclassFeature: reflect.TypeFor[body.SubclassFeature](),
	model.KindItemProperty:    reflect.TypeFor[body.ItemProperty](),
	model.KindItemMastery:     reflect.TypeFor[body.ItemMastery](),
	model.KindOptionalFeature: reflect.TypeFor[body.OptionalFeature](),
	model.KindSpecies:         reflect.TypeFor[body.Species](),
	model.KindBackground:      reflect.TypeFor[body.Background](),
	model.KindReference:       reflect.TypeFor[body.Reference](),
	model.KindMonsterTemplate: reflect.TypeFor[body.MonsterTemplate](),
	model.KindEncounter:       reflect.TypeFor[body.Encounter](),
	model.KindEncounterTable:  reflect.TypeFor[body.EncounterTable](),
	model.KindLootTable:       reflect.TypeFor[body.LootTable](),
}

// BodyType returns the body type of kind k, or nil for a kind without one.
func BodyType(k model.Kind) reflect.Type { return bodyTypes[k] }

// NewBody returns a pointer to a new, empty body for kind k, or nil.
func NewBody(k model.Kind) any {
	t := bodyTypes[k]
	if t == nil {
		return nil
	}
	return reflect.New(t).Interface()
}

// Kinds returns the kinds that have bodies, in kind order.
func Kinds() []model.Kind {
	ks := make([]model.Kind, 0, len(bodyTypes))
	for k := range bodyTypes {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i] < ks[j] })
	return ks
}
