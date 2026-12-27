package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// Subclasses (T77) are edited with their features: one form holds the
// subclass and a list of features, each a name, a level and its text.
// Saving writes the subclass and one subclass feature entry per feature,
// with the composite refs and parents the catalog attaches by, so it
// shows under its class in :classes with its features at their levels.

// subclassForm is what the form edits.
type subclassForm struct {
	Name             string            `json:"name"`
	ShortName        string            `json:"shortName"`
	Class            string            `json:"class"` // "Fighter|XPHB"
	Tags             []string          `json:"tags,omitempty"`
	Features         []featureForm     `json:"features"`
	AdditionalSpells []body.SpellGrant `json:"additionalSpells,omitempty"`
}

// featureForm is one feature of a subclass (or class).
type featureForm struct {
	Name    string          `json:"name"`
	Level   int             `json:"level"`
	Entries entries.Nodes   `json:"entries"`
	Effects []effect.Effect `json:"effects,omitzero"`
	Script  string          `json:"script,omitempty"`
}

var (
	subclassFormType = reflect.TypeFor[subclassForm]()
	featureFormType  = reflect.TypeFor[featureForm]()
)

var subclassDescs = []schema.Desc{
	{Name: "name", Label: "Name", Help: "The subclass's full name: Path of the Bog.", Required: true},
	{Name: "shortName", Label: "Short name", Help: "The name the class's table and links use: Bog. It follows the name until you change it.", Required: true},
	{Name: "class", Label: "Class", Help: "The class it belongs to; it's listed under that class in :classes.", Required: true},
	{Name: "tags", Label: "Tags", Help: "Your own labels, for filtering: #curse finds entries tagged curse (T74).", Open: true},
	{Name: "features", Label: "Features", Help: "Its features, each at the class level it's gained. The class's own table says which levels give subclass features."},
	{Name: "additionalSpells", Label: "Extra spells", Help: "Spells it always has prepared, knows or adds to the class's list, by level."},
}

var featureDescs = []schema.Desc{
	{Name: "name", Label: "Name", Help: "The feature's name.", Required: true},
	{Name: "level", Label: "Level", Help: "The class level it's gained at.", Min: 1, Max: 20},
	{Name: "entries", Label: "Text", Help: "What it does."},
	featureEffects,
	featureScript,
}

func subclassDescsOf(rt reflect.Type) []schema.Desc {
	switch rt {
	case subclassFormType:
		return subclassDescs
	case featureFormType:
		return featureDescs
	}
	return schema.Fields(rt)
}

// subclassSpec registers the kind: :new subclass, Ctrl-e in :classes.
var subclassSpec = kindSpec{context: "classes", label: "subclass", custom: true}

// subclassTarget edits a subclass and its features in a pack.
type subclassTarget struct {
	path, packID, source string
	edition              model.Edition
	f                    subclassForm
	orig                 []byte
	old                  *model.Ref  // the subclass as opened from this pack; nil for a new one
	oldFeatures          []model.Ref // its feature entries in this pack, replaced on save
	sameAs               []model.Ref // your version of these (T73)
	basedOn              string      // "Champion (XPHB)", for a copy's title
	rest                 body.Subclass
	tags                 []schema.Option
}

// newSubclass opens a blank subclass in pack p.
func (ed *Editor) newSubclass(p *catalog.Pack, from string) tea.Cmd {
	src := p.Manifest.Sources[0]
	name := "New Subclass"
	t := &subclassTarget{path: p.Path, packID: p.Manifest.ID, source: src.ID, edition: src.Edition,
		f: subclassForm{Name: name, ShortName: name,
			Features: []featureForm{{Name: name, Level: 3, Entries: entries.Nodes{entries.Text("What the subclass gives at this level.")}}}}}
	ed.lastPack = p.Manifest.ID
	return ed.start(t, from, nil)
}

