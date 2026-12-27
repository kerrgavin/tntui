package editor

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/schema"
	"tntui/internal/tui"
)

// Effects are what an entry does to a character sheet (docs/effects.md).
// Each does one thing, so its rows are what it does, that thing's fields,
// and when it counts. A list left out (nil) is read from the entry's text;
// an empty one says there are none.

var (
	effectType  = reflect.TypeFor[effect.Effect]()
	effectsType = reflect.TypeFor[[]effect.Effect]()
)

// partDoes is the row.part of what an effect does: the name of its one
// field that's set.
const partDoes = "does"

// doesDesc describes that row, with a choice for each kind of effect.
var doesDesc = func() schema.Desc {
	d := schema.Desc{Name: partDoes, Label: "Does", Help: "What it does. Each effect does one thing; o adds another."}
	for _, f := range schema.Fields(effectType) {
		if f.Name != "part" && f.Name != "from" && f.Name != "when" {
			d.Enum = append(d.Enum, schema.Option{Value: f.Name, Label: f.Label})
		}
	}
	return d
}()

// doesOf is the kind an effect is; "" for a blank one.
func doesOf(e effect.Effect) string {
	if d := e.Does(); len(d) > 0 {
		return d[0]
	}
	return ""
}

// setDoes makes an effect of one kind, blank unless it was of that kind.
func setDoes(e *effect.Effect, kind string) {
	if doesOf(*e) == kind {
		return
	}
	*e = effect.Effect{Part: e.Part, From: e.From, When: e.When}
	switch kind {
	case effect.KindGrant:
		e.Grant = &effect.Grant{}
	case effect.KindChoose:
		e.Choose = &effect.Choose{What: effect.Skill}
	case effect.KindAttack:
		e.Attack = &effect.Attack{}
	case effect.KindBonus:
		e.Bonus = &effect.Bonus{Add: "1"}
	case effect.KindAbility:
		e.Ability = &effect.Ability{Add: 1}
	case effect.KindArmorClass:
		e.ArmorClass = "10 + dex"
	case effect.KindUse:
		e.Use = &effect.Use{Max: "1", Reset: effect.ResetLong}
	case effect.KindSpend:
		e.Spend = &effect.Spend{}
	case effect.KindDice:
		e.Dice = &effect.Dice{Roll: "1d6"}
	case effect.KindRegain:
		e.Regain = &effect.Regain{}
	case effect.KindAdvantage:
		e.Advantage = &effect.Advantage{}
	case effect.KindNote:
		e.Note = "see its card"
	}
}

// effectRows are the rows of one effect: all are those a walk of its
// struct gives, does is the row of what it does.
func effectRows(does row, e effect.Effect, all []row) []row {
	kind := doesOf(e)
	does.kind, does.part, does.desc = rowEnum, partDoes, doesDesc
	out := []row{does}
	var when []row
	for _, r := range all {
		field, sub, _ := strings.Cut(strings.TrimPrefix(r.path, does.path+"."), ".")
		switch {
		case field == "part" || field == "from" || field == "when":
			when = append(when, r)
		case field != kind || r.kind == rowGroup:
		case kind == effect.KindChoose && (sub == "add" || sub == "max") && e.Choose.What != effect.Score && e.Choose.What != effect.ScoreSave:
		default:
			r.depth = does.depth + 1
			out = append(out, r)
		}
	}
	return append(out, when...)
}

// effectSource is a target whose entries have effects: the body whose
// text those at path are read from, or nil.
type effectSource interface{ effectBody(path string) any }

func (t *entityTarget) effectBody(path string) any {
	if path == "effects" && extract.Field(t.b) != nil {
		return t.b
	}
	return nil
}

func (t *classTarget) effectBody(path string) any {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].effects" {
			return &body.ClassFeature{Name: f.Name, Level: f.Level, Entries: f.Entries}
		}
	}
	return nil
}

func (t *subclassTarget) effectBody(path string) any {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].effects" {
			return &body.ClassFeature{Name: f.Name, Level: f.Level, Entries: f.Entries}
		}
	}
	return nil
}

// readEffects are the effects the text gives, for the list at path.
func (ed *Editor) readEffects(path string) []effect.Effect {
	src, ok := ed.s.t.(effectSource)
	if !ok {
		return nil
	}
	b := src.effectBody(path)
	if b == nil {
		return nil
	}
	list, _ := extract.Of(b, nil, nil)
	return list
}

// effectNotes says beside each list left to the text what's read from it,
// and beside each effect of a list what it comes to.
func (ed *Editor) effectNotes() map[string]string {
	out := map[string]string{}
	for i := range ed.s.rows {
		r := &ed.s.rows[i]
		v := r.value(ed.s.t.body())
		if r.kind != rowItems || !v.IsValid() || v.Type() != effectsType {
			continue
		}
		if v.IsNil() {
			var does []string
			for _, e := range ed.readEffects(r.path) {
				does = append(does, summary(e))
			}
			if out[r.path] = "read from the text: nothing"; len(does) > 0 {
				out[r.path] = "read from the text: " + strings.Join(does, "; ")
			}
			continue
		}
		for j, e := range v.Interface().([]effect.Effect) {
			out[r.path+"["+strconv.Itoa(j)+"]"] = summary(e)
		}
	}
	return out
}

// summary is an effect in a few words.
func summary(e effect.Effect) string {
	var s string
	switch doesOf(e) {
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

// inEffects reports whether a row is a list of effects, or in one.
func (r *row) inEffects(body any) bool {
	if r.list == nil {
		return false
	}
	l, ok := r.list(reflect.ValueOf(body).Elem(), false)
	return ok && l.Type() == effectsType
}

// suggestEffects adds the effects read from the text to the list the row
// is in, to keep or change.
func (ed *Editor) suggestEffects() tea.Cmd {
	s := ed.s
	r := &s.rows[s.cur]
	if !r.inEffects(s.t.body()) {
		return nil
	}
	l, _ := r.list(reflect.ValueOf(s.t.body()).Elem(), true)
	have := l.Interface().([]effect.Effect)
	out := append([]effect.Effect{}, have...)
	for _, e := range ed.readEffects(r.listPath) {
		same := false
		for _, h := range have {
			same = same || reflect.DeepEqual(e, h)
		}
		if !same {
			out = append(out, e)
		}
	}
	l.Set(reflect.ValueOf(out))
	ed.refreshAt(r.listPath)
	if n := len(out) - len(have); n > 0 {
		return tui.Status(fmt.Sprintf("%d read from the text: check them, and change what's wrong", n))
	}
	return tui.Status("nothing more is read from the text")
}
