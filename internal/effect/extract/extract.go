// Package extract works out an entry's effects from its wording: the
// proficiencies, languages, limited uses and choices the books put alike.
// The pack builder uses it for what the 5etools data doesn't hold as
// fields, the editor to suggest effects for your own entries, and the
// character sheet for entries that don't have effects of their own yet.
package extract

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/markup"
)

var abilityNames = []string{"Strength", "Dexterity", "Constitution", "Intelligence", "Wisdom", "Charisma"}

// Unread is the note left where a feature gives a proficiency in words that
// aren't understood.
const Unread = "gives a proficiency this can't work out"

// Text is the plain text of a node and those under it.
func Text(n entries.Node) string {
	var b strings.Builder
	entries.Walk([]entries.Node{n}, func(n entries.Node) bool {
		if t, ok := n.(entries.Text); ok {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(markup.Plain(string(t)))
		} else if t, ok := n.(entries.Bonus); ok { // "+10 ft." in a class table
			fmt.Fprintf(&b, "%+d", t.Value)
		} else if t, ok := n.(entries.Dice); ok { // "2d6"
			b.WriteString(diceText(t))
		}
		return true
	})
	return b.String()
}

func diceText(d entries.Dice) string {
	var out []string
	for _, t := range d.Terms {
		s := fmt.Sprintf("%dd%d", max(t.Number, 1), t.Faces)
		if t.Modifier != 0 {
			s += fmt.Sprintf("%+d", t.Modifier)
		}
		out = append(out, s)
	}
	return strings.Join(out, "+")
}

func text(ns entries.Nodes) string {
	var b strings.Builder
	for _, n := range ns {
		b.WriteString(Text(n) + " ")
	}
	return b.String()
}

// Traits are the named entries of a species, inside its "Traits" if it has
// that.
func Traits(ns entries.Nodes) []entries.Entries {
	var out []entries.Entries
	for _, n := range ns {
		if e, ok := n.(entries.Entries); ok && e.Name != "" {
			if e.Name == "Traits" {
				out = append(out, Traits(e.Children)...)
			} else {
				out = append(out, e)
			}
		}
	}
	return out
}

// Hand finds the effects written by hand for a named feature or part. They
// stand for all its own text.
type Hand func(name string) ([]effect.Effect, bool)

// Of works out the effects of an entry, a pointer to its body. given are
// those its data holds as fields: they count over the wording about the
// same thing, and hand (nil for none) over both. ok is false for a kind
// that has no effects.
func Of(b any, hand Hand, given []effect.Effect) (out []effect.Effect, ok bool) {
	if hand == nil {
		hand = func(string) ([]effect.Effect, bool) { return nil, false }
	}
	r := &reader{hand: hand, casts: map[string]bool{}}
	switch b := b.(type) {
	case *body.ClassFeature:
		r.feature(b.Name, b.Entries)
	case *body.SubclassFeature:
		r.feature(b.Name, b.Entries)
	case *body.Feat:
		r.feature(b.Name, b.Entries)
		given = changing(text(b.Entries), given)
	case *body.OptionalFeature:
		r.feature(b.Name, b.Entries)
	case *body.Species:
		r.species = true
		if list, ok := hand(b.Name); ok {
			r.byHand(list, "", nil)
		}
		for _, t := range Traits(b.Entries) {
			r.block(readBlock(t.Name, t.Children), t.Name, nil)
		}
	case *body.Background:
		if list, ok := hand(b.Name); ok {
			r.byHand(list, "", nil)
		} else {
			r.out = background(b)
		}
	case *body.Item:
		if list, ok := hand(b.Name); ok {
			r.byHand(list, "", nil)
		} else if given == nil {
			r.out = item(b)
		}
		if len(r.written) == 0 {
			r.out = append(r.out, itemUses(b, slices.ContainsFunc(given, func(e effect.Effect) bool {
				return e.Use != nil && !strings.EqualFold(e.Use.Name, b.Name)
			}))...)
		}
		// What does a dozen things, such as an artifact or a deck, isn't
		// read: which of them holds isn't in the words around it.
		if t := text(b.Entries) + text(b.AdditionalEntries); len(t) < 3500 {
			r.out = append(r.out, readAdvantage(b.Name, t, true)...)
			if !slices.ContainsFunc(given, changesSpeed) {
				r.out = append(r.out, readSpeeds(b.Name, t, true, false)...)
			}
		}
	default:
		return nil, false
	}
	if slices.ContainsFunc(given, func(e effect.Effect) bool { return e.Use != nil }) { // by spell
		r.out = slices.DeleteFunc(r.out, func(e effect.Effect) bool { return e.Use != nil && r.casts[e.Use.Name] })
	}
	return merge(r.written, given, r.out), true
}

