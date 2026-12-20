package pack

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// FormatVersion is the pack format version this code writes and reads.
// Bump it only for changes that old readers cannot ignore; adding a new
// section type does not need a bump (see docs/pack-format.md).
const FormatVersion uint16 = 2

// magic identifies a pack file.
var magic = [8]byte{'D', 'N', 'D', 'P', 'A', 'C', 'K', 0}

const (
	headerSize     = 16 // magic(8) + version(2) + section count(2) + reserved(4)
	tableEntrySize = 32 // id(4) + codec(4) + offset(8) + length(8) + crc32(4) + reserved(4)
	maxSections    = 64
)

// SectionID identifies a section's content.
type SectionID uint32

// Section ids. Readers ignore ids they do not know.
const (
	SectionManifest SectionID = 1
	SectionIndex    SectionID = 2
	SectionBodies   SectionID = 3
	// SectionLore holds entities' lore (fluff), T51. Optional: older
	// readers skip it, and a pack without lore has none.
	SectionLore SectionID = 4
)

// Codec says how a section's bytes are encoded on disk.
type Codec uint32

// Codecs.
const (
	CodecRaw  Codec = 0
	CodecZstd Codec = 1
)

// Errors returned when opening a pack.
var (
	ErrNotPack            = errors.New("not a pack file")
	ErrUnsupportedVersion = errors.New("unsupported pack format version")
	ErrCorrupt            = errors.New("corrupt pack file")
	ErrNoSection          = errors.New("section not present")
)

// sectionEntry is one row of the section table.
type sectionEntry struct {
	ID     SectionID
	Codec  Codec
	Offset uint64
	Length uint64
	CRC    uint32
}

// Writer assembles a pack in memory and writes it out.
type Writer struct {
	sections []writerSection
	entities []pendingEntity // encoded into index and bodies sections on write
}

type writerSection struct {
	id    SectionID
	codec Codec
	data  []byte
}

// AddSection adds a section. data must already be encoded with codec. Adding
// the same id twice replaces the earlier section.
func (w *Writer) AddSection(id SectionID, codec Codec, data []byte) {
	for i := range w.sections {
		if w.sections[i].id == id {
			w.sections[i] = writerSection{id, codec, data}
			return
		}
	}
	w.sections = append(w.sections, writerSection{id, codec, data})
}

