package builder

import (
	"fmt"
	"regexp"
	"strings"
)

// replaceTxt and its helpers: regex replacement over the text of entries,
// skipping text inside {@tags} unless "tagInsensitive" is set.

func init() {
	modFuncs["replaceTxt"] = modReplaceTxt
}

// modReplaceTxt mirrors _doMod_replaceTxt. path must hold an array. Its
// plain-string elements are rewritten when props includes null (the
// default), and for each object element the listed props are walked and
// every string in them rewritten.
func modReplaceTxt(to map[string]any, path []string, mod map[string]any) error {
	entsV, ok := getPath(to, path)
	if !ok || entsV == nil {
		return nil
	}
	ents, ok := entsV.([]any)
	if !ok {
		return nil
	}
	pattern, _ := mod["replace"].(string)
	re, err := jsRegexp(pattern, stringOf(mod["flags"]))
	if err != nil {
		return fmt.Errorf("replaceTxt: %w", err)
	}
	with := stringOf(mod["with"])
	replace := func(s string) string { return replaceOutsideTags(re, s, with, truthy(mod["tagInsensitive"])) }

	props := []any{nil, "entries", "headerEntries", "footerEntries"}
	if p, ok := mod["props"].([]any); ok {
		props = p
	}
	if len(props) == 0 {
		return nil
	}
	for _, p := range props {
		if p == nil {
			for i, el := range ents {
				if s, ok := el.(string); ok {
					ents[i] = replace(s)
				}
			}
			break
		}
	}
	for _, el := range ents {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		for _, p := range props {
			prop, ok := p.(string)
			if !ok {
				continue
			}
			if v, ok := m[prop]; ok && truthy(v) {
				m[prop] = mapStrings(v, replace)
			}
		}
	}
	return nil
}

// mapStrings applies fn to every string in decoded JSON (MiscUtil walker
// with a string handler). Containers are modified in place.
func mapStrings(v any, fn func(string) string) any {
	switch t := v.(type) {
	case string:
		return fn(t)
	case []any:
		for i := range t {
			t[i] = mapStrings(t[i], fn)
		}
	case map[string]any:
		for k := range t {
			t[k] = mapStrings(t[k], fn)
		}
	}
	return v
}

// replaceOutsideTags mirrors _doReplaceStringHandler: a global replace
// applied separately to each piece of s that is not a {@tag}.
func replaceOutsideTags(re *regexp.Regexp, s, with string, tagInsensitive bool) string {
	if tagInsensitive {
		return jsReplaceAll(re, s, with)
	}
	parts := splitByTags(s)
	for i, p := range parts {
		if !strings.HasPrefix(p, "{@") {
			parts[i] = jsReplaceAll(re, p, with)
		}
	}
	return strings.Join(parts, "")
}

// splitByTags mirrors Renderer.splitByTags: s is cut into top-level
// "{@...}" / "{=...}" tags and the text between them. Like the original,
// inside a tag only "{@" / "{=" deepen the nesting while every "}" closes a
// level.
func splitByTags(s string) []string {
	var out []string
	var cur strings.Builder
	push := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
		}
		cur.Reset()
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '{':
			if i+1 >= len(s) || (s[i+1] != '@' && s[i+1] != '=') {
				cur.WriteByte(c)
				continue
			}
			depth++
			if depth > 1 {
				cur.WriteByte(c)
				continue
			}
			push()
			cur.WriteByte(c)
			cur.WriteByte(s[i+1])
			i++
		case '}':
			cur.WriteByte(c)
			if depth != 0 {
				depth--
				if depth == 0 {
					push()
				}
			}
		default:
			cur.WriteByte(c)
		}
	}
	push()
	return out
}

// jsReplaceAll mirrors String.prototype.replace with a global regex,
// including JavaScript's replacement patterns: $$, $&, $`, $' and $n / $nn
// (a reference to a group that doesn't exist stays literal, and an
// unmatched group becomes empty).
func jsReplaceAll(re *regexp.Regexp, s, with string) string {
	matches := re.FindAllStringSubmatchIndex(s, -1)
	if matches == nil {
		return s
	}
	groups := re.NumSubexp()
	var b strings.Builder
	last := 0
	for _, m := range matches {
		b.WriteString(s[last:m[0]])
		group := func(n int) string {
			if m[2*n] < 0 {
				return ""
			}
			return s[m[2*n]:m[2*n+1]]
		}
		for i := 0; i < len(with); i++ {
			c := with[i]
			if c != '$' || i+1 >= len(with) {
				b.WriteByte(c)
				continue
			}
			next := with[i+1]
			switch {
			case next == '$':
				b.WriteByte('$')
				i++
			case next == '&':
				b.WriteString(group(0))
				i++
			case next == '`':
				b.WriteString(s[:m[0]])
				i++
			case next == '\'':
				b.WriteString(s[m[1]:])
				i++
			case next >= '0' && next <= '9':
				n := int(next - '0')
				width := 1
				if i+2 < len(with) && with[i+2] >= '0' && with[i+2] <= '9' {
					if nn := n*10 + int(with[i+2]-'0'); nn >= 1 && nn <= groups {
						n, width = nn, 2
					}
				}
				if n >= 1 && n <= groups {
					b.WriteString(group(n))
					i += width
				} else {
					b.WriteByte(c)
				}
			default:
				b.WriteByte(c)
			}
		}
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}
