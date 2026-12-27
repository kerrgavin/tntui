package extract

import (
	"regexp"
	"slices"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/entries"
)

// Choices that aren't for good: "Whenever you finish a Long Rest, you can
// change your choice".
var (
	changeRe  = regexp.MustCompile(`(?i)\b(?:whenever|when) you finish a (short|long)\b`)
	changedRe = regexp.MustCompile(`(?i)\b(?:change|replace|swap)\b[^.]*\b(?:choices?|chosen|chose|model|kinds?)\b`)
	// modelRe leads into parts one of which is chosen, where it's then said
	// that it can be changed.
	modelRe = regexp.MustCompile(`(?i)\bchoose one of the following\b`)
)

// readChange is the rest after which a feature's choice can be changed; ""
// if its text doesn't say.
func readChange(text string) string {
	for _, s := range sentences(text) {
		if m := changeRe.FindStringSubmatch(s); m != nil && changedRe.MatchString(s) {
			if strings.EqualFold(m[1], "short") {
				return effect.ResetShort // or a long one
			}
			return effect.ResetLong
		}
	}
	return ""
}

// changing marks the choices in list that text says can be changed. An
// ability raised by the same feature is for good.
func changing(text string, list []effect.Effect) []effect.Effect {
	rest := readChange(text)
	if rest == "" {
		return list
	}
	list = slices.Clone(list)
	for i, e := range list {
		if c := e.Choose; c != nil && c.Change == "" && slices.Contains([]string{effect.Option, effect.Mastery, effect.Resistance}, c.What) {
			with := *c
			with.Change = rest
			list[i].Choose = &with
		}
	}
	return list
}

// modelsIn finds the parts among ns of which one is chosen until a rest, as
// an armorer's models are, whose text says so before them. n is where they
// start, 0 if there are none.
func modelsIn(ns entries.Nodes) (n int, named []entries.Entries) {
	n = slices.IndexFunc(ns, func(n entries.Node) bool {
		e, ok := n.(entries.Entries)
		return ok && (e.Name != "" || len(namedIn(e.Children)) > 1)
	})
	if n < 1 {
		return 0, nil
	}
	lead, parts := text(ns[:n]), ns[n:]
	if e := parts[0].(entries.Entries); e.Name == "" && len(parts) == 1 {
		parts = e.Children
	}
	named = namedIn(parts)
	if len(named) < 2 || len(named) != len(parts) || readChange(lead) == "" || !oneOfRe.MatchString(lead) && !modelRe.MatchString(lead) {
		return 0, nil
	}
	return n, named
}
