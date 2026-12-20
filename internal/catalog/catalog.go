package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// EntityID identifies an entity in a Catalog. IDs are dense, starting at 0,
// and stable for a given set of pack files.
type EntityID uint32

// Pack is one loaded pack file.
type Pack struct {
	Path     string
	Manifest pack.Manifest
	reader   *pack.Reader
}

// Entity is an entity's index row and the pack holding its body.
type Entity struct {
	Pack *Pack
	Row  pack.IndexRow // Row.ID is the entity's id within its pack
}

// Ref returns the entity's reference.
func (e *Entity) Ref() model.Ref { return e.Row.Ref() }

// Catalog is every loaded pack merged into one entity table.
type Catalog struct {
	Packs    []*Pack
	Entities []Entity // indexed by EntityID
	// Warnings are problems that did not stop loading: skipped packs and
	// duplicate refs.
	Warnings []string
	// Skipped are the Warnings about packs that weren't loaded: unreadable,
	// from a newer tntui (T61), or a duplicate pack id.
	Skipped []string

	refs     map[string]EntityID // ref key -> entity
	aliases  map[string]EntityID // alias ref key -> entity, when no canonical ref has that key
	versions versionState
	attach   attachState
	// attachOnce builds attach. Load starts it in the background, where
	// it overlaps building the search index (T45's specific variants made
	// it take a few milliseconds); the first caller that needs it waits.
	attachOnce sync.Once
	// earlier inverts UpdatedAs (T59), built by earlierOnce on first use.
	earlier     map[EntityID][]EntityID
	earlierOnce sync.Once
	srdOnce     sync.Once
	// skipped holds the files that weren't loaded, as they were then, so
	// Changed notices when they change (T67).
	skipped map[string]stamp
	// cacheWrite is a cache rewrite under way (Reload's), which Close
	// waits for.
	cacheWrite sync.WaitGroup
	srdCovers  map[string][]string // lower-cased book source → SRD sources covering it (T54)
	dir        string              // the packs directory
}

// loadWorkers is how many packs Load reads at once.
const loadWorkers = 16

// Load reads every *.pack file in dir. Packs are read concurrently and
// merged in file-name order, so IDs are deterministic. A pack that cannot be
// read (an unsupported format version, corruption) is skipped with a
// warning; only an unreadable directory is an error.
func Load(dir string) (*Catalog, error) { return load(dir, nil, false) }

// load is Load, reading the packs named in fresh from disk even when the
// cache has them. With bgCache the cache is rewritten in the background
// (Close waits for it).
func load(dir string, fresh map[string]bool, bgCache bool) (*Catalog, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.pack"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)

	type loaded struct {
		pack   *Pack
		rows   []pack.IndexRow
		keys   []string // each row's ref key, computed in the worker
		err    error
		cached bool // read from the catalog cache
	}
	cache := readCache(dir)
	// A few workers keep only a few files open at once (see
	// pack.maxOpenFiles) while overlapping reads on slow filesystems.
	results := make([]loaded, len(paths))
	// Largest packs first (sizes from the cache, when there is one): the
	// big core books take longest to decode, and starting them last left
	// one worker finishing alone.
	order := make([]int, len(paths))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return cache[filepath.Base(paths[order[i]])].size > cache[filepath.Base(paths[order[j]])].size
	})
	next := make(chan int, len(paths))
	for _, i := range order {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range min(loadWorkers, len(paths)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				var p *Pack
				var rows []pack.IndexRow
				var err error
				e, cached := cache[filepath.Base(paths[i])]
				cached = cached && !fresh[filepath.Base(paths[i])]
				if cached {
					if p, rows, err = openCached(paths[i], e); err != nil {
						cached = false // a bad entry: read the pack itself
					}
				}
				if !cached {
					p, rows, err = openPack(paths[i])
				}
				keys := make([]string, len(rows))
				for j := range rows {
					keys[j] = rows[j].Ref().Key()
				}
				results[i] = loaded{p, rows, keys, err, cached}
			}
		}()
	}
	wg.Wait()

	n := 0
	for _, r := range results {
		n += len(r.rows)
	}
	c := &Catalog{refs: make(map[string]EntityID, n), aliases: map[string]EntityID{}, dir: dir}
	rewrite := len(cache) != len(paths)
	c.Entities = make([]Entity, 0, n)
	packIDs := map[string]string{}
	for i, r := range results {
		name := filepath.Base(paths[i])
		if r.err != nil {
			c.markSkipped(paths[i])
			if errors.Is(r.err, pack.ErrUnsupportedVersion) || errors.Is(r.err, schema.ErrNewer) {
				c.skipf("%s: skipped: %v", name, r.err)
			} else {
				c.skipf("%s: skipped: unreadable: %v", name, r.err)
			}
			continue
		}
		if other, dup := packIDs[r.pack.Manifest.ID]; dup {
			c.skipf("%s: skipped: pack id %q is also used by %s", name, r.pack.Manifest.ID, other)
			c.markSkipped(paths[i])
			r.pack.reader.Close()
			continue
		}
		packIDs[r.pack.Manifest.ID] = name
		rewrite = rewrite || !r.cached
		c.Packs = append(c.Packs, r.pack)
		for j, row := range r.rows {
			c.add(r.pack, row, r.keys[j])
		}
	}
	c.indexAliases()
	c.buildVersions()
	// Reads only the rows and refs, which don't change after Load.
	go c.attachOnce.Do(c.buildAttachments)
	switch {
	case rewrite && bgCache:
		c.cacheWrite.Add(1)
		go func() {
			defer c.cacheWrite.Done()
			writeCache(dir, c.Packs) // best effort
		}()
	case rewrite:
		writeCache(dir, c.Packs) // best effort
	}
	return c, nil
}

