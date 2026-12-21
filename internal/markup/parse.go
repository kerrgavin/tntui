package markup

import "strings"

// Segment is a piece of parsed markup: Text or Tag.
type Segment interface{ isSegment() }

// Text is literal text.
type Text string

// Tag is one {@name text} tag. Text is the raw inner text after the tag
// name, still containing any nested tags and pipes; use Args, Content and
// the classification helpers to interpret it.
type Tag struct {
	Name string
	Text string
}

func (Text) isSegment() {}
func (Tag) isSegment()  {}

// Parse splits s into text and top-level tags. Nested tags stay inside their
// parent's Text. Unbalanced braces are kept as literal text.
func Parse(s string) []Segment {
	if !strings.Contains(s, "{@") {
		if s == "" {
			return nil
		}
		return []Segment{Text(s)}
	}
	var out []Segment
	for len(s) > 0 {
		start := strings.Index(s, "{@")
		if start < 0 {
			out = append(out, Text(s))
			break
		}
		end := matchBrace(s, start)
		if end < 0 {
			out = append(out, Text(s)) // unbalanced: keep the rest literally
			break
		}
		if start > 0 {
			out = append(out, Text(s[:start]))
		}
		out = append(out, newTag(s[start+2:end]))
		s = s[end+1:]
	}
	return out
}

// newTag splits "name inner text" into a Tag.
func newTag(body string) Tag {
	name, text, _ := strings.Cut(body, " ")
	return Tag{Name: name, Text: text}
}

// matchBrace returns the index of the '}' closing the '{' at open, counting
// nested braces, or -1.
func matchBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// Args splits the tag's text on pipes that are not inside nested tags, and
// trims each part, matching 5etools' Renderer.splitTagByPipe.
func (t Tag) Args() []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(t.Text); i++ {
		switch t.Text[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '|':
			if depth == 0 {
				out = append(out, strings.TrimSpace(t.Text[last:i]))
				last = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(t.Text[last:]))
}

// Arg returns the i-th argument, or "" if absent.
func (t Tag) Arg(i int) string {
	args := t.Args()
	if i < len(args) {
		return args[i]
	}
	return ""
}

// Content parses the displayed part of a style tag (everything before the
// first top-level pipe) into segments, for recursive rendering.
func (t Tag) Content() []Segment {
	return Parse(t.Arg(0))
}
