package schema

import (
	"reflect"
	"strings"

	"tntui/internal/effect"
)

// Type is what a field holds, as the editor and the validator see it,
// beyond its Go type: a string may be plain text, markup, dice or a code.
type Type uint8

// Field types. Auto takes the type from Go: text, number, flag, list,
// object or entries.
const (
	Auto      Type = iota
	Markup         // a line of text that may hold {@tags}
	Dice           // a dice expression: "2d6", "10d10 + 30"
	CR             // a challenge rating: "0", "1/8", "1/4", "1/2", "1"–"30"
	RefString      // an entry ref as text, "Name|Source"
)

func (t Type) String() string {
	switch t {
	case Markup:
		return "markup"
	case Dice:
		return "dice"
	case CR:
		return "CR"
	case RefString:
		return "ref (Name|Source)"
	}
	return ""
}

// Option is one allowed value of a coded field, with its label.
type Option struct{ Value, Label string }

// Desc describes one JSON field of a body struct (T62): what it means and
// what it may hold. One description per Go struct type and field drives
// validation, the spec's field tables and the editor's forms.
type Desc struct {
	Name  string // the JSON name
	Label string // e.g. "Hit points"
	Help  string // what it holds, one or two sentences
	// Required fields must be set: a non-empty string or list, a non-nil
	// pointer. Numbers and flags are always written, so it doesn't apply.
	Required bool
	As       Type
	// Enum lists the allowed values (of the field, or of each item of a
	// list). With Open, they are suggestions and other values pass.
	Enum []Option
	Open bool
	// Min and Max bound a number, when Max > 0.
	Min, Max int
	// Derived marks display text the builder computes from other data
	// (e.g. an item's type line). An editor fills it in, or lets you type
	// it.
	Derived bool
}

// descs holds every body struct's field descriptions, in declaration
// order (see descs.go).
var descs = map[reflect.Type][]Desc{}

func describe[T any](ds ...Desc) {
	t := reflect.TypeFor[T]()
	if _, dup := descs[t]; dup {
		panic("schema: " + t.String() + " described twice")
	}
	if f, ok := t.FieldByName("Effects"); ok && len(f.Index) == 1 && f.Type == reflect.TypeFor[[]effect.Effect]() {
		ds = append(ds, effectsF(), scriptF())
	}
	if f, ok := t.FieldByName("Tags"); ok && f.Type == reflect.TypeFor[[]string]() && isBody(t) {
		ds = append(ds, tagsF()) // every entry kind's last field (T74)
	}
	descs[t] = ds
}

// isBody reports whether t is an entry kind's body type.
func isBody(t reflect.Type) bool {
	for _, bt := range bodyTypes {
		if bt == t {
			return true
		}
	}
	return false
}

func tagsF() Desc {
	return f("tags", "Tags", "Your own labels, for filtering: curse, playtest, setting:eberron-lite. #curse in a filter finds them.")
}

// Fields returns the field descriptions of struct type t, in declaration
// order (embedded structs' fields inline), or nil if it has none.
func Fields(t reflect.Type) []Desc { return descs[t] }

// DescOf returns the description of struct type t's JSON field name.
func DescOf(t reflect.Type, name string) (Desc, bool) {
	for _, d := range descs[t] {
		if d.Name == name {
			return d, true
		}
	}
	return Desc{}, false
}

// opt adjusts a Desc; see f.
type opt func(*Desc)

// f builds a Desc: f("level", "Level", "0 for a cantrip.", rng(0, 9)).
func f(name, label, help string, opts ...opt) Desc {
	d := Desc{Name: name, Label: label, Help: help}
	for _, o := range opts {
		o(&d)
	}
	return d
}

var (
	req     opt = func(d *Desc) { d.Required = true }
	derived opt = func(d *Desc) { d.Derived = true }
)

func as(t Type) opt { return func(d *Desc) { d.As = t } }

func rng(lo, hi int) opt { return func(d *Desc) { d.Min, d.Max = lo, hi } }

// enum takes "value=Label" pairs (or bare values, their own label).
func enum(vals ...string) opt {
	return func(d *Desc) {
		for _, v := range vals {
			val, label, ok := strings.Cut(v, "=")
			if !ok {
				label = val
			}
			d.Enum = append(d.Enum, Option{val, label})
		}
	}
}

// suggest is enum with other values allowed.
func suggest(vals ...string) opt {
	e := enum(vals...)
	return func(d *Desc) { e(d); d.Open = true }
}
