package adapters

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/markup"
	"tntui/internal/schema"
	"tntui/internal/textutil"
)

// Prerequisites port 5etools' Renderer.utils.prerequisite.getEntry. A
// prerequisite list is OR'd; the keys of each object are AND'd. The result
// is an entry string (tags kept), in the full form ("Prerequisites: Level
// 4+, Strength 13+") or the list form ("Lvl 4, Str 13+"). classic picks the
// 2014 wording ("4th level", "Strength 13 or higher").
//
// Feats, optional features, backgrounds and bastion facilities use it.

// prereqWeights orders the keys of one prerequisite (_WEIGHTS).
var prereqWeights = map[string]int{}

func init() {
	for i, k := range []string{"level", "pact", "patron", "spell", "race", "alignment", "ability", "proficiency",
		"expertise", "spellcasting", "spellcasting2020", "spellcastingFeature", "spellcastingPrepared",
		"spellcastingFocus", "psionics", "feature", "feat", "featCategory", "optionalfeature", "background", "item",
		"itemType", "itemProperty", "campaign", "culture", "group", "other", "otherSummary", "exclusiveFeatCategory",
		"note"} {
		prereqWeights[k] = i
	}
	// Not in _WEIGHTS, so 5etools' comparator gives NaN and the key keeps its
	// place, which in the data is first.
	prereqWeights["membership"] = -1
}

// prereqText returns the full form with its "Prerequisite(s): " prefix, or
// "" when there are none.
func prereqText(pre []any, classic bool) (string, error) {
	return prereqEntry(pre, false, false, classic)
}

// prereqShort returns the list form, or "" when there are none (5etools
// shows "—").
func prereqShort(pre []any, classic bool) (string, error) {
	s, err := prereqEntry(pre, true, false, classic)
	if s == "—" {
		s = ""
	}
	return s, err
}

func prereqEntry(pre []any, listMode, skipPrefix, classic bool) (string, error) {
	none := ""
	if listMode {
		none = "—"
	}
	if len(pre) == 0 {
		return none, nil
	}
	prs := make([]map[string]any, len(pre))
	for i, p := range pre {
		prs[i] = obj(p)
	}

	// Keys with the same value in every prerequisite are stated once.
	shared := map[string]any{}
	if len(prs) > 1 {
		for k, v := range prs[0] {
			all := true
			for _, p := range prs[1:] {
				if w, ok := p[k]; !ok || !reflect.DeepEqual(v, w) {
					all = false
					break
				}
			}
			if all {
				shared[k] = v
			}
		}
	}
	var sharedText string
	if len(shared) > 0 {
		var err error
		if sharedText, err = prereqEntry([]any{shared}, listMode, true, classic); err != nil {
			return "", err
		}
	}

	count, hasNote := 0, false
	var choices []string
	for _, pr := range prs {
		note := ""
		if !listMode {
			note = str(pr, "note")
		}
		if note != "" {
			hasNote = true
		}
		var keys []string
		for k := range pr {
			if _, ok := shared[k]; !ok {
				keys = append(keys, k)
			}
		}
		for _, k := range keys {
			if _, ok := prereqWeights[k]; !ok {
				return "", fmt.Errorf("prerequisite: unhandled key %q", k)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return prereqWeights[keys[i]] < prereqWeights[keys[j]] })
		var parts []string
		for _, k := range keys {
			if k == "note" {
				continue
			}
			count++
			s, err := prereqPart(k, pr[k], listMode, classic)
			if err != nil {
				return "", err
			}
			if s != "" {
				parts = append(parts, s)
			}
		}
		joiner := ", "
		if anyContains(parts, " or ") {
			joiner = "; "
		}
		choice := strings.Join(nonEmpty(strings.Join(parts, joiner), note), ". ")
		if choice != "" {
			choices = append(choices, choice)
		}
	}

	if len(choices) == 0 && sharedText == "" {
		return none, nil
	}
	if listMode {
		return strings.Join(nonEmpty(sharedText, strings.Join(choices, "/")), " + "), nil
	}

	suffix := commonSuffixWords(choices)
	trimmed := choices
	if suffix != "" {
		trimmed = make([]string, len(choices))
		for i, c := range choices {
			trimmed[i] = c[:len(c)-len(suffix)]
		}
	}
	var joined string
	if hasNote {
		joined = strings.Join(trimmed, " Or, ")
	} else {
		joiner := ", "
		if anyContains(trimmed, " or ") {
			joiner = "; "
		}
		joined = conjunct(trimmed, joiner, " or ")
	}
	joined += suffix

	prefix := ""
	if !skipPrefix {
		prefix = "Prerequisites: "
		if count == 1 {
			prefix = "Prerequisite: "
		}
	}
	parts := nonEmpty(sharedText, joined)
	if len(parts) < 2 {
		return prefix + strings.Join(parts, ", "), nil
	}
	joiner := ", "
	if anyContains(parts, ",") {
		joiner = "; "
		if anyContains(parts, ";") {
			joiner = "; plus "
		}
	}
	return prefix + strings.Join(parts, joiner), nil
}

