package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Tier is how a query matched a name; lower is better.
type Tier uint8

// Match tiers, best first.
const (
	TierExact  Tier = iota // the whole name
	TierPrefix             // the start of the name
	TierWord               // the start of a later word, or word-start initials ("ard" → Adult Red Dragon)
	TierFuzzy              // a subsequence anywhere
	tierNone
)

func (t Tier) String() string {
	return [...]string{"exact", "prefix", "word", "fuzzy", "none"}[t]
}

// match is a query matched against one name.
type match struct {
	tier  Tier
	score int   // within a tier, higher is better
	pos   []int // byte offsets in the folded name of the matched characters
}

// fold lower-cases s and strips common Latin diacritics, keeping one byte
// per input byte where possible so positions map back to the original. It
// returns the folded string.
func fold(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(s)
	}
	var b strings.Builder
	for _, r := range s {
		r = unicode.ToLower(r)
		if a, ok := diacritics[r]; ok {
			r = a
		}
		b.WriteRune(r)
	}
	return b.String()
}

var diacritics = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ä': 'a', 'ã': 'a', 'å': 'a',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'ö': 'o', 'õ': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u',
	'ñ': 'n', 'ç': 'c', 'ý': 'y', 'ÿ': 'y',
	'’': '\'', '‘': '\'',
}

// isWordChar reports whether c is part of a word (letters and digits; any
// multi-byte character counts as a letter).
func isWordChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= utf8.RuneSelf
}

// wordStart reports whether byte i of name begins a word.
func wordStart(name string, i int) bool {
	return isWordChar(name[i]) && (i == 0 || !isWordChar(name[i-1]))
}

// matcher is a folded, non-empty query prepared for matching many names.
type matcher struct {
	q     string // with spaces
	dense string // without spaces, for initials and fuzzy matching
}

func newMatcher(q string) matcher {
	return matcher{q: q, dense: strings.ReplaceAll(q, " ", "")}
}

// matchName matches a folded query against a folded name.
func matchName(q, name string) match {
	m := newMatcher(q)
	return m.match(name)
}

// subsequence reports whether q's bytes appear in order in name. Every
// tier implies it, so it rejects most names cheaply.
func subsequence(q, name string) bool {
	if len(q) > len(name) {
		return false
	}
	qi := 0
	for i := 0; i < len(name) && qi < len(q); i++ {
		if name[i] == q[qi] {
			qi++
		}
	}
	return qi == len(q)
}

func (mt *matcher) match(name string) match {
	q := mt.q
	if mt.dense == "" || !subsequence(mt.dense, name) {
		return match{tier: tierNone}
	}
	switch {
	case q == name:
		return match{tier: TierExact, pos: span(0, len(q))}
	case strings.HasPrefix(name, q):
		return match{tier: TierPrefix, score: -len(name), pos: span(0, len(q))}
	}
	// A later word starting with the query: "dragon" in "adult red dragon".
	// Scores sit between full-initials matches (2000+) and partial ones.
	for i := strings.Index(name, q); i >= 0; {
		if wordStart(name, i) {
			return match{tier: TierWord, score: 1000 - i - len(name), pos: span(i, len(q))}
		}
		j := strings.Index(name[i+1:], q)
		if j < 0 {
			break
		}
		i += 1 + j
	}
	// Word-start chunks: the query split into prefixes of successive words,
	// "ard" → a|r|d, "gobwar" → gob|war.
	// One chunk per word of the name ("ard" → Adult Red Dragon) is the
	// strongest word match; partial coverage is the weakest.
	if pos, ok := chunks(mt.dense, name, 0, nil); ok {
		score := -len(name) - 2*pos[0]
		if n := countChunks(pos); n == countWords(name) {
			score += 2000 + 50*n // more chunks = closer to pure initials
		}
		return match{tier: TierWord, score: score, pos: pos}
	}
	if pos, score, ok := fuzzy(mt.dense, name); ok {
		return match{tier: TierFuzzy, score: score, pos: pos}
	}
	return match{tier: tierNone}
}

func countChunks(pos []int) int {
	n := 0
	for k, p := range pos {
		if k == 0 || pos[k-1]+1 != p {
			n++
		}
	}
	return n
}

func countWords(name string) int {
	n := 0
	for i := 0; i < len(name); i++ {
		if wordStart(name, i) {
			n++
		}
	}
	return n
}

func span(from, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = from + i
	}
	return out
}

// chunks matches q as a sequence of word prefixes in name, starting the
// search for the next word at byte from. It backtracks, preferring longer
// chunks.
func chunks(q, name string, from int, pos []int) ([]int, bool) {
	if q == "" {
		return pos, true
	}
	for i := from; i < len(name); i++ {
		if !wordStart(name, i) || name[i] != q[0] {
			continue
		}
		n := 1
		for n < len(q) && i+n < len(name) && name[i+n] == q[n] {
			n++
		}
		for ; n >= 1; n-- {
			if p, ok := chunks(q[n:], name, i+n, append(pos, span(i, n)...)); ok {
				return p, true
			}
		}
	}
	return nil, false
}

// Fuzzy scoring, in the spirit of fzf v1: each matched character scores,
// with bonuses for word starts and runs and a penalty for gaps.
const (
	scoreChar        = 16
	bonusWordStart   = 8
	bonusConsecutive = 6
	penaltyGap       = 2
	penaltyGapStart  = 3
)

// fuzzy finds q (without spaces) as a subsequence of name. It takes the
// first forward match, then shrinks it from the end backwards to the
// shortest window, as fzf v1 does.
func fuzzy(q, name string) ([]int, int, bool) {
	if q == "" {
		return nil, 0, false
	}
	qi, end := 0, -1
	for i := 0; i < len(name); i++ {
		if name[i] == q[qi] {
			qi++
			if qi == len(q) {
				end = i
				break
			}
		}
	}
	if end < 0 {
		return nil, 0, false
	}
	pos := make([]int, len(q))
	qi = len(q) - 1
	for i := end; i >= 0 && qi >= 0; i-- {
		if name[i] == q[qi] {
			pos[qi] = i
			qi--
		}
	}
	score := 0
	for k, p := range pos {
		score += scoreChar
		if wordStart(name, p) {
			score += bonusWordStart
		}
		if k > 0 {
			if gap := p - pos[k-1] - 1; gap == 0 {
				score += bonusConsecutive
			} else {
				score -= penaltyGapStart + penaltyGap*min(gap, 8)
			}
		}
	}
	score -= pos[0] // earlier is better
	return pos, score, true
}
