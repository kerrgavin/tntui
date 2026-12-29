package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// testEditor returns an editor over a folder with one unlocked homebrew
// pack, "Brew", holding three spells: Light, Mage Hand and Fireball.
func testEditor(t *testing.T) (*Editor, string) {
	t.Helper()
	dir := t.TempDir()
	m := pack.Manifest{ID: "Brew", Name: "Bob's Book", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Bob's Book", Abbrev: "BB", Kind: model.SourceRulebook, Edition: model.EditionOne}}}
	p, err := store.Create(filepath.Join(dir, "Brew.pack"), m)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Light", "Mage Hand", "Fireball"} { // for links
		sp := &body.Spell{Name: name, Source: "Brew", School: "V", Time: []body.CastTime{{Number: 1, Unit: "action"}},
			Range: body.SpellRange{Type: "point", Distance: "self"}, Duration: []body.SpellPeriod{{Type: "instant"}},
			Entries: entries.Nodes{entries.Text("It works.")}}
		row := pack.IndexRow{Kind: model.KindSpell, Name: name, Source: "Brew", Edition: model.EditionOne}
		if err := p.Put(store.Entity{Row: row, Body: sp}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	return New(cat, render.NewRenderer()), dir
}

func press(ed *Editor, keys ...string) tea.Cmd {
	var last tea.Cmd
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "ctrl+s":
			msg = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
		case "ctrl+g":
			msg = tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
		case "ctrl+u":
			msg = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "home":
			msg = tea.KeyPressMsg{Code: tea.KeyHome}
		default:
			for _, r := range k {
				_, last = ed.Update(tea.KeyPressMsg{Code: r, Text: string(r)}, "form")
			}
			continue
		}
		_, last = ed.Update(msg, "form")
	}
	return last
}

// to moves to the row at path.
func to(t *testing.T, ed *Editor, path string) *row {
	t.Helper()
	for i := range ed.s.rows {
		if ed.s.rows[i].path == path {
			ed.s.cur = i
			return &ed.s.rows[i]
		}
	}
	t.Fatalf("no row %s", path)
	return nil
}

// fakeEditor stands in for $EDITOR: it replaces the file's text with
// what edit returns, and records what it was given.
func fakeEditor(t *testing.T, edit func(string) string) *string {
	t.Helper()
	var seen string
	old := runEditor
	runEditor = func(path string, done func(error) tea.Msg) tea.Cmd {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		seen = string(data)
		if err := os.WriteFile(path, []byte(edit(seen)), 0o644); err != nil {
			t.Fatal(err)
		}
		return func() tea.Msg { return done(nil) }
	}
	t.Cleanup(func() { runEditor = old })
	return &seen
}

// run delivers a command's message to the editor.
func run(ed *Editor, cmd tea.Cmd) {
	if cmd != nil {
		if msg := cmd(); msg != nil {
			ed.Update(msg, "form")
		}
	}
}

func TestEntriesInEditor(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	r := to(t, ed, "entries")
	next := "The target glows.\n\n* bright\n* warm\n"
	seen := fakeEditor(t, func(string) string { return next })
	run(ed, press(ed, "E"))
	if *seen != "What the spell does.\n" {
		t.Errorf("$EDITOR got %q", *seen)
	}
	sp := ed.s.t.body().(*body.Spell)
	if got := entries.Print(sp.Entries); got != next {
		t.Errorf("entries now %q", got)
	}
	r = to(t, ed, "entries")
	if d := r.display(sp); d != "The target glows.  (+3 lines)" {
		t.Errorf("display %q", d)
	}

	// Text that doesn't parse is kept for the next try, shown on the row,
	// and stops the save.
	bad := "    indented\n"
	next = bad
	run(ed, press(ed, "E"))
	r = to(t, ed, "entries")
	if r.pending != bad || len(r.errs) == 0 || !strings.Contains(r.errs[0], "line 1") {
		t.Fatalf("pending %q errs %v", r.pending, r.errs)
	}
	if got := entries.Print(sp.Entries); !strings.HasPrefix(got, "The target glows.") {
		t.Errorf("body changed by bad text: %q", got)
	}
	view := ansi.Strip(ed.View("form", 80, 60, true))
	if !strings.Contains(view, "⚠ line 1") || !strings.Contains(view, "⚠ problems in: Text") {
		t.Errorf("problem not shown:\n%s", view)
	}
	press(ed, "ctrl+s")
	if !strings.Contains(ed.s.saveErr, "fix the problems first") {
		t.Errorf("saved with unparsed text: %q", ed.s.saveErr)
	}
	next = "Fixed.\n"
	run(ed, press(ed, "E"))
	r = to(t, ed, "entries")
	if *seen != bad {
		t.Errorf("second edit started from %q, not the kept text", *seen)
	}
	if r.pending != "" || len(r.errs) > 0 || entries.Print(sp.Entries) != "Fixed.\n" {
		t.Errorf("after fixing: pending %q errs %v entries %q", r.pending, r.errs, entries.Print(sp.Entries))
	}
}

