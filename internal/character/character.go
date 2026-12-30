// Package character holds player characters: the file one is kept in, the
// check that says whether this copy of tntui can show it in full, the
// numbers worked out from it, and what changes in play.
//
// A file records choices ("Fighter|XPHB", level 5), not results: hit
// points, armor class and the rest are worked out from the packs each time
// (Compute). What the packs only say in prose can be put in by hand, with
// Bonuses and Overrides.
package character

import (
	"slices"
	"strings"

	"tntui/internal/model"
)

// Abilities are the six ability codes, in stat block order.
var Abilities = [6]string{"str", "dex", "con", "int", "wis", "cha"}

// AbilityNames are their names.
var AbilityNames = [6]string{"Strength", "Dexterity", "Constitution", "Intelligence", "Wisdom", "Charisma"}

// Indexes into Scores.
const (
	Str = iota
	Dex
	Con
	Int
	Wis
	Cha
)

// Skills are the skills and the ability each uses.
var Skills = []struct {
	Name    string
	Ability int
}{
	{"Acrobatics", Dex}, {"Animal Handling", Wis}, {"Arcana", Int}, {"Athletics", Str}, {"Deception", Cha},
	{"History", Int}, {"Insight", Wis}, {"Intimidation", Cha}, {"Investigation", Int}, {"Medicine", Wis},
	{"Nature", Int}, {"Perception", Wis}, {"Performance", Cha}, {"Persuasion", Cha}, {"Religion", Int},
	{"Sleight of Hand", Dex}, {"Stealth", Dex}, {"Survival", Wis},
}

// Character is a character file. The fields down to Sources are its
// header: enough to list the character and to tell what it needs, without
// any pack.
type Character struct {
	Format  string   `yaml:"format"`            // FormatName
	Version int      `yaml:"version"`           // of the format: FormatVersion
	Name    string   `yaml:"name"`              //
	Summary string   `yaml:"summary,omitempty"` // "Dwarf Fighter 5"; written by Save, for people
	Level   int      `yaml:"level"`             // of all classes; written by Save
	Rules   string   `yaml:"rules"`             // "2014" or "2024"
	Sources []Source `yaml:"sources,omitempty"` // the books it uses; written by Save

	Player    string `yaml:"player,omitempty"`
	Alignment string `yaml:"alignment,omitempty"`

	// References are "Name|SOURCE", as in card text.
	Species    string  `yaml:"species,omitempty"`
	Background string  `yaml:"background,omitempty"`
	Classes    []Class `yaml:"classes,omitempty"` // the first is the one started in

	Abilities Scores `yaml:"abilities"` // as rolled or bought
	Origin    Scores `yaml:"origin-increases,omitempty"`
	Increases Scores `yaml:"level-increases,omitempty"` // from feats and levels

	Skills        []string      `yaml:"skills,omitempty,flow"`
	Expertise     []string      `yaml:"expertise,omitempty,flow"`
	Saves         []string      `yaml:"saves,omitempty,flow"` // besides the class's: "wis"
	Proficiencies Proficiencies `yaml:"proficiencies,omitempty"`

	Feats   []string `yaml:"feats,omitempty"`
	Options []string `yaml:"options,omitempty"` // invocations, maneuvers, …
	// Choices are what was picked in features that offer something else,
	// by Choice.ID: "Cleric/Divine Order": [Protector].
	Choices   map[string][]string `yaml:"choices,omitempty,flow"`
	Spells    []Spell             `yaml:"spells,omitempty"`
	Equipment []Item              `yaml:"equipment,omitempty"`
	Coins     Coins               `yaml:"coins,omitempty"`
	// Started names the class and background whose starting equipment was
	// added, so it isn't offered as new.
	Started []string `yaml:"starting-equipment-of,omitempty,flow"`

	Companions []Companion `yaml:"companions,omitempty"`

	// Bonuses are added to what's worked out, Overrides replace it. Keys
	// are listed in Adjustable.
	Bonuses   map[string]int `yaml:"bonuses,omitempty"`
	Overrides map[string]int `yaml:"overrides,omitempty"`
	Counters  []Counter      `yaml:"counters,omitempty"` // limited uses the packs don't give as numbers

	Notes string `yaml:"notes,omitempty"`

	Play Play `yaml:"play,omitempty"`

	// Extra keeps top-level keys this version doesn't know, so saving
	// doesn't lose them.
	Extra map[string]any `yaml:",inline"`
}

// Source is a book the character uses.
type Source struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name,omitempty"`
	Homebrew bool   `yaml:"homebrew,omitempty"`
}

// Class is a class the character has levels in. HitDie is kept so hit
// points can be worked out without the class's book.
type Class struct {
	Class    string `yaml:"class"`
	Subclass string `yaml:"subclass,omitempty"` // "Champion|XPHB"
	Level    int    `yaml:"level"`
	HitDie   int    `yaml:"hit-die,omitempty"`
	// HP is what was rolled at each level of this class; 0, or a level
	// past the end, is the average (all of the die at character level 1).
	HP []int `yaml:"hp-rolls,omitempty,flow"`
}

// Spell is a spell known. Unprepared marks one that is known (in a
// spellbook) but not ready to cast.
type Spell struct {
	Spell      string `yaml:"spell"`
	Unprepared bool   `yaml:"unprepared,omitempty"`
}

// Item is something carried: an item of the packs, or anything, by Name.
type Item struct {
	Item     string `yaml:"item,omitempty"`
	Name     string `yaml:"name,omitempty"`
	Count    int    `yaml:"count,omitempty"` // 0 is 1
	Equipped bool   `yaml:"equipped,omitempty"`
	Attuned  bool   `yaml:"attuned,omitempty"`
}

