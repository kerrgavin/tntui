package contexts

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// eachTable calls f with every table of the books and the monsters' names
// as its editor would read them.
func eachTable(tb testing.TB, env *Env, f func(t *body.EncounterTable, n *encounter.Names)) {
	names := map[model.Edition]*encounter.Names{}
	for i := range env.Catalog.Entities {
		id := catalog.EntityID(i)
		if env.Catalog.Entity(id).Row.Kind != model.KindEncounterTable {
			continue
		}
		var b body.EncounterTable
		if err := env.Catalog.Body(id, &b); err != nil {
			tb.Fatal(err)
		}
		ed := env.edition(id)
		if names[ed] == nil {
			names[ed] = encounter.NewNames(env.Catalog, "Mine", ed)
		}
		f(&b, names[ed])
	}
}

var creatureOrDice = regexp.MustCompile(`\{@(creature|dice) [^{}]*\}`)

// How well names are found in plain text, against the books' own links.
// Going down means the reader got worse.
func TestLinkBooks(t *testing.T) {
	env := envFrom(t, packsDir(t))
	links, found, more := 0, 0, 0
	eachTable(t, env, func(b *body.EncounterTable, n *encounter.Names) {
		for _, r := range b.Rows {
			want := map[string]int{}
			for _, l := range n.Monsters(r.Text) {
				want[strings.ToLower(l.Display)]++
				links++
			}
			linked, _ := n.Link(creatureOrDice.ReplaceAllStringFunc(r.Text, markup.Plain))
			for _, l := range n.Monsters(linked) {
				if d := strings.ToLower(l.Display); want[d] > 0 {
					want[d]--
					found++
				} else {
					more++
				}
			}
		}
	})
	t.Logf("%d of %d links found, and %d more", found, links, more)
	if share := float64(found) / float64(links); share < 0.97 {
		t.Errorf("only %.1f%% of the books' links found", share*100)
	}
	if share := float64(more) / float64(links); share > 0.06 {
		t.Errorf("%.1f%% links the books don't have", share*100)
	}
}

// meaning is text with its links as the entries they open, to compare
// texts whose tags are written differently.
func meaning(c *catalog.Catalog, s string) string {
	var b strings.Builder
	for _, seg := range markup.Parse(s) {
		switch x := seg.(type) {
		case markup.Text:
			b.WriteString(string(x))
		case markup.Tag:
			l, ok := x.Link()
			switch {
			case ok && l.Ref.Kind == model.KindMonster:
				id, _ := c.Resolve(l.Ref)
				row := c.Entity(id).Row
				b.WriteString("<" + row.Name + "|" + row.Source + "|" + l.Display + ">")
			case x.Name == "dice":
				b.WriteString(markup.Plain("{@dice " + x.Text + "}"))
			default:
				b.WriteString("{" + x.Name + " " + x.Text + "}")
			}
		}
	}
	return b.String()
}

// T91 acceptance: editing a copy of a book's table changes nothing but
// what's typed. Every table's rows come back from the text they're edited
// as, with the same links.
func TestRowsTextBooks(t *testing.T) {
	env := envFrom(t, packsDir(t))
	rows, bad, tags := 0, 0, 0
	eachTable(t, env, func(b *body.EncounterTable, n *encounter.Names) {
		var plain []string
		for _, r := range b.Rows {
			plain = append(plain, n.Plain(r.Text)...)
		}
		text := n.RowsText(b.Rows, plain)
		tags += strings.Count(text, "{@creature")
		got := n.ReadRows(text, b.Dice)
		if len(got.Rows) != len(b.Rows) || len(got.Orphans) > 0 {
			t.Errorf("%s: %d rows, want %d", b.Name, len(got.Rows), len(b.Rows))
			return
		}
		for i, r := range got.Rows {
			rows++
			w := b.Rows[i]
			if r.Min != w.Min || r.Max != w.Max || meaning(env.Catalog, r.Text) != meaning(env.Catalog, w.Text) || markup.Plain(r.Attitude) != markup.Plain(w.Attitude) {
				bad++
				t.Errorf("%s %d:\n got %s | %s\nwant %s | %s", b.Name, w.Min, r.Text, r.Attitude, w.Text, w.Attitude)
			}
		}
		if again := n.RowsText(got.Rows, got.Unlinked); again != n.RowsText(n.ReadRows(again, b.Dice).Rows, got.Unlinked) {
			t.Errorf("%s: reading it again changes it", b.Name)
		}
	})
	t.Logf("%d rows, %d changed; %d monsters need their tags", rows, bad, tags)
}

