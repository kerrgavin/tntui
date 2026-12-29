package character

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"tntui/internal/effect"
	"tntui/internal/model"
	"tntui/internal/script"
)

// The hooks a script can define for a character. Each gets c, the
// character, to read and to ask things of. In order:
const (
	// hookChoices says what the player picks. Only the levels are known.
	hookChoices = "character.choices"
	// hookScores raises ability scores, before the numbers made from them.
	hookScores = "character.scores"
	// hookSheet does the rest of what's on the sheet.
	hookSheet = "character.sheet"
	// hookAttack changes one attack, a. It's called for each.
	hookAttack = "character.attack"
	// hookSpell changes what a spell rolls, s. It's called when it's cast.
	hookSpell = "character.spell"
	// hookActions lists what the player can do, for the tracker, with a
	// function for each: see happen.go.
	hookActions = "character.actions"
	// hookOn is followed by one of Events. Those get e too: what happened.
	hookOn = "character.on."
)

// engine runs scripts for one Compute at a time, and keeps them compiled for
// the next: the sheet is worked out again after every change.
type engine struct {
	vm     *script.VM
	loaded map[[2]string]loadedScript // by name and source
}

type loadedScript struct {
	*script.Script
	err error
}

var engines = sync.Pool{New: func() any { return &engine{vm: script.New(), loaded: map[[2]string]loadedScript{}} }}

func (e *engine) load(name, source string) (*script.Script, error) {
	key := [2]string{name, source}
	l, ok := e.loaded[key]
	if !ok {
		if len(e.loaded) > 2000 { // many versions of one being written
			clear(e.loaded)
		}
		l.Script, l.err = e.vm.Load(name, source)
		if l.err == nil {
			l.err = l.CheckHooks()
		}
		e.loaded[key] = l
	}
	return l.Script, l.err
}

// scripted is an entry of the character's with a script.
type scripted struct {
	source
	script *script.Script
	hooks  []string
	picked map[string]bool // the options chosen in it
	offers []source        // all the options it has
	again  bool            // the same feature came before, at a lower level
	failed bool
}

// takeScript adds an entry's script: it offers its choices now, and the
// rest when that can be worked out. A feature listed again at a higher
// level, one in seen, adds only what it gives or lets the player choose: the
// rest grows with the level by itself.
func (s *Sheet) takeScript(x source, seen map[string]bool, classes []loadedClass) {
	if s.trial != nil && s.trial.is(x) {
		x.script, s.trial.had = s.trial.Script, true
	}
	if x.script == "" {
		return
	}
	x.at = 2 * s.taken // what's picked comes between
	s.taken++
	sc := &scripted{source: x, picked: map[string]bool{}, again: seen[x.id()]}
	seen[x.id()] = true
	var err error
	if sc.script, err = s.engine.load(x.name, x.script); err != nil {
		s.scriptFailed(sc, err)
		return
	}
	sc.hooks = sc.script.Hooks()
	s.scripts = append(s.scripts, sc)
	if !sc.script.Has(hookChoices) {
		return
	}
	was := *s
	h := &hooking{s: s, sc: sc, hook: hookChoices, classes: classes}
	if h.call(h.object(x)) != nil { // it did all or nothing
		s.Choices, s.MoreSkills, s.MoreExpertise, s.moreFeats = was.Choices, was.MoreSkills, was.MoreExpertise, was.moreFeats
		s.effects, s.masteries, s.replaced = was.effects, was.masteries, was.replaced
	}
}

func (s *Sheet) scriptFailed(sc *scripted, err error) {
	sc.failed = true
	if s.tryErr == nil {
		s.tryErr = err
	}
	s.Notes = append(s.Notes, "a script failed, so what it does isn't counted: "+err.Error())
}

// runScripts calls a hook of every script that has it, and adds what they
// ask for.
func (s *Sheet) runScripts(name string) {
	seen := map[string]bool{}
	for _, sc := range s.scripts {
		key := func(x source) string { return strconv.Itoa(sc.item) + "/" + x.id() }
		sc.again = sc.again || seen[key(sc.source)]
		if sc.again {
			seen[key(sc.source)] = true
		}
		h := &hooking{s: s, sc: sc, hook: name}
		if !sc.failed && sc.script.Has(name) && h.call(h.object(sc.source)) == nil {
			if sc.nth > 1 {
				list := make([]effect.Effect, len(h.asked))
				for i, e := range h.asked {
					list[i] = e.Effect
				}
				for i, e := range numbered(list, sc.nth) {
					h.asked[i].Effect = e
				}
			}
			for _, e := range h.asked {
				if !seen[key(e.source)] || e.Grant != nil {
					s.effects = append(s.effects, e)
				}
			}
		}
		seen[key(sc.source)] = true
		for _, x := range h.parts {
			seen[key(x)] = true
		}
		// A later feature that improves an option does so only if it's picked.
		for _, x := range sc.offers {
			if !sc.picked[x.name] {
				seen[key(x)] = true
			}
		}
	}
	slices.SortStableFunc(s.effects, func(a, b active) int { return a.at - b.at })
}

