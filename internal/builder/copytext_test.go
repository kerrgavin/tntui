package builder

import (
	"reflect"
	"regexp"
	"testing"
)

func TestSplitByTags(t *testing.T) {
	tests := map[string][]string{
		"plain":                           {"plain"},
		"a {@b c} d":                      {"a ", "{@b c}", " d"},
		"{@a {@b c}} x":                   {"{@a {@b c}}", " x"},
		"{=x} {notatag}":                  {"{=x}", " {notatag}"},
		"{@a {plain} still} after":        {"{@a {plain}", " still} after"}, // 5etools quirk: any } closes
		"":                                nil,
		"{@dc 15} Dex {@damage 2d6} fire": {"{@dc 15}", " Dex ", "{@damage 2d6}", " fire"},
	}
	for in, want := range tests {
		if got := splitByTags(in); !reflect.DeepEqual(got, want) {
			t.Errorf("splitByTags(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSReplaceAll(t *testing.T) {
	tests := []struct{ re, s, with, want string }{
		{`goblin`, "goblin and goblin", "orc", "orc and orc"},
		{`(the )goblin`, "the goblin", "$1hobgoblin", "the hobgoblin"}, // Go would read $1hobgoblin as a group name
		{`b`, "abc", "[$&|$`|$']", "a[b|a|c]c"},
		{`x`, "x", "$$", "$"},
		{`(a)`, "a", "$2$0", "$2$0"},   // missing groups stay literal
		{`(a)|(b)`, "b", "[$1]", "[]"}, // unmatched group is empty
		{`(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)(k)`, "abcdefghijk", "$11-$10-$1", "k-j-a"},
	}
	for _, tt := range tests {
		if got := jsReplaceAll(regexp.MustCompile(tt.re), tt.s, tt.with); got != tt.want {
			t.Errorf("replace(/%s/, %q, %q) = %q, want %q", tt.re, tt.s, tt.with, got, tt.want)
		}
	}
}

func TestReplaceTxt(t *testing.T) {
	run := func(t *testing.T, mod string) map[string]any {
		t.Helper()
		base := monster(t, `{"name": "Goblin", "source": "MM",
			"trait": [{"name": "Goblin Cunning", "entries": ["The goblin hides. {@creature goblin} {@dc 10}",
				{"type": "list", "items": ["the Goblin runs"]}]}],
			"legendaryHeader": ["The goblin can take 3 legendary actions."]}`)
		cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Goblin", "source": "MM", "_mod": `+mod+`}}`)
		if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
			t.Fatalf("problems: %v", probs)
		}
		return cp.Data
	}
	d := run(t, `{"*": {"mode": "replaceTxt", "replace": "the goblin", "with": "the boss", "flags": "i"}}`)
	if got := mustJSON(d["trait"]); got != `[{"entries":["the boss hides. {@creature goblin} {@dc 10}",{"items":["the boss runs"],"type":"list"}],"name":"Goblin Cunning"}]` {
		t.Errorf("trait = %s", got)
	}
	if got := mustJSON(d["legendaryHeader"]); got != `["the boss can take 3 legendary actions."]` {
		t.Errorf("plain strings in an entry prop should be replaced: %s", got)
	}

	d = run(t, `{"trait": {"mode": "replaceTxt", "replace": "goblin", "with": "orc", "tagInsensitive": true}}`)
	if got := mustJSON(d["trait"]); got != `[{"entries":["The orc hides. {@creature orc} {@dc 10}",{"items":["the Goblin runs"],"type":"list"}],"name":"Goblin Cunning"}]` {
		t.Errorf("tagInsensitive, case-sensitive: %s", got)
	}

	d = run(t, `{"trait": {"mode": "replaceTxt", "replace": "Goblin", "with": "Orc", "props": ["name"]}}`)
	if got := nameOf(d["trait"].([]any)[0]); got != "Orc Cunning" {
		t.Errorf("props [name]: %s", got)
	}
}

func TestAddSkills(t *testing.T) {
	base := monster(t, `{"name": "Ogre", "source": "MM", "cr": "2", "str": 19, "wis": 7, "dex": 8,
		"skill": {"athletics": "+9", "perception": "-2"}}`)
	cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Ogre", "source": "MM",
		"_mod": {"_": {"mode": "addSkills", "skills": {"athletics": 1, "perception": 2, "stealth": 1}}}}}`)
	if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
		t.Fatal(probs)
	}
	// athletics: 2+4=6 < existing 9, kept. perception: 2*2-2=2 > -2. stealth: 2-1=1.
	if got := mustJSON(cp.Data["skill"]); got != `{"athletics":"+9","perception":"+2","stealth":"+1"}` {
		t.Errorf("skill = %s", got)
	}
	for cr, want := range map[string]int{"1/8": 2, "4": 2, "5": 3, "17": 6, "30": 9, "Unknown": 0} {
		if got := crToPB(cr); got != want {
			t.Errorf("crToPB(%s) = %d, want %d", cr, got, want)
		}
	}
	if crToPB(decode(t, `{"cr": {"cr": "9"}}`)["cr"]) != 4 {
		t.Error("crToPB should read {cr: ...} objects")
	}
}

func TestSpellModes(t *testing.T) {
	const mage = `{"name": "Mage", "source": "MM", "spellcasting": [{"name": "Spellcasting",
		"spells": {"0": {"spells": ["{@spell light}", "{@spell Mage hand}"]}, "1": {"slots": 4, "spells": ["{@spell shield}"]}},
		"will": ["{@spell detect magic}"], "daily": {"1e": ["{@spell fly}"]}},
		{"name": "Innate", "will": ["{@spell alter self}"]}]}`
	tests := []struct {
		name, mod, want string
	}{
		{"addSpells merges and sorts", `{"mode": "addSpells", "spells": {"0": {"spells": ["{@spell fire bolt}"]}, "1": {"slots": 3}, "2": {"slots": 2, "spells": ["{@spell web}"]}},
			"will": ["{@spell fly}"], "daily": {"1e": ["{@spell haste}"], "bad": ["x"]}}`,
			`{"daily":{"1e":["{@spell fly}","{@spell haste}"]},"name":"Spellcasting","spells":{"0":{"spells":["{@spell fire bolt}","{@spell light}","{@spell Mage hand}"]},"1":{"slots":3,"spells":["{@spell shield}"]},"2":{"slots":2,"spells":["{@spell web}"]}},"will":["{@spell detect magic}","{@spell fly}"]}`},
		{"replaceSpells", `{"mode": "replaceSpells", "spells": {"0": [{"replace": "{@spell light}", "with": ["{@spell thaumaturgy}", "{@spell guidance}"]}]},
			"daily": {"1e": [{"replace": "{@spell fly}", "with": "{@spell blink}"}]}}`,
			`{"daily":{"1e":["{@spell blink}"]},"name":"Spellcasting","spells":{"0":{"spells":["{@spell guidance}","{@spell Mage hand}","{@spell thaumaturgy}"]},"1":{"slots":4,"spells":["{@spell shield}"]}},"will":["{@spell detect magic}"]}`},
		{"removeSpells (will is a no-op, as in 5etools)", `{"mode": "removeSpells", "spells": {"1": ["{@spell shield}"]}, "will": ["{@spell detect magic}"], "daily": {"1e": ["{@spell fly}"]}}`,
			`{"daily":{"1e":[]},"name":"Spellcasting","spells":{"0":{"spells":["{@spell light}","{@spell Mage hand}"]},"1":{"slots":4,"spells":[]}},"will":["{@spell detect magic}"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := monster(t, mage)
			cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Mage", "source": "MM", "_mod": {"_": `+tt.mod+`}}}`)
			if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
				t.Fatal(probs)
			}
			if got := mustJSON(cp.Data["spellcasting"].([]any)[0]); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}

	t.Run("addSpells by trait name", func(t *testing.T) {
		base := monster(t, mage)
		cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Mage", "source": "MM",
			"_mod": {"_": {"mode": "addSpells", "name": "Innate", "will": ["{@spell fly}"]}}}}`)
		ResolveCopies(newStore(base, cp), nil)
		if got := mustJSON(cp.Data["spellcasting"].([]any)[1].(map[string]any)["will"]); got != `["{@spell alter self}","{@spell fly}"]` {
			t.Errorf("will = %s", got)
		}
	})
	t.Run("replaceSpells miss is reported", func(t *testing.T) {
		base := monster(t, mage)
		cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Mage", "source": "MM",
			"_mod": {"_": {"mode": "replaceSpells", "spells": {"1": [{"replace": "nope", "with": "x"}]}}}}}`)
		if probs := ResolveCopies(newStore(base, cp), nil); len(probs) != 1 {
			t.Errorf("problems = %v", probs)
		}
	})
}

func TestRenameArr(t *testing.T) {
	base := monster(t, goblin)
	cp := monster(t, `{"name": "Boss", "source": "XX", "_copy": {"name": "Goblin", "source": "MM",
		"_mod": {"action": {"mode": "renameArr", "renames": [{"rename": "Scimitar", "with": "Sword"}]}}}}`)
	if probs := ResolveCopies(newStore(base, cp), nil); len(probs) > 0 {
		t.Fatal(probs)
	}
	if got := mustJSON(pick(cp.Data, "action.names")); got != `["Sword","Shortbow"]` {
		t.Errorf("actions = %s", got)
	}
}
