package contexts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
	"tntui/internal/tui"
)

func ctrlS(a *tui.App) { typeKeysMsg(a, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) }

// typeKeysMsg sends one key message, following its commands as typeKeys
// does.
func typeKeysMsg(a *tui.App, k tea.KeyPressMsg) {
	var send func(m tea.Msg, depth int)
	send = func(m tea.Msg, depth int) {
		_, cmd := a.Update(m)
		if cmd == nil || depth > 12 {
			return
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					if m := c(); m != nil {
						send(m, depth+1)
					}
				}
			}
			return
		}
		if msg != nil {
			send(msg, depth+1)
		}
	}
	send(k, 0)
}

// field moves the editor's cursor to the row labelled label.
func field(t *testing.T, a *tui.App, label string) {
	t.Helper()
	typeKeys(a, "g")
	for range 200 {
		if strings.HasPrefix(currentRow(a), label) {
			return
		}
		typeKeys(a, "j")
	}
	t.Fatalf("no field %q:\n%s", label, screen(a))
}

// currentRow is the text after the first ▸ on screen: the selected
// form row or picker item.
func currentRow(a *tui.App) string {
	for _, l := range strings.Split(screen(a), "\n") {
		if _, after, ok := strings.Cut(l, "▸ "); ok {
			before, _, _ := strings.Cut(after, "│")
			return strings.TrimSpace(before)
		}
	}
	return ""
}

// setField types a new value into a text field.
func setField(t *testing.T, a *tui.App, label, value string) {
	t.Helper()
	field(t, a, label)
	typeKeys(a, "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, value, "enter")
}

// T69 acceptance: create a pack and a spell in it, save; the spell is in
// :spells with its columns and filters, and its card links.
func TestEditorNewPackAndSpell(t *testing.T) {
	dir := brewDir(t)
	a := appFrom(envFrom(t, dir), 160, 50)
	reloadable(a)
	typeKeys(a, ":new pack", "enter")
	screenHas(t, screen(a), "New homebrew pack", "Name", "ID", "Rules", "2024 rules")
	setField(t, a, "Name", "Tome of Tests")
	setField(t, a, "ID", "Brew") // taken
	screenHas(t, screen(a), "⚠")
	ctrlS(a)
	if _, err := os.Stat(filepath.Join(dir, "TT.pack")); err == nil {
		t.Fatal("saved with a problem")
	}
	setField(t, a, "ID", "TT")
	ctrlS(a)
	r, err := pack.Open(filepath.Join(dir, "TT.pack"))
	if err != nil {
		t.Fatalf("no pack: %v\n%s", err, screen(a))
	}
	m, err := r.Manifest()
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !m.Homebrew() || m.IsLocked() || m.Name != "Tome of Tests" {
		t.Errorf("manifest %+v", m)
	}
	screenHas(t, screen(a), "created Tome of Tests")

	// Two homebrew packs: a picker, with the one just created first.
	typeKeys(a, ":new spell", "enter")
	screenHas(t, screen(a), "New spell in which pack?", "Tome of Tests (TT)")
	if cur := currentRow(a); !strings.Contains(cur, "Tome of Tests") {
		t.Errorf("picker starts at %q", cur)
	}
	typeKeys(a, "enter")
	scr := screen(a)
	screenHas(t, scr, "New spell · New Spell · TT", "Level", "School", "Preview")
	setField(t, a, "Name", "Zap of Testing")
	setField(t, a, "Level", "3")
	field(t, a, "School")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Evocation")
	for range 10 {
		if strings.Contains(currentRow(a), "Evocation") {
			break
		}
		typeKeys(a, "j")
	}
	typeKeys(a, "enter")
	scr = screen(a)
	screenHas(t, scr, "Level 3 Evocation") // the live preview
	ctrlS(a)
	scr = screen(a)
	if got := detailTitle(scr); got != "Zap of Testing" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	row := listRow(scr, "Zap of Testing")
	if !strings.Contains(row, "3") || !strings.Contains(row, "Evoc") {
		t.Errorf("list row %q", row)
	}
	typeKeys(a, "esc", "/zap", "enter")
	screenHas(t, screen(a), "Zap of Testing")
	// A link to it, as {@spell Zap of Testing|TT} makes, leads to it.
	typeKeys(a, ":mon", "enter", "/goblin queen", "enter")
	follow(a, spellRef("Zap of Testing", "TT"))
	if got := detailTitle(screen(a)); got != "Zap of Testing" {
		t.Errorf("link led to %q:\n%s", got, screen(a))
	}
}

// newSpellIn creates a homebrew spell through the editor, in brewDir's
// only homebrew pack, and saves it.
func newSpellIn(t *testing.T, a *tui.App, name string) {
	t.Helper()
	typeKeys(a, ":new spell", "enter")
	setField(t, a, "Name", name)
	ctrlS(a)
	if got := detailTitle(screen(a)); got != name {
		t.Fatalf("after save, showing %q:\n%s", got, screen(a))
	}
}

// ctrlE presses Ctrl-e, which edits the card shown (T78).
func ctrlE(a *tui.App) { typeKeysMsg(a, tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}) }

