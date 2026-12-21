package pack

import (
	"encoding/binary"
	"fmt"
	"sort"
	"unsafe"

	"tntui/internal/model"
)

// IndexRow is the always-loaded summary of one entity: enough to list,
// search, filter and group it without decoding its body.
type IndexRow struct {
	// ID is the row's position in its pack's index, assigned by the Writer.
	ID uint32
	// Kind, Name and Source identify the entity. Source is the entity's own
	// source, which for anthology packs is a sub-source (e.g. TftYP-AtG).
	Kind   model.Kind
	Name   string
	Source string
	// RefName, if set, is the name used in the entity's Ref instead of Name.
	// Class features, subclass features and subclasses use composite names
	// (see model.ClassFeatureRef) while displaying a plain Name.
	RefName string
	// Aliases are other names that should find this entity in search.
	Aliases []string
	Page    int
	Edition model.Edition
	// SameAs links to other versions of the same thing (PLAN D14), filled in
	// by the builder; the catalog unions them into version groups.
	SameAs []model.Ref
	// Parents are entities this one attaches to, e.g. a subclass's class.
	Parents []model.Ref
	// UpdatedAs are newer printings under another name (Drow|MM → Priest
	// Acolyte|XMM). Unlike SameAs they don't form a version group; the
	// card links to them.
	UpdatedAs []model.Ref
	// Facets are small fields for filtering and list columns, e.g. "cr",
	// "level", "school". The Writer sorts them by key.
	Facets []Facet

	body bodyLoc
}

// Facet is a named filterable value; most facets have one value, some (a
// spell's classes, a monster's environments) have several.
type Facet struct {
	Key    string
	Values []string
}

// Ref returns the entity's reference.
func (r IndexRow) Ref() model.Ref {
	name := r.Name
	if r.RefName != "" {
		name = r.RefName
	}
	return model.Ref{Kind: r.Kind, Name: name, Source: r.Source}
}

// Facet returns the values of the named facet, or nil.
func (r IndexRow) Facet(key string) []string {
	i := sort.Search(len(r.Facets), func(i int) bool { return r.Facets[i].Key >= key })
	if i < len(r.Facets) && r.Facets[i].Key == key {
		return r.Facets[i].Values
	}
	return nil
}

// bodyLoc locates a body inside the bodies section: which block, and the
// byte range within the decompressed block.
type bodyLoc struct {
	Block  uint32
	Offset uint32
	Length uint32
}

// Index encoding (zstd-compressed as a whole):
//
//	uvarint rowCount
//	row*: kind u8 | name | source | refName | aliases | page uvarint |
//	      edition u8 | sameAs refs | parents refs | updatedAs refs | facets |
//	      block, offset, length uvarints
//
// Strings are uvarint length + bytes; lists are uvarint count + items; a ref
// is kind u8 + name + source; a facet is key + values list.

func encodeIndex(rows []IndexRow) []byte {
	var e encoder
	e.uvarint(uint64(len(rows)))
	for _, r := range rows {
		e.byte(byte(r.Kind))
		e.str(r.Name)
		e.str(r.Source)
		e.str(r.RefName)
		e.strs(r.Aliases)
		e.uvarint(uint64(r.Page))
		e.byte(byte(r.Edition))
		e.refs(r.SameAs)
		e.refs(r.Parents)
		e.refs(r.UpdatedAs)
		e.uvarint(uint64(len(r.Facets)))
		for _, f := range r.Facets {
			e.str(f.Key)
			e.strs(f.Values)
		}
		e.uvarint(uint64(r.body.Block))
		e.uvarint(uint64(r.body.Offset))
		e.uvarint(uint64(r.body.Length))
	}
	return e.buf
}

// decodeIndex decodes an index. The rows' strings point into data, which
// must not be modified afterwards.
func decodeIndex(data []byte) ([]IndexRow, error) {
	d := decoder{buf: data}
	n := d.count()
	rows := make([]IndexRow, 0, n)
	for i := 0; i < n && d.err == nil; i++ {
		r := IndexRow{ID: uint32(i)}
		r.Kind = model.Kind(d.byte())
		r.Name = d.str()
		r.Source = d.str()
		r.RefName = d.str()
		r.Aliases = d.strs()
		r.Page = int(d.uvarint())
		r.Edition = model.Edition(d.byte())
		r.SameAs = d.refs()
		r.Parents = d.refs()
		r.UpdatedAs = d.refs()
		if nf := d.count(); nf > 0 {
			r.Facets = d.facets(nf)
		}
		r.body = bodyLoc{Block: uint32(d.uvarint()), Offset: uint32(d.uvarint()), Length: uint32(d.uvarint())}
		rows = append(rows, r)
	}
	if d.err != nil {
		return nil, fmt.Errorf("%w: index: %v", ErrCorrupt, d.err)
	}
	return rows, nil
}

