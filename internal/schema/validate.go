package schema

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Problem is one thing wrong with a body: Path names the field
// ("abilities[2].score", "traits[0].children[1]").
type Problem struct {
	Path string
	Msg  string
}

func (p Problem) String() string { return p.Path + ": " + p.Msg }

// Options adjust Validate.
type Options struct {
	// Resolve, if set, checks that link tags lead somewhere.
	Resolve func(model.Ref) bool
}

// Validate checks a body (a pointer to, or a value of, kind k's body type)
// against its field descriptions: required fields, codes, number ranges,
// dice, CRs, refs, and the markup in every text field and entries tree.
func Validate(k model.Kind, b any, o Options) []Problem {
	v := reflect.ValueOf(b)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if t := bodyTypes[k]; t == nil || v.Type() != t {
		return []Problem{{"", fmt.Sprintf("a %s body must be a %v, not %v", k, bodyTypes[k], v.Type())}}
	}
	c := checker{o: o}
	c.object(v, "")
	return c.out
}

type checker struct {
	o   Options
	out []Problem
}

func (c *checker) add(path, format string, args ...any) {
	c.out = append(c.out, Problem{path, fmt.Sprintf(format, args...)})
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// object checks a struct's described fields (embedded structs inline).
func (c *checker) object(v reflect.Value, path string) {
	t := v.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if sf.Anonymous && name == "" {
			c.object(v.Field(i), path)
			continue
		}
		d, ok := DescOf(t, name)
		if !ok {
			continue // TestDescsMatchBodies keeps this from happening
		}
		c.field(v.Field(i), join(path, name), d)
	}
}

func (c *checker) field(v reflect.Value, path string, d Desc) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			if d.Required {
				c.add(path, "required")
			}
			return
		}
		v = v.Elem()
	}
	if v.Type() == nodesType {
		if d.Required && v.Len() == 0 {
			c.add(path, "required")
		}
		c.nodes(v.Interface().(entries.Nodes), path)
		return
	}
	switch v.Kind() {
	case reflect.String:
		s := v.String()
		if s == "" {
			if d.Required {
				c.add(path, "required")
			}
			return
		}
		c.value(s, path, d)
	case reflect.Int:
		if n := int(v.Int()); d.Max > 0 && (n < d.Min || n > d.Max) {
			c.add(path, "%d is out of range (%d–%d)", n, d.Min, d.Max)
		}
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && d.Required && v.Len() == 0 {
			c.add(path, "required")
		}
		item := d
		item.Required = false
		for i := range v.Len() {
			c.field(v.Index(i), fmt.Sprintf("%s[%d]", path, i), item)
		}
	case reflect.Struct:
		if ref, ok := v.Interface().(model.Ref); ok {
			if d.Required && strings.TrimSpace(ref.Name) == "" {
				c.add(path, "required")
			}
			return
		}
		c.object(v, path)
		if e, ok := v.Interface().(effect.Effect); ok {
			for _, p := range e.Check() {
				at := join(path, p.Path)
				if p.Path == "" {
					at = path
				}
				if !slices.ContainsFunc(c.out, func(q Problem) bool { return q.Path == at }) { // said already
					c.add(at, "%s", p.Msg)
				}
			}
		}
	}
}

var (
	diceRe = regexp.MustCompile(`^(\d*d\d+|\d+)( ?[+−-] ?\d*d?\d+)*$`)
	// 5etools' placeholders ({{spellcasting_mod}}) and halved hit points
	// (TftYP's Reduced-Threat monsters) are dice expressions too.
	placeholderRe = regexp.MustCompile(`\{\{\w+\}\}`)
	halvedRe      = regexp.MustCompile(`^floor\(\((.*)\) [÷/] \d+\)$`)
	crRe          = regexp.MustCompile(`^(0|1/8|1/4|1/2|[1-9]|[12][0-9]|30)$`)
)

