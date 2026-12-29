// Package editor is the in-app editor (PLAN D20, T69): create packs and
// entries, and edit entries of unlocked packs, in a form laid out in card
// order beside a live preview of the card. Saving goes through the store
// (T66), then the app reloads (T67) and shows the saved card.
package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// Name is the editor context's name.
const Name = "editor"

// Editor is the editor context. It is hidden: it opens from :new and from
// a card's edit key, not as a command of its own.
type Editor struct {
	cat *catalog.Catalog
	r   *render.Renderer
	s   *session
	// lastPack is the pack the last new entry went into (or the last
	// pack created), offered first next time.
	lastPack string
	monsters *encounter.Monsters // encounters' creatures (T89)

	chooser *picker // over another screen (T90)
	fill    *fill   // the encounter monsters are added to (T90)

	// Characters are the player's, to try scripts on; nil for none.
	Characters func() []*character.Character
	lastTried  string // the name of the one last tried on
}

// New returns the editor for a catalog.
func New(cat *catalog.Catalog, r *render.Renderer) *Editor { return &Editor{cat: cat, r: r} }

// session is one thing being edited.
type session struct {
	t        target
	rows     []row
	cur, top int // selected row; first row drawn
	from     string
	fromRef  *model.Ref

	input    *lineInput // a one-line edit of the current row
	inputErr string
	area     *textArea // a text area for the current row (T70)
	pick     *picker
	confirm  *confirm
	help     bool                // the markup help is up
	pendingD bool                // d was pressed: dd deletes an item
	notes    map[string]string   // beside a row, by its path
	tried    map[string][]string // what character.Try said, by script
	onChar   *triedView          // a script tried on a character
	problems []schema.Problem    // live validation
	saveErr  string
	preview  tui.Pager
	done     bool // saved or closed: a snapshot of it restores nothing
	// parent is the form a linked entry's form was opened from (T83): a
	// monster's, for its lair. Saving or leaving goes back to it, and
	// link names what was saved in it.
	parent  *session
	link    func(model.Ref)
	editing string // the path of the row being edited in $EDITOR
	last    []byte // the body as of the last refresh, for follow
	// doubts, by the path of their row, don't stop it being saved (T91).
	doubts map[string][]string
	// previewRow is the table row to keep in the preview, or -1, and
	// rowStarts the preview's line for each.
	previewRow int
	rowStarts  []int

	// The preview, drawn again only when the body (gen) or width change.
	gen       int
	drawn     render.Doc
	drawnGen  int
	drawnW    int
	drawnOnce bool
}

type confirm struct {
	question string
	yes      func() tea.Cmd
}

func (ed *Editor) Name() string      { return Name }
func (ed *Editor) Aliases() []string { return nil }
func (ed *Editor) Hidden() bool      { return true }

// CapturesInput: the editor takes every key, so q and : can't leave it
// with changes unsaved.
func (ed *Editor) CapturesInput() bool { return ed.s != nil }

// TakesPaste: pasted text goes in the form's field, lines and all
// (tui.Paster).
func (ed *Editor) TakesPaste() bool { return ed.s != nil }

var (
	editKeys = struct{ Move, Edit, Clear, Save, Close, Scroll key.Binding }{
		Move:   key.NewBinding(key.WithKeys("j", "k", "tab"), key.WithHelp("j/k tab", "move between fields")),
		Edit:   key.NewBinding(key.WithKeys("enter", "space"), key.WithHelp("enter", "edit the field (text, a picker or $EDITOR)")),
		Clear:  key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "clear the field")),
		Save:   key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "save")),
		Close:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close (asks if unsaved)")),
		Scroll: key.NewBinding(key.WithKeys("ctrl+d", "ctrl+u"), key.WithHelp("ctrl+d/u", "scroll the preview")),
	}
)

func (ed *Editor) Keys() []key.Binding {
	return []key.Binding{editKeys.Move, editKeys.Edit, editKeys.Clear, editKeys.Save, editKeys.Close, editKeys.Scroll}
}

func (ed *Editor) Layout() tui.Node {
	title, preview := "Editor", "Preview"
	if ed.s != nil && len(ed.s.rows) == 0 {
		title = "New entry"
	} else if ed.s != nil {
		title = ed.s.t.title()
		if ed.s.t.modified() {
			title += " ●"
		}
	}
	if ed.s != nil && ed.s.area != nil && ed.s.area.code { // its lines need the room
		return tui.Pane{ID: "form", Title: title}
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 36}, Node: tui.Pane{ID: "form", Title: title}},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "preview", Title: preview}},
	)
}

func (ed *Editor) Focus(model.Ref) (tui.Context, tea.Cmd, bool) { return ed, nil, false }

// Snapshot carries an open session across a reload (T67): the registry
// is rebuilt, and the new editor takes the session over.
func (ed *Editor) Snapshot() tui.Snapshot {
	return tui.Snapshot{Title: "editor", State: editorState{ed.s, ed.lastPack, ed.fill}}
}

type editorState struct {
	s        *session
	lastPack string
	fill     *fill
}

