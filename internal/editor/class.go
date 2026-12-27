package editor

import (
	"encoding/json"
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

// Classes (T82) are edited as subclasses are (T77): one form holds the
// class, its level table and its features. Saving writes the class and a
// class feature entry per feature, attached to it by Parents.

// classForm is what the form edits.
type classForm struct {
	Name          string             `json:"name"`
	Tags          []string           `json:"tags,omitempty"`
	HitDie        int                `json:"hitDie"`
	Primary       []string           `json:"primary,omitempty"`
	Caster        string             `json:"caster,omitempty"`
	SubclassTitle string             `json:"subclassTitle"`
	Sidebar       entries.Nodes      `json:"sidebar,omitempty"`
	Table         []tableGroupForm   `json:"table,omitempty"`
	Features      []classFeatureForm `json:"features"`
}

// tableGroupForm is a group of the class table's own columns.
type tableGroupForm struct {
	Title   string       `json:"title,omitempty"`
	Columns []columnForm `json:"columns"`
}

// columnForm is one column: its label and its 20 cells, one per level,
// separated by commas.
type columnForm struct {
	Label  string `json:"label"`
	Values string `json:"values"`
}

// classFeatureForm is one class feature. Subclass marks a level where the
// subclass gives a feature.
type classFeatureForm struct {
	Name     string          `json:"name"`
	Level    int             `json:"level"`
	Subclass bool            `json:"subclass,omitempty"`
	Entries  entries.Nodes   `json:"entries"`
	Effects  []effect.Effect `json:"effects,omitzero"`
	Script   string          `json:"script,omitempty"`
}

var (
	classFormType        = reflect.TypeFor[classForm]()
	tableGroupFormType   = reflect.TypeFor[tableGroupForm]()
	columnFormType       = reflect.TypeFor[columnForm]()
	classFeatureFormType = reflect.TypeFor[classFeatureForm]()
)

// classDescs reuse the class body's descriptions where the fields match.
var classDescs = func() []schema.Desc {
	of := map[string]schema.Desc{}
	for _, d := range schema.Fields(reflect.TypeFor[body.Class]()) {
		of[d.Name] = d
	}
	pick := func(name, help string) schema.Desc {
		d := of[name]
		if help != "" {
			d.Help = help
		}
		return d
	}
	return []schema.Desc{
		pick("name", ""),
		pick("tags", ""),
		pick("hitDie", ""),
		pick("primary", ""),
		pick("caster", "How it gains spell slots: full, 1/2, 1/3, artificer or pact; empty for none. Spell slot columns go in the table."),
		pick("subclassTitle", "What its subclasses are called: Barbarian Subclass, Martial Archetype."),
		pick("sidebar", "The overview: Core Traits (hit points, proficiencies, equipment) and Multiclassing."),
		{Name: "table", Label: "Table columns", Help: "The class table's own columns, in groups; the level, proficiency bonus and features come from Features."},
		{Name: "features", Label: "Features", Help: "Its features, each at the level it's gained. Mark the levels its subclass gives a feature at."},
	}
}()

var tableGroupDescs = []schema.Desc{
	{Name: "title", Label: "Title", Help: "The group's title, if it has one: Spell Slots per Spell Level (shown as one Slots column)."},
	{Name: "columns", Label: "Columns", Help: "The group's columns."},
}

var columnDescs = []schema.Desc{
	{Name: "label", Label: "Label", Help: "The column's heading: Rages.", Required: true},
	{Name: "values", Label: "Values", Help: "One value per level, 1 to 20, separated by commas: 2, 2, 3, 3, … Use — for none."},
}

// featureEffects and featureScript describe what a feature does, as its body
// does.
var featureEffects, featureScript = featureDesc("effects"), featureDesc("script")

func featureDesc(name string) schema.Desc {
	for _, d := range schema.Fields(reflect.TypeFor[body.ClassFeature]()) {
		if d.Name == name {
			return d
		}
	}
	return schema.Desc{}
}

var classFeatureDescs = []schema.Desc{
	{Name: "name", Label: "Name", Help: "The feature's name.", Required: true},
	{Name: "level", Label: "Level", Help: "The class level it's gained at.", Min: 1, Max: 20},
	{Name: "subclass", Label: "Subclass level", Help: "Its subclass gives a feature at this level; :classes shows the subclass's features here."},
	{Name: "entries", Label: "Text", Help: "What it does."},
	featureEffects,
	featureScript,
}

func classDescsOf(rt reflect.Type) []schema.Desc {
	switch rt {
	case classFormType:
		return classDescs
	case tableGroupFormType:
		return tableGroupDescs
	case columnFormType:
		return columnDescs
	case classFeatureFormType:
		return classFeatureDescs
	}
	return schema.Fields(rt)
}

// classSpec registers the kind: :new class, Ctrl-e in :classes.
var classSpec = kindSpec{context: "classes", label: "class", custom: true}

// classTarget edits a class and its features in a pack.
type classTarget struct {
	path, packID, source string
	edition              model.Edition
	f                    classForm
	orig                 []byte
	old                  *model.Ref  // the class as opened from this pack; nil for a new one
	oldFeatures          []model.Ref // its feature entries in this pack, replaced on save
	sameAs               []model.Ref
	basedOn              string
	rest                 body.Class
	// cells are the table cells as loaded, by column label and level, so
	// a cell left as it was keeps its form ({@dice}, a bonus).
	cells map[cellKey]entries.Node
	tags  []schema.Option
}

type cellKey struct {
	label string
	level int
}

// newClass opens a blank class in pack p.
func (ed *Editor) newClass(p *catalog.Pack, from string) tea.Cmd {
	src := p.Manifest.Sources[0]
	name := "New Class"
	core := entries.Entries{Name: "Core Traits", Children: entries.Nodes{
		entries.Text("{@b Primary Ability:} Strength"),
		entries.Text("{@b Hit Point Die:} D8 per level"),
		entries.Text("{@b Saving Throw Proficiencies:} Strength, Constitution"),
		entries.Text("{@b Skill Proficiencies:} {@i Choose 2:} Athletics, Perception or Survival"),
		entries.Text("{@b Weapon Proficiencies:} Simple weapons"),
		entries.Text("{@b Armor Training:} Light armor"),
		entries.Text("{@b Starting Equipment:} 100 GP"),
	}}
	t := &classTarget{path: p.Path, packID: p.Manifest.ID, source: src.ID, edition: src.Edition,
		f: classForm{Name: name, HitDie: 8, Primary: []string{"str"}, SubclassTitle: name + " Subclass",
			Sidebar: entries.Nodes{core},
			Features: []classFeatureForm{
				{Name: "New Feature", Level: 1, Entries: entries.Nodes{entries.Text("What the class gives at 1st level.")}},
				{Name: name + " Subclass", Level: 3, Subclass: true, Entries: entries.Nodes{entries.Text("You gain a " + name + " subclass of your choice.")}},
			}}}
	ed.lastPack = p.Manifest.ID
	return ed.start(t, from, nil)
}

// editClass opens class id, from an unlocked homebrew pack, with its
// features.
func (ed *Editor) editClass(id catalog.EntityID, from string) tea.Cmd {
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
	t := &classTarget{path: e.Pack.Path, packID: e.Pack.Manifest.ID, source: e.Row.Source, edition: ed.editionOf(id), old: &ref}
	t.load(got.Body.(*body.Class), func(r model.Ref) (*body.ClassFeature, bool) {
		fe, ok, err := p.Get(r)
		if err != nil || !ok {
			return nil, false
		}
		t.oldFeatures = append(t.oldFeatures, r)
		fb, ok := fe.Body.(*body.ClassFeature)
		return fb, ok
	})
	t.orig = mustJSON(&t.f)
	return ed.start(t, from, &ref)
}

// copyClass opens a copy of class id in pack p: your version of it, or a
// new class based on it (T81).
func (ed *Editor) copyClass(id catalog.EntityID, p *catalog.Pack, from string, version bool) tea.Cmd {
	e := ed.cat.Entity(id)
	var cb body.Class
	if err := ed.cat.Body(id, &cb); err != nil {
		return tui.Status("can't copy " + e.Row.Name + ": " + err.Error())
	}
	t := &classTarget{path: p.Path, packID: p.Manifest.ID, source: p.Manifest.Sources[0].ID, edition: ed.editionOf(id)}
	t.load(&cb, func(r model.Ref) (*body.ClassFeature, bool) {
		fid, ok := ed.cat.Resolve(r)
		if !ok {
			return nil, false
		}
		var fb body.ClassFeature
		return &fb, ed.cat.Body(fid, &fb) == nil
	})
	ref := e.Row.Ref()
	if version {
		t.sameAs = []model.Ref{ref}
	} else {
		old := t.f.Name
		t.f.Name = copySuffix.ReplaceAllString(old, "") + " (copy)"
		t.renamed(old)
		t.basedOn = e.Row.Name + ", " + ed.cat.SourceBadge(e.Row.Source)
	}
	ed.lastPack = p.Manifest.ID
	return ed.start(t, from, &ref)
}

// load fills the form from a class body and its features' text.
func (t *classTarget) load(cb *body.Class, feature func(model.Ref) (*body.ClassFeature, bool)) {
	t.rest = *cb
	t.f = classForm{Name: cb.Name, Tags: cb.Tags, HitDie: cb.HitDie, Primary: cb.Primary, Caster: cb.Caster,
		SubclassTitle: cb.SubclassTitle, Sidebar: cb.Sidebar}
	t.cells = map[cellKey]entries.Node{}
	for _, g := range cb.Table {
		gf := tableGroupForm{Title: g.Title}
		for i, label := range g.ColLabels {
			var vals []string
			for lvl, row := range g.Rows {
				if i >= len(row) {
					vals = append(vals, "—")
					continue
				}
				s := cellTexts.CellText(row[i])
				t.cells[cellKey{label, lvl + 1}] = row[i]
				vals = append(vals, s)
			}
			gf.Columns = append(gf.Columns, columnForm{Label: label, Values: strings.Join(vals, ", ")})
		}
		t.f.Table = append(t.f.Table, gf)
	}
	for _, fr := range cb.Features {
		ff := classFeatureForm{Name: fr.Name, Level: fr.Level, Subclass: fr.GainSubclass}
		if fb, ok := feature(fr.Ref); ok {
			ff.Entries, ff.Effects, ff.Script = fb.Entries, fb.Effects, fb.Script
		}
		t.f.Features = append(t.f.Features, ff)
	}
}

func (t *classTarget) title() string {
	switch {
	case t.old != nil:
		return "Edit class · " + t.f.Name + " · " + t.packID
	case len(t.sameAs) > 0:
		return "Your version of class · " + t.f.Name + " · " + t.packID + " (of " + t.sameAs[0].Source + ")"
	case t.basedOn != "":
		return "New class · " + t.f.Name + " · " + t.packID + " (based on " + t.basedOn + ")"
	}
	return "New class · " + t.f.Name + " · " + t.packID
}

func (t *classTarget) body() any        { return &t.f }
func (t *classTarget) descs() descsFunc { return classDescsOf }
func (t *classTarget) hint() hint {
	return hint{enums: map[string][]schema.Option{"tags": t.tags}}
}

func (t *classTarget) modified() bool {
	return t.old == nil || string(mustJSON(&t.f)) != string(t.orig)
}

// values splits a column's values.
func values(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	vs := strings.Split(s, ",")
	for i := range vs {
		vs[i] = strings.TrimSpace(vs[i])
	}
	return vs
}

func (t *classTarget) note(_ *Editor, path string) string {
	if strings.HasSuffix(path, ".values") {
		if v, ok := reflectValue(&t.f, path).(string); ok {
			if n := len(values(v)); n != 20 {
				return "(" + strconv.Itoa(n) + " of 20 levels)"
			}
		}
	}
	return ""
}

// renamed carries a new name into the values that follow it: the
// subclass title and the subclass features named after the class.
func (t *classTarget) renamed(old string) {
	if old == t.f.Name {
		return
	}
	if t.f.SubclassTitle == "" || t.f.SubclassTitle == old+" Subclass" {
		t.f.SubclassTitle = t.f.Name + " Subclass"
	}
	for i, f := range t.f.Features {
		if f.Subclass && f.Name == old+" Subclass" {
			t.f.Features[i].Name = t.f.Name + " Subclass"
		}
	}
}

// follow keeps the names that follow the class's in step, and puts a new
// feature (level 0) at the level of the one before it.
func (t *classTarget) follow(_ *Editor, before []byte) {
	var prev classForm
	if json.Unmarshal(before, &prev) != nil {
		return
	}
	t.renamed(prev.Name)
	for i := range t.f.Features {
		if t.f.Features[i].Level == 0 {
			t.f.Features[i].Level = 1
			if i > 0 {
				t.f.Features[i].Level = max(t.f.Features[i-1].Level, 1)
			}
		}
	}
}

// ref is the class's ref as saved.
func (t *classTarget) ref() model.Ref {
	return model.Ref{Kind: model.KindClass, Name: strings.TrimSpace(t.f.Name), Source: t.source}
}

// sortedFeatures are the features in level order.
func (t *classTarget) sortedFeatures() []classFeatureForm {
	fs := slices.Clone(t.f.Features)
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Level < fs[j].Level })
	return fs
}

