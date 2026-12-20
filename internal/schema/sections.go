package schema

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Part is one documented structure of the schema: the manifest, a body
// type (with the kinds that use it), lore, or an entries node type.
type Part struct {
	Title  string // e.g. "body.Monster", "node \"table\""
	Kinds  []model.Kind
	Fields []Field
}

// Parts lists every structure of the content schema, in a stable order:
// the manifest, the bodies (by first kind), lore, then the entries nodes
// by tag.
func Parts() []Part {
	out := []Part{{Title: "manifest", Fields: Shape(reflect.TypeFor[pack.Manifest]())}}
	byType := map[reflect.Type]*Part{}
	var order []reflect.Type
	for _, k := range Kinds() {
		t := bodyTypes[k]
		if byType[t] == nil {
			byType[t] = &Part{Title: t.String(), Fields: Shape(t)}
			order = append(order, t)
		}
		byType[t].Kinds = append(byType[t].Kinds, k)
	}
	for _, t := range order {
		out = append(out, *byType[t])
	}
	out = append(out, Part{Title: "lore (body.Lore)", Fields: Shape(reflect.TypeFor[body.Lore]())})
	for _, tag := range entries.NodeTags() {
		t := reflect.TypeOf(entries.NewNode(tag)).Elem()
		out = append(out, Part{Title: fmt.Sprintf("node %q (%s)", tag, t), Fields: Shape(t)})
	}
	return out
}

// Golden renders Parts as the plain text the shape golden file pins.
func Golden() string {
	var b strings.Builder
	for _, p := range Parts() {
		fmt.Fprintf(&b, "## %s", p.Title)
		if len(p.Kinds) > 0 {
			names := make([]string, len(p.Kinds))
			for i, k := range p.Kinds {
				names[i] = k.String()
			}
			fmt.Fprintf(&b, " [%s]", strings.Join(names, " "))
		}
		b.WriteString("\n")
		for _, f := range p.Fields {
			opt := ""
			if f.OmitEmpty {
				opt = " omitempty"
			}
			fmt.Fprintf(&b, "%s %s%s\n", f.Path, f.Type, opt)
		}
	}
	return b.String()
}

// Breaking returns the fields of the golden text old that new lacks, as
// "part: field type": removed fields, renamed fields and changed types,
// which older packs can't follow without a migration. Added fields, and
// fields that only gained or lost omitempty, are compatible.
func Breaking(old, new string) []string {
	have := map[string]bool{}
	for _, k := range goldenKeys(new) {
		have[k] = true
	}
	var out []string
	for _, k := range goldenKeys(old) {
		if !have[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func goldenKeys(text string) []string {
	var out []string
	part := ""
	for _, l := range strings.Split(text, "\n") {
		switch {
		case l == "":
		case strings.HasPrefix(l, "## "):
			part, _, _ = strings.Cut(strings.TrimPrefix(l, "## "), " [")
		default:
			out = append(out, part+": "+strings.TrimSuffix(l, " omitempty"))
		}
	}
	return out
}

// NewParts returns the parts (bodies, node types) and kinds in new that
// old lacks. Older builds can't read packs that use them (an unknown node
// type is a decode error), so they need a Version bump, though no
// migration.
func NewParts(old, new string) []string {
	have := map[string]bool{}
	for _, p := range goldenParts(old) {
		have[p] = true
	}
	var out []string
	for _, p := range goldenParts(new) {
		if !have[p] {
			out = append(out, p)
		}
	}
	return out
}

// goldenParts lists a golden text's part titles and, as "kind k", the
// kinds in their headers.
func goldenParts(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "## ") {
			continue
		}
		p, kinds, _ := strings.Cut(strings.TrimPrefix(l, "## "), " [")
		out = append(out, p)
		for _, k := range strings.Fields(strings.TrimSuffix(kinds, "]")) {
			out = append(out, "kind "+k)
		}
	}
	return out
}