// Field is a body's Effects field; nil for a kind without one.
func Field(b any) *[]effect.Effect {
	switch b := b.(type) {
	case *body.ClassFeature:
		return &b.Effects
	case *body.SubclassFeature:
		return &b.Effects
	case *body.Feat:
		return &b.Effects
	case *body.OptionalFeature:
		return &b.Effects
	case *body.Species:
		return &b.Effects
	case *body.Background:
		return &b.Effects
	case *body.Item:
		return &b.Effects
	}
	return nil
}

// Script is an entry's Lua, which counts in place of its effects.
func Script(b any) string {
	if p := ScriptField(b); p != nil {
		return *p
	}
	return ""
}

// ScriptField is a body's Script field; nil for a kind without one.
func ScriptField(b any) *string {
	switch b := b.(type) {
	case *body.ClassFeature:
		return &b.Script
	case *body.SubclassFeature:
		return &b.Script
	case *body.Feat:
		return &b.Script
	case *body.OptionalFeature:
		return &b.Script
	case *body.Species:
		return &b.Script
	case *body.Background:
		return &b.Script
	case *body.Item:
		return &b.Script
	}
	return nil
}

// Effects are an entry's: its own, or those of its wording.
func Effects(b any) []effect.Effect {
	if f := Field(b); f != nil && *f != nil {
		return *f
	}
	out, _ := Of(b, nil, nil)
	return out
}

// merge puts together what's written by hand, given as fields, and read
// from the wording. About each subject (skills, tools, …) the first that
// says anything counts.
func merge(written, given, read []effect.Effect) []effect.Effect {
	out := append([]effect.Effect{}, written...)
	for _, more := range [][]effect.Effect{given, read} {
		about := map[string]bool{}
		for _, e := range out {
			for _, a := range subjects(e) {
				about[a] = true
			}
		}
		for _, e := range more {
			if !slices.ContainsFunc(subjects(e), func(a string) bool { return about[a] }) {
				out = append(out, e)
			}
		}
	}
	return out
}

// subjects are what an effect is about, for merge. Uses are by name;
// attacks and bonuses are only ever given in one of the ways.
func subjects(e effect.Effect) []string {
	var out []string
	if g := e.Grant; g != nil {
		for _, x := range []struct {
			name string
			list []string
		}{{"armor", g.Armor}, {"weapon", g.Weapons}, {"tool", g.Tools}, {"language", g.Languages}, {"skill", g.Skills},
			{"expertise", g.Expertise}, {"save", g.Saves}, {"resist", g.Resist}, {"spell", g.Spells}, {"speed", g.Speeds}} {
			if len(x.list) > 0 {
				out = append(out, x.name)
			}
		}
	}
	if c := e.Choose; c != nil {
		switch c.What {
		case effect.SkillTool:
			out = append(out, "skill", "tool")
		case effect.ScoreSave:
			out = append(out, "ability", "save")
		case effect.Training:
			out = append(out, "weapon")
		case effect.Resistance:
			out = append(out, "resist")
		default:
			out = append(out, c.What)
		}
	}
	if e.Bonus != nil && slices.Contains(e.Bonus.To, "speed") {
		out = append(out, "faster")
	}
	if e.Advantage != nil {
		out = append(out, "advantage")
	}
	if e.Ability != nil {
		out = append(out, "ability")
	}
	if e.Use != nil {
		out = append(out, "use "+strings.ToLower(e.Use.Name))
	}
	if e.Spend != nil {
		out = append(out, "spend "+strings.ToLower(e.Spend.Name))
	}
	if e.Dice != nil {
		out = append(out, "dice "+strings.ToLower(e.Dice.Name))
	}
	if e.Regain != nil {
		out = append(out, "regain "+strings.ToLower(e.Regain.Name))
	}
	if e.Note == Unread { // one of these
		out = append(out, "armor", "weapon", "tool", "skill", "save")
	}
	return out
}

