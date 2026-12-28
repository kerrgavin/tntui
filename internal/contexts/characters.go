package contexts

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/effect"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Characters is the player character screen: the characters, what the
// chosen one has left (hit points, slots, uses), and its sheet. The
// builder (characterbuilder.go) takes the panes over while it's open.
//
// Every change is saved at once, so there's nothing to lose or confirm.
type Characters struct {
	env   *Env
	store *character.Store
	list  tui.Menu
	play  tui.Menu
	rows  []playRow

	entry *character.Entry // chosen
	sheet *character.Sheet
	pager tui.Pager
	doc   render.Doc
	docW  int

	prompt *linePrompt
	picker *togglePicker
	build  *builder
	rollBox

	queue  []*character.Moment // scripts to run: see characterscripts.go
	agreed bool                // to what the first of them spends
	told   []string            // to show
	// hurt is the damage taken while concentrating, each to be saved
	// against, and changed that something may have ended it.
	hurt    []int
	changed bool
}

// CharacterKeys are the characters context's own bindings.
var CharacterKeys = struct{ In, Out, New, Edit, Level, Damage, Heal, Temp, Use, Back, Short, Long, Dawn, Conditions, Cast, Initiative, Roll, Counter key.Binding }{
	In:         key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "list → tracker; on the sheet, follow the link chosen with ]")),
	Out:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back one pane")),
	New:        key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new character (:new character)")),
	Edit:       key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "open the builder on it (:edit) · :copy · :delete")),
	Level:      key.NewBinding(key.WithKeys("U"), key.WithHelp("U", "level up, then choose what the level brings")),
	Damage:     key.NewBinding(key.WithKeys("-"), key.WithHelp("- / +", "take damage / heal")),
	Heal:       key.NewBinding(key.WithKeys("+", "=")),
	Temp:       key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "temporary hit points")),
	Use:        key.NewBinding(key.WithKeys("space", "enter", "right", "l"), key.WithHelp("space, backspace", "in the tracker: use one / give one back")),
	Back:       key.NewBinding(key.WithKeys("backspace", "left", "h")),
	Short:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s / S", "short rest / long rest")),
	Long:       key.NewBinding(key.WithKeys("S")),
	Dawn:       key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "dawn: magic items get charges back (asked after a long rest)")),
	Conditions: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "conditions")),
	Cast:       key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "cast a spell: takes a slot, and concentration, then rolls it")),
	Initiative: key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "roll initiative")),
	Roll:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "roll: attacks, damage, saves, checks (:roll 2d6+3 anywhere)")),
	Counter:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a / x", "in the tracker: add a counter of your own / remove it")),
}

// NewCharacters returns the characters context. Files are first read when
// it's shown.
func NewCharacters(env *Env) *Characters {
	c := &Characters{env: env, store: &character.Store{Dir: env.CharacterDir}}
	c.list.Columns = []tui.Column{{Title: "Name", Min: 10}, {Title: "What", Min: 8, Hide: 26}, {Title: "Rules", Width: 5, Hide: 44}}
	c.play.Columns = []tui.Column{{Title: "", Min: 12}, {Title: "", Width: 12, Right: true}}
	return c
}

func (c *Characters) Name() string      { return "characters" }
func (c *Characters) Aliases() []string { return []string{"char", "pc"} }

func (c *Characters) Keys() []key.Binding {
	if c.build != nil {
		return builderKeys()
	}
	k := CharacterKeys
	return []key.Binding{k.In, k.Out, k.New, k.Edit, k.Level, k.Damage, k.Temp, k.Use, k.Short, k.Dawn, k.Conditions, k.Cast, k.Initiative, k.Roll, k.Counter,
		tui.ListKeys.Up, tui.ListKeys.Down, tui.LinkKeys.Next, tui.LinkKeys.Follow}
}

func (c *Characters) Layout() tui.Node {
	c.sync()
	if c.build != nil {
		return c.build.layout()
	}
	title := "Character sheet"
	if c.entry != nil {
		title = c.entry.Title()
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1, Min: 5}, Node: tui.Pane{ID: "list", Title: "Characters"}},
			tui.Item{Size: tui.Size{Weight: 2, Min: 8}, Node: tui.Pane{ID: "play", Title: "Tracker"}},
		)},
		tui.Item{Size: tui.Size{Weight: 4}, Node: tui.Pane{ID: "detail", Title: title}},
	)
}

// sync reads files changed on disk and keeps a character chosen.
func (c *Characters) sync() {
	if c.store.Sync() || c.entry == nil {
		c.choose(c.entry)
	}
}

// choose shows e, or if it's gone the character in its place.
func (c *Characters) choose(e *character.Entry) {
	i := slices.Index(c.store.Entries, e)
	if i < 0 {
		c.build = nil
		if i = max(min(c.list.Cursor, len(c.store.Entries)-1), 0); i < len(c.store.Entries) {
			e = c.store.Entries[i]
		} else {
			e = nil
		}
	}
	if e != c.entry {
		c.pager.Top()
		c.play.Cursor = 0
		c.queue, c.agreed, c.hurt, c.changed = nil, false, nil, false
	}
	c.entry, c.list.Cursor = e, i
	c.recompute()
}

// recompute works the sheet out again.
func (c *Characters) recompute() {
	c.sheet, c.docW = nil, 0
	if c.entry != nil && c.entry.C != nil {
		c.sheet = c.entry.C.Compute(c.env.Catalog)
	} else {
		c.build = nil
	}
	c.playRows()
	if c.build != nil {
		c.build.changed()
	}
}

