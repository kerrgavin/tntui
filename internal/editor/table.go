package editor

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/tui"
)

// The encounter table form (T91): each row has a roll and a result, and
// the monsters the result names are linked as it's typed. A whole table can
// also be pasted. Loot tables' rows (T97, loot.go) are edited the same way.

var tableSpec = kindSpec{
	context: "tables",
	label:   "table",
	hint: hint{
		order:  []string{"name", "levelMin", "levelMax", "env", "dice", "rows", "footnotes", "tags"},
		hidden: map[string]bool{"source": true, "page": true, "unlinked": true},
	},
	blank: func(name, source string, _ model.Edition) any {
		return &body.EncounterTable{Name: name, Source: source, Dice: "d100"}
	},
	preview: func(ed *Editor, b any, edition model.Edition, w int) render.Doc {
		t := b.(*body.EncounterTable)
		doc, starts := ed.r.EncounterTableCard(t, edition, ed.encounterMonsters().LinkedIn(t), w)
		ed.s.rowStarts = starts
		return doc
	},
	note: func(c editCtx, b any, path string) string {
		if t, ok := c.ed.s.t.(*entityTarget); ok && path == "rows" && t.relinked > 0 {
			return "(" + strconv.Itoa(t.relinked) + " more monsters linked, now they're in your packs)"
		}
		return tableNote(b.(*body.EncounterTable), path)
	},
}

func tableNote(t *body.EncounterTable, path string) string {
	switch path {
	case "rows":
		if len(t.Rows) == 0 {
			return "(enter adds one)"
		}
	case "levelMin":
		if t.LevelMin == 0 {
			return "(any level)"
		}
	case "levelMax":
		if t.LevelMax < t.LevelMin {
			return "(only level " + strconv.Itoa(t.LevelMin) + ")"
		}
	case "dice":
		if lo, hi := encounter.DiceRange(t.Dice); hi > 0 {
			return "(rolls " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ")"
		}
	}
	return ""
}

// blockForm edits a field as text with a form of its own.
type blockForm struct {
	show  func() string // the value in the form
	print func() string // as text to edit
	// read puts text into the body, or says which lines it can't.
	read func(text string) []lineError

	line bool                // edited on the form's line, not in a text area
	next bool                // enter goes on to the field below if it's empty
	join func(string) string // makes lines one paragraph: enter ends the edit
}

// oneLine is whether the row is text edited on the form's line.
func (r *row) oneLine() bool { return r.kind == rowBlock && r.block.line }

type lineError struct {
	line int // from 1
	msg  string
}

// prepare gives a target what it needs from the loaded packs: the tags and
// places in use, and for a table, the monsters' names. It's done again when
// the packs are reloaded.
func (ed *Editor) prepare(t target) {
	switch et := t.(type) {
	case *entityTarget:
		et.tags = ed.tagOptions()
		switch et.kind {
		case model.KindEncounter:
			et.places = ed.locations()
		case model.KindEncounterTable:
			et.names = encounter.NewNames(ed.cat, et.source, et.edition)
			et.relinked += et.names.Relink(et.b.(*body.EncounterTable))
		case model.KindLootTable:
			et.names = encounter.NewItemNames(ed.cat, et.source, et.edition)
			b, put := et.rolled()
			et.relinked += et.names.Relink(b)
			put()
		}
	case *subclassTarget:
		et.tags = ed.tagOptions()
	case *classTarget:
		et.tags = ed.tagOptions()
	}
}

// rolled is the body as an encounter table, or nil if it's no table. A
// loot table's dice and rows are edited as one's (T97); put puts changes
// to them back.
func (t *entityTarget) rolled() (b *body.EncounterTable, put func()) {
	switch x := t.b.(type) {
	case *body.EncounterTable:
		return x, func() {}
	case *body.LootTable:
		return rolledLoot(x)
	}
	return nil, nil
}

// tableForm is how a table's rows and footnotes are edited.
func (t *entityTarget) tableForm() (map[string]*blockForm, map[string]func(row, reflect.Value) []row) {
	if bg, ok := t.b.(*body.Background); ok {
		return map[string]*blockForm{"startingEquipment": gearForm(&bg.StartingEquipment)}, nil
	}
	b, put := t.rolled()
	if b == nil || t.names == nil {
		return nil, nil
	}
	blocks := map[string]*blockForm{}
	switch x := t.b.(type) {
	case *body.EncounterTable:
		blocks["footnotes"] = linesForm(&x.Footnotes, nil, nil)
	case *body.LootTable:
		blocks["footnotes"] = linesForm(&x.Footnotes, nil, nil)
		blocks["always"] = t.alwaysForm(x)
	}
	return blocks, map[string]func(row, reflect.Value) []row{"rows": func(r row, _ reflect.Value) []row { return t.tableRows(b, put, r) }}
}

