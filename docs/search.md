# Search

`/` filters the list of any screen as you type.

Type a name; anything of the form `key:value` is a filter. Name matching is fuzzy and checks every
name and alias of every version of a thing. Results are
ranked: exact name, then the name's start, then a word's start or initials (`ard` → Adult Red Dragon),
then fuzzy matches (`beholdr`). Text filters match the start of a value (`type:fight` finds fighting
styles); double quotes group words (`type:"fighting style"`).

| Filter | Meaning |
|---|---|
| `kind:monster` / `k:spell` | Kind of entity (`mon`, `leg`, `rule`, `cond` and plurals also work) |
| `ed:2014` / `ed:2024` | Rules edition |
| `src:MM` | Source; an anthology or boxed set (`src:TftYP`) includes its parts |
| `is:legendary` | A flag: `npc`, `named`, `legendary`, `mythic`, `spellcaster`, `swarm`, `summon`, `sidekick`, `variant` |
| `cr:1/4` | Any facet equal to a value. Numbers compare as numbers (`cr:1` is not 1/4 or 10); text matches by prefix (`type:mon` → monstrosity) |
| `cr:>5`, `cr:<=1/2`, `cr:1-4` | Comparisons and ranges on numeric facets |
| `type:fey,fiend` | Any of several values |
| `type:!undead`, `-type:undead` | Negation |
| `#curse`, `-#curse` | Your own tags on homebrew entries (or not); tags may hold colons, `#setting:eberron` |

Filters choose which version is shown. With `ed:2014`, the medusa group shows Medusa (MM) rather than
Medusa (XMM).

Each screen has facets of its own, below. `?` on a screen lists them too.

## Monsters

Facets: `cr`, `size` (`sz`; T S M L H G), `type`, `tag`, `align` (`al`; L N C G E U A),
`env`, and `flag` (`is`).

**Monster templates:** the 2014 Monster Manual's Shadow Dragon, Dracolich, Half-Dragon and Spore
Servant templates are listed in `:monsters` with type "template" (`type:template` lists them all).
They modify a stat block you already have. Each card links to the book's sample creature and to the
2025 stand-alone stat block. Those creatures link back with "Template:" or "Related template:".

## Encounters, encounter tables and loot tables

**Encounters** (`:encounters`): `location` (`loc`; any word of it, `loc:cave`), `level`, `difficulty`
(yours, or else the calculated one: `difficulty:high`), `rules` (only where you chose them; `ed:2014` finds
all that follow 2014) and `has` (`has:goblin`).

**Encounter tables** (`:tables`): `level` (any level the table covers), `env` (`env:forest`,
`env:planar`) and `has`, a creature in it by any word of its name (`has:goblin`, `has:"red dragon"`).

**Loot tables** (`:loot`): `group` (`hoard`, `individual`, `magic items`, `gems`, `art objects`,
`trinkets`, `other`; `group:magic` will do), `cr` (any challenge rating the table is for, `cr:7`; "17+"
runs to 30), `level`, and `has`, an item in it (`has:"bag of holding"`).

## Spells

Facets: `level` (`lvl`; 0 = cantrip), `school` (`school:evo`), `class` and `subclass`
(`class:wizard`, `subclass:lore`), `time` (action, bonus, reaction, minute, hour), `range` (ranged,
self, touch, sight, cone, …), `comp` (v, s, m, r, costly, consumed), `damage`, `save`, `condition`,
and `flag` (`is:ritual`, `is:conc`, `is:scaling`, `is:attack`). For example `/lvl:3 class:wizard` or
`/is:ritual school:div`. In the list, `R` marks rituals and `C` concentration.

## Items

Facets:
- `rarity` (`rarity:very`, `rarity:legendary`; `none` for mundane gear).
- `type`: `type:weapon`, `type:armor`, `type:wondrous`, `type:martial`, `type:potion`, …
- `attune`: `no`, `required`, `optional` or `by` (attunement by a class or creature).
- `magic`: `magic` or `mundane`.
- `damage` (weapon damage type), plus `value` (gp) and `weight` (lb), which compare as numbers
  (`value:<50`).
- `flag` (`is:attune`, `is:magic`, `is:group`, `is:variant`, `is:sentient`, `is:cursed`).

For example `/rarity:legendary type:weapon` or `/is:attune rarity:very`. In the list, `A` marks items
that require attunement and `a` optional attunement.

The items context also lists generic magic variants ("+1 Weapon"), each with the base items it
applies to, and the item properties and weapon masteries that item cards link to. Every specific
magic item ("+1 Longsword", "Flame Tongue Greatsword") has a card of its own, with the base item's
damage, properties and weight.

## Feats

Facets:
- `category` (`cat`): `origin`, `general`, `fighting style`, `epic boon`, `dragonmark`, `dark gift`,
  or `other` for 2014 feats.
- `level`: the level prerequisite, as a number (`level:<=4`); feats without one have no level.
- `requires`: what the prerequisites involve: `none`, `level`, `ability`, `species`, `feat`,
  `background`, `proficiency`, `spellcasting`, `feature`, `campaign`, `category`, `other`.
- `ability`: abilities the feat can increase (`ability:str`).
- `prereq`: the short prerequisite text shown in the list (`prereq:elf`).
- `flag` (`is:repeatable`).

For example `/cat:general ability:dex level:4` or `/requires:none ed:2024`.

## Species

`:species` lists races and species, with each 2014 subrace as its own entry ("Elf (High)", the
elf's traits merged in) and the race itself listing its subraces. Facets:
- `size` (`small`, `medium`), `speed` (walking, in feet), `darkvision` (range), `type` (creature type).
- `ability`: abilities a 2014 race increases (`ability:dex`); 2024 species leave that to backgrounds.
- `resist`: damage types it resists or chooses from (`resist:fire`).
- `flag`: `fly`, `swim`, `climb`, `burrow`, `darkvision`, `lineage`, `base` (a race with subraces),
  `subrace` (`is:fly`).

## Backgrounds

Facets: `skill` (`skill:stealth`), `tool` (`tool:"thieves' tools"`, or `any gaming
set`), `feat` (the 2024 origin feat, `feat:alert`) and `ability` (abilities a 2024 background can
increase). The list shows each background's skills and, for 2024 ones, its feat.

## Options

Facets: `type` (`invocation`, `maneuver`, `metamagic`, `infusion`,
`arcane shot`, `fighting style`, `elemental discipline`, `pact boon`, `rune`, `renown perk`), `class`
(whose feature it is, or whose level the prerequisite names), `level` (the level prerequisite; options
without one count as level 1) and `consumes` (`superiority die`, `sorcery point`, `arcane shot`). For
example, what a 5th-level warlock can take: `/type:invocation level:<=5`.

## Conditions and rules

`:conditions` and `:rules` list several kinds; `k:` narrows to one
(`k:disease`, `k:action`, `k:skill`) and `-k:` drops one (`-k:rule`). Rules facets: `time` for actions
(`action`, `bonus`, `reaction`, `free`, `varies`), `ability` for skills (`ability:dex`) and
`ruletype` for variant rules (`core`, `optional`, `variant`).
