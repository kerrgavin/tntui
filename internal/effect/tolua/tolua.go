// Package tolua writes effects as the Lua that does the same.
package tolua

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
)

// Nothing is the script of an entry that does nothing a sheet can count.
const Nothing = "-- Nothing the sheet counts.\n"

// Script is the script for an entry with these effects; "" for none.
func Script(list []effect.Effect) string {
	var choices, scores, sheet hook
	// Options come first, as the sheet has them: the rest asks which.
	for _, options := range []bool{true, false} {
		for _, e := range list {
			if e.Choose != nil && (e.Choose.What == effect.Option) == options {
				choices.add(e)
			}
		}
	}
	for _, e := range list {
		switch {
		case e.Choose != nil:
		case e.Ability != nil:
			scores.add(e)
		default:
			sheet.add(e)
		}
	}
	var out []string
	for _, h := range []struct {
		name string
		hook
	}{{"choices", choices}, {"scores", scores}, {"sheet", sheet}} {
		if len(h.lines) > 0 {
			h.end()
			out = append(out, "function character."+h.name+"(c)\n"+strings.Join(h.lines, "\n")+"\nend\n")
		}
	}
	return strings.Join(out, "\n")
}

// hook is the body of a function.
type hook struct {
	lines []string
	guard string // of the if that's open
}

func (h *hook) end() {
	if h.guard != "" {
		h.lines, h.guard = append(h.lines, "  end"), ""
	}
}

func (h *hook) add(e effect.Effect) {
	if g := guard(e); g != h.guard {
		h.end()
		if g != "" {
			h.lines, h.guard = append(h.lines, "  if "+g+" then"), g
		}
	}
	on := "c"
	if e.Part != "" {
		on = "c:part(" + quote(e.Part) + ")"
	}
	indent := "  "
	if h.guard != "" {
		indent = "    "
	}
	h.lines = append(h.lines, indent+on+":"+call(e))
}

// guard is what must hold, as Lua. Whether something is switched on comes
// after what decides that the character has it, and before the rest: asking
// is what lists the switch.
func guard(e effect.Effect) string {
	var has, on, rest []string
	if e.From > 1 {
		has = append(has, fmt.Sprintf("c.level >= %d", e.From))
	}
	for _, w := range e.When {
		if name, ok := effect.Chosen(w); ok {
			has = append(has, "c:chose("+quote(name)+")")
		} else if name, ok := effect.Active(w); ok {
			on = append(on, "c:switch("+quote(name)+")")
		} else if name, ok := effect.NeedsFeature(w); ok {
			rest = append(rest, "c:has("+quote(name)+")")
		} else {
			rest = append(rest, map[string]string{
				"armor":           `c.armor`,
				"no armor":        `not c.armor`,
				"no heavy armor":  `c.armor ~= "heavy"`,
				"no medium armor": `c.armor ~= "heavy" and c.armor ~= "medium"`,
				"no shield":       `not c.shield`,
				"one weapon":      `c.weapons == 1`,
			}[w])
		}
	}
	return strings.Join(append(append(has, on...), rest...), " and ")
}

func call(e effect.Effect) string {
	var t table
	switch {
	case e.Grant != nil:
		g := e.Grant
		for _, x := range []struct {
			name string
			list []string
		}{{"armor", g.Armor}, {"weapons", g.Weapons}, {"tools", g.Tools}, {"languages", g.Languages}, {"skills", g.Skills},
			{"expertise", g.Expertise}, {"saves", g.Saves}, {"resist", g.Resist}, {"senses", g.Senses}, {"speeds", g.Speeds}, {"spells", g.Spells}} {
			t.list(x.name, x.list)
		}
		return "grant" + t.String()
	case e.Choose != nil:
		x := e.Choose
		t.text("what", x.What)
		t.amount("count", x.Count)
		t.list("from", x.From)
		t.number("add", x.Add)
		t.number("max", x.Max)
		t.text("change", x.Change)
		return "choose" + t.String()
	case e.Attack != nil:
		a := e.Attack
		t.list("weapons", a.Weapons)
		t.yes("pick", a.Pick)
		t.text("use", a.Use)
		t.yes("proficient", a.Proficient)
		t.amount("hit", a.Hit)
		t.amount("damage", a.Damage)
		t.text("with", a.With)
		t.roll("dice", a.Dice)
		return "attack" + t.String()
	case e.Bonus != nil:
		return fmt.Sprintf("bonus(%s, %s)", names(e.Bonus.To), amount(e.Bonus.Add))
	case e.Ability != nil:
		a := e.Ability
		if a.Set > 0 {
			return fmt.Sprintf("set_score(%s, %d)", names(a.Of), a.Set)
		}
		if a.Max > 0 {
			return fmt.Sprintf("raise(%s, %d, %d)", names(a.Of), a.Add, a.Max)
		}
		return fmt.Sprintf("raise(%s, %d)", names(a.Of), a.Add)
	case e.ArmorClass != "":
		return "armor_class(" + amount(e.ArmorClass) + ")"
	case e.Use != nil:
		u := e.Use
		t.text("name", u.Name)
		t.amount("max", u.Max)
		t.text("reset", u.Reset)
		if n, err := strconv.Atoi(string(u.Back)); err == nil {
			t.add("back", strconv.Itoa(n))
		} else {
			t.roll("back", u.Back)
		}
		return "use" + t.String()
	case e.Spend != nil:
		t.text("name", e.Spend.Name)
		t.text("from", e.Spend.From)
		t.amount("cost", e.Spend.Cost)
		return "spend" + t.String()
	case e.Dice != nil:
		return fmt.Sprintf("dice(%s, %s)", quote(e.Dice.Name), roll(e.Dice.Roll))
	case e.Advantage != nil:
		a := e.Advantage
		name := "advantage"
		if a.Disadvantage {
			name = "disadvantage"
		}
		if a.Only != "" {
			return fmt.Sprintf("%s(%s, %s)", name, names(a.On), quote(a.Only))
		}
		return fmt.Sprintf("%s(%s)", name, names(a.On))
	case e.Regain != nil:
		r := e.Regain
		t.text("name", r.Name)
		t.text("what", r.What)
		if r.Amount == effect.SlotLevel {
			t.text("amount", string(r.Amount))
		} else {
			t.amount("amount", r.Amount)
		}
		t.yes("upto", r.Upto)
		t.amount("level", r.Level)
		t.yes("new", r.New)
		t.text("from", r.For)
		t.amount("cost", r.Cost)
		if len(r.Costs) > 0 {
			var c []string
			for _, n := range r.Costs {
				c = append(c, strconv.Itoa(n))
			}
			t.add("costs", "{"+strings.Join(c, ", ")+"}")
		}
		t.text("on", r.When)
		return "regain" + t.String()
	}
	return "note(" + quote(e.Note) + ")"
}

