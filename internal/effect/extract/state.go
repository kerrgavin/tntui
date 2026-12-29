package extract

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
)

// Advantage and speeds, as the books put them: "you have advantage on
// saving throws against poison", "you gain a flying speed of 30 feet". Those
// that last a while are switched on (an "active NAME" condition); those that
// depend on anything else that isn't understood are left out.

var (
	advantageRe = regexp.MustCompile(`(?i)\byou (?:also )?(?:have|gain) advantage on ([^.;:]+)`)

	// What makes a sentence true only at times.
	levelRe   = regexp.MustCompile(`(?i)\b(?:starting|beginning|at|by|when you reach) (?:at )?\d+\w\w[ -]level\b`)
	ragingRe  = regexp.MustCompile(`(?i)\bwhile (?:you(?:'re| are) )?raging\b|\bwhile your rage is active\b`)
	wearingRe = regexp.MustCompile(`(?i)\b(?:while|when|if|as long as) (?:you(?:'re| are)? |it's |the \w+ is |this \w+ is )?(?:wear(?:ing)?|worn|hold(?:ing)?|carry(?:ing)?|wield(?:ing)?|attuned)\b[^,.:]*`)
	noHeavyRe = regexp.MustCompile(`(?i),? ?\b(?:while|if|as long as|when) you (?:aren't|are not|'re not) wearing (medium or )?heavy armor\b`)
	lastsRe   = regexp.MustCompile(`(?i)\b(?:for|lasts?(?: for)?) (?:up to )?(?:the next )?(?:1|10|one|ten) (?:minutes?|hours?)\b|\bwhile (?:you(?:'re| are) )?(?:transformed|in this form|shifted|(?:it|this \w+|the \w+|your \w+) is active)\b|\bfor the duration\b|\bduring that time\b|\bwhile active\b|\bwhile (?:this|the|your) [^.,:]{0,40}\bactive\b|\bwhile the spectral\b`)
	momentRe  = regexp.MustCompile(`(?i)\b(?:until|next|this turn|that turn|on the turn|on your turn|the same turn|first (?:round|turn))\b`)
	dependsRe = regexp.MustCompile(`(?i)\b(?:while|when|whenever|if|unless|once|after|instead|each time|as long as|during|as an? (?:action|bonus action|magic action|reaction)|creatures?|allies|ally|companion|familiar|beast|mount|choose)\b`)
	awakeRe   = regexp.MustCompile(`(?i),? ?\b(?:unless|if|while) you(?:'re| are| have| aren't| don't have)(?: not)?(?: the)? incapacitated(?: condition)?`)
	// oneAtATimeRe leads into parts of which only some hold.
	oneAtATimeRe = regexp.MustCompile(`(?i)\b(?:choose one of the following|(?:gain|gains) one of the following|one of the following (?:options|benefits|effects))\b`)
	followRe     = regexp.MustCompile(`(?i)\bfollowing (?:benefits?|effects?|traits?|features?|properties)\b[^.:]*:?`)
	negatedRe    = regexp.MustCompile(`(?i)\bdisadvantage\b`)
)

// lasting works out when something said in a sentence of text counts. at is
// where the sentence starts, before and after the parts of it around what's
// said. ok is false when it depends on what isn't known.
func lasting(name, text string, at int, before, after string, item bool) (when []string, ok bool) {
	around := before + " … " + after
	if momentRe.MatchString(around) || negatedRe.MatchString(before) {
		return nil, false
	}
	// A list's items hold under the sentence that leads into it.
	lead := ""
	for _, s := range sentences(text[:at]) {
		if followRe.MatchString(s) {
			lead = s
		}
	}
	around = awakeRe.ReplaceAllString(around, "")
	around = levelRe.ReplaceAllString(around+" "+lead, "")
	if m := noHeavyRe.FindStringSubmatch(around); m != nil {
		if around = noHeavyRe.ReplaceAllString(around, ""); m[1] != "" {
			when = append(when, "no medium armor")
		} else {
			when = append(when, "no heavy armor")
		}
	}
	if ragingRe.MatchString(around) {
		around = ragingRe.ReplaceAllString(around, "")
		when = append(when, effect.WhenActive("Rage"))
	}
	if item {
		around = wearingRe.ReplaceAllString(around, "")
	}
	// How long it lasts can be said earlier, for the whole feature.
	if m := lastsRe.FindString(around); m != "" || lastsRe.MatchString(text[:at]) {
		return append(when, effect.WhenActive(name)), true
	}
	return when, !dependsRe.MatchString(around)
}

