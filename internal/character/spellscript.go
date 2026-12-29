package character

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/dice"
	"tntui/internal/model"
	"tntui/internal/script"
)

// spellAdd is what a script adds to a spell's rolls.
type spellAdd struct {
	source
	damage, healing int
	dice            dice.Dice // to the damage
	types           []string  // the damage it's for; any if there are none
	kind            string    // of the dice: "" for the damage's own
	once            bool      // for one roll of each casting
	highest         bool      // healing dice count as their highest
}

// spellScripts asks the scripts about a spell that's cast.
func (s *Sheet) spellScripts(sp *body.Spell, slot int, rolls []Roll) []spellAdd {
	if len(s.scripts) == 0 {
		return nil
	}
	e := s.engine
	if e == nil { // after Compute
		e = engines.Get().(*engine)
		defer engines.Put(e)
		e.vm.StartTurn()
	}
	var out []spellAdd
	seen := map[string]bool{}
	for _, sc := range s.scripts {
		// An option taken again has a pick of its own.
		if sc.failed || !slices.Contains(sc.hooks, hookSpell) || sc.again && (sc.group != "Option" || len(sc.picked) == 0) {
			continue
		}
		code, err := e.load(sc.name, sc.source.script)
		if err != nil {
			s.scriptFailed(sc, err)
			continue
		}
		var adds []spellAdd
		h := &hooking{s: s, sc: sc, hook: hookSpell}
		o := s.spellObject(sp, slot, rolls, func(a spellAdd) {
			name := a.name
			if a.source = sc.source; name != "" {
				a.name = name
			}
			adds = append(adds, a)
		})
		if _, err := code.Call(hookSpell, []any{h.object(sc.source), o}); err != nil {
			s.scriptFailed(sc, err)
			continue
		}
		// What two features have in common counts once.
		adds = slices.DeleteFunc(adds, func(a spellAdd) bool { return seen[a.id()] })
		for _, a := range adds {
			seen[a.id()] = true
		}
		out = append(out, adds...)
	}
	return out
}

// spellObject is s, the spell, for scripts.
func (s *Sheet) spellObject(sp *body.Spell, slot int, rolls []Roll, add func(spellAdd)) *script.Object {
	return &script.Object{Name: "s",
		Get: func(field string) (any, error) {
			switch field {
			case "name":
				return sp.Name, nil
			case "level": // it's cast at
				return max(slot, sp.Level), nil
			case "spell_level":
				return sp.Level, nil
			case "school":
				return strings.ToLower(model.SpellSchoolName(sp.School)), nil
			case "slot": // whether it took one
				return slot > 0, nil
			case "heals":
				return slices.ContainsFunc(rolls, func(x Roll) bool { return x.Type == healing }), nil
			}
			return nil, script.ErrNoField
		},
		Methods: map[string]script.Func{
			// s:on_list("Cleric"): whether the class has it.
			"on_list": func(args []any) (any, error) {
				name, err := textArg(args, 0, "a class")
				return slices.ContainsFunc(sp.Classes, func(c body.SpellClass) bool { return strings.EqualFold(c.Name, name) }), err
			},
			// s:given_by("War Domain"): whether that subclass, feat, species
			// or option gives the character the spell.
			"given_by": func(args []any) (any, error) {
				from, err := textArg(args, 0, "what gives it")
				return slices.ContainsFunc(s.Grants, func(g Grant) bool {
					return strings.EqualFold(g.From, from) && strings.EqualFold(g.Ref.Name, sp.Name)
				}), err
			},
			// s:deals("fire") or s:deals({"fire", "cold"}).
			"deals": func(args []any) (any, error) {
				types, err := textsArg(args, 0, "the types of damage")
				return slices.ContainsFunc(types, func(t string) bool { return containsFold(sp.DamageInflict, t) }) ||
					slices.ContainsFunc(rolls, func(x Roll) bool {
						return slices.ContainsFunc(typesOf(x), func(k string) bool { return ofTypes(k, types) })
					}), err
			},
			"add": func(args []any) (any, error) {
				f, err := readFields(args)
				if err != nil {
					return nil, err
				}
				a := spellAdd{damage: f.number("damage"), healing: f.number("healing"), types: f.texts("types"),
					kind: strings.ToLower(f.text("type")), once: f.yes("once"), highest: f.yes("highest")}
				a.name = f.text("name")
				roll := f.roll("dice")
				if err := f.done(); err != nil {
					return nil, err
				}
				if roll != "" {
					if a.dice, err = dice.Parse(string(roll)); err != nil {
						return nil, fmt.Errorf("dice: %w", err)
					}
				} else if a.kind != "" {
					return nil, errors.New("type is of the dice, and there are none: types says which damage it's for")
				}
				add(a)
				return nil, nil
			},
		}}
}

