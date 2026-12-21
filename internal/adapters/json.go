// Package adapters converts 5etools data into pack entities, one adapter
// per family of kinds (monsters, spells, ...).
package adapters

import (
	"encoding/json"
	"strconv"

	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// All returns the adapters for every kind the tool builds.
func All() []builder.Adapter {
	return []builder.Adapter{Monsters{}, &Spells{}, &Items{}, Feats{}, Conditions{}, Rules{}, &Classes{}, &Species{}, Backgrounds{}, OptionalFeatures{}, Screen{}, MonsterTemplates{}, EncounterTables{}, LootTables{}}
}

// Accessors for decoded JSON (numbers are json.Number). They return zero
// values for missing or mistyped fields.

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func num(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		if i, err := strconv.Atoi(n.String()); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(n), true
	}
	return 0, false
}

func intField(m map[string]any, k string) int {
	n, _ := num(m[k])
	return n
}

func boolField(m map[string]any, k string) bool {
	b, _ := m[k].(bool)
	return b
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

// strs returns the string elements of m[k].
func strs(m map[string]any, k string) []string {
	var out []string
	for _, v := range list(m[k]) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// text returns a string or number as text ("15", "+5", "special").
func text(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	}
	return ""
}

func nodes(m map[string]any, k string) entries.Nodes {
	if v, ok := m[k]; ok {
		return entries.FromValue(v)
	}
	return nil
}

// ref reads a {name, source} object.
func ref(kind model.Kind, v any) *model.Ref {
	m := obj(v)
	if m == nil || str(m, "name") == "" {
		return nil
	}
	return &model.Ref{Kind: kind, Name: str(m, "name"), Source: str(m, "source")}
}