// built is the class and its features as they'll be saved.
func (t *classTarget) built() (model.Ref, *body.Class, []store.Entity) {
	ref := t.ref()
	cb := t.rest
	cb.Name, cb.Source, cb.Tags, cb.HitDie, cb.Primary = ref.Name, t.source, t.f.Tags, t.f.HitDie, t.f.Primary
	cb.Caster, cb.SubclassTitle, cb.Sidebar = strings.TrimSpace(t.f.Caster), strings.TrimSpace(t.f.SubclassTitle), t.f.Sidebar
	if len(t.sameAs) == 0 && t.old == nil {
		cb.Page = 0
	}
	cb.Table = nil
	for _, g := range t.f.Table {
		tg := body.ClassTableGroup{Title: strings.TrimSpace(g.Title), Rows: make([]entries.Nodes, 20)}
		for _, c := range g.Columns {
			label := strings.TrimSpace(c.Label)
			tg.ColLabels = append(tg.ColLabels, label)
			vs := values(c.Values)
			for lvl := range 20 {
				v := "—"
				if lvl < len(vs) && vs[lvl] != "" {
					v = vs[lvl]
				}
				var cell entries.Node = entries.Text(v)
				if n, ok := t.cells[cellKey{label, lvl + 1}]; ok && t.cellText(n) == v {
					cell = n
				}
				tg.Rows[lvl] = append(tg.Rows[lvl], cell)
			}
		}
		cb.Table = append(cb.Table, tg)
	}
	cb.Features = nil
	var out []store.Entity
	for _, f := range t.sortedFeatures() {
		name := strings.TrimSpace(f.Name)
		fr := model.ClassFeatureRef(name, ref.Name, t.source, f.Level, t.source)
		fb := &body.ClassFeature{Name: name, Source: t.source, ClassName: ref.Name, ClassSource: t.source, Level: f.Level, Entries: f.Entries, Effects: f.Effects, Script: f.Script}
		out = append(out, store.Entity{Row: pack.IndexRow{Kind: model.KindClassFeature, Name: name, RefName: fr.Name,
			Source: t.source, Edition: t.edition, Parents: []model.Ref{ref}}, Body: fb})
		cb.Features = append(cb.Features, body.FeatureRef{Name: name, Level: f.Level, Ref: fr, GainSubclass: f.Subclass})
	}
	return ref, &cb, out
}

