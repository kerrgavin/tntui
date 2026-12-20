package entries

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Decode parses raw JSON (a single entry or an array of entries) into nodes.
func Decode(raw json.RawMessage) (Nodes, error) {
	var v any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode entries: %w", err)
	}
	return FromValue(v), nil
}

// FromValue converts already-decoded JSON (as produced by encoding/json into
// an any, with or without UseNumber) into nodes. A single value yields a
// one-element slice; nil yields nil. Anything it does not understand becomes
// an Unknown node rather than an error.
func FromValue(v any) Nodes {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		if len(v) == 0 {
			return nil // nil rather than empty, so trees round-trip through JSON (omitempty)
		}
		out := make(Nodes, 0, len(v))
		for _, e := range v {
			if n := node(e); n != nil {
				out = append(out, n)
			}
		}
		return out
	default:
		if n := node(v); n != nil {
			return Nodes{n}
		}
		return nil
	}
}

func node(v any) Node {
	switch v := v.(type) {
	case nil:
		return nil
	case string:
		return Text(v)
	case json.Number, float64, int:
		return Text(numString(v))
	case bool:
		return Text(strconv.FormatBool(v))
	case map[string]any:
		return object(v)
	default:
		return unknown("", v)
	}
}

func object(m map[string]any) Node {
	typ := str(m, "type")
	switch typ {
	case "":
		// Untyped {name, entries} objects appear inside entries arrays and
		// behave like a plain named entries block.
		if _, ok := m["entries"]; ok {
			return Entries{Name: str(m, "name"), Children: FromValue(m["entries"])}
		}
		return unknown(typ, m)
	case "entries":
		return Entries{Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "section":
		return Entries{Style: StyleSection, Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "inline", "inlineBlock":
		return Entries{Style: StyleInline, Children: FromValue(m["entries"])}
	case "options":
		return Entries{Style: StyleOptions, Name: str(m, "name"), Count: num(m, "count"), Children: FromValue(m["entries"])}
	case "variantInner":
		return Entries{Style: StyleVariantInner, Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "variantSub":
		return Entries{Style: StyleVariantSub, Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "inset":
		return Inset{Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "insetReadaloud":
		return Inset{Style: InsetReadAloud, Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "variant":
		return Inset{Style: InsetVariant, Name: str(m, "name"), Children: FromValue(m["entries"])}
	case "quote":
		return Quote{Children: FromValue(m["entries"]), By: str(m, "by"), From: str(m, "from")}
	case "list":
		return List{Name: str(m, "name"), Style: str(m, "style"), Columns: num(m, "columns"), Items: FromValue(m["items"])}
	case "item", "itemSub":
		return ListItem{Name: str(m, "name"), Sub: typ == "itemSub", Children: entryOrEntries(m)}
	case "itemSpell":
		// A paragraph: the name ("At will:") then the entry, unstyled
		// (Renderer._renderItemSpell). Used by species' innate spells.
		if e, ok := m["entry"].(string); ok {
			return Text(strings.TrimSpace(str(m, "name") + " " + e))
		}
		return ListItem{Name: str(m, "name"), Children: entryOrEntries(m)}
	case "table":
		return table(m)
	case "cell":
		return rollCell(m)
	case "dice":
		return dice(m)
	case "bonus", "bonusSpeed":
		return Bonus{Value: num(m, "value"), Speed: typ == "bonusSpeed"}
	case "refClassFeature", "refSubclassFeature", "refOptionalfeature", "refFeat":
		tag := strings.TrimPrefix(typ, "ref")
		tag = strings.ToLower(tag[:1]) + tag[1:]
		return RefEntry{Tag: tag, Target: str(m, tag), Name: str(m, "name")}
	case "image":
		return image(m)
	case "statblock":
		return Statblock{Tag: str(m, "tag"), Name: str(m, "name"), Source: str(m, "source")}
	case "abilityDc", "abilityAttackMod":
		return AbilityFormula{Name: str(m, "name"), Attributes: strs(m["attributes"]), Attack: typ == "abilityAttackMod"}
	case "hr":
		return Rule{}
	case "link":
		return Link{Text: str(m, "text"), Href: href(m["href"])}
	case "spellcasting":
		return SpellcastingFromMap(m)
	default:
		return unknown(typ, m)
	}
}

// entryOrEntries returns the children of nodes that use either a single
// "entry" or an "entries" array.
func entryOrEntries(m map[string]any) Nodes {
	if e, ok := m["entry"]; ok {
		return FromValue(e)
	}
	return FromValue(m["entries"])
}

func table(m map[string]any) Table {
	t := Table{
		Caption:   str(m, "caption"),
		ColLabels: strs(m["colLabels"]),
		ColStyles: strs(m["colStyles"]),
		Footnotes: FromValue(m["footnotes"]),
	}
	// Tables with grouped headers give colLabelRows instead (e.g. XDMG's
	// XP Budget per Character: a spanning "Encounter Difficulty" row over
	// "Party's Level | Low | Moderate | High"). The last row labels the
	// columns; spanning cells above it are dropped (T53).
	if lr, _ := m["colLabelRows"].([]any); len(t.ColLabels) == 0 && len(lr) > 0 {
		last, _ := lr[len(lr)-1].([]any)
		for _, c := range last {
			switch c := c.(type) {
			case string:
				t.ColLabels = append(t.ColLabels, c)
			case map[string]any:
				t.ColLabels = append(t.ColLabels, str(c, "entry"))
			}
		}
	}
	rows, _ := m["rows"].([]any)
	for _, r := range rows {
		// A row is usually an array of cells, but may be {type: "row", row: [...]}.
		if rm, ok := r.(map[string]any); ok {
			r = rm["row"]
		}
		cells, _ := r.([]any)
		row := make(Nodes, 0, len(cells))
		for _, c := range cells {
			n := node(c)
			if n == nil {
				n = Text("")
			}
			row = append(row, n)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func rollCell(m map[string]any) RollCell {
	c := RollCell{Entry: entryOrEntries(m)}
	roll, _ := m["roll"].(map[string]any)
	if _, ok := roll["exact"]; ok {
		c.Min = num(roll, "exact")
		c.Max = c.Min
	} else {
		c.Min, c.Max = num(roll, "min"), num(roll, "max")
	}
	c.Pad, _ = roll["pad"].(bool)
	return c
}

func dice(m map[string]any) Dice {
	var d Dice
	terms, _ := m["toRoll"].([]any)
	for _, t := range terms {
		tm, _ := t.(map[string]any)
		d.Terms = append(d.Terms, DiceTerm{Number: num(tm, "number"), Faces: num(tm, "faces"), Modifier: num(tm, "modifier")})
	}
	return d
}

func image(m map[string]any) Image {
	return Image{Href: href(m["href"]), Title: str(m, "title"), Credit: str(m, "credit")}
}

// href flattens a 5etools href object ({type: internal, path} or
// {type: external, url}) into a string.
func href(v any) string {
	m, _ := v.(map[string]any)
	if p := str(m, "path"); p != "" {
		return p
	}
	return str(m, "url")
}

// spellFreqs are the 5etools spellcasting frequency maps, in display order.
var spellFreqs = []string{"daily", "weekly", "monthly", "yearly", "rest", "restLong", "recharge", "legendary", "charges"}

// SpellcastingFromMap converts a 5etools spellcasting object. It is exported
// because monster stat blocks carry the same structure outside entries.
func SpellcastingFromMap(m map[string]any) Spellcasting {
	s := Spellcasting{
		Name:      str(m, "name"),
		Header:    FromValue(m["headerEntries"]),
		Footer:    FromValue(m["footerEntries"]),
		Ability:   str(m, "ability"),
		DisplayAs: str(m, "displayAs"),
		Hidden:    strs(m["hidden"]),
		Will:      spellList(m["will"]),
		Ritual:    spellList(m["ritual"]),
	}
	for _, freq := range spellFreqs {
		fm, _ := m[freq].(map[string]any)
		keys := make([]string, 0, len(fm))
		for key := range fm {
			keys = append(keys, key)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(keys))) // e.g. 3/day before 1/day
		for _, key := range keys {
			s.Uses = append(s.Uses, SpellUses{Freq: freq, Key: key, Spells: spellList(fm[key])})
		}
	}
	levels, _ := m["spells"].(map[string]any)
	for lv, v := range levels {
		lm, _ := v.(map[string]any)
		n, err := strconv.Atoi(lv)
		if err != nil {
			continue
		}
		s.Levels = append(s.Levels, SpellLevel{Level: n, Slots: num(lm, "slots"), Lower: num(lm, "lower"), Spells: spellList(lm["spells"])})
	}
	sort.Slice(s.Levels, func(i, j int) bool { return s.Levels[i].Level < s.Levels[j].Level })
	return s
}

func unknown(typ string, v any) Unknown {
	raw, err := json.Marshal(v)
	if err != nil {
		raw = []byte(fmt.Sprintf("%v", v))
	}
	return Unknown{Type: typ, Raw: string(raw)}
}

// str returns m[key] if it is a string.
func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// num returns m[key] as an int if it is numeric (or a numeric string).
func num(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int(i)
		}
		f, _ := v.Float64()
		return int(f)
	case float64:
		return int(v)
	case int:
		return v
	case string:
		i, _ := strconv.Atoi(strings.TrimPrefix(v, "+"))
		return i
	}
	return 0
}

// strs returns v as a []string, keeping only string elements.
// spellList reads a list of spells. An entry may be {entry, hidden}; hidden
// spells are left out, as 5etools does (the stat block's text covers them,
// e.g. a zodar's wish).
func spellList(v any) []string {
	var out []string
	for _, e := range asSlice(v) {
		switch x := e.(type) {
		case string:
			out = append(out, x)
		case map[string]any:
			if h, _ := x["hidden"].(bool); !h {
				if s := str(x, "entry"); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

func asSlice(v any) []any {
	arr, _ := v.([]any)
	return arr
}

func strs(v any) []string {
	arr, _ := v.([]any)
	if len(arr) == 0 {
		return nil
	}
	var out []string
	for _, e := range arr {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func numString(v any) string {
	switch v := v.(type) {
	case json.Number:
		return v.String()
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1e15 {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	}
	return ""
}