// T69 acceptance: Ctrl-e on an unlocked card edits it; saving updates the
// card in place, renames included.
func TestEditorEditsCard(t *testing.T) {
	dir := brewDir(t)
	a := appFrom(envFrom(t, dir), 160, 50)
	reloadable(a)
	newSpellIn(t, a, "Zap of Testing") // only one homebrew pack: no picker
	screenHas(t, screen(a), "Level 1 Evocation", "What the spell does.")
	typeKeys(a, "i") // no longer the edit key
	if strings.Contains(screen(a), "Edit spell") {
		t.Fatal("i opened the editor")
	}
	ctrlE(a)
	screenHas(t, screen(a), "Edit spell · Zap of Testing · Brew")
	setField(t, a, "Level", "4")
	setField(t, a, "Name", "Zap of Retesting")
	ctrlS(a)
	scr := screen(a)
	if got := detailTitle(scr); got != "Zap of Retesting" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	screenHas(t, scr, "Level 4")
	if strings.Contains(scr, "Zap of Testing") {
		t.Errorf("old name still shown:\n%s", scr)
	}
}

// T73 acceptance: Ctrl-e on a book's card makes your own version in a
// homebrew pack. It's one row in the list, the default of its versions, and
// what links open; :sources m puts the book's first again, and deleting
// yours brings the book's back.
func TestEditorBookVersion(t *testing.T) {
	env := envFrom(t, brewDir(t))
	var book model.Ref // the SRD's
	for i := range env.Catalog.Entities {
		if e := &env.Catalog.Entities[i]; e.Row.Name == "Goblin Warrior" {
			book = e.Row.Ref()
		}
	}
	a := appFrom(env, 160, 50)
	reloadable(a)
	typeKeys(a, "/goblin warrior", "enter")
	ctrlE(a)
	screenHas(t, screen(a), "Goblin Warrior is from", "Make your own version, or a new monster based on it?",
		"Your version, in Bob's Bestiary (Brew)", "A new monster based on it, in Bob's Bestiary (Brew)")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Your version of monster · Goblin Warrior · Brew")
	field(t, a, "Traits")
	typeKeys(a, "o", "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "Sneaky", "enter")
	ctrlS(a)
	scr := screen(a)
	if got := detailTitle(scr); got != "Goblin Warrior" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	screenHas(t, scr, "Sneaky.")
	rows := 0
	for _, l := range strings.Split(scr, "\n") {
		if strings.HasPrefix(l, "│Goblin Warrior ") {
			rows++
		}
	}
	if row := listRow(scr, "Goblin Warrior"); rows != 1 || !strings.Contains(row, "BB") || !strings.Contains(row, "⧉") {
		t.Errorf("%d rows; row %q:\n%s", rows, row, scr)
	}
	// A link to the book's goblin opens yours.
	typeKeys(a, ":spells", "enter")
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &book})
	if scr := screen(a); detailTitle(scr) != "Goblin Warrior" || !strings.Contains(scr, "Sneaky.") {
		t.Errorf("the link didn't open yours:\n%s", scr)
	}
	// Book versions first.
	typeKeys(a, ":sources", "enter")
	screenHas(t, screen(a), "my versions first")
	typeKeys(a, "m")
	screenHas(t, screen(a), "book versions first")
	typeKeys(a, "esc")
	if row := listRow(screen(a), "Goblin Warrior"); !strings.Contains(row, "SRD") {
		t.Errorf("the book's isn't first: %q", row)
	}
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &book}) // the card shown stays; a link opens the book's
	if scr := screen(a); strings.Contains(scr, "Sneaky.") {
		t.Errorf("the link opened yours:\n%s", scr)
	}
	ctrlE(a) // the book's card: yours is offered for editing (T81)
	screenHas(t, screen(a), "Edit your version, in Brew", "A new monster based on it, in Bob's Bestiary (Brew)")
	typeKeys(a, "esc")
	typeKeys(a, ":sources", "enter", "m", "esc")
	sendMsg(a, tui.OpenMsg{Context: "monsters", Ref: &book}) // yours again
	// Deleting yours.
	typeKeys(a, ":delete", "enter")
	screenHas(t, screen(a), "Delete Goblin Warrior from Bob's Bestiary (Brew)?", "version shows again")
	typeKeys(a, "y")
	scr = screen(a)
	if detailTitle(scr) != "Goblin Warrior" || strings.Contains(scr, "Sneaky.") {
		t.Errorf("after delete:\n%s", scr)
	}
}

