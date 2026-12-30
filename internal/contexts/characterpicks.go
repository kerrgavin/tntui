package contexts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/tui"
)

// What a character has is always listed, first and whole: a choice made
// from the other edition, a book turned off since or one not loaded is
// still the character's, and has to be seen to be counted or removed.

const notLoaded = "not loaded"

// resolve finds what a reference in the file names.
func (b *builder) resolve(k model.Kind, ref string) (catalog.EntityID, bool) {
	r, err := model.ParseRef(k, ref)
	if err != nil {
		return 0, false
	}
	return b.cat().Resolve(r)
}

// chosenRow is a row for something the character has.
func (b *builder) chosenRow(k model.Kind, ref string, note string) buildRow {
	r := buildRow{top: true, cells: []string{markOn, character.RefName(ref), note, notLoaded}}
	if id, ok := b.resolve(k, ref); ok {
		r.id, r.has = id, true
		r.cells[3] = b.badge(id)
	}
	return r
}

// chosen lists what's in refs, one row each. in, if set, picks which.
func (b *builder) chosen(k model.Kind, refs *[]string, note func(ref string) string, in func(ref string) bool) []buildRow {
	var out []buildRow
	for i, ref := range *refs {
		if in != nil && !in(ref) {
			continue
		}
		t := ""
		if note != nil {
			t = note(ref)
		}
		r := b.chosenRow(k, ref, t)
		drop := func() tea.Cmd { *refs = slices.Delete(*refs, i, i+1); return b.commit() }
		r.pick = drop
		r.keys = map[string]func() tea.Cmd{"x": drop,
			"+": func() tea.Cmd { *refs = slices.Insert(*refs, i, ref); return b.commit() }}
		out = append(out, r)
	}
	return out
}

// under puts a heading over rows.
func under(head string, rows []buildRow) []buildRow {
	if len(rows) > 0 {
		rows[0].head = head
	}
	return rows
}

// withNow puts a step's single answer first when the list below lacks it.
func (b *builder) withNow(k model.Kind, now string, rows []buildRow, clear func()) []buildRow {
	if now == "" || slices.ContainsFunc(rows, func(r buildRow) bool { return r.cells[0] == markOn }) {
		return rows
	}
	r := b.chosenRow(k, now, "")
	r.cells = []string{markOn, r.cells[1], r.cells[3]}
	r.pick = func() tea.Cmd { return nil }
	r.keys = map[string]func() tea.Cmd{"x": func() tea.Cmd { clear(); return b.commit() }}
	if len(rows) > 0 && rows[0].head == "" {
		rows[0].head = "Or choose from"
	}
	return append(under("Chosen", []buildRow{r}), rows...)
}

func have(b character.Budget) string { return fmt.Sprintf("%d of %d", b.Have, b.Want) }

func featCategory(b *builder, id catalog.EntityID) string {
	if v := b.cat().Entity(id).Row.Facet("category"); len(v) > 0 && v[0] != "other" {
		return v[0]
	}
	return ""
}

func featHelp(b *builder) string {
	styles, origin, levels := b.sheet().FeatBudgets(b.cat())
	var out []string
	if origin.Want > 0 {
		out = append(out, "From its origin: "+have(origin)+".")
	}
	if styles.Want > 0 {
		out = append(out, "Fighting style: "+have(styles)+".")
	}
	if levels.Want > 0 {
		out = append(out, "Ability score improvements: "+have(levels)+" used, each on a feat here or +2 under Abilities.")
	}
	return strings.Join(append(out, "A feat's own ability increase goes in the Levels column under Abilities."), " ")
}

func featRows(b *builder) []buildRow {
	c := b.ch()
	from := func(ref string) string {
		_, given := b.backgroundGives(c.Background)
		if slices.Contains(given, ref) {
			return "backgr."
		}
		if id, ok := b.resolve(model.KindFeat, ref); ok {
			return featCategory(b, id)
		}
		return ""
	}
	out := under("Chosen", b.chosen(model.KindFeat, &c.Feats, from, nil))
	ids := b.options(model.KindFeat)
	order := func(id catalog.EntityID) int {
		return slices.Index([]string{"origin", "general", "fighting style", "epic boon"}, featCategory(b, id)) & 7 // unknown last
	}
	slices.SortStableFunc(ids, func(x, y catalog.EntityID) int { return order(x) - order(y) })
	rows := b.toggles(model.KindFeat, ids, &c.Feats, func(id catalog.EntityID) string { return featCategory(b, id) })
	last := "-"
	for i, id := range ids {
		if g := featCategory(b, id); g != last && order(id) != order(ids[max(i-1, 0)]) || i == 0 {
			last = g
			switch {
			case order(id) != 7:
				rows[i].head = strings.ToUpper(g[:1]) + g[1:] + " feats"
			case i == 0:
				rows[i].head = "Feats"
			default:
				rows[i].head = "Other feats"
			}
		}
	}
	return append(out, rows...)
}

