// Package textpack is a pack's readable text form (T75, PLAN D20): YAML
// holding the manifest and each entry's body, for entering a book in bulk,
// backups, diffs, sharing and repair. The editor stays the main way in.
//
// A file looks like this:
//
//	pack:                 # the manifest; optional when importing into a pack
//	  id: Brew
//	  ...
//	spell:                # a kind's machine name (model.Kind), with a list of entries
//	  - name: Zap
//	    level: 1
//	    entries: |        # entries trees are in their text form (T64)
//	      A bolt of light. **Zap!**
//	    _sameAs: [Zap|XPHB]
//
// Each entry is its body's JSON fields, as docs/content-schema.md
// describes them. Keys starting with "_" are the index row's, which the
// body doesn't hold: _refName, _edition (2014 or 2024, when it isn't the
// source's), _sameAs, _parents and _updatedAs (refs "Name|Source", or
// "kind:Name|Source" for another kind), and _lore (the entry's lore).
// A missing source is the pack's first.
package textpack

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/store"
)

var (
	nodesType    = reflect.TypeFor[entries.Nodes]()
	loreType     = reflect.TypeFor[body.Lore]()
	manifestType = reflect.TypeFor[pack.Manifest]()
	textType     = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// ExportOptions adjust Export.
type ExportOptions struct {
	Kinds []model.Kind // only these kinds; all if empty
	// JSON writes JSON rather than YAML, with entries trees as JSON too
	// (Read takes it, since YAML includes JSON).
	JSON bool
}

// Export writes a pack's manifest and entities as YAML.
func Export(w io.Writer, m pack.Manifest, es []store.Entity, o ExportOptions) error {
	doc := &yaml.Node{Kind: yaml.MappingNode}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	x := exporter{text: !o.JSON}
	mn, err := x.toNode(raw, manifestType)
	if err != nil {
		return err
	}
	add(doc, "pack", mn)
	editions := map[string]model.Edition{}
	for _, s := range m.Sources {
		editions[strings.ToLower(s.ID)] = s.Edition
	}
	byKind := map[model.Kind]*yaml.Node{}
	for _, e := range es {
		if len(o.Kinds) > 0 && !contains(o.Kinds, e.Row.Kind) {
			continue
		}
		n, err := x.entryNode(e, editions)
		if err != nil {
			return fmt.Errorf("%s %s: %w", e.Row.Kind, e.Row.Ref(), err)
		}
		seq := byKind[e.Row.Kind]
		if seq == nil {
			seq = &yaml.Node{Kind: yaml.SequenceNode}
			byKind[e.Row.Kind] = seq
		}
		seq.Content = append(seq.Content, n)
	}
	for _, k := range model.Kinds() {
		if seq := byKind[k]; seq != nil {
			add(doc, k.String(), seq)
		}
	}
	if o.JSON {
		var b bytes.Buffer
		writeJSON(&b, doc, "")
		b.WriteByte('\n')
		_, err := w.Write(b.Bytes())
		return err
	}
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{doc}}); err != nil {
		return err
	}
	return enc.Close()
}

func contains(ks []model.Kind, k model.Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

// entryNode is one entity: its body's fields, then the row's "_" keys.
// exporter turns bodies into YAML nodes.
type exporter struct {
	text bool // entries trees in their text form
}

func (x exporter) entryNode(e store.Entity, editions map[string]model.Edition) (*yaml.Node, error) {
	raw, err := asJSON(e.Body)
	if err != nil {
		return nil, err
	}
	n, err := x.toNode(raw, schema.BodyType(e.Row.Kind))
	if err != nil {
		return nil, err
	}
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("body isn't an object")
	}
	r := e.Row
	if r.RefName != "" {
		add(n, "_refName", str(r.RefName))
	}
	if ed, ok := editions[strings.ToLower(r.Source)]; !ok || ed != r.Edition {
		if r.Edition != model.EditionUnknown {
			add(n, "_edition", str(r.Edition.Label()))
		}
	}
	for _, rel := range []struct {
		key  string
		refs []model.Ref
	}{{"_sameAs", r.SameAs}, {"_parents", r.Parents}, {"_updatedAs", r.UpdatedAs}} {
		if len(rel.refs) == 0 {
			continue
		}
		seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, ref := range rel.refs {
			seq.Content = append(seq.Content, str(refText(r.Kind, ref)))
		}
		add(n, rel.key, seq)
	}
	if e.Lore != nil {
		raw, err := asJSON(e.Lore)
		if err != nil {
			return nil, err
		}
		if string(raw) != "null" {
			ln, err := x.toNode(raw, loreType)
			if err != nil {
				return nil, err
			}
			add(n, "_lore", ln)
		}
	}
	return n, nil
}

