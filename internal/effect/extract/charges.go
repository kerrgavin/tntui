package extract

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// How magic items put their charges, and what works once a day.
var (
	chargesRe = regexp.MustCompile(`(?i)\b(?:has|have|of its) (\d+) charges\b`)
	// refillRe gives how many come back (a number, dice or all) and when.
	refillRe = regexp.MustCompile(`(?i)\bregains? (all|\d+d\d+(?: ?[+-] ?\d+)?|\d+|one)(?: of)?(?: its| the)?(?: expended| spent)? charges?\b([^.]*)`)
	dawnRe   = regexp.MustCompile(`(?i)\b(?:dawn|dusk|midnight|sunrise|sunset)\b`)
	// onceRe gives what can't be done again until dawn.
	onceRe = regexp.MustCompile(`(?i)\b(?:can't|can’t|cannot) ([^.]*?),? until (?:the )?(?:next|following) (?:dawn|dusk|midnight)\b`)
	// againRe is that of the item itself; not of one creature it's used on.
	againRe = regexp.MustCompile(`(?i)^(?:be [a-z]+(?: to cast [^.]*?)?(?: in this way| this way)?(?: again)?|(?:use|cast|do|activate|invoke) [^.]*)$`)
	castsRe = regexp.MustCompile(`(?i)\bcasts?\b`)
	slotRes = []*regexp.Regexp{regexp.MustCompile(`(?i)\bnew slot is (?:level )?(\d)`), regexp.MustCompile(`(?i)\bslot of (?:up to )?(?:level )?(\d)`)}
	// getSlotRe is a pearl of power's: a slot back.
	getSlotRe = regexp.MustCompile(`(?i)\bregain one expended spell slot\b`)
)

// Charges reads how many charges an item has and how they come back; nil
// if its text doesn't say, or tells of several kinds.
func Charges(name, text string) *effect.Use {
	m := chargesRe.FindAllStringSubmatch(text, -1)
	if len(m) != 1 {
		return nil
	}
	n, _ := strconv.Atoi(m[0][1])
	if n < 1 {
		return nil
	}
	u := &effect.Use{Name: name, Max: effect.Number(n), Reset: effect.ResetNone}
	r := refillRe.FindStringSubmatch(text)
	if r == nil {
		return u
	}
	switch when := strings.ToLower(r[2]); {
	case dawnRe.MatchString(when):
		u.Reset = effect.ResetDawn
	case strings.Contains(when, "short"):
		u.Reset = effect.ResetShort
	case strings.Contains(when, "long rest"):
		u.Reset = effect.ResetLong
	default:
		return u
	}
	if u.Reset == effect.ResetDawn {
		u.Back = Refill(r[1], n)
	}
	return u
}

// Refill is Use.Back for a text of how many come back: "1d6 + 1", "3" or
// "all". of is how many there are.
func Refill(s string, of int) effect.Roll {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "one" {
		s = "1"
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n >= of {
			return ""
		}
		return effect.Roll(s)
	}
	s = strings.ReplaceAll(s, " ", "")
	s = strings.NewReplacer("+", " + ", "-", " - ").Replace(s)
	if r := effect.Roll(s); s != "all" && r.Check() == nil {
		return r
	}
	return ""
}

// itemUses reads an item's charges, or what it does once a day: each part
// with a name of its own by that name. With spells given by the item's
// data, a part that tells of casting is known already.
func itemUses(b *body.Item, spells bool) []effect.Effect {
	all := append(slices.Clone(b.Entries), b.AdditionalEntries...)
	var out []effect.Effect
	if u := Charges(b.Name, text(all)); u != nil {
		out = append(out, effect.Effect{Use: u})
	}
	once := func(name, t string) {
		m := onceRe.FindAllStringSubmatchIndex(t, -1)
		if len(m) != 1 || chargesRe.MatchString(t) {
			return
		}
		what := t[m[0][2]:m[0][3]]
		if !againRe.MatchString(what) || usesOtherRe.MatchString(what) || spells && castsRe.MatchString(t) {
			return
		}
		out = append(out, effect.Effect{Use: &effect.Use{Name: name, Max: "1", Reset: effect.ResetDawn}})
		if getSlotRe.MatchString(t) {
			r := &effect.Regain{Name: name, What: effect.SpellSlots, Amount: "1"}
			for _, re := range slotRes {
				if lv := re.FindStringSubmatch(t); lv != nil {
					r.Level = effect.Amount(lv[1])
					break
				}
			}
			out = append(out, effect.Effect{Regain: r})
		}
	}
	var plain strings.Builder
	for _, n := range all {
		if e, ok := n.(entries.Entries); ok && e.Name != "" {
			once(strings.TrimSuffix(e.Name, ".")+" ("+b.Name+")", text(e.Children))
		} else {
			plain.WriteString(Text(n) + " ")
		}
	}
	once(b.Name, plain.String())
	return out
}
