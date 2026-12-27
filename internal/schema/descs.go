package schema

import (
	"slices"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// Field descriptions of every body struct (T62), in declaration order.
// TestDescsMatchBodies keeps them in step with package body.

// Shared value lists.
var (
	sizes = []string{"T=Tiny", "S=Small", "M=Medium", "L=Large", "H=Huge", "G=Gargantuan"}
	// abilities are the lower-case abbreviations stat blocks use.
	abilities   = []string{"str=Strength", "dex=Dexterity", "con=Constitution", "int=Intelligence", "wis=Wisdom", "cha=Charisma"}
	abilityFull = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}
	damageTypes = []string{"acid", "bludgeoning", "cold", "fire", "force", "lightning", "necrotic",
		"piercing", "poison", "psychic", "radiant", "slashing", "thunder"}
	conditions = []string{"blinded", "charmed", "deafened", "exhaustion", "frightened", "grappled",
		"incapacitated", "invisible", "paralyzed", "petrified", "poisoned", "prone", "restrained",
		"stunned", "unconscious"}
	skills = []string{"acrobatics", "animal handling", "arcana", "athletics", "deception", "history",
		"insight", "intimidation", "investigation", "medicine", "nature", "perception", "performance",
		"persuasion", "religion", "sleight of hand", "stealth", "survival"}
	creatureTypes = []string{"aberration", "beast", "celestial", "construct", "dragon", "elemental",
		"fey", "fiend", "giant", "humanoid", "monstrosity", "ooze", "plant", "undead"}
)

// The fields most bodies start with.
func nameF() Desc { return f("name", "Name", "The entry's name, as the card shows it.", req) }
func sourceF() Desc {
	return f("source", "Source", "The source ID it's printed in, e.g. MM or XPHB.", req)
}
func pageF() Desc { return f("page", "Page", "The page in the source; 0 if unknown.") }

func entriesF(help string) Desc { return f("entries", "Text", help) }

func init() {
	describeMonster()
	describeSpell()
	describeItem()
	describeClass()
	describeOther()
	describeEffects()
}