// save writes the chosen character and shows the result of the change. What
// it did to the character is passed on to its scripts.
func (c *Characters) save() tea.Cmd {
	var events []character.Event
	if c.sheet != nil {
		events = c.sheet.TakeEvents()
	}
	err := c.store.Save(c.entry, c.env.Catalog)
	c.choose(c.entry)
	c.notice(events)
	c.changed = true
	if err != nil {
		return tui.Status(c.entry.Title() + ": " + err.Error())
	}
	return nil
}

func (c *Characters) CapturesInput() bool {
	return c.prompt != nil || c.picker != nil || c.roller != nil || c.build != nil && c.build.filtering
}

// Refresh follows a change of editions or sources.
func (c *Characters) Refresh() { c.recompute() }

func (c *Characters) Focus(model.Ref) (tui.Context, tea.Cmd, bool) { return c, nil, false }

type charactersState struct {
	path         string
	scroll, link int
	row          int
	step         string // the builder's; "" when it's closed
}

// Snapshot and Restore keep the character by its file, since a reload of
// the packs makes a new context.
func (c *Characters) Snapshot() tui.Snapshot {
	st := charactersState{scroll: c.pager.Offset(), link: c.pager.LinkIndex(), row: c.play.Cursor}
	title := "characters"
	if c.entry != nil {
		st.path, title = c.entry.Path, c.entry.Title()
	}
	if c.build != nil {
		st.step = c.build.step().key
	}
	return tui.Snapshot{Title: title, State: st}
}

func (c *Characters) Restore(s tui.Snapshot) {
	st, ok := s.State.(charactersState)
	if !ok || st.path == "" {
		return
	}
	c.sync()
	for _, e := range c.store.Entries {
		if e.Path == st.path {
			c.choose(e)
			c.play.Cursor = max(min(st.row, len(c.rows)-1), 0)
			if st.step == "" {
				c.build = nil
			} else if c.sheet != nil {
				c.build = newBuilder(c, st.step)
			}
			c.pager.ScrollTo(st.scroll)
			c.pager.SetLinkIndex(st.link)
		}
	}
}

// TakesKey keeps q from quitting inside the builder, where it closes.
func (c *Characters) TakesKey(k tea.KeyPressMsg, _ string) bool {
	return c.build != nil && k.String() == "q"
}

func (c *Characters) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return c, nil
	}
	c.sync()
	cmd := c.key(k, focus)
	if next := c.runQueue(); next != nil {
		cmd = tea.Batch(cmd, next)
	}
	return c, cmd
}

func (c *Characters) key(k tea.KeyPressMsg, focus string) tea.Cmd {
	if p := c.prompt; p != nil {
		done, ok := p.key(k)
		if !done {
			return nil
		}
		c.prompt = nil
		if ok {
			return p.then(c.rolled(p, strings.TrimSpace(p.text)))
		}
		if p.closed != nil {
			p.closed()
		}
		return nil
	}
	if p := c.picker; p != nil {
		if p.key(k) {
			c.picker = nil
			if p.closed != nil {
				p.closed()
			}
		}
		return nil
	}
	if c.roller != nil {
		return c.press(k)
	}
	if c.build != nil {
		return c.build.key(k, focus)
	}
	keys := CharacterKeys
	if key.Matches(k, keys.New) {
		return c.New()
	}
	if c.entry == nil {
		return nil
	}
	if focus == "list" {
		n := len(c.store.Entries)
		switch {
		case key.Matches(k, tui.ListKeys.Down):
			c.choose(c.store.Entries[min(c.list.Cursor+1, n-1)])
			return nil
		case key.Matches(k, tui.ListKeys.Up):
			c.choose(c.store.Entries[max(c.list.Cursor-1, 0)])
			return nil
		case key.Matches(k, keys.In) && c.sheet != nil:
			return tui.FocusPane("play")
		}
	}
	if c.sheet == nil { // a file that can't be opened
		return nil
	}
	if focus == "play" && len(c.rows) > 0 {
		if x := c.rows[c.play.Cursor].friend; x != nil {
			if cmd, ok := c.friendKey(k.String(), x); ok {
				return cmd
			}
		}
	}
	switch {
	case key.Matches(k, keys.Damage):
		c.ask("Damage taken", "", func(n int) { c.sheet.Hurt(n) })
		return nil
	case key.Matches(k, keys.Heal):
		c.ask("Hit points healed", "", func(n int) { c.sheet.Heal(n) })
		return nil
	case key.Matches(k, keys.Temp):
		c.ask("Temporary hit points", "They don't add up: this replaces what's there.", func(n int) { c.entry.C.Play.TempHP = n })
		return nil
	case key.Matches(k, keys.Level):
		return c.levelUp()
	case key.Matches(k, keys.Short):
		return c.shortRest()
	case key.Matches(k, keys.Long):
		c.prompt = &linePrompt{title: "Long rest?", help: "enter rests · esc cancels", then: func(string) tea.Cmd {
			c.sheet.LongRest()
			cmd := tea.Batch(c.save(), c.tell(c.entry.C.Name+" finished a long rest"))
			if len(c.sheet.AtDawn()) > 0 {
				c.prompt = &linePrompt{title: "Is it past dawn?", help: "enter: magic items get charges back · esc: not yet (D later)",
					then: func(string) tea.Cmd { return c.dawn() }}
			}
			return cmd
		}}
		return nil
	case key.Matches(k, keys.Dawn):
		return c.dawn()
	case key.Matches(k, keys.Cast):
		return c.cast()
	case key.Matches(k, keys.Initiative):
		i := slices.IndexFunc(c.sheet.Rolls(), func(r character.Roll) bool { return r.Does == character.RollInitiative })
		d := c.sheet.Rolls()[i].Dice.String()
		c.prompt = &linePrompt{title: "Initiative", help: rollHelp(d, ""), number: true, dice: d, then: func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil {
				return tui.Status("not a number: " + s)
			}
			c.sheet.Happened(character.OnInitiative)
			return tea.Batch(c.save(), c.tell(fmt.Sprintf("initiative %d", n)))
		}}
		return nil
	case key.Matches(k, keys.Roll):
		c.roller = newRoller(c)
		return nil
	case key.Matches(k, keys.Conditions):
		c.conditions("Conditions", &c.entry.C.Play.Conditions)
		return nil
	}
	switch focus {
	case "play":
		return c.playKey(k)
	case "detail":
		if key.Matches(k, keys.Out) {
			return tui.FocusPane("play")
		}
		return c.pager.Update(k)
	}
	return nil
}

