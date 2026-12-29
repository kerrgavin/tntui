package character

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect/tolua"
	"tntui/internal/model"
)

// Trial is an entry's script to try on a character in place of its own.
type Trial struct {
	Group   string   // "Feat", or a feature's class: "Cleric"
	Name    string   // the entry's
	Sources []string // its book, and those it's a new version of
	Level   int      // the class level a feature comes at
	Script  string
	had     bool
}

// is reports whether it's for x.
func (t *Trial) is(x source) bool {
	return strings.EqualFold(t.Group, x.group) && (strings.EqualFold(t.Name, x.name) || strings.EqualFold(t.Name, x.ref.Name)) &&
		(t.Level == 0 || t.Level == x.gain) && containsFold(t.Sources, x.ref.Source)
}

// takeTrial adds what's tried to a character without it.
func (s *Sheet) takeTrial(classes []loadedClass) {
	t := s.trial
	if t == nil || t.had {
		return
	}
	x := source{group: t.Group, name: t.Name, from: t.Name, gain: t.Level, level: s.Level, script: t.Script}
	for _, l := range classes {
		if strings.EqualFold(RefName(l.Class.Class), t.Group) {
			if x.level = l.Level; l.cls != nil {
				x.table = l.cls.Table
			}
		}
	}
	s.takeScript(x, map[string]bool{}, classes)
}

// Tried is what a script does to a character.
type Tried struct {
	Had     bool     // the character has the entry
	Picked  []string // what was picked for it, as nothing is yet
	Changes []string // "Armor Class: 15 → 16", "new: Lamplight, 3 uses, long rest"
	// On is what changes besides when its switches are on.
	Switches []string
	On       []string
	Problem  string // the script failed, so there's nothing else
}

// TryOn works out what a script does to a character: the sheet with it
// against the sheet without. The character isn't changed.
func (c *Character) TryOn(cat *catalog.Catalog, t Trial) (*Tried, error) {
	data, err := c.Encode(cat)
	if err != nil {
		return nil, err
	}
	if c, err = Parse(data); err != nil {
		return nil, err
	}
	if t.Group == "Item" {
		c.wear(cat, t)
	}
	src := t.Script
	sheet := func(script string) *Sheet {
		t.Script, t.had = script, false
		return c.compute(cat, &t)
	}
	out := &Tried{}
	without := sheet(tolua.Nothing)
	out.Had = t.had
	with := sheet(src)
	picked := false
	for _, ch := range with.Choices {
		if len(ch.Picked) > 0 || ch.Assumed != "" || len(ch.From) == 0 ||
			slices.ContainsFunc(without.Choices, func(o *Choice) bool { return o.ID == ch.ID }) {
			continue
		}
		pick := ch.From[:min(max(ch.Count, 1), len(ch.From))]
		c.SetChoice(ch.ID, pick)
		out.Picked = append(out.Picked, ch.Label()+": "+strings.Join(pick, ", "))
		picked = true
	}
	if picked {
		with = sheet(src)
	}
	if with.tryErr != nil && without.tryErr == nil {
		out.Problem = with.tryErr.Error()
		return out, nil
	}
	before, now := without.facts(), with.facts()
	out.Changes = compareFacts(before, now)
	for _, w := range with.Switches {
		if !w.On && !slices.ContainsFunc(without.Switches, func(o Switch) bool { return o.Name == w.Name }) {
			out.Switches = append(out.Switches, w.Name)
			c.Play.Active = append(c.Play.Active, w.Name)
		}
	}
	if len(out.Switches) > 0 {
		out.On = compareFacts(now, sheet(src).facts())
	}
	return out, nil
}

// wear puts an item of the packs on, so that it counts.
func (c *Character) wear(cat *catalog.Catalog, t Trial) {
	is := func(r model.Ref) bool { return strings.EqualFold(r.Name, t.Name) && containsFold(t.Sources, r.Source) }
	for i := range c.Equipment {
		if r, ok := ref(model.KindItem, c.Equipment[i].Item); ok && is(r) {
			c.Equipment[i].Equipped, c.Equipment[i].Attuned = true, true
			return
		}
	}
	for _, src := range t.Sources {
		r := model.Ref{Kind: model.KindItem, Name: t.Name, Source: src}
		if _, ok := Lookup[body.Item](cat, r); ok {
			c.Equipment = append(c.Equipment, Item{Item: RefTo(r), Equipped: true, Attuned: true})
			return
		}
	}
}

// fact is a line of the sheet: what it's about, and what it says.
type fact struct{ of, is string }

