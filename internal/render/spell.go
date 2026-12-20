package render

import (
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/model"
)

// SpellCard renders a spell. EditionOne gives the 2024 wording ("Level 3
// Evocation", "Action or Ritual"); anything else the 2014 wording ("3rd-level
// evocation (ritual)", "1 action"). Wording follows 5etools' parser.js
// (spLevelSchoolMetaToFull, spTimeListToFull, spRangeToFull,
// spComponentsToFull, getRenderableDurationEntriesMeta).
func (r *Renderer) SpellCard(sp *body.Spell, edition model.Edition, width int) Doc {
	return Finish(r.SpellCardLines(sp, edition, width), r.theme())
}

// SpellCardLines lays out a spell as lines.
func (r *Renderer) SpellCardLines(sp *body.Spell, edition model.Edition, width int) []Line {
	if sp == nil || width < 1 {
		return nil
	}
	one := edition == model.EditionOne
	var out []Line
	field := func(label, value string) {
		segs := []Seg{{Text: label, Style: Accent}, {Text: " "}}
		segs = append(segs, r.Inline(value, 0)...)
		out = append(out, hang(segs, width, 2)...)
	}
	rule := func() { out = append(out, TextLine(strings.Repeat("─", width), Border)) }

	out = append(out, Wrap(r.Inline(sp.Name, Accent|Bold), width)...)
	out = append(out, Wrap(r.Inline(spellLevelSchool(sp, one), Italic), width)...)
	rule()
	field("Casting Time:", spellTime(sp, one))
	field("Range:", spellRange(sp.Range, one && !classicSource(sp)))
	field("Components:", spellComponents(sp))
	field("Duration:", spellDuration(sp.Duration, one))
	rule()
	// 5etools renders entries inside a depth-1 wrapper, so named children
	// sit at depth 2 and get inline "Name." titles.
	out = append(out, r.blocks(sp.Entries, 2, width, false)...)
	if len(sp.HigherLevel) > 0 {
		out = append(out, Line{})
		out = append(out, r.blocks(sp.HigherLevel, 2, width, false)...)
	}
	for _, sd := range sp.ScalingDice {
		out = append(out, Line{})
		field(scalingLabel(sd), scalingText(sd))
	}
	return out
}

// classicSource approximates SourceUtil.isClassicSource: 5etools shows the
// area of self-centred ranges for 2014 spells even in the 2024 style. The
// renderer only knows the spell, so a source is classic unless it is a
// known 2024 book.
func classicSource(sp *body.Spell) bool {
	switch sp.Source {
	case "XPHB", "XDMG", "XMM", "EFA", "FRHoF":
		return false
	}
	return true
}

func spellLevelSchool(sp *body.Spell, one bool) string {
	school := model.SpellSchoolName(sp.School)
	var s string
	switch {
	case sp.Level == 0 && one:
		s = school + " Cantrip"
	case sp.Level == 0:
		s = strings.ToLower(school) + " cantrip"
	case one:
		s = "Level " + strconv.Itoa(sp.Level) + " " + school
	default:
		s = ordinalLevel(sp.Level) + "-level " + strings.ToLower(school)
	}
	if sp.Ritual && !one {
		s += " (ritual)"
	}
	return s
}

func spellTime(sp *body.Spell, one bool) string {
	times := append([]body.CastTime(nil), sp.Time...)
	if one && sp.Ritual {
		times = append(times, body.CastTime{Number: 1, Unit: "ritual"})
	}
	parts := make([]string, len(times))
	for i, t := range times {
		unit := t.Unit
		if unit == "bonus" {
			unit = "bonus action"
		}
		short := t.Unit == "action" || t.Unit == "bonus" || t.Unit == "reaction" || t.Unit == "ritual"
		var s string
		switch {
		case t.Number == 0:
			s = unit
		case one && t.Number == 1 && short:
			s = titleWords(unit)
		default:
			s = strconv.Itoa(t.Number) + " " + unit
		}
		if t.Number > 1 {
			s += "s"
		}
		if t.Condition != "" {
			s += ", " + t.Condition
		}
		if t.Note != "" {
			s += " (" + t.Note + ")"
		}
		parts[i] = s
	}
	return joinConjunct(parts, " or ")
}

// titleWords upper-cases each word's first letter ("bonus action" → "Bonus
// Action").
func titleWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = upperFirst(w)
	}
	return strings.Join(words, " ")
}

func singularUnit(u string) string {
	switch u {
	case "feet":
		return "foot"
	case "inches":
		return "inch"
	}
	return strings.TrimSuffix(u, "s")
}

// spellRange is spRangeToFull. hideArea gives the 2024 "Self" for
// self-centred areas.
func spellRange(rg body.SpellRange, hideArea bool) string {
	switch rg.Type {
	case "special":
		return "Special"
	case "point":
		switch rg.Distance {
		case "self", "touch", "sight", "unlimited", "special":
			return upperFirst(rg.Distance)
		case "":
			return "—"
		}
		if rg.Amount == 1 {
			return "1 " + singularUnit(rg.Distance)
		}
		return strconv.Itoa(rg.Amount) + " " + rg.Distance
	}
	if hideArea || rg.Amount == 0 {
		return "Self"
	}
	shape := " " + rg.Type
	switch rg.Type {
	case "sphere":
		shape = " radius"
	case "hemisphere":
		shape = "-radius hemisphere"
	case "cylinder":
		shape = "-radius cylinder"
	}
	return "Self (" + strconv.Itoa(rg.Amount) + "-" + singularUnit(rg.Distance) + shape + ")"
}