// editSubclass opens subclass id, from an unlocked homebrew pack, with
// its features.
func (ed *Editor) editSubclass(id catalog.EntityID, from string) tea.Cmd {
	e := ed.cat.Entity(id)
	p, err := store.Open(e.Pack.Path)
	if err != nil {
		return tui.Status("can't edit: " + err.Error())
	}
	ref := e.Row.Ref()
	got, ok, err := p.Get(ref)
	if err != nil || !ok {
		return tui.Status("can't edit " + e.Row.Name + ": not found in " + filepath.Base(e.Pack.Path))
	}
	sb := got.Body.(*body.Subclass)
	t := &subclassTarget{path: e.Pack.Path, packID: e.Pack.Manifest.ID, source: e.Row.Source, edition: ed.editionOf(id), old: &ref}
	t.load(sb, func(r model.Ref) (*body.SubclassFeature, bool) {
		fe, ok, err := p.Get(r)
		if err != nil || !ok {
			return nil, false
		}
		t.oldFeatures = append(t.oldFeatures, r)
		fb, ok := fe.Body.(*body.SubclassFeature)
		return fb, ok
	})
	t.orig = mustJSON(&t.f)
	return ed.start(t, from, &ref)
}

// copySubclass opens a copy of subclass id in pack p: your version of it
// (linked by sameAs), or a new subclass based on it (T81).
func (ed *Editor) copySubclass(id catalog.EntityID, p *catalog.Pack, from string, version bool) tea.Cmd {
	e := ed.cat.Entity(id)
	var sb body.Subclass
	if err := ed.cat.Body(id, &sb); err != nil {
		return tui.Status("can't copy " + e.Row.Name + ": " + err.Error())
	}
	t := &subclassTarget{path: p.Path, packID: p.Manifest.ID, source: p.Manifest.Sources[0].ID, edition: ed.editionOf(id)}
	t.load(&sb, func(r model.Ref) (*body.SubclassFeature, bool) {
		fid, ok := ed.cat.Resolve(r)
		if !ok {
			return nil, false
		}
		var fb body.SubclassFeature
		return &fb, ed.cat.Body(fid, &fb) == nil
	})
	ref := e.Row.Ref()
	if version {
		t.sameAs = []model.Ref{ref}
	} else {
		base := copySuffix.ReplaceAllString(t.f.Name, "")
		t.f.Name, t.f.ShortName = base+" (copy)", copySuffix.ReplaceAllString(t.f.ShortName, "")+" (copy)"
		t.basedOn = e.Row.Name + ", " + ed.cat.SourceBadge(e.Row.Source)
	}
	ed.lastPack = p.Manifest.ID
	return ed.start(t, from, &ref)
}

// editionOf is an entry's edition, or its source's.
func (ed *Editor) editionOf(id catalog.EntityID) model.Edition {
	e := ed.cat.Entity(id)
	if e.Row.Edition != model.EditionUnknown {
		return e.Row.Edition
	}
	info, _ := ed.cat.Source(e.Row.Source)
	return info.Edition
}

// load fills the form from a subclass body and its features, found by
// feature.
func (t *subclassTarget) load(sb *body.Subclass, feature func(model.Ref) (*body.SubclassFeature, bool)) {
	t.rest = *sb
	t.f = subclassForm{Name: sb.Name, ShortName: sb.ShortName, Class: sb.ClassName + "|" + sb.ClassSource,
		Tags: sb.Tags, AdditionalSpells: sb.AdditionalSpells}
	for _, fr := range sb.Features {
		ff := featureForm{Name: fr.Name, Level: fr.Level}
		if fb, ok := feature(fr.Ref); ok {
			ff.Entries, ff.Effects, ff.Script = fb.Entries, fb.Effects, fb.Script
		}
		t.f.Features = append(t.f.Features, ff)
	}
}

func (t *subclassTarget) title() string {
	switch {
	case t.old != nil:
		return "Edit subclass · " + t.f.Name + " · " + t.packID
	case len(t.sameAs) > 0:
		return "Your version of subclass · " + t.f.Name + " · " + t.packID + " (of " + t.sameAs[0].Source + ")"
	case t.basedOn != "":
		return "New subclass · " + t.f.Name + " · " + t.packID + " (based on " + t.basedOn + ")"
	}
	return "New subclass · " + t.f.Name + " · " + t.packID
}

