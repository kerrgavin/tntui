package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tntui/internal/body"
	"tntui/internal/builder/sources"
	"tntui/internal/effect"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// Adapter converts one family of 5etools data (monsters, spells, ...) into
// pack entities. It reads parsed documents (T76), so the official data and
// a homebrew file go through the same code.
type Adapter interface {
	// Name identifies the adapter in reports, e.g. "monsters".
	Name() string
	// Files lists the official data files the adapter reads, relative to
	// the data directory.
	Files(dataDir string) ([]string, error)
	// Read returns the raw entities in docs: the adapter's files, in the
	// order Files gave them, then any homebrew documents. It may keep
	// lookups from them for Convert.
	Read(docs []Document) ([]RawEntity, error)
	// Convert turns a resolved raw entity into an index row and a body.
	// Kind, Name, Source, Edition and SameAs are filled in by the pipeline
	// when the row leaves them empty.
	Convert(e *RawEntity) (pack.IndexRow, any, error)
}

// Deriver is an optional Adapter extension: Derive adds (or reshapes)
// entities computed from others once _copy references are resolved, before
// _versions are expanded and version signals are set: specific magic
// variants built from generic variants and base items (T45), subraces
// merged into their races (T46). Derived entities are converted by the
// adapter that produces their kind.
type Deriver interface {
	Derive(s *Store, src *sources.Catalog) []Problem
}

// Problem is a non-fatal issue found during a build, for the build report.
type Problem struct {
	Stage string // load, copy, signals, convert, sources, write
	Ref   model.Ref
	Msg   string
}

func (p Problem) String() string {
	if p.Ref.IsZero() {
		return fmt.Sprintf("[%s] %s", p.Stage, p.Msg)
	}
	return fmt.Sprintf("[%s] %s %s: %s", p.Stage, p.Ref.Kind, p.Ref, p.Msg)
}

// PackSummary describes one written pack.
type PackSummary struct {
	ID       string
	Path     string
	Entities map[model.Kind]int
	Lore     map[model.Kind]int // entities with lore (T51)
}

// Result is what a build produced.
type Result struct {
	Packs    []PackSummary
	Problems []Problem
	Timings  []StageTiming
	Store    *Store      // the resolved raw entities, for reports
	Scripts  ScriptScan  // what entries do to a character
	Text     TextScan    // links and unknown markup in the written bodies
	SRD      *SRDSummary // SRD builds only (T54)
	// Kept lists packs in the output directory that tntui-pack build didn't
	// make (homebrew, or made in the app), left alone (T65); Overwritten
	// those replaced anyway because of Force.
	Kept, Overwritten []string
}

// StageTiming records how long a pipeline stage took.
type StageTiming struct {
	Stage    string
	Duration time.Duration
}

// Builder runs the pipeline.
type Builder struct {
	// DataDir is the 5etools data; "" reads none, for a homebrew file on
	// its own (T76).
	DataDir string
	// Homebrew documents are read with the data (T76). Only their sources'
	// packs are written, as homebrew, by BuildHomebrew.
	Homebrew       []Document
	Adapters       []Adapter
	BuilderVersion string
	Sources        *sources.Catalog // loaded from DataDir if nil

	// Stage hooks, for tests. They may record problems. ResolveCopies
	// defaults to ResolveCopies, then the Derivers, then ExpandVersions (a
	// hook replaces all three but the Derivers); Signals to SetSignals with
	// the built-in overrides.
	ResolveCopies func(s *Store) []Problem
	Signals       func(s *Store) []Problem // T12
	// NoLore skips reading lore (fluff, T51), for tests that don't need it.
	NoLore bool
	// SRD, if set, builds SRD packs only (T54): one per release.
	SRD []SRDEdition
	// Force overwrites packs tntui-pack build didn't make when they have the
	// id of a pack being built (T65). Without it the build refuses.
	Force bool

	// HomebrewEdition is the edition of a homebrew source that gives
	// neither its edition nor a release date.
	HomebrewEdition model.Edition

	srdCovers   map[string][]string // SRD source → the book sources its entities come from
	homebrewIDs map[string]bool     // lower-cased ids of the homebrew sources

	kindAdapter map[model.Kind]Adapter // which adapter converts each kind; set by load
}

// Store holds raw entities by ref key, in a stable order.
type Store struct {
	entities []*RawEntity
	byKey    map[string]*RawEntity
}

// Get returns the entity with the given ref, if loaded.
func (s *Store) Get(r model.Ref) (*RawEntity, bool) {
	e, ok := s.byKey[r.Key()]
	return e, ok
}

