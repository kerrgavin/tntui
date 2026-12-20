package builder

import (
	"reflect"
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
)

// 5etools flags whole entries as SRD, but a flagged entry's body is the
// book's, with text the SRD doesn't print: variant boxes, sentences added
// by errata, and what 5etools merges in from other books. SRD packs are
// published, so trimSRD takes it out. tools/srdcheck.py compares the built
// packs with the SRD documents to find what's left.

// specBaseKey is where the item adapter records the base item a specific
// magic variant ("+1 Longsword") was made from, as "Name|Source".
const specBaseKey = "_specBase"

// srdBaseOutside reports whether an item is a magic variant of a base item
// outside the release ("+1 Laser Rifle"). Its own flag is the variant's.
func srdBaseOutside(e *RawEntity, in map[string]bool) bool {
	uid, _ := e.Data[specBaseKey].(string)
	if uid == "" {
		return false
	}
	name, src, _ := strings.Cut(uid, "|")
	return !inRelease(model.Ref{Kind: model.KindBaseItem, Name: name, Source: src}, in)
}

// srdMonsterBoxes are the monsters whose variant boxes the SRD prints.
var srdMonsterBoxes = map[string]bool{"Giant Rat": true}

// srdOmit lists passages the SRD doesn't print that no rule finds, by
// release and entry name: the name of a section or box, or how a paragraph
// or a sentence begins. Found with tools/srdcheck.py.
var srdOmit = map[string]map[string]omission{
	"SRD51": {
		"Iron Flask":          {table: srd51IronFlask},
		"Night Hag":           {sections: []string{"Night Hag Items"}},
		"Deck of Many Things": {sections: []string{"A Question of Enmity"}},
		"Madness":             {sentences: []string{"If your game includes the"}},
		"Opportunity Attack":  {sentences: []string{"You can rarely move heedlessly"}},
	},
	"SRD52": {
		"Deck of Illusions":  {cells: map[string]string{"Beholder": "{@creature Basilisk|XMM}"}},
		"Reincarnate":        {cells: map[string]string{"Aasimar": "Roll again."}},
		"Iron Flask":         {table: [][2]string{}, sentences: []string{"A newly discovered"}},
		"Mysterious Deck":    {sections: []string{"A Question of Enmity"}, sentences: []string{"If you have a Bastion"}},
		"Dragon Orb":         {sections: []string{"Random Properties"}, paragraphs: []string{"Long ago, in the", "As the Towers", "Each orb contains"}},
		"Wish":               {sentences: []string{"If your wish would undo"}},
		"Jack of All Trades": {sections: []string{"A Bard's Repertoire"}},
		"Fiend Patron":       {sentences: []string{"You might forge a bargain"}},
		"Multiclassing":      {paragraphs: []string{"One third of your Fighter or Rogue"}},
	},
}

type omission struct {
	sections, paragraphs, sentences []string
	// table, if not nil, is the SRD's version of the entry's table; empty
	// when it prints none.
	table [][2]string
	cells map[string]string // text → what the SRD has in its place
}

// srd51IronFlask is the SRD 5.1 table; the book's names monsters outside it.
var srd51IronFlask = [][2]string{{"1-50", "Empty"}, {"51-54", "Demon (type 1)"}, {"55-58", "Demon (type 2)"},
	{"59-62", "Demon (type 3)"}, {"63-64", "Demon (type 4)"}, {"65", "Demon (type 5)"}, {"66", "Demon (type 6)"},
	{"67", "{@creature Deva}"}, {"68-69", "Devil (greater)"}, {"70-73", "Devil (lesser)"}, {"74-75", "{@creature Djinni}"},
	{"76-77", "{@creature Efreeti}"}, {"78-83", "Elemental (any)"}, {"84-86", "{@creature Invisible stalker}"},
	{"87-90", "{@creature Night hag}"}, {"91", "{@creature Planetar}"}, {"92-95", "{@creature Salamander}"},
	{"96", "{@creature Solar}"}, {"97-99", "{@creature succubus||Succubus/incubus}"}, {"100", "{@creature Xorn}"}}

// srdShips are the sections of book text 5etools gives every ship; the SRD
// prints a ship's price and speed.
var srdShips = []string{"Crew", "Passengers", "Cargo", "Damage Threshold", "Ship Repair"}

// trimSRD removes what the SRD doesn't print from an entry's body.
func trimSRD(ed SRDEdition, name string, b any, in map[string]bool) {
	switch b := b.(type) {
	case *body.Monster:
		if !srdMonsterBoxes[b.Name] {
			b.Variants = nil
		}
	case *body.Item:
		b.AdditionalEntries = nil // Xanathar's tool uses, and the like
		if ed.Info.ID == "SRD51" && strings.HasPrefix(b.TypeLine, "Vehicle (") {
			b.Entries = omission{sections: srdShips}.cut(b.Entries)
			b.Damage, _, _ = strings.Cut(b.Damage, ";") // the speed
		}
		b.Group = slices.DeleteFunc(b.Group, func(uid string) bool { return !linksIn("{@item "+uid+"}", in) })
		b.Entries = keepNodes(b.Entries, func(n entries.Node) bool {
			t, ok := n.(entries.Text)
			return !ok || !strings.Contains(string(t), "({@item ") || linksIn(string(t), in) // "Base items" of a variant
		})
	case *body.Spell:
		b.Classes = slices.DeleteFunc(b.Classes, func(c body.SpellClass) bool {
			return len(c.DefinedIn) > 0 || !in[model.Ref{Kind: model.KindClass, Name: c.Name, Source: c.Source}.Key()]
		})
		b.Subclasses = slices.DeleteFunc(b.Subclasses, func(s body.SpellSubclass) bool {
			return !in[model.SubclassRef(s.ShortName, s.Class, s.ClassSource, s.Source).Key()]
		})
	case *body.ClassFeature:
		b.Entries = keepNodes(b.Entries, notOptionalFeature)
	case *body.Species:
		b.HeightWeight = nil
	}
	eachNodes(reflect.ValueOf(b), func(nodes entries.Nodes) entries.Nodes { return listsInside(nodes, in) })
	if o, ok := srdOmit[ed.Info.ID][name]; ok {
		eachNodes(reflect.ValueOf(b), o.cut)
	}
}

