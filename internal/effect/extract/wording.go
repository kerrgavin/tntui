package extract

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/markup"
)

// Proficiencies: "you gain proficiency with medium armor, shields, and
// martial weapons". Anything not understood in full is reported rather than
// guessed at.

var (
	gainRe = regexp.MustCompile(`(?i)\b(?:gains?|have|has|become|becomes)\s+(?:also\s+)?(?:proficien(?:cy|t)|training)\s+(?:with|in)\s`)
	// chooseGainRe also matches "you choose to gain proficiency in".
	partRe = regexp.MustCompile(`(?i)\b(?:proficien(?:cy|t)|training)\s+(?:with|in)\s+`)
	// These sentences speak of a proficiency, but don't simply give one.
	notGivenRe = regexp.MustCompile(`(?i)\b(?:while|until|whenever|for \d+|when you finish|each time|if you already|if you are already|if you fail|if you have|if your|with which (?:you|it)|in which (?:you|it)|regardless|you lose|optional|a creature|the creature|sidekick)\b`)
	elseRe     = regexp.MustCompile(`(?i),? (?:or )?if you (?:(?:already|don't already) have|lack) (?:it|them|this|one).*$`)
	andYouRe   = regexp.MustCompile(`(?i)(?:,? and|,|;) (?:you|it|he or she)\b.*$`)
	joinRe     = regexp.MustCompile(`(?i)(?:,? and|,)\s*(?:you (?:also )?(?:gain|have))?\s*$`)
	parenRe    = regexp.MustCompile(` \([^)]*\)`)

	countWord    = `(one|two|three|four|five|another|an?|\d+)`
	skillListRe  = regexp.MustCompile(`(?i)^(?:your choice of )?` + countWord + ` (?:more )?(?:of (?:the following|these) )?skills?(?: proficienc(?:y|ies))?(?: of your choice)?(?: from the following(?: list)?)?(?:: (.+))?$`)
	skillClassRe = regexp.MustCompile(`(?i)^` + countWord + ` skills? of your choice from the (?:list of )?skills?(?: list)? available to `)
	skillNameRe  = regexp.MustCompile(`(?i)^(?:either )?the (.+?) skills?$`)
	saveRe       = regexp.MustCompile(`(?i)^(.+?) saving throws?$`)
	toolTypeRe   = regexp.MustCompile(`(?i)^` + countWord + ` (?:other )?(?:types? of |kinds? of )?(artisan's tools|gaming sets?|musical instruments?) of your choice$`)
	toolOrRe     = regexp.MustCompile(`(?i)^your choice of (.+?) or (.+)$`)
	armorNameRe  = regexp.MustCompile(`(?i)^(light|medium|heavy)(?: armor)?$`)
	filteredRe   = regexp.MustCompile(`(?i)^(?:all )?((?:\w+ )*weapons) (?:that|with) .*propert(?:y|ies)$`)
	plainNameRe  = regexp.MustCompile(`(?i)^[a-z][a-z' -]*$`)
	toolWordRe   = regexp.MustCompile(`(?i)\b(?:tools|kit|supplies|utensils|set|instruments?|vehicles)\b`)
	speakRe      = regexp.MustCompile(`(?i)\blearn to speak, read, and write ([A-Z]\w+)`)
)

var numberWords = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7}

