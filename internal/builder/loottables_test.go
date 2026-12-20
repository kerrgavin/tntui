package builder

import (
	"testing"

	"tntui/internal/model"
)

// T93: {@table} links that name a loot table, by its name or an alias,
// become {@lootTable} links; others are left alone.
func TestRetargetTables(t *testing.T) {
	s := &Store{byKey: map[string]*RawEntity{}}
	s.Add(&RawEntity{Kind: model.KindLootTable, Name: "Magic Item Table B", Source: "DMG", Data: map[string]any{}})
	s.Add(&RawEntity{Kind: model.KindLootTable, Name: "Treasure Hoard: Challenge 0–4", Source: "DMG",
		Data: map[string]any{LootAliases: []string{"Treasure Hoard: Challenge 0—4|DMG"}}})
	item := &RawEntity{Kind: model.KindItem, Name: "Thing", Source: "DMG", Data: map[string]any{
		"entries": []any{
			"Roll on {@table Magic Item Table B}, or {@table magic item table b|dmg|Table B}.",
			map[string]any{"entries": []any{"See {@table Treasure Hoard: Challenge 0—4|DMG}."}},
			"{@table Wild Magic Surge|PHB} and {@table Magic Item Table B|XDMG} stay.",
		},
	}}
	s.Add(item)
	RetargetTables(s)
	got := item.Data["entries"].([]any)
	for i, want := range []string{
		"Roll on {@lootTable Magic Item Table B|DMG}, or {@lootTable Magic Item Table B|DMG|Table B}.",
		"See {@lootTable Treasure Hoard: Challenge 0–4|DMG|Treasure Hoard: Challenge 0—4}.",
		"{@table Wild Magic Surge|PHB} and {@table Magic Item Table B|XDMG} stay.",
	} {
		v := got[i]
		if m, ok := v.(map[string]any); ok {
			v = m["entries"].([]any)[0]
		}
		if v != want {
			t.Errorf("%d: %q\nwant %q", i, v, want)
		}
	}
}
