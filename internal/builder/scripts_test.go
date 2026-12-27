package builder

import (
	"testing"

	"tntui/internal/script"
)

func TestHandScripts(t *testing.T) {
	hand, err := handScripts()
	if err != nil {
		t.Fatal(err)
	}
	if len(hand["xphb"]) == 0 {
		t.Error("nothing for the XPHB")
	}
	for src, parts := range hand {
		for k, s := range parts {
			if err := script.Check(s); err != nil {
				t.Errorf("%s, %s: %v", src, k, err)
			}
		}
	}
}

func TestNeededRe(t *testing.T) {
	const kept = "function character.sheet(c)\n  if c.shield then\n    c:note(\"x\")\n  end\n"
	got := neededRe.ReplaceAllString(kept+"  if c:has(\"Lamp Oil\") then\n    c:bonus(\"ac\", 1)\n  end\nend\n", "")
	if got != kept+"end\n" {
		t.Errorf("got %q", got)
	}
}

// How items' text words their bonuses, in made-up sentences.
func TestSometimes(t *testing.T) {
	for text, want := range map[string]struct {
		when    int
		unknown bool
	}{
		"While holding this lamp, you gain a +1 bonus to Armor Class.":                                 {0, false},
		"You have a +1 bonus to AC while you wear this hood.":                                          {0, false},
		"While wearing it, you gain a +2 bonus to AC if you are wearing no armor and using no shield.": {2, false},
		"You gain a +2 bonus to AC against moths.":                                                     {0, true},
		"As a bonus action, you gain a +2 bonus to AC until dawn.":                                     {0, true},
	} {
		if when, unknown := sometimes(text, "ac"); len(when) != want.when || unknown != want.unknown {
			t.Errorf("%s: %v, %v", text, when, unknown)
		}
	}
}