func prereqPart(k string, v any, listMode, classic bool) (string, error) {
	switch k {
	case "level":
		return prereqLevel(v, listMode, classic), nil
	case "pact":
		return pactName(text(v)), nil
	case "patron":
		p := text(v)
		if listMode {
			p = strings.TrimPrefix(p, "The ")
		}
		return p + " patron", nil
	case "spell":
		return prereqSpell(list(v), listMode), nil
	case "feat":
		return prereqUIDs(list(v), "feat", listMode, classic), nil
	case "optionalfeature":
		return prereqUIDs(list(v), "optfeature", listMode, classic), nil
	case "featCategory":
		return prereqFeatCategory(list(v), listMode), nil
	case "exclusiveFeatCategory":
		var cats []string
		for _, c := range list(v) {
			cats = append(cats, featCategoryName(text(c)))
		}
		if listMode {
			return "Only " + strings.Join(cats, "/"), nil
		}
		return "Can't Have Another " + conjunct(cats, ", ", " or ") + " Feat", nil
	case "feature":
		fs := toStrings(v)
		if listMode {
			out := make([]string, len(fs))
			for i, f := range fs {
				out[i] = textutil.TitleCase(markup.Plain(f))
			}
			return strings.Join(out, "/"), nil
		}
		s := conjunct(fs, ", ", " or ")
		if classic {
			return s, nil
		}
		if len(fs) == 1 {
			return s + " Feature", nil
		}
		return s + " Features", nil
	case "item":
		is := toStrings(v)
		if listMode {
			for i := range is {
				is[i] = textutil.TitleCase(is[i])
			}
			return strings.Join(is, "/"), nil
		}
		return conjunct(is, ", ", " or "), nil
	case "otherSummary":
		m := obj(v)
		if listMode {
			if s := str(m, "entrySummary"); s != "" {
				return s, nil
			}
			return markup.Plain(str(m, "entry")), nil
		}
		return str(m, "entry"), nil
	case "other":
		if listMode {
			return "Special", nil
		}
		return text(v), nil
	case "race":
		return prereqNamed(list(v), listMode, classic, true), nil
	case "background":
		return prereqNamed(list(v), listMode, classic, false), nil
	case "ability":
		return prereqAbility(list(v), listMode, classic), nil
	case "proficiency":
		return prereqProficiency(list(v), listMode, classic)
	case "expertise":
		var parts []string
		for _, o := range list(v) {
			for typ, p := range obj(o) {
				if typ != "skill" {
					return "", fmt.Errorf("prerequisite: unhandled expertise %q", typ)
				}
				switch {
				case p == true && listMode:
					parts = append(parts, "Skill Expertise")
				case p == true:
					parts = append(parts, "Expertise in a skill")
				case listMode:
					parts = append(parts, textutil.TitleCase(text(p))+" Expertise")
				default:
					parts = append(parts, "Expertise in "+textutil.TitleCase(text(p)))
				}
			}
		}
		if listMode {
			return strings.Join(parts, "/"), nil
		}
		return conjunct(parts, ", ", " or "), nil
	case "spellcasting":
		return pick(listMode, "Spellcasting", "The ability to cast at least one spell"), nil
	case "spellcasting2020":
		if listMode {
			return "Spellcasting", nil
		}
		return pick(classic, "Spellcasting or Pact Magic feature", "Spellcasting or Pact Magic Feature"), nil
	case "spellcastingFeature":
		return pick(listMode, "Spellcasting", "Spellcasting Feature"), nil
	case "spellcastingPrepared":
		return pick(listMode, "Spellcasting", "Spellcasting feature from a class that prepares spells"), nil
	case "spellcastingFocus":
		return prereqFocus(v, listMode, classic), nil
	case "psionics":
		return pick(listMode, "Psionics", "Psionic Talent feature or Wild Talent feat"), nil
	case "campaign", "culture", "membership":
		vs := toStrings(v)
		if listMode {
			return strings.Join(vs, "/"), nil
		}
		s := conjunct(vs, ", ", " or ")
		switch k {
		case "campaign":
			return s + " Campaign", nil
		case "culture":
			return s + " Culture", nil
		}
		return "Membership in the " + s, nil
	case "group":
		vs := toStrings(v)
		for i := range vs {
			vs[i] = textutil.TitleCase(vs[i])
		}
		if listMode {
			return strings.Join(vs, "/"), nil
		}
		return conjunct(vs, ", ", " or ") + " Group", nil
	}
	return "", fmt.Errorf("prerequisite: unhandled key %q", k)
}

