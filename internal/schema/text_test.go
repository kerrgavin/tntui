package schema

import (
	"encoding/json"
	"reflect"
	"regexp"
	"testing"

	"tntui/internal/entries"
	"tntui/internal/pack"
)

// eachNodes calls fn for every entries tree in a body.
func eachNodes(b any, fn func(entries.Nodes)) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			if v.Type() == nodesType {
				fn(v.Interface().(entries.Nodes))
				return
			}
			for i := range v.Len() {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(b))
}

// T64 acceptance: every entries tree in every official body prints to
// text that parses back to the same tree, and under 1% of nodes need the
// JSON fallback.
func TestRealEntriesText(t *testing.T) {
	nodes, trees, fallback := 0, 0, map[string]int{}
	tagRe := regexp.MustCompile(`\{=json (?:\{"t":"([a-z]+)"|("))`)
	eachBody(t, func(row pack.IndexRow, b any) {
		eachNodes(b, func(ns entries.Nodes) {
			if len(ns) == 0 {
				return
			}
			trees++
			entries.Walk(ns, func(entries.Node) bool { nodes++; return true })
			text := entries.Print(ns)
			got, errs := entries.Parse(text)
			a, _ := json.Marshal(ns)
			g, _ := json.Marshal(got)
			if len(errs) > 0 || string(a) != string(g) {
				t.Errorf("%v: round trip failed (%v)\ntext:\n%s\nwant %s\n got %s", row.Ref(), errs, text, a, g)
			}
			for _, m := range tagRe.FindAllStringSubmatch(text, -1) {
				k := m[1]
				if m[2] != "" {
					k = "text"
				}
				fallback[k]++
			}
		})
	})
	n := 0
	for k, c := range fallback {
		n += c
		t.Logf("JSON fallback: %d %s", c, k)
	}
	t.Logf("%d trees, %d nodes, %d (%.2f%%) as JSON", trees, nodes, n, 100*float64(n)/float64(nodes))
	if float64(n) > 0.01*float64(nodes) {
		t.Errorf("%d of %d nodes need JSON", n, nodes)
	}
}
