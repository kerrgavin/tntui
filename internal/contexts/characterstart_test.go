package contexts

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tntui/internal/body"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// startChar is a character of a homebrew class, Lamplighter, that starts
// with gear, next to the SRD.
func startChar(t *testing.T, c *character.Character, gear []string) (*tui.App, *Characters) {
	t.Helper()
	dir := t.TempDir()
	srd, _ := filepath.Glob(filepath.Join(srdDir(t), "*.pack"))
	for _, f := range srd {
		if err := os.Symlink(f, filepath.Join(dir, filepath.Base(f))); err != nil {
			t.Fatal(err)
		}
	}
	p, err := store.Create(filepath.Join(dir, "Brew.pack"), pack.Manifest{ID: "Brew", Name: "Bob's Book", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Bob's Book", Abbrev: "BB", Kind: model.SourceRulebook, Edition: model.EditionOne}}})
	if err == nil {
		err = p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindClass, Name: "Lamplighter", Source: "Brew", Edition: model.EditionOne},
			Body: &body.Class{Name: "Lamplighter", Source: "Brew", HitDie: 8, StartingEquipment: gear}})
	}
	if err == nil {
		err = p.Save(store.Options{})
	}
	if err != nil {
		t.Fatal(err)
	}
	env := envFrom(t, dir)
	env.CharacterDir = t.TempDir()
	c.Classes = []character.Class{{Class: "Lamplighter|Brew", Level: 1}}
	data, err := c.Encode(nil)
	if err == nil {
		err = os.WriteFile(filepath.Join(env.CharacterDir, "wick.yaml"), data, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	a := appFrom(env, 150, 46)
	typeKeys(a, ":characters", "enter")
	return a, a.Context().(*Characters)
}

func toEquipment(c *Characters) {
	c.build.goTo(slices.IndexFunc(buildSteps, func(s buildStep) bool { return s.key == "equipment" }))
}

func carried(c *character.Character) string {
	var out []string
	for _, it := range c.Equipment {
		s := it.Label()
		if it.Item == "" {
			s = "'" + s + "'"
		}
		if it.Count > 1 {
			s += fmt.Sprint(" ×", it.Count)
		}
		if it.Equipped {
			s += "*"
		}
		out = append(out, s)
	}
	return fmt.Sprint(out)
}

// A homebrew class's starting equipment is asked about choice by choice,
// what an option leaves open right after it, and added at the end.
func TestStartingEquipment(t *testing.T) {
	c := character.New("Wick", "2024")
	a, chars := startChar(t, c, []string{
		"Chain Mail; Lamp Oil Coat / Leather Armor",
		"any 2 martial melee weapons; Shield / {@item Club|XPHB|knobbly stick}",
		"20 arrows; 5 lamp wicks; {@item Holy Symbol|XPHB|wick charm (from the last lamplighter you knew)}; 15 gp; 3 sp",
	})
	typeKeys(a, ":edit", "enter", "n", "N")
	toEquipment(chars)
	screenHas(t, screen(a), "Lamplighter's equipment…")
	typeKeys(a, "g", "enter")
	screenHas(t, screen(a), "Choice 1 of 2", "Chain Mail, Lamp Oil Coat", "Leather Armor")
	typeKeys(a, "enter", "enter")
	screenHas(t, screen(a), "Which martial melee weapon?", "2 to choose")
	typeKeys(a, "esc") // nothing's added halfway
	if ch := onlyChar(t, chars); len(ch.Equipment) > 0 || ch.Coins != (character.Coins{}) || len(ch.Started) > 0 {
		t.Fatalf("added on esc: %s %v", carried(ch), ch.Coins)
	}
	typeKeys(a, "g", "enter", "enter", "enter", "/longsword", "enter", "enter", "/longsword", "enter", "enter")
	want := "[Chain Mail* 'Lamp Oil Coat' Longsword ×2* Shield* Arrow ×20 '5 lamp wicks' Wick charm]"
	ch := onlyChar(t, chars)
	if got := carried(ch); got != want || ch.Coins != (character.Coins{GP: 15, SP: 3}) || !slices.Equal(ch.Started, []string{"Lamplighter"}) {
		t.Fatalf("got  %s %v %v\nwant %s", got, ch.Coins, ch.Started, want)
	}
	screenHas(t, screen(a), "taken", "added Lamplighter's equipment: 8 things, 15 gp, 3 sp")
	// Again only after asking; esc keeps what there is.
	typeKeys(a, "g", "enter")
	screenHas(t, screen(a), "Add Lamplighter's equipment again?")
	typeKeys(a, "esc")
	if got := carried(onlyChar(t, chars)); got != want {
		t.Errorf("esc added: %s", got)
	}
	typeKeys(a, "g", "enter", "enter", "j", "enter", "j", "enter")
	if ch = onlyChar(t, chars); ch.Coins.GP != 30 || !slices.ContainsFunc(ch.Equipment, func(it character.Item) bool {
		return it.Name == "Knobbly stick" && it.Item == "Club|XPHB"
	}) {
		t.Errorf("again: %s %v", carried(ch), ch.Coins)
	}
	if n := len(ch.Started); n != 1 {
		t.Errorf("%d started", n)
	}
}

// Every kind a class can leave open has ordinary items, and only those.
func TestGearKinds(t *testing.T) {
	for _, rules := range []string{"2014", "2024"} {
		_, c := playedChar(t, func(c *character.Character) { c.Rules = rules })
		b := newBuilder(c, "equipment")
		for _, k := range character.GearKinds {
			var names []string
			for _, id := range b.gearOfKinds([]string{k}) {
				names = append(names, c.env.Catalog.Entity(id).Row.Name)
			}
			t.Log(rules, k, names)
			if len(names) == 0 {
				t.Errorf("%s: no %s", rules, k)
			}
		}
	}
}
