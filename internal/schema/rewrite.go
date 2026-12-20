package schema

import (
	"reflect"

	"tntui/internal/entries"
)

var unknownNode = reflect.TypeOf(entries.Unknown{})

// RewriteText replaces every string in a body (a pointer to it), through
// pointers, interfaces, structs, slices and maps, with fn's result, and
// sums fn's counts. Unknown entries nodes are left as they are. The
// builder uses it for SRD links (T54), the store for renames (T68).
func RewriteText(body any, fn func(string) (string, int)) int {
	return rewriteText(reflect.ValueOf(body), fn)
}

func rewriteText(v reflect.Value, fn func(string) (string, int)) int {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			return rewriteText(v.Elem(), fn)
		}
	case reflect.Interface:
		if v.IsNil() {
			return 0
		}
		// Interface contents aren't settable: rewrite a copy, put it back.
		cp := reflect.New(v.Elem().Type()).Elem()
		cp.Set(v.Elem())
		n := rewriteText(cp, fn)
		if n > 0 && v.CanSet() {
			v.Set(cp)
		}
		return n
	case reflect.String:
		s, n := fn(v.String())
		if n > 0 && v.CanSet() {
			v.SetString(s)
		}
		return n
	case reflect.Struct:
		if v.Type() == unknownNode {
			return 0
		}
		n := 0
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				n += rewriteText(v.Field(i), fn)
			}
		}
		return n
	case reflect.Slice, reflect.Array:
		n := 0
		for i := 0; i < v.Len(); i++ {
			n += rewriteText(v.Index(i), fn)
		}
		return n
	case reflect.Map:
		n := 0
		iter := v.MapRange()
		for iter.Next() {
			cp := reflect.New(iter.Value().Type()).Elem()
			cp.Set(iter.Value())
			if m := rewriteText(cp, fn); m > 0 {
				v.SetMapIndex(iter.Key(), cp)
				n += m
			}
		}
		return n
	}
	return 0
}
