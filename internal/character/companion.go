package character

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Companion is a creature that goes with the character: a familiar, a
// ranger's beast, a mount, a summoned spirit. Its numbers come from its
// stat block, worked out for the character where that says how.
type Companion struct {
	Creature string `yaml:"creature,omitempty"` // "Owl|XMM"; empty for one of no book
	Name     string `yaml:"name,omitempty"`
	Level    int    `yaml:"spell-level,omitempty"` // of the spell that summoned it
	HP       int    `yaml:"hp,omitempty"`          // its maximum, in place of the stat block's

	Damage     int      `yaml:"damage,omitempty"`
	TempHP     int      `yaml:"temp-hp,omitempty"`
	Conditions []string `yaml:"conditions,omitempty"`
}

// Label is what to call it.
func (c *Companion) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return RefName(c.Creature)
}

// CompanionSheet is a companion with its numbers.
type CompanionSheet struct {
	*Companion
	Ref   *model.Ref    // its stat block; nil if it isn't in the packs
	Body  *body.Monster // the same
	AC    string        // "" if it isn't known
	MaxHP int           // 0 if it isn't known
}

// Left is its hit points now.
func (c *CompanionSheet) Left() int { return max(c.MaxHP-c.Damage, 0) }

// Hurt takes n hit points, the temporary ones first; Heal gives n back.
func (c *CompanionSheet) Hurt(n int) {
	if n <= 0 || c.MaxHP == 0 {
		return
	}
	soaked := min(c.TempHP, n)
	c.TempHP -= soaked
	c.Damage = min(c.Damage+n-soaked, c.MaxHP)
}

// Heal gives back n hit points.
func (c *CompanionSheet) Heal(n int) {
	if n > 0 {
		c.Damage = max(min(c.Damage, c.MaxHP)-n, 0)
	}
}

func (s *Sheet) companions(cat *catalog.Catalog) {
	for i := range s.C.Companions {
		c := &s.C.Companions[i]
		x := &CompanionSheet{Companion: c, MaxHP: c.HP}
		s.Companions = append(s.Companions, x)
		r, ok := ref(model.KindMonster, c.Creature)
		if !ok {
			continue
		}
		m, ok := Lookup[body.Monster](cat, r)
		if !ok {
			continue
		}
		x.Ref, x.Body = &r, m
		level := max(c.Level, m.SummonedBySpellLevel)
		if len(m.AC) > 0 {
			if a := m.AC[0]; a.Special == "" {
				x.AC = strconv.Itoa(a.AC)
			} else if n, ok := s.scaled(a.Special, level); ok {
				x.AC = strconv.Itoa(n)
			}
		}
		if x.MaxHP == 0 {
			x.MaxHP = m.HP.Average
			if m.HP.Special != "" {
				x.MaxHP, _ = s.scaled(m.HP.Special, level)
			}
		}
	}
}

// How stat blocks word numbers that depend on whose creature it is.
var (
	asideRe    = regexp.MustCompile(`\([^()]*\)`)
	onlyRe     = regexp.MustCompile(`(?i)\(([^()]+?) only\)`)
	termRe     = regexp.MustCompile(`(?i) (?:\+|plus) `)
	aboveRe    = regexp.MustCompile(`(?i)^(\d+) for each spell level above (\d+)`)
	perLevelRe = regexp.MustCompile(`(?i)^(\d+) per spell level$`)
	castRe     = regexp.MustCompile(`(?i)^(?:the spell[’']s level|the level of the spell)$`)
	modRe      = regexp.MustCompile(`(?i)^your (\w+) modifier$`)
	timesRe    = regexp.MustCompile(`(?i)^(?:(\w+) times )?your (?:([a-z -]+) )?level$`)
	formRe     = regexp.MustCompile(`(?i)(\d+) \(([^()]+?) only\)`)
	numberOf   = map[string]int{"": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10}
)

// scaled works out a stat block's number, such as "5 + five times your
// ranger level" or "40 + 10 for each spell level above 4". ok is false for
// what it can't read. What's for one form only is left out: each form has a
// stat block of its own.
func (s *Sheet) scaled(text string, level int) (n int, ok bool) {
	text = asideRe.ReplaceAllStringFunc(text, func(p string) string {
		if onlyRe.MatchString(p) {
			return p
		}
		return ""
	})
	for _, t := range termRe.Split(text, -1) {
		t = strings.TrimSpace(t)
		num := func(s string) int { v, _ := strconv.Atoi(s); return v }
		if forms := formRe.FindAllStringSubmatch(t, -1); forms != nil {
			if len(forms) > 1 { // it has one of them
				return 0, false
			}
			continue
		}
		if v, err := strconv.Atoi(t); err == nil {
			n += v
		} else if m := aboveRe.FindStringSubmatch(t); m != nil {
			n += num(m[1]) * max(level-num(m[2]), 0)
		} else if m := perLevelRe.FindStringSubmatch(t); m != nil {
			n += num(m[1]) * level
		} else if castRe.MatchString(t) {
			n += level
		} else if strings.EqualFold(t, "PB") || strings.EqualFold(t, "your Proficiency Bonus") {
			n += s.PB
		} else if m := modRe.FindStringSubmatch(t); m != nil {
			i := slices.IndexFunc(AbilityNames[:], func(a string) bool { return strings.EqualFold(a, m[1]) })
			if i < 0 {
				return 0, false
			}
			n += s.Mods[i]
		} else if m := timesRe.FindStringSubmatch(t); m != nil {
			by, known := numberOf[strings.ToLower(m[1])]
			if v := num(m[1]); !known && v > 0 {
				by, known = v, true
			}
			if !known {
				return 0, false
			}
			n += by * s.levelIn(m[2])
		} else {
			return 0, false
		}
	}
	return n, true
}

// levelIn is the level in a class; the character's, without a name or for
// a class it hasn't got.
func (s *Sheet) levelIn(class string) int {
	for _, cl := range s.C.Classes {
		if strings.EqualFold(RefName(cl.Class), class) {
			return cl.Level
		}
	}
	return s.Level
}