func (t *subclassTarget) body() any        { return &t.f }
func (t *subclassTarget) descs() descsFunc { return subclassDescsOf }
func (t *subclassTarget) hint() hint {
	return hint{
		refs:  map[string]refHint{"class": {kind: model.KindClass}},
		enums: map[string][]schema.Option{"tags": t.tags},
	}
}

func (t *subclassTarget) modified() bool {
	return t.old == nil || string(mustJSON(&t.f)) != string(t.orig)
}

// class is the chosen class's ref, and whether it's loaded.
func (t *subclassTarget) class(ed *Editor) (model.Ref, catalog.EntityID, bool) {
	name, src, _ := strings.Cut(t.f.Class, "|")
	r := model.Ref{Kind: model.KindClass, Name: strings.TrimSpace(name), Source: strings.TrimSpace(src)}
	id, ok := ed.cat.Resolve(r)
	if ok { // as the catalog spells it
		r = ed.cat.Entity(id).Row.Ref()
	}
	return r, id, ok
}

// gainLevels are the levels the class gives subclass features at.
func (t *subclassTarget) gainLevels(ed *Editor) []int {
	_, id, ok := t.class(ed)
	if !ok {
		return nil
	}
	var cb body.Class
	if ed.cat.Body(id, &cb) != nil {
		return nil
	}
	var out []int
	for _, f := range cb.Features {
		if f.GainSubclass && !slices.Contains(out, f.Level) {
			out = append(out, f.Level)
		}
	}
	return out
}

func (t *subclassTarget) note(ed *Editor, path string) string {
	switch {
	case path == "features":
		if ls := t.gainLevels(ed); len(ls) > 0 {
			var s []string
			for _, l := range ls {
				s = append(s, strconv.Itoa(l))
			}
			name, _, _ := strings.Cut(t.f.Class, "|")
			return "(" + name + ": levels " + strings.Join(s, ", ") + ")"
		}
	case strings.HasSuffix(path, ".level"):
		var l int
		if _, err := fmt.Sscan(fmt.Sprint(reflectValue(&t.f, path)), &l); err == nil && l > 0 {
			if ls := t.gainLevels(ed); len(ls) > 0 && !slices.Contains(ls, l) {
				return "(not a subclass level of this class)"
			}
		}
	}
	return ""
}

// reflectValue is the value at a form path, "features[1].level".
func reflectValue(b any, path string) any {
	v := reflect.ValueOf(b).Elem()
	for _, part := range strings.Split(path, ".") {
		name, idx, hasIdx := strings.Cut(part, "[")
		f := fieldByJSON(v, name)
		if !f.IsValid() {
			return nil
		}
		v = f
		if hasIdx {
			i, _ := strconv.Atoi(strings.TrimSuffix(idx, "]"))
			if i >= v.Len() {
				return nil
			}
			v = v.Index(i)
		}
	}
	return v.Interface()
}

func fieldByJSON(v reflect.Value, name string) reflect.Value {
	for i := range v.NumField() {
		tag, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		if tag == name {
			return v.Field(i)
		}
	}
	return reflect.Value{}
}

// follow keeps the short name equal to the name until it's changed, and
// puts a new feature (level 0) at the class's next subclass level after
// the one before it.
func (t *subclassTarget) follow(ed *Editor, before []byte) {
	var prev subclassForm
	if json.Unmarshal(before, &prev) != nil {
		return
	}
	if t.f.ShortName == "" || t.f.ShortName == prev.Name {
		t.f.ShortName = t.f.Name
	}
	for i := range t.f.Features {
		if t.f.Features[i].Level != 0 {
			continue
		}
		after := 0
		if i > 0 {
			after = t.f.Features[i-1].Level
		}
		t.f.Features[i].Level = max(after, 1)
		for _, l := range t.gainLevels(ed) {
			if l > after {
				t.f.Features[i].Level = l
				break
			}
		}
	}
}

