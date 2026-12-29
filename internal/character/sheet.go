package character

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Sheet is what's worked out from a character.
type Sheet struct {
	cat     *catalog.Catalog
	C       *Character
	Edition model.Edition
	Level   int
	PB      int
	Scores  [6]int
	Mods    [6]int
	Saves   [6]Check
	Skills  []Check // as Skills
	Passive int     // Perception

	MaxHP      int
	AC         int
	ACFrom     string // "Chain Mail, Shield"
	Initiative int
	Speed      int
	Speeds     []string // other ways of moving: "fly"
	Size       string
	Darkvision int
	Senses     []string // the others: "blindsight 10 ft."
	Resist     []string
	HitDice    []HitDie

	Attacks []Attack
	Casting []Casting
	Slots   [9]int
	Pact    int // pact slots, of level PactLevel
	PactLvl int

	Features []Feature
	Uses     []Use
	Spends   []Spend  // what takes from Uses
	Switches []Switch // what the player turns on and off
	Dice     []DiceRoll
	Regains  []Regain
	Edges    []Edge // advantage and disadvantage
	Actions  []Action

	Armor, Weapons, Tools, Languages []string

	Report Report
	// Todo are the choices still to make; Notes what the numbers leave out.
	Todo       []Todo
	Companions []*CompanionSheet
	Notes      []string

	// Grants are the spells its subclasses give.
	Grants      []Grant
	classSkills int // how many skills the first class chooses

	// Choices are what its features let the player pick, and MoreSkills and
	// MoreExpertise what they add to those budgets.
	Choices                   []*Choice
	MoreSkills, MoreExpertise []SkillChoice

	effects     []active
	scripts     []*scripted
	trial       *Trial   // a script being tried in place of an entry's
	replaced    []string // the ids of features that others stand in for
	taken       int      // how many entries' scripts it has
	events      []Event  // since it was worked out
	quiet       bool     // leaves them out
	tryErr      error    // the first script that failed
	engine      *engine
	moreFeats   int      // that its species lets it take
	old         []string // packs of books from before there were effects
	worn        worn
	masteries   []string          // the weapons picked for Weapon Mastery
	givenSkills map[string]string // by feature, whose they are
}

// Check is a d20 bonus. Prof is 1 for proficiency and 2 for expertise.
type Check struct {
	Name  string
	Bonus int
	Prof  int
	From  string // the feature that gives the proficiency, if one does
	Edge  int    // 1 for advantage always, -1 for disadvantage
}

// HitDie is the hit dice of one size.
type HitDie struct {
	Faces, Max, Used int
}

// Key is how Play.HitDice names it: "d10".
func (h HitDie) Key() string { return "d" + strconv.Itoa(h.Faces) }

// Attack is a weapon attack.
type Attack struct {
	Name   string
	Ref    *model.Ref
	Hit    int
	Damage string // "1d8+3 slashing"
	Note   string // properties and mastery
	Why    string // what Hit is made of: "Str +3, proficiency +2"
}

// Casting is a class's spellcasting.
type Casting struct {
	Class    string
	Ability  int // -1 when unknown
	DC, Hit  int
	Cantrips int    // known; 0 if the class table doesn't say
	Prepared int    // prepared or known
	Label    string // "prepared" or "known"
	MaxSpell int    // the highest spell level it has slots for
	// Arcana are the levels of a warlock's Mystic Arcanum spells: one
	// each, cast without a slot.
	Arcana []int
}

// Feature is a class, species or background feature, or a feat.
type Feature struct {
	Name  string
	From  string
	Level int // class level gained; 0 for the rest
	Ref   *model.Ref
}

// When uses come back.
const (
	ResetShort = effect.ResetShort
	ResetLong  = effect.ResetLong
	ResetOne   = effect.ResetOne
	ResetNone  = effect.ResetNone
	ResetDawn  = effect.ResetDawn
)

// Resets lists them.
var Resets = effect.Resets

// Use is something with limited uses.
type Use struct {
	Name  string
	Max   int
	Used  int
	Reset string
	Back  string // how many come back at dawn: "1d6+1", "3", or "" for all
}

// loadedClass is a class of the character with its bodies, where found.
type loadedClass struct {
	Class
	cls   *body.Class
	sub   *body.Subclass
	rules ClassRules
	subID catalog.EntityID
}

// Lookup reads a body by reference; ok is false when it isn't loaded.
func Lookup[T any](cat *catalog.Catalog, r model.Ref) (*T, bool) {
	id, ok := cat.Linked(r)
	if !ok {
		return nil, false
	}
	b := new(T)
	if cat.Body(id, b) != nil {
		return nil, false
	}
	return b, true
}

// Compute works out the sheet. Whatever isn't in the packs loaded is left
// out and listed in Report; it never fails.
func (c *Character) Compute(cat *catalog.Catalog) *Sheet { return c.compute(cat, nil) }

