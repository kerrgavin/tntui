package editor

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/character"
	"tntui/internal/effect/tolua"
	"tntui/internal/model"
	"tntui/internal/schema"
	"tntui/internal/script"
	"tntui/internal/tui"
)

// Trying a script on one of the player's characters: what it changes on
// the sheet.

// scriptOwner is a target that can say whose script the one at path is.
type scriptOwner interface {
	trial(path string) (character.Trial, bool)
}

func (t *entityTarget) trial(path string) (character.Trial, bool) {
	group := map[model.Kind]string{model.KindFeat: "Feat", model.KindOptionalFeature: "Option", model.KindSpecies: "Species",
		model.KindBackground: "Background", model.KindItem: "Item"}[t.kind]
	return character.Trial{Group: group, Name: t.name(), Sources: sourcesOf(t.source, t.sameAs)}, group != "" && t.scriptBody(path) != nil
}

func (t *classTarget) trial(path string) (character.Trial, bool) {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].script" {
			return character.Trial{Group: strings.TrimSpace(t.f.Name), Name: f.Name, Level: f.Level, Sources: sourcesOf(t.source, t.sameAs)}, true
		}
	}
	return character.Trial{}, false
}

func (t *subclassTarget) trial(path string) (character.Trial, bool) {
	for i, f := range t.f.Features {
		if path == "features["+strconv.Itoa(i)+"].script" {
			return character.Trial{Group: character.RefName(t.f.Class), Name: f.Name, Level: f.Level, Sources: sourcesOf(t.source, t.sameAs)}, true
		}
	}
	return character.Trial{}, false
}

func sourcesOf(own string, others []model.Ref) []string {
	out := []string{own}
	for _, r := range others {
		out = append(out, r.Source)
	}
	return out
}

// tryScript asks which character to try the row's script on, starting at
// the last one.
func (ed *Editor) tryScript() tea.Cmd {
	s := ed.s
	r := &s.rows[s.cur]
	owner, ok := s.t.(scriptOwner)
	if r.kind != rowScript || !ok {
		return nil
	}
	t, ok := owner.trial(r.path)
	if !ok {
		return nil
	}
	if v := r.value(s.t.body()); v.IsValid() {
		t.Script = v.String()
	}
	if t.Script == "" {
		if t.Script = tolua.Script(ed.readFromText(r.path)); t.Script == "" {
			return tui.Status("there's no script to try, and nothing is read from the text")
		}
	}
	if err := script.Check(t.Script); err != nil {
		return tui.Status("the script can't be tried until it loads: " + err.Error())
	}
	var chars []*character.Character
	if ed.Characters != nil {
		chars = ed.Characters()
	}
	var opts []schema.Option
	at := 0
	for i, c := range chars {
		opts = append(opts, schema.Option{Value: strconv.Itoa(i), Label: c.Name + " · " + c.Describe()})
		if c.Name == ed.lastTried {
			at = i
		}
	}
	if len(opts) == 0 {
		return tui.Status("there's no character to try it on: :new character makes one")
	}
	on := func(c *character.Character) {
		ed.lastTried = c.Name
		tried, err := c.TryOn(ed.cat, t)
		if err != nil {
			s.onChar = textBox([]string{problem.Render(err.Error())})
			return
		}
		s.onChar = textBox(triedLines(c.Name, t.Name, tried))
	}
	if len(chars) == 1 {
		on(chars[0])
		return nil
	}
	p := newPicker("Try it on", opts, false, false)
	p.cur = at
	p.onChoose = func(values []string) tea.Cmd {
		i, _ := strconv.Atoi(values[0])
		on(chars[i])
		return nil
	}
	s.pick = p
	return nil
}

// textBox is a box with lines that wrap where they must.
func textBox(lines []string) *scrollBox {
	return &scrollBox{lines: func(w int) []string { return wrapHanging(lines, w) }}
}

func triedLines(name, entry string, t *character.Tried) []string {
	title := entry + " on " + name
	if !t.Had {
		title = name + ", as if they had " + entry
	}
	out := []string{boxTitle.Render(title)}
	for _, p := range t.Picked {
		out = append(out, dim.Render("picked to try it · "+p))
	}
	if t.Problem != "" {
		return append(out, problem.Render("⚠ "+t.Problem))
	}
	out = append(out, "")
	if len(t.Changes) == 0 {
		out = append(out, "Nothing on the sheet changes.")
	}
	out = append(out, t.Changes...)
	if len(t.Switches) > 0 {
		out = append(out, "", boxTitle.Render("With "+strings.Join(t.Switches, " and ")+" on"))
		if len(t.On) == 0 {
			out = append(out, "Nothing more changes.")
		}
		out = append(out, t.On...)
	}
	return out
}
