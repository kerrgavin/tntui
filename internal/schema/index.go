package schema

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Index fills a row's page, aliases and facets from its body (T63), so an
// entry made in the app gets the same list columns and filters as one
// built from 5etools. row.Kind must be set; row.Parents marks variants.
// The row's identity (name, ref name, source, edition) and relations are
// left alone.
func Index(row *pack.IndexRow, b any) {
	var x facets
	switch b := b.(type) {
	case *body.Monster:
		row.Page, row.Aliases = b.Page, b.Aliases
		monsterFacets(&x, b, len(row.Parents) > 0)
	case *body.Spell:
		row.Page, row.Aliases = b.Page, b.Aliases
		spellFacets(&x, b)
	case *body.Item:
		row.Page, row.Aliases = b.Page, b.Aliases
		itemFacets(&x, b, row.Kind)
	case *body.ItemProperty:
		row.Page, row.Aliases = b.Page, []string{b.Abbrev}
	case *body.ItemMastery:
		row.Page = b.Page
	case *body.LegendaryGroup:
		row.Page = b.Page
	case *body.Feat:
		row.Page = b.Page
		featFacets(&x, b)
	case *body.Condition:
		row.Page = b.Page
		if b.Type != "" {
			x.raw("type", strings.ToLower(b.Type))
		}
	case *body.Rule:
		row.Page = b.Page
		ruleFacets(&x, b, row.Kind)
	case *body.Class:
		row.Page = b.Page
		classFacets(&x, b)
	case *body.Subclass:
		row.Page = b.Page
		x.raw("class", strings.ToLower(b.ClassName))
		if b.Caster != "" {
			x.raw("caster", b.Caster)
		}
	case *body.SubclassFeature:
		row.Page = b.Page
		x.raw("class", strings.ToLower(b.ClassName))
		x.raw("level", strconv.Itoa(b.Level))
		x.raw("subclass", strings.ToLower(b.SubclassShortName))
	case *body.ClassFeature:
		row.Page = b.Page
		x.raw("class", strings.ToLower(b.ClassName))
		x.raw("level", strconv.Itoa(b.Level))
	case *body.OptionalFeature:
		row.Page, row.Aliases = b.Page, b.Aliases
		optFeatureFacets(&x, b)
	case *body.Species:
		row.Page, row.Aliases = b.Page, b.Aliases
		speciesFacets(&x, b)
	case *body.Background:
		row.Page, row.Aliases = b.Page, b.Aliases
		x.raw("skill", b.Skills...)
		x.raw("tool", b.Tools...)
		x.raw("feat", b.Feats...)
		x.raw("ability", b.Abilities...)
	case *body.Reference:
		if len(b.Parts) > 0 {
			row.Page = b.Parts[0].Page
		}
		x.raw("group", strings.ToLower(b.Group))
		x.raw("order", fmt.Sprintf("%02d", b.Order))
	case *body.MonsterTemplate:
		row.Page = b.Page
		x.raw("type", "template")
	case *body.Encounter:
		row.Page = b.Page
		encounterFacets(&x, b)
	case *body.EncounterTable:
		row.Page = b.Page
		tableFacets(&x, b)
	case *body.LootTable:
		row.Page = b.Page
		lootFacets(&x, b)
	}
	x.add("tags", Tags(b)...)                                                                         // not "tag": monsters' type tags have that
	slices.SortStableFunc(x.list, func(a, b pack.Facet) int { return strings.Compare(a.Key, b.Key) }) // IndexRow.Facet searches
	row.Facets = x.list
}

// Tags returns a body's tags (T74) as the tags facet holds them: trimmed,
// lower case, without a leading #; nil for a body without any.
func Tags(b any) []string {
	v := reflect.ValueOf(b)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	f := v.Elem().FieldByName("Tags")
	if !f.IsValid() || f.Type() != reflect.TypeFor[[]string]() {
		return nil
	}
	var out []string
	for _, t := range f.Interface().([]string) {
		if t = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t), "#")); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// facets collects a row's facets.
type facets struct{ list []pack.Facet }

// add adds a facet of the non-empty, distinct values, if there are any.
func (x *facets) add(key string, values ...string) {
	var vs []string
	for _, v := range values {
		if v != "" && !slices.Contains(vs, v) {
			vs = append(vs, v)
		}
	}
	x.raw(key, vs...)
}

// raw adds a facet of the values as they are, if there are any.
func (x *facets) raw(key string, values ...string) {
	if len(values) > 0 {
		x.list = append(x.list, pack.Facet{Key: key, Values: values})
	}
}

// flags collects the values of a "flag" facet.
type flags []string

func (f *flags) set(on bool, name string) {
	if on {
		*f = append(*f, name)
	}
}

