package contexts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/character"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Scripts in play: what the chosen character's scripts do when something
// happens to it, or when the player uses one of their actions. They wait in
// a queue, as each can ask the player something, and as another prompt may
// be open: the next runs once there's none.

// notice queues the scripts for what happened to the character.
func (c *Characters) notice(events []character.Event) {
	if c.sheet == nil {
		return
	}
	for _, e := range events {
		c.queue = append(c.queue, c.sheet.Moments(e)...)
		if n, ok := e.Data["amount"].(int); ok && e.Name == character.OnDamage && c.sheet.C.Play.Concentrating != "" {
			c.hurt = append(c.hurt, n)
		}
	}
}

// tell shows a line once the key is dealt with, along with what scripts did.
func (c *Characters) tell(s string) tea.Cmd {
	c.told = append(c.told, s)
	return nil
}

// runQueue runs the scripts that wait, up to the first that has to ask.
func (c *Characters) runQueue() tea.Cmd {
	var cmds []tea.Cmd
	for len(c.queue) > 0 && c.prompt == nil && c.picker == nil && c.roller == nil && c.build == nil && c.sheet != nil {
		m := c.queue[0]
		drop := func() {
			c.agreed = false
			if len(c.queue) > 0 { // the character may have gone meanwhile
				c.queue = c.queue[1:]
			}
		}
		r, err := m.Run(c.sheet)
		switch {
		case err != nil:
			drop()
			c.tell(m.Name + ": " + err.Error())
		case r.Ask != nil:
			c.askFor(m, r.Ask, drop)
		case r.Confirm && !c.agreed:
			c.prompt = &linePrompt{title: m.Name + "?", help: r.Summary() + " · enter: yes · esc: no",
				then: func(string) tea.Cmd { c.agreed = true; return nil }, closed: drop}
		default:
			drop()
			if r.Changes {
				r.Apply(c.sheet)
				cmds = append(cmds, c.save())
			}
			if len(r.Does) > 0 {
				c.tell(m.Name + ": " + r.Summary())
			}
		}
	}
	if cmd := c.concentration(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if len(c.told) > 0 {
		cmds = append(cmds, tui.Status(strings.Join(c.told, " · ")))
		c.told = nil
	}
	return tea.Batch(cmds...)
}

// concentration ends the spell that's kept up if it can't be any more, or
// asks for the save that damage calls for. The scripts come first, as one
// can keep the character from dropping.
func (c *Characters) concentration() tea.Cmd {
	if !c.changed && len(c.hurt) == 0 || len(c.queue) > 0 || c.prompt != nil || c.picker != nil || c.roller != nil || c.build != nil || c.sheet == nil {
		return nil
	}
	c.changed = false
	spell := c.sheet.C.Play.Concentrating
	end := func(why string) tea.Cmd {
		c.hurt = nil
		c.entry.C.Play.Concentrating = ""
		c.tell(spell + " ends: " + why)
		return c.save()
	}
	if spell == "" {
		c.hurt = nil
		return nil
	}
	if why := c.sheet.CantConcentrate(); why != "" {
		return end(why)
	}
	if len(c.hurt) == 0 {
		return nil
	}
	save, dc := c.sheet.ConcentrationSave(c.hurt[0])
	next := func() {
		if len(c.hurt) > 0 {
			c.hurt = c.hurt[1:]
		}
	}
	d := save.Dice.String()
	c.prompt = &linePrompt{title: fmt.Sprintf("Keep up %s: Constitution save, DC %d", spell, dc), help: rollHelp(d, joinHelp(save.Note, "esc keeps it")),
		number: true, dice: d, closed: next, then: func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil {
				return tui.Status("not a number: " + s)
			}
			next()
			if n < dc {
				return end(fmt.Sprintf("%d misses DC %d", n, dc))
			}
			c.tell("still concentrating on " + spell)
			return nil
		}}
	return nil
}

