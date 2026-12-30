package adapters

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestGearLines(t *testing.T) {
	var groups []any
	if err := json.Unmarshal([]byte(`[
		{"b": ["lamp|brew", {"item": "torch|brew", "quantity": 8}], "a": [{"equipmentType": "weaponMartial", "quantity": 2}]},
		{"_": [{"item": "book|brew", "displayName": "lamp log; worn"}, {"special": "wicks / tapers", "quantity": 5},
			{"special": "ring", "worthValue": 1000}, {"item": "pouch|brew", "containsValue": 1525},
			{"equipmentTypes": ["instrumentMusical", "toolArtisan"]}, {"equipmentType": "somethingNew"}]},
		{"A": [{"value": 400}], "B": [{"value": 5000}]}]`), &groups); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"any 2 martial weapons / {@item lamp|brew}; 8 {@item torch|brew}",
		"{@item book|brew|lamp log, worn}; 5 wicks/tapers; ring worth 10 gp; {@item pouch|brew}; 15 gp; 2 sp; 5 cp; any musical instrument or artisan's tools",
		"4 gp / 50 gp",
	}
	if got := gearLines(groups); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
