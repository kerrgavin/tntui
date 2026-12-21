// Package textutil holds text helpers ported from 5etools that both the
// builder and the renderer need.
package textutil

import (
	"regexp"
	"strings"
)

var (
	titleWordRE      = regexp.MustCompile(`\b\w+[^-\x{2014}\s/|]* *`)
	titleLowerRE     = regexp.MustCompile(`(?i)\s(between|beyond|among|from|into|near|onto|over|with|and|but|for|nor|the|von|per|an|as|at|by|in|of|on|or|to|a)`)
	titleUpperRE     = regexp.MustCompile(`\b(Id|Tv|Dm|Ok|Npc|Pc|Tpk|Wip|Dc|D&d|Ac|Hp)\b`)
	titlePluralRE    = regexp.MustCompile(`\b(Ids|Tvs|Dms|Oks|Npcs|Pcs|Tpks|Wips|Dcs)\b`)
	titleCompoundRE  = regexp.MustCompile(`[a-z]-(?:Like|Kreen|Toa)`)
	titlePostPunctRE = regexp.MustCompile(`([;:?!.])(\s*)(\S)`)
)

// TitleCase ports 5etools' String.prototype.toTitleCase (StrUtil). RE2 has no lookaround, so the
// "not inside {@ / {=" lookbehind and the "followed by whitespace"
// lookahead are checked by hand.
func TitleCase(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range titleWordRE.FindAllStringIndex(s, -1) {
		b.WriteString(s[last:m[0]])
		w := s[m[0]:m[1]]
		if m[0] >= 2 && s[m[0]-2] == '{' && (s[m[0]-1] == '@' || s[m[0]-1] == '=') {
			b.WriteString(w)
		} else {
			b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
		}
		last = m[1]
	}
	b.WriteString(s[last:])
	s = b.String()

	b.Reset()
	last = 0
	for _, m := range titleLowerRE.FindAllStringIndex(s, -1) {
		if m[1] < len(s) && strings.ContainsRune(" \t\n\r\f\v", rune(s[m[1]])) {
			b.WriteString(s[last:m[0]])
			b.WriteString(strings.ToLower(s[m[0]:m[1]]))
			last = m[1]
		}
	}
	b.WriteString(s[last:])
	s = b.String()

	s = titleUpperRE.ReplaceAllStringFunc(s, strings.ToUpper)
	s = titlePluralRE.ReplaceAllStringFunc(s, func(m string) string {
		return strings.ToUpper(m[:len(m)-1]) + strings.ToLower(m[len(m)-1:])
	})
	s = titleCompoundRE.ReplaceAllStringFunc(s, strings.ToLower)
	return titlePostPunctRE.ReplaceAllStringFunc(s, func(m string) string {
		sm := titlePostPunctRE.FindStringSubmatch(m)
		return sm[1] + sm[2] + strings.ToUpper(sm[3])
	})
}