const healing = "healing"

// typesOf are the types of a roll's parts, its own first.
func typesOf(x Roll) []string {
	out := []string{x.Type}
	for _, p := range x.More {
		out = append(out, p.Type)
	}
	return out
}

// ofTypes reports whether damage "necrotic or radiant" can be one of types.
func ofTypes(kind string, types []string) bool {
	return slices.ContainsFunc(strings.Fields(kind), func(w string) bool { return containsFold(types, w) })
}

// apply adds it to the rolls it's for.
func (a spellAdd) apply(sp *body.Spell, rolls []Roll) {
	for i := range rolls {
		x := &rolls[i]
		switch {
		case x.Type == healing:
			var what []string
			if a.highest && x.Dice.Rolls() {
				x.Dice = x.Dice.Highest()
				what = append(what, "highest dice")
			}
			if a.healing != 0 {
				x.Dice = x.Dice.Plus(a.healing).Simple()
				what = append(what, fmt.Sprintf("%+d", a.healing))
			}
			if len(what) > 0 {
				x.adds(strings.Join(what, " "), a)
			}
		case strings.HasSuffix(x.Name, " damage"):
			part := slices.IndexFunc(typesOf(*x), func(kind string) bool {
				return len(a.types) == 0 || ofTypes(kind, a.types) ||
					kind == "" && slices.ContainsFunc(a.types, func(t string) bool { return containsFold(sp.DamageInflict, t) }) // the caster chooses
			})
			if part < 0 || a.damage == 0 && len(a.dice.Terms) == 0 {
				continue
			}
			x.More = slices.Clone(x.More)
			to := &x.Dice
			if part > 0 {
				to = &x.More[part-1].Dice
			}
			var what []string
			if a.damage != 0 {
				*to = to.Plus(a.damage).Simple()
				what = append(what, fmt.Sprintf("%+d", a.damage))
			}
			if len(a.dice.Terms) > 0 {
				if same := slices.Index(typesOf(*x), a.kind); a.kind == "" {
					*to = to.With(a.dice)
				} else if same == 0 {
					x.Dice = x.Dice.With(a.dice)
				} else if same > 0 {
					x.More[same-1].Dice = x.More[same-1].Dice.With(a.dice)
				} else {
					x.More = append(x.More, Part{a.dice, a.kind})
				}
				what = append(what, "+"+a.dice.String())
			}
			x.adds(strings.Join(what, " "), a)
		}
	}
}

// adds notes what was added.
func (x *Roll) adds(what string, a spellAdd) {
	note := what + " " + a.name
	if a.once {
		x.Once = true
		note += ", once a casting"
	}
	if x.Note != "" {
		note = x.Note + "; " + note
	}
	x.Note = note
}

// trySpells calls the scripts for a few spells, to see that they work.
func (s *Sheet) trySpells() {
	for _, sp := range []*body.Spell{
		{Name: "Fire Bolt", School: "V", DamageInflict: []string{"fire"}},
		{Name: "Eldritch Blast", School: "V", DamageInflict: []string{"force"}},
		{Name: "Cure Wounds", School: "A", Level: 1},
		{Name: "Fireball", School: "V", Level: 3, DamageInflict: []string{"fire"}},
	} {
		for _, c := range []string{"Cleric", "Druid", "Sorcerer", "Warlock", "Wizard"} {
			sp.Classes = append(sp.Classes, body.SpellClass{Name: c})
		}
		kind := Roll{Name: sp.Name, Dice: plainD20(0), Type: healing}
		if len(sp.DamageInflict) > 0 {
			kind.Name, kind.Type = sp.Name+" damage", sp.DamageInflict[0]
		}
		rolls := []Roll{kind}
		for _, a := range s.spellScripts(sp, sp.Level, rolls) {
			a.apply(sp, rolls)
		}
	}
}
