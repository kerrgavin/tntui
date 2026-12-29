package contexts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/tui"
)

// The Companions step: familiars, a ranger's beast, mounts and spirits.

func companionValue(b *builder) string {
	var out []string
	for i := range b.ch().Companions {
		out = append(out, b.ch().Companions[i].Label())
	}
	return strings.Join(out, ", ")
}

func companionRows(b *builder) []buildRow {
	c, cat := b.ch(), b.cat()
	var have []buildRow
	for i, x := range b.sheet().Companions {
		co := &c.Companions[i]
		hp, ac := "h: its HP", ""
		if x.MaxHP > 0 {
			hp = fmt.Sprintf("%d HP", x.MaxHP)
		}
		if x.AC != "" {
			ac = "AC " + x.AC
		}
		r := buildRow{top: true, stays: true, cells: []string{markOn, co.Label(), hp, ac}}
		if x.Ref != nil {
			r.id, r.has = cat.Linked(*x.Ref)
		}
		r.pick = func() tea.Cmd {
			b.c.prompt = &linePrompt{title: "Name", text: co.Name, help: "empty for the creature's own", then: func(s string) tea.Cmd {
				if s == "" && co.Creature == "" {
					return tui.Status("it needs a name")
				}
				co.Name = s
				return b.commit()
			}}
			return nil
		}
		r.keys = map[string]func() tea.Cmd{
			"x": func() tea.Cmd { c.Companions = slices.Delete(c.Companions, i, i+1); return b.commit() },
			"h": func() tea.Cmd {
				b.c.prompt = &linePrompt{title: co.Label() + ": hit point maximum", help: "empty for what its stat block gives", then: func(s string) tea.Cmd {
					n, err := strconv.Atoi(s)
					if s != "" && (err != nil || n < 1 || n > 9999) {
						return tui.Status("not a number of hit points: " + s)
					}
					co.HP = n
					return b.commit()
				}}
				return nil
			},
		}
		if x.Body != nil && x.Body.SummonedBySpellLevel > 0 {
			r.keys["l"] = func() tea.Cmd { return b.askSpellLevel(co, x.Body) }
		}
		have = append(have, r)
	}
	out := under("With the character", have)
	out = append(out, buildRow{head: "Add", cells: []string{"+", "Something not in the books…"}, pick: func() tea.Cmd {
		b.c.prompt = &linePrompt{title: "Companion: name", then: func(name string) tea.Cmd {
			if name == "" {
				return nil
			}
			b.c.prompt = &linePrompt{title: name + ": hit point maximum", then: func(s string) tea.Cmd {
				n, err := strconv.Atoi(s)
				if err != nil || n < 1 || n > 9999 {
					return tui.Status("not a number of hit points: " + s)
				}
				c.Companions = append(c.Companions, character.Companion{Name: name, HP: n})
				return b.commit()
			}}
			return nil
		}}
		return nil
	}})
	var mine, summoned, rest []buildRow
	ids := b.options(model.KindMonster)
	formed := map[catalog.EntityID]bool{} // summoned ones whose forms are listed
	for _, id := range ids {
		if row := &cat.Entity(id).Row; len(row.Parents) > 0 && b.facetHas(id, "flag", "summon") {
			if p, ok := cat.Resolve(row.Parents[0]); ok {
				formed[p] = true
			}
		}
	}
	for _, id := range ids {
		if formed[id] {
			continue
		}
		row := &cat.Entity(id).Row
		note := ""
		if cr := row.Facet("cr"); len(cr) > 0 {
			note = "CR " + cr[0]
		}
		r := buildRow{id: id, has: true, cells: []string{"+", row.Name, note, b.badge(id)}, pick: func() tea.Cmd { return b.addCompanion(id) }}
		switch {
		case !b.facetHas(id, "flag", "summon"):
			rest = append(rest, r)
		case b.summons(id):
			mine = append(mine, r)
		default:
			summoned = append(summoned, r)
		}
	}
	out = append(out, under("From its class and spells", mine)...)
	out = append(out, under("Other summoned creatures", summoned)...)
	return append(out, under("Any creature: / searches", rest)...)
}

