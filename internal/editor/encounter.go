package editor

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
)

// The encounter form (T89): creatures are picked from the loaded monsters,
// and the XP and difficulty are worked out as they change.

var encounterSpec = kindSpec{
	context: "encounters",
	label:   "encounter",
	hint: hint{
		order: []string{"name", "location", "rules", "level", "characters", "difficulty", "creatures",
			"setup", "tactics", "treasure"},
		hidden: plainHidden,
		refs:   map[string]refHint{"creatures.monster": {kind: model.KindMonster}},
	},
	blank: func(name, source string, _ model.Edition) any {
		return &body.Encounter{Name: name, Source: source, Level: 1, Characters: encounter.DefaultCharacters}
	},
	preview: func(ed *Editor, b any, edition model.Edition, w int) render.Doc {
		e := b.(*body.Encounter)
		doc, _ := ed.r.EncounterCard(e, ed.encounterMonsters().Info(e, edition), w)
		return doc
	},
	note: func(c editCtx, b any, path string) string { return encounterNote(c, b.(*body.Encounter), path) },
	choices: func(b any, edition model.Edition) map[string][]schema.Option {
		var ratings []schema.Option
		for _, l := range encounter.Labels(encounter.Rules(b.(*body.Encounter), edition)) {
			ratings = append(ratings, schema.Option{Value: l, Label: titleCase(l)})
		}
		return map[string][]schema.Option{
			"difficulty": ratings,
			"rules":      {{Value: "2014", Label: "2014 rules"}, {Value: "2024", Label: "2024 rules"}},
		}
	},
}

// encounterMonsters looks up monsters' XP, keeping what it read.
func (ed *Editor) encounterMonsters() *encounter.Monsters {
	if ed.monsters == nil {
		ed.monsters = encounter.NewMonsters(ed.cat)
	}
	return ed.monsters
}

// encounterNote is what's worked out, beside the fields it comes from.
func encounterNote(c editCtx, e *body.Encounter, path string) string {
	m := c.ed.encounterMonsters()
	switch path {
	case "rules":
		if e.Rules == "" {
			return "(" + c.edition.Label() + ", like the pack)"
		}
	case "level":
		if e.Level == 0 {
			return "(no difficulty without one)"
		}
	case "characters":
		if e.Characters == 0 {
			return "(" + strconv.Itoa(encounter.DefaultCharacters) + ")"
		}
	case "difficulty":
		calc := m.Info(e, c.edition).Difficulty
		switch {
		case calc == "":
			return "(needs a level and creatures worth XP)"
		case e.Difficulty == "":
			return titleCase(calc) + " (calculated)"
		}
		return "(yours; calculated " + titleCase(calc) + " · x goes back to it)"
	case "creatures":
		if len(e.Creatures) == 0 {
			return "(enter adds one)"
		}
	}
	i, field, ok := creaturePath(path)
	if !ok || i >= len(e.Creatures) {
		return ""
	}
	cr := e.Creatures[i]
	switch field {
	case "monster":
		if cr.Monster.Name == "" {
			return "(enter picks one)"
		}
		l := m.Creature(cr.Monster)
		if !l.Found {
			return "(" + l.Badge + ", not loaded)"
		}
		note := l.Badge
		if l.CR != "" {
			note += " · CR " + l.CR
		}
		if l.Rated {
			note += " · " + thousands(float64(l.XP)) + " XP"
		}
		return "(" + note + ")"
	case "count":
		n, dice, ok := encounter.Average(cr.Count)
		switch {
		case cr.Count == "":
			return "(1)"
		case ok && dice:
			return "(about " + strconv.Itoa(n) + ")"
		}
	}
	return ""
}

// creaturePath reads "creatures[2].count".
func creaturePath(path string) (i int, field string, ok bool) {
	rest, ok := strings.CutPrefix(path, "creatures[")
	if !ok {
		return 0, "", false
	}
	num, field, ok := strings.Cut(rest, "].")
	if !ok {
		return 0, "", false
	}
	i, err := strconv.Atoi(num)
	return i, field, err == nil
}

// encounterEdition is the edition an encounter's entry gets: the rules it
// follows, so the edition filter treats it as one of them.
func encounterEdition(b any, source model.Edition) model.Edition {
	if e, ok := b.(*body.Encounter); ok {
		return encounter.Rules(e, source)
	}
	return source
}

// locations are the places your encounters are at, to pick from.
func (ed *Editor) locations() []schema.Option {
	var out []schema.Option
	for i := range ed.cat.Entities {
		id := catalog.EntityID(i)
		if ed.cat.Entity(id).Row.Kind != model.KindEncounter {
			continue
		}
		var e body.Encounter
		if ed.cat.Body(id, &e) != nil || e.Location == "" {
			continue
		}
		if !slices.ContainsFunc(out, func(o schema.Option) bool { return o.Value == e.Location }) {
			out = append(out, schema.Option{Value: e.Location})
		}
	}
	slices.SortFunc(out, func(a, b schema.Option) int { return strings.Compare(a.Value, b.Value) })
	return out
}

// refType is a field naming one entry as a model.Ref (a creature's
// monster).
var refType = reflect.TypeFor[model.Ref]()

// pickAdded opens the picker for the entry a new list item names, if
// naming one is what it's for: a creature's monster.
func (ed *Editor) pickAdded(listPath string, item int) {
	for i := range ed.s.rows {
		r := &ed.s.rows[i]
		if r.listPath == listPath && r.item == item && r.kind == rowRefs && r.target(ed.s.t.body()).Type() == refType {
			ed.s.cur = i
			ed.pickRefs(i)
			return
		}
	}
}

// sameThing is whether two refs of kind k are printings of one entry.
func (ed *Editor) sameThing(k model.Kind, a, b model.Ref) bool {
	a.Kind, b.Kind = k, k
	x, okX := ed.cat.Resolve(a)
	y, okY := ed.cat.Resolve(b)
	return okX && okY && ed.cat.GroupOf(x) == ed.cat.GroupOf(y)
}

// nextPrinting changes a creature to its monster's next printing: 2014's
// Goblin Boss or 2024's.
func (ed *Editor) nextPrinting() {
	s := ed.s
	r := &s.rows[s.cur]
	v := r.value(s.t.body())
	if r.kind != rowRefs || !v.IsValid() || v.Type() != refType {
		return
	}
	ref := v.Interface().(model.Ref)
	ref.Kind = r.ref.kind
	id, ok := ed.cat.Resolve(ref)
	if !ok {
		return
	}
	vs := ed.cat.Versions(ed.cat.GroupOf(id))
	if len(vs) < 2 && slices.Contains(vs, id) {
		s.saveErr = ref.Name + " has no other printing in the books in use"
		return
	}
	if len(vs) == 0 {
		return
	}
	next := ed.cat.Entity(vs[(slices.Index(vs, id)+1)%len(vs)]).Row.Ref()
	v.Set(reflect.ValueOf(next))
	ed.refresh()
}
