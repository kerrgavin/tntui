package encounter

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// A table's rows as text (T91), a row per line, for $EDITOR:
//
//	1-5 | 1d4 giant boars
//	00 | A satyr | attitude 1d12
//
// What's read is looser, so a table copied from a PDF or a website can be
// pasted as it comes.

// RowsText writes rows as text to edit. plain is the table's Unlinked.
func (n *Names) RowsText(rows []body.EncounterRow, plain []string) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(RollText(r) + " | " + n.Unlink(r.Text, plain))
		if r.Attitude != "" {
			b.WriteString(" | attitude " + n.Unlink(r.Attitude, plain))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Read is a table's rows read from text.
type Read struct {
	Rows     []body.EncounterRow
	Dice     string   // from a heading, "d100 Encounter"; "" without one
	Unlinked []string // the names held back with a backslash
	// Orphans are lines before the first roll that aren't a heading: there
	// is no row to put them in.
	Orphans []int
}

// rollRE is the roll a line starts with: "01–05", "7.", "96-00 |", "16+".
var rollRE = regexp.MustCompile(`^(\d{1,4})(?:\s*(?:[-–—−]|to\b)\s*(\d{1,4})|(\+))?(\s*\||[.):]?\t|[.):]?(?:\s|$))\s*`)

// headRE is a table's heading: "d100 Encounter", "d12 + d8 | Result".
var (
	headRE = regexp.MustCompile(`(?i)^(\d*d(?:\d+|%)(?:\s*\+\s*\d*d\d+)*|roll|rolls)(?:\s*[|:]\s*|\s+|$)(?:(?:random )?(?:encounters?|results?|events?|creatures?|monsters?|descriptions?|outcomes?|effects?|treasures?|loot|(?:magic )?items?|trinkets?|gemstones?|(?:art )?objects?))?\s*\|?$`)
	ruleRE = regexp.MustCompile(`^[-|:=+\s─—]*$`) // a Markdown table's |---|---|
)

// startsRow is a line that may start a row.
type startsRow struct {
	lo, hi int
	open   bool // "16+": to the dice's highest
	sure   bool // marked off from the text: "16 | …"
	rest   string
}

func readRoll(line string) (s startsRow, ok bool) {
	m := rollRE.FindStringSubmatch(line)
	if m == nil {
		return s, false
	}
	num := func(t string) int {
		v, _ := strconv.Atoi(t)
		if v == 0 { // a d100's 00, and a d10's 0
			return map[bool]int{true: 100, false: 10}[len(t) > 1]
		}
		return v
	}
	s.lo = num(m[1])
	s.hi, s.open = s.lo, m[3] != ""
	if m[2] != "" {
		s.hi = num(m[2])
	}
	s.sure = strings.ContainsAny(m[4], "|\t")
	s.rest = line[len(m[0]):]
	return s, true
}

// pasted is what copying from a PDF leaves in text, as it would be typed.
var pasted = strings.NewReplacer("\r\n", "\n", "\r", "\n", "’", "'", "‘", "'", "“", `"`, "”", `"`, "ﬁ", "fi", "ﬂ", "fl", "ﬀ", "ff",
	"ﬃ", "ffi", "ﬄ", "ffl", "\u00a0", " ", "\u2009", " ", "\u202f", " ", "\u200b", "", "\ufeff", "", "\v", "\n", "\f", "\n")

// ReadRows reads rows from text. A line that doesn't start with a roll
// goes on with the row above, as a PDF wraps them; so does one starting
// with a number that can't be the next roll ("…with\n2 wolves").
func (n *Names) ReadRows(text, dice string) Read {
	var out Read
	lines := strings.Split(pasted.Replace(text), "\n")
	starts := make([]*startsRow, len(lines))
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "|") { // a Markdown table's row
			l = strings.TrimSpace(strings.TrimSuffix(l[1:], "|"))
		}
		lines[i] = l
		if s, ok := readRoll(l); ok {
			starts[i] = &s
		}
	}
	_, top := DiceRange(dice)
	last := 0 // the last row's highest roll
	isRow := func(i int) bool {
		s := starts[i]
		if s == nil {
			return false
		}
		if s.sure || s.lo == last+1 {
			return true
		}
		for _, t := range starts[i+1:] {
			if t != nil && t.lo == last+1 {
				return false // the next row is further on
			}
		}
		return s.lo > last || s.hi > last && s.hi != s.lo
	}
	add := func(s string) {
		if len(out.Rows) > 0 {
			r := &out.Rows[len(out.Rows)-1]
			r.Text = n.joinLines(r.Text, s)
		}
	}
	for i, l := range lines {
		if l == "" || ruleRE.MatchString(l) {
			continue
		}
		if m := headRE.FindStringSubmatch(l); m != nil && (len(out.Rows) == 0 || m[1][0] < '0' || m[1][0] > '9') {
			if d := headDice(m[1]); d != "" && out.Dice == "" {
				out.Dice = d
				_, top = DiceRange(d)
			}
			continue
		}
		if isRow(i) {
			s := starts[i]
			if s.open {
				s.hi = max(top, s.lo)
			}
			out.Rows = append(out.Rows, body.EncounterRow{Min: s.lo, Max: s.hi, Text: s.rest})
			last = max(s.hi, s.lo)
			continue
		}
		if len(out.Rows) == 0 {
			out.Orphans = append(out.Orphans, i+1)
			continue
		}
		add(l)
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		r.Text, r.Attitude = cutAttitude(strings.TrimSpace(r.Text))
		for _, s := range []*string{&r.Text, &r.Attitude} {
			linked, held := n.link(*s)
			*s = linked
			for _, h := range held {
				if !slices.Contains(out.Unlinked, h) {
					out.Unlinked = append(out.Unlinked, h)
				}
			}
		}
	}
	slices.Sort(out.Unlinked)
	return out
}

