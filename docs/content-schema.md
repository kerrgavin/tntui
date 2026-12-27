# Content schema

Packs are the app's own format, and the 5etools data is one way to fill them. This document
is the contract for what a pack **holds**:
- the manifest;
- each entry's index row;
- each kind's body;
- lore;
- the entries tree that card text is made of;
- the `{@tag}` markup inside that text.

It covers what the content means. [`pack-format.md`](pack-format.md) covers how the file is laid out:
sections, encoding and compression.

Implementation: `internal/schema`. Current content schema version: **3** (`schema.Version`).

The sections marked _generated_ are written from the code by
`go test ./internal/schema -update`, and a test fails when they're out of date.

## Versions

A pack's manifest records the content schema it was written with, in `schemaVersion`. The oldest packs
have none, and count as version 1.

**Reading:**
- **A pack newer than the app** is skipped. `tntui` says so at startup ("built by a newer tntui"), and
  `tntui-pack ls` notes it under the table.
- **A pack older than the app** is upgraded as it's read. Each body and lore entry runs through the
  migrations after its version (`schema.Migrate`), so the rest of the app only ever sees the current
  schema. Packs at the current version are decoded directly, without that step.

**Changing the schema:**

| Change | Old packs, new app | New packs, old app | What it needs |
|---|---|---|---|
| Add an optional field | read fine (field empty) | field ignored | Document it. No version bump. |
| Remove or rename a field, change its type or meaning | misread | misread | Bump the version, add a migration, document it. |
| Add a kind or an entries node type | — | can't read it | Bump the version (no migration), document it. |
| Add a markup tag | — | shown as its first argument | Document it. No version bump. |

`internal/schema/testdata/shape.golden` pins every field of every body, of lore, of the entries nodes
and of the manifest. When it changes, `TestShapeGolden` names the change and what it needs.

**Version 2** added two kinds, `encounter` and `encountertable`, with their link tags. Nothing
else changed, so version 1 packs are read as they are.

**Version 3** added the `loottable` kind and its `{@lootTable}` link tag. Nothing else changed,
so older packs are read as they are.

**Optional fields added to version 1:**
- `body.Item` `baseItem` and `variant`: what an item made in the app was built from, as
  `Name|Source`. The editor copies the base item's stats and the variant's rarity and text into the
  item's own fields, so nothing else reads them.