// ask prompts for a number and changes the character with it.
func (c *Characters) ask(title, help string, do func(n int)) {
	if help == "" {
		help = "a number, or dice to roll: 2d6+3"
	}
	c.prompt = &linePrompt{title: title, help: help, number: true, then: func(s string) tea.Cmd {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 9999 {
			return tui.Status("not a number: " + s)
		}
		do(n)
		return c.save()
	}}
}

// dawn gives magic items their charges back, asking what each one's dice
// rolled.
func (c *Characters) dawn() tea.Cmd {
	var roll []string // by name: saving works the sheet out again
	for _, i := range c.sheet.AtDawn() {
		if _, dice := c.sheet.Uses[i].Average(); dice {
			roll = append(roll, c.sheet.Uses[i].Name)
		} else {
			c.sheet.Refill(i, 0)
		}
	}
	c.sheet.Happened(character.OnDawn)
	saved := c.save()
	var ask func() tea.Cmd
	ask = func() tea.Cmd {
		if len(roll) == 0 {
			return c.tell("a new day: magic items have their charges back")
		}
		i := slices.IndexFunc(c.sheet.Uses, func(u character.Use) bool { return u.Name == roll[0] })
		roll = roll[1:]
		if i < 0 {
			return ask()
		}
		u := c.sheet.Uses[i]
		c.prompt = &linePrompt{title: u.Name + ": rolled on " + u.Back,
			help: rollHelp(u.Back, fmt.Sprintf("%d of %d left", u.Max-u.Used, u.Max)), number: true, dice: u.Back,
			then: func(s string) tea.Cmd {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > 999 {
					return tui.Status("not a number: " + s)
				}
				c.sheet.Refill(i, n)
				return tea.Batch(c.save(), ask())
			}}
		return nil
	}
	return tea.Batch(saved, ask())
}

// shortRest asks how many hit dice to spend, then what they rolled.
func (c *Characters) shortRest() tea.Cmd {
	rest := func(dice, rolled int) tea.Cmd {
		c.sheet.ShortRest(dice, rolled)
		return tea.Batch(c.save(), c.tell(c.entry.C.Name+" finished a short rest"))
	}
	left := c.sheet.HitDiceLeft()
	c.prompt = &linePrompt{title: "Short rest: hit dice to spend", help: fmt.Sprintf("%d left · enter alone spends none", left), then: func(s string) tea.Cmd {
		dice := 0
		if s != "" {
			var err error
			if dice, err = strconv.Atoi(s); err != nil || dice < 0 || dice > left {
				return tui.Status(fmt.Sprintf("hit dice to spend: 0 to %d", left))
			}
		}
		if dice == 0 {
			return rest(0, 0)
		}
		roll := c.sheet.HitDiceRoll(dice).String()
		c.prompt = &linePrompt{title: fmt.Sprintf("Total rolled on %d hit dice", dice),
			help:   rollHelp(roll, fmt.Sprintf("Constitution (%+d each) is added", c.sheet.Mods[character.Con])),
			number: true, dice: roll,
			then: func(s string) tea.Cmd {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > 9999 {
					return tui.Status("not a number: " + s)
				}
				return rest(dice, n)
			}}
		return nil
	}}
	return nil
}

// conditions opens the list of conditions, those in now turned on.
func (c *Characters) conditions(title string, now *[]string) {
	p := &togglePicker{title: title}
	ch := c.entry.C
	for _, id := range c.env.optionsFor(ch.Edition(), false, model.KindCondition) {
		ref := character.RefTo(character.BookRef(c.env.Catalog, id))
		name := character.RefName(ref)
		if name == "Exhaustion" {
			continue // counted, in the tracker
		}
		p.names, p.on = append(p.names, name), append(p.on, hasName(*now, name))
		p.refs = append(p.refs, ref)
	}
	for _, ref := range *now { // of the other edition, or typed in the file
		if name := character.RefName(ref); !slices.Contains(p.names, name) {
			p.names, p.on, p.refs = append(p.names, name), append(p.on, true), append(p.refs, ref)
		}
	}
	p.toggle = func(i int) {
		if name := p.names[i]; hasName(*now, name) {
			*now = slices.DeleteFunc(*now, func(s string) bool { return character.RefName(s) == name })
		} else {
			*now = append(*now, p.refs[i])
		}
		c.condition(now, p.refs[i])
		c.save()
	}
	c.picker = p
}