func (c *Character) compute(cat *catalog.Catalog, t *Trial) *Sheet {
	s := &Sheet{cat: cat, trial: t, C: c, Edition: c.Edition(), Level: c.TotalLevel(), Report: c.Check(cat)}
	s.PB = 2 + max(s.Level-1, 0)/4
	s.engine = engines.Get().(*engine)
	s.engine.vm.StartTurn()
	defer func() {
		engines.Put(s.engine)
		s.engine = nil
		for _, sc := range s.scripts { // compiled for that engine
			sc.script = nil
		}
	}()
	s.scores()
	var classes []loadedClass
	for i, cl := range c.Classes {
		l := loadedClass{Class: cl}
		if r, ok := ref(model.KindClass, cl.Class); ok {
			if b, ok := Lookup[body.Class](cat, r); ok {
				l.cls, l.rules = b, ReadClass(b, i == 0)
				if l.HitDie == 0 {
					l.HitDie = b.HitDie
				}
			}
		}
		if r, ok := cl.SubclassRef(); ok {
			l.sub, _ = Lookup[body.Subclass](cat, r)
		}
		if l.HitDie == 0 {
			l.HitDie = 8
			s.Notes = append(s.Notes, RefName(cl.Class)+"'s hit die isn't known; d8 is used")
		}
		classes = append(classes, l)
	}
	s.features(cat, classes)
	s.gather(classes)
	items := s.items(cat)
	s.takeTrial(classes)
	s.dropReplaced()
	s.runScripts(hookScores)
	s.scores() // with what raises them
	s.worn = s.wearing(items)
	s.runScripts(hookSheet)
	s.proficiencies(classes)
	s.hitPoints(classes)
	s.armorClass(items)
	s.attacks(items, classes)
	s.casting(cat, classes)
	s.uses(classes)
	s.companions(cat)
	s.play()
	s.adjust()
	s.actionScripts()
	s.notes()
	s.todo(cat, classes)
	return s
}

func (s *Sheet) has(feature string) bool {
	return slices.ContainsFunc(s.Features, func(f Feature) bool { return strings.EqualFold(f.Name, feature) })
}

// features lists what the character has, and reads the species.
func (s *Sheet) features(cat *catalog.Catalog, classes []loadedClass) {
	c := s.C
	for _, l := range classes {
		name := RefName(l.Class.Class)
		if l.cls != nil {
			for _, f := range l.cls.Features {
				if f.Level <= l.Level && !(f.GainSubclass && l.Subclass != "") {
					s.Features = append(s.Features, Feature{Name: f.Name, From: name, Level: f.Level, Ref: &f.Ref})
				}
			}
		}
		if l.sub != nil {
			for _, f := range l.sub.Features {
				if f.Level <= l.Level {
					s.Features = append(s.Features, Feature{Name: f.Name, From: l.sub.Name, Level: f.Level, Ref: &f.Ref})
				}
			}
		}
	}
	slices.SortStableFunc(s.Features, func(a, b Feature) int { return a.Level - b.Level })
	s.Speed = 30
	if r, ok := ref(model.KindSpecies, c.Species); ok {
		if sp, ok := Lookup[body.Species](cat, r); ok {
			if sp.Walk > 0 {
				s.Speed = sp.Walk
			}
			s.Speeds, s.Darkvision, s.Resist = sp.SpeedModes, sp.Darkvision, sp.Resist
			for i, z := range sp.Sizes {
				if i > 0 {
					s.Size += " or "
				}
				s.Size += sizeNames[z]
			}
			for _, t := range extract.Traits(sp.Entries) {
				s.Features = append(s.Features, Feature{Name: t.Name, From: sp.Name, Ref: &r})
			}
		}
	}
	add := func(k model.Kind, refs []string, from string) {
		for _, x := range refs {
			if r, ok := ref(k, x); ok {
				s.Features = append(s.Features, Feature{Name: r.Name, From: from, Ref: &r})
			}
		}
	}
	add(model.KindOptionalFeature, c.Options, "option")
	add(model.KindFeat, c.Feats, "feat")
}

var sizeNames = map[string]string{"T": "Tiny", "S": "Small", "M": "Medium", "L": "Large"}

