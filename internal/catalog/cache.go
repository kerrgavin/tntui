package catalog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"time"

	"tntui/internal/pack"
)

// The catalog cache (PLAN §4, T41) keeps, in one file next to the packs,
// each pack's leading bytes that loading reads (header, section table,
// manifest, index) with the size and modification time the pack had.
// Loading then reads one file instead of opening every pack: on a Windows
// drive under WSL each open is a round trip, ~0.3 ms, and there are 100+
// packs. Bodies are still read from the packs, on demand.
//
// Validity: a cached entry is used when a pack of that name is in the
// directory (one listing, no per-file stat). Packs the cache doesn't know
// are opened as usual, and the cache is rewritten. A pack overwritten in
// place under the same name is caught by Changed, which the app runs in
// the background after the first frame and every few seconds; Reload then
// reads it from disk and rewrites the cache (T67).

// CacheName is the cache file's name inside the packs directory.
const CacheName = ".catalog-cache"

var cacheMagic = [8]byte{'D', 'N', 'D', 'C', 'A', 'C', 'H', 'E'}

// cacheVersion changes when the cache layout does; the pack format version
// is stored too, so packs of a new format never load from an old cache.
const cacheVersion = 1

type cacheEntry struct {
	size    int64
	modTime time.Time
	prefix  []byte
}

// readCache returns the cached entries by pack file name, or nil when
// there is no usable cache.
func readCache(dir string) map[string]cacheEntry {
	data, err := os.ReadFile(filepath.Join(dir, CacheName))
	if err != nil || len(data) < 16 {
		return nil
	}
	body, sum := data[:len(data)-4], binary.LittleEndian.Uint32(data[len(data)-4:])
	if crc32.ChecksumIEEE(body) != sum || !bytes.Equal(body[:8], cacheMagic[:]) {
		return nil
	}
	if binary.LittleEndian.Uint16(body[8:]) != cacheVersion || binary.LittleEndian.Uint16(body[10:]) != pack.FormatVersion {
		return nil
	}
	b := body[12:]
	uv := func() uint64 {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			b = nil
			return 0
		}
		b = b[n:]
		return v
	}
	bytesOf := func() []byte {
		n := uv()
		if n > uint64(len(b)) {
			b = nil
			return nil
		}
		out := b[:n:n]
		b = b[n:]
		return out
	}
	n := uv()
	out := make(map[string]cacheEntry, n)
	for range n {
		name := string(bytesOf())
		size := int64(uv())
		mod := time.Unix(0, int64(uv()))
		prefix := bytesOf()
		if b == nil {
			return nil
		}
		out[name] = cacheEntry{size: size, modTime: mod, prefix: prefix}
	}
	return out
}

// writeCache writes the loaded packs' entries, replacing the cache
// atomically. Errors (e.g. a read-only directory) only mean the next
// launch reads the packs again.
func writeCache(dir string, packs []*Pack) error {
	entries := make(map[string]cacheEntry, len(packs))
	for _, p := range packs {
		r := p.reader
		entries[filepath.Base(p.Path)] = cacheEntry{size: r.Size(), modTime: r.ModTime(), prefix: r.Prefix()}
	}
	return writeEntries(dir, entries)
}

// UpdateCache refreshes one pack's entry in its folder's catalog cache
// after the pack was written, or drops it when the file is gone, so the
// next Load doesn't read a stale entry (the cache is trusted by name).
// Whatever writes packs outside a build calls it: the store's saves and
// restores, tntui-pack lock and unlock. With no cache there is nothing to do.
func UpdateCache(path string) error {
	dir, name := filepath.Dir(path), filepath.Base(path)
	cache := readCache(dir)
	if cache == nil {
		return nil
	}
	if r, err := pack.Open(path); err == nil {
		cache[name] = cacheEntry{size: r.Size(), modTime: r.ModTime(), prefix: r.Prefix()}
		r.Close()
	} else {
		delete(cache, name)
	}
	return writeEntries(dir, cache)
}

// writeEntries writes a cache holding entries, in name order.
func writeEntries(dir string, entries map[string]cacheEntry) error {
	names := make([]string, 0, len(entries))
	for n := range entries {
		names = append(names, n)
	}
	sort.Strings(names)
	var b []byte
	b = append(b, cacheMagic[:]...)
	b = binary.LittleEndian.AppendUint16(b, cacheVersion)
	b = binary.LittleEndian.AppendUint16(b, pack.FormatVersion)
	b = binary.AppendUvarint(b, uint64(len(names)))
	for _, name := range names {
		e := entries[name]
		b = binary.AppendUvarint(b, uint64(len(name)))
		b = append(b, name...)
		b = binary.AppendUvarint(b, uint64(e.size))
		b = binary.AppendUvarint(b, uint64(e.modTime.UnixNano()))
		b = binary.AppendUvarint(b, uint64(len(e.prefix)))
		b = append(b, e.prefix...)
	}
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
	tmp, err := os.CreateTemp(dir, CacheName+"-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, CacheName)); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// openCached opens a pack from its cache entry.
func openCached(path string, e cacheEntry) (*Pack, []pack.IndexRow, error) {
	r, err := pack.OpenPrefix(path, e.size, e.modTime, e.prefix)
	if err != nil {
		return nil, nil, err
	}
	return finishOpen(path, r)
}

// RebuildCache rewrites the catalog cache for dir from the packs, e.g.
// after building them, so the next launch reads one file.
func RebuildCache(dir string) error {
	if err := os.Remove(filepath.Join(dir, CacheName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	c, err := Load(dir)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := os.Stat(filepath.Join(dir, CacheName)); err != nil {
		return writeCache(dir, c.Packs) // report why it wasn't written
	}
	return nil
}
