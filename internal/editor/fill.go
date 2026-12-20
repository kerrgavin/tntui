package editor

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// Filling encounters while browsing (T90): monsters are added from their
// own screen, and a table's row becomes an encounter's form.

// fill is the encounter monsters go in until another is chosen, or the app
// is closed.
type fill struct {
	path  string // its pack's file
	ref   model.Ref
	saved bool // added to before: its pack has been backed up
}

const noPack = "no unlocked homebrew pack to put it in: :new pack creates one"

// AddMonster adds one of monster id to the encounter being filled. It asks
// which the first time, and whenever choose is set.
func (ed *Editor) AddMonster(id catalog.EntityID, choose bool) tea.Cmd {
	row := &ed.cat.Entity(id).Row
	if row.Kind != model.KindMonster {
		return tui.Status(row.Name + " is a template, not a creature: it can't go in an encounter")
	}
	return ed.addToEncounter(addition{name: row.Name, xp: true, apply: func(b *body.Encounter) string {
		return row.Name + " added to " + b.Name + " (" + ed.addCreature(b, id, row.Ref()) + ")"
	}}, choose)
}

// AddTreasure adds text to the treasure notes of the encounter being
// filled (T96): an item's link, or a loot table's row. name is what the
// question and the status line call it.
func (ed *Editor) AddTreasure(name, text string, choose bool) tea.Cmd {
	return ed.addToEncounter(addition{name: name, apply: func(b *body.Encounter) string {
		b.Treasure = append(b.Treasure, entries.Text(text))
		return name + " added to " + b.Name + "'s treasure"
	}}, choose)
}

// addition is what goes in an encounter: apply puts it in and says what
// it did.
type addition struct {
	name  string
	xp    bool // the status line gives the encounter's XP after
	apply func(b *body.Encounter) string
}

// addToEncounter adds to the encounter being filled. It asks which the
// first time, and whenever choose is set.
func (ed *Editor) addToEncounter(a addition, choose bool) tea.Cmd {
	if len(ed.homebrewPacks()) == 0 {
		return tui.Status(noPack)
	}
	if ed.fill != nil && !choose {
		return ed.addTo(a)
	}
	ed.chooseEncounter(a)
	return nil
}