// Label is the item's name.
func (it Item) Label() string {
	if it.Name != "" {
		return it.Name
	}
	return RefName(it.Item)
}

// Quantity is how many there are.
func (it Item) Quantity() int { return max(it.Count, 1) }

// Proficiencies are those besides the ones the classes give.
type Proficiencies struct {
	Armor     []string `yaml:"armor,omitempty,flow"`
	Weapons   []string `yaml:"weapons,omitempty,flow"`
	Tools     []string `yaml:"tools,omitempty,flow"`
	Languages []string `yaml:"languages,omitempty,flow"`
}

// Coins are the money carried.
type Coins struct {
	CP int `yaml:"cp,omitempty"`
	SP int `yaml:"sp,omitempty"`
	EP int `yaml:"ep,omitempty"`
	GP int `yaml:"gp,omitempty"`
	PP int `yaml:"pp,omitempty"`
}

// Counter is a limited use the user added. Reset is one of the Reset
// constants.
type Counter struct {
	Name  string `yaml:"name"`
	Max   int    `yaml:"max"`
	Reset string `yaml:"reset"`
}

// Play is what changes at the table. It records what's been used up, so
// the zero value is a rested character.
type Play struct {
	Damage        int            `yaml:"damage,omitempty"`
	TempHP        int            `yaml:"temp-hp,omitempty"`
	HitDice       map[string]int `yaml:"hit-dice-used,omitempty,flow"`    // by die: "d10"
	Slots         map[int]int    `yaml:"spell-slots-used,omitempty,flow"` // by level
	PactSlots     int            `yaml:"pact-slots-used,omitempty"`
	Uses          map[string]int `yaml:"used,omitempty"` // by feature or counter
	DeathSuccess  int            `yaml:"death-successes,omitempty"`
	DeathFailure  int            `yaml:"death-failures,omitempty"`
	Conditions    []string       `yaml:"conditions,omitempty"`
	Active        []string       `yaml:"active,omitempty,flow"` // switched on: "Rage"
	Exhaustion    int            `yaml:"exhaustion,omitempty"`
	Inspiration   bool           `yaml:"inspiration,omitempty"`
	Concentrating string         `yaml:"concentrating-on,omitempty"`
	// Remembered is what scripts keep, by feature: "Barbarian/Relentless
	// Rage". Values are text, numbers, true and false.
	Remembered map[string]map[string]any `yaml:"remembered,omitempty"`
}

func (p *Play) isActive(name string) bool {
	return slices.ContainsFunc(p.Active, func(a string) bool { return strings.EqualFold(a, name) })
}

// Adjustable lists the keys of Bonuses and Overrides.
var Adjustable = []struct{ Key, Label string }{
	{"ac", "Armor Class"}, {"hp", "Hit point maximum"}, {"initiative", "Initiative"}, {"speed", "Speed"},
	{"saves", "Saving throws"}, {"passive-perception", "Passive Perception"},
	{"attack", "Weapon attacks"}, {"damage", "Weapon damage"}, {"spell-dc", "Spell save DC"}, {"spell-attack", "Spell attacks"},
}

// Edition is the rules it's made with.
func (c *Character) Edition() model.Edition {
	if c.Rules == "2014" {
		return model.EditionClassic
	}
	return model.EditionOne
}

// TotalLevel is the character's level: all its classes' together.
func (c *Character) TotalLevel() int {
	n := 0
	for _, cl := range c.Classes {
		n += cl.Level
	}
	return n
}

// Score is an ability's score with every increase.
func (c *Character) Score(a int) int { return c.Abilities[a] + c.Origin[a] + c.Increases[a] }

// Mod is an ability score's modifier.
func Mod(score int) int {
	if score < 10 {
		return (score - 11) / 2
	}
	return (score - 10) / 2
}

// RefName is the name in a "Name|SOURCE" reference.
func RefName(ref string) string {
	name, _, _ := strings.Cut(ref, "|")
	return name
}

// RefTo is the reference to write in a file for ref. Subclasses are kept
// without their class: "Champion|XPHB".
func RefTo(r model.Ref) string { return r.DisplayName() + "|" + r.Source }

// ref reads a reference; ok is false for an empty or broken one.
func ref(k model.Kind, s string) (model.Ref, bool) {
	r, err := model.ParseRef(k, s)
	return r, err == nil
}

// SubclassRef is the reference of a class's subclass.
func (cl Class) SubclassRef() (model.Ref, bool) {
	c, ok := ref(model.KindClass, cl.Class)
	s, ok2 := ref(model.KindSubclass, cl.Subclass)
	if !ok || !ok2 {
		return model.Ref{}, false
	}
	return model.SubclassRef(s.Name, c.Name, c.Source, s.Source), true
}

// Refs lists everything the character refers to in the packs.
func (c *Character) Refs() []model.Ref {
	var out []model.Ref
	add := func(k model.Kind, s string) {
		if r, ok := ref(k, s); ok && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	add(model.KindSpecies, c.Species)
	add(model.KindBackground, c.Background)
	for _, cl := range c.Classes {
		add(model.KindClass, cl.Class)
		if r, ok := cl.SubclassRef(); ok {
			out = append(out, r)
		}
	}
	for _, f := range c.Feats {
		add(model.KindFeat, f)
	}
	for _, o := range c.Options {
		add(model.KindOptionalFeature, o)
	}
	for _, s := range c.Spells {
		add(model.KindSpell, s.Spell)
	}
	for _, it := range c.Equipment {
		add(model.KindItem, it.Item)
	}
	for _, x := range c.Companions {
		add(model.KindMonster, x.Creature)
	}
	return out
}