func monsterFacets(x *facets, m *body.Monster, variant bool) {
	if m.CR != nil {
		x.add("cr", m.CR.CR)
	}
	x.add("size", m.Size...)
	x.add("type", append([]string{m.Type.Type}, m.Type.Choose...)...)
	var tags []string
	for _, t := range m.Type.Tags {
		tags = append(tags, strings.ToLower(t.Tag))
	}
	x.add("tag", tags...)
	var align []string
	for _, a := range m.Alignment {
		align = append(align, a.Codes...)
	}
	x.add("align", align...)
	x.add("env", m.Environments...)
	var f flags
	f.set(m.IsNPC, "npc")
	f.set(m.IsNamed, "named")
	f.set(m.Type.SidekickType != "", "sidekick")
	f.set(len(m.Legendary) > 0, "legendary")
	f.set(len(m.Mythic) > 0, "mythic")
	f.set(len(m.Spellcasting) > 0, "spellcaster")
	f.set(m.Type.SwarmSize != "", "swarm")
	f.set(m.SummonedBySpell != "" || m.SummonedByClass != "", "summon")
	f.set(variant, "variant")
	x.add("flag", f...)
}

func spellFacets(x *facets, sp *body.Spell) {
	x.add("level", strconv.Itoa(sp.Level))
	x.add("school", strings.ToLower(model.SpellSchoolName(sp.School)))
	var units []string
	for _, t := range sp.Time {
		units = append(units, t.Unit)
	}
	x.add("time", units...)
	x.add("range", RangeFacet(sp.Range)...)
	c := sp.Components
	var comps flags
	comps.set(c.V, "v")
	comps.set(c.S, "s")
	comps.set(c.M != "" || c.HasM, "m")
	comps.set(c.R, "r")
	comps.set(c.MCost > 0, "costly")
	comps.set(c.MConsume == "true", "consumed")
	x.add("comp", comps...)
	var classes []string
	for _, cl := range sp.Classes {
		if !cl.Variant {
			classes = append(classes, strings.ToLower(cl.Name))
		}
	}
	x.add("class", classes...)
	var subs []string
	for _, s := range sp.Subclasses {
		subs = append(subs, strings.ToLower(s.ShortName))
	}
	x.add("subclass", subs...)
	x.add("damage", sp.DamageInflict...)
	x.add("save", sp.SavingThrow...)
	x.add("condition", sp.ConditionInflict...)
	var f flags
	f.set(sp.Ritual, "ritual")
	for _, d := range sp.Duration {
		f.set(d.Concentration, "concentration")
	}
	f.set(len(sp.ScalingDice) > 0 || len(sp.HigherLevel) > 0, "scaling")
	f.set(len(sp.SpellAttack) > 0, "attack")
	x.add("flag", f...)
}

// RangeFacet is a spell's range facet: "ranged" for distances, else
// self/touch/sight/unlimited/special, plus the area shape for self-centred
// areas ("self", "cone").
func RangeFacet(r body.SpellRange) []string {
	switch r.Type {
	case "point":
		switch r.Distance {
		case "feet", "miles":
			return []string{"ranged"}
		case "":
			return nil
		}
		return []string{r.Distance}
	case "special":
		return []string{"special"}
	}
	return []string{"self", r.Type}
}

func itemFacets(x *facets, it *body.Item, kind model.Kind) {
	rarity := it.Rarity
	if rarity == "" {
		rarity = "none"
	}
	x.add("rarity", rarity)
	types := append([]string{}, it.Types...)
	for _, broad := range []string{"weapon", "armor"} { // so type:weapon finds martial weapons
		if slices.ContainsFunc(it.Types, func(t string) bool { return strings.Contains(t, broad) }) {
			types = append(types, broad)
		}
	}
	x.add("type", types...)
	switch it.Attunement {
	case "":
		x.add("attune", "no")
	case "required", "optional":
		x.add("attune", it.Attunement)
	default:
		x.add("attune", "required", "by")
	}
	magic := "magic"
	if kind == model.KindBaseItem || it.Rarity == "none" || it.Rarity == "unknown" || it.Rarity == "" {
		magic = "mundane"
	}
	x.add("magic", magic)
	if it.ValueCP != nil {
		x.add("value", strconv.FormatFloat(*it.ValueCP/100, 'f', -1, 64))
	}
	if it.WeightLb != 0 {
		x.add("weight", strconv.FormatFloat(it.WeightLb, 'f', -1, 64))
	}
	var f flags
	f.set(it.Attunement != "" && it.Attunement != "optional", "attune")
	f.set(magic == "magic", "magic")
	f.set(len(it.Group) > 0, "group")
	f.set(kind == model.KindMagicVariant, "variant")
	f.set(it.Sentient, "sentient")
	f.set(it.Cursed, "cursed")
	x.add("flag", f...)
	x.add("damage", it.DamageType)
}

