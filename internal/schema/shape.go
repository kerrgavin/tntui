package schema

import (
	"encoding"
	"fmt"
	"reflect"
	"strings"

	"tntui/internal/entries"
)

// Field is one JSON field of a body, flattened: nested structs give paths
// like "hp.average", lists "ac[].from".
type Field struct {
	// Owner and Name are the struct type that declares the field and its
	// JSON name, to look up its Desc.
	Owner     reflect.Type
	Name      string
	Path      string
	Type      string // "string", "int", "bool", "entries", "[]string", "map[string]int", …
	OmitEmpty bool
}

var (
	nodesType = reflect.TypeFor[entries.Nodes]()
	nodeType  = reflect.TypeFor[entries.Node]()
	textType  = reflect.TypeFor[encoding.TextMarshaler]()
)

// Shape lists t's JSON fields in declaration order. It is what the golden
// test pins: a change to it is a schema change.
func Shape(t reflect.Type) []Field {
	var out []Field
	shape(t, "", map[reflect.Type]bool{}, &out)
	return out
}

func shape(t reflect.Type, prefix string, seen map[reflect.Type]bool, out *[]Field) {
	seen[t] = true
	defer delete(seen, t)
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			shape(f.Type, prefix, seen, out) // embedded: fields inline
			continue
		}
		if name == "" {
			name = f.Name
		}
		field(t, name, f.Type, prefix+name, strings.Contains(opts, "omitempty"), seen, out)
	}
}

// field adds path's entry (and, for structs, its children's).
func field(owner reflect.Type, jsonName string, t reflect.Type, path string, omit bool, seen map[reflect.Type]bool, out *[]Field) {
	opt := ""
	if t.Kind() == reflect.Pointer {
		t, opt = t.Elem(), "?" // may be null
	}
	name, inner := typeName(t)
	if inner != nil && seen[inner] { // e.g. a damage modifier's sub-list
		name, inner = name+" (like "+strings.TrimSuffix(path[:strings.LastIndex(path+".", ".")], "[]")+")", nil
	}
	*out = append(*out, Field{Owner: owner, Name: jsonName, Path: path, Type: name + opt, OmitEmpty: omit})
	if inner != nil {
		suffix := "."
		if inner != t {
			suffix = "[]."
		}
		shape(inner, path+suffix, seen, out)
	}
}

// typeName names t as the JSON sees it, and returns the struct whose fields
// follow (t itself, or a list's element), if any.
func typeName(t reflect.Type) (string, reflect.Type) {
	switch {
	case t == nodesType:
		return "entries", nil
	case t == nodeType:
		return "entry", nil
	case t.Implements(textType):
		return "string (" + t.Name() + ")", nil
	}
	switch t.Kind() {
	case reflect.Struct:
		return "object", t
	case reflect.Slice, reflect.Array:
		el := t.Elem()
		if el.Kind() == reflect.Pointer {
			el = el.Elem()
		}
		n, inner := typeName(el)
		if inner != nil {
			return "[]object", inner
		}
		return "[]" + n, nil
	case reflect.Map:
		n, _ := typeName(t.Elem())
		return fmt.Sprintf("map[%s]%s", t.Key().Kind(), n), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "int", nil
	case reflect.Float32, reflect.Float64:
		return "number", nil
	case reflect.Interface:
		return "any", nil
	}
	return t.Kind().String(), nil
}