// reader gathers an entry's effects.
type reader struct {
	hand         Hand
	written, out []effect.Effect
	species      bool
	state        string          // the switch that what's inside a feature counts under
	casts        map[string]bool // the uses that are of a spell cast with it
}

// add takes effects of a part, which count under the conditions when.
func add(to *[]effect.Effect, list []effect.Effect, part string, when []string) {
	for _, e := range list {
		if e.Part == "" {
			e.Part = part
		}
		if len(when) > 0 {
			e.When = append(slices.Clone(when), e.When...)
		}
		*to = append(*to, e)
	}
}

func (r *reader) byHand(list []effect.Effect, part string, when []string) {
	add(&r.written, list, part, when)
}

func (r *reader) feature(name string, ns entries.Nodes) { r.block(readBlock(name, ns), "", nil) }

// block reads a feature or a part of one, named part ("" for the entry).
func (r *reader) block(b block, part string, when []string) {
	if list, ok := r.hand(b.name); ok {
		if again, _ := readRestore(b.name, b.text); again != nil && slices.ContainsFunc(list, func(e effect.Effect) bool { return e.Use != nil && e.Use.Name == b.name }) {
			list = append(slices.Clone(list), effect.Effect{Regain: again})
		}
		r.byHand(changing(b.text, list), part, when)
		if len(list) > 0 {
			// The parts named in it are still their own: a paladin's two
			// uses of Channel Divinity. Of their text only the cost is
			// read; the entry covers the rest.
			in := &reader{hand: r.hand, casts: map[string]bool{}}
			for _, x := range b.inner {
				in.block(x, x.name, when)
			}
			r.written = merge(r.written, in.written, nil) // this entry comes first
			for _, e := range in.out {
				if e.Spend != nil {
					r.out = append(r.out, e)
				}
			}
		}
		return
	}
	if b.optional {
		return
	}
	add := func(list []effect.Effect) { add(&r.out, list, part, when) }
	if len(b.options) > 0 {
		var names []string
		for _, o := range b.options {
			names = append(names, o.Name)
		}
		add(changing(b.text, []effect.Effect{{Choose: &effect.Choose{What: effect.Option, Count: count(b.count), From: names}}}))
		for _, o := range b.options {
			r.block(readBlock(o.Name, o.Children), o.Name, append(slices.Clone(when), effect.Chose(o.Name)))
		}
	}
	list, unread := readProficiencies(b.text)
	add(list)
	if len(unread) > 0 {
		add([]effect.Effect{{Note: Unread}})
	}
	if r.species {
		add(readLanguages(b.text))
		if featRe.MatchString(b.text) {
			add([]effect.Effect{{Choose: &effect.Choose{What: effect.Feat}}})
		}
	}
	again, spending := readRestore(b.name, b.text)
	if u := readUse(b.name, b.text); u != nil {
		r.casts[b.name] = castRe.MatchString(b.text)
		add([]effect.Effect{{Use: u}})
		if again != nil {
			add([]effect.Effect{{Regain: again}})
		}
	}
	if d := readDice(b.name, b.text); d != nil {
		add([]effect.Effect{{Dice: d}})
	}
	if x := readSpend(b.name, spending); x != nil {
		add([]effect.Effect{{Spend: x}})
	}
	add(during(r.state, readAdvantage(b.name, b.text, false)))
	add(during(r.state, readSpeeds(b.name, b.text, false, r.species)))
	outer := r.state
	for _, in := range b.inner {
		switch {
		case oneAtATimeRe.MatchString(b.text):
			r.state = in.name
		case outer == "" && lastsRe.MatchString(b.text):
			r.state = b.name
		}
		r.block(in, in.name, when)
		r.state = outer
	}
}