func (ed *Editor) Restore(s tui.Snapshot) {
	st, ok := s.State.(editorState)
	if !ok {
		return
	}
	if st.lastPack != "" {
		ed.lastPack = st.lastPack
	}
	ed.fill = st.fill
	if st.s != nil && !st.s.done {
		ed.s = st.s
		for s := st.s; s != nil; s = s.parent {
			ed.prepare(s.t)
		}
		ed.refresh()
	}
}

func (ed *Editor) resolve(r model.Ref) bool {
	_, ok := ed.cat.Resolve(r)
	return ok
}

// start opens a session and switches to the editor.
func (ed *Editor) start(t target, from string, fromRef *model.Ref) tea.Cmd {
	ed.prepare(t)
	s := &session{previewRow: -1, t: t, from: from, fromRef: fromRef}
	s.rows = buildRows(t.body(), t.hint(), t.descs())
	s.last = mustJSON(t.body()) // so empty derived values fill in
	ed.s = s
	ed.refresh()
	return tui.Open(Name, nil)
}

// refresh rebuilds the rows from the body after a change, keeping each
// row's unparsed text and the cursor's row, and re-validates.
func (ed *Editor) refresh() { ed.refreshAt("") }

// refreshAt is refresh, moving the cursor to the row at path if there is
// one.
func (ed *Editor) refreshAt(path string) {
	s := ed.s
	if s == nil || len(s.rows) == 0 {
		return
	}
	if path == "" {
		path = s.rows[s.cur].path
	}
	s.t.follow(ed, s.last)
	s.last = mustJSON(s.t.body())
	s.gen++
	kept := map[string]row{}
	for _, r := range s.rows {
		if r.pending != "" || len(r.errs) > 0 {
			kept[r.path] = r
		}
	}
	s.rows = buildRows(s.t.body(), s.t.hint(), s.t.descs())
	cur := -1
	for i := range s.rows {
		r := &s.rows[i]
		if k, ok := kept[r.path]; ok {
			r.pending, r.errs, r.errLines = k.pending, k.errs, k.errLines
		}
		if r.path == path && cur < 0 {
			cur = i
		}
	}
	if cur < 0 {
		cur = min(s.cur, len(s.rows)-1)
	}
	s.cur = cur
	s.problems = s.t.problems(ed)
	s.doubts = nil
	if t, ok := s.t.(*entityTarget); ok {
		s.doubts = t.doubts()
	}
	var odd map[string][]string
	if s.notes, odd = ed.scriptNotes(); len(odd) > 0 {
		if s.doubts == nil {
			s.doubts = map[string][]string{}
		}
		for path, d := range odd {
			s.doubts[path] = append(s.doubts[path], d...)
		}
	}
	ed.followRow()
}

// Edit opens an entry for editing, if the editor has a form for its kind
// and its pack isn't locked; otherwise it says why.
func (ed *Editor) Edit(id catalog.EntityID, from string) tea.Cmd {
	e := ed.cat.Entity(id)
	spec, ok := kinds[e.Row.Kind]
	if !ok {
		return tui.Status("editing " + e.Row.Kind.String() + "s comes later; the editor has forms for: " + strings.Join(kindLabels(), ", "))
	}
	m := e.Pack.Manifest
	if !m.Homebrew() || m.CreatedBy == pack.CreatedByImport {
		return ed.offerVersion(id, from) // T73; imported homebrew is someone else's book (T76)
	}
	if m.IsLocked() {
		return tui.Status(m.ID + " is a locked pack: its entries can't be edited in place (tntui-pack unlock " + m.ID + " allows it)")
	}
	switch e.Row.Kind {
	case model.KindSubclass:
		return ed.editSubclass(id, from) // T77
	case model.KindClass:
		return ed.editClass(id, from) // T82
	}
	_ = spec
	t, err := ed.editTarget(id)
	if err != nil {
		return tui.Status(err.Error())
	}
	return ed.start(t, from, &t.ref)
}

// editable is whether entry id can be edited in place: it's in an
// unlocked homebrew pack of your own.
func (ed *Editor) editable(id catalog.EntityID) bool {
	m := ed.cat.Entity(id).Pack.Manifest
	return m.Homebrew() && m.CreatedBy != pack.CreatedByImport && !m.IsLocked()
}

// editTarget is entry id as stored in its pack, to edit in place.
func (ed *Editor) editTarget(id catalog.EntityID) (*entityTarget, error) {
	e := ed.cat.Entity(id)
	p, err := store.Open(e.Pack.Path)
	if err != nil {
		return nil, fmt.Errorf("can't edit: %w", err)
	}
	ref := e.Row.Ref()
	got, ok, err := p.Get(ref)
	if err != nil || !ok {
		return nil, fmt.Errorf("can't edit %s: not found in %s", e.Row.Name, filepath.Base(e.Pack.Path))
	}
	t := &entityTarget{kind: e.Row.Kind, spec: kinds[e.Row.Kind], path: e.Pack.Path, packID: e.Pack.Manifest.ID,
		source: e.Row.Source, edition: e.Row.Edition, ref: ref, b: got.Body}
	if t.edition == model.EditionUnknown || t.kind == model.KindEncounter { // an encounter's rules are its own
		if src, ok := ed.cat.Source(e.Row.Source); ok {
			t.edition = src.Edition
		}
	}
	t.orig = mustJSON(got.Body)
	return t, nil
}