func joinHelp(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

// askFor puts a script's question to the player. Closing it without an
// answer calls the script off, except that it's a no to a yes or no.
func (c *Characters) askFor(m *character.Moment, q *character.Question, drop func()) {
	answer := func(s string) tea.Cmd {
		if err := m.Answer(q, s); err != nil {
			c.tell(err.Error()) // and it's asked again
		}
		return nil
	}
	title := m.Name + ": " + q.Text
	switch q.What {
	case character.AskConfirm:
		c.prompt = &linePrompt{title: title, help: "enter: yes · esc: no",
			then: func(string) tea.Cmd { return answer(character.Yes) }, closed: func() { answer(character.No) }}
	case character.AskPick:
		picked := false
		c.picker = &togglePicker{title: title, names: q.From, on: make([]bool, len(q.From)), single: true,
			toggle: func(i int) { picked = true; answer(q.From[i]) },
			closed: func() {
				if !picked {
					drop()
				}
			}}
	default:
		help := q.Help
		if q.Dice != "" {
			help = rollHelp(q.Dice, "")
		}
		c.prompt = &linePrompt{title: title, help: help, number: true, dice: q.Dice, then: answer, closed: drop}
	}
}

// cast lists the spells to cast one: it takes a slot, and concentration.
func (c *Characters) cast() tea.Cmd {
	spells := c.env.sheetSpells(c.sheet)
	if len(spells) == 0 {
		return tui.Status(c.entry.C.Name + " has no spells")
	}
	slices.SortStableFunc(spells, func(a, b render.SheetSpell) int { return a.Level - b.Level })
	p := &togglePicker{title: "Cast", single: true, on: make([]bool, len(spells)), help: "j/k move · enter casts · esc cancels"}
	for _, sp := range spells {
		name := sp.Name
		if sp.Level > 0 {
			name += " · level " + strconv.Itoa(sp.Level)
		}
		p.names = append(p.names, name)
	}
	p.toggle = func(i int) { c.castSpell(spells[i]) }
	c.picker = p
	return nil
}

func (c *Characters) castSpell(sp render.SheetSpell) {
	school, concentration := "", false
	if id, ok := c.env.Catalog.Resolve(sp.Ref); ok {
		row := &c.env.Catalog.Entity(id).Row
		concentration = slices.Contains(row.Facet("flag"), "concentration")
		if s := row.Facet("school"); len(s) > 0 {
			school = s[0]
		}
	}
	do := func(slot int) tea.Cmd {
		if err := c.sheet.Cast(sp.Name, max(sp.Level, 0), slot, school, concentration); err != nil {
			return tui.Status(err.Error())
		}
		line := "cast " + sp.Name
		if slot > 0 {
			line += ", level " + strconv.Itoa(slot) + " slot −1"
		}
		c.tell(line)
		cmd := c.save()
		c.rollSpell(sp, slot)
		return cmd
	}
	if sp.Level <= 0 {
		do(0)
		return
	}
	guess := "0"
	if _, lv, err := c.sheet.PayAsk(character.Spend{From: "spell slot", Cost: sp.Level}); err == nil {
		guess = lv
	}
	c.prompt = &linePrompt{title: sp.Name + ": level of the slot", text: guess, help: "0 for none: a ritual, or cast from a feature or an item",
		then: func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				return tui.Status("not a slot level: " + s)
			}
			return do(n)
		}}
}

// rollSpell opens the box for a spell just cast, if it rolls anything.
func (c *Characters) rollSpell(sp render.SheetSpell, slot int) {
	var b body.Spell
	id, ok := c.env.Catalog.Resolve(sp.Ref)
	if !ok || c.sheet == nil || c.env.Catalog.Body(id, &b) != nil {
		return
	}
	level, levels := max(slot, b.Level), character.SpellLevels(&b)
	if b.Level == 0 {
		level, levels = 0, nil // it goes by the character's
	}
	var r *roller
	rolls := func(level int) []character.Roll {
		if slot == 0 && level == b.Level { // without one, unless another level is chosen
			level = 0
		}
		return c.sheet.SpellRolls(&b, level, r != nil && r.spent)
	}
	if len(rolls(level)) > 0 {
		r = spellRoller(&c.env.rolls, b.Name, level, levels, c.tell, rolls)
		c.roller = r
	}
}

// condition notes a condition of the character's own coming or going.
func (c *Characters) condition(now *[]string, ref string) {
	if now == &c.entry.C.Play.Conditions {
		name := character.RefName(ref)
		c.sheet.Happened(character.OnCondition, "name", name, "on", hasName(*now, name))
	}
}