var (
	featRe     = regexp.MustCompile(`(?i)you gain (?:an|one) [^.]*?\bfeat\b`)
	languageRe = regexp.MustCompile(`(?i)you can speak, read, and write ([^.]+)\.`)
	langNameRe = regexp.MustCompile(`^[A-Z][a-z'’]+(?: [A-Z][a-z'’]+| Cant)*$`)
	langMoreRe = regexp.MustCompile(`(?i)^(?:(one|two|three) )?(?:other|extra|additional|more)? ?languages? (?:of your choice|that you and your DM)|of your choice$`)
)

// readLanguages reads "you can speak, read, and write Common and one extra
// language of your choice".
func readLanguages(text string) []effect.Effect {
	m := languageRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	var out []effect.Effect
	var names []string
	for _, x := range strings.Split(strings.ReplaceAll(m[1], " and ", ", "), ",") {
		switch x = strings.TrimSpace(x); {
		case langNameRe.MatchString(x):
			names = append(names, x)
		case langMoreRe.MatchString(x):
			n := 1
			if f := strings.Fields(x); len(f) > 0 {
				n = max(numberWords[strings.ToLower(f[0])], 1)
			}
			out = append(out, effect.Effect{Choose: &effect.Choose{What: effect.Language, Count: count(n)}})
		}
	}
	if len(names) > 0 {
		out = append([]effect.Effect{{Grant: &effect.Grant{Languages: names}}}, out...)
	}
	return out
}

// Limited uses, as the books put them.
var (
	usesOfRe   = regexp.MustCompile(`(?i)\ba number of times (?:per day )?equal to (?:your (proficiency bonus)|your (\w+) modifier(?: \((?:a )?minimum of (?:once|one|1)(?: use)?\))?)(?: |\.|,)`)
	restWords  = `((?:short or (?:a )?long|short|long) rest)`
	usesOnceRe = []*regexp.Regexp{
		// Once you use this, you can't do so again until you finish a long rest.
		regexp.MustCompile(`(?i)\b(?:once|after|when) you \w+[^.]*?,? (?:you|and) (?:can't|can’t|cannot) ([^.]*?) until you (?:finish|complete) (?:a|your next) ` + restWords),
		// You can't use this feature again until you finish a long rest.
		regexp.MustCompile(`(?i)\byou (?:can't|can’t|cannot) (use (?:this|the) (?:feature|trait|benefit|ability)[^.]*?) until you (?:finish|complete) (?:a|your next) ` + restWords),
		// You must finish a long rest before you can use this feature again.
		regexp.MustCompile(`(?i)\byou must (?:finish|complete) (?:a|your next) ` + restWords + ` before you can ([^.]*)`),
		// You can cast it once this way, and regain the ability to when you finish a long rest.
		regexp.MustCompile(`(?i)\byou regain the ability to ((?:cast|do|use)[^.]*?) when you finish (?:a|your next) ` + restWords),
	}
	// Limits on something else: how often one creature is affected, or on
	// what the use brings.
	usesOtherRe = regexp.MustCompile(`(?i)\b(?:on|against|from|to|by) (?:it|them|him|that|the same|the)\b[^.]*\b(?:creature|target|it|them) ?(?:again)?$|\b(?:on|against) (?:it|them|that)\b|\bthat (?:creature|target)\b`)
	restRe      = regexp.MustCompile(`(?i)\bfinish (?:a|your next) ((?:short or (?:a )?long|short|long) rest)`)
	castRe      = regexp.MustCompile(`(?i)\bcast\b`)
)