// attackScripts asks the scripts about one attack.
func (s *Sheet) attackScripts(g gear) []active {
	var out []active
	for _, sc := range s.scripts {
		if sc.failed || sc.again || !sc.script.Has(hookAttack) {
			continue
		}
		h := &hooking{s: s, sc: sc, hook: hookAttack}
		name := g.Label()
		if g.unarmed {
			name = "Unarmed strike"
		}
		a := &script.Object{Name: "a",
			Get: func(field string) (any, error) {
				switch field {
				case "name":
					return name, nil
				case "unarmed":
					return g.unarmed, nil
				}
				return nil, script.ErrNoField
			},
			Methods: map[string]script.Func{
				// a:is("simple melee"): the words c:attack's weapons take.
				"is": func(args []any) (any, error) {
					words, err := textArg(args, 0, "the words that fit it")
					return s.fits(active{effect.Effect{Attack: &effect.Attack{Weapons: []string{words}}}, sc.source}, g), err
				},
				"add": func(args []any) (any, error) {
					f, err := readFields(args)
					if err != nil {
						return nil, err
					}
					at := attackOf(f)
					return nil, h.ask(sc.source, effect.Effect{Attack: &at}, f.done())
				},
			}}
		if h.call(h.object(sc.source), a) == nil {
			out = append(out, h.asked...)
		}
	}
	return out
}

// hooking is one call of a hook, and what the script asked for in it.
type hooking struct {
	s       *Sheet
	sc      *scripted
	hook    string
	classes []loadedClass
	asked   []active
	parts   []source
	actions []Action
	run     *running // when it can change the character
}

// call runs it. What it asked for counts only if there was no error.
func (h *hooking) call(args ...any) error {
	_, err := h.sc.script.Call(h.hook, args)
	if err != nil {
		h.s.scriptFailed(h.sc, err)
	}
	return err
}

func (h *hooking) ask(x source, e effect.Effect, err error) error {
	if err != nil {
		return err
	}
	for _, p := range e.Check() {
		return errors.New(strings.TrimPrefix(p.Path+": ", ": ") + p.Msg)
	}
	h.asked = append(h.asked, active{e, x})
	return nil
}

