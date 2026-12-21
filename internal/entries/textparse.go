package entries

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ParseError is a problem in the text form, at a 1-based line.
type ParseError struct {
	Line int
	Msg  string
}

func (e ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse reads the text form (see Print). Problems are reported with their
// line; the nodes around them are still read.
func Parse(s string) (Nodes, []ParseError) {
	p := &textParser{}
	for i, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		t := strings.TrimLeft(l, " ")
		p.lines = append(p.lines, textLine{n: i + 1, indent: len(l) - len(t), text: t, blank: strings.TrimSpace(l) == ""})
	}
	ns := p.blocks(0)
	for p.pos < len(p.lines) { // lines less indented than the start
		p.errf(p.lines[p.pos].n, "unexpected indentation")
		p.pos++
	}
	return ns, p.errs
}

type textLine struct {
	n      int
	indent int
	text   string
	blank  bool
}

type textParser struct {
	lines []textLine
	pos   int
	errs  []ParseError
}

func (p *textParser) errf(line int, format string, args ...any) {
	p.errs = append(p.errs, ParseError{line, fmt.Sprintf(format, args...)})
}

// next returns the next non-blank line at or deeper than indent, skipping
// blank lines; ok is false at the end of the block.
func (p *textParser) next(indent int) (textLine, bool) {
	for p.pos < len(p.lines) && p.lines[p.pos].blank {
		p.pos++
	}
	if p.pos >= len(p.lines) || p.lines[p.pos].indent < indent {
		return textLine{}, false
	}
	return p.lines[p.pos], true
}

// blocks reads the nodes at indent.
func (p *textParser) blocks(indent int) Nodes {
	var out Nodes
	for {
		l, ok := p.next(indent)
		if !ok {
			return out
		}
		if l.indent > indent {
			p.errf(l.n, "unexpected indentation")
			p.lines[p.pos].indent = indent
		}
		if n := p.block(indent); n != nil {
			out = append(out, n)
		}
	}
}

var (
	cellFormRe = regexp.MustCompile(`^\{=(roll|dice|bonus|json) ?(.*)\}$`)
	rollRe     = regexp.MustCompile(`^\{=roll (-?\d+)(?:-(-?\d+))?( pad)?\}(?: (.*))?$`)
	diceTermRe = regexp.MustCompile(`^(?:(\d+)d(\d+)([+-]\d+)?|([+-]\d+))$`)
)

// isItem reports whether a line starts a list item.
func isItem(t string) bool {
	return t == "-" || t == "--" || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "-- ")
}

// startsBlock reports whether a line starts something other than a
// paragraph line.
func startsBlock(t string) bool {
	return t == "---" || isItem(t) || strings.HasPrefix(t, "::: ") || strings.HasPrefix(t, "|") ||
		strings.HasPrefix(t, "**") || strings.HasPrefix(t, "{=") || strings.HasPrefix(t, "^ ")
}

// block reads the node starting at the current line.
func (p *textParser) block(indent int) Node {
	l := p.lines[p.pos]
	t := l.text
	switch {
	case t == "---":
		p.pos++
		return Rule{}
	case strings.HasPrefix(t, "::: "):
		return p.directive(indent)
	case strings.HasPrefix(t, "|"):
		tb := p.table(indent)
		return tb
	case isItem(t):
		return List{Items: p.items(indent)}
	case strings.HasPrefix(t, "**") && strings.Contains(t, ".**"):
		p.pos++
		name, first := splitHead(t)
		e := Entries{Name: name}
		if first != "" {
			e.Children = Nodes{Text(first)}
		}
		e.Children = append(e.Children, p.blocks(indent+2)...)
		return e
	case strings.HasPrefix(t, "{="):
		p.pos++
		n, err := parseCell(t)
		if err != nil {
			p.errf(l.n, "%v", err)
			return nil
		}
		return n
	}
	// A paragraph: lines at this indent until a blank line or a block.
	var lines []string
	for p.pos < len(p.lines) {
		c := p.lines[p.pos]
		if c.blank || c.indent != indent || (len(lines) > 0 && startsBlock(c.text)) {
			break
		}
		lines = append(lines, c.text)
		p.pos++
	}
	lines[0] = strings.TrimPrefix(lines[0], "\\")
	return Text(strings.Join(lines, "\n"))
}

// splitHead splits "**Name.** text" into the name and the text.
func splitHead(t string) (name, rest string) {
	i := strings.Index(t, ".**")
	return t[2:i], strings.TrimPrefix(t[i+3:], " ")
}

