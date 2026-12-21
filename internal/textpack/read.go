package textpack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// File is a parsed export file.
type File struct {
	Name     string
	Manifest *pack.Manifest // nil if the file has none
	Entries  []Entry
}

// Entry is one entry of a file. Its row has the kind, name, source and
// relations; the rest is computed from the body when it's saved.
type Entry struct {
	Row  pack.IndexRow
	Body any        // a pointer to the kind's body type
	Lore *body.Lore // or nil
	// SetEdition is whether the file gave the edition (_edition).
	SetEdition bool

	line  int
	lines map[string]int // a body path → its line
}

// Problem is something wrong in a file, at a line.
type Problem struct {
	File  string
	Line  int
	Entry string // "spell Zap", if it's in an entry
	Path  string // the field, "level" or "trait[0].name"
	Msg   string
}

func (p Problem) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s:%d: ", p.File, p.Line)
	if p.Entry != "" {
		b.WriteString(p.Entry + ": ")
	}
	if p.Path != "" {
		b.WriteString(p.Path + ": ")
	}
	b.WriteString(p.Msg)
	return b.String()
}

// Read parses an export file named name. Problems are its syntax and the
// fields that don't fit the schema's types; Validate checks the values.
func Read(name string, data []byte) (*File, []Problem) {
	f := &File{Name: name}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		line := 1
		if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		return nil, []Problem{{File: name, Line: line, Msg: strings.TrimPrefix(err.Error(), "yaml: ")}}
	}
	if len(doc.Content) == 0 {
		return f, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, []Problem{{File: name, Line: root.Line, Msg: "want a mapping of \"pack\" and kinds, such as \"spell:\""}}
	}
	var ps []Problem
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		if key.Value == "pack" {
			c := conv{file: name, lines: map[string]int{}}
			raw := c.json(val, manifestType, "pack")
			ps = append(ps, c.problems...)
			if len(c.problems) == 0 {
				var m pack.Manifest
				if err := json.Unmarshal(raw, &m); err != nil {
					ps = append(ps, Problem{File: name, Line: val.Line, Path: "pack", Msg: err.Error()})
				} else {
					f.Manifest = &m
				}
			}
			continue
		}
		k, ok := parseKind(key.Value)
		if !ok {
			ps = append(ps, Problem{File: name, Line: key.Line, Msg: fmt.Sprintf("%q is neither \"pack\" nor a kind (%s)", key.Value, kindNames())})
			continue
		}
		val = deref(val)
		if val.Kind != yaml.SequenceNode {
			ps = append(ps, Problem{File: name, Line: val.Line, Msg: key.Value + ": want a list of entries"})
			continue
		}
		for _, item := range val.Content {
			e, eps := readEntry(name, k, deref(item))
			ps = append(ps, eps...)
			if e != nil {
				f.Entries = append(f.Entries, *e)
			}
		}
	}
	return f, ps
}

var yamlLine = regexp.MustCompile(`line (\d+)`)

// parseKind takes a kind's machine name, or its plural.
func parseKind(s string) (model.Kind, bool) {
	if k, ok := model.ParseKind(s); ok {
		return k, true
	}
	if t, ok := strings.CutSuffix(s, "s"); ok {
		return model.ParseKind(t)
	}
	return model.KindUnknown, false
}

func kindNames() string {
	var out []string
	for _, k := range model.Kinds() {
		out = append(out, k.String())
	}
	return strings.Join(out, ", ")
}

