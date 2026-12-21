package encounter

import (
	"regexp"
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Finding the items and loot tables a loot table's text names (T97), as
// monsters are found in an encounter table's: "1d4 potions of healing",
// "a +1 longsword", "roll twice on Table B".

// NewItemNames reads the items' and loot tables' names in c, choosing
// between printings as NewNames does.
func NewItemNames(c *catalog.Catalog, source string, rules model.Edition) *Names {
	n := newNames(c, source, rules, true)
	for i := range c.Entities {
		id := catalog.EntityID(i)
		row := &c.Entity(id).Row
		switch row.Kind {
		case model.KindItem, model.KindBaseItem, model.KindMagicVariant:
			n.addItem(row.Name, id)
			for _, a := range row.Aliases {
				n.add(a, id, rankAlias)
			}
		case model.KindLootTable:
			n.addTable(row.Name, id)
		}
	}
	n.sizes()
	return n
}

func (n *Names) addItem(name string, id catalog.EntityID) {
	add := func(s string, rank, several int) {
		n.add(s, id, rank)
		for _, p := range plurals(s) {
			n.add(p, id, several)
		}
	}
	add(name, rankName, rankPlural)
	if short, _, ok := strings.Cut(name, " ("); ok { // "Arrows (20)", "+1 Shield (*)"
		add(short, rankShort, rankShort)
	}
	if kind, which, ok := strings.Cut(name, ", "); ok { // "Bag of Tricks, Gray"
		add(which+" "+kind, rankShort, rankShort)
		add(kind+" ("+which+")", rankShort, rankShort)
	}
	if bonus, of, ok := strings.Cut(name, " "); ok && strings.HasPrefix(bonus, "+") { // "Shield, +1"
		add(of+", "+bonus, rankAlias, rankAlias)
	}
	for _, of := range []string{"Healing", "Giant Strength"} { // "Potion of Healing (greater)"
		if what, ok := strings.CutSuffix(name, " "+of); ok {
			if what, which, ok := strings.Cut(what, " of "); ok {
				add(what+" of "+of+" ("+which+")", rankAlias, rankAlias)
			}
		}
	}
}

// isGear is whether an item is a weapon or armor, whose names, unlike
// "book" or "map", are hardly ever about something else.
func isGear(row *pack.IndexRow) bool {
	return slices.ContainsFunc(row.Facet("type"), func(t string) bool { return t == "weapon" || t == "armor" || t == "shield" })
}

var (
	// directRE is text right before a thing that's counted: "with a ".
	directRE = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:an?|another|\d*d\d+(?: ?[+−–-] ?\d+)?|\d+|and|or) $|^$|\($`)
	// endsRE is text right after it when nothing of it is left to say: not
	// "a book of poems" or "a crystal orb".
	endsRE = regexp.MustCompile(`^(?:$|[^\pL\pN ]| (?:[^\pL\pN]|(?:and|or|with|in|on|at|from|that|which|worth|\pL+(?:ed|ing))\b))`)
)

// oneWord is whether a name of one word is the item there, not a word
// that happens to be one's name: there are items called Book and Map.
func (n *Names) oneWord(text string, before []span, s span) bool {
	if s.gear {
		_, how := countOf(text, before, s.start)
		return s.rank == rankPlural || how == number || how == one || how == same || directRE.MatchString(text[:s.start])
	}
	return directRE.MatchString(text[:s.start]) && endsRE.MatchString(text[s.end:])
}

func (n *Names) addTable(name string, id catalog.EntityID) {
	n.add(name, id, rankName)
	if strings.Contains(name, "–") { // "Challenge 0–4", as it's typed
		n.add(strings.ReplaceAll(name, "–", "-"), id, rankAlias)
	}
	if short, ok := strings.CutPrefix(name, "Magic Item "); ok { // "Table B"
		n.add(short, id, rankShort)
	}
	if worth, ok := strings.CutSuffix(name, " Gemstones"); ok { // "10 gp gems"
		n.add(worth+" gems", id, rankShort)
		n.add(worth+" gem", id, rankShort)
	}
	if one, ok := strings.CutSuffix(name, " Objects"); ok {
		n.add(one+" object", id, rankShort)
	}
}

// itemWordsRE is a word of an item's name, which can be "+1".
var itemWordsRE = regexp.MustCompile(`\+\d+|[\pL\pN][\pL\pN'-]*`)

// wordsIn finds the words of a name, or of text names are looked for in.
func (n *Names) wordsIn() *regexp.Regexp {
	if n.items {
		return itemWordsRE
	}
	return wordsRE
}

// farApart is the most there is between two words of an item's name:
// " - " in "Arcana - Rare".
const farApart = 3

// itemPhrase reads a name as text has it, and how many words it is. The
// last bracket is left off: "spell scroll (1st level". It's no phrase if
// it doesn't start and end in a word.
func itemPhrase(phrase string) (string, int) {
	phrase = strings.TrimSuffix(phrase, ")")
	words := itemWordsRE.FindAllStringIndex(phrase, -1)
	if len(words) == 0 || words[0][0] != 0 || words[len(words)-1][1] != len(phrase) {
		return "", 0
	}
	for i, w := range words[1:] {
		if w[0]-words[i][1] > farApart {
			return "", 0
		}
	}
	return phrase, len(words)
}

// atItem is at, for items. A name's last bracket is in it: extra is -1.
func (n *Names) atItem(f string, words [][]int, i int) (k, extra int, nm name) {
	start := words[i][0]
	if f[start] == '+' && start > 0 && (f[start-1] >= '0' && f[start-1] <= '9') {
		return 0, 0, name{} // "1d6+1 arrows"
	}
	for k := min(n.longest, len(words)-i); k > 0; k-- {
		if words[i+k-1][1]-start > n.longestLen+2 {
			continue
		}
		s := f[start:words[i+k-1][1]]
		extra := 0
		nm, ok := n.byPhrase[s]
		if !ok {
			if p, is := strings.CutSuffix(s, "'s"); is {
				nm, ok = n.byPhrase[p]
				extra = 2
			}
		}
		if !ok || k == 1 && coins[s] {
			continue
		}
		if strings.Count(s, "(") > strings.Count(s, ")") {
			if extra > 0 || !strings.HasPrefix(f[start+len(s):], ")") {
				continue
			}
			extra = -1
		}
		return k, extra, nm
	}
	return 0, 0, name{}
}

// coins are items too, as trade goods, but "100 gold" isn't a bar of it.
var coins = map[string]bool{"gold": true, "silver": true, "copper": true, "platinum": true, "electrum": true}

// names is whether n finds entries of kind k.
func (n *Names) names(k model.Kind) bool {
	if n.items {
		return k == model.KindItem || k == model.KindLootTable
	}
	return k == model.KindMonster
}

// timesRE is dice as a loot table has them: "6d6 × 100".
var timesRE = regexp.MustCompile(`\b\d*d\d+(?: ?[+−–-] ?\d+)?(?: ?[×x*] ?\d[\d,]*\b)?`)

var multiplyRE = regexp.MustCompile(` ?[×x*] ?`)

// dice finds dice in text, and diceText writes them as the books do.
func (n *Names) dice() *regexp.Regexp {
	if n.items {
		return timesRE
	}
	return plainDiceRE
}

func (n *Names) diceText(s string) string {
	if n.items {
		s = multiplyRE.ReplaceAllString(s, "×")
		return strings.Replace(spaced(s), "×", " × ", 1)
	}
	return spaced(s)
}

// itemGoesOn are goesOn's words that an item's name can have in it.
var itemGoesOn = map[string]bool{"of": true, "the": true}

// unknownItems lists what's nearly an item's name: "a potion of haeling".
// Most of what a loot table counts is no item in the books, so the rest
// isn't asked about.
func (n *Names) unknownItems(text string) []Unknown {
	plain := markup.Plain(text)
	starts := []int{0}
	for _, m := range countRE.FindAllStringIndex(plain, -1) {
		starts = append(starts, m[1])
	}
	var out []Unknown
	for _, at := range starts {
		words := phraseWords(plain[at:])
		u, ok := n.nearItem(words)
		if ok && !slices.ContainsFunc(out, func(o Unknown) bool { return o.Near == u.Near }) {
			out = append(out, u)
		}
	}
	return out
}

// phraseWords are the words at the start of s that could be an item's
// name, with only spaces between.
func phraseWords(s string) []string {
	var words []string
	for len(words) < 6 {
		s = strings.TrimPrefix(s, " ")
		w := itemWordsRE.FindStringIndex(s)
		if w == nil || w[0] != 0 {
			break
		}
		word := strings.ToLower(s[:w[1]])
		if goesOn[word] && !itemGoesOn[word] {
			if len(words) > 0 {
				break
			}
		} else {
			words = append(words, s[:w[1]])
		}
		s = s[w[1]:]
	}
	return words
}

// nearItem is the longest run of words that's a slip away from an item's
// name, starting in the first three ("a rusty longswrod").
func (n *Names) nearItem(words []string) (Unknown, bool) {
	for j := len(words); j > 0; j-- {
		for i := 0; i < min(j, 3); i++ {
			p := strings.Join(words[i:j], " ")
			f := strings.TrimSuffix(fold(p), "'s")
			if _, ok := n.byPhrase[f]; ok {
				return Unknown{}, false
			}
			allow := 1
			switch {
			case len(f) < 8:
				continue
			case len(f) >= 14:
				allow = 2
			}
			if near := n.nearest(p, allow); near != "" {
				return Unknown{p, near}, true
			}
		}
	}
	return Unknown{}, false
}

// LinkedItem is an item or loot table a loot table links to.
type LinkedItem struct {
	Name, Badge string
	Found       bool     // its book is loaded
	Rolls       []string // the rows: "1–5", or "every time"
}

// ItemsIn lists the items and tables t links to, in order.
func ItemsIn(c *catalog.Catalog, t *body.LootTable) []LinkedItem {
	var out []LinkedItem
	at := map[string]int{}
	add := func(text, when string) {
		for _, ref := range markup.RefsOf(text, model.KindItem, model.KindLootTable) {
			i, ok := at[ref.Key()]
			if !ok {
				i = len(out)
				at[ref.Key()] = i
				l := LinkedItem{Name: ref.Name, Badge: c.SourceBadge(ref.Source)}
				if id, found := c.Resolve(ref); found {
					row := &c.Entity(id).Row
					l.Name, l.Badge, l.Found = row.Name, c.SourceBadge(row.Source), true
				}
				out = append(out, l)
			}
			out[i].Rolls = append(out[i].Rolls, when)
		}
	}
	for _, a := range t.Always {
		add(a, "every time")
	}
	for _, r := range t.Rows {
		add(r.Text, rolls(r.Min, r.Max))
	}
	return out
}