func describeMonster() {
	describe[body.Monster](nameF(), sourceF(), pageF(),
		f("short", "Short name", "How the text refers to it: \"the goblin\", \"Strahd\"."),
		f("shortTitle", "Short name (sentence start)", "The short name at the start of a sentence: \"The goblin\"."),
		f("size", "Size", "One size, or several for \"Medium or Small\".", enum(sizes...)),
		f("sizeNote", "Size note", "Text after the size, e.g. \"(depending on form)\".", as(Markup)),
		f("type", "Creature type", "Its type and tags: humanoid (goblinoid)."),
		f("align", "Alignment", "One alignment, or several options with chances."),
		f("alignPrefix", "Alignment prefix", "Printed before the alignment, e.g. \"Typically \"."),
		f("ac", "Armor Class", "One value, or several (\"15 (natural armor), 18 with mage armor\")."),
		f("hp", "Hit points", "The average and the dice formula, or special text."),
		f("speed", "Speed", "Movement modes, in print order."),
		f("speedNote", "Speed note", "Text after the speeds, e.g. \"(DM's choice)\".", as(Markup)),
		f("init", "Initiative", "A 2024 stat block's initiative modifier, when it isn't the Dexterity modifier."),
		f("abilities", "Ability scores", "Strength, Dexterity, Constitution, Intelligence, Wisdom and Charisma, in that order."),
		f("saves", "Saving throws", "Saving throw bonuses, by ability."),
		f("skills", "Skills", "Skill bonuses."),
		f("skillsOneOf", "Skills (one of)", "Groups of skills the creature has one of."),
		f("skillSpecial", "Skills note", "Special text for skills.", as(Markup)),
		f("senses", "Senses", "e.g. \"darkvision 60 ft.\"; passive Perception is separate.", as(Markup)),
		f("passive", "Passive Perception", "The passive Perception score, as text."),
		f("resist", "Resistances", "Damage resistances."),
		f("immune", "Damage immunities", "Damage immunities."),
		f("vuln", "Vulnerabilities", "Damage vulnerabilities."),
		f("condImmune", "Condition immunities", "Condition immunities."),
		f("langs", "Languages", "Languages it speaks or understands.", as(Markup)),
		f("cr", "Challenge rating", "Its CR, with lair and coven ratings and XP overrides."),
		f("pbNote", "Proficiency bonus note", "Replaces the proficiency bonus derived from CR.", as(Markup)),
		f("gear", "Gear", "Items a 2024 stat block lists as gear."),
		f("treasure", "Treasure", "2024 treasure themes, e.g. \"arcana\".", suggest("any", "arcana", "armaments", "implements", "individual", "relics")),
		f("traits", "Traits", "Traits, each a named entry: \"Nimble Escape. …\"."),
		f("actions", "Actions", "Actions, each a named entry."),
		f("bonus", "Bonus actions", "Bonus actions, each a named entry."),
		f("reactions", "Reactions", "Reactions, each a named entry."),
		f("legendary", "Legendary actions", "Legendary actions, each a named entry."),
		f("mythic", "Mythic actions", "Mythic actions, each a named entry."),
		f("actionHeader", "Actions intro", "Text before the actions, replacing the default."),
		f("bonusHeader", "Bonus actions intro", "Text before the bonus actions, replacing the default."),
		f("reactionHeader", "Reactions intro", "Text before the reactions, replacing the default."),
		f("legendaryHeader", "Legendary actions intro", "Text before the legendary actions, replacing the default."),
		f("mythicHeader", "Mythic actions intro", "Text before the mythic actions, replacing the default."),
		f("legActions", "Legendary action uses", "Legendary actions per round, when not 3.", rng(0, 10)),
		f("legActionsLair", "Legendary action uses in lair", "Legendary actions per round in its lair (2024).", rng(0, 10)),
		f("spellcasting", "Spellcasting", "Spellcasting traits or actions."),
		f("legendaryGroup", "Lair and region", "The legendary group with its lair actions and regional effects."),
		f("variants", "Variants", "\"Variant: …\" boxes printed after the stat block."),
		f("npc", "NPC", "A named or generic NPC rather than a monster."),
		f("named", "Named", "A unique, named creature (\"Strahd\", not \"the goblin\")."),
		f("familiar", "Familiar", "Can be a familiar (find familiar)."),
		f("summonedBySpell", "Summoned by spell", "The spell that summons it.", as(RefString)),
		f("summonedBySpellLevel", "Summon spell level", "The lowest level of that spell.", rng(0, 9)),
		f("summonedByClass", "Summoned by class", "The class feature that summons it.", as(RefString)),
		f("templates", "Templates", "Monster templates the data applied, e.g. Drow|PHB.", as(RefString)),
		f("aliases", "Aliases", "Other names search finds it by."),
		f("env", "Environments", "Where it's found, for filters.", suggest("arctic", "coastal", "desert", "forest",
			"grassland", "hill", "mountain", "swamp", "underdark", "underwater", "urban", "planar")),
	)
	describe[body.CreatureType](
		f("type", "Type", "The creature type; empty when it chooses from several.", suggest(append(creatureTypes, "special")...)),
		f("choose", "Type choices", "Types it may be: celestial, fey, or fiend.", enum(creatureTypes...)),
		f("tags", "Type tags", "Type tags in parentheses: goblinoid, shapechanger."),
		f("swarmSize", "Swarm member size", "For a swarm, its members' size.", enum(sizes...)),
		f("note", "Type note", "Text after the type.", as(Markup)),
		f("sidekick", "Sidekick type", "A sidekick's role: expert, spellcaster, warrior.", suggest("expert", "spellcaster", "warrior")),
		f("sidekickTags", "Sidekick tags", "Tags of the sidekick type."),
		f("sidekickHidden", "Sidekick type hidden", "Don't print the sidekick type."),
	)
	describe[body.TypeTag](
		f("tag", "Tag", "e.g. goblinoid.", req),
		f("prefix", "Prefix", "A word before the tag, e.g. Hill (dwarf)."),
		f("prefixHidden", "Prefix hidden", "Use the prefix for filtering only."),
	)
	describe[body.Alignment](
		f("codes", "Alignment", "Codes: L(awful), N(eutral), C(haotic), G(ood), E(vil), U(naligned), A(ny), NX/NY (neutral on one axis).",
			enum("L=Lawful", "N=Neutral", "C=Chaotic", "G=Good", "E=Evil", "U=Unaligned", "A=Any", "NX=Neutral (law/chaos)", "NY=Neutral (good/evil)")),
		f("chance", "Chance", "Percent chance of this option.", rng(0, 100)),
		f("note", "Note", "Text after the alignment.", as(Markup)),
		f("special", "Special", "Free text instead of codes.", as(Markup)),
	)
	describe[body.ArmorClass](
		f("ac", "AC", "The Armor Class.", rng(0, 40)),
		f("from", "From", "What gives it: natural armor, {@item plate armor|phb}.", as(Markup)),
		f("cond", "Condition", "When it applies: \"with {@spell mage armor}\".", as(Markup)),
		f("braces", "In parentheses", "Print the condition in parentheses."),
		f("special", "Special", "Free text instead of a value.", as(Markup)),
	)
	describe[body.HitPoints](
		f("avg", "Average", "The average hit points."),
		f("formula", "Formula", "The hit dice: 2d6, 10d10 + 30.", as(Dice)),
		f("special", "Special", "Free text instead of an average and formula.", as(Markup)),
		f("temp", "Temporary", "The hit points are temporary."),
	)
	describe[body.Speed](
		f("mode", "Mode", "The movement mode.", req, enum("walk", "burrow", "climb", "fly", "swim", "choose")),
		f("n", "Feet", "The speed in feet."),
		f("cond", "Condition", "e.g. \"(hover)\", \"in bat form\".", as(Markup)),
		f("hover", "Hover", "It can hover."),
		f("alt", "Alternate", "Another form's speed, printed after the main ones."),
		f("choose", "Choices", "With mode choose: the modes the DM picks from.", enum("walk", "burrow", "climb", "fly", "swim")),
	)
	describe[body.Initiative](
		f("value", "Modifier", "An explicit initiative modifier."),
		f("proficiency", "Proficiency", "Times the proficiency bonus added: 1, or 2 for expertise.", rng(0, 2)),
		f("adv", "Advantage", "adv or dis on initiative rolls.", enum("adv=Advantage", "dis=Disadvantage")),
	)
	describe[body.AbilityScore](
		f("score", "Score", "The ability score.", rng(0, 30)),
		f("special", "Special", "Free text for a creature without a score.", as(Markup)),
	)
	describe[body.Bonus](
		f("name", "Name", "The ability (str…cha) or skill.", req),
		f("value", "Bonus", "The bonus as printed: +5.", req, as(Markup)),
	)
	describe[body.DamageMod](
		f("type", "Type", "A damage type, or a condition in condition immunities.", enum(append(append(damageTypes, conditions...), "disease")...)),
		f("special", "Special", "Free text instead of a type.", as(Markup)),
		f("pre", "Before", "Text before a nested list: \"bludgeoning, piercing, and slashing from\".", as(Markup)),
		f("note", "Note", "Text after a nested list: \"from nonmagical attacks\".", as(Markup)),
		f("cond", "Conditional", "The nested list applies only sometimes."),
		f("list", "List", "A nested list, with pre and note around it."),
	)
	describe[body.ChallengeRating](
		f("cr", "CR", "The challenge rating.", req, as(CR)),
		f("lair", "CR in lair", "The CR in its lair.", as(CR)),
		f("coven", "CR in coven", "The CR as part of a coven.", as(CR)),
		f("xp", "XP", "XP when it isn't the CR's."),
		f("xpLair", "XP in lair", "XP in its lair when it isn't the CR's."),
	)
	describe[body.Gear](
		f("item", "Item", "The item: dagger|xphb.", req, as(RefString)),
		f("qty", "Quantity", "How many, when more than one."),
		f("display", "Display name", "The name to print instead of the item's.", as(Markup)),
	)
	describe[body.LegendaryGroup](nameF(), sourceF(), pageF(),
		f("lair", "Lair actions", "What it can do in its lair."),
		f("regional", "Regional effects", "How its presence changes the region."),
		f("mythic", "Mythic encounter", "Its mythic encounter text."),
	)
	describe[entries.Spellcasting](
		f("name", "Name", "The trait or action's name: Spellcasting, Innate Spellcasting.", as(Markup)),
		f("header", "Header", "Text before the spell lists."),
		f("footer", "Footer", "Text after the spell lists."),
		f("ability", "Ability", "The spellcasting ability.", enum(abilities...)),
		f("displayAs", "Section", "Where a 2024 stat block prints it; empty for traits.", enum("action", "bonus", "reaction", "legendary")),
		f("hidden", "Hidden lists", "Spell lists not printed (5etools keys: will, ritual, …)."),
		f("will", "At will", "At-will spells, as {@spell} tags.", as(Markup)),
		f("ritual", "Rituals", "Ritual-only spells, as {@spell} tags.", as(Markup)),
		f("uses", "Limited uses", "Spells usable a number of times, e.g. 3/day each."),
		f("levels", "By level", "Spells by spell level, with slots."),
	)
	describe[entries.SpellUses](
		f("freq", "Frequency", "How the uses come back.", req, suggest("daily", "rest", "restLong", "recharge", "legendary", "charges", "weekly", "monthly", "yearly")),
		f("key", "Uses", "How many: \"1\", or \"1e\" for each.", req),
		f("spells", "Spells", "The spells, as {@spell} tags.", as(Markup)),
	)
	describe[entries.SpellLevel](
		f("level", "Level", "The spell level; 0 for cantrips.", rng(0, 9)),
		f("slots", "Slots", "Spell slots at that level."),
		f("lower", "Lowest level", "For \"1st–5th level\" groups, the lowest level.", rng(0, 9)),
		f("spells", "Spells", "The spells, as {@spell} tags.", as(Markup)),
	)
	describe[model.Ref](
		f("Kind", "Kind", "The entry's kind.", req),
		f("Name", "Name", "The entry's name (its ref name).", req),
		f("Source", "Source", "The entry's source.", req),
	)
}

