package character

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/effect/tolua"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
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
	// Change is the rest after which it can be changed; "" if it's for good.
	Change string
}

// Label is the choice's name and what it's of, where the name alone doesn't
// say: "Bugbear, a language".
func (ch *Choice) Label() string {
	if of := map[string]string{effect.Language: "a language", effect.Tool: "a tool", effect.SkillTool: "a skill or tool",
		effect.Save: "a saving throw", effect.Score: "an ability to increase", effect.ScoreSave: "an ability to increase",
		effect.Resistance: "a damage type to resist", effect.Weapon: "which weapon", effect.Cantrip: "a cantrip", effect.Training: "a weapon to train with"}[ch.What]; of != "" {
		return ch.Name + ", " + of
	}
	return ch.Name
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
	ref   model.Ref
	gain  int // the class level it came at
	level int // the class's level now, or the character's
	table []body.ClassTableGroup
	// item is the piece of equipment it is, from 1; armor that it's armor
	// or a shield, whose bonus counts only when it's the one worn.
	item   int
	armor  bool
	nth    int // of the same item, from 1: another wand has charges of its own
	at     int // its place among those with a script
	script string
}

func (s source) id() string { return s.group + "/" + s.name }

// active is an effect the character has.
type active struct {
	effect.Effect
	source
}

func (s *Sheet) env(x source) effect.Env {
	return effect.Env{Level: x.level, PB: s.PB, Mods: s.Mods, Column: func(name string) int { return columnInt(x.table, x.level, name) },
		Cell: func(name string) string {
			if f := column(x.table, name); f != nil {
				return f(x.level)
			}
			return ""
		}}
}

// NoScripts turns off all scripts, those of the books included (tntui
// -no-scripts). Set it before anything else happens.
var NoScripts bool

// scriptOf is an entry's script. Homebrew without one, and a book packed
// before packs said what entries do, has what its wording gives.
func (s *Sheet) scriptOf(r model.Ref, b any) string {
	if NoScripts {
		return ""
	}
	if src := *extract.ScriptField(b); src != "" {
		return src
	}
	id, ok := s.cat.Linked(r)
	if !ok {
		return ""
	}
	if m := s.cat.Entity(id).Pack.Manifest; !m.Homebrew() {
		if schema.Of(m) >= 4 {
			return "" // it does nothing
		}
		if !slices.Contains(s.old, m.ID) {
			s.old = append(s.old, m.ID)
		}
	}
	list, _ := extract.Of(b, nil)
	return tolua.Script(list)
}

// offer adds a choice, and what's picked for it does. An option picked is
// added to picked.
func (s *Sheet) offer(x source, c *effect.Choose, picked map[string]bool, classes []loadedClass) {
	n := 1
	if c.Count != "" {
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
	case effect.Feat:
		s.moreFeats += n
	default:
		from := c.From
		if c.What == effect.Cantrip {
			if from = s.cantrips(from); len(from) == 0 {
				s.Notes = append(s.Notes, x.name+" needs a cantrip that deals damage: choose one under Spells")
				return
			}
		}
		ch := s.choice(x, c.What, n, from)
		ch.Change = c.Change
		if c.What == effect.Cantrip && len(from) == 1 && len(ch.Picked) == 0 {
			ch.Assumed = from[0]
			picked[from[0]] = true
		}
		for _, p := range ch.Picked {
			picked[p] = c.What == effect.Option || c.What == effect.Cantrip
			var got effect.Effect
			give := func(g effect.Grant) { got.Grant = &g }
			raise := func() { got.Ability = &effect.Ability{Of: []string{p}, Add: max(c.Add, 1), Max: c.Max} }
			switch c.What {
			case effect.Tool:
				give(effect.Grant{Tools: []string{p}})
			case effect.Language:
				give(effect.Grant{Languages: []string{p}})
			case effect.Training:
				give(effect.Grant{Weapons: []string{p}})
			case effect.Resistance:
				give(effect.Grant{Resist: []string{p}})
			case effect.SkillTool:
				if slices.Contains(effect.Skills, p) {
					give(effect.Grant{Skills: []string{p}})
				} else {
					give(effect.Grant{Tools: []string{p}})
				}
			case effect.Save:
				give(effect.Grant{Saves: []string{p}})
			case effect.Score:
				raise()
			case effect.ScoreSave:
				raise()
				s.effects = append(s.effects, active{effect.Effect{Grant: &effect.Grant{Saves: []string{p}}}, x})
			case effect.Mastery:
				s.masteries = append(s.masteries, p)
				continue
			default:
				continue
			}
			s.effects = append(s.effects, active{got, x})
		}
	}
}

// cantrips are the names of those the character knows that deal damage and
// are on a list of one of the classes; any class's if there are none.
func (s *Sheet) cantrips(classes []string) []string {
	if s.cat == nil { // trying a script
		return []string{"Fire Bolt", "Eldritch Blast"}
	}
	var out []string
	for _, sp := range s.C.Spells {
		r, ok := ref(model.KindSpell, sp.Spell)
		if !ok {
			continue
		}
		id, ok := s.cat.Resolve(r)
		if !ok {
			continue
		}
		row := &s.cat.Entity(id).Row
		on := len(classes) == 0 || slices.ContainsFunc(row.Facet("class"), func(c string) bool {
			return slices.ContainsFunc(classes, func(x string) bool { return strings.EqualFold(c, x) })
		})
		if on && slices.Equal(row.Facet("level"), []string{"0"}) && len(row.Facet("damage")) > 0 && !slices.Contains(out, row.Name) {
			out = append(out, row.Name)
		}
	}
	return out
}