// All returns every entity in stable order.
func (s *Store) All() []*RawEntity { return s.entities }

// add stores e unless an entity with the same ref exists; it reports
// whether e was added.
// Add adds an entity, reporting false (and keeping the first) when one with
// the same reference exists.
func (s *Store) Add(e *RawEntity) bool { return s.add(e) }

func (s *Store) add(e *RawEntity) bool {
	k := e.Ref().Key()
	if _, dup := s.byKey[k]; dup {
		return false
	}
	s.byKey[k] = e
	s.entities = append(s.entities, e)
	return true
}

// Build runs the pipeline and writes packs to outDir, removing .pack files
// there that this build did not produce.
func (b *Builder) Build(outDir string) (*Result, error) {
	res := &Result{}
	stage := func(name string, start time.Time) {
		res.Timings = append(res.Timings, StageTiming{name, time.Since(start)})
	}

	start := time.Now()
	if b.Sources == nil {
		b.Sources = sources.Empty()
		if b.DataDir != "" {
			cat, err := sources.Load(b.DataDir)
			if err != nil {
				return nil, err
			}
			b.Sources = cat
		}
	}
	if len(b.Homebrew) > 0 {
		problems, err := b.homebrewSources()
		if err != nil {
			return nil, err
		}
		res.Problems = append(res.Problems, problems...)
	}
	store, problems, err := b.load()
	if err != nil {
		return nil, err
	}
	res.Problems = append(res.Problems, problems...)
	res.Store = store
	stage("load", start)

	start = time.Now()
	derive := func() {
		for _, a := range b.Adapters {
			if d, ok := a.(Deriver); ok {
				res.Problems = append(res.Problems, d.Derive(store, b.Sources)...)
			}
		}
	}
	if b.ResolveCopies != nil {
		res.Problems = append(res.Problems, b.ResolveCopies(store)...)
		derive()
	} else {
		templates := Templates{}
		if b.DataDir != "" {
			var err error
			if templates, err = LoadTemplates(b.DataDir); err != nil {
				return nil, err
			}
		}
		res.Problems = append(res.Problems, ResolveCopies(store, templates)...)
		derive()
		res.Problems = append(res.Problems, ExpandVersions(store, templates)...)
	}
	stage("copy", start)
	start = time.Now()
	signals := b.Signals
	if signals == nil {
		o, err := DefaultOverrides()
		if err != nil {
			return nil, err
		}
		if b.DataDir == "" {
			o = &Overrides{} // they name the books' entries
		}
		signals = func(s *Store) []Problem { return SetSignals(s, b.Sources, o) }
	}
	res.Problems = append(res.Problems, signals(store)...)
	stage("signals", start)

	start = time.Now()
	RetargetTables(store)
	stage("tables", start)

	start = time.Now()
	var fluff *Fluff
	if !b.NoLore && len(b.SRD) == 0 { // lore isn't SRD content
		var problems []Problem
		if fluff, problems, err = LoadFluff(b.DataDir, b.Homebrew...); err != nil {
			return nil, err
		}
		res.Problems = append(res.Problems, problems...)
	}
	stage("lore", start)

	start = time.Now()
	hand, err := handScripts()
	if err != nil {
		return nil, err
	}
	scripts := &scriptSetter{hand: hand, used: map[string]bool{}, scan: &res.Scripts}
	groups, problems := b.convert(store, fluff, scripts)
	res.Problems = append(res.Problems, problems...)
	if b.DataDir != "" && len(b.Homebrew) == 0 {
		scripts.unused(store)
	}
	stage("convert", start)

	if len(b.SRD) > 0 {
		start = time.Now()
		b.srdCovers = map[string][]string{}
		for _, ed := range b.SRD {
			b.Sources.Add(ed.Info)
		}
		var sum SRDSummary
		groups, sum = b.srdGroups(groups)
		res.SRD = &sum
		stage("srd", start)
	}

	writeScripts(groups, len(b.Homebrew) > 0)

	start = time.Now()
	covers := map[string][]string{}
	for srd, books := range b.srdCovers {
		for _, src := range books {
			covers[strings.ToLower(src)] = append(covers[strings.ToLower(src)], srd)
		}
	}
	res.Text = scanText(groups, covers)
	stage("links", start)

	start = time.Now()
	write := b.write
	if len(b.Homebrew) > 0 {
		write = b.writeHomebrew
	}
	packs, err := write(outDir, groups, res)
	if err != nil {
		return nil, err
	}
	res.Packs = packs
	stage("write", start)
	return res, nil
}