// CommandArgs offers what can follow ":new": "pack" or a kind, then for a
// kind the IDs of the packs it can go in.
func (ed *Editor) CommandArgs(done []string) []string {
	switch len(done) {
	case 0:
		return append([]string{"pack"}, kindLabels()...)
	case 1:
		if _, ok := KindByName(done[0]); ok {
			var ids []string
			for _, p := range ed.homebrewPacks() {
				ids = append(ids, p.Manifest.ID)
			}
			return ids
		}
	}
	return nil
}

// Command runs ":new pack" and ":new <kind> [pack]".
func (ed *Editor) Command(args, from string) tea.Cmd {
	what, packID, _ := strings.Cut(strings.TrimSpace(args), " ")
	what = strings.ToLower(what)
	switch what {
	case "":
		return tui.Status("usage: :new pack, or :new " + strings.Join(kindLabels(), "|") + " [pack id]")
	case "pack":
		return ed.start(newPackTarget(), from, nil)
	}
	k, ok := KindByName(what)
	if !ok {
		return tui.Status("can't create a " + what + " yet; :new pack, or :new " + strings.Join(kindLabels(), "|"))
	}
	packs := ed.homebrewPacks()
	if len(packs) == 0 {
		return tui.Status("no unlocked homebrew pack to put it in: :new pack creates one")
	}
	if packID = strings.TrimSpace(packID); packID != "" {
		for _, p := range packs {
			if strings.EqualFold(p.Manifest.ID, packID) {
				return ed.newEntity(k, p, from)
			}
		}
		return tui.Status("no unlocked homebrew pack " + packID)
	}
	if len(packs) == 1 {
		return ed.newEntity(k, packs[0], from)
	}
	opts := make([]schema.Option, len(packs))
	cur := 0
	for i, p := range packs {
		opts[i] = schema.Option{Value: p.Manifest.ID, Label: p.Manifest.Name + " (" + p.Manifest.ID + ")"}
		if p.Manifest.ID == ed.lastPack {
			cur = i
		}
	}
	// The pack picker is shown in an otherwise empty editor.
	ed.s = &session{t: newPackTarget(), from: from, done: true}
	ed.s.pick = newPicker("New "+kinds[k].label+" in which pack?", opts, false, false)
	ed.s.pick.cur = cur
	ed.s.pick.onChoose = func(v []string) tea.Cmd {
		for _, p := range packs {
			if p.Manifest.ID == v[0] {
				return ed.newEntity(k, p, from)
			}
		}
		return nil
	}
	return tui.Open(Name, nil)
}

// homebrewPacks are the packs new entries can go in: homebrew, unlocked.
func (ed *Editor) homebrewPacks() []*catalog.Pack {
	var out []*catalog.Pack
	for _, p := range ed.cat.Packs {
		if p.Manifest.Homebrew() && !p.Manifest.IsLocked() && len(p.Manifest.Sources) > 0 {
			out = append(out, p)
		}
	}
	return out
}

func (ed *Editor) newEntity(k model.Kind, p *catalog.Pack, from string) tea.Cmd {
	switch k {
	case model.KindSubclass:
		return ed.newSubclass(p, from) // T77
	case model.KindClass:
		return ed.newClass(p, from) // T82
	}
	spec := kinds[k]
	src := p.Manifest.Sources[0]
	name := "New " + titleCase(spec.label)
	for n := 2; ; n++ {
		if _, taken := ed.cat.Resolve(model.Ref{Kind: k, Name: name, Source: src.ID}); !taken {
			break
		}
		name = "New " + titleCase(spec.label) + " " + strconv.Itoa(n)
	}
	ed.lastPack = p.Manifest.ID
	t := &entityTarget{kind: k, spec: spec, path: p.Path, packID: p.Manifest.ID, source: src.ID,
		edition: src.Edition, b: spec.blank(name, src.ID, src.Edition)}
	return ed.start(t, from, nil)
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Update handles keys and the editor's messages.
func (ed *Editor) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	s := ed.s
	if s == nil {
		if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
			return ed, tui.Open("monsters", nil)
		}
		return ed, nil
	}
	switch msg := msg.(type) {
	case editorDoneMsg:
		s.editing = ""
		for i := range s.rows {
			if r := &s.rows[i]; r.path == msg.path {
				if msg.err != nil {
					r.errs = []string{"$EDITOR: " + msg.err.Error()}
				} else {
					r.setEditText(s.t.body(), msg.text)
				}
				ed.refreshAt(r.path)
				break
			}
		}
		return ed, nil
	case tea.PasteMsg:
		return ed, ed.paste(msg.Content)
	case tea.KeyPressMsg:
		cur := s.cur
		cmd := ed.key(msg)
		if ed.s == s && s.cur != cur {
			ed.followRow()
		}
		return ed, cmd
	}
	return ed, nil
}