// KeepWords adds to unlinked, as read from some of rows, the words of an
// earlier list that rows still have as ordinary words. Those that are no
// monster's name aren't written with a backslash, as there's nothing to
// hold back; they only keep Check from asking about them.
func (n *Names) KeepWords(unlinked, earlier []string, rows []body.EncounterRow) []string {
	unlinked = slices.Clone(unlinked)
	for _, w := range earlier {
		if slices.Contains(unlinked, w) {
			continue
		}
		_, isName := n.byPhrase[w]
		if slices.ContainsFunc(rows, func(r body.EncounterRow) bool {
			return hasWord(fold(r.Text), w) && (!isName || slices.Contains(n.Plain(r.Text), w))
		}) {
			unlinked = append(unlinked, w)
		}
	}
	slices.Sort(unlinked)
	return unlinked
}

// hasWord is whether text has w on its own, not inside a longer word.
func hasWord(text, w string) bool {
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(text[from:], w)
		if i < 0 || w == "" {
			return false
		}
		start, end := from+i, from+i+len(w)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !inWord(before) && !inWord(after) {
			return true
		}
		from = end
	}
}

// ReadText reads one result's text, linking the monsters it names; held
// are the words kept back with a backslash. Lines are joined.
func (n *Names) ReadText(text string) (linked string, held []string) {
	return n.link(n.OneLine(text))
}

// OneLine joins text that a PDF wrapped over several lines.
func (n *Names) OneLine(text string) string {
	out := ""
	for _, l := range strings.Split(pasted.Replace(text), "\n") {
		out = n.joinLines(out, strings.TrimSpace(l))
	}
	return out
}

// Relink links the monsters rows name that weren't loaded when they were
// written, and returns how many.
func (n *Names) Relink(t *body.EncounterTable) int {
	more := 0
	for i := range t.Rows {
		r := &t.Rows[i]
		linked, _ := n.link(n.Unlink(r.Text, t.Unlinked))
		if d := len(n.Monsters(linked)) - len(n.Monsters(r.Text)); d > 0 {
			r.Text, more = linked, more+d
		}
	}
	return more
}

// ReadRoll reads a row's rolls as a table prints them: "1-5", "01–05",
// "8", "00", "16+".
func ReadRoll(text, dice string) (lo, hi int, err error) {
	s, ok := readRoll(strings.TrimSpace(text))
	if !ok || s.rest != "" {
		return 0, 0, errors.New("type a roll, like 8, or a range, like 1-5")
	}
	if s.open {
		_, top := DiceRange(dice)
		s.hi = max(top, s.lo)
	}
	if s.hi < s.lo {
		return 0, 0, fmt.Errorf("%d-%d ends before it starts", s.lo, s.hi)
	}
	return s.lo, s.hi, nil
}