// load runs every adapter's Load and builds the store. Adapters run
// concurrently; their results are merged in adapter order.
func (b *Builder) load() (*Store, []Problem, error) {
	results := make([][]RawEntity, len(b.Adapters))
	errs := make([]error, len(b.Adapters))
	var wg sync.WaitGroup
	for i, a := range b.Adapters {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var docs []Document
			if b.DataDir != "" {
				files, err := a.Files(b.DataDir)
				if err != nil {
					errs[i] = err
					return
				}
				if docs, err = ReadDocuments(b.DataDir, files); err != nil {
					errs[i] = err
					return
				}
			}
			results[i], errs[i] = a.Read(append(docs, b.Homebrew...))
		}()
	}
	wg.Wait()
	store := &Store{byKey: map[string]*RawEntity{}}
	b.kindAdapter = map[model.Kind]Adapter{}
	var problems []Problem
	for i, a := range b.Adapters {
		if errs[i] != nil {
			return nil, nil, fmt.Errorf("adapter %s: %w", a.Name(), errs[i])
		}
		for j := range results[i] {
			e := &results[i][j]
			if other, ok := b.kindAdapter[e.Kind]; ok && other != a {
				return nil, nil, fmt.Errorf("adapters %s and %s both produce %s entities", other.Name(), a.Name(), e.Kind)
			}
			b.kindAdapter[e.Kind] = a
			if !store.add(e) {
				problems = append(problems, Problem{Stage: "load", Ref: e.Ref(), Msg: "duplicate entity (from " + e.File + "); kept the first"})
			}
		}
	}
	return store, problems, nil
}

type converted struct {
	row  pack.IndexRow
	body any
	lore *body.Lore
	raw  *RawEntity
	// effects are what it does to a character, until writeScripts.
	effects []effect.Effect
}

// convert converts every entity and groups the results by pack id.
func (b *Builder) convert(store *Store, fluff *Fluff, scripts *scriptSetter) (map[string][]converted, []Problem) {
	groups := map[string][]converted{}
	var problems []Problem
	unknownSources := map[string]bool{}
	for _, e := range store.All() {
		a := b.kindAdapter[e.Kind]
		if a == nil {
			problems = append(problems, Problem{Stage: "convert", Ref: e.Ref(), Msg: "no adapter for kind"})
			continue
		}
		row, body, err := a.Convert(e)
		if err != nil {
			problems = append(problems, Problem{Stage: "convert", Ref: e.Ref(), Msg: err.Error()})
			continue
		}
		if row.Kind == model.KindUnknown {
			row.Kind = e.Kind
		}
		if row.Name == "" {
			row.Name = e.Name
		}
		if row.Source == "" {
			row.Source = e.Source
		}
		if row.Edition == model.EditionUnknown {
			row.Edition = e.Edition
		}
		if row.SameAs == nil {
			row.SameAs = e.SameAs
		}
		if row.UpdatedAs == nil {
			row.UpdatedAs = e.UpdatedAs
		}
		effects := scripts.does(e, body)
		schema.Index(&row, body) // page, aliases and facets come from the body (T63)
		if info, ok := b.Sources.Lookup(row.Source); !ok || info.Kind == model.SourceUnknown {
			unknownSources[row.Source] = true
		}
		id := b.Sources.PackID(row.Source)
		groups[id] = append(groups[id], converted{row, body, fluff.For(e, store), e, effects})
	}
	for _, src := range sortedKeys(unknownSources) {
		problems = append(problems, Problem{Stage: "sources", Msg: "unclassified source " + src})
	}
	return groups, problems
}

// write writes one pack per group, in parallel, and removes stale packs.
func (b *Builder) write(outDir string, groups map[string][]converted, res *Result) ([]PackSummary, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	dataVersion := readDataVersion(b.DataDir)
	ids := sortedKeys(groups)
	others, err := notBuilt(outDir)
	if err != nil {
		return nil, err
	}
	var clash []string
	for _, id := range ids {
		if why, ok := others[id+".pack"]; ok {
			clash = append(clash, id+".pack ("+why+")")
		}
	}
	if len(clash) > 0 && !b.Force {
		return nil, fmt.Errorf("not overwriting packs tntui-pack build didn't make: %s; move them or use --force",
			strings.Join(clash, ", "))
	}
	res.Overwritten = clash
	for name := range others {
		if _, ours := groups[strings.TrimSuffix(name, ".pack")]; !ours {
			res.Kept = append(res.Kept, name)
		}
	}
	sort.Strings(res.Kept)
	summaries := make([]PackSummary, len(ids))
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			summaries[i], errs[i] = b.writePack(outDir, id, groups[id], dataVersion)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	if err := removeStale(outDir, summaries, others); err != nil {
		return nil, err
	}
	return summaries, nil
}

