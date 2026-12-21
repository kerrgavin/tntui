package pack

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"sort"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// Entities per body block. Smaller blocks make a cold Body() cheaper;
// larger ones compress better. 32 keeps a typical block well under 100 KB.
const blockSize = 32

// Bodies section layout (codec raw; each block is zstd-compressed on its own
// so one entity can be read without touching the rest):
//
//	u32 tableLen | table | block data...
//	table: uvarint blockCount, then per block: uvarint compLen, uvarint rawLen, u32 crc32(comp)

var (
	zstdEncOnce sync.Once
	zstdEnc     *zstd.Encoder
	zstdDecOnce sync.Once
	zstdDec     *zstd.Decoder
)

func zstdEncoder() *zstd.Encoder {
	zstdEncOnce.Do(func() {
		// One goroutine and a fixed level keep the output deterministic.
		zstdEnc, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression), zstd.WithEncoderConcurrency(1))
	})
	return zstdEnc
}

func zstdDecoder() *zstd.Decoder {
	zstdDecOnce.Do(func() {
		zstdDec, _ = zstd.NewReader(nil, zstd.WithDecoderConcurrency(0))
	})
	return zstdDec
}

func compress(b []byte) []byte { return zstdEncoder().EncodeAll(b, nil) }

func decompress(b []byte, sizeHint int) ([]byte, error) {
	return zstdDecoder().DecodeAll(b, make([]byte, 0, sizeHint))
}

type pendingEntity struct {
	row  IndexRow
	body []byte
	lore []byte // nil: no lore
}

// AddEntity queues an entity for writing. body is encoded as JSON. Rows are
// written in the order added; the builder is responsible for adding them in
// a stable order. Facets are sorted by key here.
func (w *Writer) AddEntity(row IndexRow, body any) error {
	return w.AddEntityWithLore(row, body, nil)
}

// AddEntityWithLore is AddEntity with the entity's lore (T51), encoded as
// JSON into the lore section; nil means none.
func (w *Writer) AddEntityWithLore(row IndexRow, body, lore any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode body of %s %q: %w", row.Kind, row.Name, err)
	}
	var l []byte
	if lore != nil {
		if l, err = json.Marshal(lore); err != nil {
			return fmt.Errorf("encode lore of %s %q: %w", row.Kind, row.Name, err)
		}
	}
	row.Facets = append([]Facet(nil), row.Facets...)
	sort.Slice(row.Facets, func(i, j int) bool { return row.Facets[i].Key < row.Facets[j].Key })
	w.entities = append(w.entities, pendingEntity{row: row, body: b, lore: l})
	return nil
}

// encodeBlocks packs bodies into zstd blocks of blockSize: the u32-length-
// prefixed block table, then the blocks. loc receives each body's place.
func encodeBlocks(bodies [][]byte, loc func(i int, l bodyLoc)) []byte {
	var table encoder
	var data []byte
	nBlocks := (len(bodies) + blockSize - 1) / blockSize
	table.uvarint(uint64(nBlocks))
	for b := 0; b < nBlocks; b++ {
		var raw []byte
		for i := b * blockSize; i < min((b+1)*blockSize, len(bodies)); i++ {
			loc(i, bodyLoc{Block: uint32(b), Offset: uint32(len(raw)), Length: uint32(len(bodies[i]))})
			raw = append(raw, bodies[i]...)
		}
		comp := compress(raw)
		table.uvarint(uint64(len(comp)))
		table.uvarint(uint64(len(raw)))
		table.buf = binary.LittleEndian.AppendUint32(table.buf, crc32.ChecksumIEEE(comp))
		data = append(data, comp...)
	}
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(table.buf)))
	out = append(out, table.buf...)
	return append(out, data...)
}

// flushEntities encodes queued entities into the index and bodies sections.
func (w *Writer) flushEntities() {
	if len(w.entities) == 0 {
		return
	}
	rows := make([]IndexRow, len(w.entities))
	bodies := make([][]byte, len(w.entities))
	for i, e := range w.entities {
		bodies[i] = e.body
	}
	section := encodeBlocks(bodies, func(i int, l bodyLoc) {
		rows[i] = w.entities[i].row
		rows[i].ID = uint32(i)
		rows[i].body = l
	})
	w.AddSection(SectionBodies, CodecRaw, section)
	w.AddSection(SectionIndex, CodecZstd, compress(encodeIndex(rows)))

	// Lore (T51): u32 locLen | locs | the same block layout as bodies.
	// locs: uvarint count, then per entity with lore, in row order:
	// uvarint row-id delta, block, offset, length.
	var ids []uint32
	var lore [][]byte
	for i, e := range w.entities {
		if e.lore != nil {
			ids = append(ids, uint32(i))
			lore = append(lore, e.lore)
		}
	}
	if len(lore) == 0 {
		return
	}
	var locs encoder
	locs.uvarint(uint64(len(lore)))
	prev := uint32(0)
	blocks := encodeBlocks(lore, func(i int, l bodyLoc) {
		locs.uvarint(uint64(ids[i] - prev))
		prev = ids[i]
		locs.uvarint(uint64(l.Block))
		locs.uvarint(uint64(l.Offset))
		locs.uvarint(uint64(l.Length))
	})
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(locs.buf)))
	out = append(out, locs.buf...)
	w.AddSection(SectionLore, CodecRaw, append(out, blocks...))
}