// cut removes the omission's passages from a tree.
func (o omission) cut(nodes entries.Nodes) entries.Nodes {
	if o.table != nil {
		nodes = slices.Clone(nodes)
		for i, n := range nodes {
			if t, ok := n.(entries.Table); ok {
				t.Rows = nil
				for _, r := range o.table {
					t.Rows = append(t.Rows, entries.Nodes{entries.Text(r[0]), entries.Text(r[1])})
				}
				nodes[i] = t
			}
		}
	}
	nodes = keepNodes(nodes, func(n entries.Node) bool {
		switch n := n.(type) {
		case entries.Table:
			return len(n.Rows) > 0
		case entries.Entries:
			return !slices.Contains(o.sections, n.Name)
		case entries.Inset:
			return !slices.Contains(o.sections, n.Name)
		case entries.Text:
			return !slices.ContainsFunc(o.paragraphs, func(p string) bool { return strings.HasPrefix(string(n), p) })
		}
		return true
	})
	schema.RewriteText(&nodes, func(s string) (string, int) {
		if c := o.cells[markup.Plain(s)]; c != "" {
			return c, 1
		}
		n := 0
		for _, p := range o.sentences {
			if i := strings.Index(s, p); i >= 0 {
				rest := ""
				if end := strings.Index(s[i:], ". "); end >= 0 {
					rest = s[i+end+2:]
				}
				s = strings.TrimSpace(s[:i] + rest)
				n++
			}
		}
		return s, n
	})
	return nodes
}

// eachNodes applies fn to the entries of a body's own fields.
func eachNodes(v reflect.Value, fn func(entries.Nodes) entries.Nodes) {
	v = reflect.Indirect(v)
	for i := range v.NumField() {
		f := v.Field(i)
		if nodes, ok := f.Interface().(entries.Nodes); ok {
			f.Set(reflect.ValueOf(fn(nodes)))
		} else if v.Type().Field(i).Anonymous && f.Kind() == reflect.Struct {
			eachNodes(f, fn) // a subclass feature's class feature
		}
	}
}

// notOptionalFeature is false for an optional feature from a later book
// ("Channel Divinity: Harness Divine Power") merged into a class feature.
func notOptionalFeature(n entries.Node) bool {
	e, ok := n.(entries.Entries)
	if !ok || len(e.Children) == 0 {
		return true
	}
	t, _ := e.Children[0].(entries.Text)
	return !strings.HasPrefix(string(t), "{@i ") || !strings.Contains(string(t), "optional feature")
}

// linksIn reports whether every link in s leads into the release.
func linksIn(s string, in map[string]bool) bool {
	for _, seg := range markup.Parse(s) {
		if tag, ok := seg.(markup.Tag); ok && tag.Class() == markup.ClassLink {
			if l, ok := tag.Link(); ok && l.Followable() && !inRelease(l.Ref, in) {
				return false
			}
		}
	}
	return true
}

// listsInside drops the items of lists and of sets of options that are only
// a link leading outside the release: a list of invocations, say.
func listsInside(nodes entries.Nodes, in map[string]bool) entries.Nodes {
	outside := func(n entries.Node) bool {
		t, ok := n.(entries.Text)
		if !ok {
			return false
		}
		segs := markup.Parse(string(t))
		return len(segs) == 1 && !linksIn(string(t), in)
	}
	return mapNodes(nodes, func(n entries.Node) entries.Node {
		switch t := n.(type) {
		case entries.List:
			t.Items = slices.DeleteFunc(slices.Clone(t.Items), outside)
			return t
		case entries.Entries:
			if t.Style == entries.StyleOptions {
				t.Children = slices.DeleteFunc(slices.Clone(t.Children), outside)
			}
			return t
		}
		return n
	})
}

// keepNodes drops the nodes of a tree that keep is false for.
func keepNodes(nodes entries.Nodes, keep func(entries.Node) bool) entries.Nodes {
	return mapNodes(nodes, func(n entries.Node) entries.Node {
		if !keep(n) {
			return nil
		}
		return n
	})
}

// mapNodes replaces each node of a tree by fn's result, or drops it if
// that's nil, parents before their children.
func mapNodes(nodes entries.Nodes, fn func(entries.Node) entries.Node) entries.Nodes {
	var out entries.Nodes
	for _, n := range nodes {
		switch t := fn(n).(type) {
		case nil:
		case entries.Entries:
			t.Children = mapNodes(t.Children, fn)
			out = append(out, t)
		case entries.Inset:
			t.Children = mapNodes(t.Children, fn)
			out = append(out, t)
		case entries.List:
			t.Items = mapNodes(t.Items, fn)
			out = append(out, t)
		case entries.ListItem:
			t.Children = mapNodes(t.Children, fn)
			out = append(out, t)
		default:
			out = append(out, t)
		}
	}
	return out
}
