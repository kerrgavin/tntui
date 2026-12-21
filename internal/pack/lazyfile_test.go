package pack

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Many packs read in turn never hold more than maxOpenFiles open, and
// reads stay correct as files are closed and reopened.
func TestLazyFilesBounded(t *testing.T) {
	data := buildEntityPack(t, 50)
	dir := t.TempDir()
	var readers []*Reader
	for i := range 3 * maxOpenFiles {
		path := filepath.Join(dir, "p"+string(rune('a'+i%26))+string(rune('a'+i/26))+".pack")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		r, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		readers = append(readers, r)
	}
	if n := openCount(); n != 0 {
		t.Errorf("%d files open after opening (want 0: Open closes)", n)
	}
	for round := range 2 {
		for i, r := range readers {
			rows, err := r.Index()
			if err != nil {
				t.Fatal(err)
			}
			var b testBody
			if err := r.Body(rows[(i+round)%50], &b); err != nil {
				t.Fatalf("pack %d: %v", i, err)
			}
			if !reflect.DeepEqual(b, testBodyFor((i+round)%50)) {
				t.Errorf("pack %d: wrong body", i)
			}
			if n := openCount(); n > maxOpenFiles {
				t.Fatalf("%d files open", n)
			}
		}
	}
	for _, r := range readers {
		r.Close()
	}
	if n := openCount(); n != 0 {
		t.Errorf("%d files open after Close", n)
	}
	// A closed reader's file stays closed.
	if _, err := (&lazyFile{path: readers[0].closer.(*lazyFile).path, closed: true}).ReadAt(make([]byte, 1), 0); err == nil {
		t.Error("read from a closed file succeeded")
	}
}

// OpenPrefix serves the manifest and index from the prefix alone.
func TestOpenPrefix(t *testing.T) {
	data := buildEntityPack(t, 200)
	path := filepath.Join(t.TempDir(), "x.pack")
	os.WriteFile(path, data, 0o644)
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	prefix, size, mod := r.Prefix(), r.Size(), r.ModTime()
	r.Close()
	if int64(len(prefix)) >= size {
		t.Errorf("prefix is the whole file (%d of %d bytes)", len(prefix), size)
	}
	// With the file gone, the index still loads; bodies need the file.
	os.Rename(path, path+".moved")
	p, err := OpenPrefix(path, size, mod, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Manifest(); err != nil {
		t.Error(err)
	}
	rows, err := p.Index()
	if err != nil || len(rows) != 200 {
		t.Fatalf("index from prefix: %d rows, %v", len(rows), err)
	}
	if err := p.Body(rows[0], new(testBody)); err == nil {
		t.Error("body read without the file")
	}
	p.Close()
	os.Rename(path+".moved", path)
	p, _ = OpenPrefix(path, size, mod, prefix)
	var b testBody
	if err := p.Body(rows[7], &b); err != nil || !reflect.DeepEqual(b, testBodyFor(7)) {
		t.Errorf("body after the file returned: %v", err)
	}
	p.Close()
	if _, err := OpenPrefix(path, size, mod, prefix[:len(prefix)/2]); err == nil {
		t.Error("short prefix accepted")
	}
}
