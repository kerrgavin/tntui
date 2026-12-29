package character

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/script"
)

// Scripts in play: actions the player takes, and events, what happens to
// the character. A script never changes the character itself. It works on a
// copy, and the app takes that over if all went well and the player agrees.

// The events, each a function in character.on, and what e holds.
const (
	OnDamage     = "damage"  // amount, lost (without what temporary hit points took), hp (left)
	OnZeroHP     = "zero_hp" // amount, beyond (what was left of it at 0); after damage
	OnHeal       = "heal"    // amount, hp
	OnShortRest  = "short_rest"
	OnLongRest   = "long_rest"
	OnDawn       = "dawn"
	OnSpend      = "spend"     // name (a limited use, "spell slot", "pact slot" or "hit die"), amount, level (of a slot)
	OnCast       = "cast"      // name, level (cast at), spell_level, school, concentration, slot (whether it took one)
	OnCondition  = "condition" // name, on
	OnSwitch     = "switch"    // name, on
	OnInitiative = "initiative"
	OnLevelUp    = "level_up" // level
)

// Event is something that happened to the character.
type Event struct {
	Name string
	Data map[string]any
}

// happened notes an event for TakeEvents. data is names and values.
func (s *Sheet) happened(name string, data ...any) {
	if s.quiet {
		return
	}
	e := Event{name, map[string]any{}}
	for i := 0; i+1 < len(data); i += 2 {
		e.Data[data[i].(string)] = data[i+1]
	}
	s.events = append(s.events, e)
}

// only leaves out what happens until the function it returns is called,
// then notes one event for all of it.
func (s *Sheet) only(name string) func() {
	was := s.quiet
	s.quiet = true
	return func() {
		s.quiet = was
		s.happened(name)
	}
}

// Happened notes what the Sheet's own methods don't: dawn, a condition,
// initiative, a level gained.
func (s *Sheet) Happened(name string, data ...any) { s.happened(name, data...) }

// TakeEvents returns what happened since the sheet was worked out, once.
func (s *Sheet) TakeEvents() []Event {
	out := s.events
	s.events = nil
	return out
}

// Action is something a script lets the player do.
type Action struct {
	Name string
	Note string // a few words beside it: "1d10 + 5"
	From string // the limited use it belongs to, if any
	sc   *scripted
}

// Moment is a script to run for an event or an action. It may have to be
// run several times, as each question it asks the player stops it: it then
// runs again from the start, with the answer.
type Moment struct {
	Name    string // whose it is: "Relentless Rage"
	Event   bool   // the player didn't ask for it
	sc      *scripted
	hook    string
	data    map[string]any
	action  string
	answers []string
	seed    uint64 // so each run gives the same random numbers
}

// Moments are the scripts that do something at an event.
func (s *Sheet) Moments(e Event) []*Moment {
	var out []*Moment
	for _, sc := range s.scripts {
		if !sc.failed && !sc.again && slices.Contains(sc.hooks, hookOn+e.Name) {
			out = append(out, &Moment{Name: sc.name, Event: true, sc: sc, hook: hookOn + e.Name, data: e.Data, seed: rand.Uint64()})
		}
	}
	return out
}

// Act is the i'th of Actions.
func (s *Sheet) Act(i int) *Moment {
	a := s.Actions[i]
	name := a.Name
	if a.From != "" {
		name = a.From + ": " + name
	}
	return &Moment{Name: name, sc: a.sc, hook: hookActions, action: a.Name, seed: rand.Uint64()}
}

// What a Question wants.
const (
	AskNumber  = "number"
	AskConfirm = "confirm"
	AskPick    = "pick"
)

// Question is what a script has to know from the player.
type Question struct {
	What string
	Text string
	Help string
	Max  int      // for a number; 0 for no limit
	From []string // for a pick
	Dice string   // what to roll for a number, if it's rolled
}

// Yes and No answer a confirm.
const (
	Yes = "yes"
	No  = "no"
)

