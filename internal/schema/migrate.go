package schema

import (
	"encoding/json"
	"fmt"
	"slices"

	"tntui/internal/effect"
	"tntui/internal/effect/tolua"
	"tntui/internal/model"
)

// Migration upgrades content from version To-1 to version To. Body and
// Lore edit the decoded JSON in place; either may be nil.
type Migration struct {
	To    int
	Kinds []model.Kind // whose bodies change; the others aren't decoded
	Body  func(k model.Kind, body map[string]any) error
	Lore  func(lore map[string]any) error
}

// migrations, in order. Version 1 is the first, and versions 2 (T86) and
// 3 (T93) only added kinds. Adding one goes with bumping Version, a golden
// update (shape_test.go) and the spec.
var migrations = []Migration{{To: 4, Body: effectsToScript, Kinds: []model.Kind{model.KindClassFeature, model.KindSubclassFeature,
	model.KindFeat, model.KindOptionalFeature, model.KindSpecies, model.KindBackground, model.KindItem, model.KindBaseItem, model.KindMagicVariant}}}

// effectsToScript writes an entry's effects, which packs had before
// scripts, as one. A script it had as well already said it all. An empty
// list said that it does nothing.
func effectsToScript(_ model.Kind, body map[string]any) error {
	had, ok := body["effects"]
	delete(body, "effects")
	if s, _ := body["script"].(string); !ok || had == nil || s != "" {
		return nil
	}
	data, err := json.Marshal(had)
	if err != nil {
		return err
	}
	var list []effect.Effect
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("effects: %w", err)
	}
	if body["script"] = tolua.Script(list); len(list) == 0 {
		body["script"] = tolua.Nothing
	}
	return nil
}

// Migrate upgrades a body encoded under schema version from to the
// current version. Current bodies are returned as they are, without
// decoding.
func Migrate(from int, k model.Kind, raw []byte) ([]byte, error) {
	return migrate(from, raw, func(m Migration) bool { return m.Body != nil && (m.Kinds == nil || slices.Contains(m.Kinds, k)) },
		func(m Migration, v map[string]any) error { return m.Body(k, v) })
}

// MigrateLore is Migrate for a lore section entry.
func MigrateLore(from int, raw []byte) ([]byte, error) {
	return migrate(from, raw, func(m Migration) bool { return m.Lore != nil },
		func(m Migration, v map[string]any) error { return m.Lore(v) })
}

func migrate(from int, raw []byte, changes func(Migration) bool, apply func(Migration, map[string]any) error) ([]byte, error) {
	if !slices.ContainsFunc(migrations, func(m Migration) bool { return m.To > from && m.To <= Version && changes(m) }) {
		return raw, nil // current, or nothing changed since
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	for _, m := range migrations {
		if m.To <= from || m.To > Version || !changes(m) {
			continue
		}
		if err := apply(m, v); err != nil {
			return nil, fmt.Errorf("migrate to schema %d: %w", m.To, err)
		}
	}
	return json.Marshal(v)
}
