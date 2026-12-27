package character

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Choice is something a feature lets the player pick. What's picked is kept
// in Character.Choices under ID. Skills and expertise aren't Choices: they
// add to the budgets of the Skills step.
type Choice struct {
	ID     string // "Cleric/Divine Order"
	Name   string
	What   string // effect.Option, Tool, …
	Level  int    // the class level it came at; 0 for the rest
	Count  int
	From   []string // what can be picked; for tools, maybe a type of them
	Ref    model.Ref
	Picked []string
	// Assumed is what's used while nothing is picked, as there's only one
	// it could be.
	Assumed string
}

// SkillChoice is a number of skills or expertise a feature adds.
type SkillChoice struct {
	Name  string
	Count int
	From  []string // none for any
}

// source is what has an effect.
type source struct {
	group string // "Cleric", "Feat"
	name  string // the feature: "Divine Order"
	from  string // whose it is on the sheet: "War Domain"
	rules string
	ref   model.Ref
	gain  int // the class level it came at
	level int // the class's level now, or the character's
	table []body.ClassTableGroup
}

func (s source) id() string { return s.group + "/" + s.name }

// active is an effect the character has.
type active struct {
	effect.Effect
	source
}

func (s *Sheet) env(x source) effect.Env {
	return effect.Env{Level: x.level, PB: s.PB, Mods: s.Mods, Column: func(name string) int { return columnInt(x.table, x.level, name) }}
}

// gather collects the effects of all the character's features, feats,
// options and traits, and of what was picked in them.
func (s *Sheet) gather(classes []loadedClass) {
	table := effect.Official()
	seen := map[string]bool{}
	var read func(x source, b block, words bool)
	var add func(x source, list []effect.Effect)

	add = func(x source, list []effect.Effect) {
		// The table's amounts already grow with level, so a feature listed
		// again at a higher one adds only what it lets the player choose.
		again := seen[x.id()]
		seen[x.id()] = true
		for _, e := range list {
			if e.From > x.level {
				continue
			}
			c := e.Choose
			if c == nil {
				if !again || e.Grant != nil {
					s.effects = append(s.effects, active{e, x})
				}
				continue
			}
			n := 1
			if !c.Count.IsZero() {
				n = c.Count.At(s.env(x))
			}
			switch c.What {
			case effect.Skill:
				from := c.From
				if slices.Contains(from, effect.FromClass) {
					from = nil
					for _, l := range classes {
						if RefName(l.Class.Class) == x.group {
							from = l.rules.SkillFrom
						}
					}
				}
				s.MoreSkills = append(s.MoreSkills, SkillChoice{x.name, n, from})
			case effect.Expertise:
				s.MoreExpertise = append(s.MoreExpertise, SkillChoice{x.name, n, c.From})
			default:
				ch := s.choice(x, c.What, n, c.From)
				for _, p := range ch.Picked {
					g := effect.Grant{}
					switch c.What {
					case effect.Tool:
						g.Tools = []string{p}
					case effect.Language:
						g.Languages = []string{p}
					case effect.Training:
						g.Weapons = []string{p}
					case effect.SkillTool:
						if slices.Contains(skillsIn(p), p) {
							g.Skills = []string{p}
						} else {
							g.Tools = []string{p}
						}
					case effect.Save:
						g.Saves = []string{p}
					case effect.Mastery:
						s.masteries = append(s.masteries, p)
					}
					s.effects = append(s.effects, active{effect.Effect{Grant: &g}, x})
				}
			}
		}
	}
	read = func(x source, b block, words bool) {
		x.name = b.name
		if list, ok := table.Find(x.group, b.name, x.rules); ok {
			add(x, list)
			return
		}
		if b.optional {
			return
		}
		if len(b.options) > 0 {
			var names []string
			for _, o := range b.options {
				names = append(names, o.Name)
			}
			ch := s.choice(x, effect.Option, b.count, names)
			for _, o := range b.options {
				if slices.Contains(ch.Picked, o.Name) {
					read(x, readBlock(o.Name, o.Children), words)
				}
			}
		}
		if words {
			list, unread := readWording(b.text)
			add(x, list)
			if len(unread) > 0 {
				s.Notes = append(s.Notes, b.name+" gives a proficiency this can't work out: set it under Details")
			}
		}
		for _, in := range b.inner {
			read(x, in, words)
		}
	}

	for _, l := range classes {
		name := RefName(l.Class.Class)
		feature := func(f body.FeatureRef, from string) {
			if f.Level > l.Level {
				return
			}
			b, ok := Lookup[body.ClassFeature](s.cat, f.Ref) // a subclass's has the same fields
			if !ok {
				return
			}
			x := source{group: name, from: from, rules: s.rulesOf(f.Ref), ref: f.Ref, gain: f.Level, level: l.Level}
			if l.cls != nil {
				x.table = l.cls.Table
			}
			read(x, readBlock(b.Name, b.Entries), true)
		}
		if l.cls != nil {
			for _, f := range l.cls.Features {
				feature(f, name)
			}
		}
		if l.sub != nil {
			for _, f := range l.sub.Features {
				feature(f, l.sub.Name)
			}
		}
	}
	other := source{level: s.Level}
	if r, ok := ref(model.KindSpecies, s.C.Species); ok {
		if sp, ok := Lookup[body.Species](s.cat, r); ok {
			x := other
			x.group, x.from, x.rules, x.ref = "Species", sp.Name, s.rulesOf(r), r
			for _, t := range traits(sp.Entries) { // SpeciesOf reads their wording
				read(x, readBlock(t.Name, t.Children), false)
			}
		}
	}
	each := func(k model.Kind, group string, refs []string, entriesOf func(r model.Ref) (string, entries.Nodes, bool)) {
		for _, f := range refs {
			r, ok := ref(k, f)
			if !ok {
				continue
			}
			if name, ns, ok := entriesOf(r); ok {
				x := other
				x.group, x.from, x.rules, x.ref = group, name, s.rulesOf(r), r
				read(x, readBlock(name, ns), true)
			}
		}
	}
	each(model.KindFeat, "Feat", s.C.Feats, func(r model.Ref) (string, entries.Nodes, bool) {
		b, ok := Lookup[body.Feat](s.cat, r)
		if !ok {
			return "", nil, false
		}
		return b.Name, b.Entries, true
	})
	each(model.KindOptionalFeature, "Option", s.C.Options, func(r model.Ref) (string, entries.Nodes, bool) {
		b, ok := Lookup[body.OptionalFeature](s.cat, r)
		if !ok {
			return "", nil, false
		}
		return b.Name, b.Entries, true
	})
}