func optionRows(b *builder) []buildRow {
	c, cat := b.ch(), b.cat()
	choices := c.OptionChoices(cat)
	of := func(o character.OptionChoice, id catalog.EntityID) bool {
		return slices.ContainsFunc(o.Types, func(t string) bool { return b.facetHas(id, "ftype", strings.ToLower(t)) })
	}
	var out []buildRow
	for _, o := range choices {
		mine := b.chosen(model.KindOptionalFeature, &c.Options, nil, func(ref string) bool {
			id, ok := b.resolve(model.KindOptionalFeature, ref)
			return ok && of(o, id)
		})
		out = append(out, under(fmt.Sprintf("%s: %d of %d chosen", o.Name, len(mine), o.Known), mine)...)
	}
	// Those of no choice the character has now: another class's, or from a
	// book that isn't loaded.
	out = append(out, under("Not from this class or level: space removes", b.chosen(model.KindOptionalFeature, &c.Options, nil, func(ref string) bool {
		id, ok := b.resolve(model.KindOptionalFeature, ref)
		return !ok || !slices.ContainsFunc(choices, func(o character.OptionChoice) bool { return of(o, id) })
	}))...)
	all := b.options(model.KindOptionalFeature)
	for _, o := range choices {
		var ids []catalog.EntityID
		for _, id := range all {
			if lv := cat.Entity(id).Row.Facet("level"); len(lv) > 0 && atoi(lv[0]) > o.Level {
				continue
			}
			if of(o, id) {
				ids = append(ids, id)
			}
		}
		rows := b.toggles(model.KindOptionalFeature, ids, &c.Options, nil)
		head := "Choose from"
		if n := c.CountOptions(cat, o.Types); n == 0 || len(choices) > 1 {
			head = fmt.Sprintf("%s: %d of %d", o.Name, n, o.Known)
		}
		out = append(out, under(head, rows)...)
	}
	return out
}

// ---- Equipment

// gearSorts are what the equipment list can be cut down to with f.
var gearSorts = []string{"everything", "armor", "weapons", "other gear", "magic items"}

// gearSort is an entry's place in gearSorts, magic or not.
func (b *builder) gearSort(id catalog.EntityID) int {
	for _, t := range b.cat().Entity(id).Row.Facet("type") {
		switch {
		case strings.HasSuffix(t, "armor") || t == "shield":
			return 1
		case strings.HasSuffix(t, "weapon"):
			return 2
		}
	}
	return 3
}

func (b *builder) rarity(id catalog.EntityID) string {
	if v := b.cat().Entity(id).Row.Facet("rarity"); len(v) > 0 && v[0] != "none" {
		return v[0]
	}
	return ""
}

// carried lists the equipment of a sort (0 for all of it) under headings.
func (b *builder) carried(only int) []buildRow {
	c := b.ch()
	var out []buildRow
	for sort := 1; sort <= 3; sort++ {
		if only != 0 && only != sort {
			continue
		}
		var rows []buildRow
		for i := range c.Equipment {
			it := &c.Equipment[i]
			id, ok := b.resolve(model.KindItem, it.Item)
			at := 3
			if ok {
				at = b.gearSort(id)
			}
			if at != sort {
				continue
			}
			var note string
			if it.Quantity() > 1 {
				note = "×" + strconv.Itoa(it.Count)
			}
			state := ""
			switch {
			case it.Attuned:
				state = "attuned"
			case it.Equipped:
				state = "equipped"
			}
			r := buildRow{id: id, has: ok, top: true, stays: true, cells: []string{mark(it.Equipped), it.Label(), note, state},
				pick: func() tea.Cmd { it.Equipped = !it.Equipped; return b.commit() }}
			r.keys = map[string]func() tea.Cmd{
				"x": func() tea.Cmd { c.Equipment = slices.Delete(c.Equipment, i, i+1); return b.commit() },
				"t": func() tea.Cmd { it.Attuned = !it.Attuned; return b.commit() },
				"+": func() tea.Cmd { it.Count = it.Quantity() + 1; return b.commit() },
				"-": func() tea.Cmd {
					if it.Quantity() == 1 {
						return tui.Status("x removes it")
					}
					if it.Count--; it.Count == 1 {
						it.Count = 0
					}
					return b.commit()
				},
			}
			rows = append(rows, r)
		}
		out = append(out, under("Carried: "+gearSorts[sort], rows)...)
	}
	return out
}