func describeSpell() {
	describe[body.Spell](nameF(), sourceF(), pageF(),
		f("level", "Level", "The spell's level; 0 for a cantrip.", rng(0, 9)),
		f("school", "School", "The school of magic.", req, enum("A=Abjuration", "C=Conjuration", "D=Divination", "E=Enchantment",
			"I=Illusion", "N=Necromancy", "T=Transmutation", "V=Evocation")),
		f("ritual", "Ritual", "It can be cast as a ritual."),
		f("time", "Casting time", "One or more casting times.", req),
		f("range", "Range", "Its range or area."),
		f("components", "Components", "Verbal, somatic and material components."),
		f("duration", "Duration", "One or more durations.", req),
		entriesF("The spell's description."),
		f("higherLevel", "At higher levels", "What casting it with a higher slot does (or cantrip upgrades)."),
		f("scalingDice", "Scaling dice", "A cantrip's damage by character level."),
		f("damageInflict", "Damage types", "Damage types it deals, for filters.", enum(damageTypes...)),
		f("conditionInflict", "Conditions", "Conditions it inflicts, for filters.", enum(conditions...)),
		f("savingThrow", "Saving throws", "Saving throws it calls for, for filters.", enum(abilityFull...)),
		f("spellAttack", "Spell attack", "M for a melee spell attack, R for ranged.", enum("M=Melee", "R=Ranged")),
		f("abilityCheck", "Ability checks", "Ability checks it calls for, for filters.", enum(abilityFull...)),
		f("classes", "Classes", "Classes with the spell on their list."),
		f("subclasses", "Subclasses", "Subclasses that always have it prepared or on their list."),
		f("aliases", "Aliases", "Other names search finds it by."),
	)
	describe[body.CastTime](
		f("number", "Number", "How many units: 1 action, 10 minutes."),
		f("unit", "Unit", "The time unit.", req, enum("action", "bonus=Bonus action", "reaction", "minute", "hour", "round")),
		f("condition", "Trigger", "For a reaction, when you take it.", as(Markup)),
		f("note", "Note", "A note after the time.", as(Markup)),
	)
	describe[body.SpellRange](
		f("type", "Type", "point for a distance, an area shape centred on the caster, or special.", req,
			enum("point", "line", "cone", "cube", "radius", "sphere", "hemisphere", "cylinder", "emanation", "special")),
		f("distance", "Distance", "The distance's unit, or self, touch, sight, unlimited.", enum("feet", "miles", "self", "touch", "sight", "unlimited")),
		f("amount", "Amount", "The distance in that unit."),
	)
	describe[body.Components](
		f("v", "Verbal", "A verbal component."),
		f("s", "Somatic", "A somatic component."),
		f("r", "Royalty", "A royalty component (Acquisitions Incorporated)."),
		f("m", "Material", "The material component's description.", as(Markup)),
		f("hasM", "Material (undescribed)", "A material component with no description."),
		f("mCost", "Material cost", "The material's cost in copper pieces."),
		f("mConsume", "Material consumed", "Whether the spell uses it up.", enum("true=Consumed", "optional=Optionally consumed")),
	)
	describe[body.SpellPeriod](
		f("type", "Type", "The kind of duration.", req, enum("instant", "timed", "permanent", "special")),
		f("amount", "Amount", "For timed: how many units."),
		f("unit", "Unit", "For timed: the unit.", enum("round", "minute", "hour", "day", "week", "month", "year")),
		f("upTo", "Up to", "\"Up to\" the amount."),
		f("concentration", "Concentration", "Requires concentration."),
		f("ends", "Ends", "For permanent: what ends it.", enum("dispel", "trigger")),
	)
	describe[body.ScalingDice](
		f("label", "Label", "What the dice are for, e.g. \"damage\".", req),
		f("steps", "Steps", "The dice at each character level.", req),
	)
	describe[body.DiceAtLevel](
		f("level", "Level", "The character level.", rng(1, 20)),
		f("dice", "Dice", "The dice from that level.", req, as(Dice)),
	)
	describe[body.SpellClass](
		f("name", "Class", "The class's name.", req),
		f("source", "Class source", "The class's source.", req),
		f("variant", "Optional list", "On an optional expanded list (e.g. Tasha's)."),
		f("definedIn", "Defined in", "The sources that add it to the list."),
	)
	describe[body.SpellSubclass](
		f("class", "Class", "The subclass's class.", req),
		f("classSource", "Class source", "The class's source.", req),
		f("name", "Subclass", "The subclass's full name: College of Lore.", req),
		f("shortName", "Short name", "The subclass's short name: Lore.", req),
		f("source", "Source", "The subclass's source.", req),
		f("subSubclasses", "Sub-subclasses", "Narrower options within it that have the spell."),
	)
}

