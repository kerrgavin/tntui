package character

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/markup"
)

// ClassRules is what a class's card says in text that a character needs as
// data. The packs keep a class's proficiencies as the lines its card shows
// (adapters.classSidebar), which are regular enough to read back.
type ClassRules struct {
	Saves []int
	// SkillCount skills are chosen from SkillFrom; none listed means any.
	SkillCount int
	SkillFrom  []string
	// Armor, Weapons and Tools are the lines, as plain text; "" for none.
	Armor, Weapons, Tools string
	// SubclassLevel is when the subclass is chosen, 0 if never.
	SubclassLevel int
}

var chooseRe = regexp.MustCompile(`(?i)choose (?:any )?(\d+|one|two|three|four|five|any)`)

var numberWords = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "any": 1}

// ReadClass reads a class's rules: those for a character's first class, or
// for one added by multiclassing.
func ReadClass(b *body.Class, first bool) ClassRules {
	var r ClassRules
	for _, f := range b.Features {
		if f.GainSubclass && (r.SubclassLevel == 0 || f.Level < r.SubclassLevel) {
			r.SubclassLevel = f.Level
		}
	}
	for _, n := range b.Sidebar {
		block, ok := n.(entries.Entries)
		if !ok || (block.Name == "Multiclassing") == first {
			continue
		}
		for _, c := range block.Children {
			t, ok := c.(entries.Text)
			if !ok {
				continue
			}
			raw := string(t)
			label, value, ok := strings.Cut(markup.Plain(raw), ":")
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			if strings.EqualFold(value, "none") {
				continue
			}
			switch label {
			case "Saving Throws", "Saving Throw Proficiencies":
				for i, a := range AbilityNames {
					if strings.Contains(value, a) {
						r.Saves = append(r.Saves, i)
					}
				}
			case "Skills", "Skill Proficiencies":
				if m := chooseRe.FindStringSubmatch(value); m != nil {
					if r.SkillCount = numberWords[strings.ToLower(m[1])]; r.SkillCount == 0 {
						r.SkillCount, _ = strconv.Atoi(m[1])
					}
				}
				for _, s := range Skills {
					if strings.Contains(value, s.Name) {
						r.SkillFrom = append(r.SkillFrom, s.Name)
					}
				}
			case "Armor", "Armor Training":
				r.Armor = value
			case "Weapons", "Weapon Proficiencies":
				r.Weapons = value
			case "Tools", "Tool Proficiencies":
				r.Tools = value
			}
		}
	}
	return r
}

// armorProficient reports whether the proficiency lines cover an armor type
// ("light", "medium", "heavy" or "shield").
func armorProficient(lines []string, kind string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		l = strings.ToLower(l)
		return strings.Contains(l, kind) || strings.Contains(l, "all armor") && kind != "shield"
	})
}

// weaponProficient reports whether the proficiency lines cover a weapon:
// its category, "martial weapons that have the Finesse or Light property",
// or the weapon itself ("longswords").
func weaponProficient(lines []string, it *body.Item) bool {
	name := strings.ToLower(it.Name + " " + markup.Plain(it.TypeLine))
	props := strings.ToLower(markup.Plain(it.Properties))
	is := func(cat string) bool {
		return slices.ContainsFunc(it.Types, func(t string) bool { return strings.Contains(t, cat) })
	}
	for _, l := range lines {
		l = strings.ToLower(l)
		if is("simple weapon") && strings.Contains(l, "simple") {
			return true
		}
		if at := strings.Index(l, "martial"); at >= 0 && is("martial weapon") {
			rest := l[at:]
			if strings.Contains(l, "melee") && !is("melee weapon") || strings.Contains(l, "ranged") && !is("ranged weapon") {
				continue
			}
			if !strings.Contains(rest, "propert") {
				return true
			}
			without := strings.Contains(rest, "don't have")
			any := false
			for _, p := range []string{"finesse", "light", "heavy", "reach", "thrown", "versatile", "two-handed"} {
				any = any || strings.Contains(rest, p) && hasProperty(props, p)
			}
			if any != without {
				return true
			}
			continue
		}
		for _, one := range strings.FieldsFunc(l, func(r rune) bool { return r == ',' || r == ';' }) {
			one = strings.TrimPrefix(strings.TrimSpace(one), "and ")
			one = strings.TrimSuffix(strings.TrimSuffix(one, "."), "s")
			if len(one) > 2 && !strings.Contains(one, "weapon") && strings.Contains(name, one) {
				return true
			}
		}
	}
	return false
}

