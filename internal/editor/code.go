package editor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

// Scripts in a text area: colours, line numbers and indentation.

const codeIndent = 2

var (
	luaWords = []string{"and", "break", "do", "else", "elseif", "end", "false", "for", "function", "goto", "if", "in", "local",
		"nil", "not", "or", "repeat", "return", "then", "true", "until", "while"}

	codeWord    = lipgloss.NewStyle().Foreground(lipgloss.Magenta)
	codeString  = lipgloss.NewStyle().Foreground(lipgloss.Green)
	codeNumber  = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	codeComment = dim

	// opensRe is a line that what follows is indented under.
	opensRe = regexp.MustCompile(`(\b(then|do|else|repeat)|[{(]|\bfunction\b[^()]*\([^()]*\))$`)
	// closesRe is a line that goes back out, as far as it's typed.
	closesRe = regexp.MustCompile(`^(end|else|elseif|until|[})]+)$`)
)

// codeStyles are the styles of a line's characters; nil for plain. Each
// line is read on its own, so text over several lines isn't coloured.
func codeStyles(l []rune) []*lipgloss.Style {
	out := make([]*lipgloss.Style, len(l))
	paint := func(from, to int, st *lipgloss.Style) {
		for i := from; i < to; i++ {
			out[i] = st
		}
	}
	word := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	for i := 0; i < len(l); {
		j := i + 1
		switch r := l[i]; {
		case r == '-' && j < len(l) && l[j] == '-':
			j = len(l)
			paint(i, j, &codeComment)
		case r == '"' || r == '\'':
			for j < len(l) && l[j] != r {
				if l[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(l))
			paint(i, j, &codeString)
		case word(r):
			for j < len(l) && (word(l[j]) || unicode.IsDigit(r) && l[j] == '.') {
				j++
			}
			if unicode.IsDigit(r) {
				paint(i, j, &codeNumber)
			} else if slices.Contains(luaWords, string(l[i:j])) {
				paint(i, j, &codeWord)
			}
		}
		i = j
	}
	return out
}

// drawCode draws a line in its styles, with the cursor at a character, or
// after the last; below 0 for none.
func drawCode(text []rune, styles []*lipgloss.Style, cursor int) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		j := i + 1
		if i == cursor {
			b.WriteString(selStyle.Render(string(text[i])))
			i = j
			continue
		}
		for j < len(text) && j != cursor && styles[j] == styles[i] {
			j++
		}
		if part := string(text[i:j]); styles[i] != nil {
			b.WriteString(styles[i].Render(part))
		} else {
			b.WriteString(part)
		}
		i = j
	}
	if cursor >= len(text) {
		b.WriteString(selStyle.Render(" "))
	}
	return b.String()
}

// withoutComment is a line's code, trimmed.
func withoutComment(l []rune) string {
	for i, st := range codeStyles(l) {
		if st == &codeComment {
			l = l[:i]
			break
		}
	}
	return strings.TrimSpace(string(l))
}

func indentOf(l []rune) int {
	n := 0
	for n < len(l) && l[n] == ' ' {
		n++
	}
	return n
}

// reindent moves a line that's just become "end" or the like back to where
// what it closes is.
func (t *textArea) reindent() {
	line := t.lines[t.row]
	if t.col != len(line) || !closesRe.MatchString(strings.TrimSpace(string(line))) {
		return
	}
	i := t.row - 1
	for i >= 0 && withoutComment(t.lines[i]) == "" {
		i--
	}
	if i < 0 {
		return
	}
	want := indentOf(t.lines[i])
	if !opensRe.MatchString(withoutComment(t.lines[i])) {
		want = max(want-codeIndent, 0)
	}
	had := indentOf(line)
	t.lines[t.row] = append([]rune(strings.Repeat(" ", want)), line[had:]...)
	t.col += want - had
}

// lineRe finds the line a script's problem names.
var lineRe = regexp.MustCompile(`(?:^|, )line (\d+): `)

// Problems with a name say no line, but which name it is.
var (
	noFieldRe = regexp.MustCompile(`(?:^|, )(\w+) has no "(\w+)"`)
	noSetRe   = regexp.MustCompile(`(?:^|, )(\w+)\.(\w+) can't be set`)
	noHookRe  = regexp.MustCompile(`there's no (character[\w.]*)\.(\w+) to define`)
)

// problemLines are the lines, from 1, that a script's problem is about.
func problemLines(msg, src string) []int {
	if m := lineRe.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		return []int{n}
	}
	var out []int
	for _, re := range []*regexp.Regexp{noFieldRe, noSetRe, noHookRe} {
		m := re.FindStringSubmatch(msg)
		if m == nil {
			continue
		}
		uses := regexp.MustCompile(`\b` + regexp.QuoteMeta(m[1]) + `\s*[.:]\s*` + m[2] + `\b`)
		for i, l := range strings.Split(src, "\n") {
			if uses.MatchString(withoutComment([]rune(l))) {
				out = append(out, i+1)
			}
		}
		break
	}
	return out
}

var functionRe = regexp.MustCompile(`^function\s+(character[\w.]*)\s*\(`)

// joinPiece adds a ready-made piece to a script. What it puts in a function
// the script has already goes at the end of that one, since Lua keeps only
// the last of a name. line is where the first of it went, from 0.
func joinPiece(src, piece string) (out string, line int) {
	lines := strings.Split(strings.TrimRight(src, "\n"), "\n")
	if strings.TrimSpace(src) == "" {
		return piece + "\n", 0
	}
	line = -1
	at := func(n int) {
		if line < 0 || n < line {
			line = n
		}
	}
	for _, block := range blocks(strings.Split(piece, "\n")) {
		head := block[0]
		start := slices.Index(lines, head)
		end := -1
		if start >= 0 && functionRe.MatchString(head) && len(block) > 2 {
			if end = slices.Index(lines[start:], "end"); end > 0 {
				end += start
			}
		}
		if end <= 0 {
			lines = append(lines, "")
			at(len(lines))
			lines = append(lines, block...)
			continue
		}
		lines = slices.Insert(lines, end, block[1:len(block)-1]...)
		at(end)
	}
	return strings.Join(lines, "\n") + "\n", line
}

// blocks splits code into its functions, each ending with an "end" of its
// own at the margin.
func blocks(lines []string) [][]string {
	var out [][]string
	start := 0
	for i, l := range lines {
		if l == "end" || i == len(lines)-1 {
			out = append(out, lines[start:i+1])
			start = i + 1
		}
	}
	return out
}

// definedTwice says which functions a script defines more than once.
func definedTwice(src string) []string {
	var out []string
	first := map[string]int{}
	for i, l := range strings.Split(src, "\n") {
		if m := functionRe.FindStringSubmatch(l); m != nil {
			if n := first[m[1]]; n > 0 {
				out = append(out, "line "+strconv.Itoa(n)+": "+m[1]+" is defined again on line "+strconv.Itoa(i+1)+", and only that one counts")
			}
			first[m[1]] = i + 1
		}
	}
	return out
}
