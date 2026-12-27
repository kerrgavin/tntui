package character

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// inPlay runs what a script does at an event, answering its questions.
func inPlay(t *testing.T, s *Sheet, m *Moment, answers ...string) (*Result, []string) {
	t.Helper()
	var asked []string
	for {
		r, err := m.Run(s)
		if err != nil {
			t.Fatal(err)
		}
		if r.Ask == nil {
			return r, asked
		}
		asked = append(asked, r.Ask.Text)
		if len(answers) == 0 {
			t.Fatalf("asked %q", asked)
		}
		if err := m.Answer(r.Ask, answers[0]); err != nil {
			t.Fatal(err)
		}
		answers = answers[1:]
	}
}

// moment is the one script that does something at an event.
func moment(t *testing.T, s *Sheet, name string) *Moment {
	t.Helper()
	for _, e := range s.TakeEvents() {
		if e.Name == name {
			if m := s.Moments(e); len(m) == 1 {
				return m[0]
			}
		}
	}
	t.Fatalf("nothing happens at %s; notes %q", name, s.Notes)
	return nil
}

func asFighter(c *Character) { c.Classes = []Class{{Class: "Fighter|XPHB", Level: 5}} }

func TestEvent(t *testing.T) {
	s := withScript(t, `
		function character.sheet(c)
			c:use{name = "Spark", max = 2, reset = "long rest"}
			c:switch("Glow")
		end
		function character.on.zero_hp(c, e)
			assert(c.hp == 0 and c.max_hp > 0 and e.beyond == 3 and c:is_on("glow"))
			c:remember("times", (c.state.times or 0) + 1)
			if c:left("Spark") == 0 then return end
			c:spend("Spark")
			assert(c:left("Spark") == 1)
			c:set_hp(c.state.times * 2)
			c:turn_off("Glow")
			c:add_condition("Prone")
		end`, func(c *Character) { asFighter(c); c.Play.Active = []string{"Glow"} })
	s.Hurt(s.MaxHP + 3)
	r, _ := inPlay(t, s, moment(t, s, OnZeroHP))
	if !r.Confirm || !r.Changes || r.Summary() != "Spark −1, hit points 0 → 2, Glow off, prone" {
		t.Errorf("%+v", r)
	}
	if s.HP() != 0 || len(s.C.Play.Uses) > 0 || s.C.Play.Remembered != nil || !s.C.Play.isActive("Glow") {
		t.Errorf("running it changed the character: %+v", s.C.Play)
	}
	r.Apply(s)
	if p := s.C.Play; s.HP() != 2 || p.Uses["Spark"] != 1 || p.isActive("Glow") || !slices.Equal(p.Conditions, []string{"Prone"}) {
		t.Errorf("after it: %+v", p)
	}
	if got := s.TakeEvents(); len(got) != 0 {
		t.Errorf("a script set off %v", got)
	}
	// What it remembers is in the file.
	data, err := s.C.Encode(nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil || c.Play.Remembered["Feat/Alert"]["times"] != 1 {
		t.Errorf("%v, remembered %v", err, c.Play.Remembered)
	}
}

// Losing hit points is asked about as well; gaining something isn't.
func TestEventConfirm(t *testing.T) {
	for do, want := range map[string]bool{`c:hurt(1)`: true, `c:set_hp(1)`: true, `c:spend_hit_die()`: true, `c:give_temp_hp(3)`: false,
		`c:heal(1)`: false, `c:tell("hello")`: false, `if c:confirm("Sure?") then c:spend_hit_die() end`: true} {
		s := withScript(t, "function character.on.initiative(c, e) "+do+" end", func(c *Character) { asFighter(c); c.Play.Damage = 5 })
		s.Happened(OnInitiative)
		if r, _ := inPlay(t, s, moment(t, s, OnInitiative), "yes"); r.Confirm != want {
			t.Errorf("%s: confirm %v", do, r.Confirm)
		}
	}
}

func TestAction(t *testing.T) {
	src := `
		function character.sheet(c) c:use{name = "Spark", max = 2, reset = "long rest"} end
		function character.actions(c)
			c:action{name = "Mend", note = "1d6 + " .. c.pb, from = "Spark", run = function()
				local ok, n = pcall(function() return c:roll("1d6 + " .. c.pb, "Mending") end)
				local kind = c:pick("Which way?", {"slow", "fast"})
				local r = math.random(1, 1000000)
				if c:confirm("Again " .. r .. "?") then n = n * 2 end
				c:spend("Spark", kind == "fast" and 2 or 1)
				c:heal(n)
			end}
			c:action{name = "Lose", from = "Nothing like it", run = function() end}
			if c.hp < 10 then c:action{name = "Shout", run = function() c:tell("aaa") end} end
		end`
	s := withScript(t, src, func(c *Character) { asFighter(c); c.Play.Damage = 20 })
	s.Actions = slices.DeleteFunc(s.Actions, func(a Action) bool { return a.From == "Second Wind" })
	if len(s.Actions) != 1 || s.Actions[0].Name != "Mend" || s.Actions[0].Note != "1d6 + 3" || s.Actions[0].From != "Spark" {
		t.Fatalf("actions %+v, notes %q", s.Actions, s.Notes)
	}
	m := s.Act(0)
	r, asked := inPlay(t, s, m, "7", "fast", "yes")
	if len(asked) != 3 || asked[0] != "Mending: roll 1d6 + 3" || r.Confirm {
		t.Errorf("asked %q, confirm %v", asked, r.Confirm)
	}
	// The same random numbers at each run, so the question fits its answer.
	if again, err := m.Run(s); err != nil || again.Summary() != r.Summary() {
		t.Errorf("another run: %v, %+v", err, again)
	}
	hp := s.HP()
	r.Apply(s)
	if s.HP() != hp+14 || s.C.Play.Uses["Spark"] != 2 {
		t.Errorf("HP %d → %d, used %v", hp, s.HP(), s.C.Play.Uses)
	}
	// Not enough left: nothing at all happens.
	s.Uses[s.pool("Spark")].Used = 2
	if _, err := m.Run(s); err == nil || !strings.Contains(err.Error(), "not enough left: Spark") {
		t.Errorf("err %v", err)
	}
}

func TestAnswers(t *testing.T) {
	m := &Moment{}
	for _, bad := range []struct {
		q Question
		a string
	}{{Question{What: AskNumber}, "x"}, {Question{What: AskNumber}, "-1"}, {Question{What: AskNumber, Max: 5}, "6"}, {Question{What: AskPick, From: []string{"a"}}, "b"}} {
		if m.Answer(&bad.q, bad.a) == nil {
			t.Errorf("%+v took %q", bad.q, bad.a)
		}
	}
}

// Whatever goes wrong in play is an error that names the script, and
// changes nothing.
func TestPlayFails(t *testing.T) {
	for do, want := range map[string]string{
		`c:spend("Nothing")`:                           "there's no Nothing",
		`c:spend_hit_die() error("oh no")`:             "Alert, line 1: oh no",
		`c:spend("Spark", -1)`:                         "can't be below 0",
		`c:spend("Spark", 3)`:                          "not enough left",
		`c:heal(-5)`:                                   "can't be below 0",
		`c:heal(1.5)`:                                  "a whole number",
		`c:turn_on("Nope")`:                            "there's no switch Nope",
		`c:spend_slot(9)`:                              "no level 9 slot left",
		`c:remember("f", {})`:                          "can keep numbers",
		`c:remember("f", ("x"):rep(300))`:              "",
		`for i = 1, 20 do c:remember("k" .. i, i) end`: "can keep 16 things",
		`while true do end`:                            "ran for too long",
		`while true do pcall(c.heal, c, 1) end`:        "",
		`c:bonus("ac", 1)`:                             `c has no "bonus"`,
		`c:action{name = "x", run = function() end}`:   `c has no "action"`,
		`local x = e.nothing`:                          "nothing",
		`c:remember("f", function() end)`:              "can keep numbers",
		`c.state.x = 1`:                                "",
		`c.hp = 100`:                                   "",
	} {
		s := withScript(t, `function character.sheet(c) c:use{name = "Spark", max = 2, reset = "long rest"} end
`+"function character.on.dawn(c, e) "+do+" end", asFighter)
		before := fmt.Sprintf("%+v", s.C.Play)
		s.Happened(OnDawn)
		_, err := moment(t, s, OnDawn).Run(s)
		if err == nil || !strings.Contains(strings.ReplaceAll(err.Error(), "line 2", "line 1"), want) {
			t.Errorf("%s: %v, want %q", do, err, want)
		}
		if after := fmt.Sprintf("%+v", s.C.Play); after != before {
			t.Errorf("%s changed the character: %s", do, after)
		}
	}
	// Asking forever, and changing things while only listing the actions.
	s := withScript(t, `function character.on.dawn(c) while true do c:roll("1d4") end end`, asFighter)
	s.Happened(OnDawn)
	m := moment(t, s, OnDawn)
	for i := 0; ; i++ {
		r, err := m.Run(s)
		if err != nil {
			break
		}
		if r.Ask == nil || i > 20 {
			t.Fatalf("%d questions, %+v", i, r)
		}
		_ = m.Answer(r.Ask, "1")
	}
	s = withScript(t, `function character.actions(c) c:heal(5) end`, asFighter)
	if !strings.Contains(strings.Join(s.Notes, "\n"), "only for what an action runs") {
		t.Errorf("notes %q", s.Notes)
	}
}

func TestEvents(t *testing.T) {
	s := withScript(t, `function character.sheet(c)
		c:use{name = "Glow", max = 1, reset = "long rest"}
		c:switch("Glow")
	end`, asFighter)
	names := func(do func()) string {
		do()
		var out []string
		for _, e := range s.TakeEvents() {
			out = append(out, e.Name)
		}
		return strings.Join(out, " ")
	}
	for _, x := range []struct {
		do   func()
		want string
	}{
		{func() { s.Hurt(0) }, ""},
		{func() { s.Hurt(3) }, "damage"},
		{func() { s.Heal(1) }, "heal"},
		{func() { s.Hurt(500) }, "damage zero_hp"},
		{func() { s.Hurt(5) }, "damage"}, // already at 0
		{func() { s.ShortRest(1, 5) }, "short_rest"},
		{func() { s.LongRest() }, "long_rest"},
		{func() { s.Flip(0, false) }, "spend switch"},
		{func() { s.UseFeature(s.Switches[0].Pool, 1) }, ""}, // none left
		{func() { s.UseFeature(s.Switches[0].Pool, -1) }, ""},
		{func() { s.UseHitDie(0, 1) }, "spend"},
		{func() { s.UseSlot(1, 1) }, ""}, // a asFighter has none
		{func() { _ = s.Cast("Light", 0, 0, "evocation", false) }, "cast"},
	} {
		if got := names(x.do); got != x.want {
			t.Errorf("got %q, want %q", got, x.want)
		}
	}
}

// The scripts that come with the books.
func TestRealCases(t *testing.T) {
	cat := load(t, "srd-packs")
	for _, x := range []struct {
		rules, src string
		hp         int
	}{{"2024", "XPHB", 22}, {"2014", "PHB", 1}} {
		c := New("x", x.rules)
		c.Abilities = Scores{16, 14, 14, 10, 10, 10}
		c.Classes = []Class{{Class: "Barbarian|" + x.src, Level: 11}}
		c.Play.Active = []string{"Rage"}
		fall := func(beyond int) (*Result, []string) {
			s := c.Compute(cat)
			s.Hurt(s.HP() + beyond)
			r, asked := inPlay(t, s, moment(t, s, OnZeroHP), "yes")
			r.Apply(s)
			return r, asked
		}
		for _, dc := range []string{"DC 10", "DC 15"} {
			r, asked := fall(0)
			if len(asked) != 1 || !strings.Contains(asked[0], dc) || r.Confirm || c.Compute(cat).HP() != x.hp {
				t.Errorf("%s: asked %q, HP %d, %+v", x.rules, asked, c.Compute(cat).HP(), r)
			}
		}
		if _, asked := fall(500); len(asked) != 0 {
			t.Errorf("%s: dead outright, asked %q", x.rules, asked)
		}
		s := c.Compute(cat)
		s.ShortRest(0, 0)
		r, _ := inPlay(t, s, moment(t, s, OnShortRest))
		r.Apply(s)
		if len(c.Play.Remembered) != 0 {
			t.Errorf("%s: after a rest it remembers %v", x.rules, c.Play.Remembered)
		}

		c = New("x", x.rules)
		c.Classes = []Class{{Class: "Fighter|" + x.src, Level: 5}}
		c.Species = map[string]string{"PHB": "Half-Orc|PHB", "XPHB": "Orc|XPHB"}[x.src]
		s = c.Compute(cat)
		s.Hurt(s.MaxHP)
		r, _ = inPlay(t, s, moment(t, s, OnZeroHP))
		if !r.Confirm || r.Summary() != "Relentless Endurance −1, hit points 0 → 1" {
			t.Errorf("%s: %+v", x.rules, r)
		}
		r.Apply(s)
		s = c.Compute(cat)
		s.Hurt(1)
		if r, _ = inPlay(t, s, moment(t, s, OnZeroHP)); r.Changes {
			t.Errorf("%s: a second time: %+v", x.rules, r)
		}
		if len(s.Actions) != 1 || s.Actions[0].From != "Second Wind" {
			t.Fatalf("%s: actions %+v, uses %+v, notes %q", x.rules, s.Actions, s.Uses, s.Notes)
		}
		r, asked := inPlay(t, s, s.Act(0), "9")
		r.Apply(s)
		if asked[0] != "Roll 1d10 + 5" || s.HP() != 9 || c.Play.Uses["Second Wind"] != 1 {
			t.Errorf("%s: asked %q, HP %d, used %v", x.rules, asked, s.HP(), c.Play.Uses)
		}
	}
}