// built is the subclass and its features as they'll be saved, under
// class cls.
func (t *subclassTarget) built(cls model.Ref) (model.Ref, *body.Subclass, []store.Entity) {
	name, short := strings.TrimSpace(t.f.Name), strings.TrimSpace(t.f.ShortName)
	ref := model.SubclassRef(short, cls.Name, cls.Source, t.source)
	sb := t.rest
	sb.Name, sb.ShortName, sb.Source, sb.ClassName, sb.ClassSource = name, short, t.source, cls.Name, cls.Source
	sb.Tags, sb.AdditionalSpells, sb.Features = t.f.Tags, t.f.AdditionalSpells, nil
	if len(t.sameAs) == 0 && t.old == nil {
		sb.Page = 0
	}
	feats := slices.Clone(t.f.Features)
	sort.SliceStable(feats, func(i, j int) bool { return feats[i].Level < feats[j].Level })
	var out []store.Entity
	for _, f := range feats {
		fname := strings.TrimSpace(f.Name)
		fr := model.SubclassFeatureRef(fname, cls.Name, cls.Source, short, t.source, f.Level, t.source)
		fb := &body.SubclassFeature{ClassFeature: body.ClassFeature{Name: fname, Source: t.source, ClassName: cls.Name,
			ClassSource: cls.Source, Level: f.Level, Entries: f.Entries, Effects: f.Effects, Script: f.Script}, SubclassShortName: short, SubclassSource: t.source}
		out = append(out, store.Entity{Row: pack.IndexRow{Kind: model.KindSubclassFeature, Name: fname, RefName: fr.Name,
			Source: t.source, Edition: t.edition, Parents: []model.Ref{ref}}, Body: fb})
		sb.Features = append(sb.Features, body.FeatureRef{Name: fname, Level: f.Level, Ref: fr})
	}
	return ref, &sb, out
}

func (t *subclassTarget) problems(ed *Editor) []schema.Problem {
	var out []schema.Problem
	if strings.TrimSpace(t.f.Name) == "" {
		out = append(out, schema.Problem{Path: "name", Msg: "required"})
	}
	if strings.TrimSpace(t.f.ShortName) == "" {
		out = append(out, schema.Problem{Path: "shortName", Msg: "required"})
	} else if strings.Contains(t.f.ShortName, "|") {
		out = append(out, schema.Problem{Path: "shortName", Msg: "can't hold |"})
	}
	if _, _, ok := t.class(ed); strings.TrimSpace(t.f.Class) == "" {
		out = append(out, schema.Problem{Path: "class", Msg: "required"})
	} else if !ok {
		out = append(out, schema.Problem{Path: "class", Msg: t.f.Class + " isn't loaded"})
	}
	seen := map[string]int{}
	for i, f := range t.f.Features {
		p := "features[" + strconv.Itoa(i) + "]"
		out = append(out, featureProblems(ed, p, f.Name, f.Level, f.Entries, f.Effects)...)
		key := strings.ToLower(strings.TrimSpace(f.Name)) + "|" + strconv.Itoa(f.Level)
		if j, dup := seen[key]; dup {
			out = append(out, schema.Problem{Path: p + ".name", Msg: "feature " + strconv.Itoa(j+1) + " has this name at this level"})
		}
		seen[key] = i
	}
	for _, pr := range schema.Validate(model.KindSubclass, &body.Subclass{Name: "x", ShortName: "x", Source: "x", ClassName: "x", ClassSource: "x", AdditionalSpells: t.f.AdditionalSpells},
		schema.Options{Resolve: ed.resolve}) {
		out = append(out, pr)
	}
	return out
}

func (t *subclassTarget) preview(ed *Editor, w int) render.Doc {
	cls, _, _ := t.class(ed)
	head := []render.Line{
		render.TextLine(orDash(t.f.Name), render.Accent|render.Bold),
		render.TextLine(orDash(cls.Name)+" subclass · "+t.packID, render.Italic),
		{},
	}
	var fs []render.FeatureText
	feats := slices.Clone(t.f.Features)
	sort.SliceStable(feats, func(i, j int) bool { return feats[i].Level < feats[j].Level })
	for _, f := range feats {
		fs = append(fs, render.FeatureText{Name: f.Name, Level: f.Level, From: t.f.Name, Entries: f.Entries})
	}
	doc, _ := ed.r.Features(fs, t.edition == model.EditionOne, w)
	out := render.Finish(head, ed.r.Theme)
	out.Append(doc)
	return out
}

