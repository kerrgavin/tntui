package model

import (
	"errors"
	"fmt"
	"strings"
)

// Ref identifies an entity by kind, name and source, the way 5etools does
// with "name|source" strings. Name and Source keep their original casing for
// display; comparisons should use Key.
type Ref struct {
	Kind   Kind
	Name   string
	Source string
}

// ErrEmptyRefName is returned when a reference string has no name.
var ErrEmptyRefName = errors.New("reference has an empty name")

// ParseRef parses a 5etools reference such as "fireball|XPHB" or
// "goblin". A missing or empty source falls back to kind's default source.
// Segments after the source (display text and the like) are ignored; callers
// that need them should split the string themselves.
func ParseRef(kind Kind, s string) (Ref, error) {
	name, rest, _ := strings.Cut(s, "|")
	source, _, _ := strings.Cut(rest, "|")
	name = strings.TrimSpace(name)
	source = strings.TrimSpace(source)
	if name == "" {
		return Ref{}, fmt.Errorf("parse %s ref %q: %w", kind, s, ErrEmptyRefName)
	}
	if source == "" {
		source = kind.DefaultSource()
	}
	return Ref{Kind: kind, Name: name, Source: source}, nil
}

// Key returns the canonical lookup key: the kind followed by the
// lower-cased "name|source", e.g. "spell:fireball|xphb".
func (r Ref) Key() string {
	return r.Kind.String() + ":" + NameKey(r.Name) + "|" + strings.ToLower(r.Source)
}

// String returns the reference in 5etools form, e.g. "Fireball|XPHB".
func (r Ref) String() string { return r.Name + "|" + r.Source }

// IsZero reports whether r is the zero Ref.
func (r Ref) IsZero() bool { return r == Ref{} }

// NameKey normalises an entity name for case-insensitive comparison.
func NameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