// gather collects the scripts of all the character's features, feats,
// options, species and background, and of what was picked in them.
func (s *Sheet) gather(classes []loadedClass) {
	seen := map[string]bool{}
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
			x := source{group: name, name: b.Name, from: from, ref: f.Ref, gain: f.Level, level: l.Level, script: s.scriptOf(f.Ref, b)}
			if l.cls != nil {
				x.table = l.cls.Table
			}
			s.takeScript(x, seen, classes)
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
	take := func(group, name string, r model.Ref, b any) {
		s.takeScript(source{group: group, name: name, from: name, ref: r, level: s.Level, script: s.scriptOf(r, b)}, seen, classes)
	}
	if r, ok := ref(model.KindSpecies, s.C.Species); ok {
		if b, ok := Lookup[body.Species](s.cat, r); ok {
			take("Species", b.Name, r, b)
		}
	}
	if r, ok := ref(model.KindBackground, s.C.Background); ok {
		if b, ok := Lookup[body.Background](s.cat, r); ok {
			take("Background", b.Name, r, b)
		}
	}
	for _, f := range s.C.Feats {
		if r, ok := ref(model.KindFeat, f); ok {
			if b, ok := Lookup[body.Feat](s.cat, r); ok {
				take("Feat", b.Name, r, b)
			}
		}
	}
	for _, f := range s.C.Options {
		if r, ok := ref(model.KindOptionalFeature, f); ok {
			if b, ok := Lookup[body.OptionalFeature](s.cat, r); ok {
				take("Option", b.Name, r, b)
			}
		}
	}
}

// dropReplaced drops the scripts of features that others stand in for.
func (s *Sheet) dropReplaced() {
	s.scripts = slices.DeleteFunc(s.scripts, func(sc *scripted) bool { return slices.Contains(s.replaced, strings.ToLower(sc.id())) })
}

// scores works out the ability scores, with what raises them.
func (s *Sheet) scores() {
	for i := range s.Scores {
		s.Scores[i] = s.C.Score(i)
	}
	for _, set := range []bool{false, true} { // increases, then the scores items set
		for _, e := range s.effects {
			a := e.Ability
			if a == nil || (a.Set > 0) != set || slices.ContainsFunc(e.When, func(w string) bool {
				name, is := effect.Active(w)
				return is && !s.C.Play.isActive(name)
			}) {
				continue
			}
			for _, k := range a.Of {
				i := slices.Index(Abilities[:], k)
				if i < 0 {
					continue
				}
				top := a.Max
				if top == 0 {
					top = 20
				}
				switch {
				case set:
					s.Scores[i] = max(s.Scores[i], a.Set)
				case a.Add < 0:
					s.Scores[i] += a.Add
				default:
					s.Scores[i] = max(s.Scores[i], min(s.Scores[i]+a.Add, top))
				}
			}
		}
	}
	for i := range s.Mods {
		s.Mods[i] = Mod(s.Scores[i])
	}
}

// notes says what the effects leave to the player.
func (s *Sheet) notes() {
	for _, e := range s.effects {
		if e.Note == "" {
			continue
		}
		n := e.name + " " + e.Note
		if e.Note == extract.Unread {
			n += ": set it under Details"
		}
		if !slices.Contains(s.Notes, n) {
			s.Notes = append(s.Notes, n)
		}
	}
	if NoScripts {
		s.Notes = append(s.Notes, "scripts are off (-no-scripts), so what features and items do isn't counted")
	}
	if len(s.old) > 0 {
		s.Notes = append(s.Notes, strings.Join(s.old, ", ")+" was packed before packs said what entries do, so less of what its features do is counted: "+
			"build it again (tntui-pack build)")
	}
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
		if _, option := effect.Chosen(c); option {
			continue // seen to by take
		}
		if name, is := effect.Active(c); is {
			if !s.C.Play.isActive(name) {
				return false
			}
			continue
		}
		ok := false
		switch c {
		case "armor":
			ok = s.worn.armor != ""
		case "no armor":
			ok = s.worn.armor == ""
		case "no heavy armor":
			ok = s.worn.armor != "heavy"
		case "no medium armor":
			ok = s.worn.armor != "heavy" && s.worn.armor != "medium"
		case "no shield":
			ok = !s.worn.shield
		case "one weapon":
			ok = s.worn.weapons == 1
		default:
			name, is := effect.NeedsFeature(c)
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
		if e.Bonus == nil || e.armor || !slices.ContainsFunc(e.Bonus.To, func(k string) bool { return strings.EqualFold(k, key) }) || !s.applies(e) {
			continue
		}
		n := e.Bonus.Add.At(s.env(e.source))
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
			if w == effect.ThisWeapon {
				fits = a.item > 0 && a.item == g.n
			}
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
		return g.b != nil && (g.b.Rarity != "" && g.b.Rarity != "none" && g.b.Rarity != "unknown")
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