// RollText is a row's rolls as ReadRoll reads them.
func RollText(r body.EncounterRow) string {
	if r.Max > r.Min {
		return strconv.Itoa(r.Min) + "-" + strconv.Itoa(r.Max)
	}
	return strconv.Itoa(r.Min)
}

// NextRoll is the roll a new row i most likely starts at: the one after
// the row before it, or past the dice's highest, the first with no row.
func NextRoll(t *body.EncounterTable, i int) int {
	lo, hi := DiceRange(t.Dice)
	next := max(lo, 1)
	if i > 0 {
		next = t.Rows[i-1].Max + 1
	}
	if hi == 0 || next <= hi {
		return next
	}
	for v := max(lo, 1); v <= hi; v++ {
		if !slices.ContainsFunc(t.Rows, func(r body.EncounterRow) bool { return r.Min <= v && v <= r.Max }) {
			return v
		}
	}
	return next
}

// link is Link, remembering what it read: a whole table is read again at
// every key.
func (n *Names) link(s string) (string, []string) {
	if l, ok := n.read[s]; ok {
		return l.text, l.held
	}
	text, held := n.Link(s)
	if len(n.read) > 5000 {
		clear(n.read)
	}
	n.read[s] = wasRead{text, held}
	return text, held
}

type wasRead struct {
	text string
	held []string
}

func headDice(s string) string {
	s = strings.ToLower(s)
	if !strings.Contains(s, "d") {
		return "" // "Roll"
	}
	s = spaced(strings.ReplaceAll(s, "%", "100"))
	parts := strings.Split(s, " + ")
	for i, p := range parts {
		if rest, ok := strings.CutPrefix(p, "1d"); ok { // as the books write it
			parts[i] = "d" + rest
		}
	}
	return strings.Join(parts, " + ")
}

// joinLines puts a wrapped line back after the text before it. A word
// split over them is joined: "gob-" "lins".
func (n *Names) joinLines(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	if s, ok := strings.CutSuffix(a, "\u00ad"); ok {
		return s + b
	}
	if s, ok := strings.CutSuffix(a, "-"); ok && s != "" && s[len(s)-1] >= 'a' && s[len(s)-1] <= 'z' && b[0] >= 'a' && b[0] <= 'z' {
		head := strings.ToLower(s[strings.LastIndexAny(s, " (")+1:])
		tail := strings.ToLower(wordsRE.FindString(b))
		if n.words[head+"-"+tail] && !n.words[head+tail] { // "half-" "dragon"
			return a + b
		}
		return s + b
	}
	return a + " " + b
}

// cutAttitude takes a last cell "attitude 1d12" off a row's text.
func cutAttitude(s string) (text, attitude string) {
	depth, at := 0, -1
	for i, r := range s {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case '|':
			if depth == 0 {
				at = i
			}
		}
	}
	if at < 0 {
		return s, ""
	}
	cell := strings.TrimSpace(s[at+1:])
	if len(cell) < len("attitude") || !strings.EqualFold(cell[:len("attitude")], "attitude") {
		return s, ""
	}
	return strings.TrimSpace(s[:at]), strings.TrimLeft(cell[len("attitude"):], ": ")
}

// DiceRange is the lowest and highest roll of dice: 1 and 100 for d100, 2
// and 20 for d12 + d8; zeros if it can't be read.
func DiceRange(dice string) (lo, hi int) {
	s := strings.ReplaceAll(spaced(strings.ToLower(dice)), "- ", "+ -")
	for _, p := range strings.Split(s, "+") {
		p = strings.TrimSpace(p)
		if count, sides, ok := strings.Cut(p, "d"); ok {
			c, err := strconv.Atoi(count)
			if count == "" {
				c, err = 1, nil
			}
			f, err2 := strconv.Atoi(sides)
			if err != nil || err2 != nil || c < 1 || f < 1 {
				return 0, 0
			}
			lo, hi = lo+c, hi+c*f
			continue
		}
		v, err := strconv.Atoi(p)
		if err != nil {
			return 0, 0
		}
		lo, hi = lo+v, hi+v
	}
	return lo, hi
}