// change opens a list to pick again in a choice that a rest lets the player
// change.
func (c *Characters) change(id string) {
	find := func() *character.Choice {
		i := slices.IndexFunc(c.sheet.Choices, func(ch *character.Choice) bool { return ch.ID == id })
		if i < 0 {
			return nil
		}
		return c.sheet.Choices[i]
	}
	ch := find()
	if ch == nil {
		return
	}
	p := &togglePicker{title: ch.Label(), single: ch.Count == 1}
	if ch.Count > 1 {
		p.title += fmt.Sprintf(" (%d)", ch.Count)
	}
	for _, r := range (&builder{c: c}).pickable(ch) {
		if name := r.cells[1]; !slices.Contains(p.names, name) {
			p.names = append(p.names, name)
		}
	}
	for _, name := range ch.Picked { // of a book that isn't loaded
		if !slices.Contains(p.names, name) {
			p.names = append(p.names, name)
		}
	}
	mark := func() {
		p.on = make([]bool, len(p.names))
		for i, name := range p.names {
			p.on[i] = slices.Contains(c.entry.C.Choices[id], name)
		}
	}
	mark()
	p.cursor = max(slices.Index(p.on, true), 0)
	p.toggle = func(i int) {
		if ch := find(); ch != nil {
			c.entry.C.Pick(ch, p.names[i])
			c.save()
		}
		mark()
	}
	c.picker = p
}

func hasName(refs []string, name string) bool {
	return slices.ContainsFunc(refs, func(s string) bool { return strings.EqualFold(character.RefName(s), name) })
}

// playRow is a line of the tracker.
type playRow struct {
	head, label, value string
	use                func(n int)               // uses n, or gives back
	text               bool                      // asks for text rather than counting
	counter            int                       // of the user's own counters, + 1
	short              string                    // why it can't be used now
	regain             int                       // of the sheet's Regains, + 1
	friend             *character.CompanionSheet // the companion it's about
	add                bool                      // adds a companion
	choice             string                    // the ID of one of its Choices, to change
	pay                *character.Spend          // a slot or hit die it takes
	act                int                       // of the sheet's Actions, + 1
}

// playRows lists what the character can use up.
func (c *Characters) playRows() {
	c.rows = nil
	if c.sheet == nil {
		return
	}
	s, p := c.sheet, &c.entry.C.Play
	add := func(r playRow) { c.rows = append(c.rows, r) }
	hp := fmt.Sprintf("%d/%d", s.HP(), s.MaxHP)
	if p.TempHP > 0 {
		hp += fmt.Sprintf(" +%d", p.TempHP)
	}
	add(playRow{label: "Hit points", value: hp, use: func(n int) {
		if n > 0 {
			s.Hurt(n)
		} else {
			s.Heal(-n)
		}
	}})
	if s.HP() == 0 && s.MaxHP > 0 || p.DeathSuccess+p.DeathFailure > 0 {
		count := func(v *int) func(int) { return func(n int) { *v = max(min(*v+n, 3), 0) } }
		add(playRow{label: "Death saves made", value: strings.Repeat("●", p.DeathSuccess) + strings.Repeat("○", 3-p.DeathSuccess), use: count(&p.DeathSuccess)})
		add(playRow{label: "Death saves failed", value: strings.Repeat("●", p.DeathFailure) + strings.Repeat("○", 3-p.DeathFailure), use: count(&p.DeathFailure)})
	}
	for i, h := range s.HitDice {
		add(playRow{label: "Hit dice (" + h.Key() + ")", value: render.SlotBoxes(h.Max, h.Used), use: func(n int) { s.UseHitDie(i, n) }})
	}
	acts := func(head, from string) {
		for i, a := range s.Actions {
			if a.From != from {
				continue
			}
			r := playRow{head: head, label: a.Name, value: a.Note, act: i + 1}
			if j := slices.IndexFunc(s.Uses, func(u character.Use) bool { return u.Name == from }); j >= 0 {
				r.label = "  " + r.label
				if !s.Enough(j, 1) {
					r.short = "not enough left: " + from
				}
			}
			add(r)
			head = ""
		}
	}
	pays := func(from ...string) {
		for i, x := range s.Spends {
			if x.Pool < 0 && slices.Contains(from, x.From) {
				value := "−slot"
				switch {
				case x.From != effect.SpellSlot:
					value = "−1"
				case x.Cost > 1:
					value += fmt.Sprintf(", level %d+", x.Cost)
				}
				add(playRow{label: "  " + x.Name, value: value, pay: &s.Spends[i]})
			}
		}
	}
	pays(effect.HitDie)
	head := "Spell slots"
	for lv := 1; lv <= 9; lv++ {
		if n := s.Slots[lv-1]; n > 0 || p.Slots[lv] < 0 {
			add(playRow{head: head, label: "Level " + strconv.Itoa(lv), value: render.SlotBoxes(n, p.Slots[lv]), use: func(n int) { s.UseSlot(lv, n) }})
			head = ""
		}
	}
	if s.Pact > 0 {
		add(playRow{head: head, label: "Pact, level " + strconv.Itoa(s.PactLvl), value: render.SlotBoxes(s.Pact, p.PactSlots), use: s.UsePact})
	}
	regains := func(when func(r character.Regain) bool) {
		for i, r := range s.Regains {
			if r.Automatic() || r.Own >= 0 || !when(r) {
				continue
			}
			row := playRow{label: "  " + r.Name, value: s.Price(i), regain: i + 1}
			if r.Again() {
				row.label = "  Use it again"
			}
			add(row)
		}
	}
	pays(effect.SpellSlot, effect.PactSlot)
	regains(func(r character.Regain) bool { return r.Pool < 0 })
	short := func(pool, cost int) string {
		if s.Enough(pool, cost) {
			return ""
		}
		return "not enough left: " + s.Uses[pool].Name
	}
	head = "On and off"
	for i, w := range s.Switches {
		r := playRow{head: head, label: w.Name, value: "off", use: func(n int) { s.Flip(i, n < 0) }}
		if w.On {
			r.value = "on"
		} else {
			if r.short = short(w.Pool, w.Cost); w.Pool >= 0 {
				r.value += fmt.Sprintf(" −%d", w.Cost)
			}
		}
		add(r)
		head = ""
	}
	head = "Limited uses"
	for i, u := range s.Uses {
		r := playRow{head: head, label: u.Name, value: render.SlotBoxes(u.Max, u.Used), use: func(n int) { s.UseFeature(i, n) }}
		for j, g := range s.Regains {
			if g.Own == i && !g.Automatic() {
				r.regain = j + 1
				if price := s.Price(j); price != "" {
					r.value += " " + price
				}
			}
		}
		for j, ct := range c.entry.C.Counters {
			if ct.Name == u.Name {
				r.counter = j + 1
			}
		}
		add(r)
		head = ""
		for _, x := range s.Spends {
			if x.Pool == i {
				add(playRow{label: "  " + x.Name, value: "−" + strconv.Itoa(x.Cost), short: short(x.Pool, x.Cost),
					use: func(n int) { s.UseFeature(x.Pool, n*x.Cost) }})
			}
		}
		regains(func(r character.Regain) bool { return r.Pool == i })
		acts("", u.Name)
	}
	acts("Actions", "")
	head = "Chosen until a rest"
	for _, ch := range s.Choices {
		if ch.Change == "" {
			continue
		}
		picked := strings.Join(ch.Picked, ", ")
		if picked == "" {
			picked = "not chosen"
		}
		add(playRow{head: head, label: ch.Name + ": " + picked, choice: ch.ID})
		head = ""
	}
	yes := map[bool]string{true: "yes", false: "no"}
	add(playRow{head: "State", label: map[bool]string{true: "Inspiration", false: "Heroic Inspiration"}[s.Edition == model.EditionClassic],
		value: yes[p.Inspiration], use: func(n int) { p.Inspiration = n > 0 && !p.Inspiration }})
	add(playRow{label: "Exhaustion", value: strconv.Itoa(p.Exhaustion), use: func(n int) { p.Exhaustion = max(min(p.Exhaustion+n, 6), 0) }})
	conc := p.Concentrating
	if conc == "" {
		conc = "no"
	}
	add(playRow{label: "Concentrating", value: conc, text: true, use: func(n int) {
		if n < 0 {
			p.Concentrating = ""
		}
	}})
	c.friendRows(add)
	c.play.Cursor = max(min(c.play.Cursor, len(c.rows)-1), 0)
}

