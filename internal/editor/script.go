package editor

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/character"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/effect/tolua"
	"tntui/internal/schema"
	"tntui/internal/tui"
)

// A script is what an entry does to a character (docs/scripts.md). It's a
// text area, checked as it's typed: what doesn't load is a problem, and
// what goes wrong for sample characters a doubt. Without one, it's read from
// the entry's text.

// scriptSource is a target whose entries have scripts: the body whose text
// the one at path is read from, or nil.
type scriptSource interface{ scriptBody(path string) any }

func (t *entityTarget) scriptBody(path string) any {
	if path == "script" && extract.ScriptField(t.b) != nil {
		return t.b
	}
	return nil
}

func (t *classTarget) scriptBody(path string) any {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].script" {
			return &body.ClassFeature{Name: f.Name, Level: f.Level, Entries: f.Entries}
		}
	}
	return nil
}

func (t *subclassTarget) scriptBody(path string) any {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].script" {
			return &body.ClassFeature{Name: f.Name, Level: f.Level, Entries: f.Entries}
		}
	}
	return nil
}

// readFromText is what the text says the entry with the script at path
// does.
func (ed *Editor) readFromText(path string) []effect.Effect {
	if src, ok := ed.s.t.(scriptSource); ok {
		if b := src.scriptBody(path); b != nil {
			list, _ := extract.Of(b, nil)
			return list
		}
	}
	return nil
}

// scriptNotes says beside each script left empty what's read from the text
// instead, and what goes wrong with the others, for the doubts.
func (ed *Editor) scriptNotes() (notes map[string]string, doubts map[string][]string) {
	s := ed.s
	notes, doubts = map[string]string{}, map[string][]string{}
	tried := map[string][]string{}
	for i := range s.rows {
		r := &s.rows[i]
		if r.kind != rowScript {
			continue
		}
		src := ""
		if v := r.value(s.t.body()); v.IsValid() {
			src = v.String()
		}
		if src == "" {
			var does []string
			for _, e := range ed.readFromText(r.path) {
				does = append(does, summary(e))
			}
			if notes[r.path] = "read from the text: nothing"; len(does) > 0 {
				notes[r.path] = "read from the text: " + strings.Join(does, "; ")
			}
			continue
		}
		found, ok := s.tried[src]
		if !ok && !ed.hasProblem(r.path) {
			found = append(definedTwice(src), character.Try(src)...)
		}
		tried[src] = found
		if len(found) > 0 {
			doubts[r.path] = found
		}
	}
	s.tried = tried // most keys change nothing
	return notes, doubts
}

func (ed *Editor) hasProblem(path string) bool {
	for _, p := range ed.s.problems {
		if p.Path == path {
			return true
		}
	}
	return false
}

// scriptFromText writes what's read from the text as a script, to change.
func (ed *Editor) scriptFromText() tea.Cmd {
	s := ed.s
	r := &s.rows[s.cur]
	if r.kind != rowScript {
		return nil
	}
	if v := r.value(s.t.body()); v.IsValid() && v.String() != "" {
		return tui.Status("there's a script already: x clears it")
	}
	src := tolua.Script(ed.readFromText(r.path))
	if src == "" {
		return tui.Status("nothing is read from the text")
	}
	r.write(s.t.body(), func(v reflect.Value) { v.SetString(src) })
	ed.refresh()
	return tui.Status("written from the text: check it, and change what's wrong")
}

// snippets start a script off. The names in them are made up.
var snippets = []schema.Option{
	{Label: "Bonus to a number, while something holds", Value: `function character.sheet(c)
  if not c.armor then
    c:bonus({"ac", "Stealth"}, 1)
  end
end`},
	{Label: "Proficiencies, senses, speeds or spells", Value: `function character.sheet(c)
  c:grant{skills = {"Stealth"}, tools = {"Thieves' Tools"}, senses = {"darkvision 60 ft."}}
end`},
	{Label: "Something the player picks", Value: `function character.choices(c)
  c:choose{what = "option", from = {"Bright", "Dim"}}
end
function character.sheet(c)
  if c:chose("Bright") then
    c:bonus("Perception", 1)
  end
end`},
	{Label: "Limited uses that come back on a rest", Value: `function character.sheet(c)
  c:use{name = "Lamplight", max = c.pb, reset = "long rest"}
end`},
	{Label: "A switch, like a rage, that takes a use", Value: `function character.sheet(c)
  c:use{name = "Lamplight", max = c.pb, reset = "long rest"}
  if c:switch("Lamplight") then
    c:bonus("ac", 1)
  end
end`},
	{Label: "Better attacks with some weapons", Value: `function character.sheet(c)
  c:attack{weapons = {"simple melee", "unarmed"}, damage = 1, dice = "1d4"}
end`},
	{Label: "More damage with some spells", Value: `function character.spell(c, s)
  if s.spell_level == 0 and s:deals("fire") then
    s:add{damage = 1}
  end
end`},
	{Label: "An action that asks for a roll", Value: `function character.sheet(c)
  c:use{name = "Lamplight", max = 1, reset = "short rest"}
end
function character.actions(c)
  c:action{name = "Warm glow", note = "1d10 + " .. c.level, from = "Lamplight", run = function()
    c:spend("Lamplight")
    c:heal(c:roll("1d10 + " .. c.level))
  end}
end`},
	{Label: "When the character drops to 0 hit points", Value: `function character.on.zero_hp(c, e)
  if c.hp == 0 and c:confirm("Constitution save, DC 10: made it?") then
    c:set_hp(1)
  end
end`},
	{Label: "Nothing the sheet counts", Value: strings.TrimSpace(tolua.Nothing)},
}

