package character

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// Try runs a script for sample characters, of a few levels and with both
// rules, and says what goes wrong: calls that ask for something there isn't
// are only found by making them. What it needs of the rest of a character,
// such as another feature's uses, isn't there, so that doesn't count.
func Try(src string) []string {
	var out []string
	add := func(when string, err error) {
		if err == nil || strings.Contains(err.Error(), "there's no ") || strings.Contains(err.Error(), " left") {
			return
		}
		msg := strings.TrimPrefix(strings.TrimPrefix(err.Error(), tryName), ", ")
		msg = strings.TrimPrefix(msg, ": ")
		if when != "" {
			msg = when + ", " + msg
		}
		if !slices.Contains(out, msg) && len(out) < 5 {
			out = append(out, msg)
		}
	}
	for _, rules := range []string{"2024", "2014"} {
		for _, level := range []int{1, 5, 11, 20} {
			s := trial(src, rules, level)
			if s.tryErr != nil {
				add("", s.tryErr)
				continue
			}
			for _, e := range trialEvents(s) {
				for _, m := range s.Moments(e) {
					add("on "+e.Name, m.try(s))
				}
			}
			for i := range s.Actions {
				add(s.Actions[i].Name, s.Act(i).try(s))
			}
		}
	}
	return out
}

const tryName = "script"

// trial is a character with nothing but a script, all its options and
// switches on.
func trial(src, rules string, level int) *Sheet {
	c := New("", rules)
	c.Abilities = Scores{16, 14, 14, 12, 12, 12}
	c.Classes = []Class{{Level: level}}
	c.Play.Damage = 1
	var s *Sheet
	for range 2 { // the first time to see what there is to pick and turn on
		s = &Sheet{C: c, Edition: c.Edition(), Level: level, PB: 2 + (level-1)/4}
		s.engine = engines.Get().(*engine)
		s.engine.vm.StartTurn()
		s.scores()
		s.takeScript(source{group: "Try", name: tryName, from: tryName, level: level, gain: 1, script: src}, map[string]bool{}, nil)
		s.runScripts(hookScores)
		s.scores()
		s.runScripts(hookSheet)
		s.attackScripts(gear{unarmed: true})
		s.trySpells()
		s.MaxHP = 10 * level
		s.uses(nil)
		s.play()
		s.actionScripts()
		engines.Put(s.engine)
		s.engine = nil
		c.Choices = map[string][]string{}
		for _, ch := range s.Choices {
			c.Choices[ch.ID] = ch.From[:min(ch.Count, len(ch.From))]
		}
		c.Play.Active = nil
		for _, w := range s.Switches {
			c.Play.Active = append(c.Play.Active, w.Name)
		}
	}
	return s
}

func trialEvents(s *Sheet) []Event {
	name := "Trial"
	if len(s.Switches) > 0 {
		name = s.Switches[0].Name
	}
	s.TakeEvents()
	s.Happened(OnDamage, "amount", 5, "lost", 5, "hp", s.HP())
	s.Happened(OnZeroHP, "amount", 5, "beyond", 0)
	s.Happened(OnHeal, "amount", 5, "hp", s.HP())
	for _, e := range []string{OnShortRest, OnLongRest, OnDawn, OnInitiative} {
		s.Happened(e)
	}
	s.Happened(OnSpend, "name", "spell slot", "amount", 1, "level", 1)
	s.Happened(OnCast, "name", "Light", "level", 1, "spell_level", 1, "school", "evocation", "concentration", false, "slot", true)
	s.Happened(OnCondition, "name", "Prone", "on", true)
	s.Happened(OnSwitch, "name", name, "on", true)
	s.Happened(OnLevelUp, "level", s.Level)
	return s.TakeEvents()
}

// try runs it, answering its questions with whatever fits.
func (m *Moment) try(s *Sheet) error {
	m.seed = rand.Uint64()
	for {
		r, err := m.Run(s)
		if err != nil || r.Ask == nil {
			return err
		}
		answer := map[string]string{AskNumber: "1", AskConfirm: Yes}[r.Ask.What]
		if r.Ask.What == AskPick {
			answer = r.Ask.From[0]
		}
		if err := m.Answer(r.Ask, answer); err != nil {
			return fmt.Errorf("%s: %w", r.Ask.Text, err)
		}
	}
}