func describeItem() {
	describe[body.Item](nameF(), sourceF(), pageF(),
		f("typeLine", "Type line", "The line under the name: \"Weapon (Longsword), Rare (Requires Attunement)\".", as(Markup), derived),
		f("subType", "Subtype", "e.g. \"Martial Weapon\".", as(Markup), derived),
		f("tier", "Tier", "\"Major Tier\" or \"Minor Tier\".", derived),
		f("value", "Value", "The value as printed: \"15 GP\".", derived),
		f("weight", "Weight", "The weight as printed: \"3 lb.\".", derived),
		f("damage", "Damage or AC", "\"{@damage 1d8} Slashing\", or armor's AC.", as(Markup), derived),
		f("properties", "Properties", "The property list as printed.", as(Markup), derived),
		f("mastery", "Mastery", "The weapon mastery property: {@itemMastery Sap|XPHB}.", as(Markup), derived),
		entriesF("The item's text, followed by the text of its type, properties and group."),
		f("additionalEntries", "More text", "Text printed after the main text."),
		f("lootTables", "Found on", "Treasure tables that list it.", as(Markup)),
		f("group", "Group members", "For an item group, its members as Name|Source.", as(RefString)),
		f("rarity", "Rarity", "The rarity, for filters.", enum("none", "common", "uncommon", "rare", "very rare",
			"legendary", "artifact", "varies", "unknown", "unknown (magic)")),
		f("attunement", "Attunement", "required, optional, or \"by a …\" text.", as(Markup), suggest("required", "optional")),
		f("types", "Types", "Lower-case type words, for filters: \"melee weapon\", \"wondrous item\"."),
		f("valueCp", "Value (cp)", "The value in copper pieces, for sorting."),
		f("weightLb", "Weight (lb.)", "The weight in pounds, for sorting."),
		f("damageType", "Damage type", "A weapon's damage type, for filters.", enum(damageTypes...)),
		f("sentient", "Sentient", "A sentient item."),
		f("cursed", "Cursed", "A cursed item."),
		f("aliases", "Aliases", "Other names search finds it by."),
		f("baseItem", "Base item", "For an item made in the app: the base item whose stats it copies, as Name|Source.", as(RefString)),
		f("variant", "Variant", "For an item made in the app: the generic variant whose rarity and text it copies, as Name|Source.", as(RefString)),
	)
	describe[body.ItemProperty](nameF(), sourceF(), pageF(),
		f("abbrev", "Abbreviation", "The code links use: V for Versatile.", req),
		entriesF("What the property does."),
	)
	describe[body.ItemMastery](nameF(), sourceF(), pageF(), entriesF("What the mastery does."))
}