// T73: the book's own entries can't be deleted.
func TestDeleteBookEntry(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 50)
	typeKeys(a, "/goblin warrior", "enter", ":delete", "enter")
	screenHas(t, screen(a), "only entries in unlocked homebrew packs can be deleted")
}

// T69 acceptance: invalid input shows on its field and blocks the save;
// esc asks before dropping changes.
func TestEditorProblemsBlockSave(t *testing.T) {
	dir := brewDir(t)
	a := appFrom(envFrom(t, dir), 160, 50)
	reloadable(a)
	before, _ := os.ReadFile(filepath.Join(dir, "Brew.pack"))
	typeKeys(a, ":new spell", "enter")
	setField(t, a, "Level", "12")
	setField(t, a, "Level", "x") // not a number: kept out of the body
	screenHas(t, screen(a), "isn't a whole number")
	typeKeys(a, "esc")
	field(t, a, "School")
	typeKeys(a, "x") // cleared: required
	scr := screen(a)
	lines := strings.Split(scr, "\n")
	for i, l := range lines {
		if strings.Contains(l, "▸ School") {
			if !strings.Contains(lines[i+1], "⚠") {
				t.Errorf("no problem under School:\n%s", scr)
			}
		}
	}
	if !strings.Contains(scr, "⚠") {
		t.Fatalf("no problems shown:\n%s", scr)
	}
	ctrlS(a)
	screenHas(t, screen(a), "not saved", "New spell · ")
	after, _ := os.ReadFile(filepath.Join(dir, "Brew.pack"))
	if string(before) != string(after) {
		t.Error("pack written despite problems")
	}
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Discard your changes? (y/n)")
	typeKeys(a, "n")
	screenHas(t, screen(a), "New spell · ")
	typeKeys(a, "esc", "y")
	if strings.Contains(screen(a), "New spell · ") {
		t.Errorf("still editing after discarding:\n%s", screen(a))
	}
}

// T70 acceptance: a spell's text and "At higher levels" are typed in the
// app, with the card previewed as they're typed, and saved.
func TestEditorTextAreas(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 50)
	reloadable(a)
	typeKeys(a, ":new spell", "enter")
	setField(t, a, "Name", "Glow")
	// T79: classes are picked from the loaded ones by searching.
	field(t, a, "Classes")
	typeKeys(a, "enter", "wiz", "enter")
	if row := currentRow(a); !strings.Contains(row, "Wizard") {
		t.Errorf("classes row %q", row)
	}
	field(t, a, "Text")
	typeKeys(a, "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}) // the whole (only) line
	typeKeys(a, "A soft light fills the room.")
	screenHas(t, screen(a), "esc done · ctrl+g markup help")
	if !strings.Contains(previewPane(screen(a)), "A soft light fills the room.") {
		t.Errorf("preview doesn't follow:\n%s", screen(a))
	}
	typeKeys(a, "esc")
	field(t, a, "At higher levels")
	typeKeys(a, "enter", "The light lasts an hour longer per slot level.", "esc")
	if !strings.Contains(previewPane(screen(a)), "The light lasts an hour longer") {
		t.Errorf("preview lacks higher levels:\n%s", screen(a))
	}
	ctrlS(a)
	scr := screen(a)
	if got := detailTitle(scr); got != "Glow" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	screenHas(t, scr, "A soft light fills the room.", "The light lasts an hour longer")
}