// cellText is a loaded cell's text; a renderer isn't needed for the
// plain cells a form writes.
func (t *classTarget) cellText(n entries.Node) string {
	if s, ok := n.(entries.Text); ok {
		return string(s)
	}
	return cellTexts.CellText(n)
}

// cellTexts renders cells for comparison; it needs no theme.
var cellTexts = render.NewRenderer()

func (t *classTarget) problems(ed *Editor) []schema.Problem {
	var out []schema.Problem
	if name := strings.TrimSpace(t.f.Name); name == "" {
		out = append(out, schema.Problem{Path: "name", Msg: "required"})
	} else if strings.Contains(name, "|") {
		out = append(out, schema.Problem{Path: "name", Msg: "can't hold |"})
	}
	for gi, g := range t.f.Table {
		gp := "table[" + strconv.Itoa(gi) + "]"
		if len(g.Columns) == 0 {
			out = append(out, schema.Problem{Path: gp + ".columns", Msg: "a group needs a column"})
		}
		for ci, c := range g.Columns {
			cp := gp + ".columns[" + strconv.Itoa(ci) + "]"
			if strings.TrimSpace(c.Label) == "" {
				out = append(out, schema.Problem{Path: cp + ".label", Msg: "required"})
			}
			if n := len(values(c.Values)); n > 20 {
				out = append(out, schema.Problem{Path: cp + ".values", Msg: strconv.Itoa(n) + " values; one per level, 20 at most"})
			}
		}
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
	_, cb, _ := t.built()
	for _, pr := range schema.Validate(model.KindClass, cb, schema.Options{Resolve: ed.resolve}) {
		if !strings.HasPrefix(pr.Path, "table") && !strings.HasPrefix(pr.Path, "features") && pr.Path != "name" {
			out = append(out, pr)
		}
	}
	return out
}

func (t *classTarget) preview(ed *Editor, w int) render.Doc {
	_, cb, _ := t.built()
	var feats [21][]render.LevelFeature
	var fs []render.FeatureText
	for _, f := range t.sortedFeatures() {
		if f.Level >= 1 && f.Level <= 20 {
			feats[f.Level] = append(feats[f.Level], render.LevelFeature{Name: f.Name})
		}
		fs = append(fs, render.FeatureText{Name: f.Name, Level: f.Level, Entries: f.Entries})
	}
	out := ed.r.ClassOverview(cb, w)
	out.Append(render.Finish([]render.Line{{}}, ed.r.Theme))
	out.Append(ed.r.ClassTable(cb, nil, feats, w))
	out.Append(render.Finish([]render.Line{{}}, ed.r.Theme))
	doc, _ := ed.r.Features(fs, t.edition == model.EditionOne, w)
	out.Append(doc)
	return out
}

func (t *classTarget) save(ed *Editor) (tea.Cmd, []schema.Problem, error) {
	if ps := t.problems(ed); len(ps) > 0 {
		return nil, ps, nil
	}
	p, err := store.Open(t.path)
	if err != nil {
		return nil, nil, err
	}
	ref, cb, feats := t.built()
	moved := t.old != nil && t.old.Key() != ref.Key()
	if t.old == nil || moved {
		if _, taken, _ := p.Get(ref); taken {
			return nil, []schema.Problem{{Path: "name", Msg: "the pack has a class with this name"}}, nil
		}
	}
	if moved {
		p.Delete(*t.old)
	}
	for _, r := range t.oldFeatures {
		p.Delete(r)
	}
	for _, f := range feats {
		if err := p.Put(f); err != nil {
			return nil, nil, err
		}
	}
	row := pack.IndexRow{Kind: model.KindClass, Name: cb.Name, Source: t.source, Edition: t.edition, SameAs: t.sameAs}
	if err := p.Put(store.Entity{Row: row, Body: cb}); err != nil {
		return nil, nil, err
	}
	if moved { // its subclasses in this pack follow it
		if err := repointSubclasses(p, *t.old, ref); err != nil {
			return nil, nil, err
		}
	}
	if ps, err := savePack(ed, p); len(ps) > 0 || err != nil {
		return nil, ps, err
	}
	open := tui.OpenMsg{Context: "classes", Ref: &ref}
	return tea.Batch(tui.Status("saved "+cb.Name+" in "+filepath.Base(t.path)),
		func() tea.Msg { return tui.ReloadMsg{Changed: []string{filepath.Base(t.path)}, Then: open} }), nil, nil
}

// repointSubclasses moves the subclasses in p of class old, with their
// features, to class cls: a renamed class keeps its subclasses.
func repointSubclasses(p *store.Pack, old, cls model.Ref) error {
	var subs []model.Ref
	for _, e := range p.Entities() {
		if e.Row.Kind == model.KindSubclass && slices.ContainsFunc(e.Row.Parents, func(r model.Ref) bool { return r.Key() == old.Key() }) {
			subs = append(subs, e.Row.Ref())
		}
	}
	for _, ref := range subs {
		e, ok, err := p.Get(ref) // decodes the body
		if err != nil {
			return err
		}
		sb, isSub := e.Body.(*body.Subclass)
		if !ok || !isSub {
			continue
		}
		st := &subclassTarget{source: e.Row.Source, edition: e.Row.Edition, old: &ref, sameAs: e.Row.SameAs}
		st.load(sb, func(r model.Ref) (*body.SubclassFeature, bool) {
			fe, ok, err := p.Get(r)
			if err != nil || !ok {
				return nil, false
			}
			st.oldFeatures = append(st.oldFeatures, r)
			fb, ok := fe.Body.(*body.SubclassFeature)
			return fb, ok
		})
		if _, ps, err := st.put(p, cls); err != nil {
			return err
		} else if len(ps) > 0 {
			return &store.ValidationError{Problems: map[model.Ref][]schema.Problem{ref: ps}}
		}
	}
	return nil
}
