// Package sources classifies 5etools sources (books, adventures, and the
// odd extras) and decides which pack each source's entities go in.
package sources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tntui/internal/model"
)

// Catalog holds classified source metadata. Lookups are case-insensitive,
// because 5etools references sources in mixed case ("phb", "XPHB").
type Catalog struct {
	byID map[string]model.SourceInfo // key: lower-cased id
}

// rawSource is the subset of a books.json / adventures.json entry we use.
type rawSource struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Published    string `json:"published"`
	Group        string `json:"group"`
	ParentSource string `json:"parentSource"`
}

// Load reads books.json and adventures.json from the 5etools data
// directory and applies the tables in tables.go.
func Load(dataDir string) (*Catalog, error) {
	var books struct{ Book []rawSource }
	var advs struct{ Adventure []rawSource }
	if err := readJSON(filepath.Join(dataDir, "books.json"), &books); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dataDir, "adventures.json"), &advs); err != nil {
		return nil, err
	}
	return build(books.Book, advs.Adventure)
}

func build(books, adventures []rawSource) (*Catalog, error) {
	c := &Catalog{byID: map[string]model.SourceInfo{}}
	add := func(r rawSource, kind model.SourceKind) error {
		info, err := newInfo(r, kind)
		if err != nil {
			return err
		}
		c.byID[strings.ToLower(info.ID)] = info
		return nil
	}
	for _, b := range books {
		kind := model.SourceRulebook
		if !rulebookGroups[b.Group] {
			kind = model.SourceUnknown // a new books.json group: surfaces in the build report
		}
		if err := add(b, kind); err != nil {
			return nil, err
		}
	}
	for _, a := range adventures {
		if err := add(a, model.SourceAdventure); err != nil {
			return nil, err
		}
	}
	for _, e := range extraSources {
		if _, dup := c.byID[strings.ToLower(e.ID)]; dup {
			return nil, fmt.Errorf("extra source %s is now in books/adventures.json; remove it from tables.go", e.ID)
		}
		if err := add(rawSource{ID: e.ID, Name: e.Name, Published: e.Published, Group: e.Group}, e.Kind); err != nil {
			return nil, err
		}
	}
	for alias, target := range aliases {
		info, ok := c.byID[strings.ToLower(target)]
		if !ok {
			continue // leaves the alias unclassified; the build report lists it
		}
		info.ID, info.Abbrev = alias, alias
		c.byID[strings.ToLower(alias)] = info
	}
	return c, nil
}

func newInfo(r rawSource, kind model.SourceKind) (model.SourceInfo, error) {
	if r.ID == "" {
		return model.SourceInfo{}, fmt.Errorf("source %q has no id", r.Name)
	}
	info := model.SourceInfo{ID: r.ID, Name: r.Name, Abbrev: r.ID, Group: r.Group, Kind: kind, ParentID: r.ParentSource}
	if r.Published != "" {
		t, err := time.Parse("2006-01-02", r.Published)
		if err != nil {
			return info, fmt.Errorf("source %s: bad published date %q", r.ID, r.Published)
		}
		info.Published = t
	}
	info.Edition = edition(r.ID, r.Published)
	return info, nil
}

// edition applies editionOverrides, then the publish-date rule.
func edition(id, published string) model.Edition {
	if e, ok := editionOverrides[id]; ok {
		return e
	}
	if published == "" {
		return model.EditionUnknown
	}
	if published >= edition2024Start { // ISO dates compare correctly as strings
		return model.EditionOne
	}
	return model.EditionClassic
}

// Empty is a catalog with no sources, for reading a homebrew file without
// the 5etools data (T76).
func Empty() *Catalog { return &Catalog{byID: map[string]model.SourceInfo{}} }

// EditionOf is the rules edition of a source published on that date
// (YYYY-MM-DD): 2024 from the 2024 Player's Handbook on.
func EditionOf(published string) model.Edition { return edition("", published) }

// Add registers a source that isn't in the 5etools lists, e.g. an SRD
// release (T54).
func (c *Catalog) Add(info model.SourceInfo) {
	c.byID[strings.ToLower(info.ID)] = info
}

// Lookup returns a source's metadata.
func (c *Catalog) Lookup(id string) (model.SourceInfo, bool) {
	info, ok := c.byID[strings.ToLower(id)]
	return info, ok
}

// PackID returns the id of the pack a source's entities belong in: the
// source itself, or its outermost parent for parts of an anthology, boxed
// set or book (PLAN D13). Unknown sources map to themselves.
func (c *Catalog) PackID(id string) string {
	info, ok := c.Lookup(id)
	if !ok {
		return id
	}
	for seen := 0; info.ParentID != "" && seen < 8; seen++ {
		parent, ok := c.Lookup(info.ParentID)
		if !ok {
			return info.ParentID
		}
		info = parent
	}
	return info.ID
}

// Unknown returns the ids in ids that are not classified, sorted and
// de-duplicated, for the build report.
func (c *Catalog) Unknown(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		info, ok := c.Lookup(id)
		if (ok && info.Kind != model.SourceUnknown) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
