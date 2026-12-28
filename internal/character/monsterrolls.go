package character

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/dice"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// Creature is what a stat block leaves to whoever has the creature, for its
// rolls.
type Creature struct {
	Initiative *int // nil if it has none
	Lair       entries.Nodes
	SpellLevel int     // the spell's that summoned it; 0 for the lowest it can be
	PB         int     // its summoner's, or 0 for its own
	Attack     *int    // its summoner's spell attack bonus; nil if it isn't known
	Mods       *[6]int // and ability modifiers
	Spell      *int    // and spellcasting ability modifier
}

// MonsterRolls lists what a creature can roll: its actions' attacks, damage
// and recharges, read from the dice marked in its text, then its saves,
// checks and hit points.
func MonsterRolls(m *body.Monster, c Creature) []Roll {
	if c.SpellLevel == 0 {
		c.SpellLevel = m.SummonedBySpellLevel
	}
	if c.PB == 0 && m.CR != nil {
		c.PB, _ = model.CRToPB(m.CR.CR)
	}
	r := &textRolls{c: c, seen: map[string]bool{}}
	casting := func(as string) {
		for _, s := range m.Spellcasting {
			if s.DisplayAs == as {
				r.entry(s.Name, append(slices.Clone(s.Header), s.Footer...))
			}
		}
	}
	for _, x := range []struct {
		kind, casting string
		list          entries.Nodes
	}{
		{"Actions", "action", m.Actions}, {"Bonus actions", "bonus", m.Bonus}, {"Reactions", "reaction", m.Reactions},
		{"Legendary actions", "legendary", m.Legendary}, {"Mythic actions", "mythic", m.Mythic}, {"Traits", "", m.Traits},
		{"Lair", "lair", c.Lair},
	} {
		r.kind = x.kind
		r.entry(strings.TrimSuffix(x.kind, "s"), x.list)
		casting(x.casting)
	}
	out := r.out

	mods := [6]*int{}
	for i, a := range m.Abilities {
		if a.Special == "" && a.Score > 0 {
			n := Mod(a.Score)
			mods[i] = &n
		}
	}
	named := func(list []body.Bonus, name string) *int {
		for _, b := range list {
			if strings.EqualFold(b.Name, name) {
				if n, ok := c.bonus(b.Value); ok {
					return &n
				}
			}
		}
		return nil
	}
	add := func(kind, name string, own, or *int) {
		if own == nil {
			own = or
		}
		if own != nil {
			out = append(out, Roll{Kind: kind, Name: name, Dice: plainD20(*own)})
		}
	}
	for i, name := range abilityNames {
		add("Saves", name+" save", named(m.Saves, Abilities[i]), mods[i])
	}
	if c.Initiative != nil {
		d := plainD20(*c.Initiative)
		if m.Initiative != nil {
			d.Edge = map[string]int{"adv": 1, "dis": -1}[m.Initiative.AdvantageMode]
		}
		out = append(out, Roll{Kind: "Checks", Name: "Initiative", Dice: d})
	}
	for _, sk := range Skills {
		add("Checks", sk.Name, named(m.Skills, sk.Name), mods[sk.Ability])
	}
	for i, name := range abilityNames {
		add("Checks", name+" check", nil, mods[i])
	}
	if d, err := dice.Parse(m.HP.Formula); err == nil && d.Rolls() {
		out = append(out, Roll{Kind: "Hit points", Name: "Hit points", Dice: d})
	}
	return out
}

// CompanionRolls are a companion's, with the character's numbers where its
// stat block asks for them.
func (s *Sheet) CompanionRolls(x *CompanionSheet, c Creature) []Roll {
	c.SpellLevel, c.PB, c.Mods = max(x.Level, x.Body.SummonedBySpellLevel), s.PB, &s.Mods
	for _, cast := range s.Casting {
		if cast.Ability >= 0 && (c.Attack == nil || cast.Hit > *c.Attack) {
			c.Attack, c.Spell = &cast.Hit, &s.Mods[cast.Ability]
		}
	}
	rolls := MonsterRolls(x.Body, c)
	hinder(rolls, x.Conditions, s.Edition)
	return rolls
}

