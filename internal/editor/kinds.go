package editor

import (
	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
)

// kindSpec is what the editor needs to know about a kind beyond its field
// descriptions (T69): the form's layout, a blank entry, the card preview,
// and the context that shows the kind. Adding a kind adds a spec.
type kindSpec struct {
	context string // the context showing the kind: where save returns to
	label   string // "spell", "base item"
	word    string // the :new argument, one word: "baseitem"; "" means label
	hint    hint
	// blank returns a new entry's body, named name, in source, following
	// the rules of an edition.
	blank func(name, source string, edition model.Edition) any
	// preview renders the card for the body as edited.
	preview func(ed *Editor, b any, edition model.Edition, width int) render.Doc
	// note, if set, is dim text after a row's value (T71): "(+2)" after
	// an ability score.
	note func(c editCtx, b any, path string) string
	// follow, if set, updates values derived from others after a change
	// from before to after (T71).
	follow func(c editCtx, before, after any)
	// choices, if set, are fields' values to pick from that depend on the
	// body: an encounter's difficulties, which its rules name (T89).
	choices func(b any, edition model.Edition) map[string][]schema.Option
	// custom kinds have their own target, edited with other entries (a
	// subclass with its features, T77); blank and preview are unused.
	custom bool
}

// editCtx is what notes and derived values may look at besides the body:
// the catalog (an item's base item, T72) and the entry's edition.
type editCtx struct {
	ed      *Editor
	edition model.Edition
}

// cmdWord is the kind's :new argument.
func (s kindSpec) cmdWord() string {
	if s.word != "" {
		return s.word
	}
	return s.label
}

var kinds = map[model.Kind]kindSpec{
	model.KindSpell: {
		context: "spells",
		label:   "spell",
		hint: hint{
			order: []string{"name", "level", "school", "ritual", "time", "range", "components", "duration",
				"entries", "higherLevel", "classes", "damageInflict", "conditionInflict", "savingThrow",
				"spellAttack", "abilityCheck", "scalingDice", "subclasses", "aliases"},
			hidden: map[string]bool{"source": true, "page": true},
			refs:   map[string]refHint{"classes": {kind: model.KindClass}},
		},
		blank: func(name, source string, _ model.Edition) any {
			return &body.Spell{Name: name, Source: source, Level: 1, School: "V",
				Time:       []body.CastTime{{Number: 1, Unit: "action"}},
				Range:      body.SpellRange{Type: "point", Distance: "feet", Amount: 60},
				Components: body.Components{V: true, S: true},
				Duration:   []body.SpellPeriod{{Type: "instant"}},
				Entries:    entries.Nodes{entries.Text("What the spell does.")}}
		},
		preview: func(e *Editor, b any, ed model.Edition, w int) render.Doc {
			return e.r.SpellCard(b.(*body.Spell), ed, w)
		},
	},
	model.KindMonster:        monsterSpec,
	model.KindEncounter:      encounterSpec,
	model.KindEncounterTable: tableSpec,
	model.KindLootTable:      lootSpec,
}

// Editable reports whether the editor has a form for kind k.
func Editable(k model.Kind) bool {
	_, ok := kinds[k]
	return ok
}

// KindByName finds an editable kind by its label or name ("spell").
func KindByName(s string) (model.Kind, bool) {
	for k, spec := range kinds {
		if s == spec.cmdWord() || s == spec.label || s == k.String() {
			return k, true
		}
	}
	return 0, false
}

// kindLabels lists the editable kinds' :new words, for messages and
// completion.
func kindLabels() []string {
	var out []string
	for _, k := range schema.Kinds() {
		if spec, ok := kinds[k]; ok {
			out = append(out, spec.cmdWord())
		}
	}
	return out
}