func prereqLevel(v any, listMode, classic bool) string {
	generic := func(n int) string {
		switch {
		case listMode:
			return "Lvl " + strconv.Itoa(n)
		case classic:
			return ordinalForm(n) + " level"
		}
		return "Level " + strconv.Itoa(n) + "+"
	}
	if n, ok := num(v); ok {
		return generic(n)
	}
	m := obj(v)
	lvl := intField(m, "level")
	cls, sub := obj(m["class"]), obj(m["subclass"])
	if cls == nil && sub == nil {
		return generic(lvl)
	}
	levelVisible := lvl != 1
	subVisible := sub != nil && (boolField(sub, "visible") || (!listMode && boolField(sub, "visibleStats")) ||
		(listMode && boolField(sub, "visibleList")))
	clsVisible := cls != nil && (boolField(cls, "visible") || subVisible ||
		(!listMode && boolField(cls, "visibleStats")) || (listMode && boolField(cls, "visibleList")))
	if listMode {
		s := ""
		if clsVisible {
			short := shortClassName(str(cls, "name"))
			if len(short) > 4 {
				short = short[:4]
			}
			s = short + pick(subVisible, "*", ".")
		}
		if levelVisible {
			s += " Lvl " + strconv.Itoa(lvl)
		}
		return s
	}
	classPart := ""
	switch {
	case clsVisible && subVisible:
		classPart = " " + str(cls, "name") + " (" + str(sub, "name") + ")"
	case clsVisible:
		classPart = " " + str(cls, "name")
	case subVisible:
		classPart = " <remember to insert class name here> (" + str(sub, "name") + ")"
	}
	lvlPart := ""
	if levelVisible {
		lvlPart = pick(classic, ordinalForm(lvl)+" level", "Level "+strconv.Itoa(lvl)+"+")
	}
	return strings.Join(nonEmpty(lvlPart, classPart), " ")
}

// shortClassName keeps the first vowel and drops the rest ("Wizard" →
// "Wzrd"... "Warlock" → "Warlck").
func shortClassName(name string) string {
	i := strings.IndexAny(name, "aeiou")
	if i < 0 {
		return textutil.TitleCase(name)
	}
	end := strings.Map(func(r rune) rune {
		if strings.ContainsRune("aeiou", r) {
			return -1
		}
		return r
	}, name[i+1:])
	return textutil.TitleCase(name[:i+1] + end)
}