func plainD20(bonus int) dice.Dice {
	return dice.Dice{Terms: []dice.Term{{N: 1, Faces: 20}}}.Plus(bonus)
}

var (
	ownPB    = regexp.MustCompile(`^([+-]?\d+)(?: (?:plus|\+) PB(?: × (\d+))?)?(?: \(.*\))?$`)
	lessRe   = regexp.MustCompile(`\((\d+) - (\d+)\)d`)
	oneType  = regexp.MustCompile(`^\)? ?([A-Za-z]+(?: or [A-Za-z]+)?) damage\b`)
	unitRe   = regexp.MustCompile(`^\)? ?((?:temporary )?hit points|(?:round|minute|hour|day|turn|level)s?|feet)\b`)
	joinRe   = regexp.MustCompile(`\b(?:plus|and) ?(?:\d+ )?\(?$`)
	orRe     = regexp.MustCompile(`\bor\b`)
	tailRe   = regexp.MustCompile(`,?(?: or| plus| and)? ?(?:\d+ )?\(?$`)
	limitRe  = regexp.MustCompile(`^,? ?((?:or |but )?(?:if|when|while|with|in|on|at|against|to) .*)$`)
	yoursRe  = regexp.MustCompile(`(?i)^\)?,? (?:plus|\+) your (spellcasting ability|\w+) modifier`)
	moreRe   = regexp.MustCompile(`(?i)^\)?,? (?:plus|\+) (your [a-z ]*?(?:level|bonus))\b`)
	ofType   = regexp.MustCompile(`\b([A-Za-z]+) damage equal to (?:\d+ \()?$`)
	healRe   = regexp.MustCompile(`(?i)\b(?:regains?|restores?|heals?)\b[^.]*$`)
	saveRe   = regexp.MustCompile(`(?i)\bsaving throw|\bsave\b`)
	costRe   = regexp.MustCompile(`(?i) ?\((?:costs|recharge|\d+/)[^)]*\)`)
	targetRe = regexp.MustCompile(`^to (?:the|its|that) target$`)
	flatRe   = regexp.MustCompile(`^(\d+)( [A-Za-z]+ damage\b)`)
)

// bonus reads a save's or skill's bonus: "+7", or "+2 plus PB".
func (c Creature) bonus(text string) (int, bool) {
	m := ownPB.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	if strings.Contains(text, "PB") {
		times := 1
		if m[2] != "" {
			times, _ = strconv.Atoi(m[2])
		}
		if c.PB == 0 {
			return 0, false
		}
		n += times * c.PB
	}
	return n, true
}

// dice reads a tag's dice: "1d8 + 3 + summonSpellLevel".
func (c Creature) dice(text string) (dice.Dice, bool) {
	text = strings.ReplaceAll(text, "summonSpellLevel", strconv.Itoa(c.SpellLevel))
	if c.PB > 0 {
		text = strings.ReplaceAll(text, "PB", strconv.Itoa(c.PB))
	}
	text = lessRe.ReplaceAllStringFunc(text, func(s string) string {
		m := lessRe.FindStringSubmatch(s)
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		return strconv.Itoa(max(a-b, 0)) + "d"
	})
	d, err := dice.Parse(text)
	return d.Simple(), err == nil
}

// textRolls gathers the rolls marked in text.
type textRolls struct {
	c    Creature
	kind string
	out  []Roll
	seen map[string]bool // by what they'd look like
	// For a spell: attack is set if it makes one, and skip is what's left
	// out of its text.
	spell, attack bool
	skip          *regexp.Regexp
}

func (r *textRolls) add(x Roll) {
	x.Kind = r.kind
	key := x.Name + "|" + x.Dice.String() + "|" + x.Type + "|" + x.Note
	if !r.seen[key] {
		r.seen[key] = true
		r.out = append(r.out, x)
	}
}