// A list of objects also edits as JSON in $EDITOR (E); each item's fields
// are rows of their own.
func TestGroupAsJSON(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	to(t, ed, "time")
	fakeEditor(t, func(string) string {
		return `[{"number": 1, "unit": "bonus"}, {"number": 1, "unit": "reaction", "condition": "when hit"}]`
	})
	run(ed, press(ed, "E"))
	sp := ed.s.t.body().(*body.Spell)
	if len(sp.Time) != 2 || sp.Time[1].Unit != "reaction" {
		t.Fatalf("time %+v", sp.Time)
	}
	r := to(t, ed, "time[1].unit")
	if r.display(sp) != "reaction" {
		t.Errorf("second item's unit shows %q", r.display(sp))
	}
	to(t, ed, "time[1]") // its numbered row
	fakeEditor(t, func(string) string { return `[{"number": "one"}]` })
	to(t, ed, "time")
	run(ed, press(ed, "E"))
	if g := &ed.s.rows[ed.s.cur]; len(g.errs) == 0 || !strings.HasPrefix(g.errs[0], "JSON:") {
		t.Errorf("bad JSON accepted: %v", g.errs)
	}
}

// Problems go to the row with the longest path that holds them.
func TestProblemPlacement(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	ed.s.problems = []schema.Problem{
		{Path: "time[0].unit", Msg: "unknown unit"},
		{Path: "time[1].unit", Msg: "unknown unit"},
		{Path: "school", Msg: "required"},
		{Path: "nowhere", Msg: "odd"},
	}
	unit := ed.ownerOf("time[0].unit")
	if ed.s.rows[unit].path != "time[0].unit" {
		t.Errorf("time[0].unit went to %s", ed.s.rows[unit].path)
	}
	// With one casting time there are no rows for a second.
	if got := ed.s.rows[ed.ownerOf("time[1].unit")].path; got != "time" {
		t.Errorf("time[1].unit went to %s", got)
	}
	time := 0
	for i, r := range ed.s.rows {
		if r.path == "time" {
			time = i
		}
	}
	if ps := ed.rowProblems(time); len(ps) != 1 || ps[0] != "[1].unit: unknown unit" {
		t.Errorf("time row problems %q", ps)
	}
	if g := ed.generalProblems(); len(g) != 1 || !strings.Contains(g[0], "odd") {
		t.Errorf("general %q", g)
	}
}

// The new pack form checks its id and date, and creates an unlocked
// homebrew pack.
func TestNewPackForm(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("pack", "monsters")
	pt := ed.s.t.(*packTarget)
	pt.f.Name, pt.f.ID, pt.f.Published = "Tome", "Brew", "soon"
	ed.refresh()
	got := map[string]bool{}
	for _, p := range ed.s.problems {
		got[p.Path] = true
	}
	if !got["id"] || !got["published"] {
		t.Errorf("problems %v", ed.s.problems)
	}
	pt.f.ID, pt.f.Published, pt.f.Edition = "Tome", "2025-01-02", "2014"
	ed.refresh()
	if len(ed.s.problems) > 0 {
		t.Fatalf("problems %v", ed.s.problems)
	}
	cmd := press(ed, "ctrl+s")
	if cmd == nil || ed.s != nil {
		t.Fatal("not saved")
	}
	if _, ok := cmd().(tui.ReloadMsg); !ok {
		t.Error("no reload after creating a pack")
	}
	p, err := store.Open(filepath.Join(dir, "Tome.pack"))
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest
	if !m.Homebrew() || m.IsLocked() || m.Sources[0].Edition != model.EditionClassic || m.Sources[0].Abbrev != "Tome" {
		t.Errorf("manifest %+v", m)
	}
	if ed.lastPack != "Tome" {
		t.Errorf("lastPack %q", ed.lastPack)
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	}
	panic(k)
}

// T70 acceptance: card text is edited in a text area in the form; the
// preview follows the typing, and a parse problem marks its line and
// stops the save.
func TestTextArea(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	sp := ed.s.t.body().(*body.Spell)
	to(t, ed, "entries")
	press(ed, "enter")
	if ed.s.area == nil {
		t.Fatal("no text area")
	}
	press(ed, " It glows.")
	if got := entries.Print(sp.Entries); got != "What the spell does. It glows.\n" {
		t.Errorf("entries %q", got)
	}
	preview := ansi.Strip(ed.View("preview", 60, 30, false)) // the live card
	if !strings.Contains(preview, "What the spell does. It glows.") {
		t.Errorf("preview:\n%s", preview)
	}
	ed.Update(keyMsg("enter"), "form")
	ed.Update(keyMsg("enter"), "form")
	press(ed, "**Bright.** Light!")
	if len(sp.Entries) != 2 {
		t.Fatalf("entries %q", entries.Print(sp.Entries))
	}
	// Indenting the next paragraph by one space is a problem on line 4.
	ed.Update(keyMsg("enter"), "form")
	ed.Update(keyMsg("enter"), "form")
	press(ed, "   odd")
	r := to(t, ed, "entries")
	if !r.errLines[5] && !r.errLines[4] {
		t.Fatalf("problem lines %v, errs %v, text %q", r.errLines, r.errs, ed.s.area.Value())
	}
	if len(sp.Entries) != 2 {
		t.Errorf("unparsed text reached the body: %q", entries.Print(sp.Entries))
	}
	view := ansi.Strip(ed.View("form", 70, 50, true))
	if !strings.Contains(view, "⚠    odd") || !strings.Contains(view, "⚠ line 5: unexpected indentation") {
		t.Errorf("line not marked:\n%s", view)
	}
	press(ed, "ctrl+s")
	if ed.s == nil || !strings.Contains(ed.s.saveErr, "fix the problems first") {
		t.Fatal("saved with a parse problem")
	}
	// Fixing it: back in the area, delete the indentation.
	press(ed, "enter")
	ed.Update(keyMsg("end"), "form")
	for range 6 {
		ed.Update(keyMsg("backspace"), "form")
	}
	press(ed, "Odd.")
	if r := to(t, ed, "entries"); len(r.errs) > 0 || len(sp.Entries) != 3 {
		t.Errorf("errs %v entries %q", r.errs, entries.Print(sp.Entries))
	}
	press(ed, "esc")
	if ed.s.area != nil {
		t.Error("esc left the area open")
	}
}

