package contexts

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/effect"
	"tntui/internal/model"
)

// The Features step: what the character's features let the player pick,
// as their effects say (character.Choice).

func featureHelp(b *builder) string {
	if len(b.sheet().Choices) == 0 {
		return "Nothing to pick at this level. What a feature lets you choose shows up here; skills, spells and invocations have their own steps."
	}
	return "What its features let you pick. Skills, spells and invocations have their own steps."
}

func featureValue(b *builder) string {
	var out []string
	for _, ch := range b.sheet().Choices {
		out = append(out, ch.Picked...)
	}
	return strings.Join(out, ", ")
}

func featureRows(b *builder) []buildRow {
	c := b.ch()
	var out []buildRow
	for _, ch := range b.sheet().Choices {
		head := ch.Name
		if ch.Level > 0 {
			head += fmt.Sprintf(" (level %d)", ch.Level)
		}
		head += fmt.Sprintf(": %d of %d", len(ch.Picked), ch.Count)
		switch ch.What {
		case effect.Score, effect.ScoreSave:
			head += ", an ability to increase"
		case effect.Resistance:
			head += ", a damage type to resist"
		case effect.Weapon:
			head += ", which weapon"
			if len(ch.From) == 0 {
				head += "? Equip one it can be"
			}
		}
		var rows []buildRow
		for _, r := range b.pickable(ch) {
			name := r.cells[1]
			val := name
			if ofAbility(ch) {
				val = character.Abilities[slices.Index(character.AbilityNames[:], name)]
			}
			r.cells[0] = mark(slices.Contains(ch.Picked, val))
			if ch.Assumed == name {
				r.cells[0], r.cells[2] = markHalf, "used now"
			}
			r.pick = func() tea.Cmd { c.Pick(ch, val); return b.commit() }
			rows = append(rows, r)
		}
		// Picked, but not on offer: say, a weapon put away since.
		var gone []buildRow
		for _, p := range ch.Picked {
			if !slices.ContainsFunc(rows, func(r buildRow) bool { return r.cells[0] == markOn && (r.cells[1] == p || ofAbility(ch)) }) {
				gone = append(gone, buildRow{cells: []string{markOn, p, "not here now", ""}, pick: func() tea.Cmd { c.Pick(ch, p); return b.commit() }})
			}
		}
		rows = append(gone, rows...)
		if len(rows) == 0 {
			rows = []buildRow{{cells: []string{"", "nothing to pick from yet"}}}
		}
		out = append(out, under(head, rows)...)
	}
	var old []buildRow
	for _, id := range b.sheet().Unused() {
		_, name, _ := strings.Cut(id, "/")
		old = append(old, buildRow{top: true, stays: true, cells: []string{markOn, name + ": " + strings.Join(c.Choices[id], ", ")},
			pick: func() tea.Cmd { c.SetChoice(id, nil); return b.commit() }})
	}
	return append(out, under("Not from this class or level: space removes", old)...)
}

// ofAbility reports whether a choice is of an ability, kept by its code.
func ofAbility(ch *character.Choice) bool {
	return ch.What == effect.Save || ch.What == effect.Score || ch.What == effect.ScoreSave
}

// pickable lists what a choice offers.
func (b *builder) pickable(ch *character.Choice) []buildRow {
	named := func(names []string) []buildRow {
		var out []buildRow
		for _, n := range names {
			out = append(out, buildRow{cells: []string{"", n, "", ""}})
		}
		return out
	}
	switch ch.What {
	case effect.Option:
		rows := named(ch.From)
		for i := range rows {
			// The option's own card where it has one, else its feature's.
			_, rest, _ := strings.Cut(ch.Ref.Name, "|")
			r := ch.Ref
			r.Name = rows[i].cells[1] + "|" + rest
			id, ok := b.cat().Resolve(r)
			if !ok {
				id, ok = b.cat().Resolve(ch.Ref)
			}
			rows[i].id, rows[i].has = id, ok
		}
		return rows
	case effect.Weapon:
		rows := named(ch.From)
		for i := range rows {
			for _, it := range b.ch().Equipment {
				if it.Label() == rows[i].cells[1] {
					rows[i].id, rows[i].has = b.resolve(model.KindItem, it.Item)
				}
			}
		}
		return rows
	case effect.Mastery, effect.Training:
		return slices.DeleteFunc(b.mundane("simple weapon", "martial weapon"), func(r buildRow) bool {
			id := r.id
			if b.cat().Entity(id).Row.Kind != model.KindBaseItem {
				return true
			}
			// Mastery is of weapons it's proficient with, training of others.
			return b.sheet().Proficient(b.cat(), id) != (ch.What == effect.Mastery) && !slices.Contains(ch.Picked, r.cells[1])
		})
	case effect.Language:
		if len(ch.From) == 0 {
			return named(languages)
		}
	case effect.Save, effect.Score, effect.ScoreSave:
		var out []string
		for i, a := range character.Abilities {
			if len(ch.From) == 0 || slices.Contains(ch.From, a) {
				out = append(out, character.AbilityNames[i])
			}
		}
		return named(out)
	case effect.SkillTool:
		var out []string
		for _, k := range character.Skills {
			out = append(out, k.Name)
		}
		return append(named(out), toolRows(b)...)
	case effect.Tool:
		if len(ch.From) == 0 {
			return toolRows(b)
		}
		var out []buildRow
		for _, f := range ch.From {
			if rows := b.mundane(f); len(rows) > 0 { // a type of tools
				out = append(out, rows...)
			} else {
				out = append(out, named([]string{f})...)
			}
		}
		return out
	}
	return named(ch.From)
}

// olderSubclass says how the 2024 rules treat a subclass of a 2014 book.
func (b *builder) olderSubclass(cl character.Class, level int) string {
	r, ok := cl.SubclassRef()
	if !ok || b.ch().Rules == "2014" {
		return ""
	}
	var id catalog.EntityID
	if id, ok = b.cat().Resolve(r); !ok {
		return ""
	}
	if src, _ := b.cat().Source(b.cat().Entity(id).Row.Source); src.Edition != model.EditionClassic {
		return ""
	}
	return fmt.Sprintf("%s is from a 2014 book. With the 2024 rules it starts at level %d, and brings its earlier features then.",
		character.RefName(cl.Subclass), level)
}