func prereqSpell(v []any, listMode bool) string {
	var out []string
	for _, sp := range v {
		s, isStr := sp.(string)
		m := obj(sp)
		if listMode {
			if isStr {
				out = append(out, textutil.TitleCase(strings.SplitN(strings.SplitN(s, "#", 2)[0], "|", 2)[0]))
			} else if es := str(m, "entrySummary"); es != "" {
				out = append(out, es)
			} else {
				out = append(out, str(m, "entry"))
			}
			continue
		}
		if !isStr {
			out = append(out, "{@filter "+str(m, "entry")+"|spells|"+str(m, "choose")+"}")
			continue
		}
		name, suffix, _ := strings.Cut(s, "#")
		switch suffix {
		case "":
			out = append(out, "{@spell "+s+"}")
		case "c":
			out = append(out, "{@spell "+name+"} cantrip")
		case "x":
			out = append(out, "{@spell hex} spell or a warlock feature that curses")
		default:
			out = append(out, s)
		}
	}
	if listMode {
		return strings.Join(out, "/")
	}
	return conjunct(out, ", ", " or ")
}

func prereqUIDs(v []any, tag string, listMode, classic bool) string {
	uids := toStrings(v)
	if listMode {
		for i, u := range uids {
			uids[i] = textutil.TitleCase(strings.SplitN(u, "|", 2)[0])
		}
		return strings.Join(uids, "/")
	}
	for i, u := range uids {
		if !classic {
			name, rest, found := strings.Cut(u, "|")
			u = textutil.TitleCase(name)
			if found {
				u += "|" + rest
			}
		}
		uids[i] = "{@" + tag + " " + u + "}"
	}
	return conjunct(uids, ", ", " or ")
}

func prereqFeatCategory(v []any, listMode bool) string {
	var parts []string
	lastIsStr := false
	for _, c := range v {
		if s, ok := c.(string); ok {
			parts = append(parts, featCategoryName(s))
			lastIsStr = true
			continue
		}
		m := obj(c)
		n := intField(m, "count")
		cat := featCategoryName(str(m, "category"))
		if listMode {
			parts = append(parts, strconv.Itoa(n)+"× "+cat)
		} else {
			parts = append(parts, numberToText(n)+" "+cat)
		}
		lastIsStr = false
	}
	if listMode {
		return "Any " + strings.Join(parts, "/")
	}
	return "Any " + conjunct(parts, ", ", " or ") + " Feat" + pick(lastIsStr, "", "s")
}

// prereqNamed renders race and background prerequisites.
func prereqNamed(v []any, listMode, classic, isRace bool) string {
	var parts []string
	for i, x := range v {
		m := obj(x)
		name := str(m, "name")
		var s string
		switch {
		case listMode:
			s = textutil.TitleCase(name)
		case str(m, "displayEntry") != "":
			s = str(m, "displayEntry")
		case i == 0 || !classic:
			s = textutil.TitleCase(name)
		default:
			s = name
		}
		if sub, ok := m["subrace"]; ok && isRace && sub != nil {
			s += " (" + text(sub) + ")"
		}
		parts = append(parts, s)
	}
	if listMode {
		return strings.Join(parts, "/")
	}
	s := conjunct(parts, ", ", " or ")
	if isRace && !classic {
		s += " Species"
	}
	return s
}

var abilityFull = map[string]string{"str": "Strength", "dex": "Dexterity", "con": "Constitution",
	"int": "Intelligence", "wis": "Wisdom", "cha": "Charisma"}

func abilityName(ab string) string {
	if n, ok := abilityFull[ab]; ok {
		return n
	}
	return ab
}