// linesForm edits a list of texts, a line each. print and read, if set,
// write each as it's edited and back.
func linesForm(list *[]string, print, read func(string) string) *blockForm {
	same := func(s string) string { return s }
	if print == nil {
		print, read = same, same
	}
	return &blockForm{
		show: func() string {
			if len(*list) == 0 {
				return ""
			}
			s := print((*list)[0])
			if n := len(*list); n > 1 {
				s += "  (+" + strconv.Itoa(n-1) + ")"
			}
			return s
		},
		print: func() string {
			var out []string
			for _, l := range *list {
				out = append(out, print(l))
			}
			return strings.Join(out, "\n")
		},
		read: func(text string) []lineError {
			*list = nil
			for _, l := range strings.Split(text, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					*list = append(*list, read(l))
				}
			}
			return nil
		},
	}
}

// gearForm edits starting equipment, a line for each choice.
func gearForm(list *[]string) *blockForm {
	f := linesForm(list, nil, nil)
	read := f.read
	f.read = func(text string) []lineError {
		var errs []lineError
		for i, l := range strings.Split(text, "\n") {
			for _, option := range character.ReadGear(l) {
				for _, g := range option {
					if s := g.Text(); g.Kinds == nil && g.Item == "" && strings.HasPrefix(s, "any ") {
						errs = append(errs, lineError{i + 1, "line " + strconv.Itoa(i+1) + ": no such kind as \"" + s + "\" (docs/homebrew.md lists them)"})
					}
				}
			}
		}
		if len(errs) > 0 {
			return errs[:min(len(errs), 3)]
		}
		return read(text)
	}
	return f
}

// keepWords is the table's ordinary words after an edit that held back
// some.
func (t *entityTarget) keepWords(held []string, b *body.EncounterTable) []string {
	rows := b.Rows
	if x, ok := t.b.(*body.LootTable); ok {
		rows = append(slices.Clone(rows), alwaysTexts(x)...)
	}
	return t.names.KeepWords(held, b.Unlinked, rows)
}

// tableRows lays out a table's rows like a list of actions: each one's
// roll, then its result, which links the monsters it names as it's typed.
// r is the list's own row.
func (t *entityTarget) tableRows(b *body.EncounterTable, put func(), r row) []row {
	_, loot := t.b.(*body.LootTable)
	help := "What happens: 1d4 giant boars. Monsters and dice are linked for you; "
	if loot {
		help = "What's found: 1d4 potions of healing. Items, loot tables (Table B) and dice are linked for you; "
	}
	r.kind = rowItems
	r.listPath, r.list, r.item = r.path, r.at, -1
	r.block = &blockForm{
		print: func() string { return t.names.RowsText(b.Rows, b.Unlinked) },
		read: func(text string) []lineError {
			got := t.names.ReadRows(text, b.Dice)
			var errs []lineError
			for _, l := range got.Orphans {
				errs = append(errs, lineError{l, "line " + strconv.Itoa(l) + " comes before the first roll: start it with one, like 1-5 | …"})
			}
			if len(errs) > 0 {
				return errs[:min(len(errs), 3)]
			}
			b.Rows = got.Rows
			b.Unlinked = t.keepWords(got.Unlinked, b)
			if got.Dice != "" {
				b.Dice = got.Dice
			}
			put()
			return nil
		},
	}
	out := []row{r}
	attitudes := slices.ContainsFunc(b.Rows, func(r body.EncounterRow) bool { return r.Attitude != "" })
	for i, er := range b.Rows {
		path := r.path + "[" + strconv.Itoa(i) + "]"
		item := row{kind: rowBlock, listPath: r.path, list: r.at, item: i, depth: r.depth + 1,
			at: func(root reflect.Value, create bool) (reflect.Value, bool) {
				v, ok := r.at(root, create)
				if !ok || i >= v.Len() {
					return reflect.Value{}, false
				}
				return v.Index(i), true
			}}
		// part is one of the row's texts.
		part := func(name, label, help string, s func() *string) row {
			p := item
			p.path, p.label, p.full = path+"."+name, label, r.full+" "+render.RollRange(er.Min, er.Max)+" · "+label
			p.depth++
			p.desc = schema.Desc{Name: name, Label: label, Help: help}
			text := func() string { return strings.TrimSpace(t.names.Unlink(*s(), b.Unlinked)) }
			p.block = &blockForm{show: text, print: text, join: t.names.OneLine, read: func(text string) []lineError {
				linked, held := t.names.ReadText(text)
				*s() = linked
				b.Unlinked = t.keepWords(held, b)
				put()
				return nil
			}}
			return p
		}
		roll := item
		roll.path, roll.label, roll.full = path, "Roll", r.full+" "+render.RollRange(er.Min, er.Max)
		roll.desc = schema.Desc{Name: "min", Label: "Roll", Help: "The rolls that give this result: 1-5, or just 8. 00 is 100."}
		roll.block = &blockForm{
			line: true, next: true,
			show:  func() string { return render.RollRange(b.Rows[i].Min, b.Rows[i].Max) },
			print: func() string { return encounter.RollText(b.Rows[i]) },
			read: func(text string) []lineError {
				lo, hi, err := encounter.ReadRoll(text, b.Dice)
				if err != nil {
					return []lineError{{1, err.Error()}}
				}
				b.Rows[i].Min, b.Rows[i].Max = lo, hi
				put()
				return nil
			},
		}
		out = append(out, roll, part("text", "Result", help+
			`put \ before a word to keep it as text.`, func() *string { return &b.Rows[i].Text }))
		if attitudes { // only a few books give them
			out = append(out, part("attitude", "Attitude", "The creatures' starting attitude, if the table gives one.",
				func() *string { return &b.Rows[i].Attitude }))
		}
	}
	return out
}