// Answer gives the answer to the question Run stopped at.
func (m *Moment) Answer(q *Question, answer string) error {
	answer = strings.TrimSpace(answer)
	switch q.What {
	case AskNumber:
		n, err := strconv.Atoi(answer)
		most := q.Max
		if most == 0 {
			most = 9999
		}
		if err != nil || n < 0 || n > most {
			return fmt.Errorf("a number from 0 to %d", most)
		}
		answer = strconv.Itoa(n)
	case AskPick:
		if !slices.Contains(q.From, answer) {
			return errors.New("one of " + strings.Join(q.From, ", "))
		}
	}
	m.answers = append(m.answers, answer)
	return nil
}

// Result is what came of running a Moment.
type Result struct {
	Ask *Question // to be answered first; there's nothing else yet
	// Confirm is set when an event would spend something, so the player has
	// to agree first.
	Confirm bool
	Changes bool     // anything, even only what it remembers
	Does    []string // in words: "Relentless Endurance −1"
	play    Play
}

// Summary is Does as a line.
func (r *Result) Summary() string { return strings.Join(r.Does, ", ") }

// Apply makes the changes to the character, whose sheet has to be worked
// out again.
func (r *Result) Apply(s *Sheet) { s.C.Play = r.play }

// running is a script at work on a copy of the character.
type running struct {
	m      *Moment
	next   int // of the answers
	ask    *Question
	does   []string
	spends bool
	found  bool // the action
}

// Run runs it, changing nothing yet.
func (m *Moment) Run(s *Sheet) (*Result, error) {
	e := engines.Get().(*engine)
	defer engines.Put(e)
	e.vm.StartTurn()
	code, err := e.load(m.sc.name, m.sc.source.script)
	if err != nil {
		return nil, err
	}
	t := *s
	c := *s.C
	c.Play = c.Play.clone()
	t.C, t.quiet, t.events = &c, true, nil
	t.Uses, t.HitDice = slices.Clone(s.Uses), slices.Clone(s.HitDice)
	run := &running{m: m}
	h := &hooking{s: &t, sc: m.sc, hook: m.hook, run: run}
	args := []any{h.object(m.sc.source)}
	if m.Event {
		args = append(args, &script.Object{Name: "e", Get: func(field string) (any, error) {
			v, ok := m.data[field]
			if !ok {
				return nil, script.ErrNoField
			}
			return v, nil
		}})
	}
	_, err = code.Call(m.hook, args, script.WithRandom(rand.New(rand.NewPCG(m.seed, 0))))
	switch {
	case run.ask != nil: // even if the script caught the error
		return &Result{Ask: run.ask}, nil
	case err != nil:
		return nil, err
	case m.action != "" && !run.found:
		return nil, fmt.Errorf("%s can't be done now", m.action)
	}
	return &Result{Does: run.does, Confirm: m.Event && run.spends, Changes: !reflect.DeepEqual(c.Play, s.C.Play), play: c.Play}, nil
}

// clone copies what a script can change.
func (p Play) clone() Play {
	p.HitDice, p.Slots, p.Uses = maps.Clone(p.HitDice), maps.Clone(p.Slots), maps.Clone(p.Uses)
	p.Conditions, p.Active = slices.Clone(p.Conditions), slices.Clone(p.Active)
	p.Remembered = maps.Clone(p.Remembered)
	for k, v := range p.Remembered {
		p.Remembered[k] = maps.Clone(v)
	}
	return p
}

// What a script can keep.
const (
	maxRemembered     = 16  // values for a feature
	maxRememberedText = 200 // bytes
)

// tidyRemembered drops what scripts couldn't have put there.
func (p *Play) tidyRemembered() {
	for id, m := range p.Remembered {
		for k, v := range m {
			if !rememberable(v) || len(k) > maxRememberedText {
				delete(m, k)
			}
		}
		if len(m) == 0 || len(m) > maxRemembered {
			delete(p.Remembered, id)
		}
	}
}