func describeClass() {
	describe[body.Class](nameF(), sourceF(), pageF(),
		f("subclassTitle", "Subclass title", "What its subclasses are called: Martial Archetype."),
		f("sidebar", "Sidebar", "Named blocks: Hit Points, Proficiencies, Starting Equipment (2014) or Core Traits (2024), Multiclassing."),
		f("table", "Table columns", "The class table's own column groups; level, proficiency bonus and features come from Features."),
		f("features", "Features", "The features by level, in order."),
		f("options", "Option choices", "Optional features it chooses from as it levels."),
		f("hitDie", "Hit die", "The hit die's faces: 10 for d10.", rng(0, 20)),
		f("caster", "Caster progression", "How it gains spell slots.", suggest("full", "1/2", "1/3", "artificer", "pact")),
		f("primary", "Primary abilities", "Its primary abilities.", enum(abilities...)),
		f("sidekick", "Sidekick class", "A sidekick class (Tasha's)."),
		f("hero", "Hero class", "A hero class (Heroes' Feast and the like)."),
	)
	describe[body.OptionProgression](
		f("name", "Name", "e.g. Eldritch Invocations.", req),
		f("types", "Feature types", "Optional feature type codes: EI, MV:B.", req),
		f("known", "Known by level", "How many are known at each level, 1 to 20."),
		f("inTable", "In the table", "The class table already has a column for it."),
	)
	describe[body.ClassTableGroup](
		f("title", "Title", "The group's title: Spell Slots per Spell Level."),
		f("colLabels", "Columns", "The column labels.", req, as(Markup)),
		f("rows", "Rows", "One row per level, 1 to 20; a cell per column.", req),
	)
	describe[body.FeatureRef](
		f("name", "Name", "The feature's name.", req),
		f("level", "Level", "The class level it's gained at.", rng(1, 20)),
		f("ref", "Feature", "The class or subclass feature entry."),
		f("gainSubclass", "Subclass feature", "A level where the subclass grants a feature."),
	)
	describe[body.ClassFeature](nameF(), sourceF(), pageF(),
		f("className", "Class", "The class's name.", req),
		f("classSource", "Class source", "The class's source.", req),
		f("level", "Level", "The class level it's gained at.", rng(1, 20)),
		entriesF("What the feature does."),
	)
	describe[body.Subclass](nameF(),
		f("shortName", "Short name", "The name links use: Champion for Champion (Fighter).", req),
		sourceF(), pageF(),
		f("className", "Class", "The class's name.", req),
		f("classSource", "Class source", "The class's source.", req),
		f("table", "Extra columns", "Class table columns it adds (third casters' spell slots)."),
		f("features", "Features", "Its features by level, in order."),
		f("additionalSpells", "Extra spells", "Spells it grants, by level."),
		f("options", "Option choices", "Optional features it chooses from as it levels."),
		f("caster", "Caster progression", "For a subclass that casts (third casters).", suggest("full", "1/2", "1/3", "artificer", "pact")),
	)
	describe[body.SpellGrant](
		f("kind", "Kind", "How the spells are granted.", req, enum("prepared=Always prepared", "known", "expanded=Added to the class list", "innate")),
		f("level", "Level", "The class level (\"3\"), or a character level with a c suffix (\"3c\").", req),
		f("spells", "Spells", "The spells, as {@spell} tags.", req, as(Markup)),
	)
	describe[body.SubclassFeature]( // and ClassFeature's fields, embedded
		f("subclassShortName", "Subclass", "The subclass's short name.", req),
		f("subclassSource", "Subclass source", "The subclass's source.", req),
	)
}