// scriptMarks are the lines of the script at a row that something is wrong
// with, and that something is odd about.
func (ed *Editor) scriptMarks(i int) (bad, odd map[int]bool) {
	src := ed.s.rows[i].editText(ed.s.t.body())
	lines := func(msgs []string) map[int]bool {
		out := map[int]bool{}
		for _, m := range msgs {
			for _, n := range problemLines(m, src) {
				out[n] = true
			}
		}
		return out
	}
	return lines(ed.rowProblems(i)), lines(ed.s.doubts[ed.s.rows[i].path])
}

// openScript opens the row's script at the first line that needs a look.
func (ed *Editor) openScript(src string) {
	s := ed.s
	s.area = newTextArea(src)
	s.area.code = true
	bad, odd := ed.scriptMarks(s.cur)
	for _, marks := range []map[int]bool{bad, odd} {
		if len(marks) > 0 {
			s.area.goTo(slices.Min(slices.Collect(maps.Keys(marks))) - 1)
			return
		}
	}
}

// addSnippet offers the snippets. What one does in a function the script
// has already goes into that.
func (ed *Editor) addSnippet() tea.Cmd {
	if ed.s.area != nil {
		ed.readArea()
	}
	row := ed.s.cur
	p := newPicker("Add to the script", snippets, false, false)
	p.onChoose = func(values []string) tea.Cmd {
		r := &ed.s.rows[row]
		line := 0
		r.write(ed.s.t.body(), func(v reflect.Value) {
			var src string
			src, line = joinPiece(v.String(), values[0])
			v.SetString(src)
		})
		ed.refresh()
		cmd := ed.editRow()
		if ed.s.area != nil {
			ed.s.area.goTo(line)
		}
		return cmd
	}
	ed.s.pick = p
	return nil
}

// summary is an effect in a few words.
func summary(e effect.Effect) string {
	var s string
	switch does := e.Does(); does[0] {
	case effect.KindGrant:
		g := e.Grant
		var parts []string
		for _, l := range [][]string{g.Armor, g.Weapons, g.Tools, g.Languages, g.Skills, g.Senses, g.Speeds} {
			parts = append(parts, l...)
		}
		for _, x := range []struct {
			what string
			list []string
		}{{"expertise in ", g.Expertise}, {"saves: ", g.Saves}, {"resists ", g.Resist}} {
			if len(x.list) > 0 {
				parts = append(parts, x.what+strings.Join(x.list, ", "))
			}
		}
		for _, x := range g.Spells {
			name, _, _ := strings.Cut(x, "|")
			parts = append(parts, name)
		}
		s = strings.Join(parts, ", ")
	case effect.KindChoose:
		n := string(e.Choose.Count)
		if n == "" {
			n = "1"
		}
		s = "choose " + n + " " + e.Choose.What
	case effect.KindAttack:
		s = "attacks"
		if len(e.Attack.Weapons) > 0 {
			s += " with " + strings.Join(e.Attack.Weapons, " or ")
		}
		if e.Attack.Use != "" {
			s += " use " + e.Attack.Use
		}
		for _, x := range []struct {
			what string
			n    effect.Amount
		}{{" to hit", e.Attack.Hit}, {" damage", e.Attack.Damage}} {
			if x.n != "" {
				s += ", +" + string(x.n) + x.what
			}
		}
		if e.Attack.Dice != "" {
			s += ", +" + string(e.Attack.Dice)
		}
	case effect.KindBonus:
		s = strings.Join(e.Bonus.To, ", ") + " +" + string(e.Bonus.Add)
	case effect.KindAbility:
		if s = fmt.Sprintf("%s %+d", strings.Join(e.Ability.Of, ", "), e.Ability.Add); e.Ability.Set > 0 {
			s = fmt.Sprintf("%s is %d", strings.Join(e.Ability.Of, ", "), e.Ability.Set)
		}
	case effect.KindArmorClass:
		s = "AC " + string(e.ArmorClass)
	case effect.KindUse:
		s = e.Use.Name + " × " + string(e.Use.Max) + " per " + e.Use.Reset
	case effect.KindSpend:
		if s = e.Spend.Name + " spends " + string(e.Spend.Cost); e.Spend.Cost == "" {
			s += "1"
		}
		s += " of " + e.Spend.From
	case effect.KindDice:
		s = e.Dice.Name + " " + string(e.Dice.Roll)
	case effect.KindRegain:
		s = e.Regain.Name + " gives back " + strings.TrimSpace(string(e.Regain.Amount)+" "+e.Regain.What)
		if e.Regain.For != "" {
			s += " for " + strings.TrimSpace(string(e.Regain.Cost)+" "+e.Regain.For)
		}
	case effect.KindAdvantage:
		s = "advantage on "
		if e.Advantage.Disadvantage {
			s = "disadvantage on "
		}
		s = strings.TrimSpace(s + strings.Join(e.Advantage.On, ", ") + " " + e.Advantage.Only)
	case effect.KindNote:
		s = e.Note
	}
	if e.Part != "" {
		s = e.Part + ": " + s
	}
	return s
}
