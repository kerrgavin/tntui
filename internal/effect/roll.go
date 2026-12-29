package effect

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Roll is dice, and what's added to them: "2d6", "1d10 + level", "pb d4" (as
// many as the proficiency bonus), or a class table's column ("table Sneak
// Attack"). Like an Amount it can change with the level: "1d8 at 11 then
// 2d8 at 14".
type Roll string

var (
	rollRe = regexp.MustCompile(`^(?:(\d*)|(level|pb|str|dex|con|int|wis|cha) )d(\d+)(?: ([+-]) (.+))?$`)
	cellRe = regexp.MustCompile(`(?i)(\d*)d(\d+)`)
)

// steps splits a roll by the levels it changes at.
func (r Roll) steps(each func(text string, from int)) {
	for _, s := range strings.Split(string(r), " then ") {
		s = strings.TrimSpace(s)
		from := 0
		if i := strings.LastIndex(s, " at "); i >= 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(s[i+4:])); err == nil {
				s, from = strings.TrimSpace(s[:i]), n
			}
		}
		each(s, from)
	}
}

// Check says what's wrong with it, if anything is; empty is fine.
func (r Roll) Check() (err error) {
	if r == "" {
		return nil
	}
	r.steps(func(s string, _ int) {
		if strings.HasPrefix(s, "table ") || err != nil {
			return
		}
		m := rollRe.FindStringSubmatch(s)
		if m == nil || m[5] != "" && Amount(m[5]).Check() != nil {
			err = fmt.Errorf("can't read the dice %q: want 2d6, 1d10 + level or table NAME", s)
		}
	})
	return err
}

// At is the roll at a level, "2d6+3"; "" before it starts, or if it can't
// be read.
func (r Roll) At(e Env) string {
	text, best := "", -1
	r.steps(func(s string, from int) {
		if e.Level >= from && from > best {
			text, best = s, from
		}
	})
	if col, ok := strings.CutPrefix(text, "table "); ok {
		if e.Cell == nil {
			return ""
		}
		m := cellRe.FindStringSubmatch(e.Cell(col))
		if m == nil {
			return ""
		}
		return max(m[1], "1") + "d" + m[2]
	}
	m := rollRe.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	n := 1
	if m[1] != "" {
		n, _ = strconv.Atoi(m[1])
	} else if m[2] != "" {
		n = max(Amount(m[2]).At(e), 1)
	}
	out := strconv.Itoa(n) + "d" + m[3]
	if m[5] != "" {
		plus := Amount(m[5]).At(e)
		if m[4] == "-" {
			plus = -plus
		}
		if plus != 0 {
			out += fmt.Sprintf("%+d", plus)
		}
	}
	return out
}