func openPack(path string) (*Pack, []pack.IndexRow, error) {
	r, err := pack.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return finishOpen(path, r)
}

// finishOpen reads an opened pack's manifest and index.
func finishOpen(path string, r *pack.Reader) (*Pack, []pack.IndexRow, error) {
	m, err := r.Manifest()
	if err == nil {
		err = schema.Check(m)
	}
	if err == nil {
		var rows []pack.IndexRow
		if rows, err = r.Index(); err == nil {
			return &Pack{Path: path, Manifest: m, reader: r}, rows, nil
		}
	}
	r.Close()
	return nil, nil, err
}

func (c *Catalog) warnf(format string, args ...any) {
	c.Warnings = append(c.Warnings, fmt.Sprintf(format, args...))
}

// skipf records a pack that wasn't loaded, a warning tntui always shows.
func (c *Catalog) skipf(format string, args ...any) {
	c.warnf(format, args...)
	c.Skipped = append(c.Skipped, c.Warnings[len(c.Warnings)-1])
}

// add appends an entity and indexes its ref. When two packs hold the same
// ref, the first (in file-name order) wins.
func (c *Catalog) add(p *Pack, row pack.IndexRow, key string) {
	id := EntityID(len(c.Entities))
	c.Entities = append(c.Entities, Entity{Pack: p, Row: row})
	if prev, dup := c.refs[key]; dup {
		c.warnf("duplicate %s %s in %s and %s; using %s", row.Kind, row.Ref(),
			packName(c.Entities[prev].Pack), packName(p), packName(c.Entities[prev].Pack))
		return
	}
	c.refs[key] = id
}

// indexAliases maps each alias to its entity. Canonical refs take
// precedence; an alias shared by two entities in one source resolves to
// neither. A renamed entity's display name counts as an alias, so links
// by the old (ref) name and by the new one both lead to it (T68). Feature
// and subclass ref names are composites ("Battle Master|Fighter|XPHB"),
// not earlier names, and are left out.
func (c *Catalog) indexAliases() {
	ambiguous := map[string]bool{}
	for i := range c.Entities {
		e := &c.Entities[i]
		names := e.Row.Aliases
		if r := e.Row.RefName; r != "" && !strings.EqualFold(r, e.Row.Name) && !strings.Contains(r, "|") {
			names = append(names[:len(names):len(names)], e.Row.Name)
		}
		for _, a := range names {
			key := model.Ref{Kind: e.Row.Kind, Name: a, Source: e.Row.Source}.Key()
			if _, canon := c.refs[key]; canon || ambiguous[key] {
				continue
			}
			if prev, dup := c.aliases[key]; dup && prev != EntityID(i) {
				// Normal in the data (e.g. several demodands share the
				// alias "Demodand"); search still finds them all.
				delete(c.aliases, key)
				ambiguous[key] = true
				continue
			}
			c.aliases[key] = EntityID(i)
		}
	}
}