// Doubt is something about a table worth a look. Nothing is wrong enough
// to stop it being saved.
type Doubt struct {
	Row    int  // the row it's about; -1 for the table
	Result bool // about the row's text, not its rolls
	Msg    string
}

// Check looks a table's rows over: rolls with no row, or with two, or that
// the dice can't make, and names that are no loaded monster's.
func (n *Names) Check(t *body.EncounterTable) []Doubt {
	var out []Doubt
	if len(t.Rows) == 0 {
		return nil
	}
	lo, hi := DiceRange(t.Dice)
	known := hi > 0
	if !known || hi-lo > 2000 {
		known, lo, hi = false, t.Rows[0].Min, 0
		for _, r := range t.Rows {
			lo, hi = min(lo, r.Min), max(hi, r.Max)
		}
	}
	if hi-lo > 2000 {
		return nil
	}
	rows := make([]int, max(hi-lo+1, 0)) // how many rows each roll has
	second := make([]int, len(rows))     // the second one
	for i, r := range t.Rows {
		if r.Max < r.Min {
			out = append(out, Doubt{Row: i, Msg: fmt.Sprintf("%d-%d ends before it starts", r.Min, r.Max)})
		}
		if known && (r.Min < lo || r.Max > hi) {
			out = append(out, Doubt{Row: i, Msg: fmt.Sprintf("%s only rolls %d to %d", t.Dice, lo, hi)})
		}
		for v := max(r.Min, lo); v <= min(r.Max, hi); v++ {
			if rows[v-lo]++; rows[v-lo] == 2 {
				second[v-lo] = i
			}
		}
	}
	runs := func(is func(i int) bool, say func(a, b int)) {
		for i := 0; i < len(rows); i++ {
			if !is(i) {
				continue
			}
			j := i
			for j+1 < len(rows) && is(j+1) {
				j++
			}
			say(i, j)
			i = j
		}
	}
	runs(func(i int) bool { return rows[i] > 1 }, func(a, b int) {
		out = append(out, Doubt{Row: second[a], Msg: rolls(a+lo, b+lo) + " is in more than one row"})
	})
	runs(func(i int) bool { return rows[i] == 0 }, func(a, b int) {
		out = append(out, Doubt{Row: -1, Msg: "no row for " + rolls(a+lo, b+lo)})
	})
	for i, r := range t.Rows {
		for _, u := range n.unknown(r.Text) {
			first, _, _ := strings.Cut(fold(u.Text), " ")
			if slices.Contains(t.Unlinked, fold(u.Text)) || slices.Contains(t.Unlinked, first) {
				continue // \potions: not meant as a monster
			}
			msg := "no " + map[bool]string{true: "item", false: "monster"}[n.items] + " " + strconv.Quote(u.Text)
			if u.Near != "" {
				msg += " (" + u.Near + "?)"
			}
			out = append(out, Doubt{Row: i, Result: true, Msg: msg})
		}
	}
	return out
}

func (n *Names) unknown(s string) []Unknown {
	if u, ok := n.odd[s]; ok {
		return u
	}
	u := n.Unknown(s)
	if len(n.odd) > 5000 {
		clear(n.odd)
	}
	n.odd[s] = u
	return u
}

func rolls(lo, hi int) string {
	if hi <= lo {
		return strconv.Itoa(lo)
	}
	return strconv.Itoa(lo) + "–" + strconv.Itoa(hi)
}

// LinkedMonster is a monster a table's rows link to.
type LinkedMonster struct {
	Creature
	Rolls []string // the rows: "1–5"
}

// LinkedIn lists the monsters t's rows link to, in order, as m describes
// them.
func (m *Monsters) LinkedIn(t *body.EncounterTable) []LinkedMonster {
	var out []LinkedMonster
	at := map[string]int{}
	for _, r := range t.Rows {
		for _, ref := range markup.Refs(r.Text, model.KindMonster) {
			i, ok := at[ref.Key()]
			if !ok {
				i = len(out)
				at[ref.Key()] = i
				out = append(out, LinkedMonster{Creature: m.Creature(ref)})
			}
			out[i].Rolls = append(out[i].Rolls, rolls(r.Min, r.Max))
		}
	}
	return out
}