// chooseEncounter asks which encounter a goes in, or for the name of a new
// one.
func (ed *Editor) chooseEncounter(a addition) {
	var opts []schema.Option
	fills := map[string]fill{}
	for i := range ed.cat.Entities {
		eid := catalog.EntityID(i)
		e := ed.cat.Entity(eid)
		if e.Row.Kind != model.KindEncounter || !ed.editable(eid) {
			continue
		}
		label := e.Row.Name
		var b body.Encounter
		if ed.cat.Body(eid, &b) == nil && b.Location != "" {
			label += " · " + b.Location
		}
		ref := e.Row.Ref()
		opts = append(opts, schema.Option{Value: ref.String(), Label: label + " (" + e.Pack.Manifest.ID + ")"})
		fills[ref.String()] = fill{path: e.Pack.Path, ref: ref}
	}
	slices.SortStableFunc(opts, func(a, b schema.Option) int {
		return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
	p := newPicker("Add "+a.name+" to which encounter? Type a name for a new one.", opts, false, true)
	p.adds = "New encounter: "
	p.none = "no encounters yet: type a name for one"
	if ed.fill != nil {
		p.cur = max(slices.IndexFunc(opts, func(o schema.Option) bool { return o.Value == ed.fill.ref.String() }), 0)
	}
	p.onChoose = func(v []string) tea.Cmd {
		if f, ok := fills[v[0]]; ok {
			ed.fill = &f
			return ed.addTo(a)
		}
		return ed.nameEncounter(v[0], a)
	}
	ed.chooser = p
}

// nameEncounter makes an encounter called name with a in it, in the only
// homebrew pack or the one chosen.
func (ed *Editor) nameEncounter(name string, a addition) tea.Cmd {
	packs := ed.homebrewPacks()
	in := func(p *catalog.Pack) tea.Cmd {
		ed.lastPack = p.Manifest.ID
		ed.fill = &fill{path: p.Path, ref: model.Ref{Kind: model.KindEncounter, Name: name, Source: p.Manifest.Sources[0].ID}}
		return ed.addTo(a)
	}
	if len(packs) == 1 {
		return in(packs[0])
	}
	opts, cur := ed.packOptions(packs)
	ed.chooser = newPicker(name+" goes in which pack?", opts, false, false)
	ed.chooser.cur = cur
	ed.chooser.onChoose = func(v []string) tea.Cmd { return in(packNamed(packs, v[0])) }
	return nil
}

// packOptions lists packs to choose from; cur is the last one used.
func (ed *Editor) packOptions(packs []*catalog.Pack) (opts []schema.Option, cur int) {
	for i, p := range packs {
		opts = append(opts, schema.Option{Value: p.Manifest.ID, Label: packLabel(p)})
		if p.Manifest.ID == ed.lastPack {
			cur = i
		}
	}
	return opts, cur
}

func packNamed(packs []*catalog.Pack, id string) *catalog.Pack {
	return packs[slices.IndexFunc(packs, func(p *catalog.Pack) bool { return p.Manifest.ID == id })]
}

// Choosing reports whether a question is up over another screen; that
// screen passes its keys to ChooserKey and draws Chooser over its panes.
func (ed *Editor) Choosing() bool { return ed.chooser != nil }

// ChooserKey handles a key for the question.
func (ed *Editor) ChooserKey(k tea.KeyPressMsg) tea.Cmd {
	p := ed.chooser
	values, state := p.key(k)
	if state == picking {
		return nil
	}
	ed.chooser = nil
	if state == pickLeft {
		return nil
	}
	return p.onChoose(values) // which may ask the next
}

// Chooser draws the question; "" when there's none.
func (ed *Editor) Chooser(w, h int) string {
	if ed.chooser == nil {
		return ""
	}
	return boxStyle.Render(ed.chooser.view(min(w-6, 80), h-4))
}

// addTo adds a to the encounter in ed.fill, making it if it's new, and
// saves. It works from the file rather than the catalog, which may not
// have caught up with the last key.
func (ed *Editor) addTo(a addition) tea.Cmd {
	f := ed.fill
	failed := func(why string) tea.Cmd {
		ed.fill = nil // ask again next time
		return tui.Status("not added to " + f.ref.Name + ": " + why)
	}
	p, err := store.Open(f.path)
	if err != nil {
		return failed(err.Error())
	}
	source := model.EditionUnknown
	for _, s := range p.Manifest.Sources {
		if s.ID == f.ref.Source {
			source = s.Edition
		}
	}
	e, found, err := p.Get(f.ref)
	if err != nil {
		return failed(err.Error())
	}
	var b *body.Encounter
	switch {
	case found:
		b, _ = e.Body.(*body.Encounter)
		if b == nil {
			return failed("it can't be read")
		}
	case f.saved: // renamed or deleted since
		return failed("it's no longer in " + filepath.Base(f.path) + "; press the key again to choose another")
	default:
		b = &body.Encounter{Name: f.ref.Name, Source: f.ref.Source, Characters: encounter.DefaultCharacters}
		e = store.Entity{Row: pack.IndexRow{Kind: model.KindEncounter, Name: f.ref.Name, Source: f.ref.Source, Edition: source}}
	}
	text := a.apply(b)
	e.Body = b
	if err := p.Put(e); err != nil {
		return failed(err.Error())
	}
	if err := p.Save(store.Options{Resolve: ed.resolve, KeepBackups: f.saved}); err != nil {
		return failed(err.Error())
	}
	if a.xp {
		info := ed.encounterMonsters().Info(b, source)
		text += " · " + thousands(float64(info.XP)) + " XP"
		if r := info.Rating(b); r != "" {
			text += ", " + r
		}
	}
	if !f.saved {
		text += " · A chooses another"
	}
	ed.fill = &fill{path: f.path, ref: f.ref, saved: true}
	return func() tea.Msg {
		return tui.ReloadMsg{Changed: []string{filepath.Base(f.path)}, Then: tui.StatusMsg(text)}
	}
}

// addCreature adds one of monster id to b, to those of the same printing
// if there are any, and returns how many that makes.
func (ed *Editor) addCreature(b *body.Encounter, id catalog.EntityID, ref model.Ref) string {
	for i := range b.Creatures {
		c := &b.Creatures[i]
		r := c.Monster
		r.Kind = model.KindMonster
		if got, ok := ed.cat.Resolve(r); ok && got == id {
			c.Count = encounter.AddOne(c.Count)
			return c.Count
		}
	}
	b.Creatures = append(b.Creatures, body.EncounterCreature{Monster: ref})
	return "1"
}

// NewEncounter opens the form of a new encounter starting from e, made
// from a table's row (T90), in the only homebrew pack or the one chosen.
// rules are the table's. The creatures at the indexes in guessed had no
// number in its text, and say so.
func (ed *Editor) NewEncounter(e *body.Encounter, rules model.Edition, guessed []int, from string) tea.Cmd {
	packs := ed.homebrewPacks()
	in := func(p *catalog.Pack) tea.Cmd {
		src := p.Manifest.Sources[0]
		ed.lastPack = p.Manifest.ID
		e.Source = src.ID
		if rules != model.EditionUnknown && rules != src.Edition {
			e.Rules = rules.Label()
		}
		name := e.Name
		for n := 2; ; n++ {
			if _, taken := ed.cat.Resolve(model.Ref{Kind: model.KindEncounter, Name: e.Name, Source: src.ID}); !taken {
				break
			}
			e.Name = name + " " + strconv.Itoa(n)
		}
		t := &entityTarget{kind: model.KindEncounter, spec: kinds[model.KindEncounter], path: p.Path, packID: p.Manifest.ID,
			source: src.ID, edition: src.Edition, b: e, guessed: map[string]bool{}}
		var names []string
		for _, i := range guessed {
			t.guessed[e.Creatures[i].Monster.Key()] = true
			names = append(names, e.Creatures[i].Monster.Name)
		}
		cmd := ed.start(t, from, nil)
		if len(names) > 0 {
			cmd = tea.Batch(cmd, tui.Status("the table doesn't say how many: "+strings.Join(names, ", ")))
		}
		return cmd
	}
	switch len(packs) {
	case 0:
		return tui.Status(noPack)
	case 1:
		return in(packs[0])
	}
	opts, cur := ed.packOptions(packs)
	ed.chooser = newPicker("New encounter in which pack?", opts, false, false)
	ed.chooser.cur = cur
	ed.chooser.onChoose = func(v []string) tea.Cmd { return in(packNamed(packs, v[0])) }
	return nil
}
