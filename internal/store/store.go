// Package store creates, edits and saves packs (PLAN D20, T66): open a
// pack, put and delete entities, save, like a document editor. Saving
// validates what changed (package schema), computes index rows from the
// bodies, and replaces the file atomically, keeping the last versions as
// backups. The binary format is never edited by hand.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// Errors.
var (
	ErrLocked = errors.New("pack is locked (tntui-pack unlock to edit it)")
	ErrExists = errors.New("pack file already exists")
)

// Entity is an entity as stored: its index row and its body and lore.
type Entity struct {
	// Row holds the entity's identity (kind, name, source, ref name,
	// edition) and relations (same-as, parents, updated-as). Page,
	// aliases and facets are computed from the body on save.
	Row pack.IndexRow
	// Body is a pointer to the kind's body type (schema.NewBody), or, for
	// an entity not changed since Open, its JSON as stored.
	Body any
	// Lore is a *body.Lore, JSON as stored, or nil for none.
	Lore any
}

// Pack is a pack open for editing.
type Pack struct {
	Path     string
	Manifest pack.Manifest

	entities []Entity
	byKey    map[string]int // ref key → index into entities
	changed  map[string]bool
	extra    []section // sections this version doesn't know, kept as they are
}

type section struct {
	id    pack.SectionID
	codec pack.Codec
	data  []byte
}

// Create starts a new pack at path, which mustn't exist; nothing is
// written until Save. The manifest is marked made in the app, current
// schema, and unlocked unless it says otherwise; its id must be valid
// (pack.CheckID).
func Create(path string, m pack.Manifest) (*Pack, error) {
	if err := pack.CheckID(m.ID); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("%s: %w", path, ErrExists)
	}
	m.CreatedBy = pack.CreatedByApp
	m.SchemaVersion = schema.Version
	if m.Locked == nil {
		m.SetLocked(false)
	}
	return &Pack{Path: path, Manifest: m, byKey: map[string]int{}, changed: map[string]bool{}}, nil
}

// known sections, which Open reads into entities.
var known = map[pack.SectionID]bool{pack.SectionManifest: true, pack.SectionIndex: true,
	pack.SectionBodies: true, pack.SectionLore: true}

// Open reads a whole pack for editing. Bodies and lore from an older
// content schema are migrated; a pack from a newer one is refused, since
// saving would lose what this version doesn't know.
func Open(path string) (*Pack, error) {
	r, err := pack.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	m, err := r.Manifest()
	if err != nil {
		return nil, err
	}
	if err := schema.Check(m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	from := schema.Of(m)
	rows, err := r.Index()
	if err != nil {
		return nil, err
	}
	p := &Pack{Path: path, Manifest: m, byKey: make(map[string]int, len(rows)), changed: map[string]bool{}}
	for _, row := range rows {
		raw, err := r.BodyRaw(row)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", row.Kind, row.Ref(), err)
		}
		if raw, err = schema.Migrate(from, row.Kind, raw); err != nil {
			return nil, fmt.Errorf("%s %s: %w", row.Kind, row.Ref(), err)
		}
		e := Entity{Row: row, Body: json.RawMessage(raw)}
		if r.HasLore(row) {
			lore, err := r.LoreRaw(row)
			if err == nil {
				lore, err = schema.MigrateLore(from, lore)
			}
			if err != nil {
				return nil, fmt.Errorf("lore of %s %s: %w", row.Kind, row.Ref(), err)
			}
			e.Lore = json.RawMessage(lore)
		}
		e.Row.ID = 0
		p.byKey[row.Ref().Key()] = len(p.entities)
		p.entities = append(p.entities, e)
	}
	for _, id := range r.SectionIDs() {
		if known[id] {
			continue
		}
		data, codec, err := r.Section(id)
		if err != nil {
			return nil, err
		}
		p.extra = append(p.extra, section{id, codec, data})
	}
	p.Manifest.SchemaVersion = schema.Version // bodies are current now
	return p, nil
}

// Len returns the number of entities.
func (p *Pack) Len() int { return len(p.entities) }

// Entities returns the entities, in the order they were read or added.
func (p *Pack) Entities() []Entity { return p.entities }

// Get returns an entity with its body decoded (a pointer to the kind's
// body type), and its lore as stored.
func (p *Pack) Get(r model.Ref) (Entity, bool, error) {
	i, ok := p.byKey[r.Key()]
	if !ok {
		return Entity{}, false, nil
	}
	e := p.entities[i]
	if raw, ok := e.Body.(json.RawMessage); ok {
		b := schema.NewBody(e.Row.Kind)
		if b == nil {
			return e, true, fmt.Errorf("kind %s has no body type", e.Row.Kind)
		}
		if err := json.Unmarshal(raw, b); err != nil {
			return e, true, fmt.Errorf("%s %s: %w", e.Row.Kind, r, err)
		}
		e.Body = b
	}
	return e, true, nil
}