func featFacets(x *facets, ft *body.Feat) {
	cat := "other"
	if ft.Category != "" {
		cat = strings.ToLower(FeatCategoryName(ft.Category))
	}
	x.raw("category", cat)
	short := ft.PrereqSummary
	if short == "" {
		short = "none"
	}
	x.raw("prereq", short)
	var levels []string
	for _, l := range ft.PrereqLevels {
		levels = append(levels, strconv.Itoa(l))
	}
	x.add("level", levels...)
	req := ft.Requires
	if len(req) == 0 {
		req = []string{"none"}
	}
	x.raw("requires", req...)
	x.raw("ability", ft.Abilities...)
	if ft.Repeats {
		x.raw("flag", "repeatable")
	}
}

func ruleFacets(x *facets, r *body.Rule, kind model.Kind) {
	switch kind {
	case model.KindVariantRule:
		if t := RuleTypeName(r.RuleType); t != "" {
			x.raw("ruletype", strings.ToLower(t))
		}
	case model.KindAction:
		x.raw("time", r.TimeUnits...)
		if r.FromVariant {
			x.raw("flag", "variant")
		}
	case model.KindSkill:
		if r.Ability != "" {
			x.raw("ability", r.Ability)
		}
	}
}

func classFacets(x *facets, c *body.Class) {
	if c.HitDie > 0 {
		x.raw("hd", "d"+strconv.Itoa(c.HitDie))
	}
	if c.Caster != "" {
		x.raw("caster", c.Caster)
	}
	if len(c.Primary) > 0 && c.Primary[0] != "" {
		x.raw("primary", c.Primary...)
	}
	var f flags
	f.set(c.Sidekick, "sidekick")
	f.set(c.Hero, "hero")
	x.raw("flag", f...)
}

func optFeatureFacets(x *facets, of *body.OptionalFeature) {
	var types, classes, codes []string
	for _, c := range of.FeatureTypes {
		t := optTypeSlugs[c]
		if t == "" {
			t = strings.ToLower(OptFeatureTypeName(c))
		}
		if !slices.Contains(types, t) {
			types = append(types, t)
		}
		if cl := optTypeClasses[c]; cl != "" && !slices.Contains(classes, cl) {
			classes = append(classes, cl)
		}
		codes = append(codes, strings.ToLower(c))
	}
	for _, cl := range of.PrereqClasses {
		if !slices.Contains(classes, cl) {
			classes = append(classes, cl)
		}
	}
	x.raw("type", types...)
	x.raw("ftype", codes...) // raw codes, for the classes context (T50)
	x.raw("class", classes...)
	x.raw("level", strconv.Itoa(max(of.Level, 1))) // no level prerequisite: open from level 1
	if of.Consumes != "" {
		x.raw("consumes", strings.ToLower(of.Consumes))
	}
	if of.PrereqSummary != "" {
		x.raw("prereq", of.PrereqSummary)
	}
	x.raw("typename", of.Type)
}

func speciesFacets(x *facets, sp *body.Species) {
	var sizes []string
	for _, s := range sp.Sizes {
		sizes = append(sizes, strings.ToLower(SizeName(s)))
	}
	x.add("size", sizes...)
	if sp.Walk > 0 {
		x.add("speed", strconv.Itoa(sp.Walk))
	}
	f := flags(slices.Clone(sp.SpeedModes))
	if sp.Darkvision > 0 {
		x.add("darkvision", strconv.Itoa(sp.Darkvision))
		f = append(f, "darkvision")
	}
	x.add("ability", sp.Abilities...)
	x.add("resist", append(slices.Clone(sp.Resist), sp.ResistChoices...)...)
	types := sp.CreatureTypes
	if len(types) == 0 {
		types = []string{"humanoid"}
	}
	x.add("type", types...)
	f.set(sp.Lineage, "lineage")
	f.set(sp.Base, "base")
	f.set(sp.Subrace, "subrace")
	x.add("flag", f...)
}

func encounterFacets(x *facets, e *body.Encounter) {
	x.add("location", strings.ToLower(e.Location))
	x.add("rules", e.Rules)
	if e.Level > 0 {
		x.add("level", strconv.Itoa(e.Level))
	}
	x.add("difficulty", e.Difficulty)
	var names []string
	for _, c := range e.Creatures {
		names = append(names, strings.ToLower(c.Monster.Name))
	}
	x.add("creature", names...)
}

func tableFacets(x *facets, t *body.EncounterTable) {
	x.add("env", t.Environments...)
	if t.LevelMin > 0 {
		var levels []string
		for l := t.LevelMin; l <= max(t.LevelMin, min(t.LevelMax, 20)); l++ {
			levels = append(levels, strconv.Itoa(l))
		}
		x.raw("level", levels...)
	}
	var names []string
	for _, r := range t.Rows {
		for _, ref := range markup.Refs(r.Text, model.KindMonster) {
			names = append(names, strings.ToLower(ref.Name))
		}
	}
	x.add("creature", names...)
}