func rememberable(v any) bool {
	switch v := v.(type) {
	case bool, int, int64, float64:
		return true
	case string:
		return len(v) <= maxRememberedText
	}
	return false
}

// actionScripts lists the actions the scripts offer now.
func (s *Sheet) actionScripts() {
	for _, sc := range s.scripts {
		if sc.failed || sc.again || !sc.script.Has(hookActions) {
			continue
		}
		h := &hooking{s: s, sc: sc, hook: hookActions}
		if h.call(h.object(sc.source)) == nil {
			s.Actions = append(s.Actions, h.actions...)
		}
	}
}

// playing reports whether it's a hook for play, when the sheet is known.
func (h *hooking) playing() bool { return h.hook == hookActions || strings.HasPrefix(h.hook, hookOn) }

// keptAs is where what it remembers is kept.
func (x source) keptAs() string {
	if x.nth > 1 {
		return fmt.Sprintf("%s (%d)", x.id(), x.nth)
	}
	return x.id()
}

func (s *Sheet) playField(x source, field string) (any, bool) {
	p := &s.C.Play
	switch field {
	case "state": // what c:remember kept
		return &script.Object{Name: "c.state", Get: func(name string) (any, error) {
			return p.Remembered[x.keptAs()][name], nil // nil for what isn't there
		}}, true
	case "hp":
		return s.HP(), true
	case "max_hp":
		return s.MaxHP, true
	case "temp_hp":
		return p.TempHP, true
	case "ac":
		return s.AC, true
	case "exhaustion":
		return p.Exhaustion, true
	case "concentrating": // the spell, or false
		if p.Concentrating == "" {
			return false, true
		}
		return p.Concentrating, true
	}
	return nil, false
}

