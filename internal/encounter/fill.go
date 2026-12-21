package encounter

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Reading the creatures out of a table row's text (T90): "1 goblin boss
// with 3d6 goblins" is a goblin boss and 3d6 goblins.

// FromText lists the creatures a table row's text links to, with how many
// of each it says: a number, or dice as written. Creatures it doesn't give
// a number for have no count, which is 1, and their indexes are in
// guessed. One mentioned again ("the goblins flee") isn't listed again
// unless it's counted again.
func FromText(text string) (out []body.EncounterCreature, guessed []int) {
	toks := tokens(nil, attitudeRE.ReplaceAllString(text, ""))
	seen := map[string]bool{}
	start, last, lastHow := 0, "", unsure // the text since the last creature, and its count
	for i, t := range toks {
		if t.kind != tokCreature {
			continue
		}
		plural := t.plural || i+1 < len(toks) && toks[i+1].s == "s" && toks[i+1].joined
		count, how := countBefore(toks[start:i], plural, last)
		if how == same {
			how = lastHow
		}
		start = i + 1
		key := t.ref.Key()
		if seen[key] && (how == unsure || how == the) {
			continue
		}
		seen[key] = true
		if how == unsure {
			guessed = append(guessed, len(out))
		}
		last, lastHow = count, how
		if count == "1" {
			count = "" // what's blank in the form
		}
		out = append(out, body.EncounterCreature{Monster: t.ref, Count: count})
	}
	return out, guessed
}

// attitudeRE is how BAM and BGG give the creatures' attitudes, rolled:
// "(attitude for both: {@dice 1d10})".
var attitudeRE = regexp.MustCompile(`attitude[^:()]*: *\{@dice [^}]*\}`)

type tokKind int

const (
	tokWord tokKind = iota
	tokDice
	tokCreature
	tokEnd // of a sentence
)

type token struct {
	kind   tokKind
	s      string // a word in lower case, or dice
	joined bool   // nothing between it and what came before
	ref    model.Ref
	plural bool // the text names several: "goblins"
}

// Dice are mostly {@dice} tags, but not in XGE's urban tables.
var wordRE = regexp.MustCompile(`\d*d\d+(?: ?[+−–-] ?\d+)?|[\pL\pN][\pL\pN'’%-]*|[.!?](?:["”’)]*)(?:\s|$)`)

// tokens splits text into words, dice and creatures.
func tokens(out []token, text string) []token {
	for _, seg := range markup.Parse(text) {
		switch x := seg.(type) {
		case markup.Text:
			s := string(x)
			for _, m := range wordRE.FindAllStringIndex(s, -1) {
				w := strings.ToLower(s[m[0]:m[1]])
				if strings.ContainsAny(w[:1], ".!?") {
					out = append(out, token{kind: tokEnd})
					continue
				}
				kind := tokWord
				if diceRE.MatchString(w) {
					kind, w = tokDice, spaced(w)
				}
				out = append(out, token{kind: kind, s: w, joined: m[0] == 0})
			}
		case markup.Tag:
			if x.Name == "dice" || x.Name == "damage" {
				d, _, _ := strings.Cut(x.Text, "|")
				out = append(out, token{kind: tokDice, s: spaced(d)})
				continue
			}
			if l, ok := x.Link(); ok && l.Ref.Kind == model.KindMonster {
				out = append(out, token{kind: tokCreature, ref: l.Ref, plural: isPlural(l.Ref.Name, l.Display)})
				continue
			}
			if x.Class() == markup.ClassStyle { // {@b {@dice 1d4}}
				out = tokens(out, x.Arg(0))
				continue
			}
			out = append(out, token{s: strings.ToLower(x.Name)}) // a DC or a chapter: its number counts nothing
		}
	}
	return out
}

var diceRE = regexp.MustCompile(`^\d*d\d+`)

// spaced writes dice as the books do: "1d6 + 2".
func spaced(dice string) string {
	s := strings.NewReplacer(" ", "", "−", "-", "–", "-").Replace(dice)
	return strings.NewReplacer("+", " + ", "-", " - ").Replace(s)
}

// isPlural is whether a link to the creature name, shown as display, is
// about several: "werewolves" for Werewolf, but not "young" for Young Gold
// Dragon.
func isPlural(name, display string) bool {
	name, display = strings.ToLower(name), strings.ToLower(display)
	if display == name || display == "" {
		return false
	}
	for _, end := range []string{"s", "i", "men", "ae"} {
		if strings.HasSuffix(display, end) && !strings.HasSuffix(name, end) {
			return true
		}
	}
	return false
}

// How a count was found.
type found int