func readEntry(file string, k model.Kind, n *yaml.Node) (*Entry, []Problem) {
	if n.Kind != yaml.MappingNode {
		return nil, []Problem{{File: file, Line: n.Line, Msg: k.String() + ": want an entry's fields"}}
	}
	e := &Entry{Row: pack.IndexRow{Kind: k}, line: n.Line}
	bodyNode := &yaml.Node{Kind: yaml.MappingNode, Line: n.Line, Column: n.Column}
	var rest [][2]*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		if strings.HasPrefix(n.Content[i].Value, "_") {
			rest = append(rest, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
		} else {
			bodyNode.Content = append(bodyNode.Content, n.Content[i], n.Content[i+1])
		}
	}
	what := k.String() + " " + scalarOf(bodyNode, "name")
	c := conv{file: file, entry: what, lines: map[string]int{"": n.Line}}
	raw := c.json(bodyNode, schema.BodyType(k), "")
	e.lines = c.lines
	b := schema.NewBody(k)
	if len(c.problems) == 0 {
		if err := json.Unmarshal(raw, b); err != nil {
			c.problems = append(c.problems, Problem{File: file, Line: n.Line, Entry: what, Msg: err.Error()})
		}
	}
	e.Body = b
	v := reflect.ValueOf(b).Elem()
	if f := v.FieldByName("Name"); f.IsValid() {
		e.Row.Name = strings.TrimSpace(f.String())
	}
	if f := v.FieldByName("Source"); f.IsValid() && f.Kind() == reflect.String {
		e.Row.Source = f.String()
	}
	if e.Row.Name == "" && len(c.problems) == 0 {
		c.problems = append(c.problems, Problem{File: file, Line: n.Line, Entry: what, Path: "name", Msg: "required"})
	}
	for _, kv := range rest {
		key, val := kv[0], deref(kv[1])
		switch key.Value {
		case "_refName":
			e.Row.RefName = val.Value
		case "_edition":
			ed, ok := parseEdition(val.Value)
			if !ok {
				c.add(val.Line, key.Value, "want 2014 or 2024, not %q", val.Value)
			}
			e.Row.Edition, e.SetEdition = ed, ok
		case "_sameAs", "_parents", "_updatedAs":
			refs := c.refs(k, val, key.Value)
			switch key.Value {
			case "_sameAs":
				e.Row.SameAs = refs
			case "_parents":
				e.Row.Parents = refs
			default:
				e.Row.UpdatedAs = refs
			}
		case "_lore":
			raw := c.json(val, loreType, "_lore")
			var l body.Lore
			if err := json.Unmarshal(raw, &l); err == nil {
				e.Lore = &l
			}
		default:
			c.add(key.Line, key.Value, "unknown; an entry's own keys are _refName, _edition, _sameAs, _parents, _updatedAs and _lore")
		}
	}
	if len(c.problems) > 0 {
		return nil, c.problems
	}
	return e, nil
}

func parseEdition(s string) (model.Edition, bool) {
	switch strings.TrimSpace(s) {
	case "2014":
		return model.EditionClassic, true
	case "2024":
		return model.EditionOne, true
	}
	return model.ParseEdition(s)
}

func scalarOf(m *yaml.Node, key string) string {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1].Value
		}
	}
	return ""
}

func deref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// conv converts YAML to JSON for a Go type, noting each path's line and
// what doesn't fit.
type conv struct {
	file, entry string
	lines       map[string]int
	problems    []Problem
}

func (c *conv) add(line int, path, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: c.file, Line: line, Entry: c.entry, Path: path, Msg: fmt.Sprintf(format, args...)})
}

func (c *conv) refs(own model.Kind, n *yaml.Node, path string) []model.Ref {
	items := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		items = n.Content
	}
	var out []model.Ref
	for _, it := range items {
		it = deref(it)
		s, k := it.Value, own
		if pre, rest, ok := strings.Cut(s, ":"); ok {
			if pk, ok := model.ParseKind(pre); ok {
				s, k = rest, pk
			}
		}
		i := strings.LastIndex(s, "|") // a feature's or subclass's name holds "|"s
		ok := i >= 0
		name, src := s, ""
		if ok {
			name, src = s[:i], s[i+1:]
		}
		if it.Kind != yaml.ScalarNode || !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(src) == "" {
			c.add(it.Line, path, "want a ref \"Name|Source\" or \"kind:Name|Source\", not %q", it.Value)
			continue
		}
		out = append(out, model.Ref{Kind: k, Name: strings.TrimSpace(name), Source: strings.TrimSpace(src)})
	}
	return out
}

// json returns n as JSON for type t (nil: any), recording path lines.
func (c *conv) json(n *yaml.Node, t reflect.Type, path string) []byte {
	var b bytes.Buffer
	c.write(&b, deref(n), t, path)
	return b.Bytes()
}

