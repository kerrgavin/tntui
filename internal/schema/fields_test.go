package schema

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// bodyStructs returns every struct type reachable from the body types and
// lore, except the entries nodes (which have their own JSON encoding).
func bodyStructs() []reflect.Type {
	seen := map[reflect.Type]bool{}
	var out []reflect.Type
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || t == nodesType || t.Implements(textType) || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
		for i := range t.NumField() {
			walk(t.Field(i).Type)
		}
	}
	for _, k := range Kinds() {
		walk(bodyTypes[k])
	}
	walk(reflect.TypeFor[body.Lore]())
	return out
}

// ownFields are a struct's JSON field names, in order, without embedded
// structs' (they have their own descriptions).
func ownFields(t reflect.Type) []string {
	var out []string
	for i := range t.NumField() {
		sf := t.Field(i)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if !sf.IsExported() || name == "-" || (sf.Anonymous && name == "") {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		out = append(out, name)
	}
	return out
}

// T62: every field of every body struct is described, in declaration
// order, and nothing described is gone.
func TestDescsMatchBodies(t *testing.T) {
	structs := bodyStructs()
	for _, st := range structs {
		var got []string
		for _, d := range Fields(st) {
			got = append(got, d.Name)
			if d.Label == "" || d.Help == "" {
				t.Errorf("%v.%s: no label or help", st, d.Name)
			}
		}
		if want := ownFields(st); !slices.Equal(got, want) {
			t.Errorf("%v: described %v\n  fields %v", st, got, want)
		}
	}
	for st := range descs {
		if !slices.Contains(structs, st) {
			t.Errorf("%v is described but no body uses it", st)
		}
	}
	if len(structs) < 45 {
		t.Errorf("only %d body structs", len(structs))
	}
}

func TestValidate(t *testing.T) {
	good := body.Spell{Name: "Zap", Source: "HB", Level: 1, School: "V",
		Time:     []body.CastTime{{Number: 1, Unit: "action"}},
		Range:    body.SpellRange{Type: "point", Distance: "feet", Amount: 60},
		Duration: []body.SpellPeriod{{Type: "instant"}},
		Entries:  entries.Nodes{entries.Text("Deal {@damage 2d6} lightning damage to a {@creature goblin}.")}}
	if ps := Validate(model.KindSpell, &good, Options{}); len(ps) != 0 {
		t.Errorf("a good spell: %v", ps)
	}
	bad := good
	bad.Name = ""
	bad.School = "X"
	bad.Level = 12
	bad.Time = []body.CastTime{{Number: 1, Unit: "fortnight"}}
	bad.Entries = entries.Nodes{entries.Text("{@frobnicate x} and {@damage 2d6"),
		entries.Entries{Name: "{@b Ok}", Children: entries.Nodes{entries.Text("{@spell fireball} {@spell nope|HB}")}}}
	bad.ScalingDice = []body.ScalingDice{{Label: "damage", Steps: []body.DiceAtLevel{{Level: 5, Dice: "two dice"}}}}
	resolve := func(r model.Ref) bool { return r.Name != "nope" }
	var got []string
	for _, p := range Validate(model.KindSpell, &bad, Options{Resolve: resolve}) {
		got = append(got, p.String())
	}
	want := []string{
		`name: required`,
		`level: 12 is out of range (0–9)`,
		`school: "X" isn't one of A, C, D, E, I, N, T, V`,
		`time[0].unit: "fortnight" isn't one of action, bonus, reaction, minute, hour, round`,
		`entries[0]: unknown tag {@frobnicate}`,
		`entries[0]: unclosed tag in " and {@damage 2d6"`,
		`entries[1].children[0]: {@spell nope|HB} doesn't lead to a loaded entry`,
		`scalingDice[0].steps[0].dice: "two dice" isn't a dice expression like 2d6 + 3`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	if ps := Validate(model.KindMonster, &good, Options{}); len(ps) != 1 {
		t.Errorf("a spell as a monster: %v", ps)
	}
}

// Monster details: nested structs, arrays, pointers, CRs and dice.
func TestValidateMonster(t *testing.T) {
	m := body.Monster{Name: "Blob", Source: "HB", Size: []string{"M", "Q"},
		HP: body.HitPoints{Average: 7, Formula: "2d6 + 2"}, CR: &body.ChallengeRating{CR: "1/3"},
		Speed: []body.Speed{{Mode: ""}}}
	m.Abilities[1].Score = 40
	var got []string
	for _, p := range Validate(model.KindMonster, m, Options{}) {
		got = append(got, p.String())
	}
	want := []string{
		`size[1]: "Q" isn't one of T, S, M, L, H, G`,
		`speed[0].mode: required`,
		`abilities[1].score: 40 is out of range (0–30)`,
		`cr.cr: "1/3" isn't a challenge rating (0, 1/8, 1/4, 1/2, 1–30)`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}
