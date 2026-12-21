package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// target is what a session edits: an entry, or a new pack's details.
type target interface {
	title() string
	body() any // a pointer to the struct the form edits
	descs() descsFunc
	hint() hint
	// problems validates the body as edited.
	problems(ed *Editor) []schema.Problem
	preview(ed *Editor, w int) render.Doc
	// note is dim text after a row's value; follow updates derived
	// values after a change from the body encoded in before.
	note(ed *Editor, path string) string
	follow(ed *Editor, before []byte)
	// save writes it. Problems are the body's (they stop the save); err
	// is anything else. cmd runs after a successful save.
	save(ed *Editor) (cmd tea.Cmd, problems []schema.Problem, err error)
	modified() bool
}

// entityTarget edits one entry of a pack, through the store (T66).
type entityTarget struct {
	kind    model.Kind
	spec    kindSpec
	path    string // the pack file
	packID  string
	source  string
	edition model.Edition
	ref     model.Ref   // the entry's ref; zero for a new one
	sameAs  []model.Ref // a new version of these book entries (T73)
	linked  bool        // opened from another form's reference row (T83)
	// basedOn is the entry a new one was copied from, unlinked (T81).
	basedOn      *model.Ref
	basedOnBadge string
	tags         []schema.Option  // the tags in use, for the tags picker (T74)
	places       []schema.Option  // your encounters' locations (T89)
	guessed      map[string]bool  // creatures a table row gives no number for, by ref key (T90)
	names        *encounter.Names // the monsters a table's rows can name (T91), or a loot table's items (T97)
	relinked     int              // those linked that weren't loaded when the table was written
	b            any
	orig         []byte // the body as opened, to tell whether it changed
}

func (t *entityTarget) title() string {
	name := reflect.ValueOf(t.b).Elem().FieldByName("Name").String()
	if t.ref.Name == "" && len(t.sameAs) > 0 {
		return "Your version of " + t.spec.label + " · " + name + " · " + t.packID + " (of " + t.sameAs[0].Source + ")"
	}
	if t.ref.Name == "" && t.basedOn != nil {
		return "New " + t.spec.label + " · " + name + " · " + t.packID + " (based on " + t.basedOn.Name + ", " + t.basedOnBadge + ")"
	}
	if t.ref.Name == "" {
		return "New " + t.spec.label + " · " + name + " · " + t.packID
	}
	return "Edit " + t.spec.label + " · " + name + " · " + t.packID
}

func (t *entityTarget) body() any        { return t.b }
func (t *entityTarget) descs() descsFunc { return schema.Fields }
func (t *entityTarget) hint() hint {
	h := t.spec.hint
	enums := map[string][]schema.Option{"tags": t.tags}
	for k, v := range h.enums {
		enums[k] = v
	}
	if len(t.places) > 0 {
		enums["location"] = t.places
	}
	h.enums = enums
	h.blocks, h.lists = t.tableForm()
	if t.spec.choices != nil {
		h.choices = t.spec.choices(t.b, t.edition)
	}
	return h
}

func (t *entityTarget) modified() bool {
	now, _ := json.Marshal(t.b)
	return t.ref.Name == "" || string(now) != string(t.orig)
}

func (t *entityTarget) problems(ed *Editor) []schema.Problem {
	ps := schema.Validate(t.kind, t.b, schema.Options{Resolve: ed.resolve})
	if t.names != nil {
		ps = tableProblems(ps)
	}
	return ps
}

func (t *entityTarget) preview(ed *Editor, w int) render.Doc {
	return t.spec.preview(ed, t.b, t.edition, w)
}

func (t *entityTarget) note(ed *Editor, path string) string {
	if t.spec.note == nil {
		return ""
	}
	if e, ok := t.b.(*body.Encounter); ok && len(t.guessed) > 0 {
		if i, field, ok := creaturePath(path); ok && field == "count" && i < len(e.Creatures) &&
			e.Creatures[i].Count == "" && t.guessed[e.Creatures[i].Monster.Key()] {
			return "(1? the table doesn't say)"
		}
	}
	return t.spec.note(editCtx{ed, t.edition}, t.b, path)
}

