package editor

import (
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// Your versions of book entries (T73, PLAN D22). A book's packs are
// locked, so changing its Goblin means a copy in a homebrew pack that names
// the original as the same thing (sameAs). It joins the Goblin's version
// group, as an SRD copy does, and comes first there while "my versions
// first" is on, so lists, links and the encounter tools use it. Rebuilding
// the book packs never touches it.
//
// A new entry based on one (T81) is the same copy without the sameAs: a
// different thing that starts from the original's text.

// offerVersion asks what to make of the book entry id (T73, T81): your
// version of it in a homebrew pack (or, if there is one, editing it), or a
// new entry based on it.
func (ed *Editor) offerVersion(id catalog.EntityID, from string) tea.Cmd {
	e := ed.cat.Entity(id)
	label := kinds[e.Row.Kind].label
	what := "a book"
	if e.Pack.Manifest.Homebrew() {
		what = "imported homebrew"
	}
	packs := ed.homebrewPacks()
	if len(packs) == 0 {
		return tui.Status(e.Pack.Manifest.ID + " is " + what + ": its entries can't be changed. :new pack makes a homebrew pack; then Ctrl-e here makes your own version of " + e.Row.Name + ", or a new " + label + " based on it")
	}
	var mine catalog.EntityID
	hasMine := false
	for _, m := range ed.cat.Group(ed.cat.GroupOf(id)) {
		if me := ed.cat.Entity(m); ed.cat.Mine(m) && !me.Pack.Manifest.IsLocked() && me.Row.Kind == e.Row.Kind {
			mine, hasMine = m, true
			break
		}
	}
	var opts []schema.Option
	cur := 0
	if hasMine {
		opts = append(opts, schema.Option{Value: "edit", Label: "Edit your version, in " + ed.cat.Entity(mine).Pack.Manifest.ID})
	} else if e.Row.Kind != model.KindLegendaryGroup { // a group is shared: only new ones (T83)
		for _, p := range packs {
			if p.Manifest.ID == ed.lastPack {
				cur = len(opts)
			}
			opts = append(opts, schema.Option{Value: "version " + p.Manifest.ID, Label: "Your version, in " + packLabel(p) + ": it stands in for the book's"})
		}
	}
	for _, p := range packs {
		opts = append(opts, schema.Option{Value: "copy " + p.Manifest.ID, Label: "A new " + label + " based on it, in " + packLabel(p)})
	}
	ed.s = &session{t: newPackTarget(), from: from, done: true}
	ed.s.pick = newPicker(e.Row.Name+" is from "+ed.cat.SourceBadge(e.Row.Source)+", "+what+". Make your own version, or a new "+label+" based on it?", opts, false, false)
	ed.s.pick.cur = cur
	ed.s.pick.onChoose = func(v []string) tea.Cmd {
		if v[0] == "edit" {
			return tea.Batch(ed.Edit(mine, from), tui.Status("editing your version of "+e.Row.Name+" in "+ed.cat.Entity(mine).Pack.Manifest.ID))
		}
		what, packID, _ := strings.Cut(v[0], " ")
		for _, p := range packs {
			if p.Manifest.ID == packID {
				if what == "copy" {
					return ed.newCopy(id, p, from)
				}
				return ed.newVersion(id, p, from)
			}
		}
		return nil
	}
	return tui.Open(Name, nil)
}

var copySuffix = regexp.MustCompile(` \(copy( \d+)?\)$`)

func packLabel(p *catalog.Pack) string { return p.Manifest.Name + " (" + p.Manifest.ID + ")" }

// Copy is ":copy": a new entry based on entry id, a book's or your own, in
// a homebrew pack (T81). With several packs it asks which.
func (ed *Editor) Copy(id catalog.EntityID, from string) tea.Cmd {
	e := ed.cat.Entity(id)
	spec, ok := kinds[e.Row.Kind]
	if !ok {
		return tui.Status("copying " + e.Row.Kind.String() + "s comes later; the editor has forms for: " + strings.Join(kindLabels(), ", "))
	}
	packs := ed.homebrewPacks()
	switch len(packs) {
	case 0:
		return tui.Status("no unlocked homebrew pack to put it in: :new pack creates one")
	case 1:
		return ed.newCopy(id, packs[0], from)
	}
	opts := make([]schema.Option, len(packs))
	cur := 0
	for i, p := range packs {
		opts[i] = schema.Option{Value: p.Manifest.ID, Label: packLabel(p)}
		if p.Manifest.ID == ed.lastPack {
			cur = i
		}
	}
	ed.s = &session{t: newPackTarget(), from: from, done: true}
	ed.s.pick = newPicker("A new "+spec.label+" based on "+e.Row.Name+", in which pack?", opts, false, false)
	ed.s.pick.cur = cur
	ed.s.pick.onChoose = func(v []string) tea.Cmd {
		for _, p := range packs {
			if p.Manifest.ID == v[0] {
				return ed.newCopy(id, p, from)
			}
		}
		return nil
	}
	return tui.Open(Name, nil)
}

// newVersion opens a copy of entry id in pack p, naming id as the same.
func (ed *Editor) newVersion(id catalog.EntityID, p *catalog.Pack, from string) tea.Cmd {
	switch ed.cat.Entity(id).Row.Kind {
	case model.KindSubclass:
		return ed.copySubclass(id, p, from, true)
	case model.KindClass:
		return ed.copyClass(id, p, from, true)
	}
	t, err := ed.copyTarget(id, p)
	if err != nil {
		return tui.Status(err.Error())
	}
	ref := ed.cat.Entity(id).Row.Ref()
	t.sameAs = []model.Ref{ref}
	return ed.start(t, from, &ref)
}

// newCopy opens a new entry in pack p based on entry id but not linked to
// it (T81). Its name says it's a copy until it's renamed, and the
// original's aliases stay the original's.
func (ed *Editor) newCopy(id catalog.EntityID, p *catalog.Pack, from string) tea.Cmd {
	switch ed.cat.Entity(id).Row.Kind {
	case model.KindSubclass:
		return ed.copySubclass(id, p, from, false)
	case model.KindClass:
		return ed.copyClass(id, p, from, false)
	}
	t, err := ed.copyNamed(id, p)
	if err != nil {
		return tui.Status(err.Error())
	}
	return ed.start(t, from, t.basedOn)
}

// copyNamed is a new entry in pack p based on entry id (T81): a copy
// named "X (copy)", with no aliases.
func (ed *Editor) copyNamed(id catalog.EntityID, p *catalog.Pack) (*entityTarget, error) {
	t, err := ed.copyTarget(id, p)
	if err != nil {
		return nil, err
	}
	e := ed.cat.Entity(id)
	v := reflect.ValueOf(t.b).Elem()
	if f := v.FieldByName("Aliases"); f.IsValid() && f.CanSet() {
		f.SetZero()
	}
	base := copySuffix.ReplaceAllString(e.Row.Name, "") // a copy of a copy is "(copy 2)"
	name := base + " (copy)"
	for n := 2; ; n++ {
		if _, taken := ed.cat.Resolve(model.Ref{Kind: e.Row.Kind, Name: name, Source: t.source}); !taken {
			break
		}
		name = base + " (copy " + strconv.Itoa(n) + ")"
	}
	v.FieldByName("Name").SetString(name)
	ref := e.Row.Ref()
	t.basedOn = &ref
	t.basedOnBadge = ed.cat.SourceBadge(ref.Source)
	return t, nil
}

// copyTarget is a new entry in pack p holding a copy of entry id's body,
// moved to p's source. It follows the original's edition.
func (ed *Editor) copyTarget(id catalog.EntityID, p *catalog.Pack) (*entityTarget, error) {
	e := ed.cat.Entity(id)
	spec := kinds[e.Row.Kind]
	b := schema.NewBody(e.Row.Kind)
	if err := ed.cat.Body(id, b); err != nil {
		return nil, fmt.Errorf("can't copy %s: %w", e.Row.Name, err)
	}
	src := p.Manifest.Sources[0]
	v := reflect.ValueOf(b).Elem()
	if f := v.FieldByName("Source"); f.IsValid() && f.Kind() == reflect.String {
		f.SetString(src.ID)
	}
	if f := v.FieldByName("Page"); f.IsValid() && f.Kind() == reflect.Int {
		f.SetInt(0)
	}
	edition := e.Row.Edition
	if edition == model.EditionUnknown {
		if info, ok := ed.cat.Source(e.Row.Source); ok {
			edition = info.Edition
		}
	}
	if enc, ok := b.(*body.Encounter); ok { // the rules stay what they were
		old, _ := ed.cat.Source(e.Row.Source)
		rules := encounter.Rules(enc, old.Edition)
		if enc.Rules, edition = "", src.Edition; rules != edition {
			enc.Rules = rules.Label()
		}
	}
	switch tb := b.(type) {
	case *body.EncounterTable:
		if tb.Unlinked == nil {
			tb.Unlinked = ed.bookWords(id, tb.Rows, edition)
		}
	case *body.LootTable:
		if tb.Unlinked == nil {
			tb.Unlinked = ed.bookWords(id, lootTexts(tb), edition)
		}
	}
	ed.lastPack = p.Manifest.ID
	return &entityTarget{kind: e.Row.Kind, spec: spec, path: p.Path, packID: p.Manifest.ID, source: src.ID,
		edition: edition, b: b}, nil
}

// deleteChildren deletes the entries in p attached to ref (its parent),
// and theirs.
func deleteChildren(p *store.Pack, ref model.Ref) {
	var kids []model.Ref
	for _, e := range p.Entities() {
		for _, par := range e.Row.Parents {
			if par.Key() == ref.Key() {
				kids = append(kids, e.Row.Ref())
			}
		}
	}
	for _, k := range kids {
		p.Delete(k)
		deleteChildren(p, k)
	}
}

// Delete asks whether to delete entry id, from an unlocked homebrew pack,
// and does it (T73). A version of a book entry gives way to the book's.
func (ed *Editor) Delete(id catalog.EntityID, from string) tea.Cmd {
	e := ed.cat.Entity(id)
	m := e.Pack.Manifest
	if !m.Homebrew() || m.IsLocked() {
		return tui.Status("only entries in unlocked homebrew packs can be deleted; " + m.ID + " is " + map[bool]string{true: "locked", false: "a book"}[m.Homebrew()])
	}
	var instead *model.Ref // what shows after: the book's version, if it's one
	for _, o := range ed.cat.Group(ed.cat.GroupOf(id)) {
		if o != id && !ed.cat.Mine(o) && ed.cat.EntityEnabled(o) {
			r := ed.cat.Entity(o).Row.Ref()
			instead = &r
			break
		}
	}
	q := "Delete " + e.Row.Name + " from " + m.Name + " (" + m.ID + ")?"
	if n := len(ed.cat.Children(id, model.KindSubclass)); n > 0 && e.Row.Kind == model.KindClass {
		q = "Delete " + e.Row.Name + " from " + m.Name + " (" + m.ID + "), with its subclasses there?"
	}
	if instead != nil {
		q += " The " + ed.cat.SourceBadge(instead.Source) + " version shows again."
	}
	ref, path := e.Row.Ref(), e.Pack.Path
	ed.s = &session{t: newPackTarget(), from: from, done: true}
	ed.s.confirm = &confirm{question: q + " (y/n)", yes: func() tea.Cmd {
		ed.s = nil
		p, err := store.Open(path)
		if err != nil {
			return tea.Batch(tui.Open(from, nil), tui.Status("not deleted: "+err.Error()))
		}
		if !p.Delete(ref) {
			return tea.Batch(tui.Open(from, nil), tui.Status(ref.Name+" is no longer in "+filepath.Base(path)))
		}
		deleteChildren(p, ref) // a subclass's features (T77)
		if err := p.Save(store.Options{}); err != nil {
			return tea.Batch(tui.Open(from, nil), tui.Status("not deleted: "+err.Error()))
		}
		then := tui.OpenMsg{Context: from, Ref: instead}
		return tea.Batch(tui.Status("deleted "+ref.Name+" from "+filepath.Base(path)),
			func() tea.Msg { return tui.ReloadMsg{Changed: []string{filepath.Base(path)}, Then: then} })
	}}
	return tui.Open(Name, nil)
}