func equipmentHelp(b *builder) string {
	t := "/ finds something to add; f shows only " + gearSorts[(b.sort+1)%len(gearSorts)] + "."
	if b.sort > 0 {
		t = "Showing " + gearSorts[b.sort] + ". " + t
	}
	return t + " Armor and weapons count while they're equipped (●)."
}

// carry adds n of an item to the equipment, with a name of its own if it
// has one. It's worn or wielded at once, unless a suit or shield is already.
func (b *builder) carry(id catalog.EntityID, n int, name string) (equipped bool) {
	c, ref := b.ch(), b.ref(id)
	if i := slices.IndexFunc(c.Equipment, func(it character.Item) bool { return it.Item == ref && it.Name == name }); i >= 0 {
		c.Equipment[i].Count = c.Equipment[i].Quantity() + n
		return c.Equipment[i].Equipped
	}
	it := character.Item{Item: ref, Name: name}
	if n > 1 {
		it.Count = n
	}
	switch b.gearSort(id) {
	case 1:
		shield := b.facetHas(id, "type", "shield")
		it.Equipped = !slices.ContainsFunc(c.Equipment, func(x character.Item) bool {
			o, ok := b.resolve(model.KindItem, x.Item)
			return ok && x.Equipped && b.gearSort(o) == 1 && b.facetHas(o, "type", "shield") == shield
		})
	case 2:
		it.Equipped = true
	}
	c.Equipment = append(c.Equipment, it)
	return it.Equipped
}

func equipmentRows(b *builder) []buildRow {
	c, cat := b.ch(), b.cat()
	only := b.sort
	if only == 4 {
		only = 0
	}
	var out []buildRow
	if b.sort == 0 {
		out = b.startRows()
	}
	out = append(out, b.carried(only)...)
	out = append(out, buildRow{head: "Add", cells: []string{"+", "Something not in the books…"}, pick: func() tea.Cmd {
		b.c.prompt = &linePrompt{title: "Item", then: func(s string) tea.Cmd {
			if s == "" {
				return nil
			}
			c.Equipment = append(c.Equipment, character.Item{Name: s})
			return b.commit()
		}}
		return nil
	}})
	ids := slices.DeleteFunc(b.options(model.KindBaseItem, model.KindItem), func(id catalog.EntityID) bool {
		return only > 0 && b.gearSort(id) != only || b.sort == 4 && b.rarity(id) == ""
	})
	slices.SortStableFunc(ids, func(x, y catalog.EntityID) int { // mundane gear first
		return int(cat.Entity(y).Row.Kind) - int(cat.Entity(x).Row.Kind)
	})
	for _, id := range ids {
		row := &cat.Entity(id).Row
		out = append(out, buildRow{id: id, has: true, cells: []string{"+", row.Name, b.rarity(id), b.badge(id)}, pick: func() tea.Cmd {
			ref := b.ref(id)
			if i := slices.IndexFunc(c.Equipment, func(it character.Item) bool { return it.Item == ref }); i >= 0 {
				c.Equipment[i].Count = c.Equipment[i].Quantity() + 1
				return tea.Batch(b.commit(), tui.Status(fmt.Sprintf("%s: %d now", row.Name, c.Equipment[i].Count)))
			}
			t := "added " + row.Name
			if b.carry(id, 1, "") {
				t += ", equipped"
			}
			return tea.Batch(b.commit(), tui.Status(t))
		}})
	}
	return out
}

// inUse names the equipment of a sort that's equipped, and how many more
// are only carried.
func (b *builder) inUse(sort int) string {
	var on []string
	off := 0
	for _, it := range b.ch().Equipment {
		if id, ok := b.resolve(model.KindItem, it.Item); !ok || b.gearSort(id) != sort {
			continue
		}
		if it.Equipped {
			on = append(on, it.Label())
		} else {
			off++
		}
	}
	switch t := strings.Join(on, ", "); {
	case off == 0:
		return t
	case t == "":
		return fmt.Sprintf("none equipped, %d carried", off)
	default:
		return fmt.Sprintf("%s, %d more carried", t, off)
	}
}

// ---- Proficiencies