func (t *subclassTarget) save(ed *Editor) (tea.Cmd, []schema.Problem, error) {
	if ps := t.problems(ed); len(ps) > 0 {
		return nil, ps, nil
	}
	p, err := store.Open(t.path)
	if err != nil {
		return nil, nil, err
	}
	cls, _, _ := t.class(ed)
	ref, ps, err := t.put(p, cls)
	if len(ps) > 0 || err != nil {
		return nil, ps, err
	}
	if ps, err := savePack(ed, p); len(ps) > 0 || err != nil {
		return nil, ps, err
	}
	open := tui.OpenMsg{Context: "classes", Ref: &ref}
	return tea.Batch(tui.Status("saved "+strings.TrimSpace(t.f.Name)+" in "+filepath.Base(t.path)),
		func() tea.Msg { return tui.ReloadMsg{Changed: []string{filepath.Base(t.path)}, Then: open} }), nil, nil
}

// put writes the subclass and its features into p, under class cls,
// replacing the entries it was opened from.
func (t *subclassTarget) put(p *store.Pack, cls model.Ref) (model.Ref, []schema.Problem, error) {
	ref, sb, feats := t.built(cls)
	if t.old != nil && t.old.Key() != ref.Key() {
		p.Delete(*t.old)
	}
	for _, r := range t.oldFeatures {
		p.Delete(r)
	}
	if t.old == nil || t.old.Key() != ref.Key() {
		if _, taken, _ := p.Get(ref); taken {
			return ref, []schema.Problem{{Path: "shortName", Msg: "the pack has a " + cls.Name + " subclass with this short name"}}, nil
		}
	}
	for _, f := range feats {
		if err := p.Put(f); err != nil {
			return ref, nil, err
		}
	}
	row := pack.IndexRow{Kind: model.KindSubclass, Name: sb.Name, RefName: ref.Name, Source: t.source, Edition: t.edition,
		SameAs: t.sameAs, Parents: []model.Ref{cls}}
	return ref, nil, p.Put(store.Entity{Row: row, Body: sb})
}

// savePack saves p, turning a validation error into problems.
func savePack(ed *Editor, p *store.Pack) ([]schema.Problem, error) {
	err := p.Save(store.Options{Resolve: ed.resolve})
	var verr *store.ValidationError
	if errors.As(err, &verr) {
		var ps []schema.Problem
		for _, list := range verr.Problems {
			ps = append(ps, list...)
		}
		return ps, nil
	}
	return nil, err
}

// featureProblems checks one feature of a form at path p.
func featureProblems(ed *Editor, p, name string, level int, es entries.Nodes, effects []effect.Effect) []schema.Problem {
	var out []schema.Problem
	if strings.TrimSpace(name) == "" {
		out = append(out, schema.Problem{Path: p + ".name", Msg: "required"})
	} else if strings.Contains(name, "|") {
		out = append(out, schema.Problem{Path: p + ".name", Msg: "can't hold |"})
	}
	if level < 1 || level > 20 {
		out = append(out, schema.Problem{Path: p + ".level", Msg: "a level from 1 to 20"})
	}
	fb := &body.ClassFeature{Name: "x", Source: "x", ClassName: "x", ClassSource: "x", Level: 1, Entries: es, Effects: effects}
	for _, pr := range schema.Validate(model.KindClassFeature, fb, schema.Options{Resolve: ed.resolve}) {
		if strings.HasPrefix(pr.Path, "entries") || strings.HasPrefix(pr.Path, "effects") {
			out = append(out, schema.Problem{Path: p + "." + pr.Path, Msg: pr.Msg})
		}
	}
	return out
}
