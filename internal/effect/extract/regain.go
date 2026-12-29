package extract

import (
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/effect"
)

// Paying to use something again before a rest: "unless you expend a level
// 3+ spell slot to restore your use of it", "you can also restore your use
// of it by expending one use of your Bardic Inspiration".
const (
	slotCost = `(?:(?:a|an|one) (?:level (\d)\+? |(\d)\w\w-level (?:or higher )?)?(pact magic |warlock )?spell slot(?: of (?:(\d)\w\w level or higher|any level))?)`
	poolCost = `(?:(a|an|\d+|one|two|three|four|five|six|seven) (?:uses? of (?:your )?)?(` + poolNames + `))`
	useBack  = `(?:restore|regain) (?:your use of (?:it|this)|(?:a|one) use of (?:it|the feature|this)|the use of (?:it|this)|uses\b)`
	// useAgain ends "you can't do so again … unless you expend a spell slot".
	useAgain = `(?: to (?:use|share|conjure|summon|create|do) (?:this feature|it|one|this)(?: again)?| on it)?(?: \(no action required\))?\.`
)

var restoreRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:expend|spend) (?:` + slotCost + `|` + poolCost + `)(?: for each use you want| \(no action required\))* to ` + useBack),
	regexp.MustCompile(`(?i)\bagain (?:until|before) [^.]*?(?:unless you|or(?: until you)?) (?:expend|spend) (?:` + slotCost + `|` + poolCost + `)` + useAgain),
	regexp.MustCompile(`(?i)\b` + useBack + `[^.]{0,20}? by (?:expending|spending) (?:` + slotCost + `|` + poolCost + `)`),
}

// readRestore reads what a feature can be used again for; nil if nothing.
// rest is the text without it.
func readRestore(name, text string) (r *effect.Regain, rest string) {
	for _, re := range restoreRes {
		m := re.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[m[2*i]:m[2*i+1]]
		}
		r = &effect.Regain{Name: name, What: name, Amount: "1"}
		if pool := part(6); pool != "" {
			r.For = pools[strings.ToLower(strings.Fields(pool)[0])]
			n, err := strconv.Atoi(part(5))
			if err != nil {
				n = numberWords[strings.ToLower(part(5))]
			}
			r.Cost = count(max(n, 1))
		} else if r.For = effect.SpellSlot; part(3) != "" {
			r.For = effect.PactSlot
		} else {
			r.Cost = effect.Amount(part(1) + part(2) + part(4))
		}
		return r, text[:m[0]] + text[m[1]:]
	}
	return nil, text
}
