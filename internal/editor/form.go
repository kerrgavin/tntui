package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/schema"
)

// The form (T69, T70): a body as a list of rows, one per field, built from
// the field descriptions (schema.Desc) and a kind's layout hint. Rows read
// and write the body through reflection, so the preview and validation
// always see the body as edited. The rows follow the body: each item of a
// list of objects has rows of its own, so they're rebuilt after a change.

type rowKind int

const (
	rowText    rowKind = iota // a line of text
	rowMarkup                 // a line of text with {@tags}
	rowNumber                 // an int or a float
	rowFlag                   // a bool: enter toggles
	rowEnum                   // a code from a list: a picker
	rowMulti                  // a list of codes: a picker with toggles
	rowList                   // a list of strings or ints: comma-separated text
	rowEntries                // an entries tree: a text area, or $EDITOR (text form, T64)
	rowGroup                  // an object: its fields follow
	rowItems                  // a list of objects: its items follow
	rowItem                   // one item of a list of objects, when there are several
	rowJSON                   // anything else: $EDITOR as JSON
	rowBlock                  // text with a form of its own: a table row's roll (T91)
	rowRefs                   // other entries, or one: a search picker (T79, T72)
)

// locator finds a row's value in the body (a settable reflect.Value),
// creating missing elements, pointers and list items when create is set.
// ok is false when the value isn't there and create is false.
type locator func(root reflect.Value, create bool) (reflect.Value, bool)

type row struct {
	path  string // JSON path from the body: "time[0].unit"
	label string // its own: "Unit"
	full  string // with its groups': "Casting time · Unit"
	desc  schema.Desc
	kind  rowKind
	depth int
	at    locator

	// The innermost list item the row is in, or is: the list's path and
	// locator, and the index. item is -1 outside lists.
	listPath string
	list     locator
	item     int

	// pending is text that didn't parse, from $EDITOR or a text area,
	// kept so the next edit starts from it; errs are its problems, and
	// errLines their lines in it (from 1).
	pending  string
	errs     []string
	errLines map[int]bool

	ref   refHint    // rowRefs: what it names
	block *blockForm // rowBlock; on a list, all of it as text, for $EDITOR
	// part is set on the rows of a named entry in a list of them (T79):
	// "name" or "text", the part of the entries.Entries at the locator; or
	// partDoes, what the effect there does.
	part string
	// blank makes a new item for the list the row is in; nil: a zero item.
	blank func() reflect.Value
}

// hint is a kind's layout: the order of its top-level fields (others
// follow in declaration order) and fields left out of the form. Paths in
// a hint leave out list indexes: "saves.name" is every save's name.
type hint struct {
	order  []string
	hidden map[string]bool
	// labels names a fixed array's items ("abilities": Strength, …).
	labels map[string][]string
	// only shows just one field of each item of an array, on the item's
	// row: "abilities" → "score".
	only map[string]string
	// enums gives a field a list of values to pick from.
	enums map[string][]schema.Option
	// choices is the same for a field that takes only those values.
	choices map[string][]schema.Option
	// json edits a field as JSON in $EDITOR only.
	json map[string]bool
	// show puts derived fields in the form (T72): an item's type line,
	// which follows its type and rarity but can be typed over.
	show map[string]bool
	// refs makes a list a choice of other entries (T79).
	refs map[string]refHint
	// named shows card text that is a list of named entries (a stat
	// block's actions) as a list of items, each with a name and a text;
	// the value names one item ("Action").
	named map[string]string
	// blocks edits a field as text with a form of its own (T91).
	blocks map[string]*blockForm
	// lists lays out a list's rows its own way (T91).
	lists map[string]func(r row, cur reflect.Value) []row
}

var indexRe = regexp.MustCompile(`\[\d+\]`)

// hintPath is a path without list indexes, as hints name it.
func hintPath(path string) string { return indexRe.ReplaceAllString(path, "") }

var nodesType = reflect.TypeFor[entries.Nodes]()