// playMethods are what scripts can ask and do in play.
func (h *hooking) playMethods(x source, add func(string, script.Func)) {
	s, p := h.s, &h.s.C.Play
	pool := func(args []any) (int, error) {
		name, err := textArg(args, 0, "a limited use")
		if x.nth > 1 { // another of the same item has its own
			if i := s.pool(fmt.Sprintf("%s (%d)", name, x.nth)); i >= 0 {
				return i, err
			}
		}
		return s.pool(name), err
	}
	refresh := func() {
		for i := range s.Uses {
			s.Uses[i].Used = clamp(p.Uses[s.Uses[i].Name], 0, s.Uses[i].Max)
		}
		for i := range s.HitDice {
			s.HitDice[i].Used = clamp(p.HitDice[s.HitDice[i].Key()], 0, s.HitDice[i].Max)
		}
	}
	add("left", func(args []any) (any, error) {
		i, err := pool(args)
		if err != nil || i < 0 {
			return 0, err
		}
		return s.left(i), nil
	})
	add("slots", func(args []any) (any, error) { // left, of a level
		lv, err := numberArg(args, 0, "a slot level")
		if err != nil || lv < 1 || lv > 9 {
			return 0, err
		}
		return s.slotsLeft(lv), nil
	})
	add("is_on", func(args []any) (any, error) {
		name, err := textArg(args, 0, "a switch")
		return p.isActive(name), err
	})
	is := func(name string) func(string) bool {
		return func(c string) bool { return strings.EqualFold(RefName(c), name) }
	}
	add("has_condition", func(args []any) (any, error) {
		name, err := textArg(args, 0, "a condition")
		return slices.ContainsFunc(p.Conditions, is(name)), err
	})
	if h.hook == hookActions {
		// c:action{name = "Heal", note = "1d10 + 5", from = "Second Wind",
		// run = function() … end}
		add("action", func(args []any) (any, error) {
			f, err := readFields(args)
			if err != nil {
				return nil, err
			}
			a := Action{Name: f.text("name"), Note: f.text("note"), From: f.text("from"), sc: h.sc}
			do, ok := f.get("run").(*script.Callback)
			if err := f.done(); err != nil {
				return nil, err
			}
			if a.Name == "" || !ok {
				return nil, errors.New("needs a name, and run: a function")
			}
			if x.nth > 1 {
				a.Name = fmt.Sprintf("%s (%d)", a.Name, x.nth)
			}
			if h.run == nil {
				if a.From != "" {
					i, err := pool([]any{a.From})
					if err != nil || i < 0 {
						return nil, err // the character hasn't got it
					}
					a.From = s.Uses[i].Name
				}
				h.actions = append(h.actions, a)
				return nil, nil
			}
			if a.Name != h.run.m.action || h.run.found {
				return nil, nil
			}
			h.run.found = true
			_, err = do.Call()
			return nil, err
		})
	}

	// The rest change something, or ask.
	do := func(name string, f func(r *running, args []any) (any, error)) {
		add(name, func(args []any) (any, error) {
			if h.run == nil || h.hook == hookActions && !h.run.found {
				return nil, errors.New("only for what an action runs, or an event")
			}
			v, err := f(h.run, args)
			refresh()
			return v, err
		})
	}
	h.asks(do)
	says := func(r *running, format string, args ...any) { r.does = append(r.does, fmt.Sprintf(format, args...)) }
	// amount reads how many, 1 if it isn't given.
	amount := func(args []any, i int) (int, error) {
		if i >= len(args) {
			return 1, nil
		}
		n, err := numberArg(args, i, "how many")
		if err == nil && n < 0 {
			err = errors.New("how many can't be below 0")
		}
		return n, err
	}
	// c:spend("Ki Points", 2). Without enough, nothing happens at all.
	do("spend", func(r *running, args []any) (any, error) {
		i, err := pool(args)
		n, err2 := amount(args, 1)
		if err := first(err, err2); err != nil {
			return nil, err
		}
		if i < 0 {
			return nil, fmt.Errorf("there's no %v", args[0])
		}
		if s.left(i) < n {
			return nil, errors.New("not enough left: " + s.Uses[i].Name)
		}
		if n > 0 {
			s.UseFeature(i, n)
			r.spends = true
			says(r, "%s −%d", s.Uses[i].Name, n)
		}
		return nil, nil
	})
	do("regain", func(r *running, args []any) (any, error) {
		i, err := pool(args)
		n, err2 := amount(args, 1)
		if err := first(err, err2); err != nil {
			return nil, err
		}
		if i < 0 {
			return nil, fmt.Errorf("there's no %v", args[0])
		}
		if n = min(n, s.Uses[i].Used); n > 0 {
			s.UseFeature(i, -n)
			says(r, "%s +%d", s.Uses[i].Name, n)
		}
		return n, nil
	})
	do("spend_slot", func(r *running, args []any) (any, error) {
		lv, err := numberArg(args, 0, "the slot's level")
		if err != nil {
			return nil, err
		}
		if lv < 1 || lv > 9 || s.slotsLeft(lv) < 1 {
			return nil, fmt.Errorf("no level %d slot left", lv)
		}
		s.useAnySlot(lv)
		r.spends = true
		says(r, "level %d slot −1", lv)
		return nil, nil
	})
	do("regain_slot", func(r *running, args []any) (any, error) {
		lv, err := numberArg(args, 0, "the slot's level")
		if err != nil {
			return nil, err
		}
		if lv >= 1 && lv <= 9 && p.Slots[lv] > 0 {
			s.UseSlot(lv, -1)
			says(r, "level %d slot +1", lv)
			return true, nil
		}
		return false, nil
	})
	do("spend_hit_die", func(r *running, args []any) (any, error) {
		if s.HitDiceLeft() == 0 {
			return nil, errors.New("no hit dice left")
		}
		if err := s.Pay(Spend{From: effect.HitDie}, ""); err != nil {
			return nil, err
		}
		r.spends = true
		says(r, "hit die −1")
		return nil, nil
	})
	hp := func(name string, f func(n int)) {
		do(name, func(r *running, args []any) (any, error) {
			n, err := numberArg(args, 0, "hit points")
			if err == nil && n < 0 {
				err = errors.New("hit points can't be below 0")
			}
			if err != nil {
				return nil, err
			}
			was, temp := s.HP(), p.TempHP
			f(n)
			if now := s.HP(); now != was {
				r.spends = r.spends || now < was
				says(r, "hit points %d → %d", was, now)
			}
			if p.TempHP != temp {
				says(r, "temporary hit points %d", p.TempHP)
			}
			return nil, nil
		})
	}
	hp("heal", s.Heal)
	hp("hurt", s.Hurt)
	hp("set_hp", func(n int) {
		if n > s.HP() {
			s.Heal(n - s.HP())
		} else {
			p.Damage = s.MaxHP - n
		}
	})
	hp("give_temp_hp", func(n int) { p.TempHP = max(p.TempHP, n) }) // they don't add up
	turn := func(name string, on bool) {
		do(name, func(r *running, args []any) (any, error) {
			what, err := textArg(args, 0, "a switch")
			if err != nil {
				return nil, err
			}
			if !slices.ContainsFunc(s.Switches, func(w Switch) bool { return strings.EqualFold(w.Name, what) }) {
				return nil, fmt.Errorf("there's no switch %s", what)
			}
			if p.isActive(what) != on {
				if on {
					p.Active = append(p.Active, what)
				} else {
					p.Active = slices.DeleteFunc(p.Active, func(a string) bool { return strings.EqualFold(a, what) })
				}
				says(r, "%s %s", what, map[bool]string{true: "on", false: "off"}[on])
			}
			return nil, nil
		})
	}
	turn("turn_on", true)
	turn("turn_off", false)
	do("add_condition", func(r *running, args []any) (any, error) {
		name, err := textArg(args, 0, "a condition")
		if err == nil && !slices.ContainsFunc(p.Conditions, is(name)) {
			p.Conditions = append(p.Conditions, name)
			says(r, "%s", strings.ToLower(name))
		}
		return nil, err
	})
	do("remove_condition", func(r *running, args []any) (any, error) {
		name, err := textArg(args, 0, "a condition")
		if err == nil && slices.ContainsFunc(p.Conditions, is(name)) {
			p.Conditions = slices.DeleteFunc(p.Conditions, is(name))
			says(r, "no longer %s", strings.ToLower(name))
		}
		return nil, err
	})
	do("set_exhaustion", func(r *running, args []any) (any, error) {
		n, err := numberArg(args, 0, "the level of exhaustion")
		if n = clamp(n, 0, 6); err == nil && n != p.Exhaustion {
			p.Exhaustion = n
			says(r, "exhaustion %d", n)
		}
		return nil, err
	})
	// c:remember("uses", 2) keeps something for c.state.uses, in the
	// character's file; nil forgets it. The player isn't told.
	do("remember", func(r *running, args []any) (any, error) {
		name, err := textArg(args, 0, "a name for it")
		if err != nil {
			return nil, err
		}
		var v any
		if len(args) > 1 {
			v = args[1]
		}
		id := x.keptAs()
		if v == nil {
			delete(p.Remembered[id], name)
			if len(p.Remembered[id]) == 0 {
				delete(p.Remembered, id)
			}
			return nil, nil
		}
		if !rememberable(v) || len(name) > maxRememberedText {
			return nil, fmt.Errorf("can keep numbers, true, false and text up to %d long", maxRememberedText)
		}
		if p.Remembered == nil {
			p.Remembered = map[string]map[string]any{}
		}
		if p.Remembered[id] == nil {
			p.Remembered[id] = map[string]any{}
		}
		if p.Remembered[id][name] = v; len(p.Remembered[id]) > maxRemembered {
			return nil, fmt.Errorf("can keep %d things", maxRemembered)
		}
		return nil, nil
	})
	do("tell", func(r *running, args []any) (any, error) {
		s, err := textArg(args, 0, "what to say")
		if err == nil {
			says(r, "%s", strings.ReplaceAll(s, "\n", " "))
		}
		return nil, err
	})
}