func (t *entityTarget) follow(ed *Editor, before []byte) {
	if t.spec.follow == nil || before == nil {
		return
	}
	prev := reflect.New(reflect.TypeOf(t.b).Elem()).Interface()
	if json.Unmarshal(before, prev) == nil {
		t.spec.follow(editCtx{ed, t.edition}, prev, t.b)
	}
}

func (t *entityTarget) name() string {
	return strings.TrimSpace(reflect.ValueOf(t.b).Elem().FieldByName("Name").String())
}

func (t *entityTarget) save(ed *Editor) (tea.Cmd, []schema.Problem, error) {
	p, err := store.Open(t.path)
	if err != nil {
		return nil, nil, err
	}
	name := t.name()
	reflect.ValueOf(t.b).Elem().FieldByName("Name").SetString(name)
	ref := t.ref
	if ref.Name == "" { // new
		row := pack.IndexRow{Kind: t.kind, Name: name, Source: t.source, Edition: encounterEdition(t.b, t.edition), SameAs: t.sameAs}
		if err := p.Put(store.Entity{Row: row, Body: t.b}); err != nil {
			return nil, []schema.Problem{{Path: "name", Msg: err.Error()}}, nil
		}
		ref = row.Ref()
	} else {
		e, ok, err := p.Get(ref)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, fmt.Errorf("%s is no longer in %s", ref.Name, filepath.Base(t.path))
		}
		if e.Row.Name != name {
			if err := p.Rename(ref, name); err != nil {
				return nil, []schema.Problem{{Path: "name", Msg: err.Error()}}, nil
			}
			e, _, _ = p.Get(ref)
		}
		if t.kind == model.KindEncounter {
			e.Row.Edition = encounterEdition(t.b, t.edition)
		}
		e.Body = t.b
		if err := p.Put(e); err != nil {
			return nil, nil, err
		}
	}
	err = p.Save(store.Options{Resolve: ed.resolve})
	var verr *store.ValidationError
	if errors.As(err, &verr) {
		var ps []schema.Problem
		for _, list := range verr.Problems {
			ps = append(ps, list...)
		}
		return nil, ps, nil
	}
	if err != nil {
		return nil, nil, err
	}
	t.ref = ref // for a linked entry's form, what to link (T83)
	open := tui.OpenMsg{Context: t.spec.context, Ref: &ref}
	if t.linked {
		open = tui.OpenMsg{Context: Name} // back to the form it was opened from
	}
	return tea.Batch(tui.Status("saved "+name+" in "+filepath.Base(t.path)),
		func() tea.Msg { return tui.ReloadMsg{Changed: []string{filepath.Base(t.path)}, Then: open} }), nil, nil
}

// packForm is the new pack dialog's form (T69).
type packForm struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Abbrev    string `json:"abbrev"`
	Edition   string `json:"edition"`
	Kind      string `json:"kind"`
	Published string `json:"published"`
}

var packFormType = reflect.TypeFor[packForm]()

var packDescs = []schema.Desc{
	{Name: "name", Label: "Name", Help: "The book's or collection's full name: Bob's Bestiary.", Required: true},
	{Name: "id", Label: "ID", Help: "A short id, also the file name and every entry's source: BobB. Letters, digits, - and _.", Required: true},
	{Name: "abbrev", Label: "Abbreviation", Help: "The badge shown in lists. Empty: the ID."},
	{Name: "edition", Label: "Rules", Help: "Which rules its content follows: it decides how cards are worded.", Required: true,
		Enum: []schema.Option{{Value: "2024", Label: "2024 rules"}, {Value: "2014", Label: "2014 rules"}}},
	{Name: "kind", Label: "Kind", Help: "Rulebooks are preferred over adventures when an entry has versions.", Required: true,
		Enum: []schema.Option{{Value: "rulebook", Label: "Rulebook"}, {Value: "adventure", Label: "Adventure"}}},
	{Name: "published", Label: "Date", Help: "Its date, YYYY-MM-DD; empty for none. Newer sources are preferred among versions."},
}

