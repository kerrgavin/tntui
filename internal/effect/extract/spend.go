package extract

import (
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/effect"
)

// poolNames are the uses other features spend.
const poolNames = `ki points?|focus points?|sorcery points?|superiority di(?:e|ce)|psionic energy di(?:e|ce)|bardic inspiration|channel divinity|wild shape|rage`

// What a feature costs, as the books put it: "you can spend 2 ki points",
// "expend one use of your Bardic Inspiration", "use your Channel Divinity".
var (
	spendRe = regexp.MustCompile(`(?i)\b(?:expend|spend|expending|spending) (a|an|\d+|one|two|three|four|five|six|seven) (?:uses? of (?:your )?)?(` +
		poolNames + `)\b`)
	channelRe = regexp.MustCompile(`(?i)\b(?:use|using) your (channel divinity)\b`)
	// Said of when something is spent, or isn't: not a cost.
	notSpentRe = regexp.MustCompile(`(?i)\b(?:(?:whenever|when|if|after|once|time|until|unless) you|without|instead of) (?:can )?$`)
	pools      = map[string]string{"ki": "Ki Points", "focus": "Focus Points", "sorcery": "Sorcery Points", "superiority": "Superiority Dice",
		"psionic": "Psionic Energy Dice", "bardic": "Bardic Inspiration", "channel": "Channel Divinity", "wild": "Wild Shape", "rage": "Rages"}
)

// readSpend reads what using a feature costs; nil if its text doesn't say.
func readSpend(name, text string) *effect.Spend {
	from := func(s string) string { return pools[strings.ToLower(strings.Fields(s)[0])] }
	spent := func(at int, pool, n string) *effect.Spend {
		pool = from(pool)
		if notSpentRe.MatchString(text[:at]) || strings.EqualFold(name, pool) || strings.EqualFold(name+"s", pool) {
			return nil
		}
		s := &effect.Spend{Name: name, From: pool}
		if v, err := strconv.Atoi(n); err == nil {
			s.Cost = count(v)
		} else {
			s.Cost = count(max(numberWords[strings.ToLower(n)], 1))
		}
		return s
	}
	for _, m := range spendRe.FindAllStringSubmatchIndex(text, -1) {
		if s := spent(m[0], text[m[4]:m[5]], text[m[2]:m[3]]); s != nil {
			return s
		}
	}
	for _, m := range channelRe.FindAllStringSubmatchIndex(text, -1) {
		if s := spent(m[0], text[m[2]:m[3]], ""); s != nil {
			return s
		}
	}
	return nil
}