func hasProperty(props, p string) bool {
	return slices.ContainsFunc(strings.Split(props, ","), func(s string) bool {
		return strings.HasPrefix(strings.TrimSpace(s), p)
	})
}

// column is a class table column's values as text, by level, for the first
// column whose label starts with one of names; nil if there's none.
func column(groups []body.ClassTableGroup, names ...string) func(level int) string {
	for _, g := range groups {
		for i, l := range g.ColLabels {
			l = strings.ToLower(markup.Plain(l))
			if !slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(l, strings.ToLower(n)) }) {
				continue
			}
			return func(level int) string {
				if level < 1 || level > len(g.Rows) || i >= len(g.Rows[level-1]) {
					return ""
				}
				return nodeText(g.Rows[level-1][i])
			}
		}
	}
	return nil
}

// columnInt is a column's number at a level, 0 for "—" or no column.
func columnInt(groups []body.ClassTableGroup, level int, names ...string) int {
	f := column(groups, names...)
	if f == nil {
		return 0
	}
	n, _ := strconv.Atoi(numberRe.FindString(f(level)))
	return n
}

var numberRe = regexp.MustCompile(`\d+`)

// nodeText is the plain text of a node and those under it.
func nodeText(n entries.Node) string {
	var b strings.Builder
	entries.Walk([]entries.Node{n}, func(n entries.Node) bool {
		if t, ok := n.(entries.Text); ok {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(markup.Plain(string(t)))
		} else if t, ok := n.(entries.Bonus); ok { // "+10 ft." in a class table
			fmt.Fprintf(&b, "%+d", t.Value)
		}
		return true
	})
	return b.String()
}

// Caster progressions: how many of a class's levels count for its slots.
// Alone, a half caster rounds up from the level it gets the feature; with
// other casters the levels add up, rounded down in 2014 and for
// third casters, and up for the 2024 half casters and artificers.
func casterLevel(kind string, level int, alone bool) int {
	up := func(d int) int { return (level + d - 1) / d }
	switch kind {
	case "full":
		return level
	case "artificer":
		return up(2)
	case "1/2":
		if !alone {
			return level / 2
		}
		if level < 2 {
			return 0
		}
		return up(2)
	case "1/3":
		if !alone {
			return level / 3
		}
		if level < 3 {
			return 0
		}
		return up(3)
	}
	return 0
}

// slotTable is the spell slots by level, for a full caster's level.
var slotTable = [21][9]int{
	{},
	{2}, {3}, {4, 2}, {4, 3}, {4, 3, 2}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2},
	{4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1},
	{4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1, 1},
	{4, 3, 3, 3, 3, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 2, 1, 1},
}

// pactSlots are a warlock's slots and their level.
func pactSlots(level int) (count, slot int) {
	switch {
	case level < 1:
		return 0, 0
	case level == 1:
		count = 1
	case level < 11:
		count = 2
	case level < 17:
		count = 3
	default:
		count = 4
	}
	return count, min((level+1)/2, 5)
}

// spellAbility is a class's spellcasting ability; -1 if it isn't known.
var spellAbilityRe = regexp.MustCompile(`(Strength|Dexterity|Constitution|Intelligence|Wisdom|Charisma) is (?:your|the) spellcasting ability`)

var spellAbilities = map[string]int{"artificer": Int, "bard": Cha, "cleric": Wis, "druid": Wis, "fighter": Int,
	"paladin": Cha, "ranger": Wis, "rogue": Int, "sorcerer": Cha, "warlock": Cha, "wizard": Int}