// sortedAbilities returns m's ability keys in Str, Dex, … order (JS keeps
// insertion order, which in the data is this order), others after.
func sortedAbilities(m map[string]any, skip ...string) []string {
	var keys []string
	for k := range m {
		if !contains(skip, k) {
			keys = append(keys, k)
		}
	}
	idx := func(k string) int {
		for i, a := range abilityOrder {
			if a == k {
				return i
			}
		}
		return len(abilityOrder)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		if idx(keys[i]) != idx(keys[j]) {
			return idx(keys[i]) < idx(keys[j])
		}
		return keys[i] < keys[j]
	})
	return keys
}

func prereqAbility(v []any, listMode, classic bool) string {
	// One value for every ability ("Strength or Dexterity 13+") is stated once.
	allEqual, first := true, ""
	for _, ab := range v {
		for _, req := range obj(ab) {
			r := text(req)
			if first == "" {
				first = r
			} else if r != first {
				allEqual = false
			}
		}
	}
	if first == "" {
		allEqual = false
	}
	higher := pick(classic, " or higher", "+")
	hadMultiple, hadMultiMultiple := false, false
	var options []string
	for _, ab := range v {
		m := obj(ab)
		if allEqual {
			abs := sortedAbilities(m)
			hadMultiple = hadMultiple || len(abs) > 1
			names := make([]string, len(abs))
			for i, a := range abs {
				if listMode {
					names[i] = upperFirstStr(a)
				} else {
					names[i] = abilityName(a)
				}
			}
			if listMode {
				options = append(options, strings.Join(names, ", "))
			} else {
				options = append(options, conjunct(names, ", ", " and "))
			}
			continue
		}
		groups := map[int][]string{}
		for _, a := range sortedAbilities(m) {
			n, _ := num(m[a])
			groups[n] = append(groups[n], a)
		}
		var reqs []int
		for r := range groups {
			reqs = append(reqs, r)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(reqs)))
		isMulti := false
		var byScore []string
		for _, r := range reqs {
			abs := groups[r]
			if len(abs) > 1 {
				hadMultiple, hadMultiMultiple, isMulti = true, true, true
			}
			names := make([]string, len(abs))
			for i, a := range abs {
				if listMode {
					names[i] = upperFirstStr(a)
				} else {
					names[i] = abilityName(a)
				}
			}
			if listMode {
				byScore = append(byScore, strings.Join(names, ", ")+" "+strconv.Itoa(r)+"+")
			} else {
				byScore = append(byScore, conjunct(names, ", ", " and ")+" "+strconv.Itoa(r)+higher)
			}
		}
		switch {
		case listMode && (isMulti || len(byScore) > 1):
			options = append(options, "("+strings.Join(byScore, " & ")+")")
		case listMode:
			options = append(options, strings.Join(byScore, " & "))
		case isMulti:
			options = append(options, conjunct(byScore, "; ", " and "))
		default:
			options = append(options, conjunct(byScore, ", ", " and "))
		}
	}
	if listMode {
		s := strings.Join(options, "/")
		if allEqual {
			s += " " + first + "+"
		}
		return s
	}
	complex := hadMultiMultiple || hadMultiple || !allEqual
	joiner := ", "
	switch {
	case hadMultiMultiple:
		joiner = " - "
	case hadMultiple:
		joiner = "; "
	}
	s := conjunct(options, joiner, pick(complex, " {@i or} ", " or "))
	if allEqual {
		s += " " + first + higher
	}
	return s
}

var armorAbv = map[string]string{"light": "l.", "medium": "m.", "heavy": "h."}
var weaponAbv = map[string]string{"simple": "s.", "martial": "m."}