// entry reads an entry's own text, then the named entries in it.
func (r *textRolls) entry(name string, list entries.Nodes) {
	var text []string
	type part struct {
		name string
		list entries.Nodes
	}
	var parts []part
	entries.Walk(list, func(n entries.Node) bool {
		switch n := n.(type) {
		case entries.Text:
			text = append(text, string(n))
		case entries.Entries:
			if n.Name != "" {
				parts = append(parts, part{n.Name, n.Children})
				return false
			}
		case entries.ListItem:
			if n.Name != "" {
				parts = append(parts, part{n.Name, n.Children})
				return false
			}
		case entries.Spellcasting:
			parts = append(parts, part{n.Name, append(slices.Clone(n.Header), n.Footer...)})
			return false
		}
		return true
	})
	recharge := 0
	var title strings.Builder
	for _, seg := range markup.Parse(name) {
		if t, ok := seg.(markup.Tag); ok && t.Name == "recharge" {
			if recharge = 6; t.Arg(0) != "" {
				recharge, _ = strconv.Atoi(t.Arg(0))
			}
			continue
		}
		markup.WritePlain(&title, []markup.Segment{seg})
	}
	name = strings.Trim(costRe.ReplaceAllString(title.String(), ""), " .:")
	for _, t := range text {
		r.text(name, t)
	}
	if recharge > 0 {
		r.add(Roll{Name: name + " recharge", Dice: dice.Dice{Terms: []dice.Term{{N: 1, Faces: 6}}}, Does: RollRecharge, Need: recharge})
	}
	for _, p := range parts {
		r.entry(p.name, p.list)
	}
}

