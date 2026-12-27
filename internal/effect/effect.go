// Package effect says what a feature, feat, trait, item or option does to a
// character sheet, as data: it grants something, offers a choice, changes
// weapon attacks, adds to a number, or has limited uses.
//
// Entries carry their effects in packs (the Effects field of a body). The
// pack builder works them out from the 5etools data, the books' wording
// (package extract) and what's written by hand; your own entries get them
// in the editor. They stay data on purpose: conditions are a short list
// (Conditions) and amounts plain arithmetic. What needs more than that is
// for a script.
package effect

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Effect is one thing an entry does. What's set says which kind it is;
// Part, From and When say whose it is and when it counts.
type Effect struct {
	// Part is the named part of the entry it belongs to: a species' trait,
	// or an option of a feature. Empty is the entry itself.
	Part string   `json:"part,omitempty"`
	From int      `json:"from,omitempty"` // the level it starts at
	When []string `json:"when,omitempty"` // all of these: see CheckCondition

	Grant   *Grant   `json:"grant,omitempty"`
	Choose  *Choose  `json:"choose,omitempty"`
	Attack  *Attack  `json:"attack,omitempty"`
	Bonus   *Bonus   `json:"bonus,omitempty"`
	Ability *Ability `json:"ability,omitempty"`
	// ArmorClass is the armor class without armor; the best one counts.
	ArmorClass Amount     `json:"armorClass,omitempty"`
	Use        *Use       `json:"use,omitempty"`
	Spend      *Spend     `json:"spend,omitempty"`
	Dice       *Dice      `json:"dice,omitempty"`
	Advantage  *Advantage `json:"advantage,omitempty"`
	Regain     *Regain    `json:"regain,omitempty"`
	// Note is something the sheet can't work out, for the player to do.
	Note string `json:"note,omitempty"`
}

