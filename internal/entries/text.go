package entries

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// The text form of an entries tree (T64): what the editor's text areas
// and $EDITOR show, and what export writes. docs/content-schema.md
// documents the syntax. In short:
//
//	A paragraph is a text node.
//
//	**Nimble Escape.** A named entry; its first text follows the name.
//	  Further children are indented two spaces.
//
//	- a list item
//	- **Named Item.** a list item with a name
//
//	::: table Caption
//	  | d6 | Effect |
//	  |-- col-2 text-center --|-- col-10 --|
//	  | {=roll 1-3} | Something happens. |
//
//	::: inset Sidebar Title
//	  Other containers are directives with indented children.
//
// Anything the syntax can't express exactly is written as one line of
// JSON, {=json …}, so Parse(Print(n)) always gives n back.

// Print writes nodes in the text form.
func Print(ns Nodes) string {
	var b strings.Builder
	for i, n := range ns {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(printNode(n))
	}
	return b.String()
}

// printNode writes one node at indent 0, ending in a newline. It checks
// the result parses back to n, and writes JSON when it doesn't.
func printNode(n Node) string {
	if s, ok := render(n); ok && parsesTo(s, n) {
		return s
	}
	return jsonLine(n) + "\n"
}

// parsesTo reports whether s parses to exactly n.
func parsesTo(s string, n Node) bool {
	got, errs := Parse(s)
	return len(errs) == 0 && len(got) == 1 && same(got[0], n)
}

// same compares nodes by their pack encoding, so nil and empty lists are
// equal.
func same(a, b Node) bool {
	ja, err1 := json.Marshal(Nodes{a})
	jb, err2 := json.Marshal(Nodes{b})
	return err1 == nil && err2 == nil && bytes.Equal(ja, jb)
}

func jsonLine(n Node) string {
	b, err := json.Marshal(Nodes{n})
	if err != nil {
		return "{=json null}"
	}
	return "{=json " + string(b[1:len(b)-1]) + "}"
}

// indent prefixes every non-empty line of s with two spaces.
func indent(s string) string {
	lines := strings.SplitAfter(s, "\n")
	var b strings.Builder
	for _, l := range lines {
		if l != "" && l != "\n" {
			b.WriteString("  ")
		}
		b.WriteString(l)
	}
	return b.String()
}

// children writes nodes as an indented block.
func children(ns Nodes) string { return indent(Print(ns)) }

// render writes n without the JSON fallback; ok is false for nodes the
// syntax has no form for.
func render(n Node) (string, bool) {
	switch n := n.(type) {
	case Text:
		return escapeLead(string(n)) + "\n", !strings.Contains(string(n), "\n\n")
	case Entries:
		return renderEntries(n), true
	case Inset:
		kind := map[InsetStyle]string{InsetPlain: "inset", InsetReadAloud: "readaloud", InsetVariant: "variant"}[n.Style]
		if kind == "" {
			return "", false
		}
		return directive(kind, nil, n.Name) + children(n.Children), true
	case Quote:
		return directive("quote", attrs{{"by", n.By}, {"from", n.From}}, "") + children(n.Children), true
	case List:
		if n.Name == "" && n.Style == "" && n.Columns == 0 && len(n.Items) > 0 {
			return renderItems(n.Items), true
		}
		return directive("list", attrs{{"style", n.Style}, {"columns", itoa(n.Columns)}}, n.Name) +
			indent(renderItems(n.Items)), true
	case ListItem:
		kind := "item"
		if n.Sub {
			kind = "subitem"
		}
		return directive(kind, nil, n.Name) + children(n.Children), true
	case Table:
		return renderTable(n)
	case RollCell, Dice, Bonus:
		s, ok := renderCell(n)
		return s + "\n", ok
	case Rule:
		return "---\n", true
	case Statblock:
		return directive("statblock", attrs{{"tag", n.Tag}, {"source", n.Source}}, n.Name), true
	case Image:
		return directive("image", attrs{{"href", n.Href}, {"title", n.Title}, {"credit", n.Credit}}, ""), true
	case Link:
		return directive("link", attrs{{"href", n.Href}}, n.Text), true
	case AbilityFormula:
		attack := ""
		if n.Attack {
			attack = "true"
		}
		return directive("formula", attrs{{"attributes", strings.Join(n.Attributes, ",")}, {"attack", attack}}, n.Name), true
	}
	return "", false // Spellcasting, RefEntry, Unknown: JSON
}

