// Package encounter holds the rules for encounters (PLAN D25): XP and
// difficulty in both editions, and reading the creatures out of an
// encounter table's text.
package encounter

import (
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/model"
)

// DefaultCharacters is the party size when an encounter doesn't say.
const DefaultCharacters = 4

// Group is some number of one creature, for Assess.
type Group struct {
	Name  string
	XP    int
	Rated bool   // false if the creature has no XP value
	Count string // "3" or dice; "" is 1
}

// Result is an encounter's XP and difficulty.
type Result struct {
	XP       int // total, unadjusted
	Adjusted int // 2014: XP times Multiplier; 2024: XP
	// Multiplier is 2014's, for the number of monsters and characters; 1
	// in 2024.
	Multiplier float64
	Monsters   int
	// About says a count is dice, taken at its average.
	About bool
	// Difficulty is one of Labels, or "" without a level or any XP.
	Difficulty string
	// Uncounted names creatures without an XP value, or whose count can't
	// be read.
	Uncounted []string
}

// Labels are the difficulties of an edition's rules, easiest first. The
// first of 2014's and the last of 2024's are outside the books' own names:
// below easy, and over the high budget.
func Labels(ed model.Edition) []string {
	if ed == model.EditionOne {
		return []string{"low", "moderate", "high", "above high"}
	}
	return []string{"trivial", "easy", "medium", "hard", "deadly"}
}

// budget2024 is the XP Budget per Character table (XDMG 115): the most XP
// per character for a low, moderate and high encounter, by level.
var budget2024 = [21][3]int{1: {50, 75, 100}, {100, 150, 200}, {150, 225, 400}, {250, 375, 500}, {500, 750, 1100},
	{600, 1000, 1400}, {750, 1300, 1700}, {1000, 1700, 2100}, {1300, 2000, 2600}, {1600, 2300, 3100},
	{1900, 2900, 4100}, {2200, 3700, 4700}, {2600, 4200, 5400}, {2900, 4900, 6200}, {3300, 5400, 7800},
	{3800, 6100, 9800}, {4500, 7200, 11700}, {5000, 8700, 14200}, {5500, 10700, 17200}, {6400, 13200, 22000}}

// thresholds2014 is the XP Thresholds by Character Level table (DMG 82):
// the least adjusted XP per character for an easy, medium, hard and deadly
// encounter, by level.
var thresholds2014 = [21][4]int{1: {25, 50, 75, 100}, {50, 100, 150, 200}, {75, 150, 225, 400}, {125, 250, 375, 500},
	{250, 500, 750, 1100}, {300, 600, 900, 1400}, {350, 750, 1100, 1700}, {450, 900, 1400, 2100},
	{550, 1100, 1600, 2400}, {600, 1200, 1900, 2800}, {800, 1600, 2400, 3600}, {1000, 2000, 3000, 4500},
	{1100, 2200, 3400, 5100}, {1250, 2500, 3800, 5700}, {1400, 2800, 4300, 6400}, {1600, 3200, 4800, 7200},
	{2000, 3900, 5900, 8800}, {2100, 4200, 6300, 9500}, {2400, 4900, 7300, 10900}, {2800, 5700, 8500, 12700}}

// multipliers2014 are the encounter multipliers (DMG 82), with the steps a
// small or large party reaches at either end.
var multipliers2014 = []float64{0.5, 1, 1.5, 2, 2.5, 3, 4, 5}

// Assess totals the groups' XP and rates it, by ed's rules, for a number
// of characters of a level. Without a level it only gives XP.
func Assess(ed model.Edition, level, characters int, groups []Group) Result {
	if characters <= 0 {
		characters = DefaultCharacters
	}
	r := Result{Multiplier: 1}
	for _, g := range groups {
		n, dice, ok := Average(g.Count)
		if !ok || !g.Rated {
			r.Uncounted = append(r.Uncounted, g.Name)
			continue
		}
		r.About = r.About || dice
		r.Monsters += n
		r.XP += n * g.XP
	}
	if ed != model.EditionOne {
		r.Multiplier = multiplier2014(r.Monsters, characters)
	}
	r.Adjusted = int(float64(r.XP) * r.Multiplier)
	if level < 1 || level > 20 || r.XP == 0 {
		return r
	}
	labels := Labels(ed)
	if ed == model.EditionOne { // budgets are ceilings
		i := 0
		for i < 3 && r.XP > budget2024[level][i]*characters {
			i++
		}
		r.Difficulty = labels[i]
		return r
	}
	i := 0 // thresholds are floors
	for i < 4 && r.Adjusted >= thresholds2014[level][i]*characters {
		i++
	}
	r.Difficulty = labels[i]
	return r
}

func multiplier2014(monsters, characters int) float64 {
	step := 1
	switch {
	case monsters >= 15:
		step = 6
	case monsters >= 11:
		step = 5
	case monsters >= 7:
		step = 4
	case monsters >= 3:
		step = 3
	case monsters == 2:
		step = 2
	}
	switch { // a small party finds groups harder, a large one easier
	case characters < 3:
		step++
	case characters > 5:
		step--
	}
	return multipliers2014[step]
}

var termRE = regexp.MustCompile(`^(?:(\d*)d(\d+)|(\d+))$`)

// Average reads a count: a number, or dice at their average, rounded down
// as stat blocks do ("3d6" is 10). dice says which; "" is 1.
func Average(count string) (n int, dice, ok bool) {
	count = strings.TrimSpace(count)
	if count == "" {
		return 1, false, true
	}
	count = strings.NewReplacer(" ", "", "−", "+-", "–", "+-", "-", "+-").Replace(count)
	twice := 0 // the total doubled, so half points add up
	for _, t := range strings.Split(strings.TrimPrefix(count, "+"), "+") {
		sign := 1
		if strings.HasPrefix(t, "-") {
			sign, t = -1, t[1:]
		}
		m := termRE.FindStringSubmatch(t)
		if m == nil {
			return 0, false, false
		}
		if m[3] != "" {
			v, err := strconv.Atoi(m[3])
			if err != nil {
				return 0, false, false
			}
			twice += sign * 2 * v
			continue
		}
		dice = true
		num := 1
		if m[1] != "" {
			num, _ = strconv.Atoi(m[1])
		}
		faces, _ := strconv.Atoi(m[2])
		twice += sign * num * (faces + 1)
	}
	if twice < 0 {
		twice = 0
	}
	return twice / 2, dice, true
}

// MonsterXP is the XP a monster is worth; false if it has no challenge
// rating with a value.
func MonsterXP(m *body.Monster) (int, bool) {
	if m.CR == nil {
		return 0, false
	}
	if m.CR.XP > 0 {
		return m.CR.XP, true
	}
	return model.CRToXP(m.CR.CR)
}