func (ed *Editor) key(k tea.KeyPressMsg) tea.Cmd {
	s := ed.s
	switch {
	case s.confirm != nil:
		c := s.confirm
		s.confirm = nil
		if k.String() == "y" {
			return c.yes()
		}
		if len(s.rows) == 0 { // a question on its own (:delete)
			return ed.close()
		}
		return nil
	case s.help:
		if k.String() == "ctrl+s" {
			s.help = false
			return ed.save()
		}
		s.help = false
		return nil
	case s.onChar != nil:
		if !s.onChar.key(k) {
			s.onChar = nil
		}
		return nil
	}
	if (s.pick != nil || s.input != nil || s.area != nil) && k.Mod&tea.ModAlt != 0 {
		// Esc and a key typed quickly after it can arrive as Alt+key: leave
		// the field, then take the key.
		esc := ed.key(tea.KeyPressMsg{Code: tea.KeyEscape})
		if s.pick != nil || s.input != nil || s.area != nil {
			return esc // still open (a problem to fix)
		}
		return tea.Batch(esc, ed.key(withoutAlt(k)))
	}
	switch {
	case s.pick != nil:
		return ed.pickKey(k)
	case s.input != nil:
		return ed.inputKey(k)
	case s.area != nil:
		return ed.areaKey(k)
	}
	s.saveErr = ""
	if s.pendingD {
		s.pendingD = false
		if k.String() == "d" {
			ed.deleteItem()
		}
		return nil
	}
	switch k.String() {
	case "ctrl+e":
		return ed.editLinked(s.cur)
	case "j", "down", "tab":
		s.cur = min(s.cur+1, len(s.rows)-1)
	case "k", "up", "shift+tab":
		s.cur = max(s.cur-1, 0)
	case "g", "home":
		s.cur = 0
	case "G", "end":
		s.cur = len(s.rows) - 1
	case "}":
		ed.jumpItem(1)
	case "{":
		ed.jumpItem(-1)
	case "ctrl+d":
		s.previewRow = -1
		s.preview.ScrollTo(s.preview.Offset() + 10)
	case "ctrl+u":
		s.previewRow = -1
		s.preview.ScrollTo(s.preview.Offset() - 10)
	case "enter", "space":
		return ed.editRow()
	case "x":
		ed.clearRow()
	case "E":
		if r := &s.rows[s.cur]; r.kind != rowFlag && r.kind != rowEnum && r.kind != rowMulti && r.kind != rowNumber && !r.oneLine() {
			return ed.openEditor(s.cur)
		}
	case "o", "O":
		if r := &s.rows[s.cur]; r.kind == rowScript {
			return ed.addSnippet()
		} else if r.inItems() {
			ed.addItem(r, k.String() == "O")
		}
	case "v":
		ed.nextPrinting()
	case "s":
		return ed.scriptFromText()
	case "t":
		return ed.tryScript()
	case "d":
		if s.rows[s.cur].item >= 0 {
			s.pendingD = true
		}
	case "J", "K":
		dir := 1
		if k.String() == "K" {
			dir = -1
		}
		if r := &s.rows[s.cur]; r.item >= 0 {
			// Keep the cursor on the same field of the moved item.
			old := r.listPath + "[" + strconv.Itoa(r.item) + "]"
			rest := strings.TrimPrefix(r.path, old)
			if j, ok := r.moveItem(s.t.body(), dir); ok {
				ed.refreshAt(r.listPath + "[" + strconv.Itoa(j) + "]" + rest)
			}
		}
	case "?":
		s.help = true
	case "ctrl+s":
		return ed.save()
	case "esc", "q":
		if s.t.modified() {
			s.confirm = &confirm{question: "Discard your changes? (y/n)", yes: ed.close}
			return nil
		}
		return ed.close()
	}
	return nil
}

// close ends the session and goes back where it started.
func (ed *Editor) close() tea.Cmd {
	if s := ed.s; s != nil && s.parent != nil { // a linked entry's form (T83)
		s.done = true
		ed.s = s.parent
		ed.refresh()
		return nil
	}
	back := ed.back()
	if ed.s != nil {
		ed.s.done = true
	}
	ed.s = nil
	return back
}

// back opens the context the session started from.
func (ed *Editor) back() tea.Cmd {
	s := ed.s
	from := "monsters"
	if s != nil && s.from != "" && s.from != Name {
		from = s.from
	}
	if s != nil && s.fromRef != nil {
		return tui.Open(from, s.fromRef)
	}
	return tui.Open(from, nil)
}

