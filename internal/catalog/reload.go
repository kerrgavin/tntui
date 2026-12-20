package catalog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Reloading (T67): the app polls Changed off the UI thread, builds a new
// catalog with Reload, and swaps it in, copying the source and edition
// filter with CopyFilter.

// stamp is what Changed compares: a file's size and modification time.
type stamp struct {
	size    int64
	modTime time.Time
}

func statStamp(path string) (stamp, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return stamp{}, false
	}
	return stamp{st.Size(), st.ModTime()}, true
}

func (c *Catalog) markSkipped(path string) {
	if c.skipped == nil {
		c.skipped = map[string]stamp{}
	}
	c.skipped[filepath.Base(path)], _ = statStamp(path)
}

// Changed returns the .pack files added, removed or changed (size or
// modification time) since the catalog was loaded, by file name, sorted.
// That includes packs loaded from a cache entry older than the file. It
// stats every pack, so run it off the UI thread; it only reads what Load
// set, so that's safe.
func (c *Catalog) Changed() []string {
	if c.dir == "" {
		return nil
	}
	paths, err := filepath.Glob(filepath.Join(c.dir, "*.pack"))
	if err != nil {
		return nil
	}
	loaded := make(map[string]*Pack, len(c.Packs))
	for _, p := range c.Packs {
		loaded[filepath.Base(p.Path)] = p
	}
	var out []string
	present := make(map[string]bool, len(paths))
	for _, path := range paths {
		name := filepath.Base(path)
		present[name] = true
		now, ok := statStamp(path)
		if !ok {
			continue // gone since the listing; the next poll sees it
		}
		if p, ok := loaded[name]; ok {
			if now.size != p.reader.Size() || !now.modTime.Equal(p.reader.ModTime()) {
				out = append(out, name)
			}
			continue
		}
		if then, ok := c.skipped[name]; ok && then == now {
			continue // still the file that was skipped
		}
		out = append(out, name)
	}
	for name := range loaded {
		if !present[name] {
			out = append(out, name)
		}
	}
	for name := range c.skipped {
		if !present[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Reload loads the catalog's directory again as a new catalog, reading
// the changed packs (from Changed) from disk and the rest from the cache,
// which it rewrites in the background. The receiver is left as it was, for the caller to
// close once the new one is in use. Filters aren't copied: CopyFilter does
// that, on the thread that changes them.
func (c *Catalog) Reload(changed []string) (*Catalog, error) {
	fresh := make(map[string]bool, len(changed))
	for _, n := range changed {
		fresh[n] = true
	}
	return load(c.dir, fresh, true) // the cache write isn't worth waiting for (T67)
}

// Dir returns the directory the catalog was loaded from.
func (c *Catalog) Dir() string { return c.dir }

// CopyFilter sets the edition and enabled sources to from's. Sources from
// doesn't have (a new pack) are enabled.
func (c *Catalog) CopyFilter(from *Catalog) {
	off := map[string]bool{}
	all := true
	for _, s := range from.versions.sources {
		if !s.enabled {
			off[strings.ToLower(s.info.ID)] = true
			all = false
		}
	}
	var ids []string // nil: all
	if !all {
		ids = []string{}
		for _, s := range c.versions.sources {
			if !off[strings.ToLower(s.info.ID)] {
				ids = append(ids, s.info.ID)
			}
		}
	}
	if c.versions.bookFirst != from.versions.bookFirst {
		c.versions.bookFirst = from.versions.bookFirst
		c.sortGroups()
	}
	c.SetFilter(ids, from.Edition())
}
