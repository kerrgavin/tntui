package schema

import (
	"fmt"
	"strings"

	"tntui/internal/markup"
	"tntui/internal/model"
)

// SpecSections returns the generated sections of docs/content-schema.md by
// name. The doc marks each with <!-- generated:name --> and
// <!-- end generated:name -->; spec_test.go keeps them current.
func SpecSections() map[string]string {
	return map[string]string{
		"kinds":  specKinds(),
		"facets": specFacets(),
		"fields": specFields(),
		"tags":   specTags(),
	}
}

func specKinds() string {
	var b strings.Builder
	b.WriteString("| Kind | Body | Link tag | Default link source |\n|---|---|---|---|\n")
	tags := map[model.Kind][]string{}
	for _, t := range markup.TagNames(markup.ClassLink) {
		if k, ok := markup.LinkKind(t); ok {
			for _, lk := range model.LinkKinds(k) { // {@item} finds base items too
				tags[lk] = append(tags[lk], "`{@"+t+"}`")
			}
		}
	}
	for _, k := range Kinds() {
		tag := strings.Join(tags[k], ", ")
		if tag == "" {
			tag = "—"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s |\n", k, bodyTypes[k], tag, k.DefaultSource())
	}
	return b.String()
}

func specFields() string {
	var b strings.Builder
	for i, p := range Parts() {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "#### %s\n\n", p.Title)
		if len(p.Kinds) > 0 {
			names := make([]string, len(p.Kinds))
			for i, k := range p.Kinds {
				names[i] = "`" + k.String() + "`"
			}
			fmt.Fprintf(&b, "Kinds: %s.\n\n", strings.Join(names, ", "))
		}
		if len(p.Fields) == 0 {
			b.WriteString("No fields.\n")
			continue
		}
		if _, ok := DescOf(p.Fields[0].Owner, p.Fields[0].Name); !ok {
			b.WriteString("| Field | Type |\n|---|---|\n")
			for _, f := range p.Fields {
				fmt.Fprintf(&b, "| `%s` | %s |\n", f.Path, cell(f.Type))
			}
			continue
		}
		b.WriteString("| Field | Type | Required | Meaning |\n|---|---|---|---|\n")
		for _, f := range p.Fields {
			d, _ := DescOf(f.Owner, f.Name)
			typ := f.Type
			if d.As != Auto {
				typ = strings.Replace(typ, "string", d.As.String(), 1)
			}
			req := ""
			if d.Required {
				req = "yes"
			}
			meaning := "**" + d.Label + ".** " + d.Help
			if len(d.Enum) > 0 {
				vals := make([]string, len(d.Enum))
				for i, o := range d.Enum {
					vals[i] = "`" + o.Value + "`"
					if o.Label != o.Value {
						vals[i] += " " + o.Label
					}
				}
				word := "One of"
				if d.Open {
					word = "Usually"
				}
				meaning += " " + word + ": " + strings.Join(vals, ", ") + "."
			}
			if d.Max > 0 {
				meaning += fmt.Sprintf(" %d–%d.", d.Min, d.Max)
			}
			if d.Derived {
				meaning += " _Derived: the builder writes it from other data._"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", f.Path, cell(typ), req, cell(meaning))
		}
	}
	return b.String()
}

func specTags() string {
	var b strings.Builder
	list := func(title string, names []string) {
		for i, n := range names {
			names[i] = "`" + n + "`"
		}
		fmt.Fprintf(&b, "**%s** (%d): %s.\n\n", title, len(names), strings.Join(names, ", "))
	}
	list("Style", markup.TagNames(markup.ClassStyle))
	list("Mechanic", markup.TagNames(markup.ClassMechanic))
	var follow, text []string
	for _, t := range markup.TagNames(markup.ClassLink) {
		if _, ok := markup.LinkKind(t); ok {
			follow = append(follow, t)
		} else {
			text = append(text, t)
		}
	}
	list("Links to entries", follow)
	list("Links shown as text", text)
	return strings.TrimSuffix(b.String(), "\n")
}

// cell escapes a Markdown table cell's pipes and braces-free newlines.
func cell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func specFacets() string {
	var b strings.Builder
	b.WriteString("| Kind | Facet | Values |\n|---|---|---|\n")
	for _, k := range Kinds() {
		for _, d := range facetDocs[k] {
			fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", k, d.Key, cell(d.Meaning))
		}
	}
	return b.String()
}