// object is c, or a part of the entry with a name of its own.
func (h *hooking) object(x source) *script.Object {
	s := h.s
	env := s.env(x)
	o := &script.Object{Name: "c", Get: func(field string) (any, error) {
		switch field {
		case "level": // of the class, for a class's feature
			return x.level, nil
		case "character_level":
			return s.Level, nil
		case "pb":
			return s.PB, nil
		case "rules":
			if s.Edition == model.EditionOne {
				return "2024", nil
			}
			return "2014", nil
		}
		if h.playing() {
			if v, ok := s.playField(x, field); ok {
				return v, nil
			}
		}
		ability := slices.Index(Abilities[:], field)
		if ability < 0 && !slices.Contains([]string{"scores", "armor", "shield", "weapons"}, field) {
			return nil, script.ErrNoField
		}
		if h.hook == hookChoices || h.hook == hookScores {
			return nil, errors.New("not known yet in " + h.hook)
		}
		switch field {
		case "scores":
			m := map[string]any{}
			for i, k := range Abilities {
				m[k] = s.Scores[i]
			}
			return m, nil
		case "armor": // "light", "medium", "heavy", or false
			if s.worn.armor == "" {
				return false, nil
			}
			return s.worn.armor, nil
		case "shield":
			return s.worn.shield, nil
		case "weapons": // how many are in use
			return s.worn.weapons, nil
		}
		return s.Mods[ability], nil
	}}
	o.Methods = map[string]script.Func{
		// c:part("Darkvision"): the same, under the name of a trait or
		// option of the entry.
		"part": func(args []any) (any, error) {
			name, err := textArg(args, 0, "its name")
			if err != nil {
				return nil, err
			}
			p := x
			p.name = name
			h.parts = append(h.parts, p)
			return h.object(p), nil
		},
		// c:chose("Protector"): whether that option was picked.
		"chose": func(args []any) (any, error) {
			name, err := textArg(args, 0, "an option")
			return h.sc.picked[name], err
		},
		"has": func(args []any) (any, error) {
			name, err := textArg(args, 0, "a feature")
			return s.has(name), err
		},
		// A column of the class's table, as a number, or as dice (nil where
		// there are none).
		"column": func(args []any) (any, error) {
			name, err := textArg(args, 0, "a column of the class table")
			return env.Column(name), err
		},
		"column_dice": func(args []any) (any, error) {
			name, err := textArg(args, 0, "a column of the class table")
			if d := effect.Roll("table " + name).At(env); d != "" {
				return d, err
			}
			return nil, err
		},
		// c:by_level{[1] = 2, [5] = 3}: the last that c.level has reached.
		"by_level": func(args []any) (any, error) { return byLevel(args, x.level) },
	}
	add := func(name string, f script.Func) { o.Methods[name] = f }
	if h.hook == hookChoices {
		add("choose", func(args []any) (any, error) { return nil, h.choose(x, args) })
		// c:replace("Divine Strike"): the script of that feature of the
		// class, or of each in a list, does nothing.
		add("replace", func(args []any) (any, error) {
			names, err := textsArg(args, 0, "the features")
			for _, n := range names {
				s.replaced = append(s.replaced, strings.ToLower(source{group: x.group, name: n}.id()))
			}
			return nil, err
		})
		return o
	}
	if h.playing() {
		h.playMethods(x, add)
		return o
	}
	// c:switch("Rage") offers a switch for the tracker, and is whether it's
	// on.
	add("switch", func(args []any) (any, error) {
		name, err := textArg(args, 0, "its name")
		if err != nil {
			return nil, err
		}
		h.asked = append(h.asked, active{effect.Effect{When: []string{effect.WhenActive(name)}}, x})
		return s.C.Play.isActive(name), nil
	})
	if h.hook == hookScores {
		h.scoreMethods(x, add)
	}
	if h.hook == hookSheet {
		h.sheetMethods(x, add)
	}
	return o
}

func (h *hooking) choose(x source, args []any) error {
	f, err := readFields(args)
	if err != nil {
		return err
	}
	c := &effect.Choose{What: f.text("what"), Count: f.amount("count"), From: f.texts("from"), Add: f.number("add"),
		Max: f.number("max"), Change: f.text("change")}
	if err := f.done(); err != nil {
		return err
	}
	e := effect.Effect{Choose: c}
	for _, p := range e.Check() {
		return errors.New(strings.TrimPrefix(p.Path+": ", ": ") + p.Msg)
	}
	if c.What == effect.Option {
		for _, name := range c.From {
			p := x
			p.name = name
			h.sc.offers = append(h.sc.offers, p)
		}
	}
	x.at++ // what's picked comes after what the entry gives outright
	h.s.offer(x, c, h.sc.picked, h.classes)
	return nil
}

func (h *hooking) scoreMethods(x source, add func(string, script.Func)) {
	// c:raise("str", 2) or c:raise({"str", "con"}, 1, 22), up to 20 if it
	// doesn't say.
	add("raise", func(args []any) (any, error) {
		of, err := textsArg(args, 0, "the abilities")
		n, err2 := numberArg(args, 1, "how much")
		top := 0
		if len(args) > 2 {
			var err3 error
			top, err3 = numberArg(args, 2, "the highest it can be")
			err2 = first(err2, err3)
		}
		return nil, h.ask(x, effect.Effect{Ability: &effect.Ability{Of: of, Add: n, Max: top}}, first(err, err2))
	})
	add("set_score", func(args []any) (any, error) {
		of, err := textsArg(args, 0, "the abilities")
		n, err2 := numberArg(args, 1, "the score")
		return nil, h.ask(x, effect.Effect{Ability: &effect.Ability{Of: of, Set: n}}, first(err, err2))
	})
}