func (s *Sheet) proficiencies(classes []loadedClass) {
	c := s.C
	add := func(to *[]string, v ...string) {
		for _, x := range v {
			if x != "" && !slices.ContainsFunc(*to, func(y string) bool { return strings.EqualFold(x, y) }) {
				*to = append(*to, x)
			}
		}
	}
	var saves [6]bool
	for i, l := range classes {
		add(&s.Armor, l.rules.Armor)
		add(&s.Weapons, l.rules.Weapons)
		add(&s.Tools, l.rules.Tools)
		if i == 0 {
			for _, a := range l.rules.Saves {
				saves[a] = true
			}
		}
	}
	if len(classes) > 0 {
		s.classSkills = classes[0].rules.SkillCount
	}
	add(&s.Armor, c.Proficiencies.Armor...)
	add(&s.Weapons, c.Proficiencies.Weapons...)
	add(&s.Tools, c.Proficiencies.Tools...)
	add(&s.Languages, c.Proficiencies.Languages...)
	var saveFrom [6]string
	give := func(list []string, from string) {
		for _, a := range list {
			if i := slices.Index(Abilities[:], strings.ToLower(a)); i >= 0 && !saves[i] {
				saves[i], saveFrom[i] = true, from
			}
		}
	}
	s.givenSkills = map[string]string{}
	expert := map[string]bool{}
	for _, e := range s.effects {
		g := e.Grant
		if g == nil || !s.applies(e) {
			continue
		}
		add(&s.Armor, g.Armor...)
		add(&s.Weapons, g.Weapons...)
		add(&s.Tools, g.Tools...)
		add(&s.Languages, g.Languages...)
		add(&s.Resist, g.Resist...)
		give(g.Saves, e.from)
		for _, k := range g.Skills {
			s.givenSkills[k] = e.from
		}
		for _, k := range g.Expertise {
			s.givenSkills[k], expert[k] = e.from, true
		}
		for _, x := range g.Senses {
			if n, _ := strconv.Atoi(numberRe.FindString(x)); strings.HasPrefix(x, "darkvision") {
				s.Darkvision = max(s.Darkvision, n)
			} else {
				add(&s.Senses, x)
			}
		}
	}
	give(c.Saves, "")
	for i := range s.Saves {
		s.Saves[i] = Check{Name: AbilityNames[i], Bonus: s.Mods[i], From: saveFrom[i]}
		if saves[i] {
			s.Saves[i].Bonus += s.PB
			s.Saves[i].Prof = 1
		}
		s.Saves[i].Bonus += s.plus("saves", nil)
	}
	s.edges()
	for i := range s.Saves {
		s.Saves[i].Edge = s.edge("saves", Abilities[i]+" saves")
	}
	untrained, checks := s.plus("untrained", nil), s.plus("checks", nil)
	for _, k := range Skills {
		ck := Check{Name: k.Name, Bonus: s.Mods[k.Ability], Prof: c.SkillLevel(k.Name), From: s.givenSkills[k.Name]}
		if ck.From != "" {
			ck.Prof = max(ck.Prof, 1)
		}
		if expert[k.Name] {
			ck.Prof = 2
		}
		ck.Bonus += s.PB*ck.Prof + s.plus(k.Name, nil) + checks
		if ck.Prof == 0 {
			ck.Bonus += untrained
		}
		ck.Edge = s.edge("checks", Abilities[k.Ability]+" checks", k.Name)
		s.Skills = append(s.Skills, ck)
		if k.Name == "Perception" {
			s.Passive = 10 + ck.Bonus + 5*ck.Edge + s.plus("passive-perception", nil)
		}
	}
	s.Initiative = s.Mods[Dex] + s.plus("initiative", nil) + checks
	s.speeds()
}

// SkillLevel is 0, 1 for proficiency or 2 for expertise.
func (c *Character) SkillLevel(name string) int {
	is := func(s string) bool { return strings.EqualFold(s, name) }
	switch {
	case slices.ContainsFunc(c.Expertise, is):
		return 2
	case slices.ContainsFunc(c.Skills, is):
		return 1
	}
	return 0
}

func (s *Sheet) hitPoints(classes []loadedClass) {
	for i, l := range classes {
		for lv := 1; lv <= l.Level; lv++ {
			hp := l.HitDie/2 + 1
			if i == 0 && lv == 1 {
				hp = l.HitDie
			} else if lv <= len(l.HP) && l.HP[lv-1] > 0 {
				hp = l.HP[lv-1]
			}
			s.MaxHP += max(hp+s.Mods[Con], 1)
		}
		s.addHitDice(l.HitDie, l.Level)
	}
	s.MaxHP += s.plus("hp", nil)
	for i := range s.HitDice {
		h := &s.HitDice[i]
		h.Used = clamp(s.C.Play.HitDice[h.Key()], 0, h.Max)
	}
}

func (s *Sheet) addHitDice(faces, n int) {
	for i := range s.HitDice {
		if s.HitDice[i].Faces == faces {
			s.HitDice[i].Max += n
			return
		}
	}
	s.HitDice = append(s.HitDice, HitDie{Faces: faces, Max: n})
}

// gear is a carried item with its body.
type gear struct {
	Item
	b   *body.Item
	ref model.Ref
	n   int // which piece of equipment, from 1
	// unarmed stands for an unarmed strike among the weapons.
	unarmed bool
}

func (g gear) weapon() bool {
	return g.b != nil && g.b.Damage != "" && (g.is("melee weapon") || g.is("ranged weapon"))
}

func (g gear) props() string {
	if g.b == nil {
		return ""
	}
	return strings.ToLower(markup.Plain(g.b.Properties))
}