// descsFunc returns a struct type's field descriptions.
type descsFunc func(reflect.Type) []schema.Desc

// buildRows lays out the rows for body, a pointer to a struct.
func buildRows(body any, h hint, descs descsFunc) []row {
	v := reflect.ValueOf(body).Elem()
	root := func(v reflect.Value, _ bool) (reflect.Value, bool) { return v, true }
	return walk(v.Type(), v, "", "", 0, root, h, descs, nil)
}

// inList is the list item a walk is inside.
type inList struct {
	path string
	at   locator
	item int
}

// walk lays out the rows for a struct of type t, whose value (invalid if
// absent) is cur.
func walk(t reflect.Type, cur reflect.Value, prefix, labelPrefix string, depth int, at locator, h hint, descs descsFunc, in *inList) []row {
	ds := descs(t)
	if prefix == "" && len(h.order) > 0 {
		ds = ordered(ds, h.order)
	}
	index := jsonFields(t)
	var out []row
	for _, d := range ds {
		path := d.Name
		if prefix != "" {
			path = prefix + "." + d.Name
		}
		hp := hintPath(path)
		if h.hidden[hp] || d.Derived && !h.show[hp] {
			continue
		}
		if opts, ok := h.enums[hp]; ok {
			d.Enum, d.Open = opts, true
		}
		if opts, ok := h.choices[hp]; ok {
			d.Enum = opts
		}
		idx, ok := index[d.Name]
		if !ok {
			continue
		}
		ft := t.FieldByIndex(idx).Type
		var fv reflect.Value
		if cur.IsValid() {
			fv = cur.FieldByIndex(idx)
		}
		fieldAt := func(root reflect.Value, create bool) (reflect.Value, bool) {
			v, ok := at(root, create)
			if !ok {
				return reflect.Value{}, false
			}
			return v.FieldByIndex(idx), true
		}
		full := d.Label
		if labelPrefix != "" {
			full = labelPrefix + " · " + d.Label
		}
		r := row{path: path, label: d.Label, full: full, desc: d, depth: depth, at: fieldAt, item: -1}
		if in != nil {
			r.listPath, r.list, r.item = in.path, in.at, in.item
		}
		switch {
		case ft == nodesType && h.named[hp] != "" && allNamed(fv):
			out = append(out, namedRows(r, fv, h.named[hp])...)
			continue
		case h.lists[hp] != nil:
			out = append(out, h.lists[hp](r, fv)...)
			continue
		case h.blocks[hp] != nil:
			r.kind, r.block = rowBlock, h.blocks[hp]
		case h.json[hp]:
			r.kind = rowJSON
		case h.refs[hp].kind != 0 && (ft.Kind() == reflect.Slice || ft.Kind() == reflect.String || ft == refPtrType || ft == refType):
			r.kind, r.ref = rowRefs, h.refs[hp]
		case ft == nodesType:
			r.kind = rowEntries
		case ft.Kind() == reflect.String && len(d.Enum) > 0:
			r.kind = rowEnum
		case ft.Kind() == reflect.String && d.As == schema.Markup:
			r.kind = rowMarkup
		case ft.Kind() == reflect.String:
			r.kind = rowText
		case isNumber(ft), ft.Kind() == reflect.Pointer && isNumber(ft.Elem()):
			r.kind = rowNumber
		case ft.Kind() == reflect.Bool:
			r.kind = rowFlag
		case ft.Kind() == reflect.Slice && ft.Elem().Kind() == reflect.String && (len(d.Enum) > 0 || d.Open):
			r.kind = rowMulti // Open with no options yet: tags before any are made
		case ft.Kind() == reflect.Slice && (ft.Elem().Kind() == reflect.String || ft.Elem().Kind() == reflect.Int):
			r.kind = rowList
		case ft.Kind() == reflect.Struct && descs(ft) != nil:
			r.kind = rowGroup
			out = append(out, r)
			out = append(out, walk(ft, fv, path, full, depth+1, fieldAt, h, descs, in)...)
			continue
		case ft.Kind() == reflect.Pointer && ft.Elem().Kind() == reflect.Struct && descs(ft.Elem()) != nil:
			r.kind = rowGroup
			out = append(out, r)
			elemAt := func(root reflect.Value, create bool) (reflect.Value, bool) {
				v, ok := fieldAt(root, create)
				if !ok {
					return reflect.Value{}, false
				}
				if v.IsNil() {
					if !create {
						return reflect.Value{}, false
					}
					v.Set(reflect.New(ft.Elem()))
				}
				return v.Elem(), true
			}
			var ev reflect.Value
			if fv.IsValid() && !fv.IsNil() {
				ev = fv.Elem()
			}
			out = append(out, walk(ft.Elem(), ev, path, full, depth+1, elemAt, h, descs, in)...)
			continue
		case ft.Kind() == reflect.Array && ft.Elem().Kind() == reflect.Struct && descs(ft.Elem()) != nil:
			// A fixed number of items, named by the hint.
			r.kind = rowGroup
			out = append(out, r)
			for i := range ft.Len() {
				label := strconv.Itoa(i + 1)
				if ls := h.labels[hp]; i < len(ls) {
					label = ls[i]
				}
				itemAt := func(root reflect.Value, create bool) (reflect.Value, bool) {
					v, ok := fieldAt(root, create)
					if !ok {
						return reflect.Value{}, false
					}
					return v.Index(i), true
				}
				ip := path + "[" + strconv.Itoa(i) + "]"
				var iv reflect.Value
				if fv.IsValid() {
					iv = fv.Index(i)
				}
				if only := h.only[hp]; only != "" {
					// The one field, on a row named for the item.
					for _, sub := range walk(ft.Elem(), iv, ip, full, depth+1, itemAt, hint{}, descs, in) {
						if sub.desc.Name == only {
							sub.label, sub.full = label, full+" · "+label
							out = append(out, sub)
						}
					}
					continue
				}
				out = append(out, row{path: ip, label: label, full: full + " · " + label, kind: rowGroup, depth: depth + 1, at: itemAt, item: -1})
				out = append(out, walk(ft.Elem(), iv, ip, full+" · "+label, depth+2, itemAt, h, descs, in)...)
			}
			continue
		case ft.Kind() == reflect.Slice && ft.Elem().Kind() == reflect.Struct && descs(ft.Elem()) != nil:
			// The list's row, then each item's fields: under a numbered
			// row of their own when there are several.
			r.kind = rowItems
			r.listPath, r.list, r.item = path, fieldAt, -1
			out = append(out, r)
			n := 0
			if fv.IsValid() {
				n = fv.Len()
			}
			for i := range n {
				itemAt := func(root reflect.Value, create bool) (reflect.Value, bool) {
					v, ok := fieldAt(root, create)
					if !ok || i >= v.Len() {
						return reflect.Value{}, false
					}
					return v.Index(i), true
				}
				ip := path + "[" + strconv.Itoa(i) + "]"
				here := &inList{path: path, at: fieldAt, item: i}
				itemDepth, itemLabel := depth+1, full
				if ft.Elem() == effectType {
					num := strconv.Itoa(i + 1)
					does := row{path: ip, label: num, full: full + " " + num, depth: depth + 1, at: itemAt, listPath: path, list: fieldAt, item: i}
					out = append(out, effectRows(does, fv.Index(i).Interface().(effect.Effect),
						walk(ft.Elem(), fv.Index(i), ip, does.full, depth+2, itemAt, h, descs, here))...)
					continue
				}
				if n > 1 {
					num := strconv.Itoa(i + 1)
					out = append(out, row{path: ip, label: num, full: full + " " + num, kind: rowItem,
						depth: depth + 1, at: itemAt, listPath: path, list: fieldAt, item: i,
						desc: schema.Desc{Help: d.Help}})
					itemDepth, itemLabel = depth+2, full+" "+num
				}
				out = append(out, walk(ft.Elem(), fv.Index(i), ip, itemLabel, itemDepth, itemAt, h, descs, here)...)
			}
			continue
		default:
			r.kind = rowJSON
		}
		out = append(out, r)
	}
	return out
}