// previewPane is the right-hand pane's text.
func previewPane(scr string) string {
	var b strings.Builder
	for _, l := range strings.Split(scr, "\n") {
		if _, right, ok := strings.Cut(l, "││"); ok {
			b.WriteString(right + "\n")
		}
	}
	return b.String()
}

// T71 acceptance: a monster built from blank shows in :monsters with its
// CR and type columns, and filters find it.
func TestEditorNewMonster(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 60)
	reloadable(a)
	typeKeys(a, ":new monster", "enter")
	scr := screen(a)
	screenHas(t, scr, "New monster · New Monster · Brew", "Strength", "(+0)")
	field(t, a, "CR") // its note is further down than the screen shows at first
	screenHas(t, screen(a), "PB +2 · 100 XP")
	setField(t, a, "Name", "Bog Hag")
	setField(t, a, "Type", "fey")
	setField(t, a, "CR", "5")
	screenHas(t, screen(a), "PB +3 · 1800 XP")
	if !strings.Contains(previewPane(screen(a)), "Medium Fey, Neutral") {
		t.Errorf("preview:\n%s", screen(a))
	}
	// T79: actions are a list of named items; spells are picked from the
	// loaded ones.
	field(t, a, "Actions")
	typeKeys(a, "o", "enter") // a second action: its name
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "Hex Bolt", "enter", "j", "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "{@atkr r} +5, range 60 ft. {@h}10 ({@damage 3d6}) Psychic damage.", "esc")
	field(t, a, "Spellcasting")
	typeKeys(a, "o")
	field(t, a, "At will")
	typeKeys(a, "enter", "mage hand", "enter")
	pv := previewPane(screen(a))
	for _, want := range []string{"Slam.", "Hex Bolt.", "Psychic damage", "At will: [mage hand]"} {
		if !strings.Contains(pv, want) {
			t.Errorf("preview lacks %q:\n%s", want, screen(a))
		}
	}
	ctrlS(a)
	scr = screen(a)
	if got := detailTitle(scr); got != "Bog Hag" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	row := listRow(scr, "Bog Hag")
	if !strings.Contains(row, "5") || !strings.Contains(row, "fey") {
		t.Errorf("list row %q", row)
	}
	typeKeys(a, "esc", "/cr:5 type:fey", "enter")
	screenHas(t, screen(a), "Bog Hag")
	typeKeys(a, "esc", "/cr:4 type:fey", "enter")
	if strings.Contains(screen(a), "Bog Hag") {
		t.Error("cr:4 found the CR 5 hag")
	}
}

// T71: Ctrl-e on a homebrew monster edits it; saving updates the stat block.
func TestEditorEditsMonster(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 60)
	reloadable(a)
	typeKeys(a, "/goblin queen", "enter")
	ctrlE(a)
	screenHas(t, screen(a), "Edit monster · Goblin Queen · Brew")
	field(t, a, "Strength")
	typeKeys(a, "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "18", "enter")
	screenHas(t, screen(a), "(+4)")
	ctrlS(a)
	scr := screen(a)
	if got := detailTitle(scr); got != "Goblin Queen" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	screenHas(t, scr, "18", "+4", "The queen is regal.")
}