func (c *conv) write(b *bytes.Buffer, n *yaml.Node, t reflect.Type, path string) {
	n = deref(n)
	if path != "" {
		c.lines[path] = n.Line
	}
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		b.WriteString("null")
		return
	}
	if t == nodesType && n.Kind == yaml.ScalarNode {
		ns, errs := entries.Parse(n.Value)
		first := n.Line // a block's text starts on the line after its | or >
		if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 {
			first--
		}
		for _, e := range errs {
			c.add(first+e.Line, path, "%s", e.Msg)
		}
		raw, err := json.Marshal(ns)
		if err != nil {
			c.add(n.Line, path, "%v", err)
			raw = []byte("null")
		}
		b.Write(raw)
		return
	}
	if t != nil && reflect.PointerTo(t).Implements(textType) {
		if n.Kind != yaml.ScalarNode {
			c.add(n.Line, path, "want a single value")
			b.WriteString("null")
			return
		}
		writeString(b, n.Value)
		return
	}
	switch n.Kind {
	case yaml.MappingNode:
		if t != nil && t.Kind() != reflect.Struct && t.Kind() != reflect.Map {
			c.add(n.Line, path, "want %s, not a set of fields", want(t))
			b.WriteString("null")
			return
		}
		b.WriteByte('{')
		first := true
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			ft := fieldType(t, key)
			if t != nil && ft == nil {
				c.add(n.Content[i].Line, join(path, key), "unknown field")
				continue
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			writeString(b, key)
			b.WriteByte(':')
			c.write(b, n.Content[i+1], ft, join(path, key))
		}
		b.WriteByte('}')
	case yaml.SequenceNode:
		var et reflect.Type
		if t != nil {
			if t.Kind() != reflect.Slice && t.Kind() != reflect.Array {
				c.add(n.Line, path, "want %s, not a list", want(t))
				b.WriteString("null")
				return
			}
			et = t.Elem()
		}
		b.WriteByte('[')
		for i, it := range n.Content {
			if i > 0 {
				b.WriteByte(',')
			}
			c.write(b, it, et, fmt.Sprintf("%s[%d]", path, i))
		}
		b.WriteByte(']')
	default:
		c.scalar(b, n, t, path)
	}
}

func (c *conv) scalar(b *bytes.Buffer, n *yaml.Node, t reflect.Type, path string) {
	if t == nil {
		switch n.Tag {
		case "!!int", "!!float":
			if json.Valid([]byte(n.Value)) {
				b.WriteString(n.Value)
				return
			}
		case "!!bool":
			b.WriteString(n.Value)
			return
		}
		writeString(b, n.Value)
		return
	}
	switch t.Kind() {
	case reflect.String:
		writeString(b, n.Value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if _, err := strconv.ParseInt(n.Value, 10, 64); err != nil {
			c.add(n.Line, path, "want a whole number, not %q", n.Value)
			b.WriteString("0")
			return
		}
		b.WriteString(n.Value)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(n.Value, 64)
		if err != nil {
			c.add(n.Line, path, "want a number, not %q", n.Value)
			b.WriteString("0")
			return
		}
		b.WriteString(strconv.FormatFloat(f, 'g', -1, 64))
	case reflect.Bool:
		v, ok := map[string]bool{"true": true, "false": false, "yes": true, "no": false}[strings.ToLower(n.Value)]
		if !ok {
			c.add(n.Line, path, "want true or false, not %q", n.Value)
		}
		b.WriteString(strconv.FormatBool(v))
	case reflect.Interface:
		c.scalar(b, n, nil, path)
	default:
		if t == nodesType {
			return // handled by write
		}
		c.add(n.Line, path, "want %s, not %q", want(t), n.Value)
		b.WriteString("null")
	}
}

func want(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return "a set of fields"
	case reflect.Slice, reflect.Array:
		return "a list"
	case reflect.Bool:
		return "true or false"
	case reflect.String:
		return "text"
	}
	return "a number"
}

func writeString(b *bytes.Buffer, s string) {
	raw, _ := json.Marshal(s)
	b.Write(raw)
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// Line is the line of a body path in the entry, or of the nearest field
// holding it ("trait[0].entries[2]" in an entries text is the text's).
func (e *Entry) Line(path string) int {
	for path != "" {
		if l, ok := e.lines[path]; ok {
			return l
		}
		i := strings.LastIndexAny(path, ".[")
		if i < 0 {
			break
		}
		path = path[:i]
	}
	return e.line
}

// What is "spell Zap", naming the entry in problems.
func (e *Entry) What() string { return e.Row.Kind.String() + " " + e.Row.Name }