// T70 acceptance: list items are added, removed and reordered, and the
// result saves.
func TestListItems(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("spell", "spells")
	sp := ed.s.t.body().(*body.Spell)
	to(t, ed, "time[0].unit")
	press(ed, "o") // after the first casting time
	if len(sp.Time) != 2 || ed.s.rows[ed.s.cur].path != "time[1]" {
		t.Fatalf("time %+v, at %s", sp.Time, ed.s.rows[ed.s.cur].path)
	}
	to(t, ed, "time[1].number")
	press(ed, "enter", "ctrl+u", "1", "enter")
	to(t, ed, "time[1].unit")
	press(ed, "enter", "r", "enter") // a short picker: a letter jumps (T80)
	if sp.Time[1].Unit != "reaction" {
		t.Fatalf("time %+v", sp.Time)
	}
	// K moves it first, keeping the cursor on its unit.
	press(ed, "K")
	if sp.Time[0].Unit != "reaction" || ed.s.rows[ed.s.cur].path != "time[0].unit" {
		t.Errorf("after K: %+v at %s", sp.Time, ed.s.rows[ed.s.cur].path)
	}
	// A third, then dd removes it.
	to(t, ed, "time")
	press(ed, "o")
	if len(sp.Time) != 3 {
		t.Fatalf("o on the list: %+v", sp.Time)
	}
	press(ed, "d", "d")
	if len(sp.Time) != 2 || sp.Time[1].Unit != "action" {
		t.Fatalf("after dd: %+v", sp.Time)
	}
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	p, err := store.Open(filepath.Join(dir, "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(model.Ref{Kind: model.KindSpell, Name: "New Spell", Source: "Brew"})
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	got := e.Body.(*body.Spell).Time
	if len(got) != 2 || got[0].Unit != "reaction" || got[1].Unit != "action" {
		t.Errorf("saved time %+v", got)
	}
}

// The markup help lists the tags and closes on any key.
func TestMarkupHelp(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	to(t, ed, "entries")
	press(ed, "?")
	box := ansi.Strip(ed.Overlay(100, 40))
	for _, want := range []string{"**Name.**", "{@spell fireball}", "Links: ", "creature"} {
		if !strings.Contains(box, want) {
			t.Errorf("help lacks %q:\n%s", want, box)
		}
	}
	press(ed, "j")
	if ed.Overlay(100, 40) != "" || ed.s.rows[ed.s.cur].path != "entries" {
		t.Error("help didn't close, or the key moved on")
	}
}

// Help that doesn't fit wraps and scrolls, down to its last line.
func TestHelpScrolls(t *testing.T) {
	ed, _ := testEditor(t)
	for _, on := range []struct{ kind, row, last string }{
		{"spell", "entries", "Links: "},
		{"feat", "script", "goes wrong when it's tried"},
	} {
		ed.Command(on.kind, on.kind+"s")
		to(t, ed, on.row)
		for _, size := range [][2]int{{80, 24}, {40, 15}, {150, 60}} {
			w, h := size[0], size[1]
			press(ed, "?")
			first := ed.Overlay(w, h)
			seen := ansi.Strip(first)
			for i := 0; i < 200 && h < 60; i++ {
				press(ed, "down")
				box := ed.Overlay(w, h)
				if lipgloss.Width(box) != lipgloss.Width(first) || lipgloss.Width(box) > w || lipgloss.Height(box) > h {
					t.Fatalf("%s at %dx%d: the box is %dx%d", on.kind, w, h, lipgloss.Width(box), lipgloss.Height(box))
				}
				seen += ansi.Strip(box)
			}
			if w > 40 && !strings.Contains(seen, on.last) {
				t.Errorf("%s at %dx%d never shows %q", on.kind, w, h, on.last)
			}
			if h < 60 {
				if press(ed, "home"); ed.Overlay(w, h) != first {
					t.Errorf("%s: home didn't go back to the top", on.kind)
				}
			}
			if press(ed, "esc"); ed.s == nil || ed.Overlay(w, h) != "" {
				t.Fatalf("%s: esc didn't close just the help", on.kind)
			}
		}
		press(ed, "esc")
	}
}

func newMonster(t *testing.T) (*Editor, *body.Monster) {
	t.Helper()
	ed, _ := testEditor(t)
	ed.Command("monster", "monsters")
	return ed, ed.s.t.body().(*body.Monster)
}

// setRow types a value into the row at path.
func setRow(t *testing.T, ed *Editor, path, value string) {
	t.Helper()
	to(t, ed, path)
	press(ed, "enter", "ctrl+u", value, "enter")
	if ed.s.input != nil {
		t.Fatalf("%s: %q refused: %s", path, value, ed.s.inputErr)
	}
}

// pick chooses value in the picker of the row at path, searching for it.
func pick(t *testing.T, ed *Editor, path, value string) {
	t.Helper()
	to(t, ed, path)
	press(ed, "enter")
	p := ed.s.pick
	if !p.short {
		press(ed, value)
	}
	for range len(p.shown) {
		if p.options[p.shown[p.cur]].Value == value {
			press(ed, "enter")
			return
		}
		ed.key(keyMsg("down"))
	}
	t.Fatalf("%s: no option %q", path, value)
}

// T71 acceptance: changing CR or an ability score updates the derived
// values, and an override sticks.
func TestMonsterDerived(t *testing.T) {
	ed, m := newMonster(t)
	// Abilities are six rows, each with its modifier.
	setRow(t, ed, "abilities[1].score", "16")
	if n := ed.s.t.note(ed, "abilities[1].score"); n != "(+3)" {
		t.Errorf("dex note %q", n)
	}
	if n := ed.s.t.note(ed, "cr.cr"); n != "PB +2 · 100 XP" {
		t.Errorf("cr note %q", n)
	}
	// A new save is proficient.
	to(t, ed, "saves")
	press(ed, "o")
	pick(t, ed, "saves[0].name", "dex")
	if m.Saves[0].Value != "+5" {
		t.Fatalf("dex save %+v", m.Saves)
	}
	to(t, ed, "skills")
	press(ed, "o")
	pick(t, ed, "skills[0].name", "perception")
	setRow(t, ed, "skills[0].value", "+6") // expertise: 0 + 2×2... no: +6 is an override
	if m.Passive != "16" {
		t.Errorf("passive %q after perception +6", m.Passive)
	}
	setRow(t, ed, "skills[0].value", "+4") // expertise at PB 2, Wis +0
	// CR 5 raises PB to 3: the save and the expertise skill follow.
	setRow(t, ed, "cr.cr", "5")
	if m.Saves[0].Value != "+6" || m.Skills[0].Value != "+6" || m.Passive != "16" {
		t.Errorf("after CR 5: saves %+v skills %+v passive %q", m.Saves, m.Skills, m.Passive)
	}
	// Dex 18: the save follows.
	setRow(t, ed, "abilities[1].score", "18")
	if m.Saves[0].Value != "+7" {
		t.Errorf("after Dex 18: %+v", m.Saves)
	}
	// An override sticks through later changes.
	setRow(t, ed, "saves[0].value", "+9")
	setRow(t, ed, "cr.cr", "9")
	setRow(t, ed, "abilities[1].score", "20")
	if m.Saves[0].Value != "+9" {
		t.Errorf("override lost: %+v", m.Saves)
	}
	// An optional number: empty is unset.
	setRow(t, ed, "init.value", "+4")
	if m.Initiative == nil || m.Initiative.Value == nil || *m.Initiative.Value != 4 {
		t.Errorf("initiative %+v", m.Initiative)
	}
	setRow(t, ed, "init.value", "")
	if m.Initiative.Value != nil {
		t.Errorf("initiative value %v after clearing", *m.Initiative.Value)
	}
	// Hit points follow the formula until typed over; x makes them follow
	// again.
	setRow(t, ed, "hp.formula", "10d10 + 30")
	if m.HP.Average != 85 {
		t.Errorf("average %d", m.HP.Average)
	}
	setRow(t, ed, "hp.avg", "100")
	setRow(t, ed, "hp.formula", "12d10 + 36")
	if m.HP.Average != 100 {
		t.Errorf("hp override lost: %d", m.HP.Average)
	}
	if n := ed.s.t.note(ed, "hp.avg"); !strings.Contains(n, "formula: 102") {
		t.Errorf("hp note %q", n)
	}
	to(t, ed, "hp.avg")
	press(ed, "x")
	if m.HP.Average != 102 {
		t.Errorf("after x: %d", m.HP.Average)
	}
	// Wisdom moves passive Perception through the skill.
	setRow(t, ed, "abilities[4].score", "14")
	if m.Skills[0].Value != "+10" || m.Passive != "20" { // expertise: +2 + 2×4
		t.Errorf("after Wis 14: skills %+v passive %q", m.Skills, m.Passive)
	}
}

// T71 acceptance: legendary actions and spellcasting save and render as
// the official ones do, in either edition's layout.
func TestMonsterLegendaryAndSpells(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("monster", "monsters")
	m := ed.s.t.body().(*body.Monster)
	setRow(t, ed, "name", "Archmage of Tests")
	to(t, ed, "legendary")
	press(ed, "enter") // an empty list: Enter adds the first item
	setRow(t, ed, "legendary[0]", "Cantrip")
	to(t, ed, "legendary[0].entries")
	press(ed, "enter", "ctrl+u", "The archmage casts a cantrip.", "esc")
	to(t, ed, "spellcasting")
	press(ed, "o")
	setRow(t, ed, "spellcasting[0].name", "Spellcasting")
	pick(t, ed, "spellcasting[0].ability", "int")
	to(t, ed, "spellcasting[0].header")
	press(ed, "enter", "The archmage casts one of the following spells:", "esc")
	to(t, ed, "spellcasting[0].will") // spells are searched for and toggled
	press(ed, "enter", "light", "tab", "ctrl+u", "mage", "tab", "esc")
	to(t, ed, "spellcasting[0].uses")
	press(ed, "o")
	pick(t, ed, "spellcasting[0].uses[0].freq", "daily")
	setRow(t, ed, "spellcasting[0].uses[0].key", "1e")
	to(t, ed, "spellcasting[0].uses[0].spells")
	press(ed, "enter", "fire", "enter") // Enter takes what the search found
	if len(m.Spellcasting) != 1 || len(m.Spellcasting[0].Uses) != 1 {
		t.Fatalf("spellcasting %+v", m.Spellcasting)
	}
	sc := m.Spellcasting[0]
	if strings.Join(sc.Will, ",") != "{@spell light|brew},{@spell mage hand|brew}" ||
		strings.Join(sc.Uses[0].Spells, ",") != "{@spell fireball|brew}" {
		t.Errorf("spells: will %q, 1/day %q", sc.Will, sc.Uses[0].Spells)
	}
	card := ansi.Strip(ed.View("preview", 70, 80, false))
	for _, want := range []string{"Legendary Actions", "Cantrip.", "Spellcasting.", "At will: [light], [mage hand]",
		"1/day each: [fireball]", "the archmage of tests can expend", "The archmage of tests regains"} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	p, err := store.Open(filepath.Join(dir, "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, _ := p.Get(model.Ref{Kind: model.KindMonster, Name: "Archmage of Tests", Source: "Brew"})
	if !ok {
		t.Fatal("not in the pack")
	}
	saved := e.Body.(*body.Monster)
	if len(saved.Legendary) != 1 || saved.Spellcasting[0].Will[1] != "{@spell mage hand|brew}" || saved.Spellcasting[0].Uses[0].Key != "1e" {
		t.Errorf("saved %+v %+v", saved.Legendary, saved.Spellcasting)
	}
	// The same body in the 2014 layout.
	classic := ansi.Strip(ed.r.StatBlock(saved, render.StatBlockOptions{Edition: model.EditionClassic}, 70).String())
	if !strings.Contains(classic, "Legendary Actions") || !strings.Contains(classic, "Spellcasting.") {
		t.Errorf("2014 layout:\n%s", classic)
	}
}

// T78: Esc keeps typing everywhere; Alt+key is Esc then the key; Enter
// edits in place and never starts $EDITOR.
func TestEscKeepsAndEnterInPlace(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("spell", "spells")
	sp := ed.s.t.body().(*body.Spell)

	// A line input: Esc keeps.
	to(t, ed, "name")
	press(ed, "enter", "ctrl+u", "Glow", "esc")
	if ed.s.input != nil || sp.Name != "Glow" {
		t.Fatalf("esc: input open %v, name %q", ed.s.input != nil, sp.Name)
	}
	// A number that doesn't read stays open; Esc again gives up.
	to(t, ed, "level")
	press(ed, "enter", "ctrl+u", "two", "esc")
	if ed.s.input == nil || ed.s.inputErr == "" {
		t.Fatal("a bad number closed the input")
	}
	press(ed, "esc")
	if ed.s.input != nil || sp.Level != 1 {
		t.Fatalf("second esc: input open %v, level %d", ed.s.input != nil, sp.Level)
	}

	// Alt+j in a text area: leave it, then move down.
	r := to(t, ed, "entries")
	at := ed.s.cur
	press(ed, "enter")
	if ed.s.area == nil {
		t.Fatal("enter on entries opened no text area")
	}
	run(ed, ed.key(tea.KeyPressMsg{Code: 'j', Mod: tea.ModAlt}))
	if ed.s.area != nil || ed.s.cur != at+1 {
		t.Errorf("alt+j: area open %v, cursor %d (was %d, %s)", ed.s.area != nil, ed.s.cur, at, r.path)
	}

	// Enter on a list goes into it; on JSON, a text area.
	fakeEditor(t, func(string) string { t.Fatal("$EDITOR started"); return "" })
	to(t, ed, "time")
	press(ed, "enter")
	if got := ed.s.rows[ed.s.cur].path; !strings.HasPrefix(got, "time[0]") {
		t.Errorf("enter on a list moved to %s", got)
	}
	for _, p := range []string{"time", "classes", "subclasses"} {
		to(t, ed, p)
		if cmd := press(ed, "enter"); cmd != nil {
			run(ed, cmd)
		}
		ed.s.area, ed.s.input = nil, nil
	}
}

// T79: typing narrows a picker, best matches first; an open picker adds
// what was typed.
func TestPickerSearch(t *testing.T) {
	opts := []schema.Option{{Value: "bonfire"}, {Value: "wall", Label: "Delayed Blast Fireball"}, {Value: "fireball", Label: "Fireball"}}
	p := newPicker("Spells", opts, true, true)
	for _, r := range "fire" {
		p.filter += string(r)
	}
	p.refilter()
	var got []string
	for _, i := range p.shown {
		got = append(got, p.text(i))
	}
	if strings.Join(got, ", ") != "Fireball, Delayed Blast Fireball, bonfire" {
		t.Errorf("order %v", got)
	}
	if !p.adding() || p.lines() != 4 {
		t.Errorf("no + fire line: adding %v, lines %d", p.adding(), p.lines())
	}
	p.filter = "fireball"
	p.refilter()
	if p.adding() {
		t.Error("offers to add an option that exists")
	}
}

// T80: a short list has no search: j/k move, a letter jumps to the next
// option starting with it, Space toggles.
func TestShortPicker(t *testing.T) {
	opts := []schema.Option{{Value: "str"}, {Value: "dex"}, {Value: "con"}, {Value: "cha"}}
	p := newPicker("Ability", opts, true, false)
	if !p.short {
		t.Fatal("four options aren't short")
	}
	for _, k := range "jj k" {
		p.shortKey(string(k))
	}
	if p.cur != 1 || !p.on[2] || p.filter != "" {
		t.Errorf("j j space k: cur %d, on %v, filter %q", p.cur, p.on, p.filter)
	}
	p.shortKey("c")
	p.shortKey("c")
	if p.cur != 3 {
		t.Errorf("c c: cur %d, want cha", p.cur)
	}
	if strings.Contains(ansi.Strip(p.view(60, 20)), "›") {
		t.Error("a short picker shows a search")
	}
	if newPicker("Ability", opts, true, true).short {
		t.Error("an open picker, which takes typed values, is short")
	}
	many := make([]schema.Option, shortPicker+1)
	if newPicker("Many", many, false, false).short {
		t.Error("a long picker is short")
	}
}

// T80: printings of one spell are one option, listing them, and the link
// names the printing of the entry's edition.
func TestRefVersions(t *testing.T) {
	dir := t.TempDir()
	put := func(id string, ed model.Edition, sameAs []model.Ref) {
		m := pack.Manifest{ID: id, Name: id + " Book", Origin: pack.OriginHomebrew,
			Sources: []model.SourceInfo{{ID: id, Name: id + " Book", Abbrev: id, Kind: model.SourceRulebook, Edition: ed}}}
		p, err := store.Create(filepath.Join(dir, id+".pack"), m)
		if err != nil {
			t.Fatal(err)
		}
		sp := &body.Spell{Name: "Fireball", Source: id, School: "V", Time: []body.CastTime{{Number: 1, Unit: "action"}},
			Range: body.SpellRange{Type: "point", Distance: "self"}, Duration: []body.SpellPeriod{{Type: "instant"}},
			Entries: entries.Nodes{entries.Text("Boom.")}}
		row := pack.IndexRow{Kind: model.KindSpell, Name: "Fireball", Source: id, Edition: ed, SameAs: sameAs}
		if err := p.Put(store.Entity{Row: row, Body: sp}); err != nil {
			t.Fatal(err)
		}
		if err := p.Save(store.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	put("Old", model.EditionClassic, nil)
	put("New", model.EditionOne, []model.Ref{{Kind: model.KindSpell, Name: "Fireball", Source: "Old"}})
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	ed := New(cat, render.NewRenderer())
	for _, c := range []struct {
		edition model.Edition
		value   string
	}{{model.EditionOne, "Fireball|New"}, {model.EditionClassic, "Fireball|Old"}, {model.EditionUnknown, "Fireball|New"}} {
		opts, _ := ed.refOptions(model.KindSpell, c.edition)
		if len(opts) != 1 || opts[0].Value != c.value || opts[0].Label != "Fireball (New, Old)" {
			t.Errorf("%v: options %+v, want one %s", c.edition, opts, c.value)
		}
	}
}

// T72 acceptance: every kind but classes can be made with :new, and saves
// with the filters its list uses.
func TestEveryKindSaves(t *testing.T) {
	want := map[string]string{"item": "rarity", "baseitem": "type", "variant": "rarity", "feat": "category",
		"condition": "", "disease": "", "status": "", "rule": "ruletype", "action": "time", "sense": "",
		"skill": "ability", "background": "skill", "species": "size", "option": "type", "template": "type",
		"property": "", "mastery": "", "spell": "level", "monster": "cr", "class": "hd"}
	for _, word := range kindLabels() {
		if word == "subclass" {
			continue // it needs a class: TestEditorSubclass in contexts
		}
		ed, dir := testEditor(t)
		ed.Command(word, "spells")
		if ed.s == nil {
			t.Errorf("%s: no form", word)
			continue
		}
		if ps := ed.s.t.problems(ed); len(ps) > 0 {
			t.Errorf("%s: the blank has problems: %v", word, ps)
		}
		card := ansi.Strip(ed.View("preview", 70, 60, false))
		if !strings.Contains(card, "New ") {
			t.Errorf("%s: preview lacks the name:\n%s", word, card)
		}
		press(ed, "ctrl+s")
		if ed.s != nil {
			t.Errorf("%s: not saved: %s %v", word, ed.s.saveErr, ed.s.problems)
			continue
		}
		p, err := store.Open(filepath.Join(dir, "Brew.pack"))
		if err != nil {
			t.Fatal(err)
		}
		k, _ := KindByName(word)
		var row *pack.IndexRow
		for _, e := range p.Entities() {
			if e.Row.Kind == k {
				row = &e.Row
			}
		}
		if row == nil {
			t.Errorf("%s: not in the pack", word)
			continue
		}
		if f := want[word]; f != "" && len(row.Facet(f)) == 0 {
			t.Errorf("%s: no %s facet: %+v", word, f, row.Facets)
		}
	}
}

// itemEditor is an editor over a pack holding a base item, Longsword, and
// a generic variant, +1 Weapon, that applies to it.
func itemEditor(t *testing.T) *Editor {
	t.Helper()
	dir := t.TempDir()
	m := pack.Manifest{ID: "Brew", Name: "Bob's Book", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Bob's Book", Abbrev: "BB", Kind: model.SourceRulebook, Edition: model.EditionOne}}}
	p, err := store.Create(filepath.Join(dir, "Brew.pack"), m)
	if err != nil {
		t.Fatal(err)
	}
	cp := 1500.0
	sword := &body.Item{Name: "Longsword", Source: "Brew", TypeLine: "Weapon", SubType: "Martial Weapon, Melee Weapon",
		Value: "15 GP", ValueCP: &cp, Weight: "3 lb.", WeightLb: 3, Damage: "{@damage 1d8} Slashing",
		Properties: "Versatile ({@damage 1d10})", Rarity: "none", Types: []string{"martial weapon", "melee weapon"},
		DamageType: "slashing", Entries: entries.Nodes{entries.Entries{Name: "Versatile", Children: entries.Nodes{entries.Text("One or two hands.")}}}}
	plus := &body.Item{Name: "+1 Weapon", Source: "Brew", TypeLine: "Generic Variant, Uncommon", Rarity: "uncommon",
		Types: []string{"generic variant"}, Entries: entries.Nodes{
			entries.Text("You have a +1 bonus to attack and damage rolls made with this magic weapon."),
			entries.Entries{Name: "Base items", Children: entries.Nodes{entries.List{Items: entries.Nodes{
				entries.Text("{@item Longsword|Brew} ({@item +1 Longsword|Brew})")}}}}}}
	for k, it := range map[model.Kind]*body.Item{model.KindBaseItem: sword, model.KindMagicVariant: plus} {
		if err := p.Put(store.Entity{Row: pack.IndexRow{Kind: k, Name: it.Name, Source: "Brew", Edition: model.EditionOne}, Body: it}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	return New(cat, render.NewRenderer())
}

// T72 acceptance: an item made from a generic variant and a base item
// has the base item's stats and the variant's rarity and text.
func TestItemFromVariant(t *testing.T) {
	ed := itemEditor(t)
	ed.Command("item", "items")
	it := ed.s.t.body().(*body.Item)
	if it.TypeLine != "Wondrous Item, Uncommon" {
		t.Errorf("blank type line %q", it.TypeLine)
	}
	to(t, ed, "baseItem")
	press(ed, "enter", "long", "enter")
	to(t, ed, "variant")
	press(ed, "enter", "+1", "enter")
	if it.BaseItem != "Longsword|Brew" || it.Variant != "+1 Weapon|Brew" {
		t.Fatalf("base %q, variant %q", it.BaseItem, it.Variant)
	}
	if it.Name != "+1 Longsword" || it.Damage != "{@damage 1d8} Slashing" || it.WeightLb != 3 ||
		it.Rarity != "uncommon" || it.SubType != "Martial Weapon, Melee Weapon" || it.DamageType != "slashing" {
		t.Errorf("merged %+v", it)
	}
	if it.TypeLine != "Weapon ({@item Longsword|Brew}), Uncommon" {
		t.Errorf("type line %q", it.TypeLine)
	}
	if len(it.Entries) != 2 || entries.Print(it.Entries[:1]) != "You have a +1 bonus to attack and damage rolls made with this magic weapon.\n" {
		t.Errorf("entries %q", entries.Print(it.Entries))
	}
	card := ansi.Strip(ed.View("preview", 70, 40, false))
	for _, want := range []string{"+1 Longsword", "Weapon ([Longsword]), Uncommon", "1d8 Slashing", "Versatile", "+1 bonus"} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	// Typed values stay; the derived ones follow what's left.
	setRow(t, ed, "typeLine", "Weapon (longsword), very uncommon")
	setRow(t, ed, "weightLb", "4")
	to(t, ed, "attunement")
	press(ed, "enter", "required", "enter")
	if it.TypeLine != "Weapon (longsword), very uncommon" || it.Weight != "4 lb." {
		t.Errorf("after typing: type line %q, weight %q", it.TypeLine, it.Weight)
	}
	if n := ed.s.t.note(ed, "typeLine"); !strings.Contains(n, "(Requires Attunement)") {
		t.Errorf("type line note %q", n)
	}
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
}

// Value and weight as printed.
func TestItemNumbers(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		cp   *float64
		ed   model.Edition
		want string
	}{{f(150000), model.EditionOne, "1,500 GP"}, {f(50), model.EditionClassic, "5 sp"}, {f(7), model.EditionOne, "7 CP"}, {nil, model.EditionOne, ""}} {
		if got := valueText(c.cp, c.ed); got != c.want {
			t.Errorf("value %v: %q, want %q", c.cp, got, c.want)
		}
	}
	for lb, want := range map[float64]string{3: "3 lb.", 0.5: "½ lb.", 1.25: "1¼ lb.", 0.1: "0.1 lb.", 0: ""} {
		if got := weightText(lb); got != want {
			t.Errorf("weight %v: %q, want %q", lb, got, want)
		}
	}
}

// T91: a table's rows are added one at a time, each with a roll and a
// result.
func TestTableRows(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("table", "tables")
	b := ed.s.t.body().(*body.EncounterTable)
	rows := func() string {
		var out []string
		for _, r := range b.Rows {
			out = append(out, fmt.Sprintf("%d-%d %s", r.Min, r.Max, r.Text))
		}
		return strings.Join(out, "/")
	}
	check := func(what, want, path string) {
		t.Helper()
		if got := rows(); got != want || ed.s.rows[ed.s.cur].path != path {
			t.Errorf("%s: %s at %s\nwant %s at %s", what, got, ed.s.rows[ed.s.cur].path, want, path)
		}
	}
	to(t, ed, "rows")
	press(ed, "enter") // the first row: its roll, filled in and open
	if ed.s.input == nil || ed.s.input.Value() != "1" {
		t.Fatalf("no roll to type: %+v", ed.s.input)
	}
	press(ed, "-50", "enter", "A cave", "enter") // enter goes on to the result
	check("the first row", "1-50 A cave", "rows[0].text")
	press(ed, "o", "-9", "enter") // 51-9
	if ed.s.inputErr == "" {
		t.Error("51-9 is a roll")
	}
	press(ed, "ctrl+u", "51-00", "enter", "A tent", "enter")
	check("the second", "1-50 A cave/51-100 A tent", "rows[1].text")
	press(ed, "{", "{", "enter", "ctrl+u", "1-40", "enter")
	check("a changed roll", "1-40 A cave/51-100 A tent", "rows[0]") // it has a result: stays
	if got := ed.s.doubts["rows"]; len(got) != 1 || got[0] != "no row for 41–50" {
		t.Errorf("doubts %q", got)
	}
	press(ed, "o", "-50", "esc") // esc keeps it, and goes nowhere
	check("one between", "1-40 A cave/41-50 /51-100 A tent", "rows[1]")
	if ps := ed.rowProblems(ed.s.cur + 1); len(ps) != 1 || ps[0] != "say what happens" {
		t.Errorf("no result: %q", ps)
	}
	press(ed, "x")
	check("x on a roll", "1-40 A cave/41-50 /51-100 A tent", "rows[1]")
	press(ed, "J")
	check("moved", "1-40 A cave/51-100 A tent/41-50 ", "rows[2]")
	press(ed, "d", "d", "j", "x")
	check("deleted, and a result cleared", "1-40 A cave/51-100 ", "rows[1].text")
	to(t, ed, "rows")
	press(ed, "x")
	check("x on the list", "", "rows")

	to(t, ed, "footnotes")
	press(ed, "enter", "* See page 5, or 6.", "enter", "† New.", "esc")
	if len(b.Footnotes) != 2 || b.Footnotes[0] != "* See page 5, or 6." {
		t.Errorf("%q", b.Footnotes)
	}
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Errorf("a table without rows isn't saved: %s", ed.s.saveErr)
	}
}

// T91: a whole table can be pasted into the rows, or edited in $EDITOR.
func TestTableText(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("table", "tables")
	b := ed.s.t.body().(*body.EncounterTable)
	to(t, ed, "rows")
	paste := func(s string) { t.Helper(); ed.Update(tea.PasteMsg{Content: s}, "form") }
	paste("Beware!")
	if len(b.Rows) != 0 || ed.s.area != nil {
		t.Errorf("what isn't a table: %+v", b.Rows)
	}
	paste("Beware!\n1–50\tA cave\n51-00\tA tent")
	if len(b.Rows) != 2 || b.Rows[1].Max != 100 || b.Rows[1].Text != "A tent" || ed.s.rows[ed.s.cur].path != "rows[0]" {
		t.Errorf("%+v at %s", b.Rows, ed.s.rows[ed.s.cur].path)
	}
	press(ed, "j")
	paste(" with a fire\nin it") // text for the field, not a table
	press(ed, "enter")
	if b.Rows[0].Text != "A cave with a fire in it" {
		t.Errorf("%+v", b.Rows[0])
	}
	to(t, ed, "rows")
	seen := fakeEditor(t, func(s string) string { return s + "a fire in front\n" })
	run(ed, press(ed, "E"))
	if *seen != "1-50 | A cave with a fire in it\n51-100 | A tent\n" || b.Rows[1].Text != "A tent a fire in front" {
		t.Errorf("$EDITOR got %q; %+v", *seen, b.Rows)
	}
}

// T91: attitudes have a field only in a table that gives them.
func TestTableAttitude(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("table", "tables")
	b := ed.s.t.body().(*body.EncounterTable)
	b.Rows = []body.EncounterRow{{Min: 1, Max: 99, Text: "A cave"}, {Min: 100, Max: 100, Text: "A tent"}}
	has := func() bool {
		ed.refresh()
		return slices.ContainsFunc(ed.s.rows, func(r row) bool { return r.path == "rows[0].attitude" })
	}
	if has() {
		t.Error("a field for attitudes no row has")
	}
	if b.Rows[1].Attitude = "{@dice 1d12}"; !has() {
		t.Fatal("no field for attitudes")
	}
	to(t, ed, "rows[0].attitude")
	press(ed, "enter", "1d8", "enter")
	if b.Rows[0].Attitude != "{@dice 1d8}" || b.Rows[1].Attitude != "{@dice 1d12}" {
		t.Errorf("%+v", b.Rows)
	}
}