func (g gear) is(t string) bool { return g.b != nil && slices.Contains(g.b.Types, t) }

var (
	acRe     = regexp.MustCompile(`^AC (\d+)( \+ Dex)?(?: \(max (\d+)\))?`)
	shieldRe = regexp.MustCompile(`^AC \+(\d+)`)
)

// items reads the equipment in use, and what it does. A magic item that
// needs attuning does nothing until it is.
func (s *Sheet) items(cat *catalog.Catalog) []gear {
	var out []gear
	same := map[model.Ref]int{}
	for i, it := range s.C.Equipment {
		if !it.Equipped {
			continue
		}
		g := gear{Item: it, n: i + 1}
		if r, ok := ref(model.KindItem, it.Item); ok {
			g.ref = r
			g.b, _ = Lookup[body.Item](cat, r)
		}
		if g.b != nil {
			if it.Attuned || g.b.Attunement == "" || g.b.Attunement == "optional" {
				x := source{group: "Item", name: it.Label(), from: it.Label(), ref: g.ref, level: s.Level, item: g.n,
					nth: same[g.ref] + 1, script: s.scriptOf(g.ref, g.b),
					armor: g.is("shield") || g.is("light armor") || g.is("medium armor") || g.is("heavy armor")}
				same[g.ref]++
				s.takeScript(x, map[string]bool{}, nil)
			} else {
				s.Notes = append(s.Notes, it.Label()+" isn't attuned, so its magic isn't counted")
			}
		}
		out = append(out, g)
	}
	return out
}

// armorBonus is what a suit of armor or a shield adds to its own AC.
func (s *Sheet) armorBonus(g gear) int {
	n := 0
	for _, e := range s.effects {
		if e.item == g.n && e.Bonus != nil && slices.Contains(e.Bonus.To, "ac") && s.applies(e) {
			n += e.Bonus.Add.At(s.env(e.source))
		}
	}
	return n
}