// askSlots does something with slots or uses, asking which first if there's a
// choice.
func (c *Characters) askSlots(name string, what func() (question, guess string, err error), then func(answer string) error) tea.Cmd {
	question, guess, err := what()
	if err != nil {
		return tui.Status(err.Error())
	}
	do := func(answer string) tea.Cmd {
		if err := then(answer); err != nil {
			return tui.Status(err.Error())
		}
		return c.save()
	}
	if question == "" {
		return do(guess)
	}
	c.prompt = &linePrompt{title: name, help: question, text: guess, then: do}
	return nil
}

func (c *Characters) playKey(k tea.KeyPressMsg) tea.Cmd {
	keys := CharacterKeys
	if len(c.rows) == 0 {
		return nil
	}
	r := c.rows[c.play.Cursor]
	switch {
	case key.Matches(k, tui.ListKeys.Down):
		c.play.Cursor = min(c.play.Cursor+1, len(c.rows)-1)
	case key.Matches(k, tui.ListKeys.Up):
		c.play.Cursor = max(c.play.Cursor-1, 0)
	case key.Matches(k, tui.ListKeys.Top), k.String() == "g":
		c.play.Cursor = 0
	case key.Matches(k, tui.ListKeys.Bottom):
		c.play.Cursor = len(c.rows) - 1
	case key.Matches(k, keys.Out):
		return tui.FocusPane("list")
	case key.Matches(k, keys.Use) && r.text:
		c.prompt = &linePrompt{title: "Concentrating on", then: func(s string) tea.Cmd {
			c.entry.C.Play.Concentrating = s
			return c.save()
		}}
	case key.Matches(k, keys.Use) && r.short != "":
		return tui.Status(r.short)
	case key.Matches(k, keys.Use) && r.act > 0:
		c.queue = append(c.queue, c.sheet.Act(r.act-1))
	case key.Matches(k, keys.Use) && r.regain > 0:
		i := r.regain - 1
		return c.askSlots(c.sheet.Regains[i].Name, func() (string, string, error) { return c.sheet.RegainAsk(i) },
			func(answer string) error { return c.sheet.Regain(i, answer) })
	case key.Matches(k, keys.Use) && r.pay != nil:
		return c.askSlots(r.pay.Name, func() (string, string, error) { return c.sheet.PayAsk(*r.pay) },
			func(answer string) error { return c.sheet.Pay(*r.pay, answer) })
	case key.Matches(k, keys.Use) && r.add:
		c.build = newBuilder(c, "companions")
		c.build.fromPlay = true
		return tui.FocusPane("choices")
	case key.Matches(k, keys.Use) && r.choice != "":
		c.change(r.choice)
	case key.Matches(k, keys.Back) && r.choice != "":
		return tui.Status("space changes it")
	case key.Matches(k, keys.Back) && r.use == nil:
		return tui.Status("change the numbers themselves to undo it")
	case key.Matches(k, keys.Use):
		r.use(1)
		return c.save()
	case key.Matches(k, keys.Back):
		r.use(-1)
		return c.save()
	case key.Matches(k, keys.Counter):
		c.addCounter()
	case k.String() == "x":
		if r.counter == 0 {
			return tui.Status("only counters you added can be removed")
		}
		delete(c.entry.C.Play.Uses, r.label)
		c.entry.C.Counters = slices.Delete(c.entry.C.Counters, r.counter-1, r.counter)
		return c.save()
	}
	return nil
}

