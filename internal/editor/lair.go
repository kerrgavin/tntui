package editor

import (
	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Legendary groups (T83) hold a monster's lair actions, regional effects
// and mythic encounter; monsters link to one, and several can share it
// (every adult and ancient red dragon). They have no screen of their
// own: they're made with :new lair, or from a monster form's "Lair and
// region" row, and shown on the monsters' cards.

var lairSpec = kindSpec{context: "monsters", label: "lair",
	hint: hint{order: []string{"name", "lair", "regional", "mythic"}, hidden: plainHidden},
	blank: func(name, source string, _ model.Edition) any {
		return &body.LegendaryGroup{Name: name, Source: source,
			LairActions: entries.Nodes{
				entries.Text("When fighting inside its lair, the creature can take a lair action on initiative count 20 (losing initiative ties) to cause one of the following effects:"),
				entries.List{Items: entries.Nodes{entries.Text("What the lair does.")}},
			},
			RegionalEffects: entries.Nodes{
				entries.Text("The region containing the creature's lair is warped by its presence, creating the following effects:"),
				entries.List{Items: entries.Nodes{entries.Text("How the region changes.")}},
			}}
	},
	preview: func(ed *Editor, b any, edition model.Edition, w int) render.Doc {
		return ed.r.LegendaryGroupCard(b.(*body.LegendaryGroup), edition, w)
	},
}

// editLinked opens the entry that reference row i names in a form of its
// own: a monster's lair. Your own lair is edited in place; a book's, or
// none, gives a new one in the monster's pack, linked to it once saved.
// Saving or leaving the lair's form comes back to the monster's.
func (ed *Editor) editLinked(i int) tea.Cmd {
	s := ed.s
	r := s.rows[i]
	pt, ok := s.t.(*entityTarget)
	if !ok || r.kind != rowRefs || r.ref.kind != model.KindLegendaryGroup {
		return nil
	}
	var p *catalog.Pack
	for _, cp := range ed.cat.Packs {
		if cp.Path == pt.path {
			p = cp
		}
	}
	if p == nil {
		s.saveErr = "save this first: its pack isn't loaded yet"
		return nil
	}
	var t *entityTarget
	var err error
	cur, _ := r.value(pt.b).Interface().(*model.Ref)
	if cur != nil {
		ref := *cur
		ref.Kind = model.KindLegendaryGroup
		id, found := ed.cat.Resolve(ref)
		switch {
		case !found:
			s.saveErr = ref.Name + " (" + ref.Source + ") isn't loaded"
			return nil
		case ed.editable(id):
			t, err = ed.editTarget(id)
		default:
			t, err = ed.copyNamed(id, p)
		}
	} else {
		name := "Lair"
		if m, ok := pt.b.(*body.Monster); ok && m.Name != "" {
			name = m.Name
		}
		src := p.Manifest.Sources[0]
		t = &entityTarget{kind: model.KindLegendaryGroup, spec: lairSpec, path: p.Path, packID: p.Manifest.ID,
			source: src.ID, edition: pt.edition, b: lairSpec.blank(name, src.ID, pt.edition)}
		if _, taken := ed.cat.Resolve(model.Ref{Kind: model.KindLegendaryGroup, Name: name, Source: src.ID}); taken {
			t.b.(*body.LegendaryGroup).Name = name + " (new)"
		}
	}
	if err != nil {
		s.saveErr = err.Error()
		return nil
	}
	t.linked = true
	path := r.path
	cmd := ed.start(t, s.from, s.fromRef)
	ed.s.parent = s
	ed.s.link = func(saved model.Ref) {
		saved.Kind = model.KindLegendaryGroup
		pt.b.(*body.Monster).LegendaryGroup = &saved
		ed.s = s
		ed.refreshAt(path)
	}
	return tea.Batch(cmd, tui.Status("ctrl+s saves the lair and goes back to the monster; esc goes back"))
}