// Index decodes the pack's index. It returns nil for a pack with no index
// section (a manifest-only pack).
func (p *Reader) Index() ([]IndexRow, error) {
	if !p.HasSection(SectionIndex) {
		return nil, nil
	}
	data, codec, err := p.Section(SectionIndex)
	if err != nil {
		return nil, err
	}
	if codec == CodecZstd {
		if data, err = decompress(data, len(data)*4); err != nil {
			return nil, fmt.Errorf("%w: index: %v", ErrCorrupt, err)
		}
	}
	return decodeIndex(data)
}

// blockInfo locates one compressed block within the bodies section.
type blockInfo struct {
	offset  int64
	compLen int
	rawLen  int
	crc     uint32
}

// bodyStore lazily loads the block table and caches recently used blocks.
// base is where the block table starts in its section (after lore's
// locations).
type bodyStore struct {
	once   sync.Once
	err    error
	base   int64
	blocks []blockInfo

	mu    sync.Mutex
	cache map[uint32][]byte
	order []uint32 // FIFO eviction order
}

const blockCacheSize = 8

func (p *Reader) loadBlockTable(s *bodyStore, id SectionID) error {
	s.once.Do(func() {
		sr, _, err := p.SectionReader(id)
		if err != nil {
			s.err = err
			return
		}
		var lenBuf [4]byte
		if _, err := sr.ReadAt(lenBuf[:], s.base); err != nil {
			s.err = fmt.Errorf("%w: bodies table length: %v", ErrCorrupt, err)
			return
		}
		tableLen := int64(binary.LittleEndian.Uint32(lenBuf[:]))
		if tableLen > sr.Size()-s.base-4 {
			s.err = fmt.Errorf("%w: bodies table length %d", ErrCorrupt, tableLen)
			return
		}
		table := make([]byte, tableLen)
		if _, err := sr.ReadAt(table, s.base+4); err != nil {
			s.err = fmt.Errorf("%w: bodies table: %v", ErrCorrupt, err)
			return
		}
		d := decoder{buf: table}
		n := d.count()
		offset := s.base + 4 + tableLen
		for i := 0; i < n && d.err == nil; i++ {
			b := blockInfo{offset: offset, compLen: int(d.uvarint()), rawLen: int(d.uvarint())}
			if len(d.buf) < 4 {
				d.fail("crc")
				break
			}
			b.crc = binary.LittleEndian.Uint32(d.buf)
			d.buf = d.buf[4:]
			offset += int64(b.compLen)
			s.blocks = append(s.blocks, b)
		}
		if d.err != nil || offset > sr.Size() {
			s.err = fmt.Errorf("%w: bodies table", ErrCorrupt)
		}
		s.cache = make(map[uint32][]byte, blockCacheSize)
	})
	return s.err
}

func (p *Reader) block(i uint32) ([]byte, error) {
	return p.blockFrom(&p.bodies, SectionBodies, i)
}

func (p *Reader) blockFrom(s *bodyStore, id SectionID, i uint32) ([]byte, error) {
	if err := p.loadBlockTable(s, id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if b, ok := s.cache[i]; ok {
		s.mu.Unlock()
		return b, nil
	}
	s.mu.Unlock()

	if int(i) >= len(s.blocks) {
		return nil, fmt.Errorf("%w: block %d out of range", ErrCorrupt, i)
	}
	info := s.blocks[i]
	sr, _, err := p.SectionReader(id)
	if err != nil {
		return nil, err
	}
	comp := make([]byte, info.compLen)
	if _, err := sr.ReadAt(comp, info.offset); err != nil {
		return nil, fmt.Errorf("%w: block %d: %v", ErrCorrupt, i, err)
	}
	if crc32.ChecksumIEEE(comp) != info.crc {
		return nil, fmt.Errorf("%w: block %d checksum mismatch", ErrCorrupt, i)
	}
	raw, err := decompress(comp, info.rawLen)
	if err != nil {
		return nil, fmt.Errorf("%w: block %d: %v", ErrCorrupt, i, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cache[i]; !ok {
		if len(s.order) >= blockCacheSize {
			delete(s.cache, s.order[0])
			s.order = s.order[1:]
		}
		s.cache[i] = raw
		s.order = append(s.order, i)
	}
	return raw, nil
}

// BodyRaw returns the JSON-encoded body of an entity from this pack's index.
func (p *Reader) BodyRaw(row IndexRow) ([]byte, error) {
	raw, err := p.block(row.body.Block)
	if err != nil {
		return nil, err
	}
	end := uint64(row.body.Offset) + uint64(row.body.Length)
	if end > uint64(len(raw)) {
		return nil, fmt.Errorf("%w: body of %q out of block range", ErrCorrupt, row.Name)
	}
	return raw[row.body.Offset:end], nil
}

// Body decodes an entity's body into v (a pointer to the kind's body type).
func (p *Reader) Body(row IndexRow, v any) error {
	raw, err := p.BodyRaw(row)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("decode body of %s %q: %w", row.Kind, row.Name, err)
	}
	return nil
}
