package editor

import (
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
)

// Reference fields (T79): a list naming other entries, picked from what's
// loaded rather than typed from memory. The list holds {name, source}
// objects (a spell's classes), model.Refs (a template's examples) or
// strings that are link tags (a monster's spells: "{@spell fireball|xphb}").
// A string field names one entry as "Name|Source" (an item's base item,
// T72).

// refPtrType is a field naming one entry as a *model.Ref (a monster's
// legendary group, T83).
var refPtrType = reflect.TypeFor[*model.Ref]()

// refHint makes a list field a reference field.
type refHint struct {
	kind model.Kind
	tag  string // for strings, the link tag ("spell"); "" for objects
}

// refFields are the name and source fields of a reference object:
// "name" and "source" in JSON, or a model.Ref's Name and Source.
func refFields(t reflect.Type) (name, source []int) {
	f := jsonFields(t)
	if f["name"] == nil {
		return f["Name"], f["Source"]
	}
	return f["name"], f["source"]
}

// refName is how a list element shows in the form.
func refName(el reflect.Value) string {
	if el.Kind() == reflect.String {
		return markup.Plain(el.String())
	}
	name, _ := refFields(el.Type())
	if name == nil {
		return ""
	}
	return el.FieldByIndex(name).String()
}

// refKey is the picker value for an entity: its name and source.
func refKey(r model.Ref) string { return r.Name + "|" + r.Source }

// refOf finds the version group of the entity a list element names. ok is false for anything
// else, such as a link with words after it ("{@spell mage armor} (self
// only)"), which is kept as it is.
func (ed *Editor) refOf(h refHint, el reflect.Value) (g catalog.GroupID, ok bool) {
	var ref model.Ref
	if el.Kind() == reflect.String && h.tag == "" { // "Name|Source"
		name, src, _ := strings.Cut(el.String(), "|")
		if name == "" {
			return 0, false
		}
		ref = model.Ref{Name: name, Source: src}
	} else if el.Kind() == reflect.String {
		segs := markup.Parse(el.String())
		if len(segs) != 1 {
			return 0, false
		}
		tag, isTag := segs[0].(markup.Tag)
		if !isTag || tag.Name != h.tag {
			return 0, false
		}
		l, isLink := tag.Link()
		if !isLink {
			return 0, false
		}
		ref = l.Ref
	} else {
		name, source := refFields(el.Type())
		if name == nil || source == nil {
			return 0, false
		}
		ref = model.Ref{Kind: h.kind, Name: el.FieldByIndex(name).String(), Source: el.FieldByIndex(source).String()}
	}
	ref.Kind = h.kind
	id, found := ed.cat.Resolve(ref)
	if !found {
		return 0, false
	}
	return ed.cat.GroupOf(id), true
}

// refOptions are the loaded entities of kind k, one per version group
// (T80): Fireball is printed in PHB and XPHB but is one spell, so it is one
// option, labelled with its printings: "Fireball (PHB'24, PHB'14)". Its
// value names the printing of the given edition, or the preferred one if
// none is. byGroup maps a group to its option's value.
func (ed *Editor) refOptions(k model.Kind, edition model.Edition) (opts []schema.Option, byGroup map[catalog.GroupID]string) {
	byGroup = map[catalog.GroupID]string{}
	for i := range ed.cat.Entities {
		if ed.cat.Entities[i].Row.Kind != k {
			continue
		}
		g := ed.cat.GroupOf(catalog.EntityID(i))
		if _, seen := byGroup[g]; seen {
			continue
		}
		var pick *catalog.Entity
		var badges []string
		for _, id := range ed.cat.Group(g) {
			e := ed.cat.Entity(id)
			if e.Row.Kind != k {
				continue
			}
			if pick == nil || (ed.entityEdition(e) == edition && ed.entityEdition(pick) != edition) {
				pick = e
			}
			if b := ed.cat.SourceBadge(e.Row.Source); !slices.Contains(badges, b) {
				badges = append(badges, b)
			}
		}
		key := refKey(pick.Ref())
		byGroup[g] = key
		label := pick.Row.Name + " (" + strings.Join(badges, ", ") + ")"
		if cr := pick.Row.Facet("cr"); k == model.KindMonster && len(cr) > 0 {
			label += " · CR " + cr[0]
		}
		opts = append(opts, schema.Option{Value: key, Label: label})
	}
	sort.SliceStable(opts, func(i, j int) bool { return strings.ToLower(opts[i].Label) < strings.ToLower(opts[j].Label) })
	return opts, byGroup
}

// entityEdition is an entity's edition, or its source's when it has none.
func (ed *Editor) entityEdition(e *catalog.Entity) model.Edition {
	if e.Row.Edition != model.EditionUnknown {
		return e.Row.Edition
	}
	src, _ := ed.cat.Source(e.Row.Source)
	return src.Edition
}

