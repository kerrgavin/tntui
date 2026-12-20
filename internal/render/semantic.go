package render

import (
	"regexp"
	"slices"
	"strings"

	"tntui/internal/model"
)

// Semantic colour (T43): spans that mean something at the table get a
// semantic role. Tags give most of them (see mechStyles and linkRole); the
// rest are found in the text by the matchers here, run on a string's
// segments after its tags are expanded and before wrapping, so a match can
// cross segments ("13 (<dice>2d10 + 2</>) Fire damage") and never a line.

// linkRole is the extra role of a link to an entity of kind k.
func linkRole(k model.Kind) Style {
	switch k {
	case model.KindSpell:
		return LinkSpell
	case model.KindMonster, model.KindLegendaryGroup:
		return LinkCreature
	case model.KindItem, model.KindBaseItem, model.KindMagicVariant, model.KindItemProperty, model.KindItemMastery:
		return LinkItem
	case model.KindCondition, model.KindStatus, model.KindDisease:
		return Condition
	case model.KindAction:
		return Action
	}
	return 0
}

const damageWords = `acid|bludgeoning|cold|fire|force|lightning|necrotic|piercing|poison|psychic|radiant|slashing|thunder`

// The matchers run a regexp only on a small window around each occurrence
// of a literal anchor ("damage", "saving throw", ...): over whole strings
// they cost a fifth of render time. Lowercase patterns run on the text's
// ASCII lowercase, which keeps byte offsets.
var (
	// One or more damage types followed by "damage": "fire damage",
	// "acid, cold, or fire damage".
	damageRe = regexp.MustCompile(`\b(?:` + damageWords + `)(?:(?:,? or |,? and |, )(?:` + damageWords + `))* damage\b`)
	// What may come before a single damage type and is coloured with it:
	// "13 (2d10 + 2) ", "2d6 ", "10 ".
	damageLeadRe = regexp.MustCompile(`(?:\d+ \([^()]*\)|\d*d\d+(?: ?[+−-] ?\d+)?|\d+) $`)
	damageWordRe = regexp.MustCompile(`(?i)\b(?:` + damageWords + `)\b`)

	checkRe = regexp.MustCompile(`\bDC \d+(?: (?:Strength|Dexterity|Constitution|Intelligence|Wisdom|Charisma)(?: \(\[?\w+(?: \w+)?\]?\))? (?:saving throws?|checks?)\b)?|\b(?:Strength|Dexterity|Constitution|Intelligence|Wisdom|Charisma)(?: \(\[?\w+(?: \w+)?\]?\))? (?:saving throws?|checks?)\b|[+−-]\d+ to hit\b`)

	actionRe = regexp.MustCompile(`\b(?:bonus actions?|reactions?|legendary actions?|mythic actions?|lair actions?|\d+/(?:day|turn|long rest|short rest)(?: each)?|costs \d+ actions)\b`)
)

// An anchored matcher: re runs around each anchor, reaching before bytes
// back and after bytes on.
type anchor struct {
	lit           string
	before, after int
}

var (
	damageAnchors = []anchor{{"damage", 100, 2}}
	checkAnchors  = []anchor{{"saving throw", 45, 2}, {" check", 45, 2}, {"DC ", 2, 60}, {" to hit", 8, 2}}
	actionAnchors = []anchor{{"action", 12, 3}, {"/", 4, 16}}
)

// near returns re's matches in s that cover an anchor, found in windows
// around each anchor.
func near(re *regexp.Regexp, s string, anchors []anchor, out [][2]int) [][2]int {
	for _, a := range anchors {
		for off := 0; ; {
			i := strings.Index(s[off:], a.lit)
			if i < 0 {
				break
			}
			i += off
			lo, hi := max(0, i-a.before), min(len(s), i+len(a.lit)+a.after)
			for _, m := range re.FindAllStringIndex(s[lo:hi], -1) {
				if m[0]+lo <= i && m[1]+lo >= i+len(a.lit) {
					out = append(out, [2]int{m[0] + lo, m[1] + lo})
				}
			}
			off = i + len(a.lit)
		}
	}
	return out
}