// startRow fills in the roll a new row of a table most likely has, and
// opens it.
func (ed *Editor) startRow(list string, i int) {
	t, ok := ed.s.t.(*entityTarget)
	if !ok || list != "rows" {
		return
	}
	b, put := t.rolled()
	if b == nil || i >= len(b.Rows) {
		return
	}
	next := encounter.NextRoll(b, i)
	b.Rows[i].Min, b.Rows[i].Max = next, next
	put()
	ed.refresh()
	ed.editRow()
}

// doubts are what's odd about the body but doesn't stop it being saved, by
// the path of the row to show them at.
func (t *entityTarget) doubts() map[string][]string {
	b, _ := t.rolled()
	if b == nil || t.names == nil {
		return nil
	}
	out := map[string][]string{}
	var missing, look []string
	for _, d := range t.names.Check(b) {
		if d.Row < 0 {
			missing = append(missing, d.Msg)
			continue
		}
		path := "rows[" + strconv.Itoa(d.Row) + "]"
		if at := render.RollRange(b.Rows[d.Row].Min, b.Rows[d.Row].Max); !slices.Contains(look, at) {
			look = append(look, at)
		}
		if d.Result {
			path += ".text"
		}
		out[path] = append(out[path], d.Msg)
	}
	if n := len(missing); n > missingShown {
		missing = append(missing[:missingShown-1], strconv.Itoa(n-missingShown+1)+" more like these")
	}
	if len(look) > 0 { // they can be far down a long table
		msg := "check the rows for "
		if len(look) == 1 {
			msg = "check the row for "
		}
		missing = append(missing, msg+strings.Join(look, ", "))
	}
	if len(missing) > 0 {
		out["rows"] = missing
	}
	return out
}

// missingShown is the most lines listing rolls without a row.
const missingShown = 4

// tableProblems words the problems in a table's rows, and puts those with
// its rolls on the field they're typed in.
func tableProblems(ps []schema.Problem) []schema.Problem {
	for i, p := range ps {
		rest, ok := strings.CutPrefix(p.Path, "rows[")
		if !ok {
			continue
		}
		num, field, _ := strings.Cut(rest, "].")
		switch field {
		case "min", "max":
			ps[i].Path = "rows[" + num + "]"
		case "text":
			if p.Msg == "required" {
				ps[i].Msg = "say what happens"
			}
		}
	}
	return slices.Compact(ps)
}