// T72 acceptance: an item and a feat made in the app show in their lists,
// with their columns and filters, and their derived lines follow.
func TestEditorNewItemAndFeat(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 60)
	reloadable(a)
	typeKeys(a, ":new item", "enter")
	screenHas(t, screen(a), "New item · New Item · Brew", "Wondrous Item, Uncommon")
	setField(t, a, "Name", "Ember Ring")
	field(t, a, "Types")
	typeKeys(a, "enter", "ring", "tab")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, "wondrous", "tab", "esc")
	field(t, a, "Rarity")
	typeKeys(a, "enter", "r", "enter") // a short list: r jumps to rare
	field(t, a, "Attunement")
	typeKeys(a, "enter", "req", "enter")
	if pv := previewPane(screen(a)); !strings.Contains(pv, "Ring, Rare (Requires Attunement)") {
		t.Errorf("preview:\n%s", screen(a))
	}
	ctrlS(a)
	scr := screen(a)
	if got := detailTitle(scr); got != "Ember Ring" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	if row := listRow(scr, "Ember Ring"); !strings.Contains(row, "rare") || !strings.Contains(row, "ring") {
		t.Errorf("list row %q", row)
	}
	typeKeys(a, "esc", "/rarity:rare attune:required ember", "enter")
	screenHas(t, screen(a), "Ember Ring")

	typeKeys(a, ":new feat", "enter")
	setField(t, a, "Name", "Quick Hands")
	setField(t, a, "Prerequisite summary", "Level 4+")
	if pv := previewPane(screen(a)); !strings.Contains(pv, "General Feat (Prerequisite: Level 4+)") {
		t.Errorf("preview:\n%s", screen(a))
	}
	ctrlS(a)
	scr = screen(a)
	if got := detailTitle(scr); got != "Quick Hands" {
		t.Fatalf("after save, showing %q:\n%s", got, scr)
	}
	if row := listRow(scr, "Quick Hands"); !strings.Contains(row, "general") || !strings.Contains(row, "Level 4+") {
		t.Errorf("list row %q", row)
	}
}

// T74 acceptance: tag two monsters and a spell curse; #curse finds them in
// their contexts, after the saves' reloads, and the filter pane lists it.
func TestEditorTags(t *testing.T) {
	a := appFrom(envFrom(t, brewDir(t)), 160, 50)
	reloadable(a)
	typeKeys(a, "/goblin queen", "enter")
	ctrlE(a)
	field(t, a, "Tags")
	typeKeys(a, "enter", "curse", "enter", "esc") // a new tag: the + line, then done
	if row := currentRow(a); !strings.Contains(row, "curse") {
		t.Errorf("tags row %q", row)
	}
	ctrlS(a)
	typeKeys(a, ":new monster", "enter")
	setField(t, a, "Name", "Hex Hag")
	field(t, a, "Tags")
	typeKeys(a, "enter", "cur", "enter") // the tag in use, found by search
	ctrlS(a)
	typeKeys(a, ":new spell", "enter")
	setField(t, a, "Name", "Wither")
	field(t, a, "Tags")
	typeKeys(a, "enter", "cur", "enter")
	ctrlS(a)

	typeKeys(a, ":monsters", "enter", "esc", "/#curse", "enter")
	scr := screen(a)
	screenHas(t, scr, "Goblin Queen", "Hex Hag", "Tags #curse")
	if listRow(scr, "Goblin Warrior") != "" {
		t.Errorf("#curse found an untagged monster:\n%s", scr)
	}
	typeKeys(a, ":spells", "enter", "esc", "/#curse", "enter")
	scr = screen(a)
	screenHas(t, scr, "Wither")
	if listRow(scr, "Fireball") != "" {
		t.Errorf("#curse found an untagged spell:\n%s", scr)
	}
	typeKeys(a, ":monsters", "enter", "esc", "/-#curse goblin", "enter")
	if scr := screen(a); listRow(scr, "Goblin Queen") != "" || listRow(scr, "Goblin Warrior") == "" {
		t.Errorf("-#curse:\n%s", scr)
	}
}

