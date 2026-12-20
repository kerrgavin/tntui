package model

import (
	"strings"
	"time"
)

// Edition is the rules edition an entity or source belongs to.
type Edition uint8

// Editions. 5etools calls 2014 rules "classic" and 2024 rules "one".
const (
	EditionUnknown Edition = iota
	EditionClassic
	EditionOne
)

// String returns the 5etools name: "classic", "one" or "unknown".
func (e Edition) String() string {
	switch e {
	case EditionClassic:
		return "classic"
	case EditionOne:
		return "one"
	default:
		return "unknown"
	}
}

// Label returns a display label: "2014", "2024" or "".
func (e Edition) Label() string {
	switch e {
	case EditionClassic:
		return "2014"
	case EditionOne:
		return "2024"
	default:
		return ""
	}
}

// ParseEdition parses a 5etools edition value ("classic" or "one").
func ParseEdition(s string) (Edition, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "classic":
		return EditionClassic, true
	case "one":
		return EditionOne, true
	default:
		return EditionUnknown, false
	}
}

// SourceKind classifies a source for choosing default versions (PLAN D15,
// D16).
type SourceKind uint8

// Source kinds.
const (
	SourceUnknown SourceKind = iota
	SourcePlaytest
	SourceAdventure
	SourceRulebook
)

// String returns a lower-case name, e.g. "rulebook".
func (k SourceKind) String() string {
	switch k {
	case SourceRulebook:
		return "rulebook"
	case SourceAdventure:
		return "adventure"
	case SourcePlaytest:
		return "playtest"
	default:
		return "unknown"
	}
}

// Rank orders source kinds by preference when choosing which version of an
// entity to show by default: higher wins. Rulebook > Adventure > Playtest >
// Unknown.
func (k SourceKind) Rank() int { return int(k) }

// SourceInfo describes one source, such as a book or an adventure.
type SourceInfo struct {
	ID        string     // 5etools source id, e.g. "XPHB"
	Name      string     // full name, e.g. "Player's Handbook (2024)"
	Abbrev    string     // short display form, e.g. "XPHB"
	Published time.Time  // publication date; zero if unknown
	Group     string     // 5etools group, e.g. "core", "supplement-alt"; GroupHomebrew for homebrew packs' sources
	Kind      SourceKind // rulebook, adventure or playtest
	Edition   Edition    // edition of the source as a whole
	ParentID  string     // parent source for anthology parts, e.g. "TftYP"
}

// GroupHomebrew is the Group of every source in a homebrew pack (T65),
// whatever the pack says.
const GroupHomebrew = "homebrew"

// Homebrew reports whether the source comes from a homebrew pack.
func (s SourceInfo) Homebrew() bool { return s.Group == GroupHomebrew }

// Year returns the publication year, or 0 if unknown.
func (s SourceInfo) Year() int {
	if s.Published.IsZero() {
		return 0
	}
	return s.Published.Year()
}

// MarshalText implements encoding.TextMarshaler.
func (e Edition) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler. Unrecognised values
// decode as EditionUnknown.
func (e *Edition) UnmarshalText(b []byte) error {
	*e, _ = ParseEdition(string(b))
	return nil
}

// MarshalText implements encoding.TextMarshaler.
func (k SourceKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler. Unrecognised values
// decode as SourceUnknown.
func (k *SourceKind) UnmarshalText(b []byte) error {
	switch string(b) {
	case "rulebook":
		*k = SourceRulebook
	case "adventure":
		*k = SourceAdventure
	case "playtest":
		*k = SourcePlaytest
	default:
		*k = SourceUnknown
	}
	return nil
}
