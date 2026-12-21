package contexts

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// eachLoot calls f with every loot table of the books and the items' names
// as its editor would read them.
func eachLoot(tb testing.TB, env *Env, f func(t *body.LootTable, n *encounter.Names)) {
	names := map[model.Edition]*encounter.Names{}
	for i := range env.Catalog.Entities {
		id := catalog.EntityID(i)
		if env.Catalog.Entity(id).Row.Kind != model.KindLootTable {
			continue
		}
		var b body.LootTable
		if err := env.Catalog.Body(id, &b); err != nil {
			tb.Fatal(err)
		}
		ed := env.edition(id)
		if names[ed] == nil {
			names[ed] = encounter.NewItemNames(env.Catalog, "Mine", ed)
		}
		f(&b, names[ed])
	}
}

var itemOrDice = regexp.MustCompile(`\{@(item|lootTable|dice) [^{}]*\}`)

// How well items are found in plain text, against the books' own links.
// Going down means the reader got worse.
func TestLinkLootBooks(t *testing.T) {
	env := envFrom(t, packsDir(t))
	links, found := 0, 0
	rows, more, doubts := map[bool]int{}, map[bool]int{}, 0
	eachLoot(t, env, func(b *body.LootTable, n *encounter.Names) {
		magic := b.Group == "magic items" || b.Group == "hoard"
		for _, r := range b.Rows {
			rows[magic]++
			want := map[string]int{}
			for _, l := range n.Monsters(r.Text) {
				want[strings.ToLower(l.Display)]++
				links++
			}
			plain := itemOrDice.ReplaceAllStringFunc(r.Text, markup.Plain)
			linked, _ := n.Link(plain)
			for _, l := range n.Monsters(linked) {
				if d := strings.ToLower(l.Display); want[d] > 0 {
					want[d]--
					found++
				} else {
					more[magic]++
				}
			}
			for _, u := range n.Unknown(linked) {
				doubts++
				t.Logf("DOUBT %s: %v <- %s", b.Name, u, plain)
			}
		}
	})
	t.Logf("%d of %d links found, %v more in %v rows, %d doubts", found, links, more, rows, doubts)
	if share := float64(found) / float64(links); share < 0.92 { // the rest are mostly lists: "(air, earth, fire, or water)"
		t.Errorf("only %.1f%% of the books' links found", share*100)
	}
	for magic, most := range map[bool]float64{true: 0.03, false: 0.08} { // trinkets are full of ordinary things
		if share := float64(more[magic]) / float64(rows[magic]); share > most {
			t.Errorf("magic %v: %.1f%% of rows have links the books don't", magic, share*100)
		}
	}
	if doubts > 5 {
		t.Errorf("%d of the books' own rows are doubted", doubts)
	}
}

// encounterRows are a loot table's rows as the reader has them.
func encounterRows(rows []body.LootRow) []body.EncounterRow {
	var out []body.EncounterRow
	for _, r := range rows {
		out = append(out, body.EncounterRow{Min: r.Min, Max: r.Max, Text: r.Text})
	}
	return out
}

