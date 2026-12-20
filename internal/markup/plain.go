package markup

import (
	"strconv"
	"strings"
)

// Plain renders s with every tag replaced by its 5etools display text and
// no styling, e.g. "{@atk mw} {@hit 4} to hit" → "Melee Weapon Attack: +4 to hit".
func Plain(s string) string {
	if !strings.Contains(s, "{@") {
		return s
	}
	var b strings.Builder
	WritePlain(&b, Parse(s))
	return b.String()
}

// WritePlain writes the plain display text of segs to b.
func WritePlain(b *strings.Builder, segs []Segment) {
	for _, seg := range segs {
		switch seg := seg.(type) {
		case Text:
			b.WriteString(string(seg))
		case Tag:
			b.WriteString(seg.DisplayText())
		}
	}
}

// DisplayText returns the plain text 5etools shows for the tag. Nested tags
// in the displayed part are rendered recursively.
func (t Tag) DisplayText() string {
	switch t.Class() {
	case ClassStyle:
		return Plain(t.Arg(0))
	case ClassLink:
		l, _ := t.Link()
		return Plain(l.Display)
	case ClassMechanic:
		return t.mechanicText()
	default:
		return Plain(t.Arg(0))
	}
}

// mechanicText follows Renderer._renderString_renderTag and
// Renderer.utils.getTagEntry in 5etools-src/js/render.js.
func (t Tag) mechanicText() string {
	a := t.Args()
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	switch t.Name {
	case "dice", "autodice", "damage":
		if d := arg(1); d != "" {
			return Plain(d)
		}
		return diceDisplay(arg(0))
	case "hit", "d20", "initiative":
		return first(arg(1), signed(arg(0)))
	case "dc":
		return "DC " + first(arg(1), arg(0))
	case "dcYourSpellSave":
		return first(arg(0), "your spell save DC")
	case "hitYourSpellAttack":
		return first(arg(0), "your spell attack modifier")
	case "chance":
		return first(arg(1), arg(0)+" percent")
	case "coinflip":
		return first(arg(0), "flip a coin")
	case "recharge":
		n := arg(0)
		if n == "" {
			n = "6"
		}
		txt := "Recharge " + n
		if n != "6" {
			txt += "–6"
		}
		if strings.Contains(arg(1), "m") {
			return txt
		}
		return "(" + txt + ")"
	case "ability": // "str 20" → "20 (+5)"
		_, score, _ := strings.Cut(arg(0), " ")
		if d := arg(1); d != "" {
			return d
		}
		n, err := strconv.Atoi(strings.TrimSpace(score))
		if err != nil {
			return score
		}
		return strconv.Itoa(n) + " (" + signedInt(floorDiv(n-10, 2)) + ")"
	case "savingThrow", "skillCheck": // "str 5" / "animal_handling 5" → "+5"
		_, mod, _ := strings.Cut(arg(0), " ")
		return first(arg(1), signed(mod))
	case "scaledice", "scaledamage": // base|levels|perLevel|...
		return first(arg(4), arg(2), arg(0))
	case "atk", "atkr":
		return attackText(arg(0), t.Name == "atkr")
	case "h":
		return "Hit: "
	case "m":
		return "Miss: "
	case "hom":
		return "Hit or Miss: "
	case "actSave":
		return abilityName(arg(0)) + " Saving Throw:"
	case "actSaveSuccess":
		return "Success:"
	case "actSaveFail":
		if n, err := strconv.Atoi(arg(0)); err == nil {
			return ordinal(n) + " Failure:"
		}
		return "Failure:"
	case "actSaveFailBy":
		return "Failure by " + arg(0) + " or More:"
	case "actSaveSuccessOrFail":
		return "Failure or Success:"
	case "actTrigger":
		return "Trigger:"
	case "actResponse":
		if strings.Contains(arg(0), "d") {
			return "Response—"
		}
		return "Response:"
	}
	return Plain(arg(0))
}

// diceDisplay mirrors 5etools: ";" separates alternatives, and summon
// placeholders read as prose.
func diceDisplay(s string) string {
	s = strings.ReplaceAll(s, ";", "/")
	s = strings.ReplaceAll(s, "summonSpellLevel", "the spell's level")
	return strings.ReplaceAll(s, "summonClassLevel", "your class level")
}

// signed formats a modifier with an explicit sign: "4" → "+4", "-1" → "-1".
func signed(s string) string {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return signedInt(n)
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

func signedInt(n int) string {
	if n >= 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// attackText follows Renderer.attackTagToFull: "mw" → "Melee Weapon Attack:",
// "mw,rw" → "Melee or Ranged Weapon Attack:", atkr "m" → "Melee Attack Roll:".
func attackText(spec string, roll bool) string {
	var groups [][]byte
	for _, g := range strings.Split(strings.ToLower(spec), ",") {
		if g = strings.TrimSpace(g); g != "" {
			groups = append(groups, []byte(g))
		}
	}
	// Letters shared with later groups are dropped from earlier ones, so
	// "mw,rw" reads "Melee or Ranged Weapon".
	seen := map[byte]bool{}
	if len(groups) > 0 {
		for _, c := range groups[len(groups)-1] {
			seen[c] = true
		}
	}
	for i := len(groups) - 2; i >= 0; i-- {
		var kept []byte
		for _, c := range groups[i] {
			if !seen[c] {
				kept = append(kept, c)
			}
			seen[c] = true
		}
		groups[i] = kept
	}
	// 5etools joins "Melee " + " or " + "Ranged ", relying on HTML to collapse
	// the double space; a terminal does not, so trim each part.
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		if p := strings.TrimSpace(attackPart(string(g))); p != "" {
			parts = append(parts, p)
		}
	}
	out := "Attack"
	if len(parts) > 0 {
		out = strings.Join(parts, " or ") + " Attack"
	}
	if roll {
		out += " Roll"
	}
	return out + ":"
}

func attackPart(g string) string {
	var typ, method string
	switch {
	case strings.Contains(g, "m"):
		typ = "Melee "
	case strings.Contains(g, "r"):
		typ = "Ranged "
	case strings.Contains(g, "g"):
		typ = "Magical "
	case strings.Contains(g, "a"):
		typ = "Area "
	}
	switch {
	case strings.Contains(g, "w"):
		method = "Weapon "
	case strings.Contains(g, "s"):
		method = "Spell "
	case strings.Contains(g, "p"):
		method = "Power "
	}
	return typ + method
}

var ordinals = []string{"Zeroth", "First", "Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth", "Tenth"}

func ordinal(n int) string {
	if n >= 0 && n < len(ordinals) {
		return ordinals[n]
	}
	return strconv.Itoa(n) + "th"
}