var errAsked = errors.New("the player has to answer first")

// asks adds what asks the player.
func (h *hooking) asks(do func(string, func(*running, []any) (any, error))) {
	question := func(r *running, q Question) (string, error) {
		if r.next < len(r.m.answers) {
			r.next++
			return r.m.answers[r.next-1], nil
		}
		if r.next >= 10 {
			return "", errors.New("too many questions")
		}
		if r.ask == nil {
			r.ask = &q
		}
		return "", errAsked
	}
	num := func(r *running, q Question) (any, error) {
		a, err := question(r, q)
		if err != nil {
			return nil, err
		}
		return strconv.Atoi(a)
	}
	// c:roll("2d6 + 3") is the total, rolled here or at the table: that's
	// up to the player.
	do("roll", func(r *running, args []any) (any, error) {
		words, err := textArg(args, 0, "the dice")
		if err != nil {
			return nil, err
		}
		d, err := readDice(words)
		if err != nil || d == "" {
			return nil, first(err, errors.New("no dice"))
		}
		text := "Roll " + string(d)
		if len(args) > 1 {
			why, err := textArg(args, 1, "what it's for")
			if err != nil {
				return nil, err
			}
			text = why + ": roll " + string(d)
		}
		return num(r, Question{What: AskNumber, Text: text, Help: "the total", Dice: strings.ReplaceAll(string(d), " ", "")})
	})
	// c:save("con", 15) is whether the character made the saving throw.
	do("save", func(r *running, args []any) (any, error) {
		ability, err := textArg(args, 0, "an ability: con")
		dc, err2 := numberArg(args, 1, "the DC")
		if err := first(err, err2); err != nil {
			return nil, err
		}
		q, fails, err := h.s.saveQuestion(ability, dc)
		if err != nil {
			return nil, err
		}
		if len(args) > 2 {
			why, err := textArg(args, 2, "what it's for")
			if err != nil {
				return nil, err
			}
			q.Text = why + ": " + q.Text
		}
		if fails != "" {
			r.does = append(r.does, fmt.Sprintf("%s: fails (%s)", q.Text, fails))
			return false, nil
		}
		total, err := num(r, q)
		if err != nil {
			return nil, err
		}
		return total.(int) >= dc, nil
	})
	do("ask_number", func(r *running, args []any) (any, error) {
		text, err := textArg(args, 0, "the question")
		most := 0
		if len(args) > 1 && err == nil {
			if most, err = numberArg(args, 1, "the most it can be"); err == nil && most < 1 {
				err = errors.New("the most it can be has to be above 0")
			}
		}
		if err != nil {
			return nil, err
		}
		q := Question{What: AskNumber, Text: text, Max: most}
		if most > 0 {
			q.Help = "up to " + strconv.Itoa(most)
		}
		return num(r, q)
	})
	do("confirm", func(r *running, args []any) (any, error) {
		text, err := textArg(args, 0, "the question")
		if err != nil {
			return nil, err
		}
		a, err := question(r, Question{What: AskConfirm, Text: text})
		return a == Yes, err
	})
	do("pick", func(r *running, args []any) (any, error) {
		text, err := textArg(args, 0, "the question")
		from, err2 := textsArg(args, 1, "what to pick from")
		if err := first(err, err2); err != nil {
			return nil, err
		}
		if len(from) == 0 {
			return nil, errors.New("nothing to pick from")
		}
		return question(r, Question{What: AskPick, Text: text, From: from})
	})
}

// Cast casts a spell: slot is the level of the one it takes, or 0 for
// none.
func (s *Sheet) Cast(name string, level, slot int, school string, concentration bool) error {
	if slot > 0 {
		if slot < level || slot > 9 || s.slotsLeft(slot) < 1 {
			return fmt.Errorf("no level %d slot left for it", slot)
		}
		s.useAnySlot(slot)
	}
	if concentration {
		s.C.Play.Concentrating = name
	}
	s.happened(OnCast, "name", name, "level", max(slot, level), "spell_level", level, "school", school,
		"concentration", concentration, "slot", slot > 0)
	return nil
}