- `tags` on every entry kind's body: the user's own labels, free text such as `curse` or
  `setting:eberron-lite`. The index holds them in a `tags` facet (`tag` is a monster's type tags),
  lower case, which `#curse` filters on.

## Manifest

The manifest is a JSON object, described in [`pack-format.md`](pack-format.md#manifest-section-1).
Its fields are listed with the bodies below. `schemaVersion` is the content schema version.

## Kinds

Every entry has a kind, which fixes its body type. A link tag names a kind. A link without a source
means the kind's default source, e.g. `{@spell fireball}` is fireball|PHB.

<!-- generated:kinds -->
| Kind | Body | Link tag | Default link source |
|---|---|---|---|
| `monster` | `body.Monster` | `{@creature}` | MM |
| `legendarygroup` | `body.LegendaryGroup` | `{@legroup}` | MM |
| `spell` | `body.Spell` | `{@spell}` | PHB |
| `item` | `body.Item` | `{@item}` | DMG |
| `baseitem` | `body.Item` | `{@item}` | DMG |
| `magicvariant` | `body.Item` | `{@item}` | DMG |
| `feat` | `body.Feat` | `{@feat}` | PHB |
| `condition` | `body.Condition` | `{@condition}` | PHB |
| `disease` | `body.Condition` | `{@disease}` | DMG |
| `status` | `body.Condition` | `{@status}` | PHB |
| `variantrule` | `body.Rule` | `{@variantrule}` | DMG |
| `action` | `body.Rule` | `{@action}` | PHB |
| `sense` | `body.Rule` | `{@sense}` | PHB |
| `skill` | `body.Rule` | `{@skill}` | PHB |
| `class` | `body.Class` | `{@class}` | PHB |
| `subclass` | `body.Subclass` | `{@subclass}` | PHB |
| `classfeature` | `body.ClassFeature` | `{@classFeature}` | PHB |
| `subclassfeature` | `body.SubclassFeature` | `{@subclassFeature}` | PHB |
| `itemproperty` | `body.ItemProperty` | `{@itemProperty}` | PHB |
| `itemmastery` | `body.ItemMastery` | `{@itemMastery}` | XPHB |
| `optionalfeature` | `body.OptionalFeature` | `{@optfeature}` | PHB |
| `species` | `body.Species` | `{@race}` | PHB |
| `background` | `body.Background` | `{@background}` | PHB |
| `reference` | `body.Reference` | — | XDMG |
| `monstertemplate` | `body.MonsterTemplate` | — | MM |
| `encounter` | `body.Encounter` | `{@encounter}` | DMG |
| `encountertable` | `body.EncounterTable` | `{@encounterTable}` | DMG |
| `loottable` | `body.LootTable` | `{@lootTable}` | DMG |
<!-- end generated:kinds -->

## Index rows

Each entry has an index row, loaded at startup for lists, search and links. Its binary layout is in
[`pack-format.md`](pack-format.md#index-section-2). What the fields mean:

| Field | Meaning |
|---|---|
| `kind`, `name`, `source` | What the entry is, its display name, and its own source (a sub-source in an anthology pack). |
| `refName` | The name links and refs use, when it isn't `name`: composite names for class features, subclass features and subclasses (`model.ClassFeatureRef`); the book's name for SRD entries the SRD renames; an entry's first name, once it's renamed in the app. A plain (non-composite) `refName` makes the display name resolve too, like an alias, so links by either name work. |
| `aliases` | Other names search finds the entry by. |
| `page` | The page in the source, 0 if unknown. |
| `edition` | `classic` (2014), `one` (2024) or unknown. |
| `sameAs` | Other versions of the same entry. The catalog unites them into a version group. |
| `parents` | Entries this one attaches to: a subclass's class, a feature's class or subclass, a variant's parent. |
| `updatedAs` | Newer printings under another name, shown as links, not versions. |
| `facets` | Small `key → [values]` fields for filters and list columns. |

**Facets by kind.** `schema.Index` computes a row's page, aliases and facets from its body, so
an entry made in the app gets the same columns and filters as one built from 5etools. Search parses
numeric facets (CR, level) when it filters. Kinds whose body has `tags` (all but class and subclass
features and references) also get a `tags` facet from them, lower case, which `#curse` in a
filter matches.

<!-- generated:facets -->
| Kind | Facet | Values |
|---|---|---|
| `monster` | `cr` | The challenge rating: `1/4`, `5`. |
| `monster` | `size` | Size codes: `M`, `L`. |
| `monster` | `type` | The creature type, or the types it chooses from. |
| `monster` | `tag` | Type tags in lower case: `goblinoid`. |
| `monster` | `align` | Alignment codes: `L`, `N`, `E`, … |
| `monster` | `env` | Environments. |
| `monster` | `flag` | `npc`, `named`, `sidekick`, `legendary`, `mythic`, `spellcaster`, `swarm`, `summon`, `variant` (it has a parent). |
| `spell` | `level` | The spell level; `0` for cantrips. |
| `spell` | `school` | The school's name in lower case. |
| `spell` | `time` | Casting time units: `action`, `bonus`, `reaction`, `minute`, … |
| `spell` | `range` | `ranged`, `touch`, `sight`, …, or `self` and the area shape (`cone`). |
| `spell` | `comp` | Components: `v`, `s`, `m`, `r`, plus `costly` and `consumed`. |
| `spell` | `class` | Classes with it on their list (not optional lists), in lower case. |
| `spell` | `subclass` | Subclasses' short names, in lower case. |
| `spell` | `damage` | Damage types it deals. |
| `spell` | `save` | Saving throws it calls for. |
| `spell` | `condition` | Conditions it inflicts. |
| `spell` | `flag` | `ritual`, `concentration`, `scaling`, `attack`. |
| `item` | `rarity` | The rarity; `none` for mundane items. |
| `item` | `type` | Lower-case type words (`martial weapon`, `wondrous item`), plus `weapon` or `armor` for any kind of either. |
| `item` | `attune` | `no`, `required`, `optional`, or `required` and `by` for "requires attunement by …". |
| `item` | `magic` | `magic` or `mundane`. |
| `item` | `value` | The value in gold pieces. |
| `item` | `weight` | The weight in pounds. |
| `item` | `flag` | `attune`, `magic`, `group`, `variant` (a generic variant), `sentient`, `cursed`. |
| `item` | `damage` | A weapon's damage type. |
| `baseitem` | `rarity` | The rarity; `none` for mundane items. |
| `baseitem` | `type` | Lower-case type words (`martial weapon`, `wondrous item`), plus `weapon` or `armor` for any kind of either. |
| `baseitem` | `attune` | `no`, `required`, `optional`, or `required` and `by` for "requires attunement by …". |
| `baseitem` | `magic` | `magic` or `mundane`. |
| `baseitem` | `value` | The value in gold pieces. |
| `baseitem` | `weight` | The weight in pounds. |
| `baseitem` | `flag` | `attune`, `magic`, `group`, `variant` (a generic variant), `sentient`, `cursed`. |
| `baseitem` | `damage` | A weapon's damage type. |
| `magicvariant` | `rarity` | The rarity; `none` for mundane items. |
| `magicvariant` | `type` | Lower-case type words (`martial weapon`, `wondrous item`), plus `weapon` or `armor` for any kind of either. |
| `magicvariant` | `attune` | `no`, `required`, `optional`, or `required` and `by` for "requires attunement by …". |
| `magicvariant` | `magic` | `magic` or `mundane`. |
| `magicvariant` | `value` | The value in gold pieces. |
| `magicvariant` | `weight` | The weight in pounds. |
| `magicvariant` | `flag` | `attune`, `magic`, `group`, `variant` (a generic variant), `sentient`, `cursed`. |
| `magicvariant` | `damage` | A weapon's damage type. |
| `feat` | `category` | The category's name in lower case; `other` if none. |
| `feat` | `prereq` | The short prerequisite; `none` if none. |
| `feat` | `level` | Levels the prerequisite names. |
| `feat` | `requires` | What the prerequisite asks for: `level`, `ability`, `spellcasting`, …; `none`. |
| `feat` | `ability` | Abilities it can increase. |
| `feat` | `flag` | `repeatable`. |
| `condition` | `type` | A disease's type, in lower case. |
| `disease` | `type` | A disease's type, in lower case. |
| `status` | `type` | A disease's type, in lower case. |
| `variantrule` | `ruletype` | The rule type in lower case: `optional`, `variant`, … |
| `action` | `time` | Time units: `action`, `bonus`, `reaction`, … |
| `action` | `flag` | `variant` (from a variant rule). |
| `skill` | `ability` | The skill's ability code. |
| `class` | `hd` | The hit die: `d10`. |
| `class` | `caster` | The caster progression: `full`, `1/2`, … |
| `class` | `primary` | Primary ability codes. |
| `class` | `flag` | `sidekick`, `hero`. |
| `subclass` | `class` | The class, in lower case. |
| `subclass` | `caster` | The caster progression, for subclasses that cast. |
| `classfeature` | `class` | The class, in lower case. |
| `classfeature` | `level` | The level it's gained at. |
| `subclassfeature` | `class` | The class, in lower case. |
| `subclassfeature` | `level` | The level it's gained at. |
| `subclassfeature` | `subclass` | The subclass's short name, in lower case. |
| `optionalfeature` | `type` | Short type names: `invocation`, `maneuver`, `fighting style`, … |
| `optionalfeature` | `ftype` | Type codes in lower case: `ei`, `mv:b`. |
| `optionalfeature` | `class` | Classes it belongs to (by type, or by its prerequisite). |
| `optionalfeature` | `level` | The prerequisite level; `1` if none. |
| `optionalfeature` | `consumes` | The resource it uses, in lower case. |
| `optionalfeature` | `prereq` | The short prerequisite. |
| `optionalfeature` | `typename` | The type note as printed. |
| `species` | `size` | Sizes in lower case: `medium`. |
| `species` | `speed` | Walking speed in feet. |
| `species` | `darkvision` | Darkvision range in feet. |
| `species` | `ability` | Abilities it increases (2014). |
| `species` | `resist` | Damage types it resists or may choose to. |
| `species` | `type` | Creature types; `humanoid` by default. |
| `species` | `flag` | `burrow`, `climb`, `fly`, `swim`, `darkvision`, `lineage`, `base` (has subraces), `subrace`. |
| `background` | `skill` | Skill proficiencies. |
| `background` | `tool` | Tool proficiencies. |
| `background` | `feat` | Feats it grants. |
| `background` | `ability` | Abilities it can increase. |
| `reference` | `group` | The DM screen group, in lower case. |
| `reference` | `order` | Its position on the screen, two digits: `01`. |
| `monstertemplate` | `type` | `template`. |
| `encounter` | `location` | Where it happens, in lower case. |
| `encounter` | `rules` | `2014` or `2024`, when it isn't the entry's edition. |
| `encounter` | `level` | The character level it's built for. |
| `encounter` | `difficulty` | The difficulty chosen for it; none if it's calculated. |
| `encounter` | `creature` | Its creatures' names, in lower case. |
| `encountertable` | `env` | Environments, as monsters'. |
| `encountertable` | `level` | Every character level it's for. |
| `encountertable` | `creature` | The monsters its rows link to, in lower case. |
| `loottable` | `group` | `hoard`, `individual`, `magic items`, `gems`, `art objects`, `trinkets` or `other`. |
| `loottable` | `cr` | Every challenge rating it's for, as monsters' (`1/4`, `7`); up to 30 for "17+". |
| `loottable` | `level` | Every character level it's for. |
| `loottable` | `item` | The items its rows link to, in lower case. |
<!-- end generated:facets -->

## Bodies

A body is a JSON object, one per entry, decoded when its card is opened. Empty fields are left out,
except numbers that are always written (a spell's `level`).

The field descriptions come from `internal/schema/descs.go`, which also drives validation and the
editor's forms. In the tables:
- **Type:**
  - `entries` is an entries tree (below);
  - `markup` is a line of text that may hold `{@tags}`;
  - `dice` is an expression like `2d6 + 3`, and `CR` a challenge rating. It may hold 5etools'
    placeholders (`1d8 + {{spellcasting_mod}}`) and be halved (`floor((10d10 + 30) ÷ 2)`);
  - `ref (Name|Source)` names an entry as text;
  - a type like `string (Edition)` is a named value written as text;
  - `?` marks a value that may be absent (null).
- **Required:** a required field must be a non-empty string or list, or a present object.
- **Codes:** "One of" lists every allowed code; "Usually" lists common values, and others are allowed.
- **Derived** fields are display text the builder writes from other 5etools data (an item's type line).
  An editor has to fill them in or let you type them.

**Validation** (`schema.Validate`) checks a body against these descriptions:
- required fields, codes and number ranges;
- dice expressions, CRs and `Name|Source` refs;
- markup in every text field and entries tree: unknown tags, unclosed tags, and optionally links that
  lead nowhere.

Every official body passes (`internal/schema/real_test.go`).

<!-- generated:fields -->
#### manifest

| Field | Type |
|---|---|
| `id` | string |
| `name` | string |
| `sources` | []object |
| `sources[].ID` | string |
| `sources[].Name` | string |
| `sources[].Abbrev` | string |
| `sources[].Published` | string (Time) |
| `sources[].Group` | string |
| `sources[].Kind` | string (SourceKind) |
| `sources[].Edition` | string (Edition) |
| `sources[].ParentID` | string |
| `builderVersion` | string |
| `dataVersion` | string |
| `schemaVersion` | int |
| `license` | string |
| `srdOf` | []string |
| `origin` | string |
| `locked` | bool? |
| `createdBy` | string |

#### body.Monster

Kinds: `monster`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `short` | string |  | **Short name.** How the text refers to it: "the goblin", "Strahd". |
| `shortTitle` | string |  | **Short name (sentence start).** The short name at the start of a sentence: "The goblin". |
| `size` | []string |  | **Size.** One size, or several for "Medium or Small". One of: `T` Tiny, `S` Small, `M` Medium, `L` Large, `H` Huge, `G` Gargantuan. |
| `sizeNote` | markup |  | **Size note.** Text after the size, e.g. "(depending on form)". |
| `type` | object |  | **Creature type.** Its type and tags: humanoid (goblinoid). |
| `type.type` | string |  | **Type.** The creature type; empty when it chooses from several. Usually: `aberration`, `beast`, `celestial`, `construct`, `dragon`, `elemental`, `fey`, `fiend`, `giant`, `humanoid`, `monstrosity`, `ooze`, `plant`, `undead`, `special`. |
| `type.choose` | []string |  | **Type choices.** Types it may be: celestial, fey, or fiend. One of: `aberration`, `beast`, `celestial`, `construct`, `dragon`, `elemental`, `fey`, `fiend`, `giant`, `humanoid`, `monstrosity`, `ooze`, `plant`, `undead`. |
| `type.tags` | []object |  | **Type tags.** Type tags in parentheses: goblinoid, shapechanger. |
| `type.tags[].tag` | string | yes | **Tag.** e.g. goblinoid. |
| `type.tags[].prefix` | string |  | **Prefix.** A word before the tag, e.g. Hill (dwarf). |
| `type.tags[].prefixHidden` | bool |  | **Prefix hidden.** Use the prefix for filtering only. |
| `type.swarmSize` | string |  | **Swarm member size.** For a swarm, its members' size. One of: `T` Tiny, `S` Small, `M` Medium, `L` Large, `H` Huge, `G` Gargantuan. |
| `type.note` | markup |  | **Type note.** Text after the type. |
| `type.sidekick` | string |  | **Sidekick type.** A sidekick's role: expert, spellcaster, warrior. Usually: `expert`, `spellcaster`, `warrior`. |
| `type.sidekickTags` | []object |  | **Sidekick tags.** Tags of the sidekick type. |
| `type.sidekickTags[].tag` | string | yes | **Tag.** e.g. goblinoid. |
| `type.sidekickTags[].prefix` | string |  | **Prefix.** A word before the tag, e.g. Hill (dwarf). |
| `type.sidekickTags[].prefixHidden` | bool |  | **Prefix hidden.** Use the prefix for filtering only. |
| `type.sidekickHidden` | bool |  | **Sidekick type hidden.** Don't print the sidekick type. |
| `align` | []object |  | **Alignment.** One alignment, or several options with chances. |
| `align[].codes` | []string |  | **Alignment.** Codes: L(awful), N(eutral), C(haotic), G(ood), E(vil), U(naligned), A(ny), NX/NY (neutral on one axis). One of: `L` Lawful, `N` Neutral, `C` Chaotic, `G` Good, `E` Evil, `U` Unaligned, `A` Any, `NX` Neutral (law/chaos), `NY` Neutral (good/evil). |
| `align[].chance` | int |  | **Chance.** Percent chance of this option. 0–100. |
| `align[].note` | markup |  | **Note.** Text after the alignment. |
| `align[].special` | markup |  | **Special.** Free text instead of codes. |
| `alignPrefix` | string |  | **Alignment prefix.** Printed before the alignment, e.g. "Typically ". |
| `ac` | []object |  | **Armor Class.** One value, or several ("15 (natural armor), 18 with mage armor"). |
| `ac[].ac` | int |  | **AC.** The Armor Class. 0–40. |
| `ac[].from` | []markup |  | **From.** What gives it: natural armor, {@item plate armor\|phb}. |
| `ac[].cond` | markup |  | **Condition.** When it applies: "with {@spell mage armor}". |
| `ac[].braces` | bool |  | **In parentheses.** Print the condition in parentheses. |
| `ac[].special` | markup |  | **Special.** Free text instead of a value. |
| `hp` | object |  | **Hit points.** The average and the dice formula, or special text. |
| `hp.avg` | int |  | **Average.** The average hit points. |
| `hp.formula` | dice |  | **Formula.** The hit dice: 2d6, 10d10 + 30. |
| `hp.special` | markup |  | **Special.** Free text instead of an average and formula. |
| `hp.temp` | bool |  | **Temporary.** The hit points are temporary. |
| `speed` | []object |  | **Speed.** Movement modes, in print order. |
| `speed[].mode` | string | yes | **Mode.** The movement mode. One of: `walk`, `burrow`, `climb`, `fly`, `swim`, `choose`. |
| `speed[].n` | int |  | **Feet.** The speed in feet. |
| `speed[].cond` | markup |  | **Condition.** e.g. "(hover)", "in bat form". |
| `speed[].hover` | bool |  | **Hover.** It can hover. |
| `speed[].alt` | bool |  | **Alternate.** Another form's speed, printed after the main ones. |
| `speed[].choose` | []string |  | **Choices.** With mode choose: the modes the DM picks from. One of: `walk`, `burrow`, `climb`, `fly`, `swim`. |
| `speedNote` | markup |  | **Speed note.** Text after the speeds, e.g. "(DM's choice)". |
| `init` | object? |  | **Initiative.** A 2024 stat block's initiative modifier, when it isn't the Dexterity modifier. |
| `init.value` | int? |  | **Modifier.** An explicit initiative modifier. |
| `init.proficiency` | int |  | **Proficiency.** Times the proficiency bonus added: 1, or 2 for expertise. 0–2. |
| `init.adv` | string |  | **Advantage.** adv or dis on initiative rolls. One of: `adv` Advantage, `dis` Disadvantage. |
| `abilities` | []object |  | **Ability scores.** Strength, Dexterity, Constitution, Intelligence, Wisdom and Charisma, in that order. |
| `abilities[].score` | int |  | **Score.** The ability score. 0–30. |
| `abilities[].special` | markup |  | **Special.** Free text for a creature without a score. |
| `saves` | []object |  | **Saving throws.** Saving throw bonuses, by ability. |
| `saves[].name` | string | yes | **Name.** The ability (str…cha) or skill. |
| `saves[].value` | markup | yes | **Bonus.** The bonus as printed: +5. |
| `skills` | []object |  | **Skills.** Skill bonuses. |
| `skills[].name` | string | yes | **Name.** The ability (str…cha) or skill. |
| `skills[].value` | markup | yes | **Bonus.** The bonus as printed: +5. |
| `skillsOneOf` | []object |  | **Skills (one of).** Groups of skills the creature has one of. |
| `skillsOneOf[].name` | string | yes | **Name.** The ability (str…cha) or skill. |
| `skillsOneOf[].value` | markup | yes | **Bonus.** The bonus as printed: +5. |
| `skillSpecial` | markup |  | **Skills note.** Special text for skills. |
| `senses` | []markup |  | **Senses.** e.g. "darkvision 60 ft."; passive Perception is separate. |
| `passive` | string |  | **Passive Perception.** The passive Perception score, as text. |
| `resist` | []object |  | **Resistances.** Damage resistances. |
| `resist[].type` | string |  | **Type.** A damage type, or a condition in condition immunities. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`, `blinded`, `charmed`, `deafened`, `exhaustion`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned`, `unconscious`, `disease`. |
| `resist[].special` | markup |  | **Special.** Free text instead of a type. |
| `resist[].pre` | markup |  | **Before.** Text before a nested list: "bludgeoning, piercing, and slashing from". |
| `resist[].note` | markup |  | **Note.** Text after a nested list: "from nonmagical attacks". |
| `resist[].cond` | bool |  | **Conditional.** The nested list applies only sometimes. |
| `resist[].list` | []object (like resist[].list) |  | **List.** A nested list, with pre and note around it. |
| `immune` | []object |  | **Damage immunities.** Damage immunities. |
| `immune[].type` | string |  | **Type.** A damage type, or a condition in condition immunities. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`, `blinded`, `charmed`, `deafened`, `exhaustion`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned`, `unconscious`, `disease`. |
| `immune[].special` | markup |  | **Special.** Free text instead of a type. |
| `immune[].pre` | markup |  | **Before.** Text before a nested list: "bludgeoning, piercing, and slashing from". |
| `immune[].note` | markup |  | **Note.** Text after a nested list: "from nonmagical attacks". |
| `immune[].cond` | bool |  | **Conditional.** The nested list applies only sometimes. |
| `immune[].list` | []object (like immune[].list) |  | **List.** A nested list, with pre and note around it. |
| `vuln` | []object |  | **Vulnerabilities.** Damage vulnerabilities. |
| `vuln[].type` | string |  | **Type.** A damage type, or a condition in condition immunities. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`, `blinded`, `charmed`, `deafened`, `exhaustion`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned`, `unconscious`, `disease`. |
| `vuln[].special` | markup |  | **Special.** Free text instead of a type. |
| `vuln[].pre` | markup |  | **Before.** Text before a nested list: "bludgeoning, piercing, and slashing from". |
| `vuln[].note` | markup |  | **Note.** Text after a nested list: "from nonmagical attacks". |
| `vuln[].cond` | bool |  | **Conditional.** The nested list applies only sometimes. |
| `vuln[].list` | []object (like vuln[].list) |  | **List.** A nested list, with pre and note around it. |
| `condImmune` | []object |  | **Condition immunities.** Condition immunities. |
| `condImmune[].type` | string |  | **Type.** A damage type, or a condition in condition immunities. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`, `blinded`, `charmed`, `deafened`, `exhaustion`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned`, `unconscious`, `disease`. |
| `condImmune[].special` | markup |  | **Special.** Free text instead of a type. |
| `condImmune[].pre` | markup |  | **Before.** Text before a nested list: "bludgeoning, piercing, and slashing from". |
| `condImmune[].note` | markup |  | **Note.** Text after a nested list: "from nonmagical attacks". |
| `condImmune[].cond` | bool |  | **Conditional.** The nested list applies only sometimes. |
| `condImmune[].list` | []object (like condImmune[].list) |  | **List.** A nested list, with pre and note around it. |
| `langs` | []markup |  | **Languages.** Languages it speaks or understands. |
| `cr` | object? |  | **Challenge rating.** Its CR, with lair and coven ratings and XP overrides. |
| `cr.cr` | CR | yes | **CR.** The challenge rating. |
| `cr.lair` | CR |  | **CR in lair.** The CR in its lair. |
| `cr.coven` | CR |  | **CR in coven.** The CR as part of a coven. |
| `cr.xp` | int |  | **XP.** XP when it isn't the CR's. |
| `cr.xpLair` | int |  | **XP in lair.** XP in its lair when it isn't the CR's. |
| `pbNote` | markup |  | **Proficiency bonus note.** Replaces the proficiency bonus derived from CR. |
| `gear` | []object |  | **Gear.** Items a 2024 stat block lists as gear. |
| `gear[].item` | ref (Name\|Source) | yes | **Item.** The item: dagger\|xphb. |
| `gear[].qty` | int |  | **Quantity.** How many, when more than one. |
| `gear[].display` | markup |  | **Display name.** The name to print instead of the item's. |
| `treasure` | []string |  | **Treasure.** 2024 treasure themes, e.g. "arcana". Usually: `any`, `arcana`, `armaments`, `implements`, `individual`, `relics`. |
| `traits` | entries |  | **Traits.** Traits, each a named entry: "Nimble Escape. …". |
| `actions` | entries |  | **Actions.** Actions, each a named entry. |
| `bonus` | entries |  | **Bonus actions.** Bonus actions, each a named entry. |
| `reactions` | entries |  | **Reactions.** Reactions, each a named entry. |
| `legendary` | entries |  | **Legendary actions.** Legendary actions, each a named entry. |
| `mythic` | entries |  | **Mythic actions.** Mythic actions, each a named entry. |
| `actionHeader` | entries |  | **Actions intro.** Text before the actions, replacing the default. |
| `bonusHeader` | entries |  | **Bonus actions intro.** Text before the bonus actions, replacing the default. |
| `reactionHeader` | entries |  | **Reactions intro.** Text before the reactions, replacing the default. |
| `legendaryHeader` | entries |  | **Legendary actions intro.** Text before the legendary actions, replacing the default. |
| `mythicHeader` | entries |  | **Mythic actions intro.** Text before the mythic actions, replacing the default. |
| `legActions` | int |  | **Legendary action uses.** Legendary actions per round, when not 3. 0–10. |
| `legActionsLair` | int |  | **Legendary action uses in lair.** Legendary actions per round in its lair (2024). 0–10. |
| `spellcasting` | []object |  | **Spellcasting.** Spellcasting traits or actions. |
| `spellcasting[].name` | markup |  | **Name.** The trait or action's name: Spellcasting, Innate Spellcasting. |
| `spellcasting[].header` | entries |  | **Header.** Text before the spell lists. |
| `spellcasting[].footer` | entries |  | **Footer.** Text after the spell lists. |
| `spellcasting[].ability` | string |  | **Ability.** The spellcasting ability. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `spellcasting[].displayAs` | string |  | **Section.** Where a 2024 stat block prints it; empty for traits. One of: `action`, `bonus`, `reaction`, `legendary`. |
| `spellcasting[].hidden` | []string |  | **Hidden lists.** Spell lists not printed (5etools keys: will, ritual, …). |
| `spellcasting[].will` | []markup |  | **At will.** At-will spells, as {@spell} tags. |
| `spellcasting[].ritual` | []markup |  | **Rituals.** Ritual-only spells, as {@spell} tags. |
| `spellcasting[].uses` | []object |  | **Limited uses.** Spells usable a number of times, e.g. 3/day each. |
| `spellcasting[].uses[].freq` | string | yes | **Frequency.** How the uses come back. Usually: `daily`, `rest`, `restLong`, `recharge`, `legendary`, `charges`, `weekly`, `monthly`, `yearly`. |
| `spellcasting[].uses[].key` | string | yes | **Uses.** How many: "1", or "1e" for each. |
| `spellcasting[].uses[].spells` | []markup |  | **Spells.** The spells, as {@spell} tags. |
| `spellcasting[].levels` | []object |  | **By level.** Spells by spell level, with slots. |
| `spellcasting[].levels[].level` | int |  | **Level.** The spell level; 0 for cantrips. 0–9. |
| `spellcasting[].levels[].slots` | int |  | **Slots.** Spell slots at that level. |
| `spellcasting[].levels[].lower` | int |  | **Lowest level.** For "1st–5th level" groups, the lowest level. 0–9. |
| `spellcasting[].levels[].spells` | []markup |  | **Spells.** The spells, as {@spell} tags. |
| `legendaryGroup` | object? |  | **Lair and region.** The legendary group with its lair actions and regional effects. |
| `legendaryGroup.Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `legendaryGroup.Name` | string | yes | **Name.** The entry's name (its ref name). |
| `legendaryGroup.Source` | string | yes | **Source.** The entry's source. |
| `variants` | entries |  | **Variants.** "Variant: …" boxes printed after the stat block. |
| `npc` | bool |  | **NPC.** A named or generic NPC rather than a monster. |
| `named` | bool |  | **Named.** A unique, named creature ("Strahd", not "the goblin"). |
| `familiar` | bool |  | **Familiar.** Can be a familiar (find familiar). |
| `summonedBySpell` | ref (Name\|Source) |  | **Summoned by spell.** The spell that summons it. |
| `summonedBySpellLevel` | int |  | **Summon spell level.** The lowest level of that spell. 0–9. |
| `summonedByClass` | ref (Name\|Source) |  | **Summoned by class.** The class feature that summons it. |
| `templates` | []ref (Name\|Source) |  | **Templates.** Monster templates the data applied, e.g. Drow\|PHB. |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `env` | []string |  | **Environments.** Where it's found, for filters. Usually: `arctic`, `coastal`, `desert`, `forest`, `grassland`, `hill`, `mountain`, `swamp`, `underdark`, `underwater`, `urban`, `planar`. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.LegendaryGroup

Kinds: `legendarygroup`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `lair` | entries |  | **Lair actions.** What it can do in its lair. |
| `regional` | entries |  | **Regional effects.** How its presence changes the region. |
| `mythic` | entries |  | **Mythic encounter.** Its mythic encounter text. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Spell

Kinds: `spell`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `level` | int |  | **Level.** The spell's level; 0 for a cantrip. 0–9. |
| `school` | string | yes | **School.** The school of magic. One of: `A` Abjuration, `C` Conjuration, `D` Divination, `E` Enchantment, `I` Illusion, `N` Necromancy, `T` Transmutation, `V` Evocation. |
| `ritual` | bool |  | **Ritual.** It can be cast as a ritual. |
| `time` | []object | yes | **Casting time.** One or more casting times. |
| `time[].number` | int |  | **Number.** How many units: 1 action, 10 minutes. |
| `time[].unit` | string | yes | **Unit.** The time unit. One of: `action`, `bonus` Bonus action, `reaction`, `minute`, `hour`, `round`. |
| `time[].condition` | markup |  | **Trigger.** For a reaction, when you take it. |
| `time[].note` | markup |  | **Note.** A note after the time. |
| `range` | object |  | **Range.** Its range or area. |
| `range.type` | string | yes | **Type.** point for a distance, an area shape centred on the caster, or special. One of: `point`, `line`, `cone`, `cube`, `radius`, `sphere`, `hemisphere`, `cylinder`, `emanation`, `special`. |
| `range.distance` | string |  | **Distance.** The distance's unit, or self, touch, sight, unlimited. One of: `feet`, `miles`, `self`, `touch`, `sight`, `unlimited`. |
| `range.amount` | int |  | **Amount.** The distance in that unit. |
| `components` | object |  | **Components.** Verbal, somatic and material components. |
| `components.v` | bool |  | **Verbal.** A verbal component. |
| `components.s` | bool |  | **Somatic.** A somatic component. |
| `components.r` | bool |  | **Royalty.** A royalty component (Acquisitions Incorporated). |
| `components.m` | markup |  | **Material.** The material component's description. |
| `components.hasM` | bool |  | **Material (undescribed).** A material component with no description. |
| `components.mCost` | int |  | **Material cost.** The material's cost in copper pieces. |
| `components.mConsume` | string |  | **Material consumed.** Whether the spell uses it up. One of: `true` Consumed, `optional` Optionally consumed. |
| `duration` | []object | yes | **Duration.** One or more durations. |
| `duration[].type` | string | yes | **Type.** The kind of duration. One of: `instant`, `timed`, `permanent`, `special`. |
| `duration[].amount` | int |  | **Amount.** For timed: how many units. |
| `duration[].unit` | string |  | **Unit.** For timed: the unit. One of: `round`, `minute`, `hour`, `day`, `week`, `month`, `year`. |
| `duration[].upTo` | bool |  | **Up to.** "Up to" the amount. |
| `duration[].concentration` | bool |  | **Concentration.** Requires concentration. |
| `duration[].ends` | []string |  | **Ends.** For permanent: what ends it. One of: `dispel`, `trigger`. |
| `entries` | entries |  | **Text.** The spell's description. |
| `higherLevel` | entries |  | **At higher levels.** What casting it with a higher slot does (or cantrip upgrades). |
| `scalingDice` | []object |  | **Scaling dice.** A cantrip's damage by character level. |
| `scalingDice[].label` | string | yes | **Label.** What the dice are for, e.g. "damage". |
| `scalingDice[].steps` | []object | yes | **Steps.** The dice at each character level. |
| `scalingDice[].steps[].level` | int |  | **Level.** The character level. 1–20. |
| `scalingDice[].steps[].dice` | dice | yes | **Dice.** The dice from that level. |
| `damageInflict` | []string |  | **Damage types.** Damage types it deals, for filters. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `conditionInflict` | []string |  | **Conditions.** Conditions it inflicts, for filters. One of: `blinded`, `charmed`, `deafened`, `exhaustion`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned`, `unconscious`. |
| `savingThrow` | []string |  | **Saving throws.** Saving throws it calls for, for filters. One of: `strength`, `dexterity`, `constitution`, `intelligence`, `wisdom`, `charisma`. |
| `spellAttack` | []string |  | **Spell attack.** M for a melee spell attack, R for ranged. One of: `M` Melee, `R` Ranged. |
| `abilityCheck` | []string |  | **Ability checks.** Ability checks it calls for, for filters. One of: `strength`, `dexterity`, `constitution`, `intelligence`, `wisdom`, `charisma`. |
| `classes` | []object |  | **Classes.** Classes with the spell on their list. |
| `classes[].name` | string | yes | **Class.** The class's name. |
| `classes[].source` | string | yes | **Class source.** The class's source. |
| `classes[].variant` | bool |  | **Optional list.** On an optional expanded list (e.g. Tasha's). |
| `classes[].definedIn` | []string |  | **Defined in.** The sources that add it to the list. |
| `subclasses` | []object |  | **Subclasses.** Subclasses that always have it prepared or on their list. |
| `subclasses[].class` | string | yes | **Class.** The subclass's class. |
| `subclasses[].classSource` | string | yes | **Class source.** The class's source. |
| `subclasses[].name` | string | yes | **Subclass.** The subclass's full name: College of Lore. |
| `subclasses[].shortName` | string | yes | **Short name.** The subclass's short name: Lore. |
| `subclasses[].source` | string | yes | **Source.** The subclass's source. |
| `subclasses[].subSubclasses` | []string |  | **Sub-subclasses.** Narrower options within it that have the spell. |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Item

Kinds: `item`, `baseitem`, `magicvariant`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `typeLine` | markup |  | **Type line.** The line under the name: "Weapon (Longsword), Rare (Requires Attunement)". _Derived: the builder writes it from other data._ |
| `subType` | markup |  | **Subtype.** e.g. "Martial Weapon". _Derived: the builder writes it from other data._ |
| `tier` | string |  | **Tier.** "Major Tier" or "Minor Tier". _Derived: the builder writes it from other data._ |
| `value` | string |  | **Value.** The value as printed: "15 GP". _Derived: the builder writes it from other data._ |
| `weight` | string |  | **Weight.** The weight as printed: "3 lb.". _Derived: the builder writes it from other data._ |
| `damage` | markup |  | **Damage or AC.** "{@damage 1d8} Slashing", or armor's AC. _Derived: the builder writes it from other data._ |
| `properties` | markup |  | **Properties.** The property list as printed. _Derived: the builder writes it from other data._ |
| `mastery` | markup |  | **Mastery.** The weapon mastery property: {@itemMastery Sap\|XPHB}. _Derived: the builder writes it from other data._ |
| `entries` | entries |  | **Text.** The item's text, followed by the text of its type, properties and group. |
| `additionalEntries` | entries |  | **More text.** Text printed after the main text. |
| `lootTables` | []markup |  | **Found on.** Treasure tables that list it. |
| `group` | []ref (Name\|Source) |  | **Group members.** For an item group, its members as Name\|Source. |
| `rarity` | string |  | **Rarity.** The rarity, for filters. One of: `none`, `common`, `uncommon`, `rare`, `very rare`, `legendary`, `artifact`, `varies`, `unknown`, `unknown (magic)`. |
| `attunement` | markup |  | **Attunement.** required, optional, or "by a …" text. Usually: `required`, `optional`. |
| `types` | []string |  | **Types.** Lower-case type words, for filters: "melee weapon", "wondrous item". |
| `valueCp` | number? |  | **Value (cp).** The value in copper pieces, for sorting. |
| `weightLb` | number |  | **Weight (lb.).** The weight in pounds, for sorting. |
| `damageType` | string |  | **Damage type.** A weapon's damage type, for filters. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `sentient` | bool |  | **Sentient.** A sentient item. |
| `cursed` | bool |  | **Cursed.** A cursed item. |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `baseItem` | ref (Name\|Source) |  | **Base item.** For an item made in the app: the base item whose stats it copies, as Name\|Source. |
| `variant` | ref (Name\|Source) |  | **Variant.** For an item made in the app: the generic variant whose rarity and text it copies, as Name\|Source. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Feat

Kinds: `feat`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `header` | markup |  | **Header.** The category and prerequisite line: "General Feat (Prerequisites: Level 4+)". |
| `repeatable` | markup |  | **Repeatable.** "{@b Repeatable:} Yes" or a note (2014 feats). |
| `entries` | entries |  | **Text.** What the feat gives, including ability score increases. |
| `category` | string |  | **Category.** The category code. Usually: `G` General, `O` Origin, `FS` Fighting Style, `EB` Epic Boon, `D` Dragonmark, `DG` Dark Gift, `FS:P` Fighting Style Replacement (Paladin), `FS:R` Fighting Style Replacement (Ranger). |
| `prereqSummary` | string |  | **Prerequisite summary.** A short prerequisite for the list: "Level 4+"; empty for none. |
| `prereqLevels` | []int |  | **Prerequisite levels.** Character levels the prerequisite names. |
| `requires` | []string |  | **Prerequisite kinds.** What the prerequisite asks for, for filters. One of: `level`, `ability`, `feat`, `background`, `proficiency`, `campaign`, `feature`, `species`, `spellcasting`, `category`, `other`. |
| `abilities` | []string |  | **Ability increases.** Abilities it can increase. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `repeats` | bool |  | **Repeatable.** It can be taken more than once. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Condition

Kinds: `condition`, `disease`, `status`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `type` | markup |  | **Type.** A disease's type: Magical Contagion. |
| `entries` | entries |  | **Text.** What it does. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Rule

Kinds: `variantrule`, `action`, `sense`, `skill`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `subtitle` | markup |  | **Subtitle.** The italic line under the name: Optional Rule, Bonus Action, Ability: Dexterity. |
| `entries` | entries |  | **Text.** The rule's text. |
| `seeAlso` | []markup |  | **See also.** Related actions, as {@action} tags. |
| `ruleType` | string |  | **Rule type.** A variant rule's type code. One of: `C` Core, `O` Optional, `P` Prerelease, `V` Variant, `VO` Variant Optional, `VV` Variant Variant, `U` Unknown. |
| `timeUnits` | []string |  | **Time.** An action's time units, for filters: action, bonus, reaction, …. Usually: `action`, `bonus`, `reaction`, `free`. |
| `fromVariant` | bool |  | **From a variant rule.** An action that comes from a variant rule. |
| `ability` | string |  | **Ability.** A skill's ability. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Class

Kinds: `class`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `subclassTitle` | string |  | **Subclass title.** What its subclasses are called: Martial Archetype. |
| `sidebar` | entries |  | **Sidebar.** Named blocks: Hit Points, Proficiencies, Starting Equipment (2014) or Core Traits (2024), Multiclassing. |
| `table` | []object |  | **Table columns.** The class table's own column groups; level, proficiency bonus and features come from Features. |
| `table[].title` | string |  | **Title.** The group's title: Spell Slots per Spell Level. |
| `table[].colLabels` | []markup | yes | **Columns.** The column labels. |
| `table[].rows` | []entries | yes | **Rows.** One row per level, 1 to 20; a cell per column. |
| `features` | []object |  | **Features.** The features by level, in order. |
| `features[].name` | string | yes | **Name.** The feature's name. |
| `features[].level` | int |  | **Level.** The class level it's gained at. 1–20. |
| `features[].ref` | object |  | **Feature.** The class or subclass feature entry. |
| `features[].ref.Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `features[].ref.Name` | string | yes | **Name.** The entry's name (its ref name). |
| `features[].ref.Source` | string | yes | **Source.** The entry's source. |
| `features[].gainSubclass` | bool |  | **Subclass feature.** A level where the subclass grants a feature. |
| `options` | []object |  | **Option choices.** Optional features it chooses from as it levels. |
| `options[].name` | string | yes | **Name.** e.g. Eldritch Invocations. |
| `options[].types` | []string | yes | **Feature types.** Optional feature type codes: EI, MV:B. |
| `options[].known` | []int |  | **Known by level.** How many are known at each level, 1 to 20. |
| `options[].inTable` | bool |  | **In the table.** The class table already has a column for it. |
| `hitDie` | int |  | **Hit die.** The hit die's faces: 10 for d10. 0–20. |
| `caster` | string |  | **Caster progression.** How it gains spell slots. Usually: `full`, `1/2`, `1/3`, `artificer`, `pact`. |
| `primary` | []string |  | **Primary abilities.** Its primary abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `sidekick` | bool |  | **Sidekick class.** A sidekick class (Tasha's). |
| `hero` | bool |  | **Hero class.** A hero class (Heroes' Feast and the like). |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Subclass

Kinds: `subclass`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `shortName` | string | yes | **Short name.** The name links use: Champion for Champion (Fighter). |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `className` | string | yes | **Class.** The class's name. |
| `classSource` | string | yes | **Class source.** The class's source. |
| `table` | []object |  | **Extra columns.** Class table columns it adds (third casters' spell slots). |
| `table[].title` | string |  | **Title.** The group's title: Spell Slots per Spell Level. |
| `table[].colLabels` | []markup | yes | **Columns.** The column labels. |
| `table[].rows` | []entries | yes | **Rows.** One row per level, 1 to 20; a cell per column. |
| `features` | []object |  | **Features.** Its features by level, in order. |
| `features[].name` | string | yes | **Name.** The feature's name. |
| `features[].level` | int |  | **Level.** The class level it's gained at. 1–20. |
| `features[].ref` | object |  | **Feature.** The class or subclass feature entry. |
| `features[].ref.Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `features[].ref.Name` | string | yes | **Name.** The entry's name (its ref name). |
| `features[].ref.Source` | string | yes | **Source.** The entry's source. |
| `features[].gainSubclass` | bool |  | **Subclass feature.** A level where the subclass grants a feature. |
| `additionalSpells` | []object |  | **Extra spells.** Spells it grants, by level. |
| `additionalSpells[].kind` | string | yes | **Kind.** How the spells are granted. One of: `prepared` Always prepared, `known`, `expanded` Added to the class list, `innate`. |
| `additionalSpells[].level` | string | yes | **Level.** The class level ("3"), or a character level with a c suffix ("3c"). |
| `additionalSpells[].spells` | []markup | yes | **Spells.** The spells, as {@spell} tags. |
| `options` | []object |  | **Option choices.** Optional features it chooses from as it levels. |
| `options[].name` | string | yes | **Name.** e.g. Eldritch Invocations. |
| `options[].types` | []string | yes | **Feature types.** Optional feature type codes: EI, MV:B. |
| `options[].known` | []int |  | **Known by level.** How many are known at each level, 1 to 20. |
| `options[].inTable` | bool |  | **In the table.** The class table already has a column for it. |
| `caster` | string |  | **Caster progression.** For a subclass that casts (third casters). Usually: `full`, `1/2`, `1/3`, `artificer`, `pact`. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.ClassFeature

Kinds: `classfeature`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `className` | string | yes | **Class.** The class's name. |
| `classSource` | string | yes | **Class source.** The class's source. |
| `level` | int |  | **Level.** The class level it's gained at. 1–20. |
| `entries` | entries |  | **Text.** What the feature does. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |

#### body.SubclassFeature

Kinds: `subclassfeature`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `className` | string | yes | **Class.** The class's name. |
| `classSource` | string | yes | **Class source.** The class's source. |
| `level` | int |  | **Level.** The class level it's gained at. 1–20. |
| `entries` | entries |  | **Text.** What the feature does. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `subclassShortName` | string | yes | **Subclass.** The subclass's short name. |
| `subclassSource` | string | yes | **Subclass source.** The subclass's source. |

#### body.ItemProperty

Kinds: `itemproperty`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `abbrev` | string | yes | **Abbreviation.** The code links use: V for Versatile. |
| `entries` | entries |  | **Text.** What the property does. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.ItemMastery

Kinds: `itemmastery`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `entries` | entries |  | **Text.** What the mastery does. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.OptionalFeature

Kinds: `optionalfeature`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `prerequisite` | markup |  | **Prerequisite.** The prerequisite line: "Prerequisite: Level 5+ Warlock". |
| `cost` | markup |  | **Cost.** The cost line: "{@i Cost: 1 Superiority Die}". |
| `entries` | entries |  | **Text.** What it does. |
| `type` | markup |  | **Type.** The type note: Eldritch Invocation. _Derived: the builder writes it from other data._ |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `featureTypes` | []string | yes | **Feature types.** Type codes: EI (Eldritch Invocation), MV:B (Battle Master maneuver), …. |
| `level` | int |  | **Prerequisite level.** The level its prerequisite needs; 0 for none. 0–20. |
| `prereqClasses` | []string |  | **Prerequisite classes.** Classes its prerequisite names, in lower case. |
| `consumes` | string |  | **Consumes.** The resource it uses: Superiority Die, Sorcery Point. |
| `prereqSummary` | string |  | **Prerequisite summary.** A short prerequisite for the list; empty for none. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Species

Kinds: `species`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `attributes` | entries |  | **Attributes.** The list above the traits: Ability Scores, Creature Type, Size, Speed. |
| `darkvision` | int |  | **Darkvision.** Darkvision range in feet; 0 for none. |
| `resist` | []string |  | **Resistances.** Damage types it resists, for filters. One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `entries` | entries |  | **Text.** The traits. |
| `heightWeight` | entries |  | **Height and weight.** The random height and weight text and table. |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `sizes` | []string |  | **Sizes.** Its size, or sizes to choose from. One of: `T` Tiny, `S` Small, `M` Medium, `L` Large, `H` Huge, `G` Gargantuan, `V` Varies. |
| `walk` | int |  | **Speed.** Walking speed in feet. |
| `speedModes` | []string |  | **Other speeds.** Other movement modes it has. One of: `burrow`, `climb`, `fly`, `swim`. |
| `resistChoices` | []string |  | **Resistance choices.** Damage types it may choose to resist (e.g. by ancestry). One of: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `abilities` | []string |  | **Ability increases.** Abilities it increases (2014 species). One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `creatureTypes` | []string |  | **Creature types.** Its creature type or types; empty means humanoid. Usually: `aberration`, `beast`, `celestial`, `construct`, `dragon`, `elemental`, `fey`, `fiend`, `giant`, `humanoid`, `monstrosity`, `ooze`, `plant`, `undead`. |
| `lineage` | bool |  | **Lineage.** A lineage (custom origin) rather than a species. |
| `base` | bool |  | **Base race.** A race with subraces, listed with them. |
| `subrace` | bool |  | **Subrace.** A subrace merged with its race. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Background

Kinds: `background`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `prerequisite` | markup |  | **Prerequisite.** The prerequisite line: "Prerequisite: Planescape Campaign". |
| `entries` | entries |  | **Text.** The summary list (ability scores, feat, skills, tools, equipment), then the text. |
| `aliases` | []string |  | **Aliases.** Other names search finds it by. |
| `skills` | []string |  | **Skills.** Skill proficiencies it grants, for filters. |
| `tools` | []string |  | **Tools.** Tool proficiencies it grants, for filters. |
| `feats` | []string |  | **Feats.** Feats it grants, for filters. |
| `abilities` | []string |  | **Ability scores.** Abilities it can increase. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects` | []object |  | **Effects.** What it does to a character sheet; see effects.md. Without any they're read from the text; an empty list means there are none. |
| `effects[].part` | string |  | **Part.** The named part of the entry it belongs to: a species' trait, or an option of a feature. Empty for the entry itself. |
| `effects[].from` | int |  | **From level.** The level it starts at, if later than the entry's own. 0–20. |
| `effects[].when` | []string |  | **When.** All of these must hold. Also: feature NAME, for a feature the character has, chose NAME, for an option picked in this entry, and active NAME, for something the player switches on in play: Rage. Usually: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`. |
| `effects[].grant` | object? |  | **Gives.** Proficiencies and the like, given outright. |
| `effects[].grant.armor` | []string |  | **Armor.** Armor training. Usually: `Light armor`, `Medium armor`, `Heavy armor`, `Shields`. |
| `effects[].grant.weapons` | []string |  | **Weapons.** Weapon proficiencies: kinds, or weapons by name. Usually: `Simple weapons`, `Martial weapons`. |
| `effects[].grant.tools` | []string |  | **Tools.** Tool proficiencies: Thieves' Tools. |
| `effects[].grant.languages` | []string |  | **Languages.** Languages. |
| `effects[].grant.skills` | []string |  | **Skills.** Skill proficiencies. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.expertise` | []string |  | **Expertise.** Skills with expertise. One of: `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].grant.saves` | []string |  | **Saving throws.** Saving throw proficiencies. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].grant.resist` | []string |  | **Resistances.** Damage resistances. Usually: `acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing`, `thunder`. |
| `effects[].grant.senses` | []string |  | **Senses.** Senses with their range: darkvision 60 ft. |
| `effects[].grant.speeds` | []string |  | **Speeds.** Ways to move, with the speed: fly 60 ft. Alone, climb is as fast as walking. walk 35 ft. is the least the walking speed can be. |
| `effects[].grant.spells` | []ref (Name\|Source) |  | **Spells.** Spells it always has ready, as Name\|Source. |
| `effects[].choose` | object? |  | **Lets you choose.** Something the player picks in the character builder. |
| `effects[].choose.what` | string | yes | **What.** What the player chooses. One of: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat`. |
| `effects[].choose.count` | string |  | **How many.** 1 if empty. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].choose.from` | []string |  | **From.** The names to choose from; empty for any. For tools it can be a type (artisan's tools), for skills class, for abilities str … cha. |
| `effects[].choose.add` | int |  | **Increase.** For abilities: by how much; 1 if 0. 0–10. |
| `effects[].choose.max` | int |  | **Up to.** For abilities: the highest score it can reach; 20 if 0. 0–30. |
| `effects[].choose.change` | string |  | **Changed on.** The rest after which another can be chosen, in the tracker; empty for a choice made for good. One of: `short rest`, `long rest`. |
| `effects[].attack` | object? |  | **Changes attacks.** What it does to attacks with some weapons. |
| `effects[].attack.weapons` | []string |  | **Weapons.** What it covers, each a list of words that must all fit: simple melee, not two-handed, magic, unarmed, light, longsword, chosen (in this entry's weapon training choice), this (the item itself). Empty for any weapon. |
| `effects[].attack.pick` | bool |  | **One weapon.** It's for one such weapon, which the player picks. |
| `effects[].attack.use` | string |  | **Ability.** An ability to attack with instead, if it's better. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.proficient` | bool |  | **Proficient.** It gives proficiency with them. |
| `effects[].attack.hit` | string |  | **To hit.** Added to attack rolls. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.damage` | string |  | **Damage.** Added to damage. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].attack.with` | string |  | **Only with.** Only for attacks made with this ability. Usually: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].attack.dice` | string |  | **Extra dice.** Extra damage dice. Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].bonus` | object? |  | **Adds to numbers.** An amount added to numbers of the sheet. |
| `effects[].bonus.to` | []string | yes | **To.** The numbers it adds to; checks is every skill and initiative, untrained every skill without proficiency. One of: `ac`, `hp`, `initiative`, `speed`, `saves`, `checks`, `passive-perception`, `spell-dc`, `spell-attack`, `untrained`, `cantrips`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].bonus.add` | string | yes | **Amount.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].ability` | object? |  | **Raises abilities.** An increase of ability scores. |
| `effects[].ability.of` | []string | yes | **Abilities.** The abilities. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `effects[].ability.add` | int |  | **Increase.** By how much. -10–10. |
| `effects[].ability.set` | int |  | **Set to.** The score they become, if they're lower. 0–30. |
| `effects[].ability.max` | int |  | **Up to.** The highest score it can reach; 20 if 0. 0–30. |
| `effects[].armorClass` | string |  | **Armor Class unarmored.** The Armor Class without armor: 10 + dex + con. The best one counts. |
| `effects[].use` | object? |  | **Limited uses.** Something with a number of uses, tracked on the sheet. |
| `effects[].use.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].use.max` | string | yes | **Uses.** A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].use.reset` | string | yes | **Comes back.** When its uses come back. One of: `short rest`, `long rest`, `one per short rest`, `never`, `dawn`. |
| `effects[].use.back` | string |  | **At dawn.** For dawn: how many come back, a number or dice such as 1d6 + 1; empty for all. |
| `effects[].spend` | object? |  | **Spends uses.** Something that takes some of another entry's limited uses: a feature that costs ki. |
| `effects[].spend.name` | string | yes | **Name.** What it's called on the sheet. The same name as in active NAME: switching it on spends them. |
| `effects[].spend.from` | string | yes | **Spends.** The limited use it takes from, by name; or spell slot, pact slot or hit die. |
| `effects[].spend.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. A number, or arithmetic on numbers, level, pb and str … cha: 1 + cha min 1. table Rages is a class table's column, and 1 at 2 then 2 at 17 changes with the level. |
| `effects[].dice` | object? |  | **Dice.** What a feature rolls, shown on the sheet. |
| `effects[].dice.name` | string | yes | **Name.** What it's called on the sheet. |
| `effects[].dice.roll` | string | yes | **Roll.** Dice, and what's added: 2d6, 1d10 + level, pb d4 (as many as the proficiency bonus). table Sneak Attack is a class table's column, and 1d8 at 11 then 2d8 at 14 changes with the level. |
| `effects[].advantage` | object? |  | **Gives advantage.** Advantage, or disadvantage, on d20 rolls. |
| `effects[].advantage.on` | []string | yes | **On.** The rolls: checks is every ability check, str checks those with Strength, or a skill. One of: `saves`, `str saves`, `dex saves`, `con saves`, `int saves`, `wis saves`, `cha saves`, `death saves`, `checks`, `str checks`, `dex checks`, `con checks`, `int checks`, `wis checks`, `cha checks`, `initiative`, `attacks`, `Acrobatics`, `Animal Handling`, `Arcana`, `Athletics`, `Deception`, `History`, `Insight`, `Intimidation`, `Investigation`, `Medicine`, `Nature`, `Perception`, `Performance`, `Persuasion`, `Religion`, `Sleight of Hand`, `Stealth`, `Survival`. |
| `effects[].advantage.only` | string |  | **Only.** What limits it, in words after the roll: against being charmed. Empty if it's always on. |
| `effects[].advantage.disadvantage` | bool |  | **Disadvantage.** It's disadvantage instead. |
| `effects[].regain` | object? |  | **Gives back.** Slots or uses it gives back, and what that takes. |
| `effects[].regain.name` | string | yes | **Name.** What it's called. A use of the same name is spent with it. |
| `effects[].regain.what` | string | yes | **What.** What comes back: spell slots, spell levels (slots whose levels add up to the amount), pact slots, exhaustion, or the name of a limited use. |
| `effects[].regain.amount` | string |  | **Amount.** How many; empty for all. slot level is the level of the slot it's for. |
| `effects[].regain.upto` | bool |  | **Up to.** The amount is how many there are afterwards. |
| `effects[].regain.level` | string |  | **Highest level.** The highest spell slot it gives. |
| `effects[].regain.new` | bool |  | **Extra.** The slot is one more than usual, until a long rest. |
| `effects[].regain.for` | string |  | **For.** What it takes: spell slot, pact slot, or the name of a limited use. |
| `effects[].regain.cost` | string |  | **Cost.** How many it takes, 1 if empty; for a spell slot, the lowest level. |
| `effects[].regain.costs` | []int |  | **Costs by level.** What a slot of level 1, 2 and so on costs. |
| `effects[].regain.when` | string |  | **When.** short rest if it happens by itself then; initiative to say so in the tracker. One of: `short rest`, `initiative`. |
| `effects[].note` | string |  | **Note.** Something the sheet can't work out, for the player to see to. |
| `script` | string |  | **Script.** Lua that says what it does to a character sheet and in play. With one, the effects don't count. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Reference

Kinds: `reference`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `group` | string |  | **Group.** The DM screen group: Combat, … |
| `order` | int |  | **Order.** Its position on the screen, from 1. |
| `parts` | []object | yes | **Parts.** The book sections, tables or glossary entries it gathers. |
| `parts[].source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `parts[].page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `parts[].path` | []string |  | **Headings.** The headings above it in the book, outermost first. |
| `parts[].entries` | entries | yes | **Text.** The section's text. |

#### body.MonsterTemplate

Kinds: `monstertemplate`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `entries` | entries | yes | **Text.** How to apply the template. |
| `examples` | []object |  | **Examples.** The book's sample creatures made with it. |
| `examples[].Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `examples[].Name` | string | yes | **Name.** The entry's name (its ref name). |
| `examples[].Source` | string | yes | **Source.** The entry's source. |
| `related` | []object |  | **Related.** Later stand-alone stat blocks of the same creature. |
| `related[].Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `related[].Name` | string | yes | **Name.** The entry's name (its ref name). |
| `related[].Source` | string | yes | **Source.** The entry's source. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.Encounter

Kinds: `encounter`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `location` | string |  | **Location.** Where it happens, to group encounters: "Chapter 2 / Goblin Caves". |
| `rules` | string |  | **Rules.** The ruleset for XP and difficulty; blank follows the pack's edition. One of: `2014`, `2024`. |
| `level` | int |  | **Built for level.** The characters' level, 1–20, for the difficulty; 0 leaves it out. 0–20. |
| `characters` | int |  | **Characters.** How many characters it's built for; 0 means 4. 0–20. |
| `difficulty` | string |  | **Difficulty.** Blank is calculated. Choose one to use yours instead: low to above high (2024), trivial to deadly (2014). One of: `low`, `moderate`, `high`, `above high`, `trivial`, `easy`, `medium`, `hard`, `deadly`. |
| `creatures` | []object |  | **Creatures.** The creatures in it, and how many of each. |
| `creatures[].monster` | object | yes | **Monster.** The stat block it uses. |
| `creatures[].monster.Kind` | string (Kind) | yes | **Kind.** The entry's kind. |
| `creatures[].monster.Name` | string | yes | **Name.** The entry's name (its ref name). |
| `creatures[].monster.Source` | string | yes | **Source.** The entry's source. |
| `creatures[].count` | dice |  | **How many.** A number, or dice: "3", "3d6". Blank is 1. |
| `creatures[].note` | markup |  | **Note.** Anything about these ones, e.g. "on the ledge". |
| `setup` | entries |  | **Setup.** What the characters find: the scene, the terrain, what the creatures are doing. |
| `tactics` | entries |  | **Tactics.** How the creatures fight, and when they run. |
| `treasure` | entries |  | **Treasure.** What there is to find. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.EncounterTable

Kinds: `encountertable`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `env` | []string |  | **Environments.** Where it's for, as on monsters. Usually: `arctic`, `coastal`, `desert`, `forest`, `grassland`, `hill`, `mountain`, `swamp`, `underdark`, `underwater`, `urban`. |
| `levelMin` | int |  | **From level.** The lowest character level it's for; 0 if it doesn't say. 0–20. |
| `levelMax` | int |  | **To level.** The highest character level it's for. 0–20. |
| `dice` | dice | yes | **Dice.** What to roll: "d100", "d12 + d8". |
| `rows` | []object |  | **Rows.** The results, by roll. |
| `rows[].min` | int |  | **From.** The lowest roll for this result. 1–1000. |
| `rows[].max` | int |  | **To.** The highest roll; the same as From for one number. 00 is 100. 1–1000. |
| `rows[].text` | markup | yes | **Result.** What happens. Monsters it links to with {@creature} are its creatures. |
| `rows[].attitude` | markup |  | **Attitude.** The creatures' starting attitude, if the table gives one. |
| `footnotes` | []markup |  | **Footnotes.** Notes under the table. |
| `unlinked` | []string |  | **Ordinary words.** Monsters' names the rows use as ordinary words, in lower case, so the editor doesn't link them. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### body.LootTable

Kinds: `loottable`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | **Name.** The entry's name, as the card shows it. |
| `source` | string | yes | **Source.** The source ID it's printed in, e.g. MM or XPHB. |
| `page` | int |  | **Page.** The page in the source; 0 if unknown. |
| `group` | string |  | **Group.** What kind of treasure, to sort the list. One of: `hoard`, `individual`, `magic items`, `gems`, `art objects`, `trinkets`, `other`. |
| `crMin` | int |  | **From challenge.** The lowest challenge rating it's for (hoards, individual treasure). 0–30. |
| `crMax` | int |  | **To challenge.** The highest challenge rating it's for; 0 if it doesn't say, 30 for "and up". 0–30. |
| `levelMin` | int |  | **From level.** The lowest character level it's for; 0 if it doesn't say. 0–20. |
| `levelMax` | int |  | **To level.** The highest character level it's for. 0–20. |
| `always` | []markup |  | **Every time.** What comes with every roll, a line each: a hoard's coins, "6d6 × 100 cp, 3d6 × 100 sp". |
| `dice` | dice |  | **Dice.** What to roll: "d100", "d12". |
| `rows` | []object |  | **Rows.** The results, by roll. |
| `rows[].min` | int |  | **From.** The lowest roll for this result. 1–1000. |
| `rows[].max` | int |  | **To.** The highest roll; the same as From for one number. 00 is 100. 1–1000. |
| `rows[].text` | markup | yes | **Result.** What's found. Items it links to with {@item} are its items; {@lootTable} links say what to roll next. |
| `footnotes` | []markup |  | **Footnotes.** Notes under the table. |
| `unlinked` | []string |  | **Ordinary words.** Items' names the table uses as ordinary words, in lower case, so the editor doesn't link them. |
| `tags` | []string |  | **Tags.** Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them. |

#### lore (body.Lore)

| Field | Type | Required | Meaning |
|---|---|---|---|
| `entries` | entries |  | **Text.** Ecology, history and culture text. |
| `images` | int |  | **Pictures.** How many pictures the source has, which aren't kept. |

#### node "bonus" (entries.Bonus)

| Field | Type |
|---|---|
| `value` | int |
| `speed` | bool |

#### node "cell" (entries.RollCell)

| Field | Type |
|---|---|
| `min` | int |
| `max` | int |
| `pad` | bool |
| `entry` | entries |

#### node "dice" (entries.Dice)

| Field | Type |
|---|---|
| `terms` | []object |
| `terms[].n` | int |
| `terms[].f` | int |
| `terms[].m` | int |

#### node "entries" (entries.Entries)

| Field | Type |
|---|---|
| `style` | int |
| `name` | string |
| `count` | int |
| `children` | entries |

#### node "formula" (entries.AbilityFormula)

| Field | Type |
|---|---|
| `name` | string |
| `attributes` | []string |
| `attack` | bool |

#### node "hr" (entries.Rule)

No fields.

#### node "image" (entries.Image)

| Field | Type |
|---|---|
| `href` | string |
| `title` | string |
| `credit` | string |

#### node "inset" (entries.Inset)

| Field | Type |
|---|---|
| `style` | int |
| `name` | string |
| `children` | entries |

#### node "item" (entries.ListItem)

| Field | Type |
|---|---|
| `name` | string |
| `sub` | bool |
| `children` | entries |

#### node "link" (entries.Link)

| Field | Type |
|---|---|
| `text` | string |
| `href` | string |

#### node "list" (entries.List)

| Field | Type |
|---|---|
| `name` | string |
| `style` | string |
| `columns` | int |
| `items` | entries |

#### node "quote" (entries.Quote)

| Field | Type |
|---|---|
| `children` | entries |
| `by` | string |
| `from` | string |

#### node "ref" (entries.RefEntry)

| Field | Type |
|---|---|
| `tag` | string |
| `target` | string |
| `name` | string |

#### node "spells" (entries.Spellcasting)

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | markup |  | **Name.** The trait or action's name: Spellcasting, Innate Spellcasting. |
| `header` | entries |  | **Header.** Text before the spell lists. |
| `footer` | entries |  | **Footer.** Text after the spell lists. |
| `ability` | string |  | **Ability.** The spellcasting ability. One of: `str` Strength, `dex` Dexterity, `con` Constitution, `int` Intelligence, `wis` Wisdom, `cha` Charisma. |
| `displayAs` | string |  | **Section.** Where a 2024 stat block prints it; empty for traits. One of: `action`, `bonus`, `reaction`, `legendary`. |
| `hidden` | []string |  | **Hidden lists.** Spell lists not printed (5etools keys: will, ritual, …). |
| `will` | []markup |  | **At will.** At-will spells, as {@spell} tags. |
| `ritual` | []markup |  | **Rituals.** Ritual-only spells, as {@spell} tags. |
| `uses` | []object |  | **Limited uses.** Spells usable a number of times, e.g. 3/day each. |
| `uses[].freq` | string | yes | **Frequency.** How the uses come back. Usually: `daily`, `rest`, `restLong`, `recharge`, `legendary`, `charges`, `weekly`, `monthly`, `yearly`. |
| `uses[].key` | string | yes | **Uses.** How many: "1", or "1e" for each. |
| `uses[].spells` | []markup |  | **Spells.** The spells, as {@spell} tags. |
| `levels` | []object |  | **By level.** Spells by spell level, with slots. |
| `levels[].level` | int |  | **Level.** The spell level; 0 for cantrips. 0–9. |
| `levels[].slots` | int |  | **Slots.** Spell slots at that level. |
| `levels[].lower` | int |  | **Lowest level.** For "1st–5th level" groups, the lowest level. 0–9. |
| `levels[].spells` | []markup |  | **Spells.** The spells, as {@spell} tags. |

#### node "statblock" (entries.Statblock)

| Field | Type |
|---|---|
| `tag` | string |
| `name` | string |
| `source` | string |

#### node "table" (entries.Table)

| Field | Type |
|---|---|
| `caption` | string |
| `colLabels` | []string |
| `colStyles` | []string |
| `rows` | []entries |
| `footnotes` | entries |

#### node "unknown" (entries.Unknown)

| Field | Type |
|---|---|
| `type` | string |
| `raw` | string |
<!-- end generated:fields -->

## Entries

Card text is a list of **nodes**: the `entries` type above.
- **Text nodes** are JSON strings that may contain markup. They're most of the text.
- **Every other node** is an object whose `"t"` member names its type, with the fields listed above
  under `node "…"`.

```json
["Some text.", {"t":"entries","name":"Nimble Escape","children":["The goblin can take the {@action Disengage} …"]}]
```

| `t` | Node | Use |
|---|---|---|
| `entries` | `Entries` | A container with an optional name: a named trait ("Nimble Escape. …") or a sub-section. `style`: 0 plain, 1 section, 2 inline, 3 options (`count` to choose), 4 variant inner, 5 variant sub. |
| `inset` | `Inset` | A boxed sidebar. `style`: 0 sidebar, 1 read-aloud text, 2 variant rule. |
| `quote` | `Quote` | A quotation, with `by` and `from`. |
| `list` | `List` | A list; items are usually text or `item` nodes. `style` is a 5etools list style ("" for bullets). |
| `item` | `ListItem` | A named list item; `sub` for a nested one. |
| `table` | `Table` | Caption, column labels and styles, rows of cells (any node), footnotes. |
| `cell` | `RollCell` | A table cell keyed by a die roll, `min`–`max`. |
| `dice` | `Dice` | A dice expression in a cell: terms of `n` d `f` + `m`. |
| `bonus` | `Bonus` | A numeric bonus in a cell; `speed` for "+10 ft.". |
| `ref` | `RefEntry` | Another entry's content embedded by reference: a class feature, subclass feature, optional feature or feat. `target` is the tag's pipe-separated ref. |
| `statblock` | `Statblock` | Another entry's stat block, by kind tag, name and source. |
| `spells` | `Spellcasting` | A spellcasting block: at will, per day or rest (`uses`), and by level with slots (`levels`). |
| `formula` | `AbilityFormula` | A computed line, e.g. spell save DC = 8 + proficiency bonus + Wisdom modifier. |
| `image` | `Image` | A picture, shown as a placeholder. |
| `link` | `Link` | A hyperlink. |
| `hr` | `Rule` | A horizontal rule. |
| `unknown` | `Unknown` | A node from the source data the app doesn't model, kept as raw JSON. |

## Text form

Editing card text needs a plain text form of an entries tree: the editor's text areas,
`$EDITOR`, and export. `entries.Print` writes it, and `entries.Parse` reads it back, with problems at
a line. It looks like Markdown, and the markup stays as it is.

```
The goblin is small and sly.                    a paragraph (a text node)

**Nimble Escape.** The goblin can take the …    a named entry; its first text follows the name
  Further children are indented two spaces.

- a list item
- **Named Item.** a list item with a name
-- **Sub Item.** a nested item (itemSub)
-                                               a bare dash: the item is the block below
  ::: inset Sidebar

| d6 | Trinket |                                a table: labels, then a separator row
|-- col-2 text-center --|-- col-10 --|          with each column's style (--- for none)
| {=roll 1-3} | A {@item dagger\|phb}… |        cells: text, {=roll 1-3}, {=roll 4 pad},
| {=roll 4-6} | {=dice 1d6+2} |                 {=dice 1d6+2 -1}, {=bonus +2}, {=bonus +10 ft}
^ A footnote.                                   footnotes follow the rows

---                                             a horizontal rule
```

- **Separating blocks:** blocks are separated by blank lines. A blank line also ends a list, so two
  lists in a row stay two lists.
- **Escapes:**
  - text that would read as syntax (starting with `- `, `**`, `::: `, `|`, `{=`, `^ ` or `\`) is
    written with a leading `\`;
  - in a table cell, a `|` outside a tag is written `\|`.
- **Directives:** other containers are a line `::: kind key=value … Name`, followed by their
  indented children. Values with spaces are JSON strings.

  | Directive | Node |
  |---|---|
  | `entries`, `section`, `inline`, `options count=N`, `variant-inner`, `variant-sub` | `Entries` of that style (`entries` for one without a name) |
  | `inset`, `readaloud`, `variant` | `Inset` of that style |
  | `quote by=… from=…` | `Quote` |
  | `list style=… columns=N Name` | `List` with a name or style; its items are indented |
  | `item`, `subitem` | a `ListItem` outside a list |
  | `table Caption` | a `Table` with a caption; its rows are indented |
  | `statblock tag=… source=… Name`, `image href=… title=… credit=…`, `link href=… Text`, `formula attributes=wis attack=true Name` | those nodes; no children |

- **JSON fallback:** anything the syntax can't express exactly is one line of JSON: `{=json {"t":…}}`
  (`- {=json …}` as a list item). So `Parse(Print(n))` always gives `n` back.
  - The fallback covers spellcasting blocks, nodes the source data doesn't model, and cells that
    hold whole entries.
  - Across the official packs, 59 of 162,894 nodes (0.04%) use it: 39 entries in table cells (the
    Essentials Kit sidekick tables), 12 spellcasting blocks, 5 tables, 2 list items and 1 unknown
    node.

## Markup

Text nodes and other text fields carry inline markup: `{@tag text}`.
- **Arguments:** the text splits on `|` into arguments.
- **Nesting:** tags nest (`{@b {@spell fireball}}`), and unbalanced braces are kept as literal text.
- **Unknown tags** show their first argument.

**Links** name an entry: `{@tag name|source|display}`.
- **Source:** an empty source means the kind's default source (see Kinds).
- **Display:** the display text replaces the name.
- **Case:** names and sources are matched without regard to case.
- **`{@item}`** also finds base items and magic variants (`model.LinkKinds`).
- **Composite refs** take more arguments:
  - `{@classFeature name|class|classSource|level|source|display}`
  - `{@subclassFeature name|class|classSource|subclassShortName|subclassSource|level|source|display}`
  - `{@subclass shortName|class|classSource|source|display}`
- **`{@itemProperty}`** takes the property's abbreviation (`V` for Versatile, …).

**Mechanics** render game notation, e.g. `{@damage 2d6}` as "2d6", `{@hit 5}` as "+5", `{@dc 15}` as
"DC 15", `{@recharge 5}` as "(Recharge 5–6)", and `{@atk mw}` as "Melee Weapon Attack:".

**Styles** format text: `{@b bold}`, `{@i italic}`, `{@note …}`, and the like.

<!-- generated:tags -->
**Style** (25): `b`, `bold`, `code`, `color`, `font`, `footnote`, `help`, `highlight`, `i`, `italic`, `kbd`, `note`, `s`, `s2`, `strike`, `strikeDouble`, `style`, `sub`, `sup`, `tip`, `u`, `u2`, `underline`, `underlineDouble`, `unit`.

**Mechanic** (29): `ability`, `actResponse`, `actSave`, `actSaveFail`, `actSaveFailBy`, `actSaveSuccess`, `actSaveSuccessOrFail`, `actTrigger`, `atk`, `atkr`, `autodice`, `chance`, `coinflip`, `d20`, `damage`, `dc`, `dcYourSpellSave`, `dice`, `h`, `hit`, `hitYourSpellAttack`, `hom`, `initiative`, `m`, `recharge`, `savingThrow`, `scaledamage`, `scaledice`, `skillCheck`.

**Links to entries** (24): `action`, `background`, `class`, `classFeature`, `condition`, `creature`, `disease`, `encounter`, `encounterTable`, `feat`, `item`, `itemMastery`, `itemProperty`, `legroup`, `lootTable`, `optfeature`, `race`, `sense`, `skill`, `spell`, `status`, `subclass`, `subclassFeature`, `variantrule`.

**Links shown as text** (26): `5etools`, `adventure`, `area`, `book`, `boon`, `card`, `charoption`, `cite`, `cult`, `deck`, `deity`, `facility`, `filter`, `hazard`, `homebrew`, `language`, `link`, `object`, `psionic`, `quickref`, `recipe`, `reward`, `table`, `trap`, `vehicle`, `vehupgrade`.
<!-- end generated:tags -->
