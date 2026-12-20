package textutil

import "testing"

func TestToTitleCase(t *testing.T) {
	tests := map[string]string{
		"the horned sister":          "The Horned Sister",
		"lord of the rings":          "Lord of the Rings",
		"a tale in an hour":          "A Tale in an Hour",
		"npc dm notes":               "NPC DM Notes",
		"npcs":                       "NPCs",
		"thri-kreen warrior":         "Thri-kreen Warrior",
		"wait. then go":              "Wait. Then Go",
		"{@creature goblin} attacks": "{@creature Goblin} Attacks", // only the tag name is protected, as in JS
		"into the woods and onto it": "Into the Woods and onto It",
	}
	for in, want := range tests {
		if got := TitleCase(in); got != want {
			t.Errorf("TitleCase(%q) = %q, want %q", in, got, want)
		}
	}
}