// WriteTo writes the pack. Sections are written in id order so output is
// deterministic.
func (w *Writer) WriteTo(out io.Writer) (int64, error) {
	w.flushEntities()
	if len(w.sections) > maxSections {
		return 0, fmt.Errorf("too many sections: %d", len(w.sections))
	}
	secs := append([]writerSection(nil), w.sections...)
	sort.Slice(secs, func(i, j int) bool { return secs[i].id < secs[j].id })

	head := make([]byte, headerSize+tableEntrySize*len(secs))
	copy(head, magic[:])
	binary.LittleEndian.PutUint16(head[8:], FormatVersion)
	binary.LittleEndian.PutUint16(head[10:], uint16(len(secs)))
	offset := uint64(len(head))
	for i, s := range secs {
		e := head[headerSize+i*tableEntrySize:]
		binary.LittleEndian.PutUint32(e[0:], uint32(s.id))
		binary.LittleEndian.PutUint32(e[4:], uint32(s.codec))
		binary.LittleEndian.PutUint64(e[8:], offset)
		binary.LittleEndian.PutUint64(e[16:], uint64(len(s.data)))
		binary.LittleEndian.PutUint32(e[24:], crc32.ChecksumIEEE(s.data))
		offset += uint64(len(s.data))
	}

	var total int64
	n, err := out.Write(head)
	total += int64(n)
	if err != nil {
		return total, err
	}
	for _, s := range secs {
		n, err := out.Write(s.data)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// WriteFile writes the pack to path atomically (via a temp file and rename).
func (w *Writer) WriteFile(path string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pack-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := w.WriteTo(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Reader reads a pack. It reads the header and section table on open and
// everything else on demand, so opening is cheap.
type Reader struct {
	r        io.ReaderAt
	closer   io.Closer
	version  uint16
	sections map[SectionID]sectionEntry
	bodies   bodyStore
	lore     loreStore

	// Set by Open and OpenPrefix: the file's size and modification time
	// when opened, and its leading bytes through the manifest and index
	// (what loading reads), for a catalog cache.
	size    int64
	modTime time.Time
	prefix  []byte
}

// Open opens the pack file at path. It reads the header, section table,
// manifest and index in one go and closes the file; body reads reopen it
// on demand (see lazyFile), so loading many packs never holds many files
// open.
func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	pre := newPrefetchReader(f, st.Size())
	r, err := NewReader(pre, st.Size())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// Make sure the manifest and index are in memory before closing: the
	// largest packs' indexes run past the first prefetchSize bytes.
	end := int64(0)
	for _, id := range []SectionID{SectionManifest, SectionIndex} {
		if s, ok := r.sections[id]; ok {
			end = max(end, int64(s.Offset+s.Length))
		}
	}
	if err := pre.extend(end); err != nil {
		return nil, fmt.Errorf("%s: %w: %v", path, ErrCorrupt, err)
	}
	lf := &lazyFile{path: path}
	pre.r = lf
	r.closer = lf
	r.size, r.modTime = st.Size(), st.ModTime()
	r.prefix = pre.buf[:min(max(end, r.tableEnd()), int64(len(pre.buf)))]
	return r, nil
}

// OpenPrefix opens a pack from its leading bytes as returned by Prefix,
// e.g. kept in a cache, without touching the file: the manifest and index
// read from prefix; bodies are read from the file on demand. size and
// modTime are the file's when prefix was taken.
func OpenPrefix(path string, size int64, modTime time.Time, prefix []byte) (*Reader, error) {
	lf := &lazyFile{path: path}
	pre := &prefetchReader{r: lf, buf: prefix}
	r, err := NewReader(pre, size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, id := range []SectionID{SectionManifest, SectionIndex} {
		if s, ok := r.sections[id]; ok && int64(s.Offset+s.Length) > int64(len(prefix)) {
			return nil, fmt.Errorf("%s: %w: cached prefix too short", path, ErrCorrupt)
		}
	}
	r.closer = lf
	r.size, r.modTime, r.prefix = size, modTime, prefix
	return r, nil
}

// tableEnd is where the section table ends.
func (p *Reader) tableEnd() int64 { return headerSize + int64(len(p.sections))*tableEntrySize }

// Prefix returns the file's leading bytes that loading reads (see
// OpenPrefix). Size and ModTime are the file's when it was opened.
func (p *Reader) Prefix() []byte     { return p.prefix }
func (p *Reader) Size() int64        { return p.size }
func (p *Reader) ModTime() time.Time { return p.modTime }

// prefetchSize is how much of a pack Open reads up front. Sections are
// written in id order, so the header, section table, manifest and index
// come first; one read covers them for all but the largest packs. This
// matters on slow filesystems (e.g. a Windows drive under WSL), where each
// read is a round trip.
var prefetchSize int64 = 16 << 10 // a var so tests can shrink it

// prefetchReader serves reads within the file's first prefetchSize bytes
// from memory and passes others through.
type prefetchReader struct {
	r   io.ReaderAt
	buf []byte
	err error // from the prefetch read, returned for reads inside it
}

func newPrefetchReader(r io.ReaderAt, size int64) *prefetchReader {
	n := min(size, prefetchSize)
	buf := make([]byte, n)
	got, err := r.ReadAt(buf, 0)
	if err == io.EOF && int64(got) == n {
		err = nil
	}
	return &prefetchReader{r: r, buf: buf[:got], err: err}
}

// extend reads up to end into the buffer, if it doesn't reach that far.
func (p *prefetchReader) extend(end int64) error {
	if p.err != nil || end <= int64(len(p.buf)) {
		return p.err
	}
	more := make([]byte, end-int64(len(p.buf)))
	if _, err := p.r.ReadAt(more, int64(len(p.buf))); err != nil {
		return err
	}
	p.buf = append(p.buf, more...)
	return nil
}

func (p *prefetchReader) ReadAt(b []byte, off int64) (int, error) {
	if off >= 0 && off+int64(len(b)) <= int64(len(p.buf)) {
		return copy(b, p.buf[off:]), nil
	}
	if p.err != nil && off < int64(len(p.buf)) {
		return 0, p.err
	}
	return p.r.ReadAt(b, off)
}

// NewReader reads a pack of the given size from r.
func NewReader(r io.ReaderAt, size int64) (*Reader, error) {
	var head [headerSize]byte
	if _, err := r.ReadAt(head[:], 0); err != nil {
		if size < headerSize {
			return nil, ErrNotPack
		}
		return nil, fmt.Errorf("%w: reading header: %v", ErrCorrupt, err)
	}
	if [8]byte(head[:8]) != magic {
		return nil, ErrNotPack
	}
	version := binary.LittleEndian.Uint16(head[8:])
	if version != FormatVersion {
		return nil, fmt.Errorf("%w: file has version %d, this build reads version %d", ErrUnsupportedVersion, version, FormatVersion)
	}
	count := int(binary.LittleEndian.Uint16(head[10:]))
	if count > maxSections {
		return nil, fmt.Errorf("%w: %d sections", ErrCorrupt, count)
	}
	table := make([]byte, count*tableEntrySize)
	if _, err := r.ReadAt(table, headerSize); err != nil {
		return nil, fmt.Errorf("%w: reading section table: %v", ErrCorrupt, err)
	}
	p := &Reader{r: r, version: version, sections: make(map[SectionID]sectionEntry, count)}
	for i := 0; i < count; i++ {
		e := table[i*tableEntrySize:]
		s := sectionEntry{
			ID:     SectionID(binary.LittleEndian.Uint32(e[0:])),
			Codec:  Codec(binary.LittleEndian.Uint32(e[4:])),
			Offset: binary.LittleEndian.Uint64(e[8:]),
			Length: binary.LittleEndian.Uint64(e[16:]),
			CRC:    binary.LittleEndian.Uint32(e[24:]),
		}
		if s.Offset > uint64(size) || s.Length > uint64(size)-s.Offset {
			return nil, fmt.Errorf("%w: section %d extends past end of file", ErrCorrupt, s.ID)
		}
		p.sections[s.ID] = s
	}
	return p, nil
}

// Close closes the underlying file, if the Reader was created by Open.
func (p *Reader) Close() error {
	if p.closer == nil {
		return nil
	}
	return p.closer.Close()
}

// Version returns the file's format version.
func (p *Reader) Version() uint16 { return p.version }

// HasSection reports whether the pack contains a section.
func (p *Reader) HasSection(id SectionID) bool {
	_, ok := p.sections[id]
	return ok
}

// Section reads a whole section, verifying its checksum, and returns its
// bytes still encoded with the returned codec.
func (p *Reader) Section(id SectionID) ([]byte, Codec, error) {
	s, ok := p.sections[id]
	if !ok {
		return nil, 0, fmt.Errorf("%w: %d", ErrNoSection, id)
	}
	buf := make([]byte, s.Length)
	if _, err := p.r.ReadAt(buf, int64(s.Offset)); err != nil {
		return nil, 0, fmt.Errorf("%w: reading section %d: %v", ErrCorrupt, id, err)
	}
	if crc32.ChecksumIEEE(buf) != s.CRC {
		return nil, 0, fmt.Errorf("%w: section %d checksum mismatch", ErrCorrupt, id)
	}
	return buf, s.Codec, nil
}

// SectionReader returns a reader over part of a section without reading or
// checksumming the whole of it; used for lazily decoded body blocks.
func (p *Reader) SectionReader(id SectionID) (*io.SectionReader, Codec, error) {
	s, ok := p.sections[id]
	if !ok {
		return nil, 0, fmt.Errorf("%w: %d", ErrNoSection, id)
	}
	return io.NewSectionReader(p.r, int64(s.Offset), int64(s.Length)), s.Codec, nil
}