var entriesKinds = map[EntriesStyle]string{StylePlain: "entries", StyleSection: "section", StyleInline: "inline",
	StyleOptions: "options", StyleVariantInner: "variant-inner", StyleVariantSub: "variant-sub"}

func renderEntries(n Entries) string {
	if n.Style == StylePlain && n.Name != "" && !strings.Contains(n.Name, ".**") && !strings.Contains(n.Name, "\n") {
		head := "**" + n.Name + ".**"
		rest := n.Children
		if len(rest) > 0 {
			if t, ok := rest[0].(Text); ok && t != "" && !strings.Contains(string(t), "\n") {
				head += " " + string(t)
				rest = rest[1:]
			}
		}
		return head + "\n" + children(rest)
	}
	return directive(entriesKinds[n.Style], attrs{{"count", itoa(n.Count)}}, n.Name) + children(n.Children)
}

// renderItems writes list items, one "- " line each (with indented
// children), falling back to JSON per item.
func renderItems(items Nodes) string {
	var b strings.Builder
	for _, it := range items {
		s, ok := renderItem(it)
		if !ok || !itemParsesTo(s, it) {
			s = "- " + jsonLine(it) + "\n"
		}
		b.WriteString(s)
	}
	return b.String()
}

func itemParsesTo(s string, it Node) bool {
	got, errs := Parse(s)
	if len(errs) > 0 || len(got) != 1 {
		return false
	}
	l, ok := got[0].(List)
	return ok && len(l.Items) == 1 && same(l.Items[0], it)
}

func renderItem(it Node) (string, bool) {
	switch it := it.(type) {
	case Text:
		if strings.Contains(string(it), "\n") || it == "" {
			return "", false
		}
		return "- " + escapeLead(string(it)) + "\n", true
	case ListItem:
		if it.Name == "" || strings.Contains(it.Name, ".**") {
			return "", false
		}
		mark := "- "
		if it.Sub {
			mark = "-- "
		}
		head := mark + "**" + it.Name + ".**"
		rest := it.Children
		if len(rest) > 0 {
			if t, ok := rest[0].(Text); ok && t != "" && !strings.Contains(string(t), "\n") {
				head += " " + string(t)
				rest = rest[1:]
			}
		}
		return head + "\n" + children(rest), true
	}
	return "-\n" + indent(printNode(it)), true
}

func renderTable(t Table) (string, bool) {
	var b strings.Builder
	if len(t.ColLabels) > 0 {
		cells := make([]string, len(t.ColLabels))
		for i, l := range t.ColLabels {
			cells[i] = escapeCell(l)
		}
		b.WriteString(row(cells))
	}
	if len(t.ColLabels) > 0 || len(t.ColStyles) > 0 {
		n := max(len(t.ColStyles), len(t.ColLabels))
		cells := make([]string, n)
		for i := range cells {
			cells[i] = "---"
			if i < len(t.ColStyles) && t.ColStyles[i] != "" {
				cells[i] = "-- " + t.ColStyles[i] + " --"
			}
		}
		if len(t.ColStyles) > 0 && len(t.ColStyles) != len(t.ColLabels) && len(t.ColLabels) > 0 {
			return "", false
		}
		b.WriteString(row(cells))
	}
	for _, r := range t.Rows {
		cells := make([]string, len(r))
		for i, c := range r {
			s, ok := renderCell(c)
			if !ok {
				return "", false
			}
			cells[i] = s
		}
		b.WriteString(row(cells))
	}
	for _, f := range t.Footnotes {
		ft, ok := f.(Text)
		if !ok || strings.Contains(string(ft), "\n") {
			return "", false
		}
		b.WriteString("^ " + string(ft) + "\n")
	}
	if t.Caption == "" && len(t.Rows) > 0 {
		return b.String(), true
	}
	return directive("table", nil, t.Caption) + indent(b.String()), true
}