func (h *hooking) sheetMethods(x source, add func(string, script.Func)) {
	// with adds a method that takes a table of named fields.
	with := func(name string, read func(f *fields) effect.Effect) {
		add(name, func(args []any) (any, error) {
			f, err := readFields(args)
			if err != nil {
				return nil, err
			}
			e := read(f)
			return nil, h.ask(x, e, f.done())
		})
	}
	with("grant", func(f *fields) effect.Effect {
		return effect.Effect{Grant: &effect.Grant{Armor: f.texts("armor"), Weapons: f.texts("weapons"), Tools: f.texts("tools"),
			Languages: f.texts("languages"), Skills: f.texts("skills"), Expertise: f.texts("expertise"), Saves: f.texts("saves"),
			Resist: f.texts("resist"), Senses: f.texts("senses"), Speeds: f.texts("speeds"), Spells: f.texts("spells")}}
	})
	with("attack", func(f *fields) effect.Effect {
		a := attackOf(f)
		a.Weapons, a.Pick = f.texts("weapons"), f.yes("pick")
		return effect.Effect{Attack: &a}
	})
	with("use", func(f *fields) effect.Effect {
		u := &effect.Use{Name: f.text("name"), Max: f.amount("max"), Reset: f.text("reset")}
		if n, ok := f.t.Fields["back"].(int64); ok {
			u.Back = effect.Roll(strconv.FormatInt(n, 10))
			f.used = append(f.used, "back")
		} else {
			u.Back = f.roll("back")
		}
		return effect.Effect{Use: u}
	})
	with("spend", func(f *fields) effect.Effect {
		return effect.Effect{Spend: &effect.Spend{Name: f.text("name"), From: f.text("from"), Cost: f.amount("cost")}}
	})
	with("regain", func(f *fields) effect.Effect {
		r := &effect.Regain{Name: f.text("name"), What: f.text("what"), Upto: f.yes("upto"), Level: f.amount("level"),
			New: f.yes("new"), For: f.text("from"), Cost: f.amount("cost"), Costs: f.numbers("costs"), When: f.text("on")}
		if f.t.Fields["amount"] == string(effect.SlotLevel) {
			r.Amount = effect.SlotLevel
			f.used = append(f.used, "amount")
		} else {
			r.Amount = f.amount("amount")
		}
		return effect.Effect{Regain: r}
	})
	add("bonus", func(args []any) (any, error) {
		to, err := textsArg(args, 0, "what it adds to")
		n, err2 := numberArg(args, 1, "how much")
		return nil, h.ask(x, effect.Effect{Bonus: &effect.Bonus{To: to, Add: effect.Number(n)}}, first(err, err2))
	})
	add("armor_class", func(args []any) (any, error) {
		n, err := numberArg(args, 0, "the armor class")
		return nil, h.ask(x, effect.Effect{ArmorClass: effect.Number(n)}, err)
	})
	add("dice", func(args []any) (any, error) {
		name, err := textArg(args, 0, "its name")
		if err == nil && (len(args) < 2 || args[1] == nil) {
			return nil, nil // none at this level
		}
		words, err2 := textArg(args, 1, "the dice")
		roll, err3 := readDice(words)
		return nil, h.ask(x, effect.Effect{Dice: &effect.Dice{Name: name, Roll: roll}}, first(err, err2, err3))
	})
	for _, name := range []string{"advantage", "disadvantage"} {
		// c:advantage("saves", "against being charmed")
		add(name, func(args []any) (any, error) {
			on, err := textsArg(args, 0, "the rolls")
			only := ""
			if len(args) > 1 {
				var err2 error
				only, err2 = textArg(args, 1, "what limits it")
				err = first(err, err2)
			}
			return nil, h.ask(x, effect.Effect{Advantage: &effect.Advantage{On: on, Only: only, Disadvantage: name == "disadvantage"}}, err)
		})
	}
	add("note", func(args []any) (any, error) {
		note, err := textArg(args, 0, "the note")
		return nil, h.ask(x, effect.Effect{Note: note}, err)
	})
}

func attackOf(f *fields) effect.Attack {
	return effect.Attack{Use: f.text("use"), Proficient: f.yes("proficient"), Hit: f.amount("hit"), Damage: f.amount("damage"),
		With: f.text("with"), Dice: f.roll("dice")}
}

// byLevel picks from a table by level; nil below the first.
func byLevel(args []any, level int) (any, error) {
	if len(args) != 1 {
		return nil, errors.New("takes a table: {[1] = 2, [5] = 3}")
	}
	t, ok := args[0].(script.Table)
	if !ok || len(t.Fields) > 0 {
		return nil, errors.New("takes a table of levels: {[1] = 2, [5] = 3}")
	}
	var out any
	best := math.MinInt
	see := func(from int, v any) {
		if from <= level && from > best {
			best, out = from, v
		}
	}
	for i, v := range t.List {
		see(i+1, v)
	}
	for from, v := range t.Numbers {
		see(int(from), v)
	}
	return out, nil
}

// fields reads the named fields of a table a script passes. The first thing
// wrong with them is what done returns.
type fields struct {
	t    script.Table
	used []string
	err  error
}