func packName(p *Pack) string { return filepath.Base(p.Path) }

// Len returns the number of entities.
func (c *Catalog) Len() int { return len(c.Entities) }

// Entity returns the entity with the given id.
func (c *Catalog) Entity(id EntityID) *Entity { return &c.Entities[id] }

// Resolve finds an entity by reference: its canonical ref, or an alias in
// the same source. Names and sources compare case-insensitively.
//
// A link's kind may stand for several (model.LinkKinds: {@item} also
// names base items and magic variants). A ref to a book an SRD pack
// covers falls back to the SRD's copy, which keeps the book entity's name
// (T54).
func (c *Catalog) Resolve(r model.Ref) (EntityID, bool) {
	if id, ok := c.resolve(r); ok { // the usual case, on every load's version links
		return id, true
	}
	c.srdOnce.Do(c.buildSRDCovers)
	srds := c.srdCovers[strings.ToLower(r.Source)]
	for _, k := range model.LinkKinds(r.Kind) {
		r.Kind = k
		if id, ok := c.resolve(r); ok {
			return id, true
		}
		book := r.Source
		for _, srd := range srds {
			r.Source = srd
			if id, ok := c.resolve(r); ok {
				return id, true
			}
		}
		r.Source = book
	}
	return 0, false
}

func (c *Catalog) resolve(r model.Ref) (EntityID, bool) {
	key := r.Key()
	if id, ok := c.refs[key]; ok {
		return id, true
	}
	id, ok := c.aliases[key]
	return id, ok
}

// buildSRDCovers maps each book source an SRD pack covers to the SRD
// sources, from the packs' manifests.
func (c *Catalog) buildSRDCovers() {
	c.srdCovers = map[string][]string{}
	for _, p := range c.Packs {
		for _, src := range p.Manifest.SRDOf {
			k := strings.ToLower(src)
			c.srdCovers[k] = append(c.srdCovers[k], p.Manifest.ID)
		}
	}
}

// BodyRaw returns an entity's JSON-encoded body, as stored: under its
// pack's content schema, not migrated.
func (c *Catalog) BodyRaw(id EntityID) ([]byte, error) {
	e := c.Entity(id)
	return e.Pack.reader.BodyRaw(e.Row)
}

// Body decodes an entity's body into v, a pointer to the kind's body type
// (see package schema). Bodies from an older content schema are migrated
// first (T61).
func (c *Catalog) Body(id EntityID, v any) error {
	e := c.Entity(id)
	from := schema.Of(e.Pack.Manifest)
	if from == schema.Version {
		return e.Pack.reader.Body(e.Row, v)
	}
	raw, err := e.Pack.reader.BodyRaw(e.Row)
	if err == nil {
		raw, err = schema.Migrate(from, e.Row.Kind, raw)
	}
	if err == nil {
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		return fmt.Errorf("decode body of %s %q: %w", e.Row.Kind, e.Row.Name, err)
	}
	return nil
}

// Close closes every pack file.
func (c *Catalog) Close() error {
	c.cacheWrite.Wait()
	var errs []string
	for _, p := range c.Packs {
		if err := p.reader.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Lore decodes an entity's lore (T51) into v, a *body.Lore, and reports
// whether it has any.
func (c *Catalog) Lore(id EntityID, v any) (bool, error) {
	e := c.Entity(id)
	from := schema.Of(e.Pack.Manifest)
	if from == schema.Version {
		return e.Pack.reader.Lore(e.Row, v)
	}
	raw, err := e.Pack.reader.LoreRaw(e.Row)
	if err != nil || raw == nil {
		return false, err
	}
	if raw, err = schema.MigrateLore(from, raw); err == nil {
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		return false, fmt.Errorf("decode lore of %s %q: %w", e.Row.Kind, e.Row.Name, err)
	}
	return true, nil
}

// HasLore reports whether an entity has lore.
func (c *Catalog) HasLore(id EntityID) bool {
	e := c.Entity(id)
	return e.Pack.reader.HasLore(e.Row)
}

// License returns the licence notice of the pack holding a source, e.g.
// the CC-BY attribution of an SRD pack (T54); "" for none.
func (c *Catalog) License(sourceID string) string {
	for _, p := range c.Packs {
		for _, s := range p.Manifest.Sources {
			if strings.EqualFold(s.ID, sourceID) {
				return p.Manifest.License
			}
		}
	}
	return ""
}