// Grant gives things outright. Saves are ability codes ("wis"), Senses and
// Speeds as printed ("darkvision 60 ft.", "fly 60 ft."; "climb" alone is as
// fast as walking, and "walk 35 ft." the least it can be), Spells
// "Name|Source".
type Grant struct {
	Armor     []string `json:"armor,omitempty"`
	Weapons   []string `json:"weapons,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Skills    []string `json:"skills,omitempty"`
	Expertise []string `json:"expertise,omitempty"`
	Saves     []string `json:"saves,omitempty"`
	Resist    []string `json:"resist,omitempty"`
	Senses    []string `json:"senses,omitempty"`
	Speeds    []string `json:"speeds,omitempty"`
	Spells    []string `json:"spells,omitempty"`
}

// What a Choose is of.
const (
	Option      = "option" // one of the entry's parts, each with its effects
	Skill       = "skill"
	Expertise   = "expertise"
	Tool        = "tool"
	Language    = "language"
	Save        = "save"
	Mastery     = "mastery" // a kind of weapon to use the mastery property of
	Training    = "weapon training"
	SkillTool   = "skill or tool"
	Score       = "ability"          // an ability to increase
	ScoreSave   = "ability and save" // the same, with its saving throw
	Resistance  = "resistance"
	Feat        = "feat"
	Weapon      = "weapon" // a weapon carried: what an Attack with Pick asks for
	FromClass   = "class"  // in Choose.From: the skills the class chooses from
	ThisWeapon  = "this"   // in Attack.Weapons: the item itself
	chosePrefix = "chose "
	featPrefix  = "feature "
	actPrefix   = "active "
)

// Kinds are the values of Choose.What.
var Kinds = []string{Option, Skill, Expertise, Tool, Language, Save, Mastery, Training, SkillTool, Score, ScoreSave, Resistance, Feat}

// Choose lets the player pick Count things.
type Choose struct {
	What  string `json:"what"`
	Count Amount `json:"count,omitempty"` // 1 if not set
	// From limits the choice to these names. For tools a name can be a
	// type: "artisan's tools".
	From []string `json:"from,omitempty"`
	// Add and Max are for abilities: how much (1 if not set), and the
	// highest score it can reach (20 if not set).
	Add int `json:"add,omitempty"`
	Max int `json:"max,omitempty"`
	// Change is the rest after which it can be changed, ResetShort (or a
	// long one) or ResetLong; empty for a choice made for good.
	Change string `json:"change,omitempty"`
}

// Attack changes attacks with the weapons it covers.
type Attack struct {
	// Weapons are alternatives, each a list of words that must all fit:
	// "simple melee", "not two-handed", "magic", "unarmed", "chosen" (in a
	// weapon training choice of the same feature), "this" (the item), or a
	// word of a weapon's name. None means any weapon.
	Weapons []string `json:"weapons,omitempty"`
	// Pick limits it to one such weapon the player names.
	Pick bool `json:"pick,omitempty"`
	// Use is an ability that can be used instead, if it's better.
	Use        string `json:"use,omitempty"`
	Proficient bool   `json:"proficient,omitempty"`
	Hit        Amount `json:"hit,omitempty"`
	Damage     Amount `json:"damage,omitempty"`
	// With limits it to attacks made with this ability.
	With string `json:"with,omitempty"`
	// Dice are extra damage dice.
	Dice Roll `json:"dice,omitempty"`
}

// Bonus adds to numbers: those in Bonuses, or skills by name.
type Bonus struct {
	To  []string `json:"to"`
	Add Amount   `json:"add"`
}

// Ability raises ability scores: by Add, up to Max (20 if not set), or to
// Set if they're lower.
type Ability struct {
	Of  []string `json:"of"`
	Add int      `json:"add,omitempty"`
	Set int      `json:"set,omitempty"`
	Max int      `json:"max,omitempty"`
}

// Use is a number of uses that come back on a rest.
type Use struct {
	Name  string `json:"name"`
	Max   Amount `json:"max"`
	Reset string `json:"reset"`
	// Back is how many come back at dawn, a number or dice; empty for all.
	Back Roll `json:"back,omitempty"`
}

// Spend is something that takes Cost (1 if not set) of another entry's
// uses: ki points, a superiority die, a Channel Divinity.
type Spend struct {
	Name string `json:"name"`
	From string `json:"from"` // the Use's name, or the class table column's; SpellSlot (Cost is its lowest level), PactSlot or HitDie
	Cost Amount `json:"cost,omitempty"`
}

// Dice are what a feature rolls: a sneak attack's damage, a bard's
// inspiration.
type Dice struct {
	Name string `json:"name"`
	Roll Roll   `json:"roll"`
}

// Advantage is on d20 rolls: those in Rolls, or a skill by name. Only is
// what limits it, in words: "against being charmed".
type Advantage struct {
	On           []string `json:"on"`
	Only         string   `json:"only,omitempty"`
	Disadvantage bool     `json:"disadvantage,omitempty"`
}

// Rolls are what Advantage can be on, besides skills.
var Rolls = []string{"saves", "str saves", "dex saves", "con saves", "int saves", "wis saves", "cha saves", "death saves",
	"checks", "str checks", "dex checks", "con checks", "int checks", "wis checks", "cha checks", "initiative", "attacks"}

// When uses come back.
const (
	ResetShort = "short rest"
	ResetLong  = "long rest"
	// ResetOne comes back one at a time on a short rest, and whole on a
	// long one.
	ResetOne  = "one per short rest"
	ResetNone = "never"
	// ResetDawn is what magic items do: at dawn, whether or not anyone
	// rested.
	ResetDawn = "dawn"
)

// Resets lists them.
var Resets = []string{ResetShort, ResetLong, ResetOne, ResetNone, ResetDawn}

// Conditions are what When can ask for, besides "feature NAME" (the
// character has it) and "chose NAME" (picked in an option choice of the
// same entry) and "active NAME" (the player has switched it on: Rage).
var Conditions = []string{"armor", "no armor", "no heavy armor", "no medium armor", "no shield", "one weapon"}

// Bonuses are the numbers a Bonus can add to, besides skills. "untrained"
// is every skill without proficiency, "checks" every skill and initiative,
// "cantrips" how many are known.
var Bonuses = []string{"ac", "hp", "initiative", "speed", "saves", "checks", "passive-perception",
	"spell-dc", "spell-attack", "untrained", "cantrips"}

// Abilities are the ability codes.
var Abilities = []string{"str", "dex", "con", "int", "wis", "cha"}

// Skills are the skills' names.
var Skills = []string{"Acrobatics", "Animal Handling", "Arcana", "Athletics", "Deception", "History", "Insight",
	"Intimidation", "Investigation", "Medicine", "Nature", "Perception", "Performance", "Persuasion", "Religion",
	"Sleight of Hand", "Stealth", "Survival"}

// Chose is the condition that an option was picked, and Chosen the option
// a condition asks for.
func Chose(option string) string { return chosePrefix + option }

// Chosen is the option a "chose NAME" condition names.
func Chosen(when string) (string, bool) { return strings.CutPrefix(when, chosePrefix) }

// NeedsFeature is the feature a "feature NAME" condition names.
func NeedsFeature(when string) (string, bool) { return strings.CutPrefix(when, featPrefix) }

// WhenActive is the condition that a switch is on.
func WhenActive(name string) string { return actPrefix + name }

// Active is the switch an "active NAME" condition needs on.
func Active(when string) (string, bool) { return strings.CutPrefix(when, actPrefix) }

// CheckCondition reports whether When can hold w.
func CheckCondition(w string) error {
	for _, p := range []string{chosePrefix, featPrefix, actPrefix} {
		if name, ok := strings.CutPrefix(w, p); ok && strings.TrimSpace(name) != "" {
			return nil
		}
	}
	if !slices.Contains(Conditions, w) {
		return fmt.Errorf("unknown condition %q; it's one of %s, feature NAME, chose NAME or active NAME", w, strings.Join(Conditions, ", "))
	}
	return nil
}

// The names of the kinds of effect, as in the JSON.
const (
	KindGrant      = "grant"
	KindChoose     = "choose"
	KindAttack     = "attack"
	KindBonus      = "bonus"
	KindAbility    = "ability"
	KindArmorClass = "armorClass"
	KindUse        = "use"
	KindSpend      = "spend"
	KindDice       = "dice"
	KindAdvantage  = "advantage"
	KindRegain     = "regain"
	KindNote       = "note"
)

// Does lists the kinds of thing it does; a right one does one.
func (e Effect) Does() []string {
	var out []string
	for _, k := range []struct {
		name string
		on   bool
	}{{KindGrant, e.Grant != nil}, {KindChoose, e.Choose != nil}, {KindAttack, e.Attack != nil}, {KindBonus, e.Bonus != nil},
		{KindAbility, e.Ability != nil}, {KindArmorClass, e.ArmorClass != ""}, {KindUse, e.Use != nil}, {KindSpend, e.Spend != nil}, {KindDice, e.Dice != nil}, {KindAdvantage, e.Advantage != nil}, {KindRegain, e.Regain != nil}, {KindNote, e.Note != ""}} {
		if k.on {
			out = append(out, k.name)
		}
	}
	return out
}

// Problem is something wrong with an effect; Path is the field.
type Problem struct{ Path, Msg string }

// Check lists what's wrong with it.
func (e Effect) Check() []Problem {
	var out []Problem
	add := func(path, format string, args ...any) { out = append(out, Problem{path, fmt.Sprintf(format, args...)}) }
	if does := e.Does(); len(does) != 1 {
		if len(does) == 0 {
			add("", "does nothing: it needs one of grant, choose, attack, bonus, ability, armorClass, use, spend, dice, advantage, regain or note")
		} else {
			add("", "does %d things (%s): make each an effect of its own", len(does), strings.Join(does, ", "))
		}
	}
	for i, w := range e.When {
		if err := CheckCondition(w); err != nil {
			add(fmt.Sprintf("when[%d]", i), "%v", err)
		}
	}
	amount := func(path string, a Amount, needed bool) {
		if a == "" && needed {
			add(path, "required")
		} else if err := a.Check(); err != nil {
			add(path, "%v", err)
		}
	}
	in := func(path string, vals, allowed []string, what string) {
		for i, v := range vals {
			if !slices.ContainsFunc(allowed, func(a string) bool { return strings.EqualFold(a, v) }) {
				add(fmt.Sprintf("%s[%d]", path, i), "%q isn't %s", v, what)
			}
		}
	}
	amount("armorClass", e.ArmorClass, false)
	if g := e.Grant; g != nil {
		in("grant.saves", g.Saves, Abilities, "an ability (str … cha)")
		in("grant.skills", g.Skills, Skills, "a skill")
		in("grant.expertise", g.Expertise, Skills, "a skill")
		if g.Empty() {
			add("grant", "gives nothing")
		}
	}
	if c := e.Choose; c != nil {
		if !slices.Contains(Kinds, c.What) {
			add("choose.what", "can't choose %q; it's one of %s", c.What, strings.Join(Kinds, ", "))
		}
		amount("choose.count", c.Count, false)
		if c.Change != "" && c.Change != ResetShort && c.Change != ResetLong {
			add("choose.change", "must be %q or %q", ResetShort, ResetLong)
		}
		switch c.What {
		case Save, Score, ScoreSave:
			in("choose.from", c.From, Abilities, "an ability (str … cha)")
		case Skill, Expertise:
			in("choose.from", c.From, append([]string{FromClass}, Skills...), "a skill")
		case Option:
			if len(c.From) < 2 {
				add("choose.from", "needs the options to choose from")
			}
		}
	}
	if a := e.Attack; a != nil {
		if a.Use != "" && !slices.Contains(Abilities, a.Use) {
			add("attack.use", "%q isn't an ability (str … cha)", a.Use)
		}
		amount("attack.hit", a.Hit, false)
		amount("attack.damage", a.Damage, false)
		if a.With != "" && !slices.Contains(Abilities, a.With) {
			add("attack.with", "%q isn't an ability (str … cha)", a.With)
		}
		if err := a.Dice.Check(); err != nil {
			add("attack.dice", "%v", err)
		}
	}
	if b := e.Bonus; b != nil {
		if len(b.To) == 0 {
			add("bonus.to", "required")
		}
		in("bonus.to", b.To, append(slices.Clone(Bonuses), Skills...), "a number of the sheet ("+strings.Join(Bonuses, ", ")+") or a skill")
		amount("bonus.add", b.Add, true)
	}
	if a := e.Ability; a != nil {
		if len(a.Of) == 0 {
			add("ability.of", "required")
		}
		in("ability.of", a.Of, Abilities, "an ability (str … cha)")
		if (a.Add == 0) == (a.Set == 0) {
			add("ability", "needs either add or set")
		}
	}
	if u := e.Use; u != nil {
		if u.Name == "" {
			add("use.name", "required")
		}
		amount("use.max", u.Max, true)
		if !slices.Contains(Resets, u.Reset) {
			add("use.reset", "%q isn't one of %s", u.Reset, strings.Join(Resets, ", "))
		}
		if u.Back != "" && Amount(u.Back).Check() != nil && u.Back.Check() != nil {
			add("use.back", "a number or dice, such as 1d6 + 1: not %q", u.Back)
		}
		if u.Back != "" && u.Reset != ResetDawn {
			add("use.back", "only with reset: %s", ResetDawn)
		}
	}
	e.checkSpendDice(add)
	if e.Regain != nil {
		e.Regain.check(add)
	}
	if a := e.Advantage; a != nil {
		if len(a.On) == 0 {
			add("advantage.on", "required")
		}
		in("advantage.on", a.On, append(slices.Clone(Rolls), Skills...), "a roll ("+strings.Join(Rolls, ", ")+") or a skill")
	}
	if g := e.Grant; g != nil {
		for i, x := range g.Speeds {
			if _, _, ok := ReadSpeed(x); !ok {
				add(fmt.Sprintf("grant.speeds[%d]", i), "can't read the speed %q: want climb, or fly 60 ft.", x)
			}
		}
	}
	return out
}

// checkSpendDice is Check for what an effect spends or rolls.
func (e Effect) checkSpendDice(add func(path, format string, args ...any)) {
	if s := e.Spend; s != nil {
		if s.Name == "" {
			add("spend.name", "required")
		}
		if s.From == "" {
			add("spend.from", "required")
		}
		if err := s.Cost.Check(); err != nil {
			add("spend.cost", "%v", err)
		}
	}
	if d := e.Dice; d != nil {
		if d.Name == "" {
			add("dice.name", "required")
		}
		if d.Roll == "" {
			add("dice.roll", "required")
		} else if err := d.Roll.Check(); err != nil {
			add("dice.roll", "%v", err)
		}
	}
}

// Empty reports whether it gives nothing.
func (g Grant) Empty() bool {
	return len(g.Armor)+len(g.Weapons)+len(g.Tools)+len(g.Languages)+len(g.Skills)+len(g.Expertise)+len(g.Saves)+
		len(g.Resist)+len(g.Senses)+len(g.Speeds)+len(g.Spells) == 0
}

// Env is what amounts are worked out from. Level is of the class that has
// the feature, or the character's for the rest.
type Env struct {
	Level, PB int
	Mods      [6]int
	Column    func(name string) int    // of the class's table
	Cell      func(name string) string // the same, as printed
}

// Amount is a number: arithmetic on numbers, level, pb and the ability
// codes ("1 + cha min 1"), or a class table's column ("table Rages"). It
// can change with the level: "1 at 2 then 2 at 17".
type Amount string

// Number is a fixed amount.
func Number(n int) Amount { return Amount(strconv.Itoa(n)) }

// UnmarshalJSON also takes a plain number.
func (a *Amount) UnmarshalJSON(data []byte) error {
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil && len(data) > 0 && data[0] != '"' {
		*a = Amount(n.String())
		return nil
	}
	return json.Unmarshal(data, (*string)(a))
}

type step struct {
	from int
	at   func(Env) int
}

type parsed struct {
	steps []step
	err   error
}

var amounts sync.Map // Amount → parsed; there are few different ones

func (a Amount) parse() parsed {
	if p, ok := amounts.Load(a); ok {
		return p.(parsed)
	}
	var p parsed
	for _, s := range strings.Split(string(a), " then ") {
		s = strings.TrimSpace(s)
		from := 0
		if i := strings.LastIndex(s, " at "); i >= 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(s[i+4:])); err == nil {
				s, from = strings.TrimSpace(s[:i]), n
			}
		}
		f, err := parse(s)
		if err != nil {
			p = parsed{err: err}
			break
		}
		p.steps = append(p.steps, step{from, f})
	}
	slices.SortStableFunc(p.steps, func(x, y step) int { return x.from - y.from })
	amounts.Store(a, p)
	return p
}

// Check says what's wrong with it, if anything is; empty is fine.
func (a Amount) Check() error {
	if a == "" {
		return nil
	}
	return a.parse().err
}

// At works out the amount; 0 if it can't be read.
func (a Amount) At(e Env) int {
	if a == "" {
		return 0
	}
	n := 0
	for _, s := range a.parse().steps {
		if e.Level >= s.from {
			n = s.at(e)
		}
	}
	return n
}

// parse reads "10 + dex + con", "5 * level" or "cha min 1": * and / before
// + and -, then the least it can be.
func parse(text string) (func(Env) int, error) {
	if col, ok := strings.CutPrefix(text, "table "); ok {
		return func(e Env) int {
			if e.Column == nil {
				return 0
			}
			return e.Column(col)
		}, nil
	}
	bad := fmt.Errorf("can't read the amount %q", text)
	f := strings.Fields(text)
	least := func(n int) int { return n }
	if n := len(f); n > 2 && f[n-2] == "min" {
		lo, err := strconv.Atoi(f[n-1])
		if err != nil {
			return nil, bad
		}
		least, f = func(n int) int { return max(n, lo) }, f[:n-2]
	}
	if len(f)%2 == 0 {
		return nil, bad
	}
	term := func(s string) (func(Env) int, bool) {
		if n, err := strconv.Atoi(s); err == nil {
			return func(Env) int { return n }, true
		}
		switch s {
		case "level":
			return func(e Env) int { return e.Level }, true
		case "pb":
			return func(e Env) int { return e.PB }, true
		}
		i := slices.Index(Abilities, s)
		return func(e Env) int { return e.Mods[i] }, i >= 0
	}
	type part struct {
		sign int
		at   func(Env) int
	}
	var sum []part
	op := "+"
	for i := 0; i < len(f); i += 2 {
		t, ok := term(f[i])
		if !ok {
			return nil, bad
		}
		switch op {
		case "+":
			sum = append(sum, part{1, t})
		case "-":
			sum = append(sum, part{-1, t})
		case "*", "/":
			last := &sum[len(sum)-1]
			x, div := last.at, op == "/"
			last.at = func(e Env) int {
				if n := t(e); !div {
					return x(e) * n
				} else if n != 0 {
					return x(e) / n
				}
				return 0
			}
		default:
			return nil, bad
		}
		if i+1 < len(f) {
			op = f[i+1]
		}
	}
	return func(e Env) int {
		n := 0
		for _, p := range sum {
			n += p.sign * p.at(e)
		}
		return least(n)
	}, nil
}

// Table holds effects written by hand, by feature: "Class/Feature", with
// "Species", "Feat", "Option" (invocations, fighting styles, …),
// "Background" or "Item" for those not of a class. An entry covers all the
// feature's own text; one without effects says there's nothing to do.
type Table map[string][]Effect

// Key is a table's key for a feature.
func Key(group, name string) string { return strings.ToLower(group + "/" + name) }

// ParseTable reads and checks a table in YAML.
func ParseTable(data []byte) (Table, error) {
	var tree map[string]any
	if err := yaml.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		return nil, err
	}
	var in Table
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, err
	}
	t := Table{}
	var errs []error
	for k, list := range in {
		if !strings.Contains(k, "/") {
			errs = append(errs, fmt.Errorf("%s: want Class/Feature", k))
		}
		for i, e := range list {
			for _, p := range e.Check() {
				errs = append(errs, fmt.Errorf("%s, effect %d: %s: %s", k, i+1, p.Path, p.Msg))
			}
		}
		if list == nil {
			list = []Effect{}
		}
		t[strings.ToLower(k)] = list
	}
	return t, errors.Join(errs...)
}
