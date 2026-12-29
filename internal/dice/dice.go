// Package dice reads and rolls dice: "2d6+3", "4d6kh3", "1d20+5 adv".
package dice

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Dice is what to roll: terms that are added up.
type Dice struct {
	Terms []Term
	// Edge is advantage (1) or disadvantage (-1): a lone d20 is rolled
	// twice, and the higher or lower one counts.
	Edge int
}

// Term is N dice with Faces, or with 0 Faces the number N.
type Term struct {
	N, Faces int
	Keep     int // only this many of the highest, or below 0, of the lowest
	Minus    bool
}

// Roller gives a number from 0 to n-1, as rand.IntN does.
type Roller func(n int) int

const (
	maxDice   = 100
	maxFaces  = 1000
	maxTerms  = 20
	maxNumber = 9999
)

var (
	edgeRe = regexp.MustCompile(`(?i)\s+(adv|advantage|dis|disadvantage)$`)
	apart  = regexp.MustCompile(`\d\s+\d`) // two numbers, not one
	termRe = regexp.MustCompile(`^([+-]?)(?:(\d*)d(\d+|%)(?:(kh|kl|k)(\d+))?|(\d+))`)
)

// Parse reads dice as people type them.
func Parse(s string) (Dice, error) {
	var d Dice
	text := strings.TrimSpace(s)
	if m := edgeRe.FindStringSubmatch(text); m != nil {
		text = text[:len(text)-len(m[0])]
		if d.Edge = 1; strings.EqualFold(m[1][:3], "dis") {
			d.Edge = -1
		}
	}
	bad := fmt.Errorf("can't read the dice %q: want 2d6+3, or 1d20+5 adv", s)
	rest := strings.ToLower(strings.NewReplacer(" ", "", "−", "-").Replace(text))
	if rest == "" || apart.MatchString(text) {
		return Dice{}, bad
	}
	for rest != "" {
		m := termRe.FindStringSubmatch(rest)
		if m == nil || len(d.Terms) > 0 && m[1] == "" {
			return Dice{}, bad
		}
		rest = rest[len(m[0]):]
		t := Term{Minus: m[1] == "-"}
		if m[6] != "" {
			t.N = number(m[6])
			if t.N > maxNumber {
				return Dice{}, fmt.Errorf("%s is too much", m[6])
			}
			d.Terms = append(d.Terms, t)
			continue
		}
		t.N, t.Faces = 1, 100
		if m[2] != "" {
			t.N = number(m[2])
		}
		if m[3] != "%" {
			t.Faces = number(m[3])
		}
		if m[4] != "" {
			if t.Keep = number(m[5]); t.Keep < 1 || t.Keep > t.N {
				return Dice{}, fmt.Errorf("can't keep %s of %d dice", m[5], t.N)
			}
			if m[4] == "kl" {
				t.Keep = -t.Keep
			}
		}
		if t.N < 1 || t.N > maxDice || t.Faces < 1 || t.Faces > maxFaces {
			return Dice{}, fmt.Errorf("can't roll %dd%d: up to %d dice of up to %d faces", t.N, t.Faces, maxDice, maxFaces)
		}
		d.Terms = append(d.Terms, t)
	}
	if len(d.Terms) > maxTerms {
		return Dice{}, errors.New("too many dice")
	}
	if d.Edge != 0 && d.d20() < 0 {
		return Dice{}, errors.New("advantage is for a single d20")
	}
	return d, nil
}

// number reads digits; what's too long is too much for anything.
func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return maxNumber + 1
	}
	return n
}

// d20 is the place of the one d20 of a check, or -1.
func (d Dice) d20() int {
	at := -1
	for i, t := range d.Terms {
		if t.Faces == 20 {
			if at >= 0 || t.N != 1 || t.Minus {
				return -1
			}
			at = i
		}
	}
	return at
}

// Check reports whether it's a check: one d20, which advantage is for.
func (d Dice) Check() bool { return d.d20() >= 0 }

// Rolls reports whether there's anything to roll: "3" is only a number.
func (d Dice) Rolls() bool {
	return slices.ContainsFunc(d.Terms, func(t Term) bool { return t.Faces > 0 })
}

// Plus is the same with n added.
func (d Dice) Plus(n int) Dice {
	if n != 0 {
		d.Terms = append(slices.Clone(d.Terms), Term{N: max(n, -n), Minus: n < 0})
	}
	return d
}

// With adds more dice: 2d6 and 1d6 are 3d6.
func (d Dice) With(more Dice) Dice {
	d.Terms = slices.Clone(d.Terms)
	for _, t := range more.Terms {
		if i := slices.IndexFunc(d.Terms, func(o Term) bool {
			return t.Faces > 0 && o.Faces == t.Faces && o.Minus == t.Minus && o.Keep == 0 && t.Keep == 0
		}); i >= 0 {
			d.Terms[i].N += t.N
		} else {
			d.Terms = append(d.Terms, t)
		}
	}
	return d.Simple()
}

