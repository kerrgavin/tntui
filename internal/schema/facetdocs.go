package schema

import "tntui/internal/model"

// FacetDoc documents one facet key Index writes (T63).
type FacetDoc struct{ Key, Meaning string }

func fd(key, meaning string) FacetDoc { return FacetDoc{key, meaning} }

var itemFacetDocs = []FacetDoc{
	fd("rarity", "The rarity; `none` for mundane items."),
	fd("type", "Lower-case type words (`martial weapon`, `wondrous item`), plus `weapon` or `armor` for any kind of either."),
	fd("attune", "`no`, `required`, `optional`, or `required` and `by` for \"requires attunement by …\"."),
	fd("magic", "`magic` or `mundane`."),
	fd("value", "The value in gold pieces."),
	fd("weight", "The weight in pounds."),
	fd("flag", "`attune`, `magic`, `group`, `variant` (a generic variant), `sentient`, `cursed`."),
	fd("damage", "A weapon's damage type."),
}

var conditionFacetDocs = []FacetDoc{fd("type", "A disease's type, in lower case.")}

// facetDocs lists, per kind, the facets Index writes and what they hold.
var facetDocs = map[model.Kind][]FacetDoc{
	model.KindMonster: {
		fd("cr", "The challenge rating: `1/4`, `5`."),
		fd("size", "Size codes: `M`, `L`."),
		fd("type", "The creature type, or the types it chooses from."),
		fd("tag", "Type tags in lower case: `goblinoid`."),
		fd("align", "Alignment codes: `L`, `N`, `E`, …"),
		fd("env", "Environments."),
		fd("flag", "`npc`, `named`, `sidekick`, `legendary`, `mythic`, `spellcaster`, `swarm`, `summon`, `variant` (it has a parent)."),
	},
	model.KindSpell: {
		fd("level", "The spell level; `0` for cantrips."),
		fd("school", "The school's name in lower case."),
		fd("time", "Casting time units: `action`, `bonus`, `reaction`, `minute`, …"),
		fd("range", "`ranged`, `touch`, `sight`, …, or `self` and the area shape (`cone`)."),
		fd("comp", "Components: `v`, `s`, `m`, `r`, plus `costly` and `consumed`."),
		fd("class", "Classes with it on their list (not optional lists), in lower case."),
		fd("subclass", "Subclasses' short names, in lower case."),
		fd("damage", "Damage types it deals."),
		fd("save", "Saving throws it calls for."),
		fd("condition", "Conditions it inflicts."),
		fd("flag", "`ritual`, `concentration`, `scaling`, `attack`."),
	},
	model.KindItem:         itemFacetDocs,
	model.KindBaseItem:     itemFacetDocs,
	model.KindMagicVariant: itemFacetDocs,
	model.KindFeat: {
		fd("category", "The category's name in lower case; `other` if none."),
		fd("prereq", "The short prerequisite; `none` if none."),
		fd("level", "Levels the prerequisite names."),
		fd("requires", "What the prerequisite asks for: `level`, `ability`, `spellcasting`, …; `none`."),
		fd("ability", "Abilities it can increase."),
		fd("flag", "`repeatable`."),
	},
	model.KindCondition: conditionFacetDocs,
	model.KindDisease:   conditionFacetDocs,
	model.KindStatus:    conditionFacetDocs,
	model.KindVariantRule: {
		fd("ruletype", "The rule type in lower case: `optional`, `variant`, …"),
	},
	model.KindAction: {
		fd("time", "Time units: `action`, `bonus`, `reaction`, …"),
		fd("flag", "`variant` (from a variant rule)."),
	},
	model.KindSkill: {fd("ability", "The skill's ability code.")},
	model.KindClass: {
		fd("hd", "The hit die: `d10`."),
		fd("caster", "The caster progression: `full`, `1/2`, …"),
		fd("primary", "Primary ability codes."),
		fd("flag", "`sidekick`, `hero`."),
	},
	model.KindSubclass: {
		fd("class", "The class, in lower case."),
		fd("caster", "The caster progression, for subclasses that cast."),
	},
	model.KindClassFeature: {
		fd("class", "The class, in lower case."),
		fd("level", "The level it's gained at."),
	},
	model.KindSubclassFeature: {
		fd("class", "The class, in lower case."),
		fd("level", "The level it's gained at."),
		fd("subclass", "The subclass's short name, in lower case."),
	},
	model.KindOptionalFeature: {
		fd("type", "Short type names: `invocation`, `maneuver`, `fighting style`, …"),
		fd("ftype", "Type codes in lower case: `ei`, `mv:b`."),
		fd("class", "Classes it belongs to (by type, or by its prerequisite)."),
		fd("level", "The prerequisite level; `1` if none."),
		fd("consumes", "The resource it uses, in lower case."),
		fd("prereq", "The short prerequisite."),
		fd("typename", "The type note as printed."),
	},
	model.KindSpecies: {
		fd("size", "Sizes in lower case: `medium`."),
		fd("speed", "Walking speed in feet."),
		fd("darkvision", "Darkvision range in feet."),
		fd("ability", "Abilities it increases (2014)."),
		fd("resist", "Damage types it resists or may choose to."),
		fd("type", "Creature types; `humanoid` by default."),
		fd("flag", "`burrow`, `climb`, `fly`, `swim`, `darkvision`, `lineage`, `base` (has subraces), `subrace`."),
	},
	model.KindBackground: {
		fd("skill", "Skill proficiencies."),
		fd("tool", "Tool proficiencies."),
		fd("feat", "Feats it grants."),
		fd("ability", "Abilities it can increase."),
	},
	model.KindReference: {
		fd("group", "The DM screen group, in lower case."),
		fd("order", "Its position on the screen, two digits: `01`."),
	},
	model.KindMonsterTemplate: {fd("type", "`template`.")},
	model.KindEncounter: {
		fd("location", "Where it happens, in lower case."),
		fd("rules", "`2014` or `2024`, when it isn't the entry's edition."),
		fd("level", "The character level it's built for."),
		fd("difficulty", "The difficulty chosen for it; none if it's calculated."),
		fd("creature", "Its creatures' names, in lower case."),
	},
	model.KindEncounterTable: {
		fd("env", "Environments, as monsters'."),
		fd("level", "Every character level it's for."),
		fd("creature", "The monsters its rows link to, in lower case."),
	},
	model.KindLootTable: {
		fd("group", "`hoard`, `individual`, `magic items`, `gems`, `art objects`, `trinkets` or `other`."),
		fd("cr", "Every challenge rating it's for, as monsters' (`1/4`, `7`); up to 30 for \"17+\"."),
		fd("level", "Every character level it's for."),
		fd("item", "The items its rows link to, in lower case."),
	},
}

// FacetDocs returns the facets Index writes for kind k.
func FacetDocs(k model.Kind) []FacetDoc { return facetDocs[k] }
