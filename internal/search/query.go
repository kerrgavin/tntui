package search

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"tntui/internal/model"
)

// Query is a parsed search: name text plus filters.
//
// Query syntax (see Parse): whitespace-separated words; words of the form
// key:value are filters and the rest is the name to match. Filters:
//
//	kind:monster            entity kind (k: for short); comma-separated values mean "any of"
//	ed:2014  ed:2024        edition (also classic / one)
//	src:MM                  source id (source: too); an anthology id covers its parts
//	is:legendary            a flag: npc, named, legendary, mythic, spellcaster, swarm, summon, ...
//	cr:1/4  cr:>5  cr:1-4   any facet: a value, a comparison (> >= < <=) or a range
//	type:fey,fiend          any of several values
//	type:!undead  -type:fey negation
//	#curse  -#curse         a tag of the user's (T74): the tags facet
//
// Facet values match case-insensitively, by prefix ("type:mon" matches
// monstrosity) unless both sides are numbers, which compare numerically
// ("cr:1" is CR 1, not 1/4 or 10). Facet keys have short aliases: lvl
// (level), sz (size), al (align), has (creature: a monster in an encounter
// or table) and loc (location); those two match at the start of any word,
// "has:dragon".
type Query struct {
	Text     string // folded name text
	Kinds    []model.Kind
	Edition  model.Edition // EditionUnknown = any
	Sources  []string      // lower-case source ids; nil = any
	Facets   []Predicate
	NotKinds bool // Kinds is an exclusion list
}

// Op is a facet predicate's comparison.
type Op uint8

// Predicate operators.
const (
	OpMatch Op = iota // equal to (or, for text, starting with) one of Values
	OpLT
	OpLE
	OpGT
	OpGE
	OpRange // Lo <= v <= Hi
)

// Predicate is one facet filter.
type Predicate struct {
	Key    string
	Op     Op
	Values []string // OpMatch, folded
	Lo, Hi float64  // comparisons use Lo; OpRange uses both
	Negate bool

	nums  []float64 // per Value: its number, if isNum
	isNum []bool
}

var facetAliases = map[string]string{"lvl": "level", "sz": "size", "al": "align", "is": "flag", "flags": "flag", "cat": "category", "has": "creature", "loc": "location"}

// Parse parses a search input. Incomplete filters ("cr:" while typing) are
// ignored. Invalid filters are skipped and reported together in the error;
// the returned Query is usable either way.
func Parse(input string) (Query, error) {
	var q Query
	var text []string
	var errs []error
	for _, tok := range fields(input) {
		if tag, negate, ok := tagToken(tok); ok {
			if tag != "" { // "#" alone is still being typed
				q.addFilter("tags", tag, negate)
			}
			continue
		}
		i := strings.IndexByte(tok, ':')
		if i <= 0 {
			text = append(text, tok)
			continue
		}
		key, val := strings.ToLower(tok[:i]), tok[i+1:]
		negate := false
		if strings.HasPrefix(key, "-") {
			negate, key = true, key[1:]
		}
		if strings.HasPrefix(val, "!") {
			negate, val = !negate, val[1:]
		}
		if val == "" || key == "" {
			continue // still being typed
		}
		if err := q.addFilter(key, val, negate); err != nil {
			errs = append(errs, err)
		}
	}
	q.Text = fold(strings.Join(text, " "))
	return q, errors.Join(errs...)
}

// tagToken reads "#curse", "-#curse" or "#!curse": a tag filter. Tags
// may hold colons ("#setting:eberron"), so it's read before key:value.
func tagToken(tok string) (tag string, negate, ok bool) {
	if rest, found := strings.CutPrefix(tok, "-#"); found {
		tok, negate = "#"+rest, true
	}
	tag, ok = strings.CutPrefix(tok, "#")
	if !ok {
		return "", false, false
	}
	if rest, found := strings.CutPrefix(tag, "!"); found {
		tag, negate = rest, !negate
	}
	return tag, negate, true
}

