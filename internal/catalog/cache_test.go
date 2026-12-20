package catalog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func names(c *Catalog) map[string]bool {
	out := map[string]bool{}
	for i := range c.Entities {
		out[c.Entities[i].Row.Name+"|"+c.Entities[i].Row.Source] = true
	}
	return out
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "MM.pack", "MM", mon("Goblin", "MM"), mon("Lich", "MM"))
	writePack(t, dir, "XMM.pack", "XMM", mon("Goblin Warrior", "XMM"))
	cachePath := filepath.Join(dir, CacheName)

	// The first load reads the packs and writes the cache.
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("no cache written: %v", err)
	}
	if got := readCache(dir); len(got) != 2 {
		t.Fatalf("cache has %d entries", len(got))
	}

	// The second load uses it (it checks names only): proven by
	// overwriting MM.pack in place with a pack holding something else.
	stat, _ := os.Stat(filepath.Join(dir, "MM.pack"))
	writePack(t, dir, "MM.pack", "MM", mon("Gobl1n", "MM"), mon("L1ch", "MM"))
	os.Chtimes(filepath.Join(dir, "MM.pack"), stat.ModTime(), stat.ModTime().Add(time.Second))
	c, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := names(c); !n["Goblin|MM"] || n["Gobl1n|MM"] {
		t.Fatalf("not loaded from the cache: %v", n)
	}
	// Changed catches it, and Reload reads it from disk and fixes the
	// cache.
	if ch := c.Changed(); len(ch) != 1 || ch[0] != "MM.pack" {
		t.Errorf("Changed = %v", ch)
	}
	old := c
	c, err = c.Reload(c.Changed())
	old.Close()
	if err != nil {
		t.Fatal(err)
	}
	if n := names(c); !n["Gobl1n|MM"] {
		t.Errorf("after Reload: %v", n)
	}
	c.Close()
	c, _ = Load(dir)
	if n := names(c); !n["Gobl1n|MM"] {
		t.Errorf("cache not rewritten by Reload: %v", n)
	}
	// Bodies come from the packs themselves.
	id, _ := c.Resolve(ref("Gobl1n", "MM"))
	var b body
	if err := c.Body(id, &b); err != nil || b.Name != "Gobl1n@MM" {
		t.Errorf("body %+v, %v", b, err)
	}
	if ch := c.Changed(); len(ch) != 0 {
		t.Errorf("fresh load changed: %v", ch)
	}
	c.Close()

	// A new pack is read from disk and added to the cache.
	writePack(t, dir, "VGM.pack", "VGM", mon("Beholder", "VGM"))
	c, _ = Load(dir)
	if n := names(c); !n["Beholder|VGM"] || !n["Goblin Warrior|XMM"] {
		t.Errorf("with a new pack: %v", n)
	}
	c.Close()
	if got := readCache(dir); len(got) != 3 {
		t.Errorf("cache not rewritten: %d entries", len(got))
	}

	// A corrupt cache is ignored and replaced.
	data, _ := os.ReadFile(cachePath)
	data[len(data)/2] ^= 0xff
	os.WriteFile(cachePath, data, 0o644)
	if readCache(dir) != nil {
		t.Error("corrupt cache accepted")
	}
	c, _ = Load(dir)
	if n := names(c); len(n) != 4 {
		t.Errorf("with a corrupt cache: %v", n)
	}
	c.Close()
	if readCache(dir) == nil {
		t.Error("corrupt cache not replaced")
	}

	// A removed pack disappears.
	os.Remove(filepath.Join(dir, "VGM.pack"))
	c, _ = Load(dir)
	if n := names(c); n["Beholder|VGM"] {
		t.Error("removed pack still loaded")
	}
	c.Close()
}

func TestRebuildCache(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "MM.pack", "MM", mon("Goblin", "MM"))
	if err := RebuildCache(dir); err != nil {
		t.Fatal(err)
	}
	if got := readCache(dir); len(got) != 1 {
		t.Errorf("cache %v", got)
	}
}