const (
	unsure found = iota // the text doesn't say
	number              // a number or dice
	one                 // "a goblin"
	the                 // "the goblin": one, maybe spoken of before
	same                // as many as the creature before
)

var numberWords = map[string]string{"one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6",
	"seven": "7", "eight": "8", "nine": "9", "ten": "10", "eleven": "11", "twelve": "12", "dozen": "12",
	"fifteen": "15", "twenty": "20", "thirty": "30", "forty": "40", "fifty": "50", "hundred": "100", "pair": "2", "couple": "2", "both": "2", "trio": "3", "single": "1", "lone": "1"}

// measures after a number mean it isn't a count of creatures.
var measures = map[string]bool{"feet": true, "foot": true, "ft": true, "mile": true, "miles": true, "inches": true,
	"minute": true, "minutes": true, "hour": true, "hours": true, "day": true, "days": true, "round": true, "rounds": true,
	"gp": true, "sp": true, "cp": true, "pp": true, "hit": true, "percent": true, "pounds": true, "yards": true,
	"year": true, "years": true, "year-old": true, "inch": true, "week": true, "weeks": true, "month": true, "months": true,
	"second": true, "seconds": true, "pound": true, "times": true}

// farthest is the most words between a number and the creatures it counts:
// "3d4 refugees (commoners)", "2d4 heavily armed and unfriendly bandits".
const farthest = 5

// countBefore reads how many there are from the words before a creature,
// back to the last one or the start of the sentence. before is that last
// one's count.
func countBefore(toks []token, plural bool, before string) (string, found) {
	for i := len(toks) - 1; i >= 0; i-- {
		if toks[i].kind == tokEnd {
			toks = toks[i+1:]
			break
		}
	}
	if before != "" && len(toks) == 1 && toks[0].s == "or" { // "2 rocs or killer whales"
		return before, same
	}
	each, all := false, false
	for i, t := range toks {
		each = each || t.s == "each" && (i+1 == len(toks) || toks[i+1].s != "other")
		all = all || t.s == "all"
	}
	for i := len(toks) - 1; i >= 0 && len(toks)-1-i <= farthest; i-- {
		t := toks[i]
		if i+1 < len(toks) && measures[toks[i+1].s] {
			continue
		}
		n := ""
		switch {
		case t.kind == tokDice:
			n = t.s
		case numberWords[t.s] != "":
			n = numberWords[t.s]
			if i > 0 && strings.HasPrefix(toks[i-1].s, "half") {
				n = "6"
			} else if i > 0 && (toks[i-1].s == "several" || toks[i-1].s == "few") {
				return "1", unsure // "several dozen"
			}
		default:
			if v, err := strconv.Atoi(t.s); err == nil && v > 0 {
				n = t.s
			}
		}
		if n != "" {
			if each && before != "" && before != "1" { // "3 orcs, each with 2 wolves"
				if n == "1" {
					return before, number
				}
				return n, unsure
			}
			return n, number
		}
		if plural {
			switch t.s {
			case "riding", "astride", "on": // "1d6 goblins riding worgs"
				if before != "" && !all { // all: more than the creature before
					return before, same
				}
			}
			continue // "a pack of wolves" doesn't say how many
		}
		switch t.s {
		case "others", "rest":
			return "1", unsure
		case "captained", "led", "helmed": // "captained by Yeshk (neogi void hunter)"
			return "1", one
		case "a", "an", "another":
			if len(toks)-1-i > 3 {
				return "1", unsure // "on a DC 10 Wisdom check find gnoll tracks"
			}
			if i+1 < len(toks) && slices.ContainsFunc(toks[i+1:], func(t token) bool { return t.s == "of" }) {
				return "1", unsure // "a herd of antelope (deer)"
			}
			if each && before != "" { // "2d4 goblins, each riding a wolf"
				return before, number
			}
			return "1", one
		case "the", "this", "that", "its", "his", "her", "their":
			return "1", the
		}
	}
	return "1", unsure
}

// AddOne is a count and one more: "" is "2", "3d6" is "3d6 + 1".
func AddOne(count string) string {
	count = strings.TrimSpace(count)
	if count == "" {
		return "2"
	}
	if n, err := strconv.Atoi(count); err == nil {
		return strconv.Itoa(n + 1)
	}
	if m := plusRE.FindStringSubmatch(count); m != nil {
		n, _ := strconv.Atoi(m[3])
		return m[1] + m[2] + strconv.Itoa(n+1)
	}
	return count + " + 1"
}

// plusRE is dice with a number added at the end.
var plusRE = regexp.MustCompile(`^(.*\d)( ?\+ ?)(\d+)$`)
