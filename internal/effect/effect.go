// Package effect says what a feature, feat, trait or optional feature does
// to a character sheet, as data: it grants something, offers a choice,
// changes weapon attacks, adds to a number, or has limited uses.
//
// Effects come from three places and look the same whichever it is: the
// table in this package (official.yaml), for what can't be read from the
// books' wording; the wording itself (package character); and, later, packs.
// They stay data on purpose. Conditions are a short list (Conditions) and
// amounts plain arithmetic; what needs more than that is for a script.
package effect

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Effect is one thing a feature does. What's set says which kind it is;
// From and When limit it.
type Effect struct {
	From int      `yaml:"from,omitempty"` // the class level it starts at
	When []string `yaml:"when,omitempty"` // all of these: Conditions, or "feature NAME"

	Grant  *Grant  `yaml:"grant,omitempty"`
	Choose *Choose `yaml:"choose,omitempty"`
	Attack *Attack `yaml:"attack,omitempty"`
	// Bonus adds to numbers, by the names in Bonuses or a skill's.
	Bonus map[string]Amount `yaml:"bonus,omitempty"`
	// ArmorClass is the armor class without armor; the best one counts.
	ArmorClass *Amount `yaml:"armor-class,omitempty"`
	Use        *Use    `yaml:"use,omitempty"`
}

// Grant gives proficiencies. Saves are ability codes ("wis").
type Grant struct {
	Armor     []string `yaml:"armor,omitempty,flow"`
	Weapons   []string `yaml:"weapons,omitempty,flow"`
	Tools     []string `yaml:"tools,omitempty,flow"`
	Languages []string `yaml:"languages,omitempty,flow"`
	Skills    []string `yaml:"skills,omitempty,flow"`
	Saves     []string `yaml:"saves,omitempty,flow"`
}

// What a Choose is of.
const (
	Option    = "option" // one of a feature's own options, each with its effects
	Skill     = "skill"
	Expertise = "expertise"
	Tool      = "tool"
	Language  = "language"
	Save      = "save"
	Weapon    = "weapon"  // a weapon carried
	Mastery   = "mastery" // a kind of weapon to use the mastery property of
	Training  = "weapon training"
	SkillTool = "skill or tool"
)

// Kinds are the values of Choose.What.
var Kinds = []string{Option, Skill, Expertise, Tool, Language, Save, Weapon, Mastery, Training, SkillTool}

// FromClass in Choose.From stands for the skills the class chooses from.
const FromClass = "class"

// Choose lets the player pick Count things.
type Choose struct {
	What  string `yaml:"what"`
	Count Amount `yaml:"count,omitempty"` // 1 if not set
	// From limits the choice to these names. For tools a name can be a
	// type: "artisan's tools".
	From []string `yaml:"from,omitempty,flow"`
}

// Attack changes attacks with the weapons it covers.
type Attack struct {
	// Weapons are alternatives, each a list of words that must all fit:
	// "simple melee", "not two-handed", "magic", "unarmed", "chosen" (in a
	// weapon training choice of the same feature), or a weapon's name. None
	// means any weapon.
	Weapons []string `yaml:"weapons,omitempty,flow"`
	// Pick limits it to one such weapon the player names.
	Pick bool `yaml:"pick,omitempty"`
	// Use is an ability that can be used instead, if it's better.
	Use        string `yaml:"use,omitempty"`
	Proficient bool   `yaml:"proficient,omitempty"`
	Hit        Amount `yaml:"hit,omitempty"`
	Damage     Amount `yaml:"damage,omitempty"`
}

// Use is a number of uses that come back on a rest.
type Use struct {
	Name  string `yaml:"name"`
	Max   Amount `yaml:"max"`
	Reset string `yaml:"reset"`
}

// Conditions are what When can ask for, besides "feature NAME".
var Conditions = []string{"armor", "no armor", "no heavy armor", "no shield", "one weapon"}

// Bonuses are the numbers Bonus can add to, besides skills. "untrained" is
// every skill without proficiency; "cantrips" how many are known.
var Bonuses = []string{"ac", "hp", "initiative", "speed", "saves", "passive-perception", "spell-dc", "spell-attack", "untrained", "cantrips"}

// Env is what amounts are worked out from. Level is of the class that has
// the feature, or the character's for the rest.
type Env struct {
	Level, PB int
	Mods      [6]int
	Column    func(name string) int // of the class's table
}