// open shows a list of its own in place of the step's; esc comes back.
func (b *builder) open(st buildStep) tea.Cmd {
	b.sub, b.subFrom = &st, b.choices.Cursor
	b.filter, b.rows, b.choices.Cursor = "", nil, 0
	b.pager.Top()
	return nil
}

func (b *builder) closeSub() {
	b.sub, b.filter, b.rows = nil, "", nil
	b.load()
	b.moveTo(b.subFrom)
}

const pickHint = "space on/off · / searches · esc back"

// gearList is the equipment of a sort, to equip.
func gearList(title string, sort int) buildStep {
	return buildStep{key: "gear", title: title, hint: "space equips ● · t attune · x remove · esc back", value: func(*builder) string { return "" },
		help: func(b *builder) string {
			if len(b.carried(sort)) == 0 {
				return "None is carried yet: add it here, or in the Equipment step."
			}
			return "What's equipped counts on the sheet."
		},
		rows: func(b *builder) []buildRow {
			return append(b.carried(sort), buildRow{head: "Add", cells: []string{"+", "Find " + gearSorts[sort] + " to add…"}, pick: func() tea.Cmd {
				b.sort = sort
				for i, s := range buildSteps {
					if s.key == "equipment" {
						b.goTo(i)
					}
				}
				return nil
			}})
		}}
}

// proficiencyList turns names on and off in a list of the character's.
// given are what it has from elsewhere, which can't be turned off.
func proficiencyList(title string, given func(b *builder) []string, list *[]string, from func(b *builder) []buildRow) buildStep {
	return buildStep{key: "proficiency", title: title, hint: pickHint, value: func(*builder) string { return "" }, help: noHelp,
		rows: func(b *builder) []buildRow {
			var out []buildRow
			for _, g := range given(b) {
				out = append(out, buildRow{top: true, stays: true, cells: []string{markOn, g}})
			}
			out = under("From its class, species and features", out)
			names := from(b)
			drop := func(v string) func() tea.Cmd {
				return func() tea.Cmd { *list = without(*list, v); return b.commit() }
			}
			var own []buildRow
			for _, v := range *list {
				own = append(own, buildRow{top: true, cells: []string{markOn, v}, pick: drop(v), keys: map[string]func() tea.Cmd{"x": drop(v)}})
			}
			out = append(out, under("Chosen", own)...)
			var rows []buildRow
			for _, r := range names {
				name := r.cells[1]
				on := slices.ContainsFunc(*list, func(s string) bool { return strings.EqualFold(s, name) })
				r.cells[0] = mark(on)
				if r.pick = drop(name); !on {
					r.pick = func() tea.Cmd { *list = append(*list, name); return b.commit() }
				}
				rows = append(rows, r)
			}
			rows = append(rows, buildRow{cells: []string{"+", "Something else…"}, pick: func() tea.Cmd {
				b.c.prompt = &linePrompt{title: title, then: func(s string) tea.Cmd {
					if s == "" || slices.ContainsFunc(*list, func(v string) bool { return strings.EqualFold(v, s) }) {
						return nil
					}
					*list = append(*list, s)
					return b.commit()
				}}
				return nil
			}})
			return append(out, under("Choose from", rows)...)
		}}
}

func plainRows(names ...string) func(*builder) []buildRow {
	return func(*builder) []buildRow {
		var out []buildRow
		for _, n := range names {
			out = append(out, buildRow{cells: []string{"", n}})
		}
		return out
	}
}

// languages are the standard and rare ones.
var languages = []string{"Common", "Common Sign Language", "Draconic", "Dwarvish", "Elvish", "Giant", "Gnomish", "Goblin", "Halfling", "Orc",
	"Abyssal", "Celestial", "Deep Speech", "Druidic", "Infernal", "Primordial", "Sylvan", "Thieves' Cant", "Undercommon"}

// mundane lists base items and gear of some types, by name.
func (b *builder) mundane(types ...string) []buildRow {
	var out []buildRow
	for _, id := range b.options(model.KindBaseItem, model.KindItem) {
		if b.rarity(id) == "" && slices.ContainsFunc(types, func(t string) bool { return b.facetHas(id, "type", t) }) {
			out = append(out, buildRow{id: id, has: true, cells: []string{"", b.cat().Entity(id).Row.Name, "", b.badge(id)}})
		}
	}
	return out
}

func weaponRows(b *builder) []buildRow {
	return append(plainRows("Simple weapons", "Martial weapons")(b), slices.DeleteFunc(b.mundane("simple weapon", "martial weapon"), func(r buildRow) bool {
		return b.cat().Entity(r.id).Row.Kind != model.KindBaseItem
	})...)
}