func describeOther() {
	describe[body.Feat](nameF(), sourceF(), pageF(),
		f("header", "Header", "The category and prerequisite line: \"General Feat (Prerequisites: Level 4+)\".", as(Markup)),
		f("repeatable", "Repeatable", "\"{@b Repeatable:} Yes\" or a note (2014 feats).", as(Markup)),
		entriesF("What the feat gives, including ability score increases."),
		f("category", "Category", "The category code.", suggest("G=General", "O=Origin", "FS=Fighting Style", "EB=Epic Boon",
			"D=Dragonmark", "DG=Dark Gift", "FS:P=Fighting Style Replacement (Paladin)", "FS:R=Fighting Style Replacement (Ranger)")),
		f("prereqSummary", "Prerequisite summary", "A short prerequisite for the list: \"Level 4+\"; empty for none."),
		f("prereqLevels", "Prerequisite levels", "Character levels the prerequisite names."),
		f("requires", "Prerequisite kinds", "What the prerequisite asks for, for filters.", enum("level", "ability", "feat",
			"background", "proficiency", "campaign", "feature", "species", "spellcasting", "category", "other")),
		f("abilities", "Ability increases", "Abilities it can increase.", enum(abilities...)),
		f("repeats", "Repeatable", "It can be taken more than once."),
	)
	describe[body.Condition](nameF(), sourceF(), pageF(),
		f("type", "Type", "A disease's type: Magical Contagion.", as(Markup)),
		entriesF("What it does."),
	)
	describe[body.Rule](nameF(), sourceF(), pageF(),
		f("subtitle", "Subtitle", "The italic line under the name: Optional Rule, Bonus Action, Ability: Dexterity.", as(Markup)),
		entriesF("The rule's text."),
		f("seeAlso", "See also", "Related actions, as {@action} tags.", as(Markup)),
		f("ruleType", "Rule type", "A variant rule's type code.", enum("C=Core", "O=Optional", "P=Prerelease",
			"V=Variant", "VO=Variant Optional", "VV=Variant Variant", "U=Unknown")),
		f("timeUnits", "Time", "An action's time units, for filters: action, bonus, reaction, ….", suggest("action", "bonus", "reaction", "free")),
		f("fromVariant", "From a variant rule", "An action that comes from a variant rule."),
		f("ability", "Ability", "A skill's ability.", enum(abilities...)),
	)
	describe[body.OptionalFeature](nameF(), sourceF(), pageF(),
		f("prerequisite", "Prerequisite", "The prerequisite line: \"Prerequisite: Level 5+ Warlock\".", as(Markup)),
		f("cost", "Cost", "The cost line: \"{@i Cost: 1 Superiority Die}\".", as(Markup)),
		entriesF("What it does."),
		f("type", "Type", "The type note: Eldritch Invocation.", as(Markup), derived),
		f("aliases", "Aliases", "Other names search finds it by."),
		f("featureTypes", "Feature types", "Type codes: EI (Eldritch Invocation), MV:B (Battle Master maneuver), ….", req),
		f("level", "Prerequisite level", "The level its prerequisite needs; 0 for none.", rng(0, 20)),
		f("prereqClasses", "Prerequisite classes", "Classes its prerequisite names, in lower case."),
		f("consumes", "Consumes", "The resource it uses: Superiority Die, Sorcery Point."),
		f("prereqSummary", "Prerequisite summary", "A short prerequisite for the list; empty for none."),
	)
	describe[body.Species](nameF(), sourceF(), pageF(),
		f("attributes", "Attributes", "The list above the traits: Ability Scores, Creature Type, Size, Speed."),
		f("darkvision", "Darkvision", "Darkvision range in feet; 0 for none."),
		f("resist", "Resistances", "Damage types it resists, for filters.", enum(damageTypes...)),
		entriesF("The traits."),
		f("heightWeight", "Height and weight", "The random height and weight text and table."),
		f("aliases", "Aliases", "Other names search finds it by."),
		f("sizes", "Sizes", "Its size, or sizes to choose from.", enum(append(slices.Clone(sizes), "V=Varies")...)),
		f("walk", "Speed", "Walking speed in feet."),
		f("speedModes", "Other speeds", "Other movement modes it has.", enum("burrow", "climb", "fly", "swim")),
		f("resistChoices", "Resistance choices", "Damage types it may choose to resist (e.g. by ancestry).", enum(damageTypes...)),
		f("abilities", "Ability increases", "Abilities it increases (2014 species).", enum(abilities...)),
		f("creatureTypes", "Creature types", "Its creature type or types; empty means humanoid.", suggest(creatureTypes...)),
		f("lineage", "Lineage", "A lineage (custom origin) rather than a species."),
		f("base", "Base race", "A race with subraces, listed with them."),
		f("subrace", "Subrace", "A subrace merged with its race."),
	)
	describe[body.Background](nameF(), sourceF(), pageF(),
		f("prerequisite", "Prerequisite", "The prerequisite line: \"Prerequisite: Planescape Campaign\".", as(Markup)),
		entriesF("The summary list (ability scores, feat, skills, tools, equipment), then the text."),
		f("aliases", "Aliases", "Other names search finds it by."),
		f("skills", "Skills", "Skill proficiencies it grants, for filters."),
		f("tools", "Tools", "Tool proficiencies it grants, for filters."),
		f("feats", "Feats", "Feats it grants, for filters."),
		f("abilities", "Ability scores", "Abilities it can increase.", enum(abilities...)),
	)
	describe[body.Reference](nameF(),
		f("group", "Group", "The DM screen group: Combat, …"),
		f("order", "Order", "Its position on the screen, from 1."),
		f("parts", "Parts", "The book sections, tables or glossary entries it gathers.", req),
	)
	describe[body.ReferencePart](sourceF(), pageF(),
		f("path", "Headings", "The headings above it in the book, outermost first."),
		f("entries", "Text", "The section's text.", req),
	)
	describe[body.MonsterTemplate](nameF(), sourceF(), pageF(),
		f("entries", "Text", "How to apply the template.", req),
		f("examples", "Examples", "The book's sample creatures made with it."),
		f("related", "Related", "Later stand-alone stat blocks of the same creature."),
	)
	describe[body.Encounter](nameF(), sourceF(), pageF(),
		f("location", "Location", "Where it happens, to group encounters: \"Chapter 2 / Goblin Caves\"."),
		f("rules", "Rules", "The ruleset for XP and difficulty; blank follows the pack's edition.", enum("2014", "2024")),
		f("level", "Built for level", "The characters' level, 1–20, for the difficulty; 0 leaves it out.", rng(0, 20)),
		f("characters", "Characters", "How many characters it's built for; 0 means 4.", rng(0, 20)),
		f("difficulty", "Difficulty", "Blank is calculated. Choose one to use yours instead: low to above high (2024), trivial to deadly (2014).",
			enum("low", "moderate", "high", "above high", "trivial", "easy", "medium", "hard", "deadly")),
		f("creatures", "Creatures", "The creatures in it, and how many of each."),
		f("setup", "Setup", "What the characters find: the scene, the terrain, what the creatures are doing."),
		f("tactics", "Tactics", "How the creatures fight, and when they run."),
		f("treasure", "Treasure", "What there is to find."),
	)
	describe[body.EncounterCreature](
		f("monster", "Monster", "The stat block it uses.", req),
		f("count", "How many", "A number, or dice: \"3\", \"3d6\". Blank is 1.", as(Dice)),
		f("note", "Note", "Anything about these ones, e.g. \"on the ledge\".", as(Markup)),
	)
	describe[body.EncounterTable](nameF(), sourceF(), pageF(),
		f("env", "Environments", "Where it's for, as on monsters.", suggest("arctic", "coastal", "desert", "forest", "grassland", "hill",
			"mountain", "swamp", "underdark", "underwater", "urban")),
		f("levelMin", "From level", "The lowest character level it's for; 0 if it doesn't say.", rng(0, 20)),
		f("levelMax", "To level", "The highest character level it's for.", rng(0, 20)),
		f("dice", "Dice", "What to roll: \"d100\", \"d12 + d8\".", req, as(Dice)),
		f("rows", "Rows", "The results, by roll."),
		f("footnotes", "Footnotes", "Notes under the table.", as(Markup)),
		f("unlinked", "Ordinary words", "Monsters' names the rows use as ordinary words, in lower case, so the editor doesn't link them."),
	)
	describe[body.EncounterRow](
		f("min", "From", "The lowest roll for this result.", rng(1, 1000)),
		f("max", "To", "The highest roll; the same as From for one number. 00 is 100.", rng(1, 1000)),
		f("text", "Result", "What happens. Monsters it links to with {@creature} are its creatures.", req, as(Markup)),
		f("attitude", "Attitude", "The creatures' starting attitude, if the table gives one.", as(Markup)),
	)
	describe[body.LootTable](nameF(), sourceF(), pageF(),
		f("group", "Group", "What kind of treasure, to sort the list.", enum(body.LootGroups...)),
		f("crMin", "From challenge", "The lowest challenge rating it's for (hoards, individual treasure).", rng(0, 30)),
		f("crMax", "To challenge", "The highest challenge rating it's for; 0 if it doesn't say, 30 for \"and up\".", rng(0, 30)),
		f("levelMin", "From level", "The lowest character level it's for; 0 if it doesn't say.", rng(0, 20)),
		f("levelMax", "To level", "The highest character level it's for.", rng(0, 20)),
		f("always", "Every time", "What comes with every roll, a line each: a hoard's coins, \"6d6 × 100 cp, 3d6 × 100 sp\".", as(Markup)),
		f("dice", "Dice", "What to roll: \"d100\", \"d12\".", as(Dice)),
		f("rows", "Rows", "The results, by roll."),
		f("footnotes", "Footnotes", "Notes under the table.", as(Markup)),
		f("unlinked", "Ordinary words", "Items' names the table uses as ordinary words, in lower case, so the editor doesn't link them."),
	)
	describe[body.LootRow](
		f("min", "From", "The lowest roll for this result.", rng(1, 1000)),
		f("max", "To", "The highest roll; the same as From for one number. 00 is 100.", rng(1, 1000)),
		f("text", "Result", "What's found. Items it links to with {@item} are its items; {@lootTable} links say what to roll next.", req, as(Markup)),
	)
	describe[body.Lore](
		f("entries", "Text", "Ecology, history and culture text."),
		f("images", "Pictures", "How many pictures the source has, which aren't kept."),
	)
}

