package adapters

import (
	"fmt"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Conditions loads conditionsdiseases.json: conditions, diseases and
// statuses, as three kinds.
type Conditions struct{}

// Name implements builder.Adapter.
func (Conditions) Name() string { return "conditions" }

const conditionsFile = "conditionsdiseases.json"

// Files implements builder.Adapter.
func (Conditions) Files(string) ([]string, error) { return []string{conditionsFile}, nil }

// Read implements builder.Adapter.
func (Conditions) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	var out []builder.RawEntity
	for _, k := range []struct {
		prop string
		kind model.Kind
	}{{"condition", model.KindCondition}, {"disease", model.KindDisease}, {"status", model.KindStatus}} {
		out = append(out, builder.ExtractAll(docs, k.prop, k.kind)...)
	}
	return out, nil
}

// Convert implements builder.Adapter.
func (Conditions) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	switch e.Kind {
	case model.KindCondition, model.KindDisease, model.KindStatus:
	default:
		return pack.IndexRow{}, nil, fmt.Errorf("conditions adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	c := &body.Condition{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Type: str(d, "type"), Entries: nodes(d, "entries")}
	return pack.IndexRow{}, c, nil
}