func lootFacets(x *facets, t *body.LootTable) {
	x.add("group", t.Group)
	if t.CRMax > 0 || t.CRMin > 0 {
		var crs []string
		if t.CRMin == 0 {
			crs = append(crs, "0", "1/8", "1/4", "1/2")
		}
		for cr := max(t.CRMin, 1); cr <= max(t.CRMin, min(t.CRMax, 30)); cr++ {
			crs = append(crs, strconv.Itoa(cr))
		}
		x.raw("cr", crs...)
	}
	if t.LevelMin > 0 {
		var levels []string
		for l := t.LevelMin; l <= max(t.LevelMin, min(t.LevelMax, 20)); l++ {
			levels = append(levels, strconv.Itoa(l))
		}
		x.raw("level", levels...)
	}
	var names []string
	for _, r := range t.Rows {
		for _, ref := range markup.Refs(r.Text, model.KindItem) {
			names = append(names, strings.ToLower(ref.Name))
		}
	}
	x.add("item", names...)
}

// Code tables for the facets and for display text.

var sizeNames = map[string]string{"F": "Fine", "D": "Diminutive", "T": "Tiny", "S": "Small", "M": "Medium",
	"L": "Large", "H": "Huge", "G": "Gargantuan", "C": "Colossal", "V": "Varies"}

// SizeName names a size code: "M" → "Medium".
func SizeName(code string) string { return sizeNames[code] }

var featCategories = map[string]string{"D": "Dragonmark", "DG": "Dark Gift", "G": "General", "O": "Origin",
	"FS": "Fighting Style", "FS:P": "Fighting Style Replacement (Paladin)",
	"FS:R": "Fighting Style Replacement (Ranger)", "EB": "Epic Boon"}

// FeatCategoryName names a feat category code: "G" → "General".
func FeatCategoryName(c string) string {
	if n, ok := featCategories[c]; ok {
		return n
	}
	return c
}

var ruleTypes = map[string]string{"C": "Core", "O": "Optional", "P": "Prerelease", "V": "Variant",
	"VO": "Variant Optional", "VV": "Variant Variant", "U": "Unknown"}

// RuleTypeName names a variant rule type code: "O" → "Optional"; "" for
// an unknown code.
func RuleTypeName(code string) string { return ruleTypes[code] }

// optFeatureTypes ports Parser.OPT_FEATURE_TYPE_TO_FULL.
var optFeatureTypes = map[string]string{
	"AI": "Artificer Infusion", "ED": "Elemental Discipline", "EI": "Eldritch Invocation", "MM": "Metamagic",
	"MV": "Maneuver", "MV:B": "Maneuver, Battle Master", "MV:C2-UA": "Maneuver, Cavalier V2 (UA)",
	"AS:V1-UA": "Arcane Shot, V1 (UA)", "AS:V2-UA": "Arcane Shot, V2 (UA)", "AS": "Arcane Shot", "OTH": "Other",
	"FS:F": "Fighting Style; Fighter", "FS:B": "Fighting Style; Bard", "FS:P": "Fighting Style; Paladin",
	"FS:R": "Fighting Style; Ranger", "PB": "Pact Boon", "OR": "Onomancy Resonant", "RN": "Rune Knight Rune",
	"AF": "Alchemical Formula", "TT": "Traveler's Trick", "RP": "Renown Perk",
}

// OptFeatureTypeName names an optional feature type code: "EI" →
// "Eldritch Invocation".
func OptFeatureTypeName(code string) string {
	if s, ok := optFeatureTypes[code]; ok {
		return s
	}
	return code
}

// optTypeSlugs are the `type:` facet values: short, readable names.
var optTypeSlugs = map[string]string{
	"AI": "infusion", "ED": "elemental discipline", "EI": "invocation", "MM": "metamagic", "MV": "maneuver",
	"MV:B": "maneuver", "AS": "arcane shot", "FS:F": "fighting style", "FS:B": "fighting style",
	"FS:P": "fighting style", "FS:R": "fighting style", "PB": "pact boon", "RN": "rune", "RP": "renown perk",
	"OR": "onomancy resonant", "AF": "alchemical formula", "TT": "traveler's trick", "OTH": "other",
}

// optTypeClasses are the classes a feature type belongs to.
var optTypeClasses = map[string]string{
	"AI": "artificer", "ED": "monk", "EI": "warlock", "MM": "sorcerer", "MV:B": "fighter", "AS": "fighter",
	"FS:F": "fighter", "FS:B": "bard", "FS:P": "paladin", "FS:R": "ranger", "PB": "warlock", "RN": "fighter",
}