// asciiLower lowercases ASCII letters only, so offsets stay the same.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; 'A' <= c && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if 'A' <= b[j] && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// noSemantic: text in these roles (headings, labels) keeps its colour.
const noSemantic = Heading | Heading2 | Heading3 | Accent | TableHead | Caption | Border

// span is a byte range of a string's text and the role to add to it.
type span struct {
	start, end int
	st         Style
}

// markSemantics adds semantic roles to the spans of segs the matchers find.
func markSemantics(segs []Seg) []Seg {
	if len(segs) == 0 {
		return segs
	}
	text := segs[0].Text
	if len(segs) > 1 {
		var b strings.Builder
		for _, s := range segs {
			b.WriteString(s.Text)
		}
		text = b.String()
	}
	var spans []span
	var ms [][2]int
	lower := asciiLower(text)
	for _, m := range near(damageRe, lower, damageAnchors, ms[:0]) {
		spans = damageSpans(spans, text, m)
	}
	for _, m := range near(checkRe, text, checkAnchors, ms[:0]) {
		spans = append(spans, span{m[0], m[1], Check})
	}
	for _, m := range near(actionRe, lower, actionAnchors, ms[:0]) {
		spans = append(spans, span{m[0], m[1], Action})
	}
	if len(spans) == 0 {
		return segs
	}
	return applySpans(segs, spans)
}

// damageSpans colours a damage match m: one type takes its amount and
// "damage" along; with several, each type word gets its colour.
func damageSpans(spans []span, text string, m [2]int) []span {
	words := damageWordRe.FindAllStringIndex(text[m[0]:m[1]], -1)
	if len(words) == 1 {
		start := m[0]
		lead := text[max(0, m[0]-40):m[0]]
		if l := damageLeadRe.FindStringIndex(lead); l != nil {
			start = m[0] - len(lead) + l[0]
		}
		return append(spans, span{start, m[1], damageRole(text[m[0]+words[0][0] : m[0]+words[0][1]])})
	}
	for _, w := range words {
		spans = append(spans, span{m[0] + w[0], m[0] + w[1], damageRole(text[m[0]+w[0] : m[0]+w[1]])})
	}
	return spans
}

// markDamageWords colours every damage type word in segs, for lists of
// types such as a stat block's resistances.
func markDamageWords(segs []Seg) []Seg {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	var spans []span
	for _, m := range damageWordRe.FindAllStringIndex(b.String(), -1) {
		spans = append(spans, span{m[0], m[1], damageRole(b.String()[m[0]:m[1]])})
	}
	return applySpans(segs, spans)
}

// applySpans adds each span's role to the text it covers, splitting
// segments at span edges. Links and headings keep their own colour; where
// spans overlap, the first found wins.
func applySpans(segs []Seg, spans []span) []Seg {
	slices.SortStableFunc(spans, func(a, b span) int { return a.start - b.start })
	// Drop spans overlapping an earlier one.
	kept := spans[:0]
	end := 0
	for _, sp := range spans {
		if sp.start >= end && sp.end > sp.start && sp.st != 0 {
			kept = append(kept, sp)
			end = sp.end
		}
	}
	if len(kept) == 0 {
		return segs
	}
	out := make([]Seg, 0, len(segs)+2*len(kept))
	pos, k := 0, 0
	for _, s := range segs {
		segStart, segEnd := pos, pos+len(s.Text)
		pos = segEnd
		if s.Link != nil || s.Style&noSemantic != 0 {
			out = append(out, s)
			continue
		}
		cur := segStart
		for cur < segEnd {
			for k < len(kept) && kept[k].end <= cur {
				k++
			}
			if k == len(kept) || kept[k].start >= segEnd {
				out = append(out, Seg{Text: s.Text[cur-segStart:], Style: s.Style})
				break
			}
			sp := kept[k]
			if sp.start > cur {
				out = append(out, Seg{Text: s.Text[cur-segStart : sp.start-segStart], Style: s.Style})
				cur = sp.start
			}
			e := min(sp.end, segEnd)
			out = append(out, Seg{Text: s.Text[cur-segStart : e-segStart], Style: s.Style | sp.st})
			cur = e
		}
	}
	return out
}
