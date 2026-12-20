// Package body defines the typed entity bodies stored in packs. They are the
// contract between the builder (which fills them from 5etools data) and the
// renderers (which lay them out). Bodies are encoded as JSON; field names
// are short and empty fields are omitted to keep packs small.
package body

import (
	"regexp"
	"strings"

	"tntui/internal/entries"
	"tntui/internal/model"
)

// Monster is a creature stat block.
type Monster struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`

	// ShortName is how the text refers to the creature ("the goblin",
	// "Strahd"); ShortNameTitle is the sentence-start form ("The goblin").
	ShortName      string `json:"short,omitempty"`
	ShortNameTitle string `json:"shortTitle,omitempty"`

	Size      []string     `json:"size,omitempty"` // "T", "S", "M", "L", "H", "G"
	SizeNote  string       `json:"sizeNote,omitempty"`
	Type      CreatureType `json:"type"`
	Alignment []Alignment  `json:"align,omitempty"`
	// AlignmentPrefix is printed before the alignment, e.g. "Typically ".
	AlignmentPrefix string `json:"alignPrefix,omitempty"`

	AC         []ArmorClass `json:"ac,omitempty"`
	HP         HitPoints    `json:"hp"`
	Speed      []Speed      `json:"speed,omitempty"`
	SpeedNote  string       `json:"speedNote,omitempty"` // e.g. "(DM's choice)" for a choice of modes
	Initiative *Initiative  `json:"init,omitempty"`      // 2024 stat blocks

	Abilities [6]AbilityScore `json:"abilities"` // STR, DEX, CON, INT, WIS, CHA
	Saves     []Bonus         `json:"saves,omitempty"`
	Skills    []Bonus         `json:"skills,omitempty"`
	// SkillsOneOf are "one of the following" skill groups.
	SkillsOneOf  [][]Bonus `json:"skillsOneOf,omitempty"`
	SkillSpecial string    `json:"skillSpecial,omitempty"`

	Senses  []string `json:"senses,omitempty"`
	Passive string   `json:"passive,omitempty"`

	Resist          []DamageMod `json:"resist,omitempty"`
	Immune          []DamageMod `json:"immune,omitempty"`
	Vulnerable      []DamageMod `json:"vuln,omitempty"`
	ConditionImmune []DamageMod `json:"condImmune,omitempty"`

	Languages []string         `json:"langs,omitempty"`
	CR        *ChallengeRating `json:"cr,omitempty"`
	PBNote    string           `json:"pbNote,omitempty"`
	Gear      []Gear           `json:"gear,omitempty"`     // 2024
	Treasure  []string         `json:"treasure,omitempty"` // 2024 treasure themes

	Traits    entries.Nodes `json:"traits,omitempty"`
	Actions   entries.Nodes `json:"actions,omitempty"`
	Bonus     entries.Nodes `json:"bonus,omitempty"`
	Reactions entries.Nodes `json:"reactions,omitempty"`
	Legendary entries.Nodes `json:"legendary,omitempty"`
	Mythic    entries.Nodes `json:"mythic,omitempty"`

	// Section intros that replace the default text, when present.
	ActionHeader    entries.Nodes `json:"actionHeader,omitempty"`
	BonusHeader     entries.Nodes `json:"bonusHeader,omitempty"`
	ReactionHeader  entries.Nodes `json:"reactionHeader,omitempty"`
	LegendaryHeader entries.Nodes `json:"legendaryHeader,omitempty"`
	MythicHeader    entries.Nodes `json:"mythicHeader,omitempty"`
	// LegendaryActions is the number of legendary actions when not 3;
	// LegendaryActionsLair is the number while in the lair (2024).
	LegendaryActions     int `json:"legActions,omitempty"`
	LegendaryActionsLair int `json:"legActionsLair,omitempty"`

	// Spellcasting blocks. DisplayAs says which section a 2024 stat block
	// prints each one in ("" = traits).
	Spellcasting   []entries.Spellcasting `json:"spellcasting,omitempty"`
	LegendaryGroup *model.Ref             `json:"legendaryGroup,omitempty"`
	// Variants are the "Variant: ..." boxes printed after the stat block.
	Variants entries.Nodes `json:"variants,omitempty"`

	IsNPC      bool `json:"npc,omitempty"`
	IsNamed    bool `json:"named,omitempty"`
	IsFamiliar bool `json:"familiar,omitempty"`

	SummonedBySpell      string `json:"summonedBySpell,omitempty"` // "Summon Beast|TCE"
	SummonedBySpellLevel int    `json:"summonedBySpellLevel,omitempty"`
	SummonedByClass      string `json:"summonedByClass,omitempty"`

	// Templates are the monster templates applied by the data, as
	// "Name|Source" (e.g. "Drow|PHB").
	Templates []string `json:"templates,omitempty"`

	// For search and filters (T63).
	Aliases      []string `json:"aliases,omitempty"`
	Environments []string `json:"env,omitempty"` // "forest", "underdark", …

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// CreatureType is e.g. "humanoid (goblinoid)" or "swarm of Tiny beasts".
type CreatureType struct {
	Type   string    `json:"type,omitempty"`
	Choose []string  `json:"choose,omitempty"` // "celestial, fey, or fiend"
	Tags   []TypeTag `json:"tags,omitempty"`
	// SwarmSize is the size of the swarm's members.
	SwarmSize string `json:"swarmSize,omitempty"`
	Note      string `json:"note,omitempty"`
	// Sidekick fields (Essentials Kit / TCE sidekicks).
	SidekickType   string    `json:"sidekick,omitempty"`
	SidekickTags   []TypeTag `json:"sidekickTags,omitempty"`
	SidekickHidden bool      `json:"sidekickHidden,omitempty"`
}

// TypeTag is a type tag such as "goblinoid", optionally with a prefix
// ("Hill dwarf"). A hidden prefix is used only for filtering.
type TypeTag struct {
	Tag          string `json:"tag"`
	Prefix       string `json:"prefix,omitempty"`
	PrefixHidden bool   `json:"prefixHidden,omitempty"`
}

// Alignment is one alignment option. Codes are 5etools abbreviations: L, N,
// C, G, E, U (unaligned), A (any), NX/NY (neutral on one axis).
type Alignment struct {
	Codes   []string `json:"codes,omitempty"`
	Chance  int      `json:"chance,omitempty"` // percent
	Note    string   `json:"note,omitempty"`
	Special string   `json:"special,omitempty"` // free text instead of codes
}

// ArmorClass is one AC value, e.g. 15 (natural armor) or 18 with mage armor.
type ArmorClass struct {
	AC        int      `json:"ac,omitempty"`
	From      []string `json:"from,omitempty"`
	Condition string   `json:"cond,omitempty"`
	Braces    bool     `json:"braces,omitempty"` // print the condition in parentheses
	Special   string   `json:"special,omitempty"`
}

// HitPoints is an average with its formula, or special text.
type HitPoints struct {
	Average     int    `json:"avg,omitempty"`
	Formula     string `json:"formula,omitempty"`
	Special     string `json:"special,omitempty"`
	IsTemporary bool   `json:"temp,omitempty"`
}

// Speed is one movement mode. Modes are in print order: walk, burrow,
// climb, fly, swim. Alternate speeds (another form) follow with Alternate
// set.
type Speed struct {
	Mode      string `json:"mode"`
	Number    int    `json:"n,omitempty"`
	Condition string `json:"cond,omitempty"`
	Hover     bool   `json:"hover,omitempty"`
	Alternate bool   `json:"alt,omitempty"`
	// Choose lists modes the DM picks from (Mode is "choose").
	Choose []string `json:"choose,omitempty"`
}

// Initiative is a 2024 initiative modifier source.
type Initiative struct {
	Value         *int   `json:"value,omitempty"`       // explicit modifier
	Proficiency   int    `json:"proficiency,omitempty"` // multiples of PB added
	AdvantageMode string `json:"adv,omitempty"`         // "adv" or "dis"
}

// AbilityScore is a score, or special text for creatures without one.
type AbilityScore struct {
	Score   int    `json:"score,omitempty"`
	Special string `json:"special,omitempty"`
}

// Bonus is a named modifier such as a save or skill ("dex", "+5").
type Bonus struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// DamageMod is one item of a resistance, immunity, vulnerability or
// condition-immunity list: a plain type, special text, or a nested list
// with notes ("bludgeoning, piercing, and slashing from nonmagical
// attacks").
type DamageMod struct {
	Type    string      `json:"type,omitempty"`
	Special string      `json:"special,omitempty"`
	PreNote string      `json:"pre,omitempty"`
	Note    string      `json:"note,omitempty"`
	Cond    bool        `json:"cond,omitempty"`
	List    []DamageMod `json:"list,omitempty"`
}

// ChallengeRating is a CR with optional lair and coven ratings and XP
// overrides.
type ChallengeRating struct {
	CR     string `json:"cr"`
	Lair   string `json:"lair,omitempty"`
	Coven  string `json:"coven,omitempty"`
	XP     int    `json:"xp,omitempty"`
	XPLair int    `json:"xpLair,omitempty"`
}

// Gear is an item a 2024 stat block lists as gear.
type Gear struct {
	Item        string `json:"item"` // "dagger|xphb"
	Quantity    int    `json:"qty,omitempty"`
	DisplayName string `json:"display,omitempty"`
}

// LegendaryGroup is a creature's lair actions, regional effects and mythic
// encounter text.
type LegendaryGroup struct {
	Name            string        `json:"name"`
	Source          string        `json:"source"`
	Page            int           `json:"page,omitempty"`
	LairActions     entries.Nodes `json:"lair,omitempty"`
	RegionalEffects entries.Nodes `json:"regional,omitempty"`
	MythicEncounter entries.Nodes `json:"mythic,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// DefaultShortName is how a monster's text refers to it when its data
// doesn't say (Renderer.monster.getShortName): "the goblin" for a
// generic creature, the first word for a named one ("Strahd"); "the
// dragon" for an "Adult Red Dragon". title gives the sentence-start form.
func DefaultShortName(name string, named, title bool) string {
	prefix := ""
	if !named {
		prefix = "the "
		if title {
			prefix = "The "
		}
	}
	base, _, _ := strings.Cut(name, ",")
	out := dragonAgeRE.ReplaceAllString(base, "$1")
	if named {
		out, _, _ = strings.Cut(out, " ")
	} else {
		out = strings.ToLower(out)
	}
	return prefix + out
}

var dragonAgeRE = regexp.MustCompile(`(?i)(?:adult|ancient|young) \w+ (dragon|dracolich)`)
