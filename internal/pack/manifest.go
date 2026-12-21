package pack

import (
	"encoding/json"
	"fmt"

	"tntui/internal/model"
)

// Manifest describes a pack: which publication it holds and how it was built.
type Manifest struct {
	// ID is the pack id, normally the publication's source id, e.g. "XPHB"
	// or "TftYP".
	ID string `json:"id"`
	// Name is a display name, e.g. "Player's Handbook (2024)".
	Name string `json:"name"`
	// Sources lists every source whose entities the pack holds: one for most
	// books, several for anthologies (PLAN D13).
	Sources []model.SourceInfo `json:"sources"`
	// BuilderVersion is the tntui-pack version that built the pack.
	BuilderVersion string `json:"builderVersion"`
	// DataVersion is the version of the input data, e.g. the 5etools
	// release ("2.42.0").
	DataVersion string `json:"dataVersion"`
	// SchemaVersion is the content schema version (PLAN D19, T61; see
	// package schema): 0 in packs from before it existed, which are
	// version 1.
	SchemaVersion int `json:"schemaVersion,omitempty"`
	// License notes the terms the content is used under.
	License string `json:"license,omitempty"`
	// SRDOf, for an SRD pack (T54), lists the book sources its entities
	// come from: refs to those books resolve to the SRD's copies when the
	// books aren't loaded.
	SRDOf []string `json:"srdOf,omitempty"`

	// Origin, Locked and CreatedBy mark who made the pack and protect it
	// (PLAN D21, T65). Packs without them are official, locked and built.
	Origin    string `json:"origin,omitempty"`    // OriginOfficial or OriginHomebrew
	Locked    *bool  `json:"locked,omitempty"`    // nil = locked
	CreatedBy string `json:"createdBy,omitempty"` // CreatedByBuild, CreatedByApp or CreatedByImport
}

// Manifest origin and creator values.
const (
	OriginOfficial = "official"
	OriginHomebrew = "homebrew"
	CreatedByBuild = "build" // tntui-pack build
	CreatedByApp   = "app"   // made in tntui or with tntui-pack new
	// CreatedByImport marks a homebrew pack read from someone's 5etools
	// homebrew file (T76): homebrew, but not the user's own.
	CreatedByImport = "import"
)

// Homebrew reports whether the pack is homebrew rather than official.
func (m Manifest) Homebrew() bool { return m.Origin == OriginHomebrew }

// IsLocked reports whether the pack is protected from editing in place.
func (m Manifest) IsLocked() bool { return m.Locked == nil || *m.Locked }

// SetLocked sets the lock mark.
func (m *Manifest) SetLocked(locked bool) { m.Locked = &locked }

// Built reports whether tntui-pack build made the pack, so a rebuild may
// overwrite or remove it.
func (m Manifest) Built() bool { return m.CreatedBy == "" || m.CreatedBy == CreatedByBuild }

// OriginLabel is "official" or "homebrew".
func (m Manifest) OriginLabel() string {
	if m.Homebrew() {
		return OriginHomebrew
	}
	return OriginOfficial
}

// SetManifest stores m as the pack's manifest section (JSON, uncompressed:
// it is small and useful to read with ordinary tools).
func (w *Writer) SetManifest(m Manifest) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	w.AddSection(SectionManifest, CodecRaw, data)
	return nil
}

// Manifest reads and decodes the manifest section.
func (p *Reader) Manifest() (Manifest, error) {
	data, codec, err := p.Section(SectionManifest)
	if err != nil {
		return Manifest{}, err
	}
	if codec != CodecRaw {
		return Manifest{}, fmt.Errorf("%w: manifest has unexpected codec %d", ErrCorrupt, codec)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: manifest: %v", ErrCorrupt, err)
	}
	return m, nil
}