// Put adds an entity, or replaces the one with the same ref. Its source
// must be one of the pack's. The body is checked when the pack is saved.
//
// A new entity can't take a name an entity of its kind in the pack is
// known by (T68): another one's displayed name, or the earlier name a
// renamed one keeps as its ref name. Links by that name lead to the other
// entity, and in the second case the new one would replace it.
func (p *Pack) Put(e Entity) error { return p.put(e, true) }

// put is Put; Rename, which keeps the entity's ref, skips the name check.
func (p *Pack) put(e Entity, checkName bool) error {
	if !e.Row.Kind.Valid() || e.Row.Name == "" {
		return fmt.Errorf("an entity needs a kind and a name")
	}
	if !p.hasSource(e.Row.Source) {
		return fmt.Errorf("%s %s: source %q isn't one of pack %s's", e.Row.Kind, e.Row.Name, e.Row.Source, p.Manifest.ID)
	}
	if schema.BodyType(e.Row.Kind) == nil {
		return fmt.Errorf("kind %s has no body type", e.Row.Kind)
	}
	e.Row.ID = 0
	key := e.Row.Ref().Key()
	if checkName {
		if err := p.nameTaken(e.Row, key); err != nil {
			return err
		}
	}
	if i, ok := p.byKey[key]; ok {
		p.entities[i] = e
	} else {
		p.byKey[key] = len(p.entities)
		p.entities = append(p.entities, e)
	}
	p.changed[key] = true
	return nil
}

// nameTaken reports a new entity (row, with ref key) taking a name
// another entity is known by; see Put. Replacing an entity is never
// refused here.
func (p *Pack) nameTaken(row pack.IndexRow, key string) error {
	if i, ok := p.byKey[key]; ok {
		old := p.entities[i].Row
		if row.RefName == "" && old.RefName != "" && !strings.Contains(old.RefName, "|") &&
			!strings.EqualFold(row.Name, old.Name) {
			return fmt.Errorf("%q was the name of the %s now called %q, and links by it still lead there; "+
				"choose another name, or rename or delete %q first", row.Name, row.Kind, old.Name, old.Name)
		}
		return nil // the same entity, replaced
	}
	if strings.Contains(row.RefName, "|") {
		return nil // features and subclasses share display names
	}
	for _, o := range p.entities {
		if o.Row.Kind == row.Kind && strings.EqualFold(o.Row.Name, row.Name) &&
			strings.EqualFold(o.Row.Source, row.Source) && !strings.Contains(o.Row.RefName, "|") {
			return fmt.Errorf("pack %s already has a %s named %q", p.Manifest.ID, row.Kind, o.Row.Name)
		}
	}
	return nil
}

// Delete removes an entity, reporting whether it was there.
func (p *Pack) Delete(r model.Ref) bool {
	key := r.Key()
	i, ok := p.byKey[key]
	if !ok {
		return false
	}
	p.entities = append(p.entities[:i], p.entities[i+1:]...)
	delete(p.changed, key)
	p.reindex()
	return true
}

func (p *Pack) reindex() {
	clear(p.byKey)
	for i, e := range p.entities {
		p.byKey[e.Row.Ref().Key()] = i
	}
}

func (p *Pack) hasSource(src string) bool {
	for _, s := range p.Manifest.Sources {
		if strings.EqualFold(s.ID, src) {
			return true
		}
	}
	return false
}

// ValidationError lists the problems that stopped a save, by entity.
type ValidationError struct {
	Problems map[model.Ref][]schema.Problem
}

func (e *ValidationError) Error() string {
	refs := make([]model.Ref, 0, len(e.Problems))
	n := 0
	for r, ps := range e.Problems {
		refs = append(refs, r)
		n += len(ps)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Key() < refs[j].Key() })
	var b strings.Builder
	fmt.Fprintf(&b, "%d problems in %d entities", n, len(refs))
	for _, r := range refs {
		for _, pr := range e.Problems[r] {
			fmt.Fprintf(&b, "\n  %s %s: %s", r.Kind, r, pr)
		}
	}
	return b.String()
}

// Options adjust Save.
type Options struct {
	// Resolve, if set, checks that links in changed entities lead
	// somewhere (schema.Options).
	Resolve func(model.Ref) bool
	// KeepBackups leaves the backups as they are. Adding monsters to an
	// encounter one key at a time (T90) backs up once, or the earlier
	// versions would soon all be a few goblins apart.
	KeepBackups bool
}