func isNumber(t reflect.Type) bool {
	return t.Kind() == reflect.Int || t.Kind() == reflect.Float64
}

// numberText shows an int or a float.
func numberText(v reflect.Value) string {
	if v.Kind() == reflect.Float64 {
		return strconv.FormatFloat(v.Float(), 'f', -1, 64)
	}
	return strconv.Itoa(int(v.Int()))
}

// allNamed reports whether a node list is all named entries (empty names
// too), so it can be shown as a list of them.
func allNamed(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	for _, n := range v.Interface().(entries.Nodes) {
		if e, ok := n.(entries.Entries); !ok || e.Style != entries.StylePlain {
			return false
		}
	}
	return true
}

// namedRows lays out a list of named entries: the list's row, then for
// each item a row for its name (numbered) and one for its text.
func namedRows(r row, cur reflect.Value, one string) []row {
	blank := func() reflect.Value {
		var n entries.Node = entries.Entries{Name: "New " + strings.ToLower(one),
			Children: entries.Nodes{entries.Text("What it does.")}}
		return reflect.ValueOf(&n).Elem()
	}
	r.kind = rowItems
	r.listPath, r.list, r.item, r.blank = r.path, r.at, -1, blank
	out := []row{r}
	n := 0
	if cur.IsValid() {
		n = cur.Len()
	}
	for i := range n {
		itemAt := func(root reflect.Value, create bool) (reflect.Value, bool) {
			v, ok := r.at(root, create)
			if !ok || i >= v.Len() {
				return reflect.Value{}, false
			}
			return v.Index(i), true
		}
		num := strconv.Itoa(i + 1)
		ip := r.path + "[" + strconv.Itoa(i) + "]"
		item := row{at: itemAt, listPath: r.path, list: r.at, item: i, blank: blank, depth: r.depth + 1}
		name, text := item, item
		name.path, name.label, name.full, name.kind, name.part = ip, num, r.full+" "+num, rowMarkup, "name"
		name.desc = schema.Desc{Name: "name", Label: "Name", As: schema.Markup,
			Help: "The " + strings.ToLower(one) + "'s name, printed in bold before its text."}
		text.path, text.label, text.full, text.kind, text.part = ip+".entries", "Text", r.full+" "+num+" · Text", rowEntries, "text"
		text.depth = r.depth + 2
		text.desc = schema.Desc{Name: "entries", Label: "Text", Help: "What the " + strings.ToLower(one) + " does."}
		out = append(out, name, text)
	}
	return out
}