func prereqProficiency(v []any, listMode, classic bool) (string, error) {
	if !listMode && len(v) > 1 {
		allOne := true
		for _, o := range v {
			allOne = allOne && len(obj(o)) == 1
		}
		if allOne {
			for _, prop := range []string{"weapon", "weaponGroup", "skill", "tool"} {
				ok := true
				var vals []string
				for _, o := range v {
					x := obj(o)[prop]
					if prop == "skill" || prop == "tool" {
						l := list(x)
						if len(l) != 1 {
							ok = false
							break
						}
						vals = append(vals, textutil.TitleCase(text(l[0])))
					} else {
						s, isStr := x.(string)
						if !isStr {
							ok = false
							break
						}
						vals = append(vals, s)
					}
				}
				if !ok {
					continue
				}
				switch prop {
				case "weapon":
					return "Proficiency with a " + conjunct(vals, ", ", " or ") + " weapon", nil
				case "weaponGroup":
					for i := range vals {
						vals[i] = textutil.TitleCase(vals[i])
					}
					return conjunct(vals, ", ", " or ") + " Weapon Proficiency", nil
				case "skill":
					for i := range vals {
						vals[i] = "{@skill " + vals[i] + "}"
					}
					return "Proficiency in the " + conjunct(vals, ", ", " or ") + " skill", nil
				case "tool":
					return "Proficiency with " + conjunct(vals, ", ", " or "), nil
				}
			}
		}
	}
	var parts []string
	for _, o := range v {
		m := obj(o)
		var keys []string
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var ps []string
		for _, typ := range keys {
			p := m[typ]
			ps2 := text(p)
			switch typ {
			case "armor":
				if ps2 == "shield" {
					switch {
					case listMode && classic:
						ps = append(ps, "Prof "+ps2)
					case listMode:
						ps = append(ps, textutil.TitleCase(ps2)+" Trai.")
					case classic:
						ps = append(ps, "Proficiency with "+ps2+"s")
					default:
						ps = append(ps, textutil.TitleCase(ps2)+" Training")
					}
					continue
				}
				abv := armorAbv[ps2]
				if abv == "" {
					abv = ps2
				}
				switch {
				case listMode && classic:
					ps = append(ps, "Prof "+abv+" armor")
				case listMode:
					ps = append(ps, textutil.TitleCase(abv)+" Armor Trai.")
				case classic:
					ps = append(ps, "Proficiency with "+ps2+" armor")
				default:
					ps = append(ps, textutil.TitleCase(ps2)+" Armor Training")
				}
			case "weapon", "weaponGroup":
				abv := weaponAbv[ps2]
				if abv == "" {
					abv = ps2
				}
				switch {
				case listMode && typ == "weapon":
					ps = append(ps, "Prof "+abv+" weapon")
				case listMode:
					ps = append(ps, "Prof "+abv+" weapons")
				case typ == "weapon":
					ps = append(ps, "Proficiency with a "+ps2+" weapon")
				default:
					ps = append(ps, textutil.TitleCase(ps2)+" Weapon Proficiency")
				}
			case "skill", "tool":
				noun := map[string][2]string{"skill": {"Skill Proficiency", "Proficiency in a skill"},
					"tool": {"Tool Proficiency", "Proficiency with a Tool"}}[typ]
				if p == true {
					ps = append(ps, pick(listMode, noun[0], noun[1]))
					continue
				}
				names := toStrings(p)
				for i := range names {
					names[i] = textutil.TitleCase(names[i])
				}
				switch {
				case listMode:
					ps = append(ps, strings.Join(names, "+"))
				case typ == "skill":
					for i := range names {
						names[i] = "{@skill " + names[i] + "}"
					}
					ps = append(ps, "Proficiency in the "+conjunct(names, ", ", " and ")+" skill"+pick(len(names) == 1, "", "s"))
				default:
					ps = append(ps, "Proficiency with "+conjunct(names, ", ", " and "))
				}
			default:
				return "", fmt.Errorf("prerequisite: unhandled proficiency %q", typ)
			}
		}
		if listMode {
			parts = append(parts, conjunct(ps, "+", "+"))
		} else {
			parts = append(parts, conjunct(ps, ", ", " and "))
		}
	}
	if listMode {
		return strings.Join(parts, "/"), nil
	}
	return conjunct(parts, ", ", " or "), nil
}