// TestEditorCopy: :copy makes a new entry based on another, not linked to
// it (T81).
func TestEditorCopy(t *testing.T) {
	env := envFrom(t, brewDir(t))
	a := appFrom(env, 160, 50)
	reloadable(a)
	typeKeys(a, "/goblin warrior", "enter")
	typeKeys(a, ":copy", "enter")
	screenHas(t, screen(a), "New monster · Goblin Warrior (copy) · Brew (based on")
	setField(t, a, "Name", "Grik")
	ctrlS(a)
	scr := screen(a)
	if detailTitle(scr) != "Grik" {
		t.Fatalf("after save, showing %q:\n%s", detailTitle(scr), scr)
	}
	// Two rows: the book's goblin is its own, not a version of Grik's.
	find(a, "goblin warrior")
	scr = screen(a)
	if row := listRow(scr, "Goblin Warrior"); strings.Contains(row, "BB") || strings.Contains(row, "⧉") {
		t.Errorf("the book's goblin changed: %q\n%s", row, scr)
	}
	if detailTitle(scr) != "Goblin Warrior" {
		t.Errorf("showing %q", detailTitle(scr))
	}
	find(a, "grik")
	if row := listRow(screen(a), "Grik"); !strings.Contains(row, "BB") || strings.Contains(row, "⧉") {
		t.Errorf("Grik's row: %q", row)
	}
	// A copy of the book's twice, the first left as named: "(copy 2)".
	find(a, "goblin warrior")
	typeKeys(a, ":copy", "enter")
	ctrlS(a)
	find(a, "goblin warrior")
	typeKeys(a, ":copy", "enter")
	screenHas(t, screen(a), "Goblin Warrior (copy 2)")
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Discard your changes?")
	typeKeys(a, "y")
	// A copy of a homebrew entry.
	find(a, "goblin queen")
	typeKeys(a, ":copy", "enter")
	screenHas(t, screen(a), "New monster · Goblin Queen (copy) · Brew (based on")
}

// find searches the list afresh and opens the first match.
func find(a *tui.App, q string) {
	typeKeys(a, "esc", "/")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, q, "enter")
}