func (b *Builder) writePack(outDir, id string, items []converted, dataVersion string) (PackSummary, error) {
	m := pack.Manifest{ID: id, Name: id, BuilderVersion: b.BuilderVersion, DataVersion: dataVersion,
		SchemaVersion: schema.Version, Origin: pack.OriginOfficial, CreatedBy: pack.CreatedByBuild}
	return b.writePackAs(outDir, m, items)
}

// writePackAs writes items as the pack m describes; it fills in the
// pack's name and sources and locks it.
func (b *Builder) writePackAs(outDir string, m pack.Manifest, items []converted) (PackSummary, error) {
	id := m.ID
	sort.Slice(items, func(i, j int) bool {
		a, c := items[i].row, items[j].row
		if a.Kind != c.Kind {
			return a.Kind < c.Kind
		}
		if ak, ck := model.NameKey(a.Ref().Name), model.NameKey(c.Ref().Name); ak != ck {
			return ak < ck
		}
		return a.Source < c.Source
	})
	m.SetLocked(true)
	if info, ok := b.Sources.Lookup(id); ok {
		m.Name = info.Name
	}
	for _, ed := range b.SRD {
		if ed.Info.ID == id {
			m.License, m.SRDOf = ed.License, b.srdCovers[id]
		}
	}
	seen := map[string]bool{}
	for _, it := range items {
		if seen[strings.ToLower(it.row.Source)] {
			continue
		}
		seen[strings.ToLower(it.row.Source)] = true
		info, ok := b.Sources.Lookup(it.row.Source)
		if !ok {
			info = model.SourceInfo{ID: it.row.Source, Abbrev: it.row.Source}
		}
		m.Sources = append(m.Sources, info)
	}
	sort.Slice(m.Sources, func(i, j int) bool { return m.Sources[i].ID < m.Sources[j].ID })

	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		return PackSummary{}, err
	}
	sum := PackSummary{ID: id, Path: filepath.Join(outDir, id+".pack"), Entities: map[model.Kind]int{}, Lore: map[model.Kind]int{}}
	for _, it := range items {
		var lore any // a nil *body.Lore must stay an untyped nil
		if it.lore != nil {
			lore = it.lore
			sum.Lore[it.row.Kind]++
		}
		if err := w.AddEntityWithLore(it.row, it.body, lore); err != nil {
			return PackSummary{}, err
		}
		sum.Entities[it.row.Kind]++
	}
	if err := w.WriteFile(sum.Path); err != nil {
		return PackSummary{}, fmt.Errorf("write pack %s: %w", id, err)
	}
	return sum, nil
}

// notBuilt maps the .pack files in dir that tntui-pack build didn't make (or
// whose manifest can't be read) to why.
func notBuilt(dir string) (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.pack"))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, p := range paths {
		r, err := pack.Open(p)
		if err != nil {
			out[filepath.Base(p)] = "unreadable: " + err.Error()
			continue
		}
		m, err := r.Manifest()
		r.Close()
		switch {
		case err != nil:
			out[filepath.Base(p)] = "unreadable: " + err.Error()
		case !m.Built():
			out[filepath.Base(p)] = m.OriginLabel() + ", made in the app"
		}
	}
	return out, nil
}

// removeStale deletes .pack files in dir that are not in written, except
// the ones tntui-pack build didn't make.
func removeStale(dir string, written []PackSummary, others map[string]string) error {
	keep := map[string]bool{}
	for _, s := range written {
		keep[filepath.Base(s.Path)] = true
	}
	existing, err := filepath.Glob(filepath.Join(dir, "*.pack"))
	if err != nil {
		return err
	}
	for _, p := range existing {
		if _, other := others[filepath.Base(p)]; !keep[filepath.Base(p)] && !other {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// readDataVersion returns the 5etools release from package.json next to the
// data directory, or "" if unavailable.
func readDataVersion(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	pkg, err := ReadJSON(filepath.Join(dataDir, "..", "package.json"))
	if err != nil {
		return ""
	}
	v, _ := pkg["version"].(string)
	return v
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