var focusNames = map[string]string{"arcane": "Arcane Focus", "druid": "Druidic Focus", "holy": "Holy Symbol",
	"artisansTool": "Artisan’s Tools"}

func prereqFocus(v any, listMode, classic bool) string {
	if listMode {
		if v == true {
			return "Spellcasting Focus"
		}
		var out []string
		for _, n := range toStrings(v) {
			if f, ok := focusNames[n]; ok {
				out = append(out, f)
			} else {
				out = append(out, "Spellcasting "+textutil.TitleCase(n))
			}
		}
		return strings.Join(out, "/")
	}
	suffix := pick(classic, "spellcasting focus", "{@variantrule Spellcasting Focus|XPHB}")
	if v == true {
		return "Ability to use a " + suffix
	}
	var out []string
	for i, n := range toStrings(v) {
		f, known := focusNames[n]
		if i == 0 {
			art := article(pick(known, f, n))
			if !known {
				out = append(out, art+" "+n)
			} else {
				out = append(out, art+" {@item "+f+pick(classic, "", "|XPHB")+"}")
			}
			continue
		}
		if !known {
			out = append(out, n)
		} else {
			out = append(out, "{@item "+f+pick(classic, "", "|XPHB")+"}")
		}
	}
	return "Ability to use " + conjunct(out, ", ", " or ") + " as a " + suffix
}

func article(s string) string {
	if s != "" && strings.ContainsAny(strings.ToLower(s[:1]), "aeiou") {
		return "an"
	}
	return "a"
}

var pactNames = map[string]string{"Chain": "Pact of the Chain", "Tome": "Pact of the Tome",
	"Blade": "Pact of the Blade", "Talisman": "Pact of the Talisman"}

func pactName(p string) string {
	if n, ok := pactNames[p]; ok {
		return n
	}
	return p
}

func featCategoryName(c string) string { return schema.FeatCategoryName(c) }

// conjunct ports Array.prototype.joinConjunct(joiner, lastJoiner): with
// three or more items the last joiner is preceded by joiner trimmed (the
// Oxford comma).
func conjunct(items []string, joiner, last string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + last + items[1]
	}
	return strings.Join(items[:len(items)-1], joiner) + strings.TrimSpace(joiner) + last + items[len(items)-1]
}

// commonSuffixWords ports MiscUtil.findCommonSuffix with word boundaries.
func commonSuffixWords(strs []string) string {
	if len(strs) == 0 {
		return ""
	}
	var common []string
	lenMax := -1
	for i, s := range strs {
		lenMax = max(lenMax, len(s))
		tks := strings.Split(s, " ")
		for l, r := 0, len(tks)-1; l < r; l, r = l+1, r-1 {
			tks[l], tks[r] = tks[r], tks[l]
		}
		if i == 0 {
			common = tks
			continue
		}
		n := min(len(tks), len(common))
		common = common[:n]
		for j := 0; j < n; j++ {
			if common[j] != tks[j] {
				common = common[:j]
				break
			}
		}
	}
	if len(common) == 0 {
		return ""
	}
	for l, r := 0, len(common)-1; l < r; l, r = l+1, r-1 {
		common[l], common[r] = common[r], common[l]
	}
	out := strings.Join(common, " ")
	if len(out) == lenMax {
		return out
	}
	return " " + out
}

func ordinalForm(n int) string {
	s := strconv.Itoa(n)
	switch j, k := n%10, n%100; {
	case j == 1 && k != 11:
		return s + "st"
	case j == 2 && k != 12:
		return s + "nd"
	case j == 3 && k != 13:
		return s + "rd"
	}
	return s + "th"
}

var smallNumbers = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
	"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty"}

// numberToText covers the small counts prerequisites use.
func numberToText(n int) string {
	if n >= 0 && n < len(smallNumbers) {
		return smallNumbers[n]
	}
	return strconv.Itoa(n)
}

func pick(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func anyContains(ss []string, sub string) bool {
	for _, s := range ss {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