// facts are what a script can change of a sheet, in its order.
func (s *Sheet) facts() []fact {
	var out []fact
	add := func(of, is string) { out = append(out, fact{of, is}) }
	num := func(of string, n int) { add(of, strconv.Itoa(n)) }
	list := func(of string, items []string) {
		for _, x := range items {
			add(of+": "+x, "")
		}
	}
	for i, name := range abilityNames {
		num(name, s.Scores[i])
	}
	num("Armor Class", s.AC)
	num("hit points", s.MaxHP)
	num("speed", s.Speed)
	for _, x := range s.Speeds {
		mode, feet, _ := strings.Cut(x, " ")
		add(mode+" speed", feet)
	}
	num("darkvision", s.Darkvision)
	num("passive Perception", s.Passive)
	list("sense", s.Senses)
	for _, r := range s.Rolls() {
		add(r.Name, rollWords(r))
	}
	for _, ca := range s.Casting {
		num(ca.Class+" spell save DC", ca.DC)
		num(ca.Class+" cantrips", ca.Cantrips)
		num(ca.Class+" spells "+ca.Label, ca.Prepared)
	}
	list("resistance", s.Resist)
	list("armor", s.Armor)
	list("weapons", s.Weapons)
	list("tools", s.Tools)
	list("language", s.Languages)
	for _, g := range s.Grants {
		add("spell: "+g.Ref.Name, "")
	}
	for _, u := range s.Uses {
		back := ""
		if u.Back != "" {
			back = " (" + u.Back + ")"
		}
		add(u.Name, plural(u.Max, "use")+", "+u.Reset+back)
	}
	for _, x := range s.Spends {
		from := x.From
		if x.Pool >= 0 && x.Pool < len(s.Uses) && from == "" {
			from = s.Uses[x.Pool].Name
		}
		is := "in the tracker"
		if from != "" {
			is = "takes " + strconv.Itoa(max(x.Cost, 1)) + " of " + from
		}
		add(x.Name, is)
	}
	for _, x := range s.Regains {
		add(x.Name, "gives back "+x.r.What)
	}
	for _, x := range s.Switches {
		add("switch: "+x.Name, "")
	}
	for _, x := range s.Actions {
		add("action: "+x.Name, x.Note)
	}
	for _, ch := range s.Choices {
		add("choice: "+ch.Label(), fmt.Sprintf("%d of %s", ch.Count, strings.Join(ch.From, ", ")))
	}
	for _, x := range s.MoreSkills {
		add("choice: "+x.Name, plural(x.Count, "skill"))
	}
	for _, x := range s.MoreExpertise {
		add("choice: "+x.Name, "expertise in "+plural(x.Count, "skill"))
	}
	for _, sp := range s.spellBodies() {
		slot := sp.Level
		for _, r := range s.SpellRolls(sp, slot, false) {
			add(r.Name, rollWords(r))
		}
	}
	for _, n := range s.Notes {
		add("note: "+n, "")
	}
	return out
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}

// spellBodies are the spells it knows or is given, each once.
func (s *Sheet) spellBodies() []*body.Spell {
	var refs []model.Ref
	add := func(r model.Ref) {
		if !slices.ContainsFunc(refs, func(o model.Ref) bool { return strings.EqualFold(o.Name, r.Name) }) {
			refs = append(refs, r)
		}
	}
	for _, x := range s.C.Spells {
		if r, ok := ref(model.KindSpell, x.Spell); ok {
			add(r)
		}
	}
	for _, g := range s.Grants {
		add(g.Ref)
	}
	var out []*body.Spell
	for _, r := range refs {
		if b, ok := Lookup[body.Spell](s.cat, r); ok {
			out = append(out, b)
		}
	}
	return out
}

// rollWords is a roll in words: "1d8+3 slashing", "1d20+5 advantage".
func rollWords(x Roll) string {
	if x.Fails != "" {
		return "fails (" + x.Fails + ")"
	}
	out := strings.TrimSpace(x.Dice.String() + " " + x.Type)
	for _, p := range x.More {
		out += " + " + strings.TrimSpace(p.Dice.String()+" "+p.Type)
	}
	if x.Note != "" {
		out += " (" + x.Note + ")"
	}
	return out
}

// compareFacts says what's different: changed, new and gone.
func compareFacts(before, now []fact) []string {
	index := func(list []fact) map[string]string {
		out, times := map[string]string{}, map[string]int{}
		for i, f := range list {
			if times[f.of]++; times[f.of] > 1 { // a second longsword
				list[i].of = fmt.Sprintf("%s (%d)", f.of, times[f.of])
			}
			out[list[i].of] = f.is
		}
		return out
	}
	before, now = slices.Clone(before), slices.Clone(now)
	was, is := index(before), index(now)
	line := func(f fact) string {
		if f.is == "" {
			return f.of
		}
		return f.of + ": " + f.is
	}
	var out []string
	for _, f := range now {
		old, had := was[f.of]
		switch {
		case !had:
			out = append(out, "new: "+line(f))
		case old != f.is:
			out = append(out, f.of+": "+old+" → "+f.is)
		}
	}
	for _, f := range before {
		if _, has := is[f.of]; !has {
			out = append(out, "gone: "+line(f))
		}
	}
	return out
}