// bookWords lists the names a book's table has as ordinary words, so that
// editing a copy of it doesn't link them or ask about them.
func (ed *Editor) bookWords(id catalog.EntityID, rows []body.EncounterRow, edition model.Edition) []string {
	row := &ed.cat.Entity(id).Row
	read := encounter.NewNames
	if row.Kind == model.KindLootTable {
		read = encounter.NewItemNames
	}
	names := read(ed.cat, row.Source, edition)
	var out []string
	for _, r := range rows {
		words := names.Plain(r.Text)
		for _, u := range names.Unknown(r.Text) { // and what it counts that isn't a monster
			words = append(words, strings.ToLower(u.Text))
		}
		for _, w := range words {
			if !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	slices.Sort(out)
	return out
}

// paste puts pasted text in the field being edited. On the form itself it
// goes into the field the cursor's on, or if it's a whole table, into the
// table's rows.
func (ed *Editor) paste(text string) tea.Cmd {
	s := ed.s
	if len(s.rows) == 0 && s.pick == nil || s.confirm != nil || s.help != nil {
		return nil
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	if s.pick == nil && s.input == nil && s.area == nil {
		r := &s.rows[s.cur]
		if cmd, ok := ed.pasteRows(r, text); ok {
			return cmd
		}
		switch r.kind {
		case rowText, rowMarkup, rowNumber, rowList:
			s.input, s.inputErr = newLineInput(r.text(s.t.body())), ""
		case rowBlock, rowEntries:
			ed.editRow()
		default:
			return tui.Status("nothing to paste into here")
		}
	}
	if s.area != nil {
		if b := s.rows[s.cur].block; b != nil && b.join != nil {
			joined := b.join(text)
			if i := strings.Index(text, strings.TrimLeft(text, " ")); i > 0 && joined != "" {
				joined = " " + joined // after the word before it
			}
			text = joined
		}
		s.area.paste(text)
		ed.readArea()
		return nil
	}
	line := tea.KeyPressMsg{Code: tea.KeyExtended, Text: strings.Join(strings.Fields(text), " ")}
	if line.Text == "" {
		return nil
	}
	if s.pick != nil {
		s.pick.filter += line.Text
		s.pick.refilter()
		return nil
	}
	s.input.Update(line)
	return nil
}

// pasteRows adds the rows of a table pasted from a book after the row r is
// in, or at the end from the list's own row. ok is false if r isn't in a
// table's rows, or the text is no table, only text for a field.
func (ed *Editor) pasteRows(r *row, text string) (cmd tea.Cmd, ok bool) {
	t, isEntity := ed.s.t.(*entityTarget)
	if !isEntity || r.listPath != "rows" {
		return nil, false
	}
	b, put := t.rolled()
	if b == nil {
		return nil, false
	}
	got := t.names.ReadRows(text, b.Dice)
	if r.item >= 0 && len(got.Rows) < 2 {
		return nil, false
	}
	if len(got.Rows) == 0 {
		return tui.Status("no rows in what was pasted: each starts with its roll, like 1-5"), true
	}
	at := len(b.Rows)
	if r.item >= 0 {
		at = r.item + 1
	}
	if len(b.Rows) == 0 && got.Dice != "" {
		b.Dice = got.Dice
	}
	b.Rows = slices.Insert(b.Rows, at, got.Rows...)
	b.Unlinked = t.keepWords(got.Unlinked, b)
	put()
	ed.refreshAt("rows[" + strconv.Itoa(at) + "]")
	msg := "added " + strconv.Itoa(len(got.Rows)) + " rows"
	if len(got.Rows) == 1 {
		msg = "added 1 row"
	}
	if n := len(got.Orphans); n > 0 {
		msg += "; left out what came before the first roll"
	}
	return tui.Status(msg), true
}

// readArea puts the text area's text into the body.
func (ed *Editor) readArea() {
	s := ed.s
	r := &s.rows[s.cur]
	r.setEditText(s.t.body(), s.area.Value())
	ed.refreshAt(r.path)
}

// followRow keeps the table row the cursor's in in the preview.
func (ed *Editor) followRow() {
	s := ed.s
	s.previewRow = -1
	switch s.t.body().(type) {
	case *body.EncounterTable, *body.LootTable:
		if r := &s.rows[s.cur]; r.listPath == "rows" {
			s.previewRow = r.item
		}
	}
}

// scrollFor is where to scroll h lines, now from off, to show those from
// first to end.
func scrollFor(off, h, first, end int) int {
	if first < off {
		return first
	}
	if end > off+h {
		return max(min(first, end-h), 0)
	}
	return off
}