// itemMeaning is meaning, for items and loot tables.
func itemMeaning(c *catalog.Catalog, s string) string {
	var b strings.Builder
	for _, seg := range markup.Parse(s) {
		switch x := seg.(type) {
		case markup.Text:
			b.WriteString(string(x))
		case markup.Tag:
			l, ok := x.Link()
			switch {
			case ok && (l.Ref.Kind == model.KindItem || l.Ref.Kind == model.KindLootTable):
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

// Every book's loot table comes back from the text it's edited as, with the
// same links.
func TestLootTextBooks(t *testing.T) {
	env := envFrom(t, packsDir(t))
	rows, tags := 0, 0
	eachLoot(t, env, func(b *body.LootTable, n *encounter.Names) {
		var plain []string
		book := encounterRows(b.Rows)
		for _, r := range book {
			plain = append(plain, n.Plain(r.Text)...)
		}
		text := n.RowsText(book, plain)
		tags += strings.Count(text, "{@item") + strings.Count(text, "{@lootTable") + strings.Count(text, "{@dice")
		got := n.ReadRows(text, b.Dice)
		if len(got.Rows) != len(book) || len(got.Orphans) > 0 {
			t.Errorf("%s: %d rows, want %d", b.Name, len(got.Rows), len(book))
			return
		}
		for i, r := range got.Rows {
			rows++
			if w := book[i]; r.Min != w.Min || r.Max != w.Max || itemMeaning(env.Catalog, r.Text) != itemMeaning(env.Catalog, w.Text) {
				t.Errorf("%s %d:\n got %s\nwant %s", b.Name, w.Min, r.Text, w.Text)
			}
		}
	})
	t.Logf("%d rows; %d links and dice need their tags", rows, tags)
}

// T97 acceptance: linking items stays in the latency budget with every book
// loaded.
func BenchmarkLootRead(b *testing.B) {
	env := envFrom(b, packsDir(b))
	var biggest *body.EncounterTable
	var names *encounter.Names
	eachLoot(b, env, func(t *body.LootTable, n *encounter.Names) {
		if biggest == nil || len(t.Rows) > len(biggest.Rows) {
			biggest, names = &body.EncounterTable{Name: t.Name, Dice: t.Dice, Rows: encounterRows(t.Rows)}, n
		}
	})
	text := names.RowsText(biggest.Rows, nil)
	b.Logf("%s: %d rows", biggest.Name, len(biggest.Rows))
	b.Run("key", func(b *testing.B) { // one row's text changes, and the table is looked over
		i := 0
		for b.Loop() {
			i++
			biggest.Rows[0].Text, _ = names.ReadText("A " + strconv.Itoa(i) + " rusty longswrod and 2 potions of haeling in a gaint's bag")
			names.Check(biggest)
		}
	})
	b.Run("paste", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			names := encounter.NewItemNames(env.Catalog, "Mine", model.EditionClassic)
			b.StartTimer()
			names.ReadRows(text, biggest.Dice)
			names.Check(biggest)
		}
	})
	b.Run("names", func(b *testing.B) {
		for b.Loop() {
			encounter.NewItemNames(env.Catalog, "Mine", model.EditionClassic)
		}
	})
}

// campLoot reads a loot table from encounterDir's homebrew pack.
func campLoot(t *testing.T, dir, name string) body.LootTable {
	t.Helper()
	p, err := store.Open(filepath.Join(dir, "Camp.pack"))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(model.Ref{Kind: model.KindLootTable, Name: name, Source: "Camp"})
	if err != nil || !ok {
		t.Fatalf("%s isn't saved (%v)", name, err)
	}
	return *e.Body.(*body.LootTable)
}

// T97 acceptance: a five-row table with three items, typed in, has rows
// whose items link to their cards.
func TestNewLootTyped(t *testing.T) {
	dir := encounterDir(t)
	a := appFrom(envFrom(t, dir), 150, 60)
	reloadable(a)
	typeKeys(a, ":new loot", "enter")
	setField(t, a, "Name", "Bandit Chest")
	setField(t, a, "From challenge", "1")
	setField(t, a, "To challenge", "4")
	setField(t, a, "Dice", "d6")
	field(t, a, "Every time")
	typeKeys(a, "enter", "2d6 x 10 gp and a dagger", "esc")
	field(t, a, "Rows")
	typeKeys(a, "enter", "enter", "A bag of holding", "enter",
		"o", "enter", "1d4 potions of haeling", "enter")
	screenHas(t, screen(a), `no item "potions of haeling" (Potion of Healing?)`, "no row for 3–6")
	typeKeys(a, "x", "enter", "1d4 potions of healing", "enter",
		"o", "enter", "Roll twice on Table B", "enter",
		"o", "enter", `A +1 longsword and a \shield`, "enter",
		"o", "-6", "enter", "Nothing but a map of the hills", "enter")
	scr := screen(a)
	screenHas(t, scr, "New loot table · Bandit Chest · Camp", "Items linked", "Bag of Holding DMG'24 · 1", "Potion of Healing", "Magic Item Table B DMG'14 · 3",
		"+1 Longsword DMG'24 · 4", "Dagger PHB'24 · every time")
	if strings.Contains(scr, "no item") || strings.Contains(scr, "no row for") {
		t.Errorf("doubts:\n%s", scr)
	}
	ctrlS(a)
	b := campLoot(t, dir, "Bandit Chest")
	var got []string
	for _, r := range b.Rows {
		got = append(got, strconv.Itoa(r.Min)+"-"+strconv.Itoa(r.Max)+" "+r.Text)
	}
	want := []string{"1-1 A {@item bag of holding|XDMG}", "2-2 {@dice 1d4} {@item Potion of Healing|XDMG|potions of healing}",
		"3-3 Roll twice on {@lootTable Magic Item Table B|DMG|Table B}", "4-4 A {@item +1 longsword|XDMG} and a shield", "5-6 Nothing but a map of the hills"}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(b.Always, []string{"{@dice 2d6 × 10} gp and a {@item dagger|XPHB}"}) || !slices.Equal(b.Unlinked, []string{"shield"}) {
		t.Errorf("always %q, unlinked %q", b.Always, b.Unlinked)
	}
	// In :loot, its rows open the items' cards.
	scr = screen(a)
	screenHas(t, scr, " loot", "Bandit Chest", "d6 · challenge 1–4 · other")
	l := a.Context().(*Loot)
	l.SetFilter("bandit chest cr:2")
	a.Update(tui.FocusPaneMsg("table"))
	keysR(a, "1")
	screenHas(t, screen(a), " Bag of Holding  DMG'24")
	// Opened again, it's as it was typed.
	ctrlE(a)
	screenHas(t, screen(a), "Edit loot table · Bandit Chest", "A bag of holding", `A +1 longsword and a \shield`)
	if strings.Contains(screen(a), "more items linked") {
		t.Errorf("relinked:\n%s", screen(a))
	}
}

// T97 acceptance: your version of Magic Item Table A takes the book's place
// in :loot and in links, changed only where you changed it.
func TestOwnTableA(t *testing.T) {
	dir := encounterDir(t)
	env := envFrom(t, dir)
	ref := model.Ref{Kind: model.KindLootTable, Name: "Magic Item Table A", Source: "DMG"}
	id, ok := env.Catalog.Resolve(ref)
	if !ok {
		t.Skip("the packs have no loot tables; run make packs")
	}
	var book body.LootTable
	if err := env.Catalog.Body(id, &book); err != nil {
		t.Fatal(err)
	}
	a := appFrom(env, 170, 50)
	reloadable(a)
	a.Update(tui.OpenMsg{Context: "loot", Ref: &ref})
	ctrlE(a)
	typeKeys(a, "enter") // your own version
	screenHas(t, screen(a), "Your version of loot table")
	if scr := screen(a); strings.Contains(scr, "check the row") || strings.Contains(scr, "no item") || strings.Contains(scr, "more items linked") {
		t.Errorf("a copy doubts the book:\n%s", scr)
	}
	field(t, a, "Rows")
	typeKeys(a, "enter", "j", "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "2 bags of holding", "enter")
	ctrlS(a)
	mine := campLoot(t, dir, ref.Name)
	if len(mine.Rows) != len(book.Rows) || !strings.HasPrefix(mine.Rows[0].Text, "2 {@item Bag of Holding|DMG") {
		t.Fatalf("%+v", mine.Rows)
	}
	for i, r := range mine.Rows[1:] {
		if w := book.Rows[i+1]; r.Min != w.Min || r.Max != w.Max || itemMeaning(env.Catalog, r.Text) != itemMeaning(env.Catalog, w.Text) {
			t.Errorf("%d changed:\n got %s\nwant %s", w.Min, r.Text, w.Text)
		}
	}
	// A hoard's link, to the DMG's, opens yours; the list has it once.
	follow(a, ref)
	screenHas(t, screen(a), "2 [bags of holding]")
	l := a.Context().(*Loot)
	if names := lootNames(l, "magic item table a"); len(names) == 0 || names[0] != "Magic Item Table A|Camp" || slices.Contains(names, "Magic Item Table A|DMG") {
		t.Errorf("listed: %v", names)
	}
}

// A whole loot table pasted from a page, and edited as text.
func TestNewLootPasted(t *testing.T) {
	dir := encounterDir(t)
	a := appFrom(envFrom(t, dir), 150, 50)
	reloadable(a)
	typeKeys(a, ":new loot", "enter")
	setField(t, a, "Name", "Crypt")
	field(t, a, "Rows")
	a.Update(tea.PasteMsg{Content: "d20 Treasure\r\n1–10 3d6 × 10 sp\r\n11–19 A potion of\r\nhealing and 2 torches\r\n20 Spell scroll (1st\r\nlevel)"})
	ctrlS(a)
	b := campLoot(t, dir, "Crypt")
	if len(b.Rows) != 3 || b.Dice != "d20" || b.Rows[0].Text != "{@dice 3d6 × 10} sp" ||
		b.Rows[1].Text != "A {@item potion of healing|XDMG} and 2 {@item Torch|XPHB|torches}" || !strings.HasPrefix(b.Rows[2].Text, "{@item Spell ") {
		t.Errorf("%s %+v", b.Dice, b.Rows)
	}
}
