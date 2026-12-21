package entries

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// JSON encoding of node lists, used for pack bodies. Text nodes encode as
// plain JSON strings (they are the vast majority); every other node encodes
// as an object whose "t" member names its type:
//
//	["Some text.", {"t":"entries","name":"Nimble Escape","children":["..."]}]

// nodeTypes maps the "t" tag to a constructor for each non-Text node type.
var nodeTypes = map[string]func() Node{
	"entries":   func() Node { return &Entries{} },
	"inset":     func() Node { return &Inset{} },
	"quote":     func() Node { return &Quote{} },
	"list":      func() Node { return &List{} },
	"item":      func() Node { return &ListItem{} },
	"table":     func() Node { return &Table{} },
	"cell":      func() Node { return &RollCell{} },
	"dice":      func() Node { return &Dice{} },
	"bonus":     func() Node { return &Bonus{} },
	"ref":       func() Node { return &RefEntry{} },
	"image":     func() Node { return &Image{} },
	"statblock": func() Node { return &Statblock{} },
	"formula":   func() Node { return &AbilityFormula{} },
	"link":      func() Node { return &Link{} },
	"spells":    func() Node { return &Spellcasting{} },
	"unknown":   func() Node { return &Unknown{} },
	"hr":        func() Node { return &Rule{} },
}

// NodeTags returns the "t" tags of every non-Text node type, sorted.
func NodeTags() []string {
	out := make([]string, 0, len(nodeTypes))
	for t := range nodeTypes {
		out = append(out, t)
	}
	slices.Sort(out)
	return out
}

// NewNode returns a pointer to a new node of the type with "t" tag t, or
// nil.
func NewNode(t string) Node {
	if f := nodeTypes[t]; f != nil {
		return f()
	}
	return nil
}

func typeTag(n Node) string {
	switch n.(type) {
	case Entries:
		return "entries"
	case Inset:
		return "inset"
	case Quote:
		return "quote"
	case List:
		return "list"
	case ListItem:
		return "item"
	case Table:
		return "table"
	case RollCell:
		return "cell"
	case Dice:
		return "dice"
	case Bonus:
		return "bonus"
	case RefEntry:
		return "ref"
	case Image:
		return "image"
	case Statblock:
		return "statblock"
	case AbilityFormula:
		return "formula"
	case Link:
		return "link"
	case Spellcasting:
		return "spells"
	case Unknown:
		return "unknown"
	case Rule:
		return "hr"
	}
	return ""
}

// MarshalJSON implements json.Marshaler.
func (ns Nodes) MarshalJSON() ([]byte, error) {
	if ns == nil {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, n := range ns {
		if i > 0 {
			buf.WriteByte(',')
		}
		if t, ok := n.(Text); ok {
			b, err := json.Marshal(string(t))
			if err != nil {
				return nil, err
			}
			buf.Write(b)
			continue
		}
		tag := typeTag(n)
		if tag == "" {
			return nil, fmt.Errorf("entries: cannot encode node of type %T", n)
		}
		b, err := json.Marshal(n)
		if err != nil {
			return nil, err
		}
		// Splice the type tag into the object: {"t":"entries", ...}.
		buf.WriteString(`{"t":"`)
		buf.WriteString(tag)
		buf.WriteByte('"')
		if len(b) > 2 {
			buf.WriteByte(',')
		}
		buf.Write(b[1:])
	}
	buf.WriteByte(']')
	return buf.Bytes(), nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (ns *Nodes) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		*ns = nil
		return nil
	}
	out := make(Nodes, 0, len(raw))
	for _, r := range raw {
		if len(r) > 0 && r[0] == '"' {
			var s string
			if err := json.Unmarshal(r, &s); err != nil {
				return err
			}
			out = append(out, Text(s))
			continue
		}
		var head struct {
			T string `json:"t"`
		}
		if err := json.Unmarshal(r, &head); err != nil {
			return err
		}
		ctor, ok := nodeTypes[head.T]
		if !ok {
			return fmt.Errorf("entries: unknown node type %q", head.T)
		}
		ptr := ctor()
		if err := json.Unmarshal(r, ptr); err != nil {
			return fmt.Errorf("entries: decode %s node: %w", head.T, err)
		}
		out = append(out, deref(ptr))
	}
	*ns = out
	return nil
}

// deref turns the pointer produced by a nodeTypes constructor back into the
// value type used everywhere else.
func deref(n Node) Node {
	switch p := n.(type) {
	case *Entries:
		return *p
	case *Inset:
		return *p
	case *Quote:
		return *p
	case *List:
		return *p
	case *ListItem:
		return *p
	case *Table:
		return *p
	case *RollCell:
		return *p
	case *Dice:
		return *p
	case *Bonus:
		return *p
	case *RefEntry:
		return *p
	case *Image:
		return *p
	case *Statblock:
		return *p
	case *AbilityFormula:
		return *p
	case *Link:
		return *p
	case *Spellcasting:
		return *p
	case *Unknown:
		return *p
	case *Rule:
		return *p
	}
	return n
}
