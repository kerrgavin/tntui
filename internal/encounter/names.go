package encounter

import (
	"math/bits"
	"regexp"
	"slices"
	"strings"

	"tntui/internal/catalog"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Finding the monsters a table's text names (T91): "1d4 giant boars" links
// to the Giant Boar, so a table can be typed or pasted as plain text.

// Names finds loaded monsters' names in text, or items' and loot tables'
// (NewItemNames).
type Names struct {
	items bool

	byPhrase map[string]name // by the phrase in lower case, plurals too
	longest  int             // in words
	words    map[string]bool // every word of the names

	bySize     map[int][]sized // the phrases, by length, to find near misses
	longestLen int

	better func(a, b catalog.EntityID) bool // which of two a phrase stands for
	best   map[string]catalog.EntityID      // the one it does
	cat    *catalog.Catalog

	// What rows read as, and what's odd in them, by their text.
	read map[string]wasRead
	odd  map[string][]Unknown
}

// sized is a phrase and the letters in it.
type sized struct {
	phrase  string
	letters uint32
}

// letters has a bit for each letter in s, and one for all that aren't
// letters. Names a few letters apart have nearly the same.
func letters(s string) (m uint32) {
	for i := range len(s) {
		if c := s[i]; c >= 'a' && c <= 'z' {
			m |= 1 << (c - 'a')
		} else if c != ' ' {
			m |= 1 << 26
		}
	}
	return m
}

// name is the monster a phrase stands for.
type name struct {
	ref  model.Ref // as its book spells it
	rank int       // how it was matched; lower is better
	gear bool      // a weapon or armor
}

// How a phrase stands for a monster, best first.
const (
	rankName = iota
	rankPlural
	rankAlias // another name for it
	rankShort // without what's in brackets: "Half-Ogre (Ogrillon)"
)

// NewNames reads the monsters' names in c. One in several books stands for
// the table's own book's, then the printing for the rules it follows, then
// the one the app prefers.
func NewNames(c *catalog.Catalog, source string, rules model.Edition) *Names {
	n := newNames(c, source, rules, false)
	for i := range c.Entities {
		id := catalog.EntityID(i)
		row := &c.Entity(id).Row
		if row.Kind != model.KindMonster {
			continue
		}
		n.add(row.Name, id, rankName)
		for _, p := range plurals(row.Name) {
			n.add(p, id, rankPlural)
		}
		for _, a := range row.Aliases {
			n.add(a, id, rankAlias)
		}
		if short, _, ok := strings.Cut(row.Name, " ("); ok {
			n.add(short, id, rankShort)
			for _, p := range plurals(short) {
				n.add(p, id, rankShort)
			}
		}
	}
	n.sizes()
	return n
}

func newNames(c *catalog.Catalog, source string, rules model.Edition, items bool) *Names {
	n := &Names{items: items, byPhrase: map[string]name{}, words: map[string]bool{}, cat: c, best: map[string]catalog.EntityID{},
		read: map[string]wasRead{}, odd: map[string][]Unknown{}}
	edition := func(id catalog.EntityID) model.Edition {
		row := &c.Entity(id).Row
		if row.Edition != model.EditionUnknown {
			return row.Edition
		}
		info, _ := c.Source(row.Source)
		return info.Edition
	}
	n.better = func(a, b catalog.EntityID) bool {
		ra, rb := &c.Entity(a).Row, &c.Entity(b).Row
		if x, y := ra.Source == source, rb.Source == source; x != y {
			return x
		}
		if x, y := c.EntityEnabled(a), c.EntityEnabled(b); x != y {
			return x
		}
		if x, y := edition(a) == rules, edition(b) == rules; x != y {
			return x
		}
		return c.Prefer(a, b)
	}
	return n
}

// order is which of the ways a phrase is matched comes first. "Potions of
// healing" are several of the Potion of Healing, though the 2024 DMG has an
// entry of that name for all the kinds.
func (n *Names) order(rank int) int {
	if n.items && rank == rankPlural {
		return -1
	}
	return rank
}

// add makes phrase stand for id, unless it stands for something better.
func (n *Names) add(phrase string, id catalog.EntityID, rank int) {
	phrase = fold(phrase)
	if strings.Contains(phrase, "gray") {
		n.add(strings.ReplaceAll(phrase, "gray", "grey"), id, rank)
	}
	count := 0
	if n.items {
		if phrase, count = itemPhrase(phrase); count == 0 {
			return
		}
	} else {
		words := wordsRE.FindAllString(phrase, -1)
		if count = len(words); count == 0 || strings.Join(words, " ") != phrase {
			return // "Drow, female": not how text names it
		}
	}
	if old, ok := n.byPhrase[phrase]; ok {
		a, b := n.order(old.rank), n.order(rank)
		if a < b || a == b && !n.better(id, n.best[phrase]) {
			return
		}
	}
	ref := n.cat.Entity(id).Row.Ref()
	if n.items && ref.Kind != model.KindLootTable {
		ref.Kind = model.KindItem // what {@item} links
	}
	n.best[phrase] = id
	n.byPhrase[phrase] = name{ref: ref, rank: rank, gear: n.items && isGear(&n.cat.Entity(id).Row)}
	n.longest = max(n.longest, count)
	for _, w := range wordsRE.FindAllString(phrase, -1) {
		n.words[w] = true
	}
}

func (n *Names) sizes() {
	n.bySize = map[int][]sized{}
	for p := range n.byPhrase {
		n.bySize[len(p)] = append(n.bySize[len(p)], sized{p, letters(p)})
		n.longestLen = max(n.longestLen, len(p))
	}
}

// wordsRE is a word of a name: "yuan-ti", "will-o'-wisp".
var wordsRE = regexp.MustCompile(`[\pL\pN][\pL\pN'-]*`)

// fold is text as names are compared: lower case, with plain apostrophes.
func fold(s string) string { return strings.ToLower(strings.ReplaceAll(s, "’", "'")) }

var lastWordRE = regexp.MustCompile(`[\pL][\pL'-]*$`)

// irregular are plurals the endings don't give.
var irregular = map[string][]string{"wolf": {"wolves"}, "mouse": {"mice"}, "ox": {"oxen"}, "dwarf": {"dwarves", "dwarfs"},
	"elf": {"elves"}, "thief": {"thieves"}, "calf": {"calves"}, "child": {"children"}, "goose": {"geese"},
	"foot": {"feet"}, "tooth": {"teeth"}, "octopus": {"octopuses", "octopi"}, "cyclops": {"cyclopes", "cyclopses"},
	"slaad": {"slaadi", "slaads"}, "efreeti": {"efreet", "efreeti"}}

// plurals are the ways a monster's name is written for several: "Giant
// Boar" is "giant boars", "Swarm of Rats" "swarms of rats".
func plurals(name string) []string {
	name = fold(name)
	head, tail := name, ""
	if i := strings.Index(name, " of "); i > 0 {
		head, tail = name[:i], name[i:]
	}
	i := strings.LastIndexAny(head, " -") + 1
	before, last := head[:i], head[i:]
	if last == "" {
		return nil
	}
	var ends []string
	for k, ps := range irregular { // "werewolf", "dire wolf"
		if strings.HasSuffix(last, k) && (k != "ox" || last == "ox") {
			for _, p := range ps {
				ends = append(ends, strings.TrimSuffix(last, k)+p)
			}
		}
	}
	cut := func(end string) (string, bool) { return strings.CutSuffix(last, end) }
	switch stem, ok := cut("man"); {
	case ok && last != "human" && last != "shaman":
		ends = append(ends, stem+"men")
	}
	if stem, ok := cut("us"); ok {
		ends = append(ends, stem+"i")
	}
	if stem, ok := cut("a"); ok {
		ends = append(ends, stem+"ae")
	}
	if stem, ok := cut("y"); ok && stem != "" && !strings.ContainsAny(stem[len(stem)-1:], "aeiou") {
		ends = append(ends, stem+"ies")
	} else if len(ends) == 0 || strings.HasSuffix(last, "us") || strings.HasSuffix(last, "a") {
		for _, e := range []string{"s", "x", "z", "ch", "sh"} {
			if strings.HasSuffix(last, e) {
				ends = append(ends, last+"es")
				break
			}
		}
		if !strings.HasSuffix(last, "s") {
			ends = append(ends, last+"s")
		}
	}
	for i, e := range ends {
		ends[i] = before + e + tail
	}
	return ends
}

// span is a monster's name in a text: text[start:end].
type span struct {
	start, end int
	name
}

// Link links the monsters and dice that text names. Text in tags stays as
// it is. A name written \\guard, with a backslash, stays text: plain lists
// those.
func (n *Names) Link(text string) (linked string, plain []string) {
	spans, held := n.find(text)
	for _, h := range held {
		plain = append(plain, fold(text[h.start:h.end]))
	}
	var b strings.Builder
	at := 0
	for _, s := range spans {
		b.WriteString(n.linkDice(unescape(text[at:s.start])))
		b.WriteString(tagFor(s.ref, text[s.start:s.end]))
		at = s.end
	}
	b.WriteString(n.linkDice(unescape(text[at:])))
	return b.String(), plain
}

// tagFor links display to a monster, item or loot table.
func tagFor(ref model.Ref, display string) string {
	tag := "{@creature "
	switch ref.Kind {
	case model.KindItem:
		tag = "{@item "
	case model.KindLootTable:
		tag = "{@lootTable "
	}
	if strings.EqualFold(ref.Name, display) {
		return tag + display + "|" + ref.Source + "}"
	}
	return tag + ref.Name + "|" + ref.Source + "|" + display + "}"
}

var (
	plainDiceRE = regexp.MustCompile(`\b\d*d\d+(?: ?[+−–-] ?\d+)?\b`)
	escapedRE   = regexp.MustCompile(`\\([\pL\pN])`)
)

func unescape(s string) string { return escapedRE.ReplaceAllString(s, "$1") }

// outsideTags applies f to the parts of s that aren't in {@tags}.
func outsideTags(s string, f func(string) string) string {
	var b strings.Builder
	for _, seg := range markup.Parse(s) {
		switch x := seg.(type) {
		case markup.Text:
			b.WriteString(f(string(x)))
		case markup.Tag:
			b.WriteString(tagSource(x))
		}
	}
	return b.String()
}

// tagSource is a tag as written.
func tagSource(t markup.Tag) string {
	if t.Text == "" {
		return "{@" + t.Name + "}"
	}
	return "{@" + t.Name + " " + t.Text + "}"
}

func (n *Names) linkDice(s string) string {
	if !strings.ContainsAny(s, "0123456789") {
		return s
	}
	return outsideTags(s, func(t string) string {
		return n.dice().ReplaceAllStringFunc(t, func(d string) string { return "{@dice " + n.diceText(d) + "}" })
	})
}

// find is the monsters' names in text, outside its tags, and those held
// back with a backslash.
func (n *Names) find(text string) (spans, held []span) {
	f := strings.ToLower(text)
	if len(f) != len(text) { // a letter whose lower case is longer: İ
		return nil, nil
	}
	// The words outside tags, and which follow straight on.
	var words [][]int
	off := 0
	for _, seg := range markup.Parse(text) {
		if t, ok := seg.(markup.Text); ok {
			for _, w := range n.wordsIn().FindAllStringIndex(f[off:off+len(t)], -1) {
				words = append(words, []int{off + w[0], off + w[1]})
			}
			off += len(t)
		} else {
			off += len(tagSource(seg.(markup.Tag)))
		}
	}
	for i := 0; i < len(words); {
		k, extra, nm := n.at(f, words, i)
		if k == 0 {
			if at := words[i][0]; at > 0 && text[at-1] == '\\' { // nobody's name, and known not to be
				held = append(held, span{at, words[i][1], name{}})
			}
			i++
			continue
		}
		s := span{words[i][0], words[i+k-1][1] - extra, nm}
		if s.start > 0 && text[s.start-1] == '\\' {
			held = append(held, s)
			i += k
			continue
		}
		spans = append(spans, s)
		i += k
	}
	return n.sift(text, spans), held
}

// at is the longest name starting at word i: how many words it has, and
// how much of the end isn't in it.
func (n *Names) at(f string, words [][]int, i int) (k, extra int, nm name) {
	if n.items {
		return n.atItem(f, words, i)
	}
	for k := min(n.longest, len(words)-i); k > 0; k-- {
		joined := true
		for j := i; j < i+k-1; j++ {
			if f[words[j][1]:words[j+1][0]] != " " {
				joined = false
				break
			}
		}
		if !joined {
			continue
		}
		if nm, ok := n.byPhrase[f[words[i][0]:words[i+k-1][1]]]; ok {
			return k, 0, nm
		}
		if p, ok := strings.CutSuffix(f[words[i][0]:words[i+k-1][1]], "'s"); ok { // "a fire giant's lair"
			if nm, ok := n.byPhrase[p]; ok {
				return k, 2, nm
			}
		}
	}
	return 0, 0, name{}
}

// sift leaves out names that aren't about a creature there: many monsters
// are ordinary words ("rain", "echo", "guard").
func (n *Names) sift(text string, spans []span) []span {
	var out []span
	linked := map[string]bool{}
	for i, s := range spans {
		// "2d6 dwarf soldiers (guards)" are guards.
		if i+1 < len(spans) {
			if between := text[s.end:spans[i+1].start]; describes(between) {
				continue
			}
		}
		if strings.HasPrefix(s.ref.Name, "The ") && text[s.start:s.end] == strings.ToLower(text[s.start:s.end]) {
			continue // "the lost goats" aren't The Lost
		}
		key := s.ref.Key()
		words := fold(text[s.start:s.end])
		if n.items {
			if s.gear && strings.HasPrefix(text[s.end:], " of ") {
				continue // "plate armor of resistance" is something else
			}
			if strings.ContainsAny(words, " -") || n.oneWord(text, out, s) {
				out = append(out, s)
			}
			continue
		}
		if linked[key] || !strings.ContainsAny(words, " -") && s.rank != rankPlural && !strings.HasSuffix(words, "folk") {
			before := text[:s.start]
			switch _, how := countOf(text, out, s.start); {
			case how == number, how == one, how == same:
			case linked[key]:
				continue // "the goblins flee"
			case before == "", strings.HasSuffix(before, "("), strings.HasSuffix(before, " or "), strings.HasSuffix(before, " and "):
			default:
				continue
			}
		}
		linked[key] = true
		out = append(out, s)
	}
	return out
}

// describes is whether between, the text between two names, makes the
// second what the first is: " soldiers (".
func describes(between string) bool {
	words, ok := strings.CutSuffix(between, " (")
	if !ok {
		return false
	}
	ws := strings.Fields(words)
	for _, w := range ws {
		if goesOn[w] || numberWords[w] != "" || wordsRE.FindString(w) != w {
			return false
		}
	}
	return len(ws) <= 3
}

// countOf is how many the text says there are of the creature at start.
func countOf(text string, spans []span, start int) (string, found) {
	from := 0
	if len(spans) > 0 {
		from = spans[len(spans)-1].end
	}
	before := ""
	if from > 0 {
		before = "1"
	}
	return countBefore(tokens(nil, text[from:start]), false, before)
}

// Unlink is text as it's edited: Link's reverse, where links Link would
// make again are plain words. Other tags stay as they are. Names the text
// doesn't link get a backslash if plain lists them; the others link when
// it's read again, which is how a table finds monsters added since.
func (n *Names) Unlink(text string, plain []string) string {
	type part struct {
		s    string // as written
		show string // as plain words; "" when it can't be
		ref  string // the monster's key
	}
	var parts []part
	for _, seg := range markup.Parse(text) {
		switch x := seg.(type) {
		case markup.Text:
			parts = append(parts, part{s: string(x)})
		case markup.Tag:
			p := part{s: tagSource(x)}
			if l, ok := x.Link(); ok && n.names(l.Ref.Kind) {
				p.show, p.ref = l.Display, l.Ref.Key()
			} else if x.Name == "dice" && n.diceText(x.Text) == x.Text && n.dice().FindString(x.Text) == x.Text {
				p.show = x.Text
			}
			parts = append(parts, p)
		}
	}
	hold := map[string]bool{}
	for _, p := range plain {
		hold[p] = true
	}
	// Show every link as words and see which come back; those that don't
	// stay tags, which can change how the rest reads, so look again.
	var out string
	for range 4 {
		var b strings.Builder
		where := map[int]int{} // a shown monster's start, to its part
		for i, p := range parts {
			if p.show == "" {
				b.WriteString(p.s)
				continue
			}
			if p.ref != "" {
				where[b.Len()] = i
			}
			b.WriteString(p.show)
		}
		out = b.String()
		spans, _ := n.find(out)
		found := map[int]bool{}
		var escape []int
		for _, s := range spans {
			i, ok := where[s.start]
			if ok && s.ref.Key() == parts[i].ref && s.end-s.start == len(parts[i].show) {
				found[i] = true
			} else if !ok && hold[fold(out[s.start:s.end])] {
				escape = append(escape, s.start)
			}
		}
		// Put the backslashes in the words they belong to.
		at := 0
		for i := range parts {
			p := &parts[i]
			size := len(p.s)
			if p.show != "" {
				size = len(p.show)
			}
			if p.ref == "" && p.show == "" {
				var b strings.Builder
				from := 0
				for _, e := range escape {
					if e >= at && e < at+size {
						b.WriteString(p.s[from:e-at] + `\`)
						from = e - at
					}
				}
				p.s = b.String() + p.s[from:]
			}
			at += size
		}
		again := len(escape) > 0
		for i := range parts {
			if p := &parts[i]; p.ref != "" && p.show != "" && !found[i] {
				p.show, again = "", true
			}
		}
		if !again {
			break
		}
	}
	return out
}

// Plain lists the monsters' names that text has but doesn't link, for a
// copy of a book's table: the book meant them as words.
func (n *Names) Plain(text string) []string {
	var out []string
	has := func(links []markup.Link, l markup.Link) bool {
		return slices.ContainsFunc(links, func(o markup.Link) bool { return strings.EqualFold(o.Display, l.Display) })
	}
	meant := n.Monsters(text)
	for range 4 { // holding one name back can free a shorter one
		linked, _ := n.Link(n.Unlink(text, out))
		more := false
		for _, l := range n.Monsters(linked) {
			if d := fold(l.Display); !has(meant, l) && !slices.Contains(out, d) {
				out, more = append(out, d), true
			}
		}
		if !more {
			break
		}
	}
	return out
}

// Monsters lists the monsters (or items and loot tables) text links to,
// with the words that name them.
func (n *Names) Monsters(text string) []markup.Link {
	var out []markup.Link
	for _, seg := range markup.Parse(text) {
		if t, ok := seg.(markup.Tag); ok {
			if l, ok := t.Link(); ok && n.names(l.Ref.Kind) {
				out = append(out, l)
			} else if !ok {
				out = append(out, n.Monsters(t.Text)...)
			}
		}
	}
	return out
}

// Unknown is something a text counts like a monster that no loaded monster
// is called.
type Unknown struct {
	Text string // "gobblins"
	Near string // the name it's closest to, if it's close: "Goblin"
}

// Unknown lists them: "2d4 gobblins". After "a" or "an" it lists only what
// is nearly a monster's name ("a gobblin boss"), as most of it is things.
func (n *Names) Unknown(text string) []Unknown {
	if n.items {
		return n.unknownItems(text)
	}
	var out []Unknown
	flat := flatten(text)
	// Half a name, for a slip in the other half: "owl" in "gaint owl",
	// "goblin" in "goblin bos".
	segs := markup.Parse(text)
	for i, seg := range segs {
		t, _ := seg.(markup.Tag)
		l, ok := t.Link()
		if !ok || l.Ref.Kind != model.KindMonster {
			continue
		}
		slip := func(word, phrase string) {
			if word == "" || goesOn[strings.ToLower(word)] || numberWords[strings.ToLower(word)] != "" {
				return
			}
			if near := n.nearest(phrase, 1); near != "" {
				out = append(out, Unknown{phrase, near})
			}
		}
		if i > 0 {
			if before, ok := segs[i-1].(markup.Text); ok && strings.HasSuffix(string(before), " ") {
				w := lastWordRE.FindString(strings.TrimSuffix(string(before), " "))
				slip(w, w+" "+l.Display)
			}
		}
		if i+1 < len(segs) {
			if after, ok := segs[i+1].(markup.Text); ok && strings.HasPrefix(string(after), " ") {
				w := wordsRE.FindString(string(after))
				if strings.HasPrefix(string(after), " "+w) {
					slip(w, l.Display+" "+w)
				}
			}
		}
	}
	for _, m := range countRE.FindAllStringIndex(flat, -1) {
		count := strings.ToLower(strings.Trim(flat[m[0]:m[1]], " (,;"))
		article := count == "a" || count == "an"
		words, known := nounAfter(flat[m[1]:])
		if known || len(words) == 0 || slices.ContainsFunc(words, isMeasure) {
			continue
		}
		near := n.near(words, article)
		if near == "" && (article || len(words) > 3 || count != "1" && count != "one" && !isPluralWord(words[len(words)-1])) {
			continue
		}
		out = append(out, Unknown{strings.Join(words, " "), near})
	}
	return out
}

// isMeasure is whether a count of w isn't of creatures.
func isMeasure(w string) bool {
	w = strings.ToLower(w)
	return measures[w] || w == "gold" || w == "silver" || w == "copper" || w == "platinum" // coins
}

// linkMark stands for a link in flattened text.
const linkMark = "\x00"

// flatten is text with its dice as words and its links as marks.
func flatten(text string) string {
	var b strings.Builder
	for _, seg := range markup.Parse(attitudeRE.ReplaceAllString(text, "")) {
		switch x := seg.(type) {
		case markup.Text:
			b.WriteString(string(x))
		case markup.Tag:
			switch {
			case x.Name == "dice":
				b.WriteString(x.DisplayText())
			case x.Class() == markup.ClassStyle:
				b.WriteString(flatten(x.Arg(0)))
			default:
				b.WriteString(linkMark)
			}
		}
	}
	return b.String()
}

var countRE = func() *regexp.Regexp {
	words := []string{"a", "an"}
	for w := range numberWords {
		words = append(words, w)
	}
	slices.Sort(words)
	return regexp.MustCompile(`(?i)(?:^|[\s(])(?:\d*d\d+(?: ?[+−–-] ?\d+)?|\d+|` + strings.Join(words, "|") + `)\b`)
}()

// goesOn are words after which a sentence is past the creature's name.
var goesOn = map[string]bool{"and": true, "or": true, "with": true, "in": true, "on": true, "at": true, "of": true,
	"from": true, "to": true, "for": true, "who": true, "that": true, "which": true, "by": true, "as": true, "is": true,
	"are": true, "has": true, "have": true, "under": true, "near": true, "the": true, "a": true, "an": true, "its": true,
	"their": true, "his": true, "her": true, "into": true, "over": true, "through": true, "when": true, "while": true}

// nounAfter is the words after a count that could be a creature's name:
// up to the next mark or a word that goes on. known is whether it comes to
// a link: "2 drunk goblins", "3d4 refugees (commoners)".
func nounAfter(rest string) (words []string, known bool) {
	for len(words) < farthest {
		rest = strings.TrimPrefix(rest, " ")
		if strings.HasPrefix(rest, linkMark) || strings.HasPrefix(rest, "("+linkMark) {
			return words, true
		}
		w := wordsRE.FindStringIndex(rest)
		if w == nil || w[0] != 0 {
			break
		}
		word := strings.ToLower(rest[:w[1]])
		if goesOn[word] || len(words) > 0 && (strings.HasSuffix(word, "ing") || strings.HasSuffix(word, "ed")) {
			break
		}
		words, rest = append(words, rest[:w[1]]), rest[w[1]:]
	}
	return words, false
}

func isPluralWord(w string) bool {
	w = strings.ToLower(w)
	return strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") || strings.HasSuffix(w, "men") || strings.HasSuffix(w, "i")
}

// near is the monster whose name is closest to the last of words, if a
// slip or two would make it that. strict is for what may well be a thing:
// "a crowd" isn't a crow.
func (n *Names) near(words []string, strict bool) string {
	for i := range words {
		p := fold(strings.Join(words[i:], " "))
		allow := 0
		switch l := len(p); {
		case strict:
			allow = min(l/7, 1)
		case l >= 9:
			allow = 2
		case l >= 5:
			allow = 1
		}
		if near := n.nearest(p, allow); near != "" {
			return near // the longest phrase
		}
	}
	return ""
}

// nearest is the monster with the name closest to p, at most allow letters
// off.
func (n *Names) nearest(p string, allow int) string {
	if allow == 0 {
		return ""
	}
	p = fold(p)
	best, bestName, in := allow+1, "", letters(p)
	for size := len(p) - allow; size <= len(p)+allow; size++ {
		for _, k := range n.bySize[size] {
			if bits.OnesCount32(in^k.letters) > 2*allow {
				continue
			}
			if d := distance(p, k.phrase, allow); d <= allow && d <= best {
				if nm := n.byPhrase[k.phrase].ref.Name; d < best || nm < bestName {
					best, bestName = d, nm
				}
			}
		}
	}
	return bestName
}

// distance is how many letters to add, drop, change or swap to make a b,
// or more than most if it's more than that.
func distance(a, b string, most int) int {
	x, y := []rune(a), []rune(b)
	prev2, prev, cur := make([]int, len(y)+1), make([]int, len(y)+1), make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		low := i
		for j := 1; j <= len(y); j++ {
			d := prev[j-1]
			if x[i-1] != y[j-1] {
				d = 1 + min(prev[j-1], prev[j], cur[j-1])
				if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
					d = min(d, 1+prev2[j-2])
				}
			}
			cur[j] = d
			low = min(low, d)
		}
		if low > most {
			return most + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(y)]
}