// newRef makes a list element naming the entity key (from refKey).
func newRef(h refHint, t reflect.Type, key string) reflect.Value {
	name, source, _ := strings.Cut(key, "|")
	if t.Kind() == reflect.String && h.tag == "" {
		return reflect.ValueOf(key).Convert(t)
	}
	if t.Kind() == reflect.String {
		arg := strings.ToLower(name)
		if !strings.EqualFold(source, h.kind.DefaultSource()) {
			arg += "|" + strings.ToLower(source)
		}
		return reflect.ValueOf("{@" + h.tag + " " + arg + "}").Convert(t)
	}
	v := reflect.New(t).Elem()
	n, s := refFields(t)
	v.FieldByIndex(n).SetString(name)
	v.FieldByIndex(s).SetString(source)
	if f, ok := t.FieldByName("Kind"); ok && f.Type == reflect.TypeFor[model.Kind]() {
		v.FieldByIndex(f.Index).Set(reflect.ValueOf(h.kind))
	}
	return v
}

// pickRefs opens the picker for the reference field at row i: what the
// field holds first, in its order, then everything else that's loaded.
func (ed *Editor) pickRefs(i int) {
	s := ed.s
	r := &s.rows[i]
	h := r.ref
	var opts []schema.Option
	var edition model.Edition
	switch t := s.t.(type) {
	case *entityTarget:
		edition = encounterEdition(t.b, t.edition)
	case *subclassTarget:
		edition = t.edition
	}
	all, byGroup := ed.refOptions(h.kind, edition)
	if t := r.target(s.t.body()).Type(); t.Kind() == reflect.String || t == refPtrType || t == refType {
		v := r.value(s.t.body())
		ed.pickRef(i, v, all, byGroup)
		return
	}
	keep := map[string]reflect.Value{} // picker value → the element it was
	if v := r.value(s.t.body()); v.IsValid() {
		labels := map[string]string{}
		for _, o := range all {
			labels[o.Value] = o.Label
		}
		for j := range v.Len() {
			el := v.Index(j)
			g, ok := ed.refOf(h, el)
			key := byGroup[g]
			label := labels[key]
			if !ok || key == "" {
				key, label = "kept:"+strconv.Itoa(j), refName(el)+" (as written)"
			}
			if _, dup := keep[key]; dup {
				continue
			}
			keep[key] = el
			opts = append(opts, schema.Option{Value: key, Label: label})
		}
	}
	for _, o := range all {
		if _, had := keep[o.Value]; !had {
			opts = append(opts, o)
		}
	}
	p := newPicker(r.full, opts, true, false)
	p.short = false // what's loaded can grow: always searched
	for j, o := range opts {
		if _, had := keep[o.Value]; had {
			p.on[j] = true
		}
	}
	p.onChoose = func(values []string) tea.Cmd {
		rr := &ed.s.rows[i]
		t := rr.target(ed.s.t.body())
		n := reflect.MakeSlice(t.Type(), 0, len(values))
		for _, val := range values {
			if el, ok := keep[val]; ok {
				n = reflect.Append(n, el)
			} else {
				n = reflect.Append(n, newRef(h, t.Type().Elem(), val))
			}
		}
		if n.Len() == 0 {
			n = reflect.Zero(t.Type())
		}
		t.Set(n)
		ed.refresh()
		return nil
	}
	s.pick = p
}

// pickRef opens the picker for a field naming one entry, cur.
func (ed *Editor) pickRef(i int, cur reflect.Value, all []schema.Option, byGroup map[catalog.GroupID]string) {
	h := ed.s.rows[i].ref
	at := -1
	el, text := cur, ""
	if cur.IsValid() && cur.Kind() == reflect.Pointer {
		el = reflect.Value{}
		if !cur.IsNil() {
			el = cur.Elem()
			text = refKey(*cur.Interface().(*model.Ref))
		}
	} else if cur.IsValid() && cur.Type() == refType {
		if ref := cur.Interface().(model.Ref); ref.Name != "" {
			text = refKey(ref)
		}
	} else if cur.IsValid() {
		text = cur.String()
	}
	if el.IsValid() && text != "" {
		if g, ok := ed.refOf(h, el); ok {
			at = slices.IndexFunc(all, func(o schema.Option) bool { return o.Value == byGroup[g] })
		} else { // kept as it is
			all = append([]schema.Option{{Value: text, Label: text + " (as written)"}}, all...)
			at = 0
		}
	}
	p := newPicker(ed.s.rows[i].full, all, false, false)
	p.short = false
	if at >= 0 {
		p.cur = at
	}
	p.onChoose = func(values []string) tea.Cmd {
		rr := &ed.s.rows[i]
		t := rr.target(ed.s.t.body())
		if t.Type() == refPtrType {
			t.Set(newRef(h, refPtrType.Elem(), values[0]).Addr())
		} else if t.Type() == refType {
			// Choosing the same monster again keeps the printing it has.
			picked := newRef(h, refType, values[0])
			if ed.sameThing(h.kind, t.Interface().(model.Ref), picked.Interface().(model.Ref)) {
				return nil
			}
			t.Set(picked)
		} else {
			t.SetString(values[0])
		}
		ed.refresh()
		return nil
	}
	ed.s.pick = p
}