// rulesOf is the edition of the book an entry is from; the character's own
// when the book doesn't say.
func (s *Sheet) rulesOf(r model.Ref) string {
	info, _ := s.cat.Source(r.Source)
	switch info.Edition {
	case model.EditionClassic:
		return "2014"
	case model.EditionOne:
		return "2024"
	}
	return s.C.Rules
}

// choice lists a choice, with what's picked for it. A second one of a
// feature gets what it's of in its ID: "Cleric/Order (tool)".
func (s *Sheet) choice(x source, what string, n int, from []string) *Choice {
	id := x.id()
	if slices.ContainsFunc(s.Choices, func(c *Choice) bool { return c.ID == id }) {
		id += " (" + what + ")"
		for i := 2; slices.ContainsFunc(s.Choices, func(c *Choice) bool { return c.ID == id }); i++ {
			id = fmt.Sprintf("%s (%s %d)", x.id(), what, i)
		}
	}
	ch := &Choice{ID: id, Name: x.name, What: what, Level: x.gain, Count: n, From: from, Ref: x.ref, Picked: s.C.Choices[id]}
	s.Choices = append(s.Choices, ch)
	return ch
}

// Unused are the IDs in Character.Choices of features it doesn't have now.
func (s *Sheet) Unused() []string {
	var out []string
	for id := range s.C.Choices {
		if !slices.ContainsFunc(s.Choices, func(c *Choice) bool { return c.ID == id }) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// Pick turns something on or off in a choice. One of a single one replaces
// what was picked.
func (c *Character) Pick(ch *Choice, name string) {
	now := slices.Clone(c.Choices[ch.ID])
	if i := slices.Index(now, name); i >= 0 {
		now = slices.Delete(now, i, i+1)
	} else if ch.Count == 1 {
		now = []string{name}
	} else {
		now = append(now, name)
	}
	c.SetChoice(ch.ID, now)
}

// SetChoice keeps what's picked for a choice; nothing drops it.
func (c *Character) SetChoice(id string, picked []string) {
	if len(picked) == 0 {
		delete(c.Choices, id)
		return
	}
	if c.Choices == nil {
		c.Choices = map[string][]string{}
	}
	c.Choices[id] = picked
}

// worn is what When asks about.
type worn struct {
	armor   string // "light", "medium", "heavy" or none
	shield  bool
	weapons int
}

func (s *Sheet) wearing(items []gear) worn {
	var w worn
	for _, g := range items {
		for _, k := range []string{"light", "medium", "heavy"} {
			if g.is(k + " armor") {
				w.armor = k
			}
		}
		w.shield = w.shield || g.is("shield")
		if g.weapon() {
			w.weapons++
		}
	}
	return w
}

func (s *Sheet) applies(e active) bool {
	for _, c := range e.When {
		ok := false
		switch c {
		case "armor":
			ok = s.worn.armor != ""
		case "no armor":
			ok = s.worn.armor == ""
		case "no heavy armor":
			ok = s.worn.armor != "heavy"
		case "no shield":
			ok = !s.worn.shield
		case "one weapon":
			ok = s.worn.weapons == 1
		default:
			name, is := strings.CutPrefix(c, "feature ")
			ok = is && slices.ContainsFunc(s.effects, func(x active) bool { return strings.EqualFold(x.name, name) })
		}
		if !ok {
			return false
		}
	}
	return true
}

// plus is what effects add to a number. each, if set, hears of every one.
func (s *Sheet) plus(key string, each func(from string, n int)) int {
	total := 0
	for _, e := range s.effects {
		a, ok := e.Bonus[key]
		if !ok || !s.applies(e) {
			continue
		}
		n := a.At(s.env(e.source))
		total += n
		if each != nil && n != 0 {
			each(e.name, n)
		}
	}
	return total
}

// fits reports whether a weapon is one of those an effect covers.
func (s *Sheet) fits(a active, g gear) bool {
	if len(a.Attack.Weapons) == 0 {
		return true
	}
	return slices.ContainsFunc(a.Attack.Weapons, func(alt string) bool {
		not := false
		for _, w := range strings.Fields(alt) {
			if w == "not" {
				not = true
				continue
			}
			fits := g.fits(w)
			if w == "chosen" {
				fits = g.kindIn(s.C.Choices[a.id()])
			}
			if fits == not {
				return false
			}
			not = false
		}
		return true
	})
}

// kindIn reports whether a weapon is of one of the kinds: a +1 Longsword is
// a Longsword.
func (g gear) kindIn(kinds []string) bool {
	return g.b != nil && slices.ContainsFunc(kinds, func(k string) bool {
		return strings.Contains(strings.ToLower(g.b.Name+" "+markup.Plain(g.b.TypeLine)), strings.ToLower(k))
	})
}

// fits checks one word: how it's used, its category, a property, or a word
// of its name.
func (g gear) fits(w string) bool {
	switch w {
	case "unarmed":
		return g.unarmed
	case "melee", "ranged":
		return !g.unarmed && g.is(w+" weapon")
	case "simple", "martial":
		return g.is(w + " weapon")
	case "magic":
		return g.b != nil && (g.bonus > 0 || g.b.Rarity != "" && g.b.Rarity != "none" && g.b.Rarity != "unknown")
	}
	return hasProperty(g.props(), w) || slices.Contains(strings.Fields(strings.ToLower(g.Label())), w)
}

// pickWeapon is the weapon chosen, of those equipped, for an effect that
// covers one.
func (s *Sheet) pickWeapon(e active, items []gear) string {
	var could []string
	for _, g := range items {
		if g.weapon() && s.fits(e, g) && !slices.Contains(could, g.Label()) {
			could = append(could, g.Label())
		}
	}
	var ch *Choice
	if i := slices.IndexFunc(s.Choices, func(c *Choice) bool { return c.ID == e.id() }); i >= 0 {
		ch = s.Choices[i] // two effects on the same weapon
	} else {
		ch = s.choice(e.source, effect.Weapon, 1, could)
	}
	for _, p := range ch.Picked {
		if slices.Contains(could, p) {
			return p
		}
	}
	if len(could) == 1 {
		ch.Assumed = could[0]
		return could[0]
	}
	return ""
}

// why adds up an attack's bonus in words: "Str +3, proficiency +2".
type why []string

func (w *why) add(name string, n int) {
	if n != 0 {
		*w = append(*w, name+" "+signed(n))
	}
}

func signed(n int) string {
	if n < 0 {
		return "−" + strconv.Itoa(-n)
	}
	return "+" + strconv.Itoa(n)
}

// budget counts how many skills or expertise the choices add.
func budget(list []SkillChoice) int {
	n := 0
	for _, c := range list {
		n += c.Count
	}
	return n
}

// Proficient reports whether the character is proficient with a weapon.
func (s *Sheet) Proficient(cat *catalog.Catalog, id catalog.EntityID) bool {
	b := new(body.Item)
	return cat.Body(id, b) == nil && weaponProficient(s.Weapons, b)
}