// Save validates the entities changed since Open, computes their rows
// from their bodies, and writes the pack: to a temporary file renamed
// over the old one, after keeping it as a backup (see Backups). A locked
// pack, or one locked on disk since it was opened, is refused.
func (p *Pack) Save(o Options) error {
	if p.Manifest.IsLocked() {
		return fmt.Errorf("%s: %w", p.Path, ErrLocked)
	}
	if m, err := readManifest(p.Path); err == nil && m.IsLocked() {
		return fmt.Errorf("%s: %w (on disk)", p.Path, ErrLocked)
	}
	verr := &ValidationError{Problems: map[model.Ref][]schema.Problem{}}
	for i := range p.entities {
		e := &p.entities[i]
		if !p.changed[e.Row.Ref().Key()] {
			continue
		}
		if raw, ok := e.Body.(json.RawMessage); ok { // put as JSON
			b := schema.NewBody(e.Row.Kind)
			if err := json.Unmarshal(raw, b); err != nil {
				verr.Problems[e.Row.Ref()] = []schema.Problem{{Msg: "body: " + err.Error()}}
				continue
			}
			e.Body = b
		}
		if ps := schema.Validate(e.Row.Kind, e.Body, schema.Options{Resolve: o.Resolve}); len(ps) > 0 {
			verr.Problems[e.Row.Ref()] = ps
			continue
		}
		schema.Index(&e.Row, e.Body)
	}
	if len(verr.Problems) > 0 {
		return verr
	}

	sort.SliceStable(p.entities, func(i, j int) bool { return less(p.entities[i].Row, p.entities[j].Row) })
	p.reindex()
	var w pack.Writer
	if err := w.SetManifest(p.Manifest); err != nil {
		return err
	}
	for _, s := range p.extra {
		w.AddSection(s.id, s.codec, s.data)
	}
	for _, e := range p.entities {
		lore := e.Lore
		if l, ok := lore.(json.RawMessage); ok && l == nil {
			lore = nil
		}
		if err := w.AddEntityWithLore(e.Row, e.Body, lore); err != nil {
			return err
		}
	}
	if err := writeFile(p.Path, w.WriteTo, !o.KeepBackups); err != nil {
		return err
	}
	clear(p.changed)
	catalog.UpdateCache(p.Path) // best effort: tntui also notices the change itself
	return nil
}

// less is the builder's order: kind, then name, then source.
func less(a, b pack.IndexRow) bool {
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	if ak, bk := model.NameKey(a.Ref().Name), model.NameKey(b.Ref().Name); ak != bk {
		return ak < bk
	}
	return a.Source < b.Source
}

func readManifest(path string) (pack.Manifest, error) {
	r, err := pack.Open(path)
	if err != nil {
		return pack.Manifest{}, err
	}
	defer r.Close()
	return r.Manifest()
}

// Backup is a saved earlier version of a pack: <file>.~1~ is the newest.
type Backup struct {
	N       int
	Path    string
	ModTime time.Time
}

// Backups lists a pack's backups, newest first.
func Backups(path string) []Backup {
	var out []Backup
	for n := 1; n <= Keep; n++ {
		b := backupPath(path, n)
		if st, err := os.Stat(b); err == nil {
			out = append(out, Backup{n, b, st.ModTime()})
		}
	}
	return out
}

// Restore replaces a pack with its backup n (1 is the newest). The
// current version becomes backup 1, so a restore can be undone the same
// way. A locked pack is refused.
func Restore(path string, n int) error {
	if n < 1 || n > Keep {
		return fmt.Errorf("backup %d: there are at most %d", n, Keep)
	}
	if m, err := readManifest(path); err == nil && m.IsLocked() {
		return fmt.Errorf("%s: %w", path, ErrLocked)
	}
	data, err := os.ReadFile(backupPath(path, n))
	if err != nil {
		return err
	}
	if _, err := pack.NewReader(bytesReaderAt(data), int64(len(data))); err != nil {
		return fmt.Errorf("backup %d: %w", n, err)
	}
	err = writeWithBackups(path, func(w ioWriter) (int64, error) {
		k, err := w.Write(data)
		return int64(k), err
	})
	if err == nil {
		catalog.UpdateCache(path)
	}
	return err
}

// Keep is how many earlier versions a save keeps.
const Keep = 3

func backupPath(path string, n int) string { return fmt.Sprintf("%s.~%d~", path, n) }

// writeWithBackups writes a new version of path: into a temporary file
// first, so a failure leaves path as it was; then the backups shift
// (~2~ → ~3~, ~1~ → ~2~), the current file becomes ~1~, and the
// temporary file is renamed over path.
func writeWithBackups(path string, write func(ioWriter) (int64, error)) error {
	return writeFile(path, write, true)
}

// writeFile is writeWithBackups, or without touching the backups.
func writeFile(path string, write func(ioWriter) (int64, error), backup bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := createTemp(dir)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if _, err := write(tmp); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil && backup {
		for n := Keep - 1; n >= 1; n-- {
			if err := os.Rename(backupPath(path, n), backupPath(path, n+1)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if err := copyFile(path, backupPath(path, 1)); err != nil {
			return fmt.Errorf("back up %s: %w", path, err)
		}
	}
	return os.Rename(tmp.Name(), path)
}