func (ed *Editor) editRow() tea.Cmd {
	s := ed.s
	if len(s.rows) == 0 {
		return nil
	}
	r := &s.rows[s.cur]
	b := s.t.body()
	switch r.kind {
	case rowFlag:
		v := r.target(b)
		v.SetBool(!v.Bool())
		ed.refresh()
	case rowEnum, rowMulti:
		opts := append([]schema.Option(nil), r.desc.Enum...)
		var have []string // the values now: kept even if not in the list
		if cur := r.value(b); cur.IsValid() && r.kind == rowEnum && cur.String() != "" {
			have = []string{cur.String()}
		} else if cur.IsValid() && r.kind == rowMulti {
			for j := range cur.Len() {
				have = append(have, cur.Index(j).String())
			}
		}
		for _, h := range have {
			if !slices.ContainsFunc(opts, func(o schema.Option) bool { return o.Value == h }) {
				opts = append(opts, schema.Option{Value: h})
			}
		}
		p := newPicker(r.full, opts, r.kind == rowMulti, r.desc.Open)
		for i, o := range opts {
			if slices.Contains(have, o.Value) {
				if p.multi {
					p.on[i] = true
				} else {
					p.cur = i
				}
			}
		}
		row := s.cur
		p.onChoose = func(values []string) tea.Cmd {
			rr := &ed.s.rows[row]
			if rr.kind == rowEnum {
				rr.write(ed.s.t.body(), func(v reflect.Value) { v.SetString(values[0]) })
				ed.refresh()
				return nil
			}
			v := rr.target(ed.s.t.body())
			if len(values) == 0 {
				v.Set(reflect.Zero(v.Type()))
			} else {
				v.Set(reflect.ValueOf(values))
			}
			ed.refresh()
			return nil
		}
		s.pick = p
	case rowRefs:
		ed.pickRefs(s.cur)
	case rowEntries, rowJSON, rowBlock, rowScript:
		if r.oneLine() {
			s.input, s.inputErr = newLineInput(r.text(b)), ""
			return nil
		}
		if r.kind == rowScript {
			ed.openScript(r.editText(b))
			return nil
		}
		s.area = newTextArea(r.editText(b))
	case rowItems:
		if v := r.value(b); !v.IsValid() || v.Len() == 0 {
			ed.addItem(r, false)
			return nil
		}
		s.cur = min(s.cur+1, len(s.rows)-1) // into the first item
	case rowGroup, rowItem:
		s.cur = min(s.cur+1, len(s.rows)-1) // into its first field
	default:
		s.input, s.inputErr = newLineInput(r.text(b)), ""
	}
	return nil
}

func (ed *Editor) clearRow() {
	s := ed.s
	r := &s.rows[s.cur]
	r.pending, r.errs = "", nil
	if r.block != nil {
		r.block.read("")
	} else if r.part != "" {
		r.write(s.t.body(), func(v reflect.Value) { v.Set(reflect.Zero(v.Type())) })
	} else if v := r.value(s.t.body()); v.IsValid() && v.CanSet() {
		v.Set(reflect.Zero(v.Type()))
	}
	ed.refresh()
}

// inputKey handles a key in a line input. Enter and Esc both keep the
// text; if it can't be kept, the input stays open with the problem, and Esc
// again gives it up.
func (ed *Editor) inputKey(k tea.KeyPressMsg) tea.Cmd {
	s := ed.s
	switch k.String() {
	case "esc", "enter":
		if k.String() == "esc" && s.inputErr != "" {
			s.input, s.inputErr = nil, ""
			return nil
		}
		r := &s.rows[s.cur]
		if err := r.setText(s.t.body(), s.input.Value()); err != nil {
			s.inputErr = err.Error()
			return nil
		}
		s.input, s.inputErr = nil, ""
		ed.refresh()
		if r.block != nil && r.block.next && k.String() == "enter" {
			if n := &s.rows[s.cur+1]; n.display(s.t.body()) == "" {
				s.cur++
				return ed.editRow()
			}
		}
		return nil
	}
	s.input.Update(k)
	return nil
}

// editorDoneMsg reports $EDITOR finishing with a row's text.
type editorDoneMsg struct {
	path string
	text string
	err  error
}

// runEditor runs $EDITOR on a file; a variable so tests can stand in for
// the user.
var runEditor = func(path string, done func(error) tea.Msg) tea.Cmd {
	ed := os.Getenv("VISUAL")
	if ed == "" {
		ed = os.Getenv("EDITOR")
	}
	if ed == "" {
		ed = "vi"
	}
	args := strings.Fields(ed)
	return tea.ExecProcess(exec.Command(args[0], append(args[1:], path)...), done)
}

// openEditor edits a row in $EDITOR: entries as their text form (T64),
// anything else as JSON.
func (ed *Editor) openEditor(i int) tea.Cmd {
	s := ed.s
	r := &s.rows[i]
	ext := ".json"
	if r.kind == rowEntries || r.kind == rowText || r.kind == rowMarkup || r.block != nil {
		ext = ".txt"
	} else if r.kind == rowScript {
		ext = ".lua"
	}
	f, err := os.CreateTemp("", "tntui-edit-*"+ext)
	if err != nil {
		r.errs = []string{err.Error()}
		return nil
	}
	f.WriteString(r.editText(s.t.body()))
	f.Close()
	path := r.path
	s.editing = path
	return runEditor(f.Name(), func(err error) tea.Msg {
		defer os.Remove(f.Name())
		if err != nil {
			return editorDoneMsg{path: path, err: err}
		}
		data, err := os.ReadFile(f.Name())
		return editorDoneMsg{path: path, text: string(data), err: err}
	})
}

