package encounter

import (
	"strconv"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Info is what's worked out about an encounter (T89): its rules, its XP
// and difficulty, and its creatures' names and values.
type Info struct {
	Rules model.Edition
	Result
	Creatures []Creature // one for each of the encounter's, in order
}

// Creature is a monster as an encounter lists it.
type Creature struct {
	Name  string
	Badge string // "MM'14"
	CR    string // "1/4"; "" if it has none
	XP    int
	Rated bool
	Found bool // its book is loaded
	// Treasure is its 2024 treasure themes: "arcana", "individual", …
	Treasure []string
}

// Rules is the ruleset e follows: the one it names, or else its source's.
func Rules(e *body.Encounter, source model.Edition) model.Edition {
	switch e.Rules {
	case "2014":
		return model.EditionClassic
	case "2024":
		return model.EditionOne
	}
	return source
}

// Monsters looks up the monsters encounters name, and keeps what it read.
type Monsters struct {
	cat  *catalog.Catalog
	seen map[catalog.EntityID]Creature
}

// NewMonsters returns a lookup in c.
func NewMonsters(c *catalog.Catalog) *Monsters {
	return &Monsters{cat: c, seen: map[catalog.EntityID]Creature{}}
}

// Creature describes the monster ref names.
func (m *Monsters) Creature(ref model.Ref) Creature {
	ref.Kind = model.KindMonster
	id, ok := m.cat.Linked(ref)
	if !ok {
		return Creature{Name: ref.Name, Badge: ref.Source}
	}
	if c, ok := m.seen[id]; ok {
		return c
	}
	row := &m.cat.Entity(id).Row
	c := Creature{Name: row.Name, Badge: m.cat.SourceBadge(row.Source), Found: true}
	var mon body.Monster
	if m.cat.Body(id, &mon) == nil {
		if mon.CR != nil {
			c.CR = mon.CR.CR
		}
		c.XP, c.Rated = MonsterXP(&mon)
		c.Treasure = mon.Treasure
	}
	m.seen[id] = c
	return c
}

// Info works out e, whose source follows the rules of an edition.
func (m *Monsters) Info(e *body.Encounter, source model.Edition) Info {
	info := Info{Rules: Rules(e, source)}
	var groups []Group
	for _, c := range e.Creatures {
		line := m.Creature(c.Monster)
		info.Creatures = append(info.Creatures, line)
		if c.Monster.Name != "" { // not chosen yet, in the editor
			groups = append(groups, Group{Name: line.Name, XP: line.XP, Rated: line.Rated, Count: c.Count})
		}
	}
	info.Result = Assess(info.Rules, e.Level, e.Characters, groups)
	return info
}

// Rating is e's difficulty: the user's, or else the calculated one.
func (i Info) Rating(e *body.Encounter) string {
	if e.Difficulty != "" {
		return e.Difficulty
	}
	return i.Difficulty
}

// BuiltFor is "4 characters of level 5", or "" without a level.
func BuiltFor(e *body.Encounter) string {
	if e.Level < 1 {
		return ""
	}
	n := e.Characters
	if n <= 0 {
		n = DefaultCharacters
	}
	if n == 1 {
		return "1 character of level " + strconv.Itoa(e.Level)
	}
	return strconv.Itoa(n) + " characters of level " + strconv.Itoa(e.Level)
}