func countOf(s string) int {
	if n, ok := numberWords[strings.ToLower(s)]; ok {
		return n
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return 1 // "another", "a"
}

// readProficiencies reads the proficiencies a feature's text gives. unread are
// the sentences that give one in words it doesn't understand.
func readProficiencies(text string) (out []effect.Effect, unread []string) {
	for _, s := range sentences(text) {
		if m := speakRe.FindStringSubmatch(s); m != nil && !notGivenRe.MatchString(s) {
			out = append(out, effect.Effect{Grant: &effect.Grant{Languages: []string{m[1]}}})
		}
		cut := elseRe.ReplaceAllString(s, "")
		at := gainRe.FindStringIndex(cut)
		if at == nil || notGivenRe.MatchString(cut) {
			continue
		}
		rest := cut[at[0]:]
		parts := partRe.FindAllStringIndex(rest, -1)
		ok := true
		var got []effect.Effect
		for i, p := range parts {
			end := len(rest)
			if i+1 < len(parts) {
				end = parts[i+1][0]
			}
			inSkill := strings.Contains(strings.ToLower(rest[p[0]:p[1]]), " in")
			obj := strings.TrimSuffix(strings.TrimSpace(joinRe.ReplaceAllString(rest[p[1]:end], "")), ".")
			obj = andYouRe.ReplaceAllString(obj, "")
			// "with one type of tools and in two skills"
			for _, o := range strings.Split(obj, " and in ") {
				e, fine := readObject(strings.TrimSpace(parenRe.ReplaceAllString(o, "")), inSkill)
				got, ok = append(got, e...), ok && fine
			}
		}
		if !ok {
			unread = append(unread, s)
			continue
		}
		out = append(out, got...)
	}
	return out, unread
}

func sentences(text string) []string {
	var out []string
	for _, s := range strings.SplitAfter(text, ". ") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func skillsIn(s string) []string {
	var out []string
	for _, k := range effect.Skills {
		if strings.Contains(strings.ToLower(s), strings.ToLower(k)) {
			out = append(out, k)
		}
	}
	return out
}

// readObject reads what the proficiency is with or in. ok is false when
// any of it isn't understood.
func readObject(o string, in bool) ([]effect.Effect, bool) {
	choose := func(what string, n int, from []string) ([]effect.Effect, bool) {
		return []effect.Effect{{Choose: &effect.Choose{What: what, Count: count(n), From: from}}}, true
	}
	grant := func(g effect.Grant) ([]effect.Effect, bool) { return []effect.Effect{{Grant: &g}}, true }
	if strings.EqualFold(o, "all skills") {
		return grant(effect.Grant{Skills: slices.Clone(effect.Skills)})
	}
	if m := skillClassRe.FindStringSubmatch(o); m != nil {
		return choose(effect.Skill, countOf(m[1]), []string{effect.FromClass})
	}
	if m := skillListRe.FindStringSubmatch(o); m != nil {
		from := skillsIn(m[2])
		if m[2] != "" && len(from) == 0 {
			return nil, false
		}
		return choose(effect.Skill, countOf(m[1]), from)
	}
	if m := skillNameRe.FindStringSubmatch(o); m != nil {
		from := skillsIn(m[1])
		// Every word must be a skill's, or a joining one.
		left := strings.ToLower(m[1])
		for _, k := range from {
			left = strings.ReplaceAll(left, strings.ToLower(k), "")
		}
		for _, w := range strings.FieldsFunc(left, func(r rune) bool { return r == ' ' || r == ',' }) {
			if w != "and" && w != "or" && w != "the" {
				return nil, false
			}
		}
		switch {
		case len(from) == 0:
			return nil, false
		case strings.Contains(m[1], " or "):
			return choose(effect.Skill, 1, from)
		}
		return grant(effect.Grant{Skills: from})
	}
	if m := saveRe.FindStringSubmatch(o); m != nil {
		var saves []string
		for i, a := range abilityNames {
			if strings.EqualFold(m[1], "all") || strings.Contains(m[1], a) {
				saves = append(saves, effect.Abilities[i])
			}
		}
		switch {
		case len(saves) == 0:
			return nil, false
		case strings.Contains(m[1], " or "):
			return choose(effect.Save, 1, saves)
		}
		return grant(effect.Grant{Saves: saves})
	}
	if in {
		return nil, false
	}
	if m := toolOrRe.FindStringSubmatch(o); m != nil && toolWordRe.MatchString(m[1]) && toolWordRe.MatchString(m[2]) {
		return choose(effect.Tool, 1, []string{titled(m[1]), titled(m[2])})
	}
	if m := filteredRe.FindStringSubmatch(o); m != nil {
		return grant(effect.Grant{Weapons: []string{sentenceCase(strings.TrimPrefix(o, "all "))}})
	}
	var g effect.Grant
	var out []effect.Effect
	for _, x := range strings.Split(strings.ReplaceAll(o, " and ", ", "), ",") {
		x = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(x), "and "))
		x = strings.TrimPrefix(strings.TrimPrefix(x, "the "), "all ")
		if x == "" {
			continue
		}
		low := strings.ToLower(x)
		if m := toolTypeRe.FindStringSubmatch(x); m != nil {
			kind := strings.ToLower(m[2])
			switch {
			case strings.HasPrefix(kind, "gaming"):
				kind = "gaming set"
			case strings.HasPrefix(kind, "musical"):
				kind = "instrument"
			}
			e, _ := choose(effect.Tool, countOf(m[1]), []string{kind})
			out = append(out, e...)
			continue
		}
		first, _, _ := strings.Cut(low, " ")
		switch {
		case !plainNameRe.MatchString(x), len(strings.Fields(x)) > 4,
			slices.Contains([]string{"this", "that", "them", "it", "those", "these", "one", "two", "three", "any", "your", "a", "each", "either"}, first),
			strings.Contains(low, " or "), strings.Contains(low, "choice"), strings.Contains(low, "chosen"):
			return nil, false
		case armorNameRe.MatchString(x):
			g.Armor = append(g.Armor, sentenceCase(armorNameRe.FindStringSubmatch(low)[1])+" armor")
		case low == "shields" || low == "shield":
			g.Armor = append(g.Armor, "Shields")
		case toolWordRe.MatchString(x):
			g.Tools = append(g.Tools, titled(x))
		default:
			g.Weapons = append(g.Weapons, sentenceCase(x))
		}
	}
	if len(g.Armor)+len(g.Tools)+len(g.Weapons) > 0 {
		out = append(out, effect.Effect{Grant: &g})
	}
	return out, len(out) > 0
}

func sentenceCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// count leaves out a count of 1, which is what none means.
func count(n int) effect.Amount {
	if n == 1 {
		return ""
	}
	return effect.Number(n)
}

// titled is "Smith's Tools", as tools are named.
func titled(s string) string {
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(s), "the "))
	for i, w := range f {
		if i == 0 || w != "of" && w != "and" {
			f[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		}
	}
	return strings.Join(f, " ")
}

// block is a named part of a feature: the feature itself, or one printed
// inside it, as a subclass's first feature holds the rest of that level's.
type block struct {
	name    string
	text    string            // its own prose, without its blocks'
	options []entries.Entries // when it's "choose one of these"
	count   int
	inner   []block
	// optional is set for the features a table may or may not use.
	optional bool
}

var (
	oneOfRe    = regexp.MustCompile(`(?i)you gain one of the following (?:feature )?(?:options|features) of your choice`)
	optionalRe = regexp.MustCompile(`(?i)^\d+\w\w-level .* optional feature`)
)

// readBlock takes a feature's entries apart.
func readBlock(name string, ns entries.Nodes) block {
	b := block{name: name}
	b.optional = strings.HasPrefix(name, "Optional Rule")
	var walk func(ns entries.Nodes)
	walk = func(ns entries.Nodes) {
		last := ""
		if n, named := modelsIn(ns); n > 0 && len(b.options) == 0 {
			b.options, b.count, ns = named, 1, ns[:n]
		}
		for _, n := range ns {
			switch n := n.(type) {
			case entries.Text:
				t := strings.TrimSpace(markup.Plain(string(n)))
				if optionalRe.MatchString(t) {
					b.optional = true
				}
				if b.text != "" {
					b.text += " "
				}
				b.text += t
				last = t
			case entries.List:
				walk(n.Items)
			case entries.ListItem:
				walk(n.Children)
			case entries.Entries:
				named := namedIn(n.Children)
				switch {
				case len(b.options) == 0 && len(named) > 1 && len(named) == len(n.Children) &&
					(n.Style == entries.StyleOptions && n.Count > 0 || n.Name == "" && oneOfRe.MatchString(last)):
					b.options, b.count = named, max(n.Count, 1)
				case n.Style == entries.StyleOptions: // chosen each time it's used, or by reference
				case n.Name == "":
					walk(n.Children)
				default:
					b.inner = append(b.inner, readBlock(n.Name, n.Children))
				}
			}
		}
	}
	walk(ns)
	return b
}

func namedIn(ns entries.Nodes) []entries.Entries {
	var out []entries.Entries
	for _, n := range ns {
		if e, ok := n.(entries.Entries); ok && e.Name != "" {
			out = append(out, e)
		}
	}
	return out
}