// ordered puts the descriptions named in order first, in that order.
func ordered(ds []schema.Desc, order []string) []schema.Desc {
	out := make([]schema.Desc, 0, len(ds))
	used := map[string]bool{}
	for _, name := range order {
		for _, d := range ds {
			if d.Name == name && !used[name] {
				out = append(out, d)
				used[name] = true
			}
		}
	}
	for _, d := range ds {
		if !used[d.Name] {
			out = append(out, d)
		}
	}
	return out
}

// jsonFields maps a struct's JSON field names to field indexes, embedded
// structs' fields included.
func jsonFields(t reflect.Type) map[string][]int {
	out := map[string][]int{}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" {
			name = f.Name
		}
		if name != "-" {
			out[name] = f.Index
		}
	}
	return out
}

// value returns the row's value, or an invalid Value when absent.
func (r *row) value(body any) reflect.Value {
	v, ok := r.at(reflect.ValueOf(body).Elem(), false)
	if !ok {
		return reflect.Value{}
	}
	if r.part == partDoes {
		return reflect.ValueOf(doesOf(v.Interface().(effect.Effect)))
	}
	if r.part != "" { // a copy: write goes through write
		e, ok := v.Interface().(entries.Entries)
		if !ok {
			return reflect.Value{}
		}
		return partOf(reflect.ValueOf(&e).Elem(), r.part)
	}
	return v
}