func BenchmarkTableRead(b *testing.B) {
	env := envFrom(b, packsDir(b))
	var biggest *body.EncounterTable
	var names *encounter.Names
	eachTable(b, env, func(t *body.EncounterTable, n *encounter.Names) {
		if biggest == nil || len(t.Rows) > len(biggest.Rows) {
			biggest, names = t, n
		}
	})
	text := names.RowsText(biggest.Rows, nil)
	b.Logf("%s: %d rows", biggest.Name, len(biggest.Rows))
	b.Run("key", func(b *testing.B) {
		for b.Loop() {
			names.ReadRows(text, biggest.Dice)
			names.Check(biggest)
		}
	})
	b.Run("paste", func(b *testing.B) { // read for the first time
		for b.Loop() {
			b.StopTimer()
			names := encounter.NewNames(env.Catalog, "Mine", model.EditionClassic)
			b.StartTimer()
			names.ReadRows(text, biggest.Dice)
			names.Check(biggest)
		}
	})
	b.Run("names", func(b *testing.B) {
		for b.Loop() {
			encounter.NewNames(env.Catalog, "Mine", model.EditionClassic)
		}
	})
}

// campTable reads a table from encounterDir's homebrew pack.
func campTable(t *testing.T, dir, name string) (body.EncounterTable, bool) {
	t.Helper()
	p, err := store.Open(filepath.Join(dir, "Camp.pack"))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(model.Ref{Kind: model.KindEncounterTable, Name: name, Source: "Camp"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return body.EncounterTable{}, false
	}
	return *e.Body.(*body.EncounterTable), true
}

// aPDF is a table as copied from one: wrapped lines, ligatures, a
// misspelling.
const aPDF = "d100 Encounter\r\n01–05 1d4 giant boars rooting in the\r\nmud with 2 wolves\r\n06–40 3d6 gob-\r\nlins and a goblin boss\r\n" +
	"41–60 2 ﬁre giants on guard\r\n61–99 1d4 gobblins\r\n00 A hundred quibbits"

// T91 acceptance: a d100 table pasted from a PDF lands in the right rows
// with its monsters linked; a misspelt one is pointed out, and it saves.
func TestNewTablePasted(t *testing.T) {
	dir := encounterDir(t)
	a := appFrom(envFrom(t, dir), 170, 50)
	reloadable(a)
	typeKeys(a, ":new table", "enter")
	setField(t, a, "Name", "Boggy Woods")
	setField(t, a, "From level", "1")
	setField(t, a, "To level", "4")
	field(t, a, "Rows")
	screenHas(t, screen(a), "New table · Boggy Woods · Camp", "enter adds one")
	a.Update(tea.PasteMsg{Content: aPDF})
	scr := screen(a)
	screenHas(t, scr, "Monsters linked", "Giant Boar MM'25 · 1–5", `no monster "gobblins" (Goblin?)`, "check the rows for 61–99, 100",
		`no monster "quibbits"`)
	ctrlS(a)
	screenHas(t, screen(a), "Boggy Woods", "1d4 [giant boars] rooting in the mud with 2 [wolves]")
	b, ok := campTable(t, dir, "Boggy Woods")
	if !ok {
		t.Fatalf("not saved:\n%s", screen(a))
	}
	var got []string
	for _, r := range b.Rows {
		got = append(got, strings.TrimSpace(r.Text))
	}
	want := []string{
		"{@dice 1d4} {@creature Giant Boar|XMM|giant boars} rooting in the mud with 2 {@creature Wolf|XMM|wolves}",
		"{@dice 3d6} {@creature Goblin|MM|goblins} and a {@creature goblin boss|XMM}", // 2024 has no plain Goblin
		"2 {@creature Fire Giant|XMM|fire giants} on guard",
		"{@dice 1d4} gobblins",
		"A hundred quibbits",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if b.Rows[4].Min != 100 || b.Dice != "d100" || b.LevelMax != 4 {
		t.Errorf("%+v", b)
	}
	// The table's row becomes an encounter, like a book's (T90).
	typeKeys(a, "enter", "a")
	screenHas(t, screen(a), "New encounter", "Giant Boar")
}

// A table typed in row by row, like a monster's actions: no syntax, and the
// monsters are linked.
func TestNewTableTyped(t *testing.T) {
	dir := encounterDir(t)
	a := appFrom(envFrom(t, dir), 130, 40)
	reloadable(a)
	typeKeys(a, ":new table", "enter")
	setField(t, a, "Name", "Road")
	setField(t, a, "Dice", "d8")
	field(t, a, "Rows")
	typeKeys(a, "enter", "-3", "enter", "1d4 gaint owls", "enter")
	screenHas(t, screen(a), "Roll", "1–3", "Result", `no monster "gaint owls" (Giant Owl?)`, "no row for 4–8")
	typeKeys(a, "x", "enter", `2 owlbears near a \goblin's hat`, "enter", "o", "-8", "enter", "A wolf", "enter")
	scr := screen(a)
	screenHas(t, scr, `2 owlbears near a \goblin's hat`, "4–8", "Owlbear MM'25 · 1–3", "Wolf MM'25 · 4–8")
	if strings.Contains(scr, "Goblin MM") || strings.Contains(scr, "?") && strings.Contains(scr, "check the row") {
		t.Errorf("the goblin isn't text:\n%s", scr)
	}
	ctrlS(a)
	b, ok := campTable(t, dir, "Road")
	if !ok {
		t.Fatalf("not saved:\n%s", screen(a))
	}
	if len(b.Rows) != 2 || b.Rows[0].Text != "2 {@creature Owlbear|XMM|owlbears} near a goblin's hat" || b.Rows[1].Min != 4 || b.Rows[1].Max != 8 ||
		!slices.Equal(b.Unlinked, []string{"goblin"}) {
		t.Errorf("%+v", b)
	}
}

// T91 acceptance: a copy of XGE's Forest table can be changed and saved in
// your pack, with only the changed row different and XGE's untouched.
func TestOwnForestTable(t *testing.T) {
	dir := encounterDir(t)
	env := envFrom(t, dir)
	forest := model.Ref{Kind: model.KindEncounterTable, Name: "Forest Encounters (Levels 1–4)", Source: "XGE"}
	id, ok := env.Catalog.Resolve(forest)
	if !ok {
		t.Fatal("no Forest table")
	}
	var book body.EncounterTable
	if err := env.Catalog.Body(id, &book); err != nil {
		t.Fatal(err)
	}
	a := appFrom(env, 170, 50)
	reloadable(a)
	a.Update(tui.OpenMsg{Context: "tables", Ref: &forest})
	ctrlE(a)
	screenHas(t, screen(a), "Make your own version")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Your version of table", "84")
	if scr := screen(a); strings.Contains(scr, "check the row") || strings.Contains(scr, "more monsters linked") { // "web cocoons": the book's words aren't in doubt
		t.Errorf("a copy doubts the book:\n%s", screen(a))
	}
	field(t, a, "Rows")
	typeKeys(a, "enter", "j", "enter") // the first row's result
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "3 owlbears", "enter")
	ctrlS(a)
	screenHas(t, screen(a), "3 [owlbears]")
	mine, ok := campTable(t, dir, forest.Name)
	if !ok {
		t.Fatalf("not saved:\n%s", screen(a))
	}
	if len(mine.Rows) != len(book.Rows) || mine.Rows[0].Text != "3 {@creature Owlbear|MM|owlbears}" {
		t.Fatalf("%d rows, the first %+v", len(mine.Rows), mine.Rows[0])
	}
	for i, r := range mine.Rows[1:] {
		if w := book.Rows[i+1]; r.Min != w.Min || r.Max != w.Max || meaning(env.Catalog, r.Text) != meaning(env.Catalog, w.Text) {
			t.Errorf("%d changed:\n got %s\nwant %s", w.Min, r.Text, w.Text)
		}
	}
	// The book's is the other printing, as it was.
	p, err := pack.Open(filepath.Join(dir, "XGE.pack"))
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	var again body.EncounterTable
	if err := env.Catalog.Body(id, &again); err != nil || again.Rows[0] != book.Rows[0] {
		t.Errorf("XGE's changed: %+v, %v", again.Rows[0], err)
	}
}

// Monsters added to the packs after a table was written link when it's
// edited again; words held back don't.
func TestTableLinksLater(t *testing.T) {
	env := envFrom(t, encounterDir(t))
	n := encounter.NewNames(env.Catalog, "Camp", model.EditionOne)
	rows := []body.EncounterRow{{Min: 1, Max: 1, Text: "2 owlbears on guard near a wolf"}}
	text := n.RowsText(rows, []string{"wolf"})
	if text != "1 | 2 owlbears on guard near a \\wolf\n" {
		t.Errorf("%q", text)
	}
	got := n.ReadRows(text, "d4")
	if got.Rows[0].Text != "2 {@creature Owlbear|XMM|owlbears} on guard near a wolf" || !slices.Equal(got.Unlinked, []string{"wolf"}) {
		t.Errorf("%+v", got)
	}
	tb := &body.EncounterTable{Rows: rows, Unlinked: []string{"wolf"}}
	if more := n.Relink(tb); more != 1 || tb.Rows[0].Text != got.Rows[0].Text || n.Relink(tb) != 0 {
		t.Errorf("relinked %d: %+v", more, tb.Rows)
	}
}

// Pasted text goes into a one-line field or a filter as one line, and
// nowhere on a screen that isn't taking text.
func TestPasteLine(t *testing.T) {
	a, _ := newTables(t, 130, 40)
	before := screen(a)
	a.Update(tea.PasteMsg{Content: "q\n"})
	if screen(a) != before {
		t.Error("a paste on a list did something")
	}
	typeKeys(a, "/")
	a.Update(tea.PasteMsg{Content: "for\r\nest"})
	screenHas(t, screen(a), "for est")
}