// readUse reads how often a feature can be used; nil if its text doesn't
// limit it, or not in these words.
func readUse(name, text string) *effect.Use {
	reset := func(s string) string {
		if strings.HasPrefix(strings.ToLower(s), "short") {
			return effect.ResetShort // or a long one
		}
		return effect.ResetLong
	}
	if m := usesOfRe.FindStringSubmatchIndex(text); m != nil {
		rest := restRe.FindStringSubmatch(text[m[1]:])
		if rest == nil {
			return nil
		}
		amount := effect.Amount("pb")
		if m[4] >= 0 {
			i := slices.IndexFunc(abilityNames, func(a string) bool { return strings.EqualFold(a, text[m[4]:m[5]]) })
			if i < 0 {
				return nil
			}
			amount = effect.Amount(effect.Abilities[i] + " min 1")
		}
		return &effect.Use{Name: name, Max: amount, Reset: reset(rest[1])}
	}
	for _, re := range usesOnceRe {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			what, rest := m[1], m[2]
			if restRe.MatchString("finish a " + what) { // the other way around
				what, rest = rest, what
			}
			what = strings.ToLower(what)
			again := strings.Contains(what, "again") || strings.Contains(what, "do so") || strings.HasPrefix(what, "use th") || strings.Contains(m[0], "regain the ability")
			if again && !usesOtherRe.MatchString(what) {
				return &effect.Use{Name: name, Max: "1", Reset: reset(rest)}
			}
		}
	}
	return nil
}

// background gives the tools its body lists.
func background(b *body.Background) []effect.Effect {
	var out []effect.Effect
	var tools []string
	for _, t := range b.Tools {
		switch {
		case !strings.HasPrefix(t, "any"):
			tools = append(tools, titled(t))
		case strings.Contains(t, "artisan"):
			out = append(out, effect.Effect{Choose: &effect.Choose{What: effect.Tool, From: []string{"artisan's tools"}}})
		case strings.Contains(t, "gaming"):
			out = append(out, effect.Effect{Choose: &effect.Choose{What: effect.Tool, From: []string{"gaming set"}}})
		case strings.Contains(t, "instrument"):
			out = append(out, effect.Effect{Choose: &effect.Choose{What: effect.Tool, From: []string{"instrument"}}})
		}
	}
	if len(tools) > 0 {
		out = append([]effect.Effect{{Grant: &effect.Grant{Tools: tools}}}, out...)
	}
	return out
}

var (
	plusRe      = regexp.MustCompile(`(?:^| )\+(\d)(?: |$|\))`)
	attackPlus  = regexp.MustCompile(`\+(\d) bonus to (?:the )?attack (?:and damage )?rolls`)
	acPlus      = regexp.MustCompile(`\+(\d) bonus to (?:AC|Armor Class|your AC)`)
	savesPlusRe = regexp.MustCompile(`\+(\d) bonus to (?:AC|Armor Class) and saving throws`)
)

// item reads a magic item's plain bonuses from its name and text.
func item(b *body.Item) []effect.Effect {
	num := func(re *regexp.Regexp, s string) int {
		if m := re.FindStringSubmatch(s); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
		return 0
	}
	is := func(t string) bool { return slices.Contains(b.Types, t) }
	t, named := text(b.Entries), num(plusRe, b.Name)
	switch {
	case is("melee weapon") || is("ranged weapon"):
		if n := max(named, num(attackPlus, t)); n > 0 {
			return []effect.Effect{{Attack: &effect.Attack{Weapons: []string{effect.ThisWeapon}, Hit: effect.Number(n), Damage: effect.Number(n)}}}
		}
	case is("light armor"), is("medium armor"), is("heavy armor"), is("shield"):
		if n := max(named, num(acPlus, t)); n > 0 {
			return []effect.Effect{{Bonus: &effect.Bonus{To: []string{"ac"}, Add: effect.Number(n)}}}
		}
	default:
		if n := num(savesPlusRe, t); n > 0 {
			return []effect.Effect{{Bonus: &effect.Bonus{To: []string{"ac", "saves"}, Add: effect.Number(n)}}}
		}
	}
	return nil
}