var (
	advSkillRe = regexp.MustCompile(`\((` + strings.Join(effect.Skills, "|") + `)\)`)
	// onlyRe starts what limits an advantage: "against poison".
	onlyRe     = regexp.MustCompile(`(?i)\b(?:against|to|that|made|you|when|which|with|in|from|involving|by|related|for|while|of|if|forced)\b.*$`)
	advFillRe  = regexp.MustCompile(`(?i)^(?:and |or |all |any |a |an |every |the |your |on |other )+`)
	advYouRe   = regexp.MustCompile(`(?i)^(?:that )?you (?:are |'re )?(?:make|made|forced to make) |^made `)
	advTailRe  = regexp.MustCompile(`(?i),? (?:and|but) (?:you|magic|it|the|can't|your|spell attacks?)\b.*$|, (?:as well|even|which|you|as the)\b.*$`)
	advSplitRe = regexp.MustCompile(`(?i),\s*(?:and |or )?| and | or `)
)

// advantageOn reads what the advantage is on: "Wisdom (Perception) checks
// that rely on smell" is Perception, only "that rely on smell".
func advantageOn(s string) (on []string, only string) {
	s = strings.TrimSpace(advTailRe.ReplaceAllString(s, ""))
	head := s
	if m := onlyRe.FindStringIndex(s); m != nil {
		head, only = strings.TrimSpace(s[:m[0]]), strings.TrimSpace(advYouRe.ReplaceAllString(s[m[0]:], ""))
	}
	head = strings.TrimRight(head, " ,")
	if i := strings.LastIndex(only, "("); i > strings.LastIndex(only, ")") {
		only = strings.TrimSpace(only[:i]) // the sentence was cut inside it
	}
	var bare []string // abilities whose kind comes later: "Wisdom and Charisma saving throws"
	for _, x := range advSplitRe.Split(head, -1) {
		x = strings.TrimSpace(advFillRe.ReplaceAllString(strings.TrimSpace(x)+" ", ""))
		if x == "" {
			continue
		}
		if m := advSkillRe.FindStringSubmatch(x); m != nil {
			on = append(on, m[1])
			continue
		}
		low := strings.TrimSuffix(strings.ToLower(x), "s")
		first, rest, _ := strings.Cut(low, " ")
		i := slices.IndexFunc(abilityNames, func(a string) bool { return strings.ToLower(a) == first })
		kind := map[string]string{"saving throw": "saves", "check": "checks", "ability check": "checks"}
		switch {
		case low == "death saving throw":
			on = append(on, "death saves")
		case low == "initiative" || low == "initiative roll":
			on = append(on, "initiative")
		case slices.Contains(effect.Skills, x):
			on = append(on, x)
		case i >= 0 && rest == "":
			bare = append(bare, effect.Abilities[i])
		case kind[low] != "" && len(bare) == 0:
			on = append(on, kind[low])
		case kind[low] != "" || i >= 0 && kind[rest] != "":
			k := kind[low]
			if i >= 0 {
				bare, k = append(bare, effect.Abilities[i]), kind[rest]
			}
			for _, a := range bare {
				on = append(on, a+" "+k)
			}
			bare = nil
		default:
			return nil, ""
		}
	}
	if only == "made" || only == "you make" {
		only = ""
	}
	if len(bare) > 0 || len(only) > 100 {
		return nil, ""
	}
	return on, only
}