// save saves, or shows why it can't.
func (ed *Editor) save() tea.Cmd {
	s := ed.s
	for _, r := range s.rows {
		if r.pending != "" || len(r.errs) > 0 {
			s.saveErr = "fix the problems first: " + r.full
			return nil
		}
	}
	if len(s.problems) > 0 {
		s.saveErr = "not saved: " + strconv.Itoa(len(s.problems)) + " problems"
		ed.jumpToProblem()
		return nil
	}
	cmd, problems, err := s.t.save(ed)
	switch {
	case err != nil:
		s.saveErr = "not saved: " + err.Error()
		return nil
	case len(problems) > 0:
		s.problems = problems
		s.saveErr = "not saved: " + strconv.Itoa(len(problems)) + " problems"
		ed.jumpToProblem()
		return nil
	}
	s.done = true
	if s.parent != nil { // a linked entry's form (T83): link it, and go back
		if et, ok := s.t.(*entityTarget); ok && s.link != nil {
			s.link(et.ref)
		}
		ed.s = s.parent
		ed.refresh()
		return cmd
	}
	ed.s = nil
	return cmd
}

// jumpToProblem moves to the first row with a problem.
func (ed *Editor) jumpToProblem() {
	s := ed.s
	for i := range s.rows {
		if len(ed.rowProblems(i)) > 0 {
			s.cur = i
			return
		}
	}
}

// rowProblems are a row's problems: its own (parse errors) and those
// validation reports at its path, or inside it unless a later row is a
// closer match.
func (ed *Editor) rowProblems(i int) []string {
	s := ed.s
	r := &s.rows[i]
	out := append([]string(nil), r.errs...)
	for _, p := range s.problems {
		if ed.ownerOf(p.Path) == i {
			msg := p.Msg
			if p.Path != r.path {
				msg = strings.TrimPrefix(strings.TrimPrefix(p.Path, r.path), ".") + ": " + msg
			}
			out = append(out, msg)
		}
	}
	return out
}

// ownerOf is the row a problem path belongs to: the longest matching row
// path; -1 for none.
func (ed *Editor) ownerOf(path string) int {
	best, bestLen := -1, -1
	for i := range ed.s.rows {
		if r := &ed.s.rows[i]; r.owns(path) && len(r.path) > bestLen {
			best, bestLen = i, len(r.path)
		}
	}
	return best
}

// Styles.
var (
	labelStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	groupStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true)
	selStyle   = lipgloss.NewStyle().Reverse(true)
	problem    = lipgloss.NewStyle().Foreground(lipgloss.Red)
	doubt      = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	dim        = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	boxStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightCyan).Padding(0, 1)
	boxTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightCyan)
)

func (ed *Editor) View(pane string, w, h int, focused bool) string {
	s := ed.s
	if s == nil {
		if pane == "form" {
			return dim.Render("Nothing is being edited.\n\n:new pack creates a homebrew pack; :new spell a spell in one.\ni on a card edits it.")
		}
		return ""
	}
	if len(s.rows) == 0 { // only the pack picker of :new
		if pane == "form" {
			return dim.Render("Choose the pack for the new entry.")
		}
		return ""
	}
	switch pane {
	case "form":
		return ed.formView(w, h)
	case "preview":
		if !s.drawnOnce || s.drawnGen != s.gen || s.drawnW != w {
			s.drawn, s.drawnGen, s.drawnW, s.drawnOnce = s.t.preview(ed, w), s.gen, w, true
		}
		if i := s.previewRow; i >= 0 && i+1 < len(s.rowStarts) {
			s.preview.ScrollTo(scrollFor(s.preview.Offset(), h, s.rowStarts[i], s.rowStarts[i+1]))
		}
		return s.preview.View(s.drawn, h)
	}
	return ""
}

