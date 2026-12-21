package builder

import (
	"strings"
	"testing"

	"tntui/internal/model"
)

func expand(t *testing.T, es ...*RawEntity) (*Store, []Problem) {
	t.Helper()
	s := newStore(es...)
	if probs := ResolveCopies(s, nil); len(probs) > 0 {
		t.Fatal(probs)
	}
	return s, ExpandVersions(s, nil)
}

func TestInlineVersions(t *testing.T) {
	parent := monster(t, `{"name": "Spirit", "source": "TCE", "page": 10, "hasToken": true, "hasFluff": true,
		"otherSources": [{"source": "XYZ"}, {"source": "ABC"}],
		"action": [{"name": "Claw"}, {"name": "Bite"}],
		"_versions": [
			{"name": "Spirit (Flyer)", "source": "XYZ", "speed": {"fly": 30},
				"_mod": {"action": [{"mode": "removeArr", "names": "Bite"}, {"mode": "renameArr", "renames": {"rename": "Claw", "with": "Talon"}}]}},
			{"_abstract": {"name": "Spirit ({{color}})", "source": "TCE", "_mod": {"action": {"mode": "appendArr", "items": {"name": "{{color}} Breath", "entries": ["{{dmg}} {{nope}}"]}}}},
			 "_implementations": [{"_variables": {"color": "Red", "dmg": "fire"}}, {"_variables": {"color": "Blue", "dmg": "cold"}, "page": 99}]}
		]}`)
	s, probs := expand(t, parent)
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	get := func(name, source string) map[string]any {
		t.Helper()
		e, ok := s.Get(model.Ref{Kind: model.KindMonster, Name: name, Source: source})
		if !ok {
			t.Fatalf("%s|%s not created", name, source)
		}
		if e.VersionOf == nil || e.VersionOf.Name != "Spirit" {
			t.Errorf("%s: VersionOf = %v", name, e.VersionOf)
		}
		return e.Data
	}

	flyer := get("Spirit (Flyer)", "XYZ")
	if got := mustJSON(pick(flyer, "action.names")); got != `["Talon"]` {
		t.Errorf("flyer actions = %s", got)
	}
	for k, want := range map[string]string{"page": "10", "speed": `{"fly":30}`, "otherSources": `[{"source":"ABC"}]`, "hasToken": "null", "_versions": "null"} {
		if got := mustJSON(flyer[k]); got != want {
			t.Errorf("flyer %s = %s, want %s", k, got, want)
		}
	}

	red := get("Spirit (Red)", "TCE")
	if got := mustJSON(red["action"]); got != `[{"name":"Claw"},{"name":"Bite"},{"entries":["fire undefined"],"name":"Red Breath"}]` {
		t.Errorf("red actions = %s", got)
	}
	if blue := get("Spirit (Blue)", "TCE"); mustJSON(blue["page"]) != "99" {
		t.Errorf("implementation fields should override: page = %s", mustJSON(blue["page"]))
	}
	if _, ok := parent.Data["_versions"]; !ok {
		t.Error("the parent keeps its _versions")
	}
}

func TestMonsterVariantVersions(t *testing.T) {
	parent := monster(t, `{"name": "Balor", "source": "MM", "action": [{"name": "Whip"}],
		"variant": [
			{"type": "variant", "name": "Demon Summoning", "source": "MM", "page": 3, "_version": {"name": "Balor (Summoner)", "addAs": "action"},
				"entries": ["Summon a demon."]},
			{"type": "variant", "name": "Options", "_version": {"addHeadersAs": "trait"},
				"entries": ["intro text", {"type": "entries", "name": "Aura", "source": "MM", "entries": ["hot"]}, {"type": "entries", "name": "Empty"}]},
			{"type": "variant", "name": "Plain box", "entries": ["no _version"]}
		]}`)
	s, probs := expand(t, parent)
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	summoner, ok := s.Get(model.Ref{Kind: model.KindMonster, Name: "Balor (Summoner)", Source: "MM"})
	if !ok {
		t.Fatal("Balor (Summoner) not created")
	}
	if got := mustJSON(summoner.Data["action"]); got != `[{"name":"Whip"},{"entries":["Summon a demon."],"name":"Demon Summoning"}]` {
		t.Errorf("summoner actions = %s", got)
	}
	if _, ok := summoner.Data["variant"]; ok {
		t.Error("variant boxes should be dropped from the version")
	}
	options, ok := s.Get(model.Ref{Kind: model.KindMonster, Name: "Options", Source: "MM"})
	if !ok {
		t.Fatal("Options version not created (name and source fall back to the box and monster)")
	}
	if got := mustJSON(options.Data["trait"]); got != `[{"entries":["hot"],"name":"Aura"}]` {
		t.Errorf("options traits = %s", got)
	}
	if n := len(s.All()); n != 3 {
		t.Errorf("store has %d entities, want 3", n)
	}
}

func TestVersionProblems(t *testing.T) {
	existing := monster(t, `{"name": "Spirit (Flyer)", "source": "TCE"}`)
	parent := monster(t, `{"name": "Spirit", "source": "TCE", "_versions": [
		{"name": "Spirit (Flyer)"},
		{"name": "Spirit (Bad)", "_mod": {"action": {"mode": "replaceArr", "replace": "Nope", "items": []}}},
		{"name": "Spirit (Tpl)", "_templates": [{"name": "Missing", "source": "X"}]}]}`)
	_, probs := expand(t, existing, parent)
	want := []string{"duplicates an existing entity", "replaceArr", "templates not found"}
	if len(probs) != len(want) {
		t.Fatalf("problems = %v", probs)
	}
	all := ""
	for _, p := range probs {
		all += p.String() + "\n"
	}
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("no problem mentions %q:\n%s", w, all)
		}
	}
}