// value checks a non-empty string against d.
func (c *checker) value(s, path string, d Desc) {
	if len(d.Enum) > 0 && !d.Open && !slices.ContainsFunc(d.Enum, func(o Option) bool { return o.Value == s }) {
		c.add(path, "%q isn't one of %s", s, optionList(d.Enum))
		return
	}
	switch d.As {
	case Markup:
		c.markup(s, path)
	case Dice:
		if !isDice(s) {
			c.add(path, "%q isn't a dice expression like 2d6 + 3", s)
		}
	case CR:
		if !crRe.MatchString(s) && s != "Unknown" && s != "None" {
			c.add(path, "%q isn't a challenge rating (0, 1/8, 1/4, 1/2, 1–30)", s)
		}
	case RefString:
		if name, _, _ := strings.Cut(s, "|"); strings.TrimSpace(name) == "" {
			c.add(path, "%q has no name (Name|Source)", s)
		}
	}
}

// isDice reports whether s is a dice expression: "2d6 + 3", "1d8 +
// {{spellcasting_mod}}", "floor((10d10 + 30) ÷ 2)".
func isDice(s string) bool {
	s = placeholderRe.ReplaceAllString(s, "1")
	if m := halvedRe.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	return diceRe.MatchString(s)
}

func optionList(os []Option) string {
	vs := make([]string, len(os))
	for i, o := range os {
		vs[i] = o.Value
	}
	if len(vs) > 12 {
		vs = append(vs[:12], "…")
	}
	return strings.Join(vs, ", ")
}

// markup checks a text's tags: known, closed, and (with Resolve) leading
// somewhere.
func (c *checker) markup(s, path string) {
	for _, seg := range markup.Parse(s) {
		switch x := seg.(type) {
		case markup.Text:
			if strings.Contains(string(x), "{@") {
				c.add(path, "unclosed tag in %q", clip(string(x)))
				return
			}
		case markup.Tag:
			if x.Class() == markup.ClassUnknown {
				c.add(path, "unknown tag {@%s}", x.Name)
			}
			if l, ok := x.Link(); ok && c.o.Resolve != nil && l.Followable() && !c.o.Resolve(l.Ref) {
				c.add(path, "{@%s %s} doesn't lead to a loaded entry", x.Name, x.Text)
			}
			c.markup(x.Text, path) // nested tags
		}
	}
}

func clip(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

// skipText are node fields that aren't text: targets, URLs, raw JSON and
// 5etools style names.
var skipText = map[string]bool{"Href": true, "Raw": true, "Target": true, "Tag": true, "Style": true,
	"ColStyles": true, "Freq": true, "Key": true, "Ability": true, "DisplayAs": true, "Attributes": true,
	"Source": true, "Type": true}

// nodes checks the markup in an entries tree: text nodes and the text
// fields of the others (names, captions, column labels, spell lists).
func (c *checker) nodes(ns entries.Nodes, path string) {
	for i, n := range ns {
		p := fmt.Sprintf("%s[%d]", path, i)
		if t, ok := n.(entries.Text); ok {
			c.markup(string(t), p)
			continue
		}
		c.nodeText(reflect.ValueOf(n), p)
	}
}

func (c *checker) nodeText(v reflect.Value, path string) {
	t := v.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if skipText[sf.Name] {
			continue
		}
		fv := v.Field(i)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		p := join(path, name)
		switch {
		case fv.Type() == nodesType:
			c.nodes(fv.Interface().(entries.Nodes), p)
		case fv.Kind() == reflect.String:
			c.markup(fv.String(), p)
		case fv.Kind() == reflect.Slice:
			for j := range fv.Len() {
				e := fv.Index(j)
				switch {
				case e.Type() == nodesType:
					c.nodes(e.Interface().(entries.Nodes), p+"["+strconv.Itoa(j)+"]")
				case e.Kind() == reflect.String:
					c.markup(e.String(), p+"["+strconv.Itoa(j)+"]")
				case e.Kind() == reflect.Struct:
					c.nodeText(e, p+"["+strconv.Itoa(j)+"]")
				}
			}
		}
	}
}