func (ed *Editor) formView(w, h int) string {
	s := ed.s
	b := s.t.body()
	labelW := 0
	for _, r := range s.rows {
		labelW = max(labelW, ansi.StringWidth(r.label)+2*r.depth+2)
	}
	labelW = min(labelW, w/2)
	var lines []string
	curLine := 0
	for i := range s.rows {
		r := &s.rows[i]
		pad := strings.Repeat("  ", r.depth)
		mark := "  "
		if i == s.cur {
			mark = "▸ "
		}
		label := mark + pad + r.label
		label += strings.Repeat(" ", max(labelW-ansi.StringWidth(label), 0))
		val := r.display(b)
		n := s.t.note(ed, r.path)
		if n == "" {
			n = s.notes[r.path]
		}
		if n != "" && r.pending == "" {
			if val != "" {
				val += "  "
			}
			val += dim.Render(n)
		}
		if i == s.cur && s.input != nil {
			val = s.input.View(max(w-labelW-2, 4))
		} else if r.path == s.editing {
			val = dim.Render("(in $EDITOR)")
		} else if i == s.cur && s.area != nil {
			val = dim.Render("editing below")
		}
		style := labelStyle
		if r.kind == rowGroup {
			style = groupStyle
		}
		line := style.Render(ansi.Truncate(label, labelW, "…")) + "  " + val
		line = ansi.Truncate(line, w, "…")
		if i == s.cur {
			curLine = len(lines)
			if s.input == nil {
				plain := ansi.Strip(line)
				line = selStyle.Render(plain + strings.Repeat(" ", max(w-ansi.StringWidth(plain), 0)))
			}
		}
		lines = append(lines, line)
		if i == s.cur && s.area != nil {
			areaH := max(min(len(s.area.segments(max(w-s.area.gutter(), 4)))+1, h-8-len(s.doubts[r.path])), 3)
			bad, odd := r.errLines, map[int]bool(nil)
			if r.kind == rowScript {
				bad, odd = ed.scriptMarks(i)
			}
			lines = append(lines, s.area.View(w, areaH, bad, odd)...)
			curLine = len(lines) - 1
		}
		for _, p := range ed.rowProblems(i) {
			lines = append(lines, problem.Render(ansi.Truncate(pad+"  ⚠ "+p, w, "…")))
		}
		if r.pending == "" {
			for _, d := range s.doubts[r.path] {
				lines = append(lines, doubt.Render(ansi.Truncate(pad+"  ? "+d, w, "…")))
			}
		}
		if i == s.cur && s.area != nil {
			curLine = len(lines) - 1 // the area's problems stay in view
		}
		if i == s.cur && s.inputErr != "" {
			lines = append(lines, problem.Render(ansi.Truncate(pad+"  ⚠ "+s.inputErr, w, "…")))
		}
	}
	// The footer: the field's help, the save state and the keys.
	var foot []string
	if len(s.rows) > 0 {
		r := s.rows[s.cur]
		if r.desc.Help != "" {
			foot = append(foot, wrapDim(r.desc.Help, w)...)
		}
	}
	var bad []string
	for i := range s.rows {
		if len(ed.rowProblems(i)) > 0 {
			bad = append(bad, s.rows[i].full)
		}
	}
	if len(bad) > 0 {
		foot = append(foot, problem.Render(ansi.Truncate("⚠ problems in: "+strings.Join(bad, ", "), w, "…")))
	}
	if general := ed.generalProblems(); len(general) > 0 {
		for _, g := range general {
			foot = append(foot, problem.Render(ansi.Truncate("⚠ "+g, w, "…")))
		}
	}
	if s.saveErr != "" {
		foot = append(foot, problem.Render(ansi.Truncate(s.saveErr, w, "…")))
	}
	foot = append(foot, dim.Render(ansi.Truncate(ed.keyHints(), w, "…")))
	body := max(h-len(foot)-1, 1)
	if curLine < s.top {
		s.top = curLine
	}
	if curLine >= s.top+body {
		s.top = curLine - body + 1
	}
	s.top = max(min(s.top, len(lines)-body), 0)
	end := min(s.top+body, len(lines))
	out := append([]string(nil), lines[s.top:end]...)
	for len(out) < body {
		out = append(out, "")
	}
	out = append(out, "")
	out = append(out, foot...)
	if len(out) > h {
		out = out[len(out)-h:]
	}
	return strings.Join(out, "\n")
}

// generalProblems are validation problems no row owns.
func (ed *Editor) generalProblems() []string {
	var out []string
	for _, p := range ed.s.problems {
		if ed.ownerOf(p.Path) < 0 {
			out = append(out, p.String())
		}
	}
	return out
}

func wrapDim(s string, w int) []string {
	var out []string
	for _, l := range render.Wrap([]render.Seg{{Text: s}}, max(w, 10)) {
		out = append(out, dim.Render(l.Plain()))
	}
	return out
}

// Overlay draws a picker or a question over the panes.
func (ed *Editor) Overlay(w, h int) string {
	s := ed.s
	if s == nil {
		return ""
	}
	switch {
	case s.confirm != nil:
		return boxStyle.Render(s.confirm.question)
	case s.help:
		if s.rows[s.cur].kind == rowScript {
			return boxStyle.Render(scriptHelp(h - 4))
		}
		return boxStyle.Render(markupHelp(min(w-6, 76), h-4))
	case s.onChar != nil:
		return boxStyle.Render(s.onChar.view(min(w-6, 90), h-4))
	case s.pick != nil:
		return boxStyle.Render(s.pick.view(min(w-6, 80), h-4))
	}
	return ""
}

// toItemStart moves the cursor to the first row of item i of a list.
func (ed *Editor) toItemStart(listPath string, i int) {
	prefix := listPath + "[" + strconv.Itoa(i) + "]"
	for j := range ed.s.rows {
		if p := ed.s.rows[j].path; p == prefix || strings.HasPrefix(p, prefix+".") {
			ed.s.cur = j
			return
		}
	}
}

