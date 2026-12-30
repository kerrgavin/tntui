package character

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/markup"
	"tntui/internal/model"
)

// Gear is a thing, or coins, a new character starts with.
type Gear struct {
	Item  string   // "chain mail|phb", for one that's linked
	Name  string   // as the text calls it
	Count int      // 0 is 1
	Kinds []string // of GearKinds: any of these, the player's choice
	Coins Coins
	// text is a plain thing in full: "5 sticks of incense" is five sticks
	// only if there's such an item.
	text string
}

// GearKinds are the kinds of equipment a class or background can leave open.
var GearKinds = []string{"simple weapon", "simple melee weapon", "simple ranged weapon", "martial weapon", "martial melee weapon",
	"martial ranged weapon", "musical instrument", "gaming set", "artisan's tools", "arcane focus", "druidic focus", "holy symbol"}

var (
	gearCount = regexp.MustCompile(`^(\d{1,4}) (.+)$`)
	gearLink  = regexp.MustCompile(`^\{@item ([^{}]+)\}$`)
	gearCoins = regexp.MustCompile(`(?i)^(\d[\d,]{0,9}) (cp|sp|ep|gp|pp)$`)
)

// ReadGear reads a line of starting equipment: the options there are, one
// of which the character gets, and the things in each.
//
//	{@item chain mail|phb} / {@item leather armor|phb}; {@item longbow|phb}
//	any martial weapon; Shield / any 2 martial weapons
//	10 Dart; 15 gp
func ReadGear(line string) [][]Gear {
	var out [][]Gear
	for _, option := range splitOutside(line, " / ") {
		var things []Gear
		for _, s := range splitOutside(option, ";") {
			if s = strings.Join(strings.Fields(s), " "); s != "" {
				things = append(things, readGear(s))
			}
		}
		if len(things) > 0 {
			out = append(out, things)
		}
	}
	return out
}

// splitOutside splits where sep isn't inside a tag.
func splitOutside(s, sep string) []string {
	var out []string
	depth, from := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '{':
			depth++
		case s[i] == '}':
			depth = max(depth-1, 0)
		case depth == 0 && strings.HasPrefix(s[i:], sep):
			out = append(out, s[from:i])
			i += len(sep) - 1
			from = i + 1
		}
	}
	return append(out, s[from:])
}

func readGear(s string) Gear {
	if m := gearCoins.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
		var c Coins
		switch strings.ToLower(m[2]) {
		case "cp":
			c.CP = n
		case "sp":
			c.SP = n
		case "ep":
			c.EP = n
		case "gp":
			c.GP = n
		case "pp":
			c.PP = n
		}
		return Gear{Name: s, Coins: c}
	}
	g := Gear{Name: s}
	name, any := strings.CutPrefix(s, "any ")
	if m := gearCount.FindStringSubmatch(name); m != nil {
		g.Count, _ = strconv.Atoi(m[1])
		name = m[2]
	}
	if !any {
		name = strings.TrimPrefix(name, "any ") // "2 any martial weapon"
	}
	if m := gearLink.FindStringSubmatch(name); m != nil {
		parts := strings.Split(m[1], "|")
		g.Name = parts[0]
		src := ""
		if len(parts) > 1 {
			src = parts[1]
		}
		if src == "" {
			src = model.KindItem.DefaultSource()
		}
		g.Item = parts[0] + "|" + src
		if len(parts) > 2 && parts[2] != "" {
			g.Name = parts[2]
		}
		return g
	}
	for _, k := range strings.Split(strings.ToLower(name), " or ") {
		if !slices.Contains(GearKinds, k) {
			k = strings.TrimSuffix(k, "s")
		}
		if !slices.Contains(GearKinds, k) {
			g.Kinds = nil
			break
		}
		g.Kinds = append(g.Kinds, k)
	}
	if g.Kinds != nil {
		g.Name = strings.Join(g.Kinds, " or ")
		return g
	}
	g.Name, g.text = markup.Plain(name), markup.Plain(s)
	return g
}

// Text is the thing in words: "8 javelins" is "8 × javelin".
func (g Gear) Text() string {
	switch {
	case g.text != "":
		return g.text
	case g.Kinds != nil && g.Count > 1:
		return "any " + strconv.Itoa(g.Count) + " " + strings.Join(g.Kinds, " or ") + "s"
	case g.Kinds != nil:
		return "any " + g.Name
	case g.Count > 1:
		return strconv.Itoa(g.Count) + " × " + g.Name
	}
	return g.Name
}

// Add puts more coins with those there are.
func (c *Coins) Add(more Coins) {
	c.CP += more.CP
	c.SP += more.SP
	c.EP += more.EP
	c.GP += more.GP
	c.PP += more.PP
}
