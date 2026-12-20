package schema

import (
	"encoding/json"
	"fmt"
	"slices"

	"tntui/internal/model"
)

// Migration upgrades content from version To-1 to version To. Body and
// Lore edit the decoded JSON in place; either may be nil.
type Migration struct {
	To   int
	Body func(k model.Kind, body map[string]any) error
	Lore func(lore map[string]any) error
}

// migrations, in order. Version 1 is the first, and versions 2 (T86) and
// 3 (T93) only added kinds: none yet. Adding one goes with bumping Version, a golden
// update (shape_test.go) and the spec.
var migrations []Migration

// Migrate upgrades a body encoded under schema version from to the
// current version. Current bodies are returned as they are, without
// decoding.
func Migrate(from int, k model.Kind, raw []byte) ([]byte, error) {
	return migrate(from, raw, func(m Migration, v map[string]any) error {
		if m.Body == nil {
			return nil
		}
		return m.Body(k, v)
	})
}

// MigrateLore is Migrate for a lore section entry.
func MigrateLore(from int, raw []byte) ([]byte, error) {
	return migrate(from, raw, func(m Migration, v map[string]any) error {
		if m.Lore == nil {
			return nil
		}
		return m.Lore(v)
	})
}

func migrate(from int, raw []byte, apply func(Migration, map[string]any) error) ([]byte, error) {
	if !slices.ContainsFunc(migrations, func(m Migration) bool { return m.To > from && m.To <= Version }) {
		return raw, nil // current, or nothing changed since
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	for _, m := range migrations {
		if m.To <= from || m.To > Version {
			continue
		}
		if err := apply(m, v); err != nil {
			return nil, fmt.Errorf("migrate to schema %d: %w", m.To, err)
		}
	}
	return json.Marshal(v)
}
