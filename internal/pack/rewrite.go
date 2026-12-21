package pack

import (
	"fmt"
	"regexp"
	"sort"
)

// SectionIDs lists the pack's sections in id order, including ones this
// version doesn't know.
func (p *Reader) SectionIDs() []SectionID {
	ids := make([]SectionID, 0, len(p.sections))
	for id := range p.sections {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// EditManifest rewrites the pack at path with its manifest changed by
// edit, keeping every other section byte for byte. The rewrite is atomic:
// a failure leaves the old file.
func EditManifest(path string, edit func(*Manifest) error) error {
	r, err := Open(path)
	if err != nil {
		return err
	}
	m, err := r.Manifest()
	if err != nil {
		r.Close()
		return err
	}
	var w Writer
	for _, id := range r.SectionIDs() {
		if id == SectionManifest {
			continue
		}
		data, codec, err := r.Section(id)
		if err != nil {
			r.Close()
			return err
		}
		w.AddSection(id, codec, data)
	}
	r.Close() // before the rename, which Windows drives refuse over an open file
	if err := edit(&m); err != nil {
		return err
	}
	if err := w.SetManifest(m); err != nil {
		return err
	}
	return w.WriteFile(path)
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)

// CheckID reports whether id can name a new pack (and its source): letters,
// digits, - and _, at most 40 characters, starting with a letter or digit.
// It is also the pack's file name. Clashes with other packs are the
// caller's to check (catalog.CheckNewPackID).
func CheckID(id string) error {
	if !idRe.MatchString(id) {
		return fmt.Errorf("pack id %q: use letters, digits, - and _ (at most 40, starting with a letter or digit)", id)
	}
	return nil
}