func partOf(e reflect.Value, part string) reflect.Value {
	if part == "name" {
		return e.FieldByName("Name")
	}
	return e.FieldByName("Children")
}

// write changes the row's value with f, creating what's missing.
func (r *row) write(body any, f func(v reflect.Value)) {
	if r.part == "" {
		f(r.target(body))
		return
	}
	slot, ok := r.at(reflect.ValueOf(body).Elem(), true)
	if !ok {
		return
	}
	if e, ok := slot.Addr().Interface().(*effect.Effect); ok {
		kind := reflect.New(reflect.TypeFor[string]()).Elem()
		f(kind)
		setDoes(e, kind.String())
		return
	}
	e, _ := slot.Interface().(entries.Entries)
	f(partOf(reflect.ValueOf(&e).Elem(), r.part))
	slot.Set(reflect.ValueOf(e))
}

// target returns the row's value for writing, creating what's missing.
func (r *row) target(body any) reflect.Value {
	v, _ := r.at(reflect.ValueOf(body).Elem(), true)
	return v
}

// display is the row's value as shown in the form.
func (r *row) display(body any) string {
	if r.pending != "" {
		return "(not saved: fix the problems)"
	}
	if r.kind == rowBlock {
		return r.block.show()
	}
	v := r.value(body)
	if !v.IsValid() {
		return ""
	}
	switch r.kind {
	case rowText, rowMarkup:
		return v.String()
	case rowNumber:
		if v.Kind() == reflect.Pointer { // optional: empty when unset
			if v.IsNil() {
				return ""
			}
			v = v.Elem()
		}
		return numberText(v)
	case rowFlag:
		if v.Bool() {
			return "yes"
		}
		return "no"
	case rowEnum:
		return optionLabel(r.desc, v.String())
	case rowMulti:
		var parts []string
		for i := range v.Len() {
			parts = append(parts, optionLabel(r.desc, v.Index(i).String()))
		}
		return strings.Join(parts, ", ")
	case rowList:
		var parts []string
		for i := range v.Len() {
			if el := v.Index(i); el.Kind() == reflect.String {
				parts = append(parts, el.String())
			} else {
				parts = append(parts, numberText(el))
			}
		}
		return strings.Join(parts, ", ")
	case rowEntries:
		ns := v.Interface().(entries.Nodes)
		if len(ns) == 0 {
			return ""
		}
		text := entries.Print(ns)
		first, _, _ := strings.Cut(text, "\n")
		if n := strings.Count(strings.TrimRight(text, "\n"), "\n"); n > 0 {
			first += fmt.Sprintf("  (+%d lines)", n)
		}
		return first
	case rowGroup, rowItem:
		return ""
	case rowItems:
		switch v.Len() {
		case 0:
			if v.Type() == effectsType && v.IsNil() {
				return "" // read from the text: its note says
			}
			return "none"
		case 1:
			return ""
		}
		return strconv.Itoa(v.Len())
	case rowRefs:
		if v.Kind() == reflect.Pointer { // one, as a *model.Ref: a monster's lair (T83)
			if v.IsNil() {
				return ""
			}
			ref := v.Interface().(*model.Ref)
			return ref.Name + " (" + ref.Source + ")"
		}
		if v.Kind() == reflect.String { // one: "Longsword|XPHB"
			name, src, ok := strings.Cut(v.String(), "|")
			if ok && src != "" {
				return name + " (" + src + ")"
			}
			return name
		}
		if v.Type() == refType { // one: a creature's monster (T89)
			return refName(v)
		}
		var parts []string
		for i := range v.Len() {
			parts = append(parts, refName(v.Index(i)))
		}
		return strings.Join(parts, ", ")
	case rowJSON:
		b, _ := json.Marshal(v.Interface())
		if string(b) == "null" || string(b) == "[]" || string(b) == "{}" {
			return ""
		}
		return string(b)
	}
	return ""
}