// items reads list items at indent, until a blank line at the list's
// indent or something that isn't an item.
func (p *textParser) items(indent int) Nodes {
	var out Nodes
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.blank || l.indent != indent || !isItem(l.text) {
			break
		}
		p.pos++
		sub := strings.HasPrefix(l.text, "--")
		rest := strings.TrimPrefix(strings.TrimPrefix(l.text, "-"), "-")
		rest = strings.TrimPrefix(rest, " ")
		switch {
		case rest == "": // a node as the item, indented below
			kids := p.blocks(indent + 2)
			if len(kids) != 1 {
				p.errf(l.n, "a bare - item holds exactly one block, not %d", len(kids))
			}
			if len(kids) > 0 {
				out = append(out, kids[0])
			}
		case strings.HasPrefix(rest, "**") && strings.Contains(rest, ".**"):
			name, first := splitHead(rest)
			it := ListItem{Name: name, Sub: sub}
			if first != "" {
				it.Children = Nodes{Text(first)}
			}
			it.Children = append(it.Children, p.blocks(indent+2)...)
			out = append(out, it)
		case strings.HasPrefix(rest, "{=json "):
			n, err := parseCell(rest)
			if err != nil {
				p.errf(l.n, "%v", err)
			} else {
				out = append(out, n)
			}
		default:
			if sub {
				p.errf(l.n, "a -- item needs a **Name.**")
			}
			out = append(out, Text(strings.TrimPrefix(rest, "\\")))
		}
		if p.pos > 0 && p.lines[p.pos-1].blank {
			break // a blank line ends the list
		}
	}
	return out
}

// table reads a table's rows (and footnotes) at indent.
func (p *textParser) table(indent int) Table {
	var rows [][]string
	var t Table
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.blank || l.indent != indent || !strings.HasPrefix(l.text, "|") {
			break
		}
		rows = append(rows, splitRow(l.text))
		p.pos++
	}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.blank || l.indent != indent || !strings.HasPrefix(l.text, "^ ") {
			break
		}
		t.Footnotes = append(t.Footnotes, Text(strings.TrimPrefix(l.text, "^ ")))
		p.pos++
	}
	start := 0
	switch {
	case len(rows) > 0 && isSeparator(rows[0]):
		t.ColStyles, start = styles(rows[0]), 1
	case len(rows) > 1 && isSeparator(rows[1]):
		for _, c := range rows[0] {
			t.ColLabels = append(t.ColLabels, unescapeCell(c))
		}
		t.ColStyles, start = styles(rows[1]), 2
	}
	for _, r := range rows[start:] {
		cells := make(Nodes, len(r))
		for i, c := range r {
			n, err := parseCell(c)
			if err != nil {
				p.errf(p.lines[p.pos-1].n, "%v", err)
				n = Text(c)
			}
			cells[i] = n
		}
		t.Rows = append(t.Rows, cells)
	}
	return t
}

// splitRow splits "| a | b |" into its cells, keeping pipes inside tags
// and escaped ones.
func splitRow(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, "\\|") {
		s = s[:len(s)-1]
	}
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && depth == 0:
			cur.WriteByte(c)
			cur.WriteByte(s[i+1])
			i++
			continue
		case c == '{' && i+1 < len(s) && (s[i+1] == '@' || s[i+1] == '='):
			depth++
		case c == '{' && depth > 0:
			depth++
		case c == '}' && depth > 0:
			depth--
		case c == '|' && depth == 0:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	return append(out, strings.TrimSpace(cur.String()))
}

func isSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !strings.HasPrefix(c, "--") {
			return false
		}
	}
	return true
}

// styles reads a separator row: "---" is no style, "-- col-2 --" is
// "col-2". All bare dashes means no styles at all.
func styles(cells []string) []string {
	out := make([]string, len(cells))
	any := false
	for i, c := range cells {
		out[i] = strings.Trim(c, "- ")
		any = any || out[i] != ""
	}
	if !any {
		return nil
	}
	return out
}

// unescapeCell undoes escapeCell: the lead escape, then escaped pipes.
func unescapeCell(c string) string {
	c = strings.TrimPrefix(c, "\\")
	return strings.ReplaceAll(c, "\\|", "|")
}