// readAdvantage reads the advantage a feature's text gives.
func readAdvantage(name, text string, item bool) []effect.Effect {
	var out []effect.Effect
	each(text, func(at int, s string) {
		for _, m := range advantageRe.FindAllStringSubmatchIndex(s, -1) {
			said := s[m[2]:m[3]]
			// The time it holds for isn't part of what it's on.
			clean := noHeavyRe.ReplaceAllString(ragingRe.ReplaceAllString(lastsRe.ReplaceAllString(said, ""), ""), "")
			on, only := advantageOn(strings.TrimSpace(awakeRe.ReplaceAllString(wearingRe.ReplaceAllString(clean, ""), "")))
			if len(on) == 0 || dependsRe.MatchString(only) && !strings.HasPrefix(only, "against") {
				continue
			}
			when, ok := lasting(name, text, at, s[:m[0]], strings.TrimSuffix(said, only)+s[m[3]:], item)
			if ok && !momentRe.MatchString(said) {
				out = append(out, effect.Effect{When: when, Advantage: &effect.Advantage{On: on, Only: only}})
			}
		}
	})
	return out
}

var (
	modeWord = `(climb|fly|swim|burrow|climbing|flying|swimming|burrowing)`
	speedRe  = regexp.MustCompile(`(?i)\byou (?:also |then )?(?:have|gain) (?:both )?an? ` + modeWord + ` speed(?: and an? ` + modeWord + ` speed)?(?: (?:of (\d+) feet|equal to (?:your|twice your) (?:current )?(?:walking )?speed))`)
	andSpeed = regexp.MustCompile(`(?i)\band you (?:have|gain) an? ` + modeWord + ` speed (?:of (\d+) feet|equal to your (?:walking )?speed)`)
	fasterRe = regexp.MustCompile(`(?i)\byour (?:base )?(?:walking )?speed (?:increases|is increased) (by|to) (\d+)(?: feet)?`)
	modes    = map[string]string{"cl": "climb", "fl": "fly", "sw": "swim", "bu": "burrow"}
)

// readSpeeds reads other ways of moving, and faster ones. A species' own
// speed holds its increases already.
func readSpeeds(name, text string, item, species bool) []effect.Effect {
	var out []effect.Effect
	each(text, func(at int, s string) {
		for _, re := range []*regexp.Regexp{speedRe, andSpeed} {
			for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
				part := func(i int) string {
					if 2*i >= len(m) || m[2*i] < 0 {
						return ""
					}
					return s[m[2*i]:m[2*i+1]]
				}
				feet := part(2)
				words := []string{part(1)}
				if re == speedRe {
					if feet = part(3); part(2) != "" {
						words = append(words, part(2))
					}
				}
				when, ok := lasting(name, text, at, s[:m[0]], s[m[1]:], item)
				if !ok {
					continue
				}
				var speeds []string
				for _, w := range words {
					sp := modes[strings.ToLower(w[:2])]
					if feet != "" {
						sp += " " + feet + " ft."
					}
					speeds = append(speeds, sp)
				}
				out = append(out, effect.Effect{When: when, Grant: &effect.Grant{Speeds: speeds}})
			}
		}
		for _, m := range fasterRe.FindAllStringSubmatchIndex(s, -1) {
			when, ok := lasting(name, text, at, s[:m[0]], s[m[1]:], item)
			if !ok || species && len(when) == 0 {
				continue
			}
			n, _ := strconv.Atoi(s[m[4]:m[5]])
			if strings.EqualFold(s[m[2]:m[3]], "to") {
				out = append(out, effect.Effect{When: when, Grant: &effect.Grant{Speeds: []string{"walk " + strconv.Itoa(n) + " ft."}}})
			} else {
				out = append(out, effect.Effect{When: when, Bonus: &effect.Bonus{To: []string{"speed"}, Add: effect.Number(n)}})
			}
		}
	})
	return out
}

// during puts effects under a switch, unless they have one.
func during(state string, list []effect.Effect) []effect.Effect {
	for i, e := range list {
		if state != "" && !slices.ContainsFunc(e.When, func(w string) bool { _, ok := effect.Active(w); return ok }) {
			list[i].When = append(e.When, effect.WhenActive(state))
		}
	}
	return list
}

func changesSpeed(e effect.Effect) bool {
	return e.Grant != nil && len(e.Grant.Speeds) > 0 || e.Bonus != nil && slices.Contains(e.Bonus.To, "speed")
}

// each calls f with every sentence of text and where it starts.
func each(text string, f func(at int, s string)) {
	at := 0
	for _, s := range strings.SplitAfter(text, ". ") {
		f(at, s)
		at += len(s)
	}
}