// table is a Lua table being written.
type table []string

func (t table) String() string { return "{" + strings.Join(t, ", ") + "}" }

func (t *table) add(name, value string) { *t = append(*t, name+" = "+value) }

func (t *table) text(name, v string) {
	if v != "" {
		t.add(name, quote(v))
	}
}

func (t *table) list(name string, v []string) {
	if len(v) > 0 {
		t.add(name, quotes(v))
	}
}

func (t *table) yes(name string, v bool) {
	if v {
		t.add(name, "true")
	}
}

func (t *table) number(name string, n int) {
	if n != 0 {
		t.add(name, strconv.Itoa(n))
	}
}

func (t *table) amount(name string, a effect.Amount) {
	if a != "" {
		t.add(name, amount(a))
	}
}

func (t *table) roll(name string, r effect.Roll) {
	if r != "" {
		t.add(name, roll(r))
	}
}

// quote writes a Lua string.
func quote(s string) string {
	s = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(s)
	return `"` + s + `"`
}

func quotes(v []string) string {
	var out []string
	for _, s := range v {
		out = append(out, quote(s))
	}
	return "{" + strings.Join(out, ", ") + "}"
}

// names is one name, or a list of them.
func names(v []string) string {
	if len(v) == 1 {
		return quote(v[0])
	}
	return quotes(v)
}

// byLevel writes "1 at 2 then 2 at 17", each part by one; none is what it is
// before the first.
func byLevel(text, none string, one func(string) string) string {
	type step struct {
		from  int
		value string
	}
	var steps []step
	for _, s := range strings.Split(text, " then ") {
		s = strings.TrimSpace(s)
		from := 1
		if i := strings.LastIndex(s, " at "); i >= 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(s[i+4:])); err == nil {
				s, from = strings.TrimSpace(s[:i]), n
			}
		}
		steps = append(steps, step{from, one(s)})
	}
	if len(steps) == 1 && steps[0].from <= 1 {
		return steps[0].value
	}
	slices.SortStableFunc(steps, func(a, b step) int { return a.from - b.from })
	var out []string
	for _, s := range steps {
		out = append(out, fmt.Sprintf("[%d] = %s", s.from, s.value))
	}
	v := "c:by_level{" + strings.Join(out, ", ") + "}"
	if steps[0].from > 1 && none != "" {
		v += " or " + none
	}
	return v
}

// amount writes "1 + cha min 1" as math.max(1 + c.cha, 1).
func amount(a effect.Amount) string {
	return byLevel(string(a), "0", func(s string) string {
		if col, ok := strings.CutPrefix(s, "table "); ok {
			return "c:column(" + quote(col) + ")"
		}
		words := strings.Fields(s)
		least := ""
		if n := len(words); n > 2 && words[n-2] == "min" {
			least, words = words[n-1], words[:n-2]
		}
		for i, w := range words {
			switch {
			case w == "/":
				words[i] = "//"
			case w == "level" || w == "pb" || slices.Contains(effect.Abilities, w):
				words[i] = "c." + w
			}
		}
		if s = strings.Join(words, " "); least != "" {
			s = "math.max(" + s + ", " + least + ")"
		}
		return s
	})
}

// roll writes "1d10 + level" as "1d10 + " .. c.level.
func roll(r effect.Roll) string {
	return byLevel(string(r), "", func(s string) string {
		if col, ok := strings.CutPrefix(s, "table "); ok {
			return "c:column_dice(" + quote(col) + ")"
		}
		dice, plus, has := strings.Cut(s, " + ")
		sign := " + "
		if !has {
			if dice, plus, has = strings.Cut(s, " - "); has {
				sign = " - "
			}
		}
		out := quote(dice)
		if many, die, ok := strings.Cut(dice, " d"); ok { // "pb d4"
			out = "c." + many + " .. " + quote("d"+die)
			if many != "pb" && many != "level" {
				out = "math.max(c." + many + ", 1) .. " + quote("d"+die)
			}
		}
		if !has {
			return out
		}
		if _, err := strconv.Atoi(plus); err == nil {
			return strings.TrimSuffix(out, `"`) + sign + plus + `"`
		}
		n := amount(effect.Amount(plus))
		if strings.Contains(n, " ") && !strings.HasPrefix(n, "math.max") {
			n = "(" + n + ")"
		}
		return out + ` .. "` + sign + `" .. ` + n
	})
}