// addCounter asks for a limited use of the user's own: "Breath weapon 3 long".
func (c *Characters) addCounter() {
	c.prompt = &linePrompt{title: "New counter: name, uses, and the rest it comes back on",
		help: "e.g. Breath Weapon 3 long · or short, dawn, or never", then: func(s string) tea.Cmd {
			f := strings.Fields(s)
			reset := character.ResetLong
			if n := len(f); n > 0 {
				word := true
				switch strings.ToLower(f[n-1]) {
				case "long":
				case "short":
					reset = character.ResetShort
				case "dawn":
					reset = character.ResetDawn
				case "never":
					reset = character.ResetNone
				default:
					word = false
				}
				if word {
					f = f[:n-1]
				}
			}
			if len(f) < 2 {
				return tui.Status("a counter needs a name and a number: Breath Weapon 3 long")
			}
			n, err := strconv.Atoi(f[len(f)-1])
			if err != nil || n < 1 || n > 999 {
				return tui.Status("not a number of uses: " + f[len(f)-1])
			}
			name := strings.Join(f[:len(f)-1], " ")
			if slices.ContainsFunc(c.sheet.Uses, func(u character.Use) bool { return u.Name == name }) {
				return tui.Status("there's already a " + name)
			}
			c.entry.C.Counters = append(c.entry.C.Counters, character.Counter{Name: name, Max: n, Reset: reset})
			return c.save()
		}}
}

// New asks for a name, makes the character and opens the builder on it.
func (c *Characters) New() tea.Cmd {
	if c.store.Dir == "" {
		return tui.Status("no folder to keep characters in: set $TNTUI_CHARACTERS")
	}
	c.sync()
	c.build, c.picker, c.roller = nil, nil, nil
	c.prompt = &linePrompt{title: "New character: name", then: func(s string) tea.Cmd {
		if s == "" {
			return tui.Status("a character needs a name")
		}
		rules := "2024"
		if c.env.Catalog.Edition() == model.EditionClassic {
			rules = "2014"
		}
		e, err := c.store.Create(character.New(s, rules), c.env.Catalog)
		if err != nil {
			return tui.Status("not saved: " + err.Error())
		}
		c.choose(e)
		c.build = newBuilder(c, "rules")
		return tui.FocusPane("choices")
	}}
	return tui.Open(c.Name(), nil)
}

// command runs :edit, :copy and :delete here.
func (c *Characters) command(what string) tea.Cmd {
	if c.entry == nil {
		return tui.Status("no character to " + what)
	}
	switch what {
	case "edit":
		if c.sheet == nil {
			return tui.Status(c.entry.Err.Error())
		}
		if c.build == nil {
			c.store.Backup(c.entry)
			c.build = newBuilder(c, "rules")
		}
		return tui.FocusPane("steps")
	case "copy":
		if c.sheet == nil {
			return tui.Status(c.entry.Err.Error())
		}
		data, err := c.entry.C.Encode(c.env.Catalog)
		var ch *character.Character
		if err == nil {
			ch, err = character.Parse(data)
		}
		var e *character.Entry
		if err == nil {
			ch.Name += " (copy)"
			e, err = c.store.Create(ch, c.env.Catalog)
		}
		if err != nil {
			return tui.Status("not copied: " + err.Error())
		}
		c.choose(e)
		return tui.Status("made " + ch.Name)
	case "delete":
		e := c.entry
		c.prompt = &linePrompt{title: "Delete " + e.Title() + "? Type yes", help: "the file is kept, renamed to " + filepath.Base(e.Path) + ".deleted", then: func(s string) tea.Cmd {
			if !strings.EqualFold(s, "yes") {
				return tui.Status("not deleted")
			}
			if err := c.store.Delete(e); err != nil {
				return tui.Status("not deleted: " + err.Error())
			}
			c.choose(nil)
			return tui.Status(e.Title() + " deleted")
		}}
	}
	return nil
}

// levelUp adds a level to the first class and opens the builder at the
// first choice it brings.
func (c *Characters) levelUp() tea.Cmd {
	ch := c.entry.C
	if len(ch.Classes) == 0 {
		return tui.Status("choose a class first: ctrl+e")
	}
	if ch.TotalLevel() >= 20 {
		return tui.Status(ch.Name + " is level 20 already")
	}
	if err := c.store.Backup(c.entry); err != nil {
		return tui.Status("no backup made, so nothing changed: " + err.Error())
	}
	ch.Classes[0].Level++
	c.sheet.Happened(character.OnLevelUp, "level", ch.TotalLevel())
	if cmd := c.save(); cmd != nil {
		return cmd
	}
	c.build = newBuilder(c, "hp")
	return tea.Batch(tui.FocusPane("choices"), tui.Status(fmt.Sprintf("%s is level %d: n goes through the steps", ch.Name, ch.TotalLevel())))
}