// T77 acceptance: a homebrew subclass for the Fighter shows under the
// Fighter in :classes, with its features at their levels.
func TestEditorSubclass(t *testing.T) {
	env := envFrom(t, brewDir(t))
	a := appFrom(env, 160, 50)
	reloadable(a)
	typeKeys(a, ":new subclass", "enter")
	setField(t, a, "Name", "Bog Knight")
	field(t, a, "Short name")
	if !strings.Contains(currentRow(a), "Bog Knight") {
		t.Errorf("the short name doesn't follow: %s", currentRow(a))
	}
	field(t, a, "Class")
	typeKeys(a, "enter", "fighter", "enter")
	screenHas(t, screen(a), "(Fighter: levels 3, 7, 10, 15, 18)")
	setNth(t, a, "Name", 2, "Mire Stride")
	setText(t, a, 1, "You ignore difficult terrain made of mud.")
	nth(t, a, "Level", 1)
	typeKeys(a, "o") // a second feature, at the Fighter's next subclass level
	nth(t, a, "Level", 2)
	if !strings.Contains(currentRow(a), "7") {
		t.Errorf("the new feature's level: %s", currentRow(a))
	}
	setNth(t, a, "Name", 3, "Bog Champion")
	setText(t, a, 2, "Creatures in mud have disadvantage against you.")
	ctrlS(a)
	scr := screen(a)
	screenHas(t, scr, "Bog Knight", "Mire Stride", "Bog Champion")
	if row := lineWith(scr, "Mire Stride"); !strings.Contains(row, " 3 ") {
		t.Errorf("Mire Stride isn't at level 3: %q", row)
	}
	if row := lineWith(scr, "Bog Champion"); !strings.Contains(row, " 7 ") {
		t.Errorf("Bog Champion isn't at level 7: %q", row)
	}
	// Ctrl-e in :classes edits the subclass chosen; a feature moves.
	ctrlE(a)
	screenHas(t, screen(a), "Edit subclass · Bog Knight · Brew")
	setNth(t, a, "Level", 2, "10")
	ctrlS(a)
	if row := lineWith(screen(a), "Bog Champion"); !strings.Contains(row, " 10 ") {
		t.Errorf("Bog Champion didn't move to level 10: %q", row)
	}
	p, err := store.Open(filepath.Join(env.Catalog.Dir(), "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	if n := p.Len(); n != 4 { // Goblin Queen, the subclass and its 2 features
		t.Errorf("%d entries in the pack", n)
	}
	// :delete takes its features with it.
	typeKeys(a, ":delete", "enter")
	screenHas(t, screen(a), "Delete Bog Knight from Bob's Bestiary (Brew)?")
	typeKeys(a, "y")
	if p, err = store.Open(filepath.Join(env.Catalog.Dir(), "Brew.pack")); err != nil || p.Len() != 1 {
		t.Errorf("after delete: %v, %d entries", err, p.Len())
	}
	// A new subclass based on the SRD's Champion, its features copied.
	champ := model.Ref{Kind: model.KindSubclass, Name: "Champion|Fighter|XPHB", Source: "SRD52"}
	sendMsg(a, tui.OpenMsg{Context: "classes", Ref: &champ})
	ctrlE(a)
	screenHas(t, screen(a), "Champion is from SRD5.2, a book.", "A new subclass based on it")
	typeKeys(a, "j", "enter")
	screenHas(t, screen(a), "New subclass · Champion (copy) · Brew (based on", "Improved Critical")
	ctrlS(a)
	scr = screen(a)
	screenHas(t, scr, "Champion (copy)")
	if row := lineWith(scr, "Additional Fighting Style"); !strings.Contains(row, " 7 ") {
		t.Errorf("the copy's level 7: %q\n%s", row, scr)
	}
}

// nth moves to the nth row (from 1) whose label is label.
func nth(t *testing.T, a *tui.App, label string, n int) {
	t.Helper()
	typeKeys(a, "g")
	seen := 0
	for range 300 {
		if r := currentRow(a); r == label || strings.HasPrefix(r, label+" ") {
			if seen++; seen == n {
				return
			}
		}
		typeKeys(a, "j")
	}
	t.Fatalf("no field %q #%d:\n%s", label, n, screen(a))
}

func setNth(t *testing.T, a *tui.App, label string, n int, value string) {
	t.Helper()
	nth(t, a, label, n)
	typeKeys(a, "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, value, "enter")
}

// setText replaces the nth feature text, a text area closed with esc.
func setText(t *testing.T, a *tui.App, n int, value string) {
	t.Helper()
	nth(t, a, "Text", n)
	typeKeys(a, "enter")
	typeKeysMsg(a, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	typeKeys(a, value, "esc")
}

// lineWith is the first screen line holding s.
func lineWith(scr, s string) string {
	for _, l := range strings.Split(scr, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}

// T82 acceptance: a homebrew class with a level table and two subclasses
// works like an official one in :classes.
func TestEditorClass(t *testing.T) {
	env := envFrom(t, brewDir(t))
	a := appFrom(env, 160, 50)
	reloadable(a)
	typeKeys(a, ":new class", "enter")
	setField(t, a, "Name", "Bog Warden")
	field(t, a, "Subclass title")
	if !strings.Contains(currentRow(a), "Bog Warden Subclass") {
		t.Errorf("the subclass title doesn't follow: %s", currentRow(a))
	}
	setField(t, a, "Hit die", "10")
	field(t, a, "Table columns")
	typeKeys(a, "o")
	field(t, a, "Columns")
	typeKeys(a, "o")
	setField(t, a, "Label", "Mud Points")
	setField(t, a, "Values", "2, 2, 3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 6, 6, 6, 9")
	setNth(t, a, "Name", 2, "Mud Sense")
	nth(t, a, "Level", 2)
	typeKeys(a, "o") // a third feature, a later subclass level
	setNth(t, a, "Name", 4, "Subclass Feature")
	setNth(t, a, "Level", 3, "7")
	nth(t, a, "Subclass level", 3)
	typeKeys(a, "enter")
	if !strings.Contains(currentRow(a), "yes") {
		typeKeys(a, "y", "enter")
	}
	if !strings.Contains(currentRow(a), "yes") {
		t.Fatalf("subclass level not set: %s\n%s", currentRow(a), screen(a))
	}
	ctrlS(a)
	scr := screen(a)
	screenHas(t, scr, "Bog Warden", "Mud Points", "Mud Sense", "Bog Warden Subclass")
	if row := lineWith(scr, " 20  +6"); !strings.Contains(row, "9") {
		t.Errorf("level 20's Mud Points: %q", row)
	}

	// Two subclasses, with features at the class's subclass levels.
	for _, sub := range []struct{ name, feat3, feat7 string }{
		{"Path of Reeds", "Reed Step", "Reed Wall"},
		{"Path of Peat", "Peat Fire", "Peat Smoke"},
	} {
		typeKeys(a, ":new subclass", "enter")
		setField(t, a, "Name", sub.name)
		field(t, a, "Class")
		typeKeys(a, "enter", "bog warden", "enter")
		screenHas(t, screen(a), "(Bog Warden: levels 3, 7)")
		setNth(t, a, "Name", 2, sub.feat3)
		nth(t, a, "Level", 1)
		typeKeys(a, "o")
		setNth(t, a, "Name", 3, sub.feat7)
		ctrlS(a)
	}
	scr = screen(a)
	screenHas(t, scr, "+ Path of Peat", "Peat Fire", "Mud Points")
	if row := lineWith(scr, "Peat Smoke"); !strings.Contains(row, "  7 ") {
		t.Errorf("Peat Smoke isn't at level 7: %q\n%s", row, scr)
	}
	if strings.Contains(scr, "Reed Step") {
		t.Errorf("the other subclass's features show:\n%s", scr)
	}

	// With "(class only)" chosen, Ctrl-e edits the class. Renamed, it
	// keeps its subclasses.
	for a.Focused() != "subclasses" && a.Focused() != "" {
		typeKeys(a, "esc") // back from the table
	}
	screenHas(t, screen(a), "Path of Reeds", "Path of Peat")
	typeKeys(a, "k", "k", "k")
	screenHas(t, screen(a), "Bog Warden · Bob's Bestiary ─")
	ctrlE(a)
	screenHas(t, screen(a), "Edit class · Bog Warden · Brew")
	setField(t, a, "Name", "Mire Warden")
	ctrlS(a)
	screenHas(t, screen(a), "Mire Warden", "Subclasses: Mire Warden Subclass")
	if strings.Contains(screen(a), "Bog Warden") {
		t.Errorf("the old name shows:\n%s", screen(a))
	}
	p, err := store.Open(filepath.Join(env.Catalog.Dir(), "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	// Goblin Queen; the class and 3 features; 2 subclasses with 2 each.
	if n := p.Len(); n != 1+4+6 {
		t.Errorf("%d entries in the pack", n)
	}
	for _, e := range p.Entities() {
		if e.Row.Kind == model.KindMonster {
			continue
		}
		if e.Row.Kind != model.KindClass && !strings.Contains(e.Row.RefName, "|Mire Warden|Brew") {
			t.Errorf("%s %s still names the old class", e.Row.Kind, e.Row.RefName)
		}
	}

	// A new class based on the SRD's Barbarian keeps its table as it was.
	barb := model.Ref{Kind: model.KindClass, Name: "Barbarian", Source: "SRD52"}
	sendMsg(a, tui.OpenMsg{Context: "classes", Ref: &barb})
	ctrlE(a)
	screenHas(t, screen(a), "A new class based on it")
	typeKeys(a, "j", "enter")
	screenHas(t, screen(a), "New class · Barbarian (copy) · Brew", "Rage Damage", "Barbarian (copy) Subclass")
	ctrlS(a)
	scr = screen(a)
	if row := lineWith(scr, "  9  +4"); !strings.Contains(row, "+3") {
		t.Errorf("level 9's rage damage: %q\n%s", row, scr)
	}
	if p, err = store.Open(filepath.Join(env.Catalog.Dir(), "Brew.pack")); err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(model.Ref{Kind: model.KindClass, Name: "Barbarian (copy)", Source: "Brew"})
	if err != nil || !ok {
		t.Fatalf("the copy: %v %v", ok, err)
	}
	cb := e.Body.(*body.Class)
	if _, ok := cb.Table[0].Rows[8][1].(entries.Bonus); !ok {
		t.Errorf("rage damage cell: %#v", cb.Table[0].Rows[8][1])
	}
	if len(cb.Features) < 20 {
		t.Errorf("%d features", len(cb.Features))
	}
}