func number(re *regexp.Regexp, text string) int {
	if m := re.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

func (s *Sheet) armorClass(items []gear) {
	dex := s.Mods[Dex]
	var from []string
	armored, shield, other := false, 0, 0
	worn := ""
	ac := 0
	for _, g := range items {
		if g.b == nil {
			continue
		}
		dmg := markup.Plain(g.b.Damage)
		kind := ""
		for _, k := range []string{"light", "medium", "heavy"} {
			if g.is(k + " armor") {
				kind = k
			}
		}
		switch m := acRe.FindStringSubmatch(dmg); {
		case kind != "" && m != nil:
			n, _ := strconv.Atoi(m[1])
			if m[2] != "" {
				d := dex
				if m[3] != "" {
					lim, _ := strconv.Atoi(m[3])
					d = min(d, lim)
				}
				n += d
			}
			n += s.armorBonus(g)
			if !armored || n > ac { // one suit counts: the best
				if ac, worn = n, g.Label(); armored {
					s.Notes = append(s.Notes, "more than one suit of armor is equipped; "+worn+" is counted")
				}
			}
			armored = true
			if !armorProficient(s.Armor, kind) {
				s.Notes = append(s.Notes, "not proficient with "+g.Label())
			}
		case g.is("shield"):
			n := number(shieldRe, dmg) + s.armorBonus(g)
			shield = max(shield, n) // one shield counts
			from = append(from, g.Label())
			if !armorProficient(s.Armor, "shield") {
				s.Notes = append(s.Notes, "not proficient with shields")
			}
		}
	}
	if !armored {
		ac = 10 + dex
		for _, e := range s.effects {
			if e.ArmorClass == "" || !s.applies(e) {
				continue
			}
			if n := e.ArmorClass.At(s.env(e.source)); n > ac {
				ac, worn = n, e.name
			}
		}
		if worn == "" {
			worn = "unarmored"
		}
	}
	from = append([]string{worn}, from...)
	other += s.plus("ac", func(name string, _ int) {
		if !slices.Contains(from, name) {
			from = append(from, name)
		}
	})
	s.AC, s.ACFrom = ac+shield+other, strings.Join(from, ", ")
}

func (s *Sheet) attacks(items []gear, classes []loadedClass) {
	// What each weapon effect covers, with the weapon picked for those of
	// just one.
	covers := func(g gear) []active {
		var out []active
		for _, e := range s.effects {
			if e.Attack != nil && s.applies(e) && s.fits(e, g) && (!e.Attack.Pick || s.pickWeapon(e, items) == g.Label()) {
				out = append(out, e)
			}
		}
		return append(out, s.attackScripts(g)...)
	}
	// add works out an attack: the best ability allowed, proficiency, and
	// what's added to it.
	add := func(g gear, a Attack, allowed []int, prof bool, damage func(bonus int) string) {
		on := covers(g)
		for _, e := range on {
			if i := slices.Index(Abilities[:], e.Attack.Use); i >= 0 {
				allowed = append(allowed, i)
			}
			prof = prof || e.Attack.Proficient
		}
		with := allowed[0]
		for _, i := range allowed {
			if s.Mods[i] > s.Mods[with] {
				with = i
			}
		}
		w := why{strings.ToUpper(Abilities[with][:1]) + Abilities[with][1:] + " " + signed(s.Mods[with])}
		a.Hit = s.Mods[with]
		if prof {
			a.Hit += s.PB
			w.add("proficiency", s.PB)
		} else {
			w = append(w, "not proficient")
		}
		on = slices.DeleteFunc(on, func(e active) bool { return e.Attack.With != "" && e.Attack.With != Abilities[with] })
		plus := 0
		dice := ""
		extra := func(name string, hit, dmg int) {
			a.Hit += hit
			w.add(name, hit)
			plus += dmg
		}
		bonus := s.Mods[with]
		for _, e := range on {
			name := e.name
			if e.item > 0 {
				name = "magic"
			}
			extra(name, e.Attack.Hit.At(s.env(e.source)), e.Attack.Damage.At(s.env(e.source)))
			if d := e.Attack.Dice.At(s.env(e.source)); d != "" {
				dice += " + " + d + " (" + name + ")"
			}
		}
		if !g.unarmed {
			extra("yours", s.C.Bonuses["attack"], s.C.Bonuses["damage"])
		}
		a.Damage = damage(bonus+plus) + dice
		if m := diceRe.FindString(a.Note); m != "" { // versatile
			a.Note = strings.Replace(a.Note, m, m+signedOrNone(bonus+plus), 1)
		}
		a.Why = strings.Join(w, ", ")
		s.Attacks = append(s.Attacks, a)
	}
	for _, g := range items {
		if !g.weapon() {
			continue
		}
		props := g.props()
		allowed := []int{Str}
		if g.is("ranged weapon") && !hasProperty(props, "thrown") {
			allowed = []int{Dex}
		} else if hasProperty(props, "finesse") {
			allowed = []int{Str, Dex}
		}
		a := Attack{Name: g.Label(), Ref: &g.ref, Note: markup.Plain(g.b.Properties)}
		if g.b.Mastery != "" && g.kindIn(s.masteries) {
			a.Note = strings.Trim(a.Note+" · mastery: "+markup.Plain(g.b.Mastery), " ·")
		}
		add(g, a, allowed, weaponProficient(s.Weapons, g.b),
			func(n int) string { return damageWith(markup.Plain(g.b.Damage), n) })
	}
	// Unarmed strikes: 1, or a monk's die from the class table.
	die := ""
	for _, l := range classes {
		if l.cls != nil {
			if f := column(l.cls.Table, "martial arts"); f != nil && f(l.Level) != "" {
				die = f(l.Level)
			}
		}
	}
	add(gear{unarmed: true}, Attack{Name: "Unarmed strike"}, []int{Str}, true, func(n int) string {
		if die == "" {
			return fmt.Sprintf("%d bludgeoning", max(1+n, 0))
		}
		return die + signedOrNone(n) + " bludgeoning"
	})
}

var diceRe = regexp.MustCompile(`\d+d\d+`)

// damageWith adds a bonus to the dice of "1d8 slashing".
func damageWith(text string, bonus int) string {
	dice, rest, _ := strings.Cut(text, " ")
	return strings.TrimSpace(dice + signedOrNone(bonus) + " " + strings.ToLower(rest))
}

func signedOrNone(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%+d", n)
}

func (s *Sheet) casting(cat *catalog.Catalog, classes []loadedClass) {
	defer s.givenSpells(cat)
	var kinds []struct {
		kind  string
		level int
	}
	for _, l := range classes {
		got, choose := l.grants(cat)
		s.Grants = append(s.Grants, got...)
		if choose {
			s.Notes = append(s.Notes, l.sub.Name+" gives one of several lists of spells: add yours in the builder")
		}
		if l.cls == nil {
			continue
		}
		kind, table := l.cls.Caster, l.cls.Table
		if kind == "" && l.sub != nil && l.sub.Caster != "" {
			kind, table = l.sub.Caster, l.sub.Table
		}
		if kind == "" {
			continue
		}
		ca := Casting{Class: l.cls.Name, Ability: s.spellAbility(cat, l), Label: "prepared"}
		if ca.Ability >= 0 {
			ca.DC = 8 + s.PB + s.Mods[ca.Ability] + s.plus("spell-dc", nil)
			ca.Hit = s.PB + s.Mods[ca.Ability] + s.plus("spell-attack", nil)
		}
		if ca.Cantrips = columnInt(table, l.Level, "cantrips"); ca.Cantrips > 0 {
			ca.Cantrips += s.plus("cantrips", nil)
		}
		if ca.Prepared = columnInt(table, l.Level, "prepared spells", "spells prepared"); ca.Prepared == 0 {
			if ca.Prepared = columnInt(table, l.Level, "spells known"); ca.Prepared > 0 {
				ca.Label = "known"
			}
		}
		if kind == "pact" {
			s.Pact, s.PactLvl = pactSlots(l.Level)
			ca.MaxSpell = s.PactLvl
			for _, f := range l.cls.Features { // at 11, 13, 15 and 17: levels 6 to 9
				if strings.HasPrefix(f.Name, "Mystic Arcanum") && f.Level <= l.Level {
					ca.Arcana = append(ca.Arcana, 6+(f.Level-11)/2)
				}
			}
		} else {
			own := slotTable[clamp(casterLevel(kind, l.Level, true), 0, 20)]
			for i, n := range own {
				if n > 0 {
					ca.MaxSpell = i + 1
				}
			}
			kinds = append(kinds, struct {
				kind  string
				level int
			}{kind, l.Level})
		}
		if ca.Prepared == 0 && ca.Ability >= 0 && ca.MaxSpell > 0 { // the 2014 classes that prepare: level + modifier
			lv := l.Level
			if kind != "full" {
				lv /= 2
			}
			ca.Prepared = max(lv+s.Mods[ca.Ability], 1)
		}
		s.Casting = append(s.Casting, ca)
	}
	total := 0
	for _, k := range kinds {
		total += casterLevel(k.kind, k.level, len(kinds) == 1)
	}
	s.Slots = slotTable[clamp(total, 0, 20)]
}

// spellAbility is what the class's own text names, else what the class is
// known for; -1 if neither.
func (s *Sheet) spellAbility(cat *catalog.Catalog, l loadedClass) int {
	if a, ok := spellAbilities[strings.ToLower(l.cls.Name)]; ok {
		return a
	}
	refs := l.cls.Features
	if l.sub != nil {
		refs = append(slices.Clip(refs), l.sub.Features...)
	}
	for _, f := range refs {
		if f.Level > 3 || !strings.Contains(f.Name, "casting") && !strings.Contains(f.Name, "Magic") {
			continue
		}
		b, ok := Lookup[body.ClassFeature](cat, f.Ref)
		if !ok {
			continue
		}
		for _, n := range b.Entries {
			if m := spellAbilityRe.FindStringSubmatch(extract.Text(n)); m != nil {
				return slices.Index(AbilityNames[:], m[1])
			}
		}
	}
	s.Notes = append(s.Notes, l.cls.Name+"'s spellcasting ability isn't known: set the spell save DC and attack by hand")
	return -1
}

// uses lists what's limited: from class table columns and effects, then
// the user's own counters.
func (s *Sheet) uses(classes []loadedClass) {
	rages := ResetLong
	if s.Edition == model.EditionOne {
		rages = ResetOne
	}
	add := func(name string, n int, reset string, back ...string) {
		if n > 0 && !slices.ContainsFunc(s.Uses, func(u Use) bool { return u.Name == name }) {
			s.Uses = append(s.Uses, Use{Name: name, Max: n, Reset: reset, Back: strings.Join(back, "")})
		}
	}
	for _, l := range classes {
		if l.cls == nil {
			continue
		}
		for _, col := range []struct{ name, reset string }{
			{"Rages", rages}, {"Ki Points", ResetShort}, {"Focus Points", ResetShort},
			{"Sorcery Points", ResetLong}, {"Second Wind", ResetOne}, {"Channel Divinity", ResetOne},
			{"Wild Shape", ResetOne}, {"Favored Enemy", ResetLong},
		} {
			add(col.name, columnInt(l.cls.Table, l.Level, col.name), col.reset)
		}
		for _, ca := range s.Casting {
			if ca.Class == l.cls.Name {
				for _, a := range ca.Arcana {
					add("Mystic Arcanum (level "+strconv.Itoa(a)+")", 1, ResetLong)
				}
			}
		}
	}
	for i, e := range s.effects {
		if e.Use == nil || !s.applies(e) {
			continue
		}
		// A later effect of the same feature takes over: a bard's
		// inspiration comes back on a short rest from level 5.
		if slices.ContainsFunc(s.effects[i+1:], func(x active) bool {
			return x.Use != nil && x.Use.Name == e.Use.Name && x.id() == e.id() && s.applies(x)
		}) {
			continue
		}
		back := string(e.Use.Back)
		if _, err := strconv.Atoi(back); err != nil {
			back = e.Use.Back.At(s.env(e.source))
		}
		add(e.Use.Name, e.Use.Max.At(s.env(e.source)), e.Use.Reset, back)
	}
	for _, ct := range s.C.Counters {
		add(ct.Name, ct.Max, ct.Reset)
	}
	for i := range s.Uses {
		s.Uses[i].Used = clamp(s.C.Play.Uses[s.Uses[i].Name], 0, s.Uses[i].Max)
	}
}

// adjust applies the user's bonuses, then overrides.
func (s *Sheet) adjust() {
	apply := func(key string, v *int) {
		*v += s.C.Bonuses[key]
		if o, ok := s.C.Overrides[key]; ok {
			*v = o
		}
	}
	apply("ac", &s.AC)
	apply("hp", &s.MaxHP)
	s.MaxHP = max(s.MaxHP, min(s.Level, 1))
	apply("initiative", &s.Initiative)
	apply("speed", &s.Speed)
	apply("passive-perception", &s.Passive)
	for i := range s.Saves {
		s.Saves[i].Bonus += s.C.Bonuses["saves"]
	}
	for i := range s.Casting {
		apply("spell-dc", &s.Casting[i].DC)
		apply("spell-attack", &s.Casting[i].Hit)
	}
	if n := s.C.Play.Exhaustion; n > 0 {
		if s.Edition == model.EditionOne {
			s.Notes = append(s.Notes, fmt.Sprintf("exhaustion %d: −%d to every d20 roll and −%d ft. speed, not counted above", n, 2*n, 5*n))
		} else {
			s.Notes = append(s.Notes, fmt.Sprintf("exhaustion %d: its effects aren't counted above", n))
		}
	}
	attuned := 0
	for _, it := range s.C.Equipment {
		if it.Attuned {
			attuned++
		}
	}
	if attuned > 3 {
		s.Notes = append(s.Notes, fmt.Sprintf("attuned to %d items; the usual limit is 3", attuned))
	}
}

// HP is the current hit points.
func (s *Sheet) HP() int { return max(s.MaxHP-s.C.Play.Damage, 0) }

// Options lists the optional features the character's classes choose:
// how many are known now, and their type codes.
func (c *Character) OptionChoices(cat *catalog.Catalog) []OptionChoice {
	var out []OptionChoice
	for _, cl := range c.Classes {
		var ops []body.OptionProgression
		if r, ok := ref(model.KindClass, cl.Class); ok {
			if b, ok := Lookup[body.Class](cat, r); ok {
				ops = append(ops, b.Options...)
			}
		}
		if r, ok := cl.SubclassRef(); ok {
			if b, ok := Lookup[body.Subclass](cat, r); ok {
				ops = append(ops, b.Options...)
			}
		}
		for _, op := range ops {
			if n := op.Known[clamp(cl.Level, 1, 20)-1]; n > 0 {
				// A subclass can add to its class's own (a Champion's second
				// fighting style).
				if i := slices.IndexFunc(out, func(o OptionChoice) bool { return slices.Equal(o.Types, op.Types) }); i >= 0 {
					out[i].Known += n
					continue
				}
				out = append(out, OptionChoice{Name: op.Name, Types: op.Types, Known: n, Level: cl.Level})
			}
		}
	}
	return out
}

// OptionChoice is a number of optional features to choose.
type OptionChoice struct {
	Name  string
	Types []string
	Known int
	Level int // of the class
}

// todo lists the choices that look unfinished, or are more than the rules
// give. They're reminders: nothing is refused.
func (s *Sheet) todo(cat *catalog.Catalog, classes []loadedClass) {
	c := s.C
	add := func(step, short, format string, args ...any) {
		s.Todo = append(s.Todo, Todo{Step: step, Text: fmt.Sprintf(format, args...), Short: short})
	}
	of := func(what string, have, want int) string { return fmt.Sprintf("%s %d/%d", what, have, want) }
	if len(classes) == 0 {
		add("class", "a class", "choose a class")
	}
	for _, l := range classes {
		if l.Subclass == "" && l.rules.SubclassLevel > 0 && l.Level >= l.rules.SubclassLevel {
			add("subclass", "a subclass", "choose a %s subclass", RefName(l.Class.Class))
		}
	}
	if c.Species == "" {
		add("species", "a species", "choose a species")
	}
	if c.Background == "" {
		add("background", "a background", "choose a background")
	}
	if c.Abilities == (Scores{10, 10, 10, 10, 10, 10}) {
		add("abilities", "ability scores", "set the ability scores")
	}
	if c.Rules == "2024" && c.Background != "" && c.Origin.Total() < 3 {
		add("abilities", of("ability increases", c.Origin.Total(), 3), "add the background's ability increases (%d of 3)", c.Origin.Total())
	}
	for _, ch := range s.Choices {
		if n := len(ch.Picked); n < ch.Count && ch.Assumed == "" && (ch.What != effect.Weapon || len(ch.From) > 1) {
			add("features", of(ch.Name, n, ch.Count), "%s: %d of %d chosen", ch.Label(), n, ch.Count)
		} else if n > ch.Count {
			add("features", of(ch.Name, n, ch.Count), "%s: %d chosen, %d more than its level gives", ch.Label(), n, n-ch.Count)
		}
	}
	if s.classSkills > 0 {
		if b := s.SkillBudget(cat); b.Left() > 0 {
			add("skills", of("skills", b.Have, b.Want), "choose skills: %d of %d", b.Have, b.Want)
		}
	}
	if b := s.ExpertiseBudget(); b.Left() > 0 {
		add("skills", of("expertise", b.Have, b.Want), "choose expertise: %d of %d", b.Have, b.Want)
	}
	styles, origin, levels := s.FeatBudgets(cat)
	if styles.Left() > 0 {
		add("feats", "a fighting style", "choose a fighting style feat")
	}
	if origin.Left() > 0 {
		add("feats", of("origin feats", origin.Have, origin.Want), "choose feats from its origin: %d of %d", origin.Have, origin.Want)
	}
	if levels.Left() > 0 {
		add("feats", of("ability or feat", levels.Have, levels.Want), "use ability score improvements (a feat, or +2 under Abilities): %d of %d", levels.Have, levels.Want)
	}
	if n := len(c.Proficiencies.Languages); n < 3 && c.Rules == "2024" && c.Species != "" && !s.speciesSpeaks() {
		add("details", of("languages", n, 3), "choose languages, Common and two more: %d of 3", n)
	}
	for _, o := range c.OptionChoices(cat) {
		if n := c.CountOptions(cat, o.Types); n < o.Known {
			add("options", of(o.Name, n, o.Known), "%s: %d of %d chosen", o.Name, n, o.Known)
		} else if n > o.Known {
			add("options", of(o.Name, n, o.Known), "%s: %d chosen, %d more than its level gives", o.Name, n, n-o.Known)
		}
	}
	if len(s.Casting) == 1 { // which class a spell is from isn't kept
		ca := s.Casting[0]
		cantrips, spells, arcana := s.SpellBudget(cat, ca)
		if cantrips.Left() > 0 {
			add("spells", of("cantrips", cantrips.Have, cantrips.Want), "choose cantrips: %d of %d", cantrips.Have, cantrips.Want)
		}
		if spells.Left() > 0 {
			add("spells", of("spells", spells.Have, spells.Want), "choose spells: %d of %d %s", spells.Have, spells.Want, ca.Label)
		}
		for _, lv := range arcana {
			add("spells", fmt.Sprintf("a level %d spell", lv), "choose a level %d spell (Mystic Arcanum)", lv)
		}
	}
}

// CountOptions is how many of the optional features chosen are of types.
func (c *Character) CountOptions(cat *catalog.Catalog, types []string) int {
	n := 0
	for _, o := range c.Options {
		r, ok := ref(model.KindOptionalFeature, o)
		if !ok {
			continue
		}
		if id, ok := cat.Resolve(r); ok {
			for _, t := range cat.Entity(id).Row.Facet("ftype") {
				if slices.ContainsFunc(types, func(x string) bool { return strings.EqualFold(x, t) }) {
					n++
					break
				}
			}
		}
	}
	return n
}

// SpellLevel is a spell's level, or -1 when it isn't loaded.
func SpellLevel(cat *catalog.Catalog, spell string) int {
	if r, ok := ref(model.KindSpell, spell); ok {
		if id, ok := cat.Resolve(r); ok {
			if v := cat.Entity(id).Row.Facet("level"); len(v) > 0 {
				if n, err := strconv.Atoi(v[0]); err == nil {
					return n
				}
			}
		}
	}
	return -1
}

// BackgroundSkills are the skills a background gives outright.
func BackgroundSkills(cat *catalog.Catalog, background string) []string {
	r, ok := ref(model.KindBackground, background)
	if !ok {
		return nil
	}
	b, ok := Lookup[body.Background](cat, r)
	if !ok {
		return nil
	}
	var out []string
	for _, k := range Skills {
		if slices.ContainsFunc(b.Skills, func(s string) bool { return strings.EqualFold(s, k.Name) }) {
			out = append(out, k.Name)
		}
	}
	return out
}

var increaseRe = regexp.MustCompile(`^(Strength|Dexterity|Constitution|Intelligence|Wisdom|Charisma) \+(\d)$`)

// SpeciesIncreases are the ability increases a 2014 race gives: those that
// are fixed, and the text when some are the player's to choose.
func SpeciesIncreases(sp *body.Species) (fixed Scores, choose string) {
	for _, n := range sp.Attributes {
		it, ok := n.(entries.ListItem)
		if !ok || !strings.HasPrefix(it.Name, "Ability Score") {
			continue
		}
		var text []string
		for _, ch := range it.Children {
			text = append(text, extract.Text(ch))
		}
		full := strings.Join(text, " ")
		for _, part := range strings.Split(full, ";") {
			if m := increaseRe.FindStringSubmatch(strings.TrimSpace(part)); m != nil {
				n, _ := strconv.Atoi(m[2])
				fixed[slices.Index(AbilityNames[:], m[1])] += n
			} else {
				choose = full
			}
		}
	}
	return fixed, choose
}