// scriptF describes the Lua that can stand in for them.
func scriptF() Desc {
	return f("script", "Script", "Lua that says what it does to a character sheet and in play. With one, the effects don't count.")
}

// effectsF describes the effects of the entries a character can have.
func effectsF() Desc {
	return f("effects", "Effects", "What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none.")
}

func describeEffects() {
	codes := suggest(abilities...)
	amount := "A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level."
	roll := "Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level."
	describe[effect.Effect](
		f("part", "Part", "The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself."),
		f("from", "From level", "The level it starts at, if later than the entry's own.", rng(0, 20)),
		f("when", "When", "All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage.", suggest(effect.Conditions...)),
		f("grant", "Gives", "Proficiencies and the like, given outright."),
		f("choose", "Lets you choose", "Something the player picks in the character builder."),
		f("attack", "Changes attacks", "What it does to attacks with some weapons."),
		f("bonus", "Adds to numbers", "An amount added to numbers of the sheet."),
		f("ability", "Raises abilities", "An increase of ability scores."),
		f("armorClass", "Armor Class unarmored", "The Armor Class without armor: 10 + dex + con. The best one counts."),
		f("use", "Limited uses", "Something with a number of uses, tracked on the sheet."),
		f("spend", "Spends uses", "Something that takes some of another entry's limited uses: a feature that costs ki."),
		f("dice", "Dice", "What a feature rolls, shown on the sheet."),
		f("advantage", "Gives advantage", "Advantage, or disadvantage, on d20 rolls."),
		f("regain", "Gives back", "Slots or uses it gives back, and what that takes."),
		f("note", "Note", "Something the sheet can't work out, for the player to see to."),
	)
	describe[effect.Grant](
		f("armor", "Armor", "Armor training.", suggest("Light armor", "Medium armor", "Heavy armor", "Shields")),
		f("weapons", "Weapons", "Weapon proficiencies: kinds, or weapons by name.", suggest("Simple weapons", "Martial weapons")),
		f("tools", "Tools", "Tool proficiencies: Thieves' Tools."),
		f("languages", "Languages", "Languages."),
		f("skills", "Skills", "Skill proficiencies.", enum(effect.Skills...)),
		f("expertise", "Expertise", "Skills with expertise.", enum(effect.Skills...)),
		f("saves", "Saving throws", "Saving throw proficiencies.", enum(abilities...)),
		f("resist", "Resistances", "Damage resistances.", suggest(damageTypes...)),
		f("senses", "Senses", "Senses with their range: darkvision 60 ft."),
		f("speeds", "Speeds", "Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be."),
		f("spells", "Spells", "Spells it always has ready, as Name|Source.", as(RefString)),
	)
	describe[effect.Choose](
		f("what", "What", "What the player chooses.", req, enum(effect.Kinds...)),
		f("count", "How many", "1 if empty. "+amount),
		f("from", "From", "The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha."),
		f("add", "Increase", "For abilities: by how much; 1 if 0.", rng(0, 10)),
		f("max", "Up to", "For abilities: the highest score it can reach; 20 if 0.", rng(0, 30)),
		f("change", "Changed on", "The rest after which another can be chosen, in the tracker; empty for a choice made for good.", enum(effect.ResetShort, effect.ResetLong)),
	)
	describe[effect.Attack](
		f("weapons", "Weapons", "What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon."),
		f("pick", "One weapon", "It's for one such weapon, which the player picks."),
		f("use", "Ability", "An ability to attack with instead, if it's better.", codes),
		f("proficient", "Proficient", "It gives proficiency with them."),
		f("hit", "To hit", "Added to attack rolls. "+amount),
		f("damage", "Damage", "Added to damage. "+amount),
		f("with", "Only with", "Only for attacks made with this ability.", codes),
		f("dice", "Extra dice", "Extra damage dice. "+roll),
	)
	describe[effect.Bonus](
		f("to", "To", "The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency.", req, enum(append(append([]string{}, effect.Bonuses...), effect.Skills...)...)),
		f("add", "Amount", amount, req),
	)
	describe[effect.Ability](
		f("of", "Abilities", "The abilities.", req, enum(abilities...)),
		f("add", "Increase", "By how much.", rng(-10, 10)),
		f("set", "Set to", "The score they become, if they're lower.", rng(0, 30)),
		f("max", "Up to", "The highest score it can reach; 20 if 0.", rng(0, 30)),
	)
	describe[effect.Spend](
		f("name", "Name", "What it's called on the sheet. The same name as in active NAME: switching it on spends them.", req),
		f("from", "Spends", "The limited use it takes from, by name; or spell slot, pact slot or hit die.", req),
		f("cost", "Cost", "How many it takes, 1 if empty; for a spell slot, the lowest level. "+amount),
	)
	describe[effect.Advantage](
		f("on", "On", "The rolls: checks is every ability check, str checks those with Strength, or a skill.", req, enum(append(append([]string{}, effect.Rolls...), effect.Skills...)...)),
		f("only", "Only", "What limits it, in words after the roll: against being charmed. Empty if it's always on."),
		f("disadvantage", "Disadvantage", "It's disadvantage instead."),
	)
	describe[effect.Regain](
		f("name", "Name", "What it's called. A use of the same name is spent with it.", req),
		f("what", "What", "What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use.", req),
		f("amount", "Amount", "How many; empty for all. slot level is the level of the slot it's for."),
		f("upto", "Up to", "The amount is how many there are afterwards."),
		f("level", "Highest level", "The highest spell slot it gives."),
		f("new", "Extra", "The slot is one more than usual, until a long rest."),
		f("for", "For", "What it takes: spell slot, pact slot, or the name of a limited use."),
		f("cost", "Cost", "How many it takes, 1 if empty; for a spell slot, the lowest level."),
		f("costs", "Costs by level", "What a slot of level 1, 2 and so on costs."),
		f("when", "When", "short rest if it happens by itself then; initiative to say so in the tracker.", enum(effect.ResetShort, effect.Initiative)),
	)
	describe[effect.Dice](
		f("name", "Name", "What it's called on the sheet.", req),
		f("roll", "Roll", roll, req),
	)
	describe[effect.Use](
		f("name", "Name", "What it's called on the sheet.", req),
		f("max", "Uses", amount, req),
		f("reset", "Comes back", "When its uses come back.", req, enum(effect.Resets...)),
		f("back", "At dawn", "For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all."),
	)
}