// fields splits a query on spaces, except inside double quotes, which
// group words ("tool:\"thieves' tools\"") and are dropped. An unclosed
// quote runs to the end, so a value being typed still filters.
func fields(input string) []string {
	var out []string
	var cur strings.Builder
	quoted, has := false, false
	for _, r := range input {
		switch {
		case r == '"':
			quoted, has = !quoted, true
		case !quoted && (r == ' ' || r == '\t' || r == '\n'):
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has && cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (q *Query) addFilter(key, val string, negate bool) error {
	values := strings.Split(val, ",")
	switch key {
	case "kind", "k":
		for _, v := range values {
			k, ok := parseKind(v)
			if !ok {
				return fmt.Errorf("unknown kind %q", v)
			}
			q.Kinds = append(q.Kinds, k)
		}
		q.NotKinds = negate
	case "ed", "edition":
		switch strings.ToLower(val) {
		case "2014", "classic", "14":
			q.Edition = model.EditionClassic
		case "2024", "one", "24":
			q.Edition = model.EditionOne
		default:
			return fmt.Errorf("unknown edition %q (use 2014 or 2024)", val)
		}
	case "src", "source":
		for _, v := range values {
			q.Sources = append(q.Sources, strings.ToLower(v))
		}
	default:
		if a, ok := facetAliases[key]; ok {
			key = a
		}
		p, err := parsePredicate(key, values)
		if err != nil {
			return err
		}
		p.Negate = negate
		q.Facets = append(q.Facets, p)
	}
	return nil
}

var kindAliases = map[string]model.Kind{
	"mon": model.KindMonster, "monsters": model.KindMonster, "creature": model.KindMonster,
	"spells": model.KindSpell, "items": model.KindItem, "feats": model.KindFeat,
	"rule": model.KindVariantRule, "rules": model.KindVariantRule, "cond": model.KindCondition,
	"leg": model.KindLegendaryGroup, "lair": model.KindLegendaryGroup,
}

func parseKind(s string) (model.Kind, bool) {
	if k, ok := model.ParseKind(s); ok {
		return k, true
	}
	k, ok := kindAliases[strings.ToLower(s)]
	return k, ok
}

func parsePredicate(key string, values []string) (Predicate, error) {
	p := Predicate{Key: key}
	if len(values) == 1 {
		v := values[0]
		for _, c := range []struct {
			prefix string
			op     Op
		}{{">=", OpGE}, {"<=", OpLE}, {">", OpGT}, {"<", OpLT}} {
			if rest, ok := strings.CutPrefix(v, c.prefix); ok {
				n, ok := parseNumber(rest)
				if !ok {
					return p, fmt.Errorf("%s: %q is not a number", key, rest)
				}
				p.Op, p.Lo = c.op, n
				return p, nil
			}
		}
		if lo, hi, ok := strings.Cut(v, "-"); ok && lo != "" {
			a, okA := parseNumber(lo)
			b, okB := parseNumber(hi)
			if okA && okB {
				p.Op, p.Lo, p.Hi = OpRange, a, b
				return p, nil
			}
		}
	}
	for _, v := range values {
		if v != "" {
			p.Values = append(p.Values, fold(v))
			n, ok := parseNumber(v)
			p.nums = append(p.nums, n)
			p.isNum = append(p.isNum, ok)
		}
	}
	return p, nil
}

// looksNumeric reports whether s could be a number or fraction, so the
// parser (which allocates an error on failure) only sees likely numbers.
func looksNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c == '.' || c == '/' || c == '-' && i == 0) {
			return false
		}
	}
	return true
}

// parseNumber parses an integer, decimal or fraction ("1/4").
func parseNumber(s string) (float64, bool) {
	if !looksNumeric(s) {
		return 0, false
	}
	if a, b, ok := strings.Cut(s, "/"); ok {
		n, err1 := strconv.ParseFloat(a, 64)
		d, err2 := strconv.ParseFloat(b, 64)
		if err1 != nil || err2 != nil || d == 0 {
			return 0, false
		}
		return n / d, true
	}
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil
}

// Matches reports whether facet values satisfy p, for facets worked out
// outside the index (an encounter's difficulty, T89).
func (p *Predicate) Matches(values ...string) bool { return p.matches(values) }

// matches reports whether an entity's facet values satisfy p.
func (p *Predicate) matches(values []string) bool {
	return p.test(values) != p.Negate
}

func (p *Predicate) test(values []string) bool {
	for _, v := range values {
		if p.Op != OpMatch {
			n, ok := parseNumber(v)
			if !ok {
				continue
			}
			switch {
			case p.Op == OpLT && n < p.Lo, p.Op == OpLE && n <= p.Lo,
				p.Op == OpGT && n > p.Lo, p.Op == OpGE && n >= p.Lo,
				p.Op == OpRange && n >= p.Lo && n <= p.Hi:
				return true
			}
			continue
		}
		vn, vNum, parsed := 0.0, false, false
		for i, want := range p.Values {
			if p.isNum[i] {
				if !parsed {
					vn, vNum = parseNumber(v)
					parsed = true
				}
				if vNum { // both numbers: compare numerically
					if vn == p.nums[i] {
						return true
					}
					continue
				}
			}
			if len(v) >= len(want) && strings.EqualFold(v[:len(want)], want) {
				return true
			}
			if (p.Key == "creature" || p.Key == "location") && strings.Contains(v, " "+want) { // both lower case
				return true
			}
		}
	}
	return false
}
