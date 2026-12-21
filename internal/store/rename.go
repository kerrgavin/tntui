package store

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/schema"
)

// Renames (T68, PLAN D24). An entity is identified by its ref (kind, ref
// name, source), and links in text name it. Renaming changes the display
// name and keeps the ref name: the first rename stores the old name as
// the row's RefName. So links and version groups that point at it keep
// working, and the catalog resolves the new name too. RewriteLinks then
// updates links in other entities to the new name, if wanted.

// Rename gives an entity a new display name, in its row and its body's
// name. Its ref, and so its key, links to it and its version group, stay
// the same. The new name mustn't be another entity's in the pack.
func (p *Pack) Rename(r model.Ref, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("a name can't be empty")
	}
	e, ok, err := p.Get(r)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no %s %s in pack %s", r.Kind, r, p.Manifest.ID)
	}
	if strings.Contains(e.Row.RefName, "|") {
		return fmt.Errorf("renaming %ss isn't supported yet", r.Kind)
	}
	clash := model.Ref{Kind: e.Row.Kind, Name: newName, Source: e.Row.Source}.Key()
	for _, o := range p.entities {
		if o.Row.Ref().Key() == r.Key() {
			continue
		}
		if o.Row.Ref().Key() == clash ||
			(o.Row.Kind == e.Row.Kind && strings.EqualFold(o.Row.Name, newName) && strings.EqualFold(o.Row.Source, e.Row.Source)) {
			return fmt.Errorf("pack %s already has a %s named %q", p.Manifest.ID, r.Kind, newName)
		}
	}
	if e.Row.RefName == "" {
		e.Row.RefName = e.Row.Name
	}
	if strings.EqualFold(e.Row.RefName, newName) {
		newName = e.Row.RefName // renamed back: the ref name is the name again
	}
	e.Row.Name = newName
	if e.Row.RefName == newName {
		e.Row.RefName = ""
	}
	if f := reflect.ValueOf(e.Body).Elem().FieldByName("Name"); f.IsValid() && f.Kind() == reflect.String {
		f.SetString(newName)
	}
	return p.put(e, false) // the same entity; Rename checked the name
}

// RewriteLinks changes links to target that use any of names (its ref
// name and earlier display names) to use newName, in every entity's body
// and lore. Links keep their display text when they have one. It reports
// how many links changed; the entities they're in are saved with the pack.
func (p *Pack) RewriteLinks(target model.Ref, names []string, newName string) (int, error) {
	total := 0
	for _, e := range append([]Entity(nil), p.entities...) {
		got, _, err := p.Get(e.Row.Ref())
		if err != nil {
			return total, err
		}
		fn := func(s string) (string, int) { return rewriteLinks(s, target, names, newName) }
		n := schema.RewriteText(got.Body, fn)
		if got.Lore != nil {
			var l body.Lore
			switch lore := got.Lore.(type) {
			case json.RawMessage:
				if err := json.Unmarshal(lore, &l); err != nil {
					return total, fmt.Errorf("lore of %s: %w", e.Row.Ref(), err)
				}
			case *body.Lore:
				l = *lore
			}
			if m := schema.RewriteText(&l, fn); m > 0 {
				got.Lore, n = &l, n+m
			}
		}
		if n > 0 {
			total += n
			if err := p.Put(got); err != nil {
				return total, err
			}
		}
	}
	return total, nil
}

// rewriteLinks rewrites the matching links in s, nested ones included.
func rewriteLinks(s string, target model.Ref, names []string, newName string) (string, int) {
	if !strings.Contains(s, "{@") {
		return s, 0
	}
	var b strings.Builder
	n := 0
	for _, seg := range markup.Parse(s) {
		switch seg := seg.(type) {
		case markup.Text:
			b.WriteString(string(seg))
		case markup.Tag:
			text := seg.Text
			if linksTo(seg, target, names) {
				_, rest, hasRest := strings.Cut(text, "|") // the name is never a nested tag here
				text = newName
				if hasRest {
					text += "|" + rest
				}
				n++
			} else if inner, m := rewriteLinks(text, target, names, newName); m > 0 {
				text, n = inner, n+m
			}
			b.WriteString("{@" + seg.Name)
			if text != "" {
				b.WriteString(" " + text)
			}
			b.WriteString("}")
		}
	}
	if n == 0 {
		return s, 0
	}
	return b.String(), n
}

// linksTo reports whether a tag is a plain name|source link to target by
// one of names. Composite links (features, subclasses) aren't renamed.
func linksTo(t markup.Tag, target model.Ref, names []string) bool {
	switch t.Name {
	case "classFeature", "subclassFeature", "subclass", "itemProperty":
		return false
	}
	l, ok := t.Link()
	if !ok || !l.Followable() || !strings.EqualFold(l.Ref.Source, target.Source) ||
		len(t.Args()) == 0 || strings.Contains(t.Args()[0], "{@") {
		return false
	}
	kindOK := false
	for _, k := range model.LinkKinds(l.Ref.Kind) {
		kindOK = kindOK || k == target.Kind
	}
	if !kindOK {
		return false
	}
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(l.Ref.Name), n) {
			return true
		}
	}
	return false
}