// summons reports whether a creature comes from the character's own class
// or a spell it knows.
func (b *builder) summons(id catalog.EntityID) bool {
	var m body.Monster
	if b.cat().Body(id, &m) != nil {
		return false
	}
	same := func(x, y string) bool {
		return x != "" && strings.EqualFold(character.RefName(x), character.RefName(y))
	}
	return slices.ContainsFunc(b.ch().Classes, func(cl character.Class) bool { return same(m.SummonedByClass, cl.Class) }) ||
		slices.ContainsFunc(b.ch().Spells, func(s character.Spell) bool { return same(m.SummonedBySpell, s.Spell) })
}

// addCompanion adds a creature, asking for what its numbers depend on.
func (b *builder) addCompanion(id catalog.EntityID) tea.Cmd {
	c := b.ch()
	c.Companions = append(c.Companions, character.Companion{Creature: b.ref(id)})
	cmd := tea.Batch(b.commit(), tui.Status("added "+b.cat().Entity(id).Row.Name))
	co := &c.Companions[len(c.Companions)-1]
	var m body.Monster
	if b.cat().Body(id, &m) != nil {
		return cmd
	}
	if m.SummonedBySpellLevel > 0 {
		return tea.Batch(cmd, b.askSpellLevel(co, &m))
	}
	return cmd
}

// askSpellLevel asks at which level its spell was cast.
func (b *builder) askSpellLevel(co *character.Companion, m *body.Monster) tea.Cmd {
	least := m.SummonedBySpellLevel
	b.c.prompt = &linePrompt{title: co.Label() + ": spell cast at level", text: strconv.Itoa(max(co.Level, least)), help: fmt.Sprintf("%d to 9", least),
		then: func(s string) tea.Cmd {
			n, err := strconv.Atoi(s)
			if err != nil || n < least || n > 9 {
				return tui.Status(fmt.Sprintf("a level from %d to 9", least))
			}
			co.Level = n
			return b.commit()
		}}
	return nil
}

// friendRows are the tracker's lines for companions.
func (c *Characters) friendRows(add func(playRow)) {
	head := "Companions"
	for _, x := range c.sheet.Companions {
		value := "HP unknown"
		if x.MaxHP > 0 {
			value = fmt.Sprintf("%d/%d", x.Left(), x.MaxHP)
			if x.TempHP > 0 {
				value += fmt.Sprintf(" +%d", x.TempHP)
			}
		}
		label := x.Label()
		if x.AC != "" {
			label += ", AC " + x.AC
		}
		if len(x.Conditions) > 0 {
			var names []string
			for _, r := range x.Conditions {
				names = append(names, character.RefName(r))
			}
			label += ": " + strings.Join(names, ", ")
		}
		add(playRow{head: head, label: label, value: value, friend: x, use: func(n int) {
			if n > 0 {
				x.Hurt(n)
			} else {
				x.Heal(-n)
			}
		}})
		head = ""
	}
	add(playRow{head: head, label: "Add a companion…", add: true})
}

// friendKey handles the keys that are about the companion the tracker is
// on; ok is false for the others.
func (c *Characters) friendKey(s string, x *character.CompanionSheet) (cmd tea.Cmd, ok bool) {
	known := func(do func()) (tea.Cmd, bool) {
		if x.MaxHP == 0 {
			return tui.Status("set its hit points first: ctrl+e, Companions, h"), true
		}
		do()
		return nil, true
	}
	switch s {
	case "enter":
		if x.Ref == nil {
			return tui.Status(x.Label() + " has no stat block in your packs"), true
		}
		return tui.Follow(*x.Ref), true
	case "-":
		return known(func() { c.ask(x.Label()+": damage taken", "", x.Hurt) })
	case "+", "=":
		return known(func() { c.ask(x.Label()+": hit points healed", "", x.Heal) })
	case "t":
		c.ask(x.Label()+": temporary hit points", "They don't add up: this replaces what's there.", func(n int) { x.TempHP = n })
		return nil, true
	case "r":
		if x.Ref == nil {
			return tui.Status(x.Label() + " has no stat block in your packs"), true
		}
		more := character.Creature{}
		if id, ok := c.env.Catalog.Resolve(*x.Ref); ok {
			more = c.env.creatureOf(id, x.Body)
			more.Lair = nil
		}
		rolls := c.sheet.CompanionRolls(x, more)
		c.roller = (&roller{title: "Roll for " + x.Label(), log: &c.env.rolls, tell: c.tell,
			list: func() []character.Roll { return rolls }}).open()
		return nil, true
	case "c":
		c.conditions(x.Label()+": conditions", &x.Conditions)
		return nil, true
	}
	return nil, false
}