// Simple is the same with its plain numbers added up.
func (d Dice) Simple() Dice {
	out, sum := Dice{Edge: d.Edge}, 0
	for _, t := range d.Terms {
		switch {
		case t.Faces > 0:
			out.Terms = append(out.Terms, t)
		case t.Minus:
			sum -= t.N
		default:
			sum += t.N
		}
	}
	if len(out.Terms) == 0 {
		out.Terms = []Term{{N: max(sum, -sum), Minus: sum < 0}}
		return out
	}
	return out.Plus(sum)
}

// Highest is the most it can come to, as a plain number.
func (d Dice) Highest() Dice {
	d.Terms = slices.Clone(d.Terms)
	for i, t := range d.Terms {
		n := t.N
		if t.Keep != 0 {
			n = min(n, max(t.Keep, -t.Keep))
		}
		if t.Faces > 0 && t.Minus {
			d.Terms[i] = Term{N: n, Minus: true} // each a 1
		} else if t.Faces > 0 {
			d.Terms[i] = Term{N: n * t.Faces}
		}
	}
	return d.Simple()
}

// Double has twice the dice, for a critical hit.
func (d Dice) Double() Dice {
	d.Terms = slices.Clone(d.Terms)
	for i := range d.Terms {
		if d.Terms[i].Faces > 0 {
			d.Terms[i].N *= 2
			d.Terms[i].Keep *= 2
		}
	}
	return d
}

func (t Term) String() string {
	s := strconv.Itoa(t.N)
	if t.Faces > 0 {
		s += "d" + strconv.Itoa(t.Faces)
	}
	if t.Keep > 0 {
		s += "kh" + strconv.Itoa(t.Keep)
	} else if t.Keep < 0 {
		s += "kl" + strconv.Itoa(-t.Keep)
	}
	return s
}

func (d Dice) String() string {
	var b strings.Builder
	for i, t := range d.Terms {
		if t.Minus {
			b.WriteByte('-')
		} else if i > 0 {
			b.WriteByte('+')
		}
		b.WriteString(t.String())
	}
	b.WriteString([]string{" disadvantage", "", " advantage"}[d.Edge+1])
	return b.String()
}

// Result is what came of a roll.
type Result struct {
	Total int
	// Natural is what the d20 of a check shows; 0 without one.
	Natural int
	// Shown is each die, with those that don't count in brackets, and
	// what's added: "17 (4) + 5".
	Shown string
}

// Roll rolls them.
func (d Dice) Roll(r Roller) Result {
	var out Result
	var shown strings.Builder
	d20 := d.d20()
	for i, t := range d.Terms {
		if i > 0 || t.Minus {
			sign := " + "
			if t.Minus {
				sign = " - "
			}
			if i == 0 {
				sign = "-"
			}
			shown.WriteString(sign)
		}
		sum := t.N
		if t.Faces == 0 {
			shown.WriteString(strconv.Itoa(t.N))
		} else {
			if i == d20 && d.Edge != 0 {
				t.N, t.Keep = 2, d.Edge
			}
			var text string
			sum, text = t.roll(r)
			if t.N > 1 && len(d.Terms) > 1 && t.Keep == 0 {
				text = "[" + text + "]"
			}
			shown.WriteString(text)
			if i == d20 {
				out.Natural = sum
			}
		}
		if t.Minus {
			sum = -sum
		}
		out.Total += sum
	}
	out.Shown = shown.String()
	return out
}

func (t Term) roll(r Roller) (int, string) {
	rolled := make([]int, t.N)
	order := make([]int, t.N)
	for i := range rolled {
		rolled[i], order[i] = r(t.Faces)+1, i
	}
	kept := t.N
	if t.Keep != 0 {
		slices.SortStableFunc(order, func(a, b int) int {
			if t.Keep < 0 {
				return rolled[a] - rolled[b]
			}
			return rolled[b] - rolled[a]
		})
		kept = max(t.Keep, -t.Keep)
	}
	sum := 0
	parts := make([]string, t.N)
	for i, at := range order {
		parts[at] = strconv.Itoa(rolled[at])
		if i < kept {
			sum += rolled[at]
		} else {
			parts[at] = "(" + parts[at] + ")"
		}
	}
	return sum, strings.Join(parts, " ")
}

// String is the total and how it came about: "22 = 17 (4) + 5".
func (r Result) String() string {
	total := strconv.Itoa(r.Total)
	if r.Shown == total {
		return total
	}
	return total + " = " + r.Shown
}

var (
	aside  = regexp.MustCompile(`\([^)]*\)`)
	inText = regexp.MustCompile(`([+-]?)\s*\b(\d+d\d+|\d+)\b`)
)

// InText are the dice and numbers in a damage line, added up: those of
// "1d8+3 slashing + 1d6 (Hex)". ok is false if there are no numbers.
func InText(s string) (d Dice, ok bool) {
	var b strings.Builder
	for _, m := range inText.FindAllStringSubmatch(aside.ReplaceAllString(strings.ReplaceAll(s, "−", "-"), ""), -1) {
		if m[1] == "" && b.Len() > 0 {
			m[1] = "+"
		}
		b.WriteString(m[1] + m[2])
	}
	d, err := Parse(b.String())
	return d, err == nil
}