func optionLabel(d schema.Desc, value string) string {
	if value == "" {
		return ""
	}
	for _, o := range d.Enum {
		if o.Value == value {
			if o.Label == "" || o.Label == o.Value {
				return o.Value
			}
			return o.Label
		}
	}
	return value
}

// text is the row's value as one-line edit text.
func (r *row) text(body any) string {
	if r.block != nil {
		return r.block.print()
	}
	v := r.value(body)
	if !v.IsValid() {
		return ""
	}
	switch r.kind {
	case rowNumber, rowList:
		return r.display(body)
	}
	return v.String()
}

// setText stores one-line edit text, or explains why it can't.
func (r *row) setText(body any, s string) error {
	if r.block != nil {
		if errs := r.block.read(s); len(errs) > 0 {
			return errors.New(errs[0].msg)
		}
		return nil
	}
	switch r.kind {
	case rowNumber:
		s = strings.TrimPrefix(strings.TrimSpace(s), "+")
		v := r.target(body)
		if s == "" && v.Kind() == reflect.Pointer {
			v.Set(reflect.Zero(v.Type()))
			return nil
		}
		if s == "" {
			s = "0"
		}
		num := v
		if v.Kind() == reflect.Pointer {
			num = reflect.New(v.Type().Elem()).Elem()
		}
		if num.Kind() == reflect.Float64 {
			f, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return fmt.Errorf("%q isn't a number", s)
			}
			num.SetFloat(f)
		} else {
			n, err := strconv.Atoi(s)
			if err != nil {
				return fmt.Errorf("%q isn't a whole number", s)
			}
			num.SetInt(int64(n))
		}
		if v.Kind() == reflect.Pointer {
			v.Set(num.Addr())
		}
	case rowMulti: // "other…" in a picker: one more value
		if s = strings.TrimSpace(s); s != "" {
			v := r.target(body)
			v.Set(reflect.Append(v, reflect.ValueOf(s)))
		}
	case rowList:
		v := r.target(body)
		items := reflect.MakeSlice(v.Type(), 0, 4)
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			if v.Type().Elem().Kind() == reflect.Int {
				n, err := strconv.Atoi(p)
				if err != nil {
					return fmt.Errorf("%q isn't a whole number", p)
				}
				items = reflect.Append(items, reflect.ValueOf(n))
			} else {
				items = reflect.Append(items, reflect.ValueOf(p))
			}
		}
		if items.Len() == 0 {
			v.Set(reflect.Zero(v.Type()))
		} else {
			v.Set(items)
		}
	default:
		r.write(body, func(v reflect.Value) { v.SetString(s) })
	}
	return nil
}

// editText is what $EDITOR starts with: the entries text form, or JSON.
func (r *row) editText(body any) string {
	if r.pending != "" {
		return r.pending
	}
	if r.block != nil {
		return r.block.print()
	}
	v := r.value(body)
	switch r.kind {
	case rowEntries:
		if !v.IsValid() {
			return ""
		}
		return entries.Print(v.Interface().(entries.Nodes))
	case rowText, rowMarkup:
		if !v.IsValid() || v.String() == "" {
			return ""
		}
		return v.String() + "\n"
	}
	if !v.IsValid() {
		return "null\n"
	}
	b, err := json.MarshalIndent(v.Interface(), "", "  ")
	if err != nil {
		return "null\n"
	}
	return string(b) + "\n"
}