// refText is a relation's ref: "Name|Source", with "kind:" in front if
// it isn't the entry's own kind.
func refText(own model.Kind, r model.Ref) string {
	s := r.Name + "|" + r.Source
	if r.Kind != own {
		s = r.Kind.String() + ":" + s
	}
	return s
}

func asJSON(v any) ([]byte, error) {
	if raw, ok := v.(json.RawMessage); ok {
		return raw, nil
	}
	return json.Marshal(v)
}

func add(m *yaml.Node, key string, v *yaml.Node) {
	m.Content = append(m.Content, str(key), v)
}

func str(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

// toNode turns JSON into YAML, keeping the order of keys, with entries
// trees (fields of type t that are entries.Nodes) in their text form.
func (x exporter) toNode(raw []byte, t reflect.Type) (*yaml.Node, error) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nodesType && !x.text {
		t = nil
	}
	if t == nodesType {
		var ns entries.Nodes
		if err := json.Unmarshal(raw, &ns); err != nil {
			return nil, err
		}
		n := str(strings.TrimRight(entries.Print(ns), "\n"))
		if strings.Contains(n.Value, "\n") || len(n.Value) > 60 {
			n.Style = yaml.LiteralStyle
		}
		return n, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok := tok.(type) {
	case json.Delim:
		if tok == '{' {
			n := &yaml.Node{Kind: yaml.MappingNode}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := kt.(string)
				var v json.RawMessage
				if err := dec.Decode(&v); err != nil {
					return nil, err
				}
				c, err := x.toNode(v, fieldType(t, key))
				if err != nil {
					return nil, fmt.Errorf("%s: %w", key, err)
				}
				add(n, key, c)
			}
			return n, nil
		}
		n := &yaml.Node{Kind: yaml.SequenceNode}
		var et reflect.Type
		if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			et = t.Elem()
		}
		short, width := true, 0
		for dec.More() {
			var v json.RawMessage
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			c, err := x.toNode(v, et)
			if err != nil {
				return nil, err
			}
			width += len(c.Value) + 2
			short = short && c.Kind == yaml.ScalarNode && c.Style == 0 && !strings.Contains(c.Value, "\n")
			n.Content = append(n.Content, c)
		}
		if short && width <= 60 {
			n.Style = yaml.FlowStyle
		}
		return n, nil
	case string:
		return str(tok), nil
	case json.Number:
		tag := "!!int"
		if strings.ContainsAny(tok.String(), ".eE") {
			tag = "!!float"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: tok.String()}, nil
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: fmt.Sprint(tok)}, nil
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	}
}

// fieldType is the type of the field of struct t whose JSON key is key
// (embedded structs included), or nil.
func fieldType(t reflect.Type, key string) reflect.Type {
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Map {
		return t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if sf.Anonymous && name == "" {
			ft := sf.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if got := fieldType(ft, key); got != nil {
				return got
			}
			continue
		}
		if name == "" {
			name = sf.Name
		}
		if name == key {
			return sf.Type
		}
	}
	return nil
}

// writeJSON writes a node built by toNode as indented JSON, keeping the
// order of keys.
func writeJSON(b *bytes.Buffer, n *yaml.Node, indent string) {
	in := indent + "  "
	switch n.Kind {
	case yaml.MappingNode:
		if len(n.Content) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i := 0; i+1 < len(n.Content); i += 2 {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n" + in)
			writeString(b, n.Content[i].Value)
			b.WriteString(": ")
			writeJSON(b, n.Content[i+1], in)
		}
		b.WriteString("\n" + indent + "}")
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, c := range n.Content {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n" + in)
			writeJSON(b, c, in)
		}
		b.WriteString("\n" + indent + "]")
	default:
		switch n.Tag {
		case "!!int", "!!float", "!!bool", "!!null":
			b.WriteString(n.Value)
		default:
			writeString(b, n.Value)
		}
	}
}