func (c *Characters) View(pane string, w, h int, focused bool) string {
	if c.build != nil {
		return c.build.view(pane, w, h, focused)
	}
	switch pane {
	case "list":
		if c.store.Err != nil {
			return "can't read " + c.store.Dir + ": " + c.store.Err.Error()
		}
		if len(c.store.Entries) == 0 {
			return "No characters yet.\n\n" + filterLabel.Render(ansi.Truncate("n makes one", w, "…"))
		}
		c.list.Rows = nil
		for _, e := range c.store.Entries {
			if e.C == nil {
				c.list.Rows = append(c.list.Rows, []string{e.Title(), "can't be opened", ""})
				continue
			}
			c.list.Rows = append(c.list.Rows, []string{e.C.Name, e.C.Describe(), e.C.Rules})
		}
		return c.list.View(w, h, focused)
	case "play":
		c.play.Rows, c.play.Headings = nil, map[int]string{}
		for i, r := range c.rows {
			c.play.Rows = append(c.play.Rows, []string{r.label, r.value})
			if r.head != "" {
				c.play.Headings[i] = r.head
			}
		}
		if len(c.rows) == 0 {
			return ""
		}
		return c.play.View(w, h, focused)
	case "detail":
		return c.pager.View(c.sheetDoc(w), h)
	}
	return ""
}

// sheetDoc draws the sheet, or why there isn't one.
func (c *Characters) sheetDoc(w int) render.Doc {
	if c.docW == w {
		return c.doc
	}
	c.docW = w
	r := c.env.Renderer
	switch {
	case c.sheet != nil:
		c.doc = r.CharacterSheet(c.sheet, c.env.sheetSpells(c.sheet), w)
	case c.entry != nil && c.entry.Err != nil:
		text := c.entry.Path + " can't be opened: " + c.entry.Err.Error() + "."
		if errors.Is(c.entry.Err, character.ErrNewer) {
			text += " Update tntui to open it. The file is left as it is."
		}
		c.doc = render.Finish(render.Wrap([]render.Seg{{Text: text}}, w), r.Theme)
	default:
		text := "Characters are kept one to a file, in " + c.store.Dir + ". Copy a file there to add someone's character, or give yours to someone else."
		if c.store.Dir == "" {
			text = "There's no folder to keep characters in: set $TNTUI_CHARACTERS."
		}
		c.doc = render.Finish(render.Wrap([]render.Seg{{Text: text}}, w), r.Theme)
	}
	return c.doc
}

// sheetSpells reads what the sheet shows of the spells, by name.
func (env *Env) sheetSpells(s *character.Sheet) []render.SheetSpell {
	var out []render.SheetSpell
	spells := slices.Clone(s.C.Spells)
	for _, g := range s.Grants {
		id, _ := env.Catalog.Resolve(g.Ref)
		// Chosen as well, it's still always ready.
		spells = slices.DeleteFunc(spells, func(sp character.Spell) bool {
			r, err := model.ParseRef(model.KindSpell, sp.Spell)
			if err != nil {
				return false
			}
			got, ok := env.Catalog.Resolve(r)
			return ok && env.Catalog.GroupOf(got) == env.Catalog.GroupOf(id)
		})
		spells = append(spells, character.Spell{Spell: character.RefTo(g.Ref)})
	}
	for _, sp := range spells {
		ref, err := model.ParseRef(model.KindSpell, sp.Spell)
		if err != nil {
			continue
		}
		x := render.SheetSpell{Name: ref.Name, Ref: ref, Level: character.SpellLevel(env.Catalog, sp.Spell), Unprepared: sp.Unprepared}
		if id, ok := env.Catalog.Resolve(ref); ok {
			var notes []string
			for _, f := range env.Catalog.Entity(id).Row.Facet("flag") {
				if f == "concentration" || f == "ritual" {
					notes = append(notes, f[:1])
				}
			}
			slices.Sort(notes)
			x.Note = strings.ToUpper(strings.Join(notes, ", "))
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b render.SheetSpell) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (c *Characters) Overlay(w, h int) string {
	switch {
	case c.prompt != nil:
		return c.prompt.view(w)
	case c.picker != nil:
		return c.picker.view(w, h)
	case c.roller != nil:
		return c.roller.view(w, h)
	}
	return ""
}

// linePrompt asks for a line of text in a box.
type linePrompt struct {
	title, help, text string
	then              func(string) tea.Cmd
	closed            func() // left with esc; may be nil
	// number is set when the answer can be rolled, by typing dice; dice are
	// those that entering nothing rolls, if any (rolls.go).
	number bool
	dice   string
}

// key handles a key: done when the prompt closes, ok when it was entered.
func (p *linePrompt) key(k tea.KeyPressMsg) (done, ok bool) {
	switch k.String() {
	case "enter":
		return true, true
	case "esc":
		return true, false
	case "backspace":
		_, n := utf8.DecodeLastRuneInString(p.text)
		p.text = p.text[:len(p.text)-n]
	case "ctrl+u":
		p.text = ""
	case "ctrl+w":
		t := strings.TrimRight(p.text, " ")
		p.text = t[:strings.LastIndex(t, " ")+1]
	default:
		p.text += k.Text
	}
	return false, false
}

func (p *linePrompt) view(w int) string {
	maxW := max(min(w-4, 70), 10)
	text := p.text
	if over := ansi.StringWidth(text) - (maxW - 3); over > 0 { // keep the end, where typing is
		text = ansi.TruncateLeft(text, over+1, "…")
	}
	lines := []string{pickTitle.Render(ansi.Truncate(p.title, maxW, "…")), "", "› " + text + "▏"}
	if p.help != "" {
		lines = append(lines, "", pickDim.Render(ansi.Truncate(p.help, maxW, "…")))
	}
	return pickBox.Render(strings.Join(lines, "\n"))
}

// togglePicker is a short list to turn on and off. Each change is applied
// at once.
type togglePicker struct {
	title  string
	names  []string
	refs   []string
	on     []bool
	cursor int
	single bool // closes once one is picked
	help   string
	toggle func(i int)
	closed func() // may be nil
}

// key reports whether the picker closes.
func (p *togglePicker) key(k tea.KeyPressMsg) bool {
	switch {
	case k.String() == "esc" || k.String() == "q" || len(p.names) == 0:
		return true
	case key.Matches(k, tui.ListKeys.Down):
		p.cursor = min(p.cursor+1, len(p.names)-1)
	case key.Matches(k, tui.ListKeys.Up):
		p.cursor = max(p.cursor-1, 0)
	case k.String() == "space" || k.String() == "enter":
		p.on[p.cursor] = !p.on[p.cursor]
		p.toggle(p.cursor)
		return p.single
	}
	return false
}

func (p *togglePicker) view(w, h int) string {
	maxW := max(w-4, 10)
	lines := []string{pickTitle.Render(p.title), ""}
	room := max(h-7, 1)
	from := max(min(p.cursor-room/2, len(p.names)-room), 0)
	for i := from; i < min(from+room, len(p.names)); i++ {
		mark := "[ ] "
		if p.on[i] {
			mark = "[x] "
		}
		l := ansi.Truncate(mark+p.names[i], maxW, "…")
		if i == p.cursor {
			l = pickSel.Render(l)
		}
		lines = append(lines, l)
	}
	help := p.help
	if help == "" {
		help = "j/k move · space toggles · esc done"
	}
	lines = append(lines, "", pickDim.Render(ansi.Truncate(help, maxW, "…")))
	return pickBox.Render(strings.Join(lines, "\n"))
}

// optionsFor lists the entries of a kind a character of an edition chooses
// from, one per version group, by name. The books turned off in :sources
// are left out, but the edition shown elsewhere doesn't matter: a 2014
// character stays one. older adds the other edition's entries.
func (env *Env) optionsFor(ed model.Edition, older bool, kinds ...model.Kind) []catalog.EntityID {
	cat := env.Catalog
	best := map[catalog.GroupID]catalog.EntityID{}
	fits := func(id catalog.EntityID) bool {
		row := &cat.Entity(id).Row
		e := row.Edition
		if e == model.EditionUnknown {
			src, _ := cat.Source(row.Source)
			e = src.Edition
		}
		return e == ed || e == model.EditionUnknown
	}
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		row := &cat.Entities[i].Row
		if !slices.Contains(kinds, row.Kind) || !cat.SourceEnabled(row.Source) {
			continue
		}
		fit := fits(id)
		if !fit && !older {
			continue
		}
		g := cat.GroupOf(id)
		if cur, ok := best[g]; ok && (fits(cur) && !fit || fits(cur) == fit && !cat.Prefer(id, cur)) {
			continue
		}
		best[g] = id
	}
	out := make([]catalog.EntityID, 0, len(best))
	for _, id := range best {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b catalog.EntityID) int {
		if n := strings.Compare(cat.Entity(a).Row.Name, cat.Entity(b).Row.Name); n != 0 {
			return n
		}
		return int(a) - int(b)
	})
	return out
}