func row(cells []string) string {
	if len(cells) == 0 {
		return "|\n"
	}
	return "| " + strings.Join(cells, " | ") + " |\n"
}

// renderCell writes a table cell (or a lone roll, dice or bonus node).
func renderCell(n Node) (string, bool) {
	switch c := n.(type) {
	case Text:
		if strings.Contains(string(c), "\n") {
			return "", false
		}
		return escapeCell(string(c)), true
	case RollCell:
		s := "{=roll " + strconv.Itoa(c.Min)
		if c.Max != c.Min {
			s += "-" + strconv.Itoa(c.Max)
		}
		if c.Pad {
			s += " pad"
		}
		s += "}"
		switch len(c.Entry) {
		case 0:
			return s, true
		case 1:
			if t, ok := c.Entry[0].(Text); ok && t != "" {
				return s + " " + escapeCell(string(t)), !strings.Contains(string(t), "\n")
			}
		}
		return "", false
	case Dice:
		parts := make([]string, len(c.Terms))
		for i, t := range c.Terms {
			switch {
			case t.Faces > 0 && t.Modifier != 0:
				parts[i] = strconv.Itoa(t.Number) + "d" + strconv.Itoa(t.Faces) + signed(t.Modifier)
			case t.Faces > 0:
				parts[i] = strconv.Itoa(t.Number) + "d" + strconv.Itoa(t.Faces)
			default:
				parts[i] = signed(t.Modifier)
			}
		}
		return "{=dice " + strings.Join(parts, " ") + "}", true
	case Bonus:
		s := "{=bonus " + signed(c.Value)
		if c.Speed {
			s += " ft"
		}
		return s + "}", true
	}
	s := jsonLine(n)
	return s, !strings.ContainsAny(s, "|\n")
}

func signed(n int) string {
	if n < 0 {
		return strconv.Itoa(n)
	}
	return "+" + strconv.Itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// leadMarks start a block or item form; text starting with one (or with
// the escape itself) is written with a leading backslash.
var leadMarks = []string{"\\", "**", "- ", "-- ", "::: ", "|", "{=", "^ "}

func escapeLead(s string) string {
	if s == "-" || s == "--" || s == "---" {
		return "\\" + s
	}
	for _, m := range leadMarks {
		if strings.HasPrefix(s, m) {
			return "\\" + s
		}
	}
	return s
}

// escapeCell escapes a cell's pipes outside tags, and its lead.
func escapeCell(s string) string {
	var b strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '{' && i+1 < len(s) && (s[i+1] == '@' || s[i+1] == '='):
			depth++
		case s[i] == '{' && depth > 0:
			depth++
		case s[i] == '}' && depth > 0:
			depth--
		case s[i] == '|' && depth == 0:
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	out := b.String()
	if strings.HasPrefix(out, "{=") || strings.HasPrefix(out, "\\") && !strings.HasPrefix(out, "\\|") || strings.HasPrefix(out, "-") {
		out = "\\" + out
	}
	return out
}

// attrs are a directive's key=value attributes, in order; empty values
// are left out.
type attrs []struct{ k, v string }

func directive(kind string, as attrs, name string) string {
	s := "::: " + kind
	for _, a := range as {
		if a.v != "" {
			s += " " + a.k + "=" + attrValue(a.v)
		}
	}
	if name != "" {
		if first, _, _ := strings.Cut(name, " "); strings.Contains(first, "=") || strings.HasPrefix(name, "\"") ||
			strings.HasPrefix(name, " ") || strings.HasSuffix(name, " ") {
			s += " name=" + attrValue(name)
		} else {
			s += " " + name
		}
	}
	return s + "\n"
}

func attrValue(v string) string {
	if !strings.ContainsAny(v, " \t\"=\\") {
		return v
	}
	b, _ := json.Marshal(v)
	return string(b)
}