type encoder struct{ buf []byte }

func (e *encoder) byte(b byte)      { e.buf = append(e.buf, b) }
func (e *encoder) uvarint(v uint64) { e.buf = binary.AppendUvarint(e.buf, v) }
func (e *encoder) str(s string)     { e.uvarint(uint64(len(s))); e.buf = append(e.buf, s...) }
func (e *encoder) strs(ss []string) {
	e.uvarint(uint64(len(ss)))
	for _, s := range ss {
		e.str(s)
	}
}
func (e *encoder) refs(rs []model.Ref) {
	e.uvarint(uint64(len(rs)))
	for _, r := range rs {
		e.byte(byte(r.Kind))
		e.str(r.Name)
		e.str(r.Source)
	}
}

// decoder reads the index encoding. After the first error every method
// returns zero values, so callers check err once at the end.
//
// Loading allocates as little as possible (it runs at every launch, in a
// fresh process where each new page of memory costs): strings point into
// the decoded index buffer, which they keep alive and which is never
// written again, and the small slices of each row are cut from shared
// arenas.
type decoder struct {
	buf        []byte
	err        error
	strArena   []string
	refArena   []model.Ref
	facetArena []Facet
}

func (d *decoder) fail(what string) {
	if d.err == nil {
		d.err = fmt.Errorf("truncated or invalid %s", what)
	}
	d.buf = nil
}

func (d *decoder) byte() byte {
	if len(d.buf) < 1 {
		d.fail("byte")
		return 0
	}
	b := d.buf[0]
	d.buf = d.buf[1:]
	return b
}

func (d *decoder) uvarint() uint64 {
	v, n := binary.Uvarint(d.buf)
	if n <= 0 {
		d.fail("varint")
		return 0
	}
	d.buf = d.buf[n:]
	return v
}

// count reads a list length, rejecting lengths that cannot fit in the
// remaining input (each element takes at least one byte).
func (d *decoder) count() int {
	n := d.uvarint()
	if n > uint64(len(d.buf)) {
		d.fail("count")
		return 0
	}
	return int(n)
}

func (d *decoder) str() string {
	n := d.count()
	if n == 0 {
		return ""
	}
	s := unsafe.String(&d.buf[0], n)
	d.buf = d.buf[n:]
	return s
}

// arenaChunk is how many elements an arena grows by. Slices already cut
// from a full chunk keep pointing at it.
const arenaChunk = 1024

func (d *decoder) strs() []string {
	n := d.count()
	if n == 0 {
		return nil
	}
	if cap(d.strArena)-len(d.strArena) < n {
		d.strArena = make([]string, 0, max(arenaChunk, n))
	}
	start := len(d.strArena)
	for range n {
		d.strArena = append(d.strArena, d.str())
	}
	return d.strArena[start:len(d.strArena):len(d.strArena)]
}

func (d *decoder) refs() []model.Ref {
	n := d.count()
	if n == 0 {
		return nil
	}
	if cap(d.refArena)-len(d.refArena) < n {
		d.refArena = make([]model.Ref, 0, max(arenaChunk/4, n))
	}
	start := len(d.refArena)
	for range n {
		d.refArena = append(d.refArena, model.Ref{Kind: model.Kind(d.byte()), Name: d.str(), Source: d.str()})
	}
	return d.refArena[start:len(d.refArena):len(d.refArena)]
}

func (d *decoder) facets(n int) []Facet {
	if cap(d.facetArena)-len(d.facetArena) < n {
		d.facetArena = make([]Facet, 0, max(arenaChunk/4, n))
	}
	start := len(d.facetArena)
	for range n {
		d.facetArena = append(d.facetArena, Facet{Key: d.str(), Values: d.strs()})
	}
	return d.facetArena[start:len(d.facetArena):len(d.facetArena)]
}