// addItem adds an item to the list r is in and goes to it, opening what
// it needs first: a creature's monster, a table row's roll.
func (ed *Editor) addItem(r *row, before bool) {
	list, i := r.listPath, r.addItem(ed.s.t.body(), before)
	ed.refreshAt(list + "[" + strconv.Itoa(i) + "]")
	ed.toItemStart(list, i)
	ed.pickAdded(list, i)
	ed.startRow(list, i)
}

// jumpItem moves to the next list item (dir 1) or the one before (-1),
// over the fields between.
func (ed *Editor) jumpItem(dir int) {
	s := ed.s
	for i := s.cur + dir; i >= 0 && i < len(s.rows); i += dir {
		if r := &s.rows[i]; r.item >= 0 && (i == 0 || s.rows[i-1].listPath != r.listPath || s.rows[i-1].item != r.item) {
			s.cur = i
			return
		}
	}
}

func (ed *Editor) deleteItem() {
	s := ed.s
	r := &s.rows[s.cur]
	if next, ok := r.deleteItem(s.t.body()); ok {
		list := r.listPath
		ed.refreshAt(list)
		ed.toItemStart(list, next)
	}
}

// areaKey handles a key in a text area. The text is read on every change,
// so the preview follows the typing.
func (ed *Editor) areaKey(k tea.KeyPressMsg) tea.Cmd {
	s := ed.s
	if b := s.rows[s.cur].block; b != nil && b.join != nil && k.String() == "enter" {
		s.area = nil // a paragraph has no second line
		return nil
	}
	switch k.String() {
	case "esc":
		s.area = nil
		return nil
	case "ctrl+s":
		s.area = nil
		return ed.save()
	case "ctrl+g":
		s.help = true
		return nil
	}
	if s.area.code {
		switch k.String() {
		case "ctrl+o":
			return ed.addSnippet()
		case "ctrl+t":
			return ed.tryScript()
		}
	}
	if s.area.Update(k) {
		ed.readArea()
	}
	return nil
}

// keyHints is the footer's line of keys for what's going on.
func (ed *Editor) keyHints() string {
	s := ed.s
	switch {
	case s.area != nil && s.rows[s.cur].block != nil && s.rows[s.cur].block.join != nil:
		if _, ok := s.t.body().(*body.LootTable); ok {
			return `enter done · \rope isn't linked · ctrl+s save`
		}
		return `enter done · \goblin isn't linked · ctrl+s save`
	case s.area != nil && s.rows[s.cur].kind == rowBlock:
		return "esc done · a line each · ctrl+g markup help · ctrl+s save"
	case s.area != nil && s.rows[s.cur].kind == rowScript:
		return "esc done · ctrl+o add a piece · ctrl+t try it · ctrl+g help · ctrl+s save"
	case s.area != nil:
		return "esc done · ctrl+g markup help · ctrl+s save"
	case s.input != nil && s.inputErr != "":
		return "enter or esc keeps once it's fixed · esc again gives up"
	case s.input != nil:
		return "enter or esc keeps"
	case s.pendingD:
		return "d again deletes the item"
	}
	r := &s.rows[s.cur]
	switch {
	case r.item >= 0 && r.kind == rowRefs && r.ref.kind == model.KindMonster:
		return "enter pick · v other printing · o add · dd delete · J/K move · ctrl+s save"
	case r.kind == rowScript:
		return "enter edit · t try on a character · o add a piece · s write it from the text · x clear · E $EDITOR · ? help"
	case r.item >= 0:
		return "o/O add · dd delete · J/K move · { } skip · enter edit · ctrl+s save · esc close"
	case r.inItems() && r.block != nil:
		return "o add a row · E all as text in $EDITOR · x clear · ctrl+s save"
	case r.inItems():
		return "o add an item · E edit all as JSON · x clear · ctrl+s save"
	case r.kind == rowBlock:
		return "enter edit · E $EDITOR · x clear · ctrl+s save · esc close"
	case r.kind == rowEntries || r.kind == rowMarkup:
		return "enter edit · E $EDITOR · ? markup · x clear · ctrl+s save · esc close"
	case r.kind == rowJSON:
		return "enter edit as JSON · E $EDITOR · x clear · ctrl+s save · esc close"
	case r.kind == rowGroup || r.kind == rowItem:
		return "enter go in · E edit all as JSON · ctrl+s save · esc close"
	case r.kind == rowRefs && r.ref.kind == model.KindLegendaryGroup:
		return "enter pick · ctrl+e edit the lair · x clear · ctrl+s save · esc close"
	}
	if s.parent != nil {
		return "enter edit · x clear · ctrl+s save and go back · esc go back"
	}
	return "enter edit · x clear · ctrl+s save · esc close"
}

// withoutAlt is k as typed without Alt.
func withoutAlt(k tea.KeyPressMsg) tea.KeyPressMsg {
	k.Mod &^= tea.ModAlt
	if k.Text == "" && k.Mod&^tea.ModShift == 0 && k.Code >= ' ' && k.Code < tea.KeyExtended {
		c := k.Code
		if k.Mod&tea.ModShift != 0 && k.ShiftedCode != 0 {
			c = k.ShiftedCode
		}
		k.Text = string(c)
	}
	return k
}
