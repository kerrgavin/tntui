package pack

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sync"
)

// loreStore reads the lore section (T51): the row-id → location table on
// first use, then blocks like the bodies section.
type loreStore struct {
	once   sync.Once
	err    error
	locs   map[uint32]bodyLoc
	blocks bodyStore
}

func (p *Reader) loadLore() error {
	s := &p.lore
	s.once.Do(func() {
		if !p.HasSection(SectionLore) {
			return
		}
		sr, _, err := p.SectionReader(SectionLore)
		if err != nil {
			s.err = err
			return
		}
		var lenBuf [4]byte
		if _, err := sr.ReadAt(lenBuf[:], 0); err != nil {
			s.err = fmt.Errorf("%w: lore locations: %v", ErrCorrupt, err)
			return
		}
		n := int64(binary.LittleEndian.Uint32(lenBuf[:]))
		if n > sr.Size()-4 {
			s.err = fmt.Errorf("%w: lore locations length %d", ErrCorrupt, n)
			return
		}
		buf := make([]byte, n)
		if _, err := sr.ReadAt(buf, 4); err != nil {
			s.err = fmt.Errorf("%w: lore locations: %v", ErrCorrupt, err)
			return
		}
		d := decoder{buf: buf}
		count := d.count()
		s.locs = make(map[uint32]bodyLoc, count)
		id := uint32(0)
		for i := 0; i < count && d.err == nil; i++ {
			id += uint32(d.uvarint())
			s.locs[id] = bodyLoc{Block: uint32(d.uvarint()), Offset: uint32(d.uvarint()), Length: uint32(d.uvarint())}
		}
		if d.err != nil {
			s.err = fmt.Errorf("%w: lore locations: %v", ErrCorrupt, d.err)
		}
		s.blocks.base = 4 + n
	})
	return s.err
}

// HasLore reports whether an entity from this pack's index has lore.
func (p *Reader) HasLore(row IndexRow) bool {
	if p.loadLore() != nil {
		return false
	}
	_, ok := p.lore.locs[row.ID]
	return ok
}

// LoreRaw returns an entity's JSON-encoded lore, or nil when it has none.
func (p *Reader) LoreRaw(row IndexRow) ([]byte, error) {
	if err := p.loadLore(); err != nil {
		return nil, err
	}
	loc, ok := p.lore.locs[row.ID]
	if !ok {
		return nil, nil
	}
	raw, err := p.blockFrom(&p.lore.blocks, SectionLore, loc.Block)
	if err != nil {
		return nil, err
	}
	end := uint64(loc.Offset) + uint64(loc.Length)
	if end > uint64(len(raw)) {
		return nil, fmt.Errorf("%w: lore of %q out of block range", ErrCorrupt, row.Name)
	}
	return raw[loc.Offset:end], nil
}

// Lore decodes an entity's lore into v and reports whether it has any.
func (p *Reader) Lore(row IndexRow, v any) (bool, error) {
	raw, err := p.LoreRaw(row)
	if err != nil || raw == nil {
		return false, err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return false, fmt.Errorf("decode lore of %s %q: %w", row.Kind, row.Name, err)
	}
	return true, nil
}