type packTarget struct {
	f packForm
}

func newPackTarget() *packTarget {
	return &packTarget{f: packForm{Edition: "2024", Kind: "rulebook"}}
}

func (t *packTarget) title() string               { return "New homebrew pack" }
func (t *packTarget) note(*Editor, string) string { return "" }
func (t *packTarget) follow(*Editor, []byte)      {}
func (t *packTarget) body() any                   { return &t.f }
func (t *packTarget) hint() hint                  { return hint{} }
func (t *packTarget) modified() bool {
	return t.f.Name != "" || t.f.ID != "" || t.f.Abbrev != "" || t.f.Published != ""
}

func (t *packTarget) descs() descsFunc {
	return func(rt reflect.Type) []schema.Desc {
		if rt == packFormType {
			return packDescs
		}
		return nil
	}
}

func (t *packTarget) problems(ed *Editor) []schema.Problem {
	var out []schema.Problem
	if strings.TrimSpace(t.f.Name) == "" {
		out = append(out, schema.Problem{Path: "name", Msg: "required"})
	}
	if id := strings.TrimSpace(t.f.ID); id == "" {
		out = append(out, schema.Problem{Path: "id", Msg: "required"})
	} else if err := ed.cat.CheckNewPackID(id, nil); err != nil {
		out = append(out, schema.Problem{Path: "id", Msg: err.Error()})
	}
	if d := strings.TrimSpace(t.f.Published); d != "" {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			out = append(out, schema.Problem{Path: "published", Msg: "use YYYY-MM-DD"})
		}
	}
	return out
}

func (t *packTarget) manifest() pack.Manifest {
	id := strings.TrimSpace(t.f.ID)
	src := model.SourceInfo{ID: id, Name: strings.TrimSpace(t.f.Name), Abbrev: strings.TrimSpace(t.f.Abbrev),
		Edition: model.EditionOne, Kind: model.SourceRulebook}
	if src.Abbrev == "" {
		src.Abbrev = id
	}
	if t.f.Edition == "2014" {
		src.Edition = model.EditionClassic
	}
	if t.f.Kind == "adventure" {
		src.Kind = model.SourceAdventure
	}
	src.Published, _ = time.Parse(time.DateOnly, strings.TrimSpace(t.f.Published))
	return pack.Manifest{ID: id, Name: src.Name, Sources: []model.SourceInfo{src}, Origin: pack.OriginHomebrew}
}

func (t *packTarget) preview(ed *Editor, w int) render.Doc {
	m := t.manifest()
	src := m.Sources[0]
	rules := "2024"
	if src.Edition == model.EditionClassic {
		rules = "2014"
	}
	lines := []render.Line{
		render.TextLine(orDash(m.Name), render.Accent|render.Bold),
		render.TextLine("Homebrew "+src.Kind.String()+" · "+rules+" rules · badge "+orDash(src.Abbrev), render.Italic),
		{},
		render.TextLine("Saved as "+filepath.Join(ed.cat.Dir(), orDash(m.ID)+".pack")+", unlocked.", 0),
		render.TextLine("Then :new spell adds entries to it.", render.Note),
	}
	return render.Finish(lines, ed.r.Theme)
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (t *packTarget) save(ed *Editor) (tea.Cmd, []schema.Problem, error) {
	if ps := t.problems(ed); len(ps) > 0 {
		return nil, ps, nil
	}
	m := t.manifest()
	path := filepath.Join(ed.cat.Dir(), m.ID+".pack")
	p, err := store.Create(path, m)
	if err != nil {
		return nil, nil, err
	}
	if err := p.Save(store.Options{}); err != nil {
		return nil, nil, err
	}
	ed.lastPack = m.ID
	back := ed.back()
	status := tui.Status("created " + m.Name + " (" + m.ID + ".pack); :new spell adds a spell to it")
	return func() tea.Msg {
		return tui.ReloadMsg{Changed: []string{m.ID + ".pack"}, Then: tea.BatchMsg{back, status}}
	}, nil, nil
}

// mustJSON encodes a body; bodies always encode.
func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