// text reads one paragraph. What joins two amounts of damage with "plus" is
// one roll; "or" and "if" start another.
func (r *textRolls) text(name, source string) {
	type mark struct {
		dice   dice.Dice
		ok     bool
		hit    bool
		pb     bool   // its summoner's proficiency bonus is left out
		after  string // the words up to the next one
		before string // and since the last one, in its sentence
		damage bool   // it's marked as damage
	}
	var marks []mark
	var plain strings.Builder
	close := func() {
		if len(marks) > 0 {
			marks[len(marks)-1].after = plain.String()
		}
		plain.Reset()
	}
	put := func(m mark) {
		m.before = plain.String()
		if i := strings.LastIndex(m.before, ". "); i >= 0 {
			m.before = m.before[i+2:]
		}
		close()
		marks = append(marks, m)
	}
	if r.skip != nil {
		source = r.skip.ReplaceAllString(source, "")
	}
	afterHit := false
	for _, seg := range markup.Parse(source) {
		t, ok := seg.(markup.Tag)
		if !ok {
			text := string(seg.(markup.Text))
			if m := flatRe.FindStringSubmatch(text); afterHit && m != nil { // "Hit: 1 piercing damage"
				d, ok := r.c.dice(m[1])
				put(mark{dice: d, ok: ok})
				text = text[len(m[1]):]
			}
			plain.WriteString(text)
			afterHit = false
			continue
		}
		afterHit = t.Name == "h"
		switch t.Name {
		case "hit":
			n, ok := r.c.bonus(strings.TrimSpace(t.Arg(0)))
			put(mark{dice: plainD20(n), ok: ok, hit: true})
		case "hitYourSpellAttack":
			m := mark{hit: true}
			if r.c.Attack != nil {
				m.dice, m.ok = plainD20(*r.c.Attack), true
			}
			put(m)
		case "damage", "dice":
			text := t.Arg(0)
			pb := r.c.PB == 0 && strings.HasSuffix(text, " + PB")
			if pb {
				text = strings.TrimSuffix(text, " + PB")
			}
			d, ok := r.c.dice(text)
			put(mark{pb: pb, damage: t.Name == "damage", dice: d, ok: ok && (d.Rolls() || t.Name == "damage")})
		default:
			markup.WritePlain(&plain, []markup.Segment{seg})
		}
	}
	close()

	attack := false
	for i := 0; i < len(marks); i++ {
		m := marks[i]
		if m.hit {
			attack = true
			if m.ok {
				// "+2 to hit (+4 to hit with shillelagh)"
				note := limit(strings.TrimPrefix(m.after, " to hit"))
				if !strings.HasPrefix(note, "with ") || strings.HasPrefix(note, "with spell") {
					note = ""
				}
				note, _, _ = strings.Cut(note, ")")
				r.add(Roll{Name: name + " to hit", Dice: m.dice, Note: note, Does: RollHit})
			}
			continue
		}
		x := Roll{Dice: m.dice}
		yours := yoursRe.FindStringSubmatch(m.after)
		if yours != nil {
			m.after = strings.TrimPrefix(m.after[len(yours[0]):], " (")
			if yours[1] == "spellcasting ability" {
				if r.c.Spell != nil {
					x.Dice, yours = x.Dice.Plus(*r.c.Spell).Simple(), nil
				}
			} else if at := slices.IndexFunc(abilityNames[:], func(a string) bool { return strings.EqualFold(a, yours[1]) }); at >= 0 && r.c.Mods != nil {
				x.Dice, yours = x.Dice.Plus(r.c.Mods[at]).Simple(), nil
			}
			marks[i].after = m.after
		}
		if y := moreRe.FindStringSubmatch(m.after); y != nil { // which isn't worked out
			x.Note = "plus " + y[1]
		}
		word := oneType.FindStringSubmatch(m.after)
		if word == nil && m.damage {
			word = ofType.FindStringSubmatch(m.before)
		}
		whole := m.ok
		if word == nil && !attack && !(r.spell && m.damage) && !(i+1 < len(marks) && joins(m.after)) {
			x.Name = name
			if u := unitRe.FindStringSubmatch(m.after); u != nil {
				x.Type = u[1]
			}
			if r.spell && healRe.MatchString(m.before) {
				x.Type = "healing"
			}
			if yours != nil {
				x.Note = "plus your " + yours[1] + " modifier"
			}
			if m.ok && m.dice.Rolls() {
				r.add(x)
			}
			continue
		}
		x.Name = name + " damage"
		if word != nil {
			if x.Type = strings.ToLower(word[1]); x.Type == "extra" || x.Type == "additional" {
				x.Type = ""
			}
		}
		for i+1 < len(marks) && !marks[i+1].hit && joins(marks[i].after) {
			if strings.HasPrefix(limit(oneType.ReplaceAllString(marks[i+1].after, "")), "at the ") {
				break // later, so it's another roll
			}
			i++
			p := Part{Dice: marks[i].dice}
			if w := oneType.FindStringSubmatch(marks[i].after); w != nil {
				p.Type = strings.ToLower(w[1])
			}
			whole = whole && marks[i].ok
			x.More = append(x.More, p)
		}
		if !whole { // part of it can't be read: better none than too little
			continue
		}
		if x.Note == "" {
			x.Note = limit(oneType.ReplaceAllString(marks[i].after, ""))
		}
		if yours != nil { // only its summoner knows
			x.Note = strings.TrimSpace("plus your " + yours[1] + " modifier " + x.Note)
		}
		sentence, _, _ := strings.Cut(m.after, ". ")
		if m.pb {
			x.Note = strings.TrimSpace("plus your proficiency bonus " + x.Note)
		}
		if attack || r.attack && !saveRe.MatchString(m.before+sentence) {
			x.Does = RollDamage
		}
		r.add(x)
	}
}

// joins reports whether the words between two amounts add them up.
func joins(words string) bool {
	return joinRe.MatchString(words) && !strings.Contains(words, ". ") && !orRe.MatchString(oneType.ReplaceAllString(words, ""))
}

// limit is when a roll counts, from the words after it: "if the target is
// prone".
func limit(words string) string {
	words = tailRe.ReplaceAllString(words, "")
	if i := strings.IndexAny(words, ".;"); i >= 0 {
		words = words[:i]
	}
	words, _, _ = strings.Cut(words, ", and ")
	if strings.Contains(words, "on a failed sav") {
		return "" // as damage from a save always is
	}
	if m := limitRe.FindStringSubmatch(words); m != nil && !targetRe.MatchString(m[1]) {
		return strings.TrimRight(m[1], " ,)")
	}
	return ""
}

// Recharged says what a recharge roll came to.
func (x Roll) Recharged(total int) string {
	if total >= x.Need {
		return "it's back"
	}
	return fmt.Sprintf("not yet: it needs %d", x.Need)
}