func toolRows(b *builder) []buildRow {
	return b.mundane("artisan's tools", "tool", "gaming set", "instrument")
}

// given are the proficiencies on the sheet that aren't in the character's
// own list.
func given(all func(s *character.Sheet) []string, own *[]string) func(b *builder) []string {
	return func(b *builder) []string {
		return slices.DeleteFunc(slices.Clone(all(b.sheet())), func(s string) bool { return slices.Contains(*own, s) })
	}
}

func saveList(b *builder) buildStep {
	return buildStep{key: "proficiency", title: "Saving throws", hint: "space on/off · esc back", value: func(*builder) string { return "" },
		help: func(*builder) string { return "Those of its class are set for you." },
		rows: func(b *builder) []buildRow {
			c := b.ch()
			var class []int
			if _, cb := b.firstClass(); cb != nil {
				class = character.ReadClass(cb, true).Saves
			}
			var out []buildRow
			for i, name := range character.AbilityNames {
				key := character.Abilities[i]
				r := buildRow{cells: []string{mark(b.sheet().Saves[i].Prof > 0), name, "", ""}}
				if from := b.sheet().Saves[i].From; from != "" {
					r.cells[2] = "given"
				} else if slices.Contains(class, i) {
					r.cells[2] = "class"
				} else {
					r.pick = func() tea.Cmd {
						if slices.Contains(c.Saves, key) {
							c.Saves = without(c.Saves, key)
						} else {
							c.Saves = append(c.Saves, key)
						}
						return b.commit()
					}
				}
				out = append(out, r)
			}
			return out
		}}
}

// ---- Rules

// toEdition points what the character has at its printing in the rules now
// chosen, where there is one.
func (b *builder) toEdition() {
	c, cat := b.ch(), b.cat()
	byGroup := map[model.Kind]map[catalog.GroupID]catalog.EntityID{}
	move := func(k model.Kind, ref *string) {
		id, ok := b.resolve(k, *ref)
		if !ok {
			return
		}
		if byGroup[k] == nil {
			byGroup[k] = map[catalog.GroupID]catalog.EntityID{}
			kinds := []model.Kind{k}
			if k == model.KindItem {
				kinds = append(kinds, model.KindBaseItem)
			}
			for _, x := range b.c.env.optionsFor(c.Edition(), false, kinds...) {
				byGroup[k][cat.GroupOf(x)] = x
			}
		}
		if to, ok := byGroup[k][cat.GroupOf(id)]; ok {
			*ref = b.ref(to)
		}
	}
	move(model.KindSpecies, &c.Species)
	move(model.KindBackground, &c.Background)
	for i := range c.Classes {
		cl := &c.Classes[i]
		// The subclass is found through its class, so it moves with it.
		sub, had := cl.SubclassRef()
		old, found := cat.Resolve(sub)
		move(model.KindClass, &cl.Class)
		if !had || !found {
			continue
		}
		class, ok := b.resolve(model.KindClass, cl.Class)
		if !ok {
			continue
		}
		best, any := catalog.EntityID(0), false
		for j := range cat.Entities {
			id := catalog.EntityID(j)
			row := &cat.Entities[j].Row
			if row.Kind != model.KindSubclass || len(row.Parents) == 0 || cat.GroupOf(id) != cat.GroupOf(old) || !cat.SourceEnabled(row.Source) {
				continue
			}
			if p, ok := cat.Resolve(row.Parents[0]); ok && p == class && (!any || cat.Prefer(id, best)) {
				best, any = id, true
			}
		}
		if any {
			cl.Subclass = b.ref(best)
		}
	}
	for i := range c.Feats {
		move(model.KindFeat, &c.Feats[i])
	}
	for i := range c.Options {
		move(model.KindOptionalFeature, &c.Options[i])
	}
	for i := range c.Spells {
		move(model.KindSpell, &c.Spells[i].Spell)
	}
	for i := range c.Equipment {
		move(model.KindItem, &c.Equipment[i].Item)
	}
	for i := range c.Companions {
		move(model.KindMonster, &c.Companions[i].Creature)
	}
}

// gains are the features its first class and subclass give at its level now.
func (b *builder) gains() string {
	cl, _ := b.firstClass()
	var out []string
	for _, f := range b.sheet().Features {
		if f.Level == cl.Level && f.Level > 0 {
			out = append(out, f.Name)
		}
	}
	return strings.Join(out, ", ")
}

// speciesSkills are the skills the species gives outright.
func (b *builder) speciesSkills(ref string) []string { return character.SpeciesSkills(b.cat(), ref) }