// setEditText reads text back from $EDITOR. Problems leave the body as it
// was and keep the text pending.
func (r *row) setEditText(body any, text string) {
	r.pending, r.errs, r.errLines = "", nil, nil
	if r.block != nil {
		if errs := r.block.read(text); len(errs) > 0 {
			r.pending, r.errLines = text, map[int]bool{}
			for _, e := range errs {
				r.errs = append(r.errs, e.msg)
				r.errLines[e.line] = true
			}
		}
		return
	}
	if r.kind == rowEntries {
		ns, errs := entries.Parse(text)
		if len(errs) > 0 {
			r.pending, r.errLines = text, map[int]bool{}
			for _, e := range errs {
				r.errs = append(r.errs, e.Error())
				r.errLines[e.Line] = true
			}
			return
		}
		if strings.TrimSpace(text) == "" {
			ns = nil
		}
		r.write(body, func(v reflect.Value) { v.Set(reflect.ValueOf(ns)) })
		return
	}
	if r.kind == rowText || r.kind == rowMarkup { // one line: lines join
		r.write(body, func(v reflect.Value) { v.SetString(strings.Join(strings.Fields(text), " ")) })
		return
	}
	t := r.target(body)
	nv := reflect.New(t.Type())
	if err := json.Unmarshal([]byte(text), nv.Interface()); err != nil {
		r.pending, r.errs = text, []string{"JSON: " + err.Error()}
		return
	}
	t.Set(nv.Elem())
}

// owns reports whether a problem path belongs to the row: the row's path
// or a path inside it.
func (r *row) owns(path string) bool {
	return path == r.path || strings.HasPrefix(path, r.path+".") || strings.HasPrefix(path, r.path+"[")
}

// List items (T70). Each works on the list holding the row: a list's own
// row, an item's row, or a field in an item. They return the index of the
// item to show next.

// inItems reports whether the row is a list of objects, or in one.
func (r *row) inItems() bool { return r.list != nil }

// addItem inserts a blank item after the row's item, or before it; on the
// list's own row, at the end (or the start).
func (r *row) addItem(body any, before bool) int {
	l, _ := r.list(reflect.ValueOf(body).Elem(), true)
	at := l.Len()
	switch {
	case r.item >= 0 && before:
		at = r.item
	case r.item >= 0:
		at = r.item + 1
	case before:
		at = 0
	}
	n := reflect.MakeSlice(l.Type(), 0, l.Len()+1)
	n = reflect.AppendSlice(n, l.Slice(0, at))
	if r.blank != nil {
		n = reflect.Append(n, r.blank())
	} else {
		n = reflect.Append(n, reflect.Zero(l.Type().Elem()))
	}
	n = reflect.AppendSlice(n, l.Slice(at, l.Len()))
	l.Set(n)
	return at
}

// deleteItem removes the row's item; ok is false outside an item.
func (r *row) deleteItem(body any) (next int, ok bool) {
	if r.item < 0 {
		return 0, false
	}
	l, ok := r.list(reflect.ValueOf(body).Elem(), false)
	if !ok || r.item >= l.Len() {
		return 0, false
	}
	n := reflect.MakeSlice(l.Type(), 0, l.Len()-1)
	n = reflect.AppendSlice(n, l.Slice(0, r.item))
	n = reflect.AppendSlice(n, l.Slice(r.item+1, l.Len()))
	if n.Len() == 0 && l.Type() != effectsType { // no effects is something to say
		n = reflect.Zero(l.Type()) // an empty list is left out of the JSON
	}
	l.Set(n)
	return min(r.item, max(l.Len()-1, 0)), true
}

// moveItem swaps the row's item with the next (dir 1) or previous (-1).
func (r *row) moveItem(body any, dir int) (next int, ok bool) {
	if r.item < 0 {
		return 0, false
	}
	l, ok := r.list(reflect.ValueOf(body).Elem(), false)
	j := r.item + dir
	if !ok || j < 0 || j >= l.Len() {
		return 0, false
	}
	a, b := l.Index(r.item), l.Index(j)
	tmp := reflect.New(a.Type()).Elem()
	tmp.Set(a)
	a.Set(b)
	b.Set(tmp)
	return j, true
}