// Amount is a number: arithmetic on level, pb, the ability codes and
// numbers, "cha min 1", a class table's column ("table Rages"), or a map
// from the level each starts at.
type Amount struct {
	steps []step
}

type step struct {
	from int
	at   func(Env) int
}

// IsZero reports whether the amount was left out.
func (a Amount) IsZero() bool { return len(a.steps) == 0 }

// At works out the amount.
func (a Amount) At(e Env) int {
	n := 0
	for _, s := range a.steps {
		if e.Level >= s.from {
			n = s.at(e)
		}
	}
	return n
}

// Number is a fixed amount.
func Number(n int) Amount { return Amount{[]step{{0, func(Env) int { return n }}}} }

// UnmarshalYAML implements yaml.Unmarshaler.
func (a *Amount) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		f, err := parse(n.Value)
		if err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}
		a.steps = []step{{0, f}}
		return nil
	}
	var m map[int]string
	if err := n.Decode(&m); err != nil {
		return err
	}
	for from, text := range m {
		f, err := parse(text)
		if err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}
		a.steps = append(a.steps, step{from, f})
	}
	slices.SortFunc(a.steps, func(x, y step) int { return x.from - y.from })
	return nil
}

var abilities = []string{"str", "dex", "con", "int", "wis", "cha"}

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
		i := slices.Index(abilities, s)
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

// Table holds effects by feature. A key is "Class/Feature", with
// "Species", "Feat" or "Option" (invocations, fighting styles, …) for those
// not of a class, and "*" for any class; "|2014" or "|2024" after it limits
// it to books of those rules. An entry covers all of the feature: its
// wording isn't read. One without effects says there's nothing to do.
type Table map[string][]Effect

// Parse reads and checks a table.
func Parse(data []byte) (Table, error) {
	var raw Table
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	t := Table{}
	var errs []error
	for k, list := range raw {
		if name, rules, ok := strings.Cut(k, "|"); !strings.Contains(name, "/") || ok && rules != "2014" && rules != "2024" {
			errs = append(errs, fmt.Errorf("%s: want Class/Feature, then |2014 or |2024 or neither", k))
		}
		for i, e := range list {
			if err := e.check(); err != nil {
				errs = append(errs, fmt.Errorf("%s, effect %d: %w", k, i+1, err))
			}
		}
		t[strings.ToLower(k)] = list
	}
	return t, errors.Join(errs...)
}

func (e Effect) check() error {
	kinds := 0
	for _, on := range []bool{e.Grant != nil, e.Choose != nil, e.Attack != nil, len(e.Bonus) > 0, e.ArmorClass != nil, e.Use != nil} {
		if on {
			kinds++
		}
	}
	if kinds != 1 {
		return fmt.Errorf("does %d things, want 1", kinds)
	}
	for _, w := range e.When {
		if !slices.Contains(Conditions, w) && !strings.HasPrefix(w, "feature ") {
			return fmt.Errorf("unknown condition %q", w)
		}
	}
	if c := e.Choose; c != nil && !slices.Contains(Kinds, c.What) {
		return fmt.Errorf("can't choose %q", c.What)
	}
	if a := e.Attack; a != nil && a.Use != "" && !slices.Contains(abilities, a.Use) {
		return fmt.Errorf("%q isn't an ability", a.Use)
	}
	if u := e.Use; u != nil && (u.Name == "" || u.Max.IsZero() || u.Reset == "") {
		return errors.New("a use needs name, max and reset")
	}
	return nil
}

// Find is the entry for a feature of a book of rules "2014" or "2024".
func (t Table) Find(group, name, rules string) ([]Effect, bool) {
	for _, k := range []string{group + "/" + name, "*/" + name} {
		k = strings.ToLower(k)
		if list, ok := t[k+"|"+rules]; ok {
			return list, true
		}
		if list, ok := t[k]; ok {
			return list, true
		}
		if group == "Species" || group == "Feat" || group == "Option" {
			break
		}
	}
	return nil, false
}

//go:embed official.yaml
var official []byte

// Official is the table for the published books. It holds names and
// numbers, never book text.
var Official = sync.OnceValue(func() Table {
	t, err := Parse(official)
	if err != nil {
		panic("official.yaml: " + err.Error()) // TestOfficial reads it
	}
	return t
})