func spellComponents(sp *body.Spell) string {
	c := sp.Components
	var out []string
	if c.V {
		out = append(out, "V")
	}
	if c.S {
		out = append(out, "S")
	}
	switch {
	case c.M != "":
		out = append(out, "M ("+c.M+")")
	case c.HasM:
		out = append(out, "M")
	}
	if c.R {
		out = append(out, "R ("+strconv.Itoa(sp.Level)+" gp)")
	}
	if len(out) == 0 {
		return "None"
	}
	return strings.Join(out, ", ")
}

var endsFull = map[string]string{"dispel": "dispelled", "trigger": "triggered", "discharge": "discharged"}

// spellDuration is getRenderableDurationEntriesMeta.
func spellDuration(ds []body.SpellPeriod, one bool) string {
	conc := "{@status Concentration}"
	if one {
		conc = "{@status Concentration|XPHB}"
	}
	subOr := false
	parts := make([]string, len(ds))
	for i, d := range ds {
		switch d.Type {
		case "special":
			if d.Concentration {
				parts[i] = conc
			} else {
				parts[i] = "Special"
			}
		case "instant":
			parts[i] = "Instantaneous"
		case "timed":
			s := ""
			switch {
			case d.Concentration:
				s = conc + ", up to "
			case d.UpTo:
				s = "Up to "
			}
			unit := d.Unit
			if d.Amount != 1 {
				unit += "s"
			}
			parts[i] = s + strconv.Itoa(d.Amount) + " " + unit
		case "permanent":
			if len(d.Ends) == 0 {
				parts[i] = "Permanent"
				break
			}
			ends := make([]string, len(d.Ends))
			for j, e := range d.Ends {
				ends[j] = endsFull[e]
				if ends[j] == "" {
					ends[j] = e
				}
			}
			subOr = subOr || len(ends) > 1
			parts[i] = "Until " + joinConjunct(ends, " or ")
		default:
			parts[i] = d.Type
		}
	}
	var s string
	if subOr && len(parts) > 2 {
		s = strings.Join(parts[:len(parts)-1], "; ") + "; or " + parts[len(parts)-1]
	} else {
		s = joinConjunct(parts, " or ")
	}
	if len(ds) > 1 {
		s += " (see below)"
	}
	return s
}

func scalingLabel(sd body.ScalingDice) string {
	if sd.Label == "" {
		return "Cantrip scaling:"
	}
	return "Cantrip scaling (" + sd.Label + "):"
}

// scalingText is "1d10 · 2d10 at 5th · 3d10 at 11th · 4d10 at 17th", with
// dice tags so they style like other dice.
func scalingText(sd body.ScalingDice) string {
	parts := make([]string, len(sd.Steps))
	for i, st := range sd.Steps {
		parts[i] = "{@dice " + st.Dice + "}"
		if i > 0 || st.Level > 1 {
			parts[i] += " at " + ordinalLevel(st.Level)
		}
	}
	return strings.Join(parts, " · ")
}

// SpellClassLines lists the classes and subclasses with the spell, for the
// spells context's classes pane: base lists first, then subclasses grouped
// by class, then optional expanded lists.
func (r *Renderer) SpellClassLines(sp *body.Spell, width int) []Line {
	if sp == nil || width < 1 {
		return nil
	}
	var out []Line
	field := func(label, value string) {
		if value == "" {
			return
		}
		segs := []Seg{{Text: label, Style: Accent}, {Text: " "}}
		segs = append(segs, r.Inline(value, 0)...)
		out = append(out, hang(segs, width, 2)...)
	}
	var base, optional []string
	for _, c := range sp.Classes {
		name := classLabel(c.Name, c.Source)
		if c.Variant {
			if !contains(optional, name) {
				optional = append(optional, name)
			}
		} else if !contains(base, name) {
			base = append(base, name)
		}
	}
	sort.Strings(base)
	sort.Strings(optional)
	field("Classes:", strings.Join(base, ", "))
	var subs []string
	byClass := map[string][]string{}
	for _, s := range sp.Subclasses {
		name := s.Name
		if name == "" {
			name = s.ShortName
		}
		if len(s.SubSubclasses) > 0 {
			name += " (" + strings.Join(s.SubSubclasses, ", ") + ")"
		}
		if !contains(byClass[s.Class], name) {
			if len(byClass[s.Class]) == 0 {
				subs = append(subs, s.Class)
			}
			byClass[s.Class] = append(byClass[s.Class], name)
		}
	}
	sort.Strings(subs)
	var subParts []string
	for _, c := range subs {
		subParts = append(subParts, c+": "+strings.Join(byClass[c], ", "))
	}
	field("Subclasses:", strings.Join(subParts, "; "))
	field("Optional:", strings.Join(optional, ", "))
	if len(out) == 0 {
		out = append(out, TextLine("No class lists this spell.", Note))
	}
	return out
}

// classLabel is the class name, with its source when that is not a core
// handbook ("Mage (WoW)").
func classLabel(name, source string) string {
	switch source {
	case "PHB", "XPHB":
		return name
	}
	return name + " (" + source + ")"
}

// SpellClassDoc wraps SpellClassLines in a Doc.
func (r *Renderer) SpellClassDoc(sp *body.Spell, width int) Doc {
	return Finish(r.SpellClassLines(sp, width), r.theme())
}