func readFields(args []any) (*fields, error) {
	if len(args) == 1 {
		if t, ok := args[0].(script.Table); ok && len(t.List)+len(t.Numbers) == 0 {
			return &fields{t: t}, nil
		}
	}
	return nil, errors.New("takes one table of named fields: {name = …}")
}

func (f *fields) get(name string) any {
	f.used = append(f.used, name)
	return f.t.Fields[name]
}

func (f *fields) wrong(name, want string) {
	if f.err == nil {
		f.err = fmt.Errorf("%s must be %s", name, want)
	}
}

func (f *fields) text(name string) string {
	v := f.get(name)
	s, ok := v.(string)
	if v != nil && !ok {
		f.wrong(name, "text")
	}
	return s
}

func (f *fields) texts(name string) []string {
	v := f.get(name)
	if v == nil {
		return nil
	}
	out, ok := textList(v)
	if !ok {
		f.wrong(name, "a list of names")
	}
	return out
}

func (f *fields) yes(name string) bool {
	v := f.get(name)
	b, ok := v.(bool)
	if v != nil && !ok {
		f.wrong(name, "true or false")
	}
	return b
}

func (f *fields) number(name string) int {
	v := f.get(name)
	n, ok := whole(v)
	if v != nil && !ok {
		f.wrong(name, "a whole number")
	}
	return n
}

func (f *fields) numbers(name string) []int {
	v := f.get(name)
	if v == nil {
		return nil
	}
	t, ok := v.(script.Table)
	var out []int
	for _, x := range t.List {
		n, is := whole(x)
		ok = ok && is
		out = append(out, n)
	}
	if !ok || len(t.Fields)+len(t.Numbers) > 0 {
		f.wrong(name, "a list of whole numbers")
	}
	return out
}

// amount is a number, already worked out; "" if it isn't given.
func (f *fields) amount(name string) effect.Amount {
	if f.t.Fields[name] == nil {
		f.used = append(f.used, name)
		return ""
	}
	return effect.Number(f.number(name))
}

func (f *fields) roll(name string) effect.Roll {
	r, err := readDice(f.text(name))
	if err != nil && f.err == nil {
		f.err = fmt.Errorf("%s: %w", name, err)
	}
	return r
}

var plainDice = regexp.MustCompile(`^(\d+d\d+)(?:\s*([+-])\s*(-?\d+))?$`)

// readDice reads "2d6" or "1d8 + 3", with the numbers worked out: the words an
// effect's dice can have are for scripts to do.
func readDice(s string) (effect.Roll, error) {
	m := plainDice.FindStringSubmatch(s)
	switch {
	case s == "":
		return "", nil
	case m == nil:
		return "", fmt.Errorf("can't read the dice %q: want 2d6 or 1d8 + 3", s)
	case m[2] == "":
		return effect.Roll(m[1]), nil
	}
	return effect.Roll(m[1] + " " + m[2] + " " + m[3]), nil
}

func (f *fields) done() error {
	if f.err != nil {
		return f.err
	}
	for name := range f.t.Fields {
		if !slices.Contains(f.used, name) {
			slices.Sort(f.used)
			return fmt.Errorf("doesn't know %q: it takes %s", name, strings.Join(f.used, ", "))
		}
	}
	return nil
}

// whole is a number of a size the sheet can have.
func whole(v any) (int, bool) {
	n, ok := v.(int64)
	return int(n), ok && n > -1_000_000 && n < 1_000_000
}

func textList(v any) ([]string, bool) {
	if s, ok := v.(string); ok {
		return []string{s}, true
	}
	t, ok := v.(script.Table)
	if !ok || len(t.Fields)+len(t.Numbers) > 0 {
		return nil, false
	}
	var out []string
	for _, x := range t.List {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// textArg, textsArg and numberArg read an argument by its place.
func textArg(args []any, i int, what string) (string, error) {
	if i < len(args) {
		if s, ok := args[i].(string); ok {
			return s, nil
		}
	}
	return "", fmt.Errorf("argument %d must be %s, as text", i+1, what)
}

func textsArg(args []any, i int, what string) ([]string, error) {
	if i < len(args) {
		if v, ok := textList(args[i]); ok {
			return v, nil
		}
	}
	return nil, fmt.Errorf("argument %d must be %s: a name or a list of them", i+1, what)
}

func numberArg(args []any, i int, what string) (int, error) {
	if i < len(args) {
		if n, ok := whole(args[i]); ok {
			return n, nil
		}
	}
	return 0, fmt.Errorf("argument %d must be %s, a whole number", i+1, what)
}

// first is the first of the errors.
func first(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
