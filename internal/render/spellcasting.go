package render

import (
	"strconv"
	"strings"

	"tntui/internal/entries"
)

// SpellLine is one line of a spellcasting block: a label ("At will:",
// "1/day each:", "3rd level (3 slots):") and its spells.
type SpellLine struct {
	Label  string
	Spells []string // with {@spell} tags
}

// spellFreqOrder is 5etools' display order for per-duration uses
// (Renderer._renderSpellcasting_getEntries).
var spellFreqOrder = []string{"recharge", "legendary", "charges", "rest", "restLong", "daily", "weekly", "monthly", "yearly"}

var freqSuffix = map[string]string{"rest": "/rest", "restLong": "/long rest", "daily": "/day", "weekly": "/week", "monthly": "/month", "yearly": "/year"}

// SpellLines lists a spellcasting block's lines in 5etools order, skipping
// hidden groups.
func SpellLines(sc entries.Spellcasting) []SpellLine {
	hidden := map[string]bool{}
	for _, h := range sc.Hidden {
		hidden[h] = true
	}
	var out []SpellLine
	if len(sc.Will) > 0 && !hidden["will"] {
		out = append(out, SpellLine{"At will:", sc.Will})
	}
	for _, freq := range spellFreqOrder {
		if hidden[freq] {
			continue
		}
		for _, u := range sc.Uses {
			if u.Freq != freq || len(u.Spells) == 0 {
				continue
			}
			each := strings.HasSuffix(u.Key, "e")
			n, _ := strconv.Atoi(strings.TrimSuffix(u.Key, "e"))
			var label string
			switch freq {
			case "recharge":
				label = "Recharge " + strconv.Itoa(n)
				if n != 6 {
					label += "–6"
				}
			case "legendary":
				label = strconv.Itoa(n) + " legendary action" + plural(n)
			case "charges":
				label = strconv.Itoa(n) + " charge" + plural(n)
			default:
				label = strconv.Itoa(n) + freqSuffix[freq]
			}
			if each { // 5etools says "each" even for a single spell
				label += " each"
			}
			out = append(out, SpellLine{label + ":", u.Spells})
		}
	}
	if len(sc.Ritual) > 0 && !hidden["ritual"] {
		out = append(out, SpellLine{"Rituals:", sc.Ritual})
	}
	if !hidden["spells"] {
		for _, lv := range sc.Levels {
			label := ordinalLevel(lv.Level)
			if lv.Level == 0 {
				label = "Cantrips"
			} else {
				label += " level"
			}
			slots := " (at will)"
			if lv.Level > 0 || lv.Slots > 0 {
				slots = ""
				if lv.Slots > 0 {
					slots = " (" + strconv.Itoa(lv.Slots) + " slot" + plural(lv.Slots) + ")"
				}
			}
			if lv.Lower > 0 && lv.Lower != lv.Level {
				label = ordinalLevel(lv.Lower) + "–" + label
				if lv.Slots > 0 {
					slots = " (" + strconv.Itoa(lv.Slots) + " " + ordinalLevel(lv.Level) + "-level slot" + plural(lv.Slots) + ")"
				}
			}
			spells := lv.Spells
			if len(spells) == 0 {
				spells = []string{"—"}
			}
			out = append(out, SpellLine{label + slots + ":", spells})
		}
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func ordinalLevel(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}

// SpellListLines renders spell lines with hanging indents.
func (r *Renderer) SpellListLines(lines []SpellLine, width int) []Line {
	var out []Line
	for _, sl := range lines {
		segs := r.Inline(sl.Label, Italic)
		segs = append(segs, Seg{Text: " "})
		for i, sp := range sl.Spells {
			if i > 0 {
				segs = append(segs, Seg{Text: ", "})
			}
			segs = append(segs, r.Inline(sp, 0)...)
		}
		wrapped := Wrap(segs, width-2)
		out = append(out, prefixed(wrapped, TextLine("", 0), TextLine("  ", 0))...)
	}
	return out
}

// spellcasting renders a spellcasting entry as 5etools does: the name as an
// inline title on the header text, the spell lines, then the footer.
func (r *Renderer) spellcasting(sc entries.Spellcasting, depth, width int, compact bool) []Line {
	var out []Line
	if sc.Name != "" {
		out = r.inlineTitled(sc.Name, sc.Header, max(depth, 2), width, compact)
	} else {
		out = r.blocks(sc.Header, depth+1, width, compact)
	}
	out = append(out, indent(r.SpellListLines(SpellLines(sc), width-2), 2)...)
	if len(sc.Footer) > 0 {
		if !compact {
			out = append(out, Line{})
		}
		out = append(out, r.blocks(sc.Footer, depth+1, width, compact)...)
	}
	return out
}