// parseCell reads a table cell, or a lone {=…} line.
func parseCell(c string) (Node, error) {
	if !strings.HasPrefix(c, "{=") {
		return Text(unescapeCell(c)), nil
	}
	if m := rollRe.FindStringSubmatch(c); m != nil {
		lo, _ := strconv.Atoi(m[1])
		hi := lo
		if m[2] != "" {
			hi, _ = strconv.Atoi(m[2])
		}
		r := RollCell{Min: lo, Max: hi, Pad: m[3] != ""}
		if m[4] != "" {
			r.Entry = Nodes{Text(unescapeCell(m[4]))}
		}
		return r, nil
	}
	m := cellFormRe.FindStringSubmatch(c)
	if m == nil {
		return nil, fmt.Errorf("can't read %q", clipText(c))
	}
	switch m[1] {
	case "json":
		var ns Nodes
		if err := json.Unmarshal([]byte("["+m[2]+"]"), &ns); err != nil || len(ns) != 1 {
			return nil, fmt.Errorf("bad {=json}: %v", err)
		}
		return ns[0], nil
	case "dice":
		var d Dice
		for _, tok := range strings.Fields(m[2]) {
			t := diceTermRe.FindStringSubmatch(tok)
			if t == nil {
				return nil, fmt.Errorf("bad dice term %q", tok)
			}
			var term DiceTerm
			if t[4] != "" {
				term.Modifier, _ = strconv.Atoi(t[4])
			} else {
				term.Number, _ = strconv.Atoi(t[1])
				term.Faces, _ = strconv.Atoi(t[2])
				if t[3] != "" {
					term.Modifier, _ = strconv.Atoi(t[3])
				}
			}
			d.Terms = append(d.Terms, term)
		}
		return d, nil
	case "bonus":
		v, speed := m[2], false
		if s, ok := strings.CutSuffix(v, " ft"); ok {
			v, speed = s, true
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("bad bonus %q", m[2])
		}
		return Bonus{Value: n, Speed: speed}, nil
	}
	return nil, fmt.Errorf("can't read %q", clipText(c))
}

func clipText(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

var directiveKinds = map[string]bool{"entries": true, "section": true, "inline": true, "options": true,
	"variant-inner": true, "variant-sub": true, "inset": true, "readaloud": true, "variant": true, "quote": true,
	"list": true, "item": true, "subitem": true, "table": true, "statblock": true, "image": true, "link": true,
	"formula": true}

// directive reads "::: kind attrs name" and its indented body.
func (p *textParser) directive(indent int) Node {
	l := p.lines[p.pos]
	p.pos++
	kind, as, name, err := parseHeader(strings.TrimPrefix(l.text, "::: "))
	if err != nil || !directiveKinds[kind] {
		if err == nil {
			err = fmt.Errorf("unknown directive %q", kind)
		}
		p.errf(l.n, "%v", err)
		p.blocks(indent + 2) // skip its body
		return nil
	}
	num := func(k string) int {
		n, _ := strconv.Atoi(as[k])
		return n
	}
	switch kind {
	case "list":
		var items Nodes
		if nl, ok := p.next(indent + 2); ok {
			if nl.indent > indent+2 {
				p.errf(nl.n, "unexpected indentation")
			}
			items = p.items(nl.indent)
		}
		return List{Name: name, Style: as["style"], Columns: num("columns"), Items: items}
	case "table":
		t := Table{}
		if nl, ok := p.next(indent + 2); ok {
			t = p.table(nl.indent)
		}
		t.Caption = name
		return t
	case "statblock":
		return Statblock{Tag: as["tag"], Name: name, Source: as["source"]}
	case "image":
		return Image{Href: as["href"], Title: as["title"], Credit: as["credit"]}
	case "link":
		return Link{Text: name, Href: as["href"]}
	case "formula":
		f := AbilityFormula{Name: name, Attack: as["attack"] == "true"}
		if a := as["attributes"]; a != "" {
			f.Attributes = strings.Split(a, ",")
		}
		return f
	}
	kids := p.blocks(indent + 2)
	switch kind {
	case "inset":
		return Inset{Name: name, Children: kids}
	case "readaloud":
		return Inset{Style: InsetReadAloud, Name: name, Children: kids}
	case "variant":
		return Inset{Style: InsetVariant, Name: name, Children: kids}
	case "quote":
		return Quote{By: as["by"], From: as["from"], Children: kids}
	case "item", "subitem":
		return ListItem{Name: name, Sub: kind == "subitem", Children: kids}
	}
	for style, k := range entriesKinds {
		if k == kind {
			return Entries{Style: style, Name: name, Count: num("count"), Children: kids}
		}
	}
	return nil
}

var attrKeyRe = regexp.MustCompile(`^([a-z]+)=`)

// parseHeader reads "kind key=value … name".
func parseHeader(s string) (kind string, as map[string]string, name string, err error) {
	kind, s, _ = strings.Cut(s, " ")
	as = map[string]string{}
	for s != "" {
		m := attrKeyRe.FindStringSubmatch(s)
		if m == nil {
			break
		}
		s = s[len(m[0]):]
		var v string
		if strings.HasPrefix(s, "\"") {
			dec := json.NewDecoder(strings.NewReader(s))
			if err := dec.Decode(&v); err != nil {
				return "", nil, "", fmt.Errorf("bad %s= value: %v", m[1], err)
			}
			s = s[dec.InputOffset():]
		} else {
			v, s, _ = strings.Cut(s, " ")
		}
		as[m[1]] = v
		s = strings.TrimPrefix(s, " ")
	}
	name = s
	if n, ok := as["name"]; ok {
		name = n
	}
	return kind, as, name, nil
}