// card renders an entry as its own screen does.
func (env *Env) card(id catalog.EntityID, w int) render.Doc {
	cat, r := env.Catalog, env.Renderer
	var err error
	switch row := &cat.Entity(id).Row; row.Kind {
	case model.KindClass:
		var b body.Class
		if err = cat.Body(id, &b); err == nil {
			return r.ClassOverview(&b, w)
		}
	case model.KindSubclass:
		var b body.Subclass
		if err = cat.Body(id, &b); err == nil {
			var fs []render.FeatureText
			for _, f := range b.Features {
				ft := render.FeatureText{Name: f.Name, Level: f.Level, From: b.Name}
				if fb, ok := character.Lookup[body.SubclassFeature](cat, f.Ref); ok {
					ft.Entries = fb.Entries
				}
				fs = append(fs, ft)
			}
			doc, _ := r.Features(fs, true, w)
			return doc
		}
	case model.KindSpecies:
		var b body.Species
		if err = cat.Body(id, &b); err == nil {
			return r.SpeciesCard(&b, w)
		}
	case model.KindBackground:
		var b body.Background
		if err = cat.Body(id, &b); err == nil {
			return r.BackgroundCard(&b, w)
		}
	case model.KindFeat:
		var b body.Feat
		if err = cat.Body(id, &b); err == nil {
			return r.FeatCard(&b, w)
		}
	case model.KindOptionalFeature:
		var b body.OptionalFeature
		if err = cat.Body(id, &b); err == nil {
			return r.OptionalFeatureCard(&b, w)
		}
	case model.KindSpell:
		var b body.Spell
		if err = cat.Body(id, &b); err == nil {
			return r.SpellCard(&b, row.Edition, w)
		}
	case model.KindMonster:
		var b body.Monster
		if err = cat.Body(id, &b); err == nil {
			return r.StatBlock(&b, render.StatBlockOptions{Edition: row.Edition}, w)
		}
	case model.KindSkill:
		var b body.Rule
		if err = cat.Body(id, &b); err == nil {
			return r.RuleCard(&b, "skill", w)
		}
	case model.KindItem, model.KindBaseItem:
		var b body.Item
		if err = cat.Body(id, &b); err == nil {
			return r.ItemCard(&b, w)
		}
	}
	if err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return render.Doc{}
}
