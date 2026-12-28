package contexts

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/dice"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Rolling is on offer everywhere a number is asked for, and never needed:
// what's typed is what was rolled at the table.

// rollDie is where the numbers come from; tests put their own here.
var rollDie dice.Roller = rand.IntN

// keptRolls is how many of the last rolls are kept to look back at.
const keptRolls = 50

// rollLog is what was rolled, the newest last.
type rollLog struct {
	lines []string
	last  *namedRoll
}

type namedRoll struct {
	name string
	dice dice.Dice
}

// roll rolls, and keeps the line about it: "Stealth: 22 = 17 (4) + 5".
func (l *rollLog) roll(name string, d dice.Dice) (dice.Result, string) {
	r := d.Roll(rollDie)
	line := name + ": " + r.String()
	switch r.Natural {
	case 20:
		line += " · natural 20"
	case 1:
		line += " · natural 1"
	}
	l.keep(name, d, line)
	return r, line
}

func (l *rollLog) add(line string) {
	l.lines = append(l.lines, line)
	l.lines = l.lines[max(len(l.lines)-keptRolls, 0):]
}

func (l *rollLog) keep(name string, d dice.Dice, line string) {
	l.add(line)
	l.last = &namedRoll{name, d}
}

// rollParts rolls damage of several types: "Bite damage: 17 = 13 piercing
// [3 4 + 6] + 4 fire".
func (l *rollLog) rollParts(name string, parts []character.Part) string {
	var all dice.Dice
	var each []string
	total := 0
	for _, p := range parts {
		r := p.Dice.Roll(rollDie)
		total += r.Total
		all.Terms = append(all.Terms, p.Dice.Terms...)
		s := strings.TrimSpace(strconv.Itoa(r.Total) + " " + p.Type)
		if shown := strings.NewReplacer("[", "", "]", "").Replace(r.Shown); shown != strconv.Itoa(r.Total) {
			s += " [" + shown + "]"
		}
		each = append(each, s)
	}
	line := fmt.Sprintf("%s: %d = %s", name, total, strings.Join(each, " + "))
	l.keep(name, all, line)
	return line
}

// rollKey is what opens the box on a stat block.
var rollKey = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "roll for the creature: attacks, damage, saves, checks (:roll 2d6+3 anywhere)"))

// rollCommand is ":roll 2d6+3", from anywhere. Alone it rolls the last
// again.
func rollCommand(env *Env) tui.Command {
	return tui.Command{Run: func(args, _ string) tea.Cmd {
		if args == "" {
			if env.rolls.last == nil {
				return tui.Status("roll what? :roll 2d6+3, 1d20+5 adv, 4d6kh3")
			}
			_, line := env.rolls.roll(env.rolls.last.name, env.rolls.last.dice)
			return tui.Status(line)
		}
		d, err := dice.Parse(args)
		if err != nil {
			return tui.Status(err.Error())
		}
		_, line := env.rolls.roll(d.String(), d)
		return tui.Status(line)
	}}
}

// rolled is the answer to a prompt that takes a roll: what was typed, or if
// that's nothing or dice, what they come to.
func (c *Characters) rolled(p *linePrompt, text string) string {
	if !p.number {
		return text
	}
	if text == "" {
		text = p.dice
	}
	d, err := dice.Parse(text)
	if err != nil || !d.Rolls() {
		return text
	}
	r, line := c.env.rolls.roll(d.String(), d)
	c.tell(line)
	return strconv.Itoa(max(r.Total, 0))
}

// rollHelp is a prompt's help for a roll.
func rollHelp(dice, more string) string {
	help := "enter rolls " + dice + " · or type the total"
	if more != "" {
		help += " · " + more
	}
	return help
}

// roller is the box that rolls what a character or creature can. Typing
// narrows the list.
type roller struct {
	title string
	log   *rollLog
	list  func() []character.Roll
	// done, if set, follows up on a roll that does something, and adds
	// what came of it to the line.
	done func(x character.Roll, res dice.Result) (more string, cmd tea.Cmd)
	// tell shows the line after the box is closed.
	tell   func(line string) tea.Cmd
	filter string
	rolls  []character.Roll
	shown  []int // of rolls
	cursor int
	// edge is the advantage or disadvantage the player adds to the next
	// d20, and crit makes the next damage a critical hit's.
	edge int
	crit bool
	// levels are those a spell can be cast at, if it rolls more at some,
	// and level is the one chosen.
	levels []int
	level  int
	// spent is set once what's added to one roll of the casting was rolled.
	spent bool
	from  int // of the log: what was rolled since it opened
}

// open readies it.
func (r *roller) open() *roller {
	r.from = len(r.log.lines)
	r.load()
	return r
}

// newRoller rolls for the character.
func newRoller(c *Characters) *roller {
	r := &roller{title: "Roll", log: &c.env.rolls, list: func() []character.Roll { return c.sheet.Rolls() }, tell: c.tell}
	r.done = func(x character.Roll, res dice.Result) (more string, cmd tea.Cmd) {
		switch x.Does {
		case character.RollDeath:
			more = c.sheet.DeathSave(res.Total, res.Natural)
			cmd = c.save()
		case character.RollInitiative:
			c.sheet.Happened(character.OnInitiative)
			cmd = c.save()
		}
		return more, cmd
	}
	return r.open()
}

// creatureOf is what a creature's stat block needs from elsewhere to roll.
func (env *Env) creatureOf(id catalog.EntityID, m *body.Monster) character.Creature {
	var c character.Creature
	if n, ok := render.InitiativeBonus(m); ok {
		c.Initiative = &n
	}
	if lg := env.lairOf(id); lg != nil {
		c.Lair = lg.LairActions
	}
	return c
}

// monsterRoller rolls for the monster with a stat block; nil, and what to
// say, if there's none.
func (env *Env) monsterRoller(id catalog.EntityID) (*roller, tea.Cmd) {
	var m body.Monster
	if id == noEntity || env.Catalog.Entity(id).Row.Kind != model.KindMonster || env.Catalog.Body(id, &m) != nil {
		return nil, tui.Status("no stat block to roll for here")
	}
	rolls := character.MonsterRolls(&m, env.creatureOf(id, &m))
	return (&roller{title: "Roll for " + m.Name, log: &env.rolls, tell: tui.Status,
		list: func() []character.Roll { return rolls }}).open(), nil
}

// spellRoller rolls for a spell: rolls lists what it rolls at a level, a
// slot's or for a cantrip its caster's.
func spellRoller(log *rollLog, name string, level int, levels []int, tell func(string) tea.Cmd, rolls func(level int) []character.Roll) *roller {
	r := &roller{title: "Roll for " + name, log: log, tell: tell, level: level, levels: levels}
	r.list = func() []character.Roll { return rolls(r.level) }
	return r.open()
}

// turn goes to the spell's next level up or down.
func (r *roller) turn(d int) {
	at := slices.Index(r.levels, r.level) + d
	if len(r.levels) == 0 || at < 0 || at >= len(r.levels) {
		return
	}
	r.level = r.levels[at]
	r.reload()
}

// reload lists the rolls again, staying where it is.
func (r *roller) reload() {
	cursor, crit, edge := r.cursor, r.crit, r.edge
	r.load()
	r.moveTo(min(cursor, len(r.shown)-1))
	r.crit, r.edge = crit, edge
}

// rollBox is a roller a screen can open over itself.
type rollBox struct{ roller *roller }

// press handles a key while it's open.
func (b *rollBox) press(k tea.KeyPressMsg) tea.Cmd {
	cmd, closed := b.roller.key(k)
	if closed {
		b.roller = nil
	}
	return cmd
}

func (b *rollBox) openFor(env *Env, id catalog.EntityID) (cmd tea.Cmd) {
	b.roller, cmd = env.monsterRoller(id)
	return cmd
}

func (r *roller) load() {
	r.rolls = r.list()
	r.narrow()
}

// narrow lists the rolls with every word typed in them, those with words
// that begin so first.
func (r *roller) narrow() {
	words := strings.Fields(strings.ToLower(r.filter))
	var starts, others []int
	for i, x := range r.rolls {
		name := " " + strings.ToLower(x.Name)
		has, start := true, true
		for _, w := range words {
			has = has && strings.Contains(name, w)
			start = start && strings.Contains(name, " "+w)
		}
		if has && start {
			starts = append(starts, i)
		} else if has {
			others = append(others, i)
		}
	}
	r.shown = append(starts, others...)
	r.cursor = max(min(r.cursor, len(r.shown)-1), 0)
}

func (r *roller) moveTo(i int) {
	r.cursor = max(min(i, len(r.shown)-1), 0)
	r.edge, r.crit = 0, false
}

// next is what the roll the cursor is on will roll.
func (r *roller) next(x character.Roll) []character.Part {
	parts := append([]character.Part{{Dice: x.Dice, Type: x.Type}}, x.More...)
	switch {
	case x.Does == character.RollDamage && r.crit:
		for i := range parts {
			parts[i].Dice = parts[i].Dice.Double()
		}
	case x.Dice.Check():
		parts[0].Dice.Edge = max(min(x.Dice.Edge+r.edge, 1), -1)
	}
	return parts
}

func partsText(parts []character.Part) string {
	var out []string
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p.Dice.String()+" "+p.Type))
	}
	return strings.Join(out, " + ")
}

// key handles a key; closed is when the box goes away.
func (r *roller) key(k tea.KeyPressMsg) (cmd tea.Cmd, closed bool) {
	switch s := k.String(); s {
	case "esc":
		return nil, true
	case "down", "ctrl+n":
		r.moveTo(r.cursor + 1)
	case "up", "ctrl+p":
		r.moveTo(r.cursor - 1)
	case "left":
		r.turn(-1)
	case "right":
		r.turn(1)
	case "tab":
		if len(r.shown) == 0 {
			break
		}
		switch x := r.rolls[r.shown[r.cursor]]; {
		case x.Does == character.RollDamage:
			r.crit = !r.crit
		case x.Dice.Check():
			r.edge = map[int]int{0: 1, 1: -1, -1: 0}[r.edge]
		}
	case "enter":
		if len(r.shown) > 0 {
			return r.roll(r.shown[r.cursor]), false
		}
	case "backspace", "ctrl+u":
		_, n := utf8.DecodeLastRuneInString(r.filter)
		if r.filter = r.filter[:len(r.filter)-n]; s == "ctrl+u" {
			r.filter = ""
		}
		r.narrow()
		r.moveTo(0)
	default:
		if k.Text != "" {
			r.filter += k.Text
			r.narrow()
			r.moveTo(0)
		}
	}
	return nil, false
}

func (r *roller) roll(i int) tea.Cmd {
	x := r.rolls[i]
	name := x.Name
	if x.Fails != "" {
		line := name + ": fails (" + x.Fails + ")"
		r.log.add(line)
		return r.tell(line)
	}
	if x.Does == character.RollDamage && r.crit {
		name += ", critical"
	}
	var res dice.Result
	var line string
	if parts := r.next(x); len(parts) > 1 {
		line = r.log.rollParts(name, parts)
	} else {
		res, line = r.log.roll(name, parts[0].Dice)
	}
	r.edge, r.crit = 0, false
	var cmd tea.Cmd
	switch x.Does {
	case character.RollHit:
		// On to its damage, if that's in the list.
		next := i + 1
		for next < len(r.rolls) && r.rolls[next].Does == character.RollHit && r.rolls[next].Name == x.Name {
			next++ // the same attack, with another bonus
		}
		if at := slices.Index(r.shown, next); at >= 0 && r.rolls[next].Does == character.RollDamage {
			r.moveTo(at)
			r.crit = res.Natural == 20
		}
	case character.RollDamage:
		// And back, for the next attack.
		for at := i - 1; at >= 0; at-- {
			if r.rolls[at].Does == character.RollHit {
				if at = slices.Index(r.shown, at); at >= 0 {
					r.moveTo(at)
				}
				break
			}
		}
	}
	if x.Once {
		r.spent = true
		r.reload()
	}
	more := ""
	if x.Does == character.RollRecharge {
		more = x.Recharged(res.Total)
	} else if r.done != nil {
		if more, cmd = r.done(x, res); x.Does == character.RollDeath {
			r.load()
		}
	}
	if more != "" {
		line += " · " + more
		r.log.lines[len(r.log.lines)-1] = line
	}
	return tea.Batch(cmd, r.tell(line))
}

func (r *roller) view(w, h int) string {
	maxW := max(min(w-4, 76), 10)
	cut := func(s string) string { return ansi.Truncate(s, maxW, "…") }
	log := r.log.lines
	recent := log[max(len(log)-min(max(h/6, 1), 5), 0):]

	title := r.title
	if r.level > 0 {
		title += " · level " + strconv.Itoa(r.level)
	}
	lines := []string{pickTitle.Render(cut(title)), "› " + ansi.TruncateLeft(r.filter, max(ansi.StringWidth(r.filter)-maxW+3, 0), "") + "▏"}
	// Headings show only while the list is whole and in order.
	var list []string
	at, kind := 0, ""
	for i, j := range r.shown {
		x := r.rolls[j]
		if r.filter == "" && x.Kind != kind {
			kind = x.Kind
			list = append(list, pickDim.Render(kind))
		}
		on := i == r.cursor
		what := partsText(append([]character.Part{{Dice: x.Dice, Type: x.Type}}, x.More...))
		if on {
			at = len(list)
			what = partsText(r.next(x))
			if r.crit {
				what += " critical"
			}
		}
		if x.Fails != "" {
			what = "fails: " + x.Fails
		}
		l := cut(fmt.Sprintf("  %-30s %s", x.Name, what))
		if on {
			l = pickSel.Render(l)
		}
		list = append(list, l)
	}
	if len(r.shown) == 0 {
		list = []string{pickDim.Render("nothing by that name")}
	}
	notes := []string{""} // on two lines at most
	if len(r.shown) > 0 {
		notes = strings.Split(ansi.Wordwrap(r.rolls[r.shown[r.cursor]].Note, maxW, ""), "\n")
		if len(notes) > 2 {
			notes = []string{notes[0], notes[1] + "…"}
		}
	}
	room := max(h-8-len(notes)-len(recent), 1)
	from := max(min(at-room/2, len(list)-room), 0)
	list = list[from:min(from+room, len(list))]
	for len(list) < min(room, len(r.rolls)) { // the box keeps its size
		list = append(list, "")
	}
	lines = append(lines, list...)
	for _, n := range notes {
		lines = append(lines, pickDim.Render(cut(n)))
	}
	for i, l := range recent {
		if len(log)-len(recent)+i < r.from {
			l = pickDim.Render(cut(l))
		} else {
			l = cut(l)
		}
		lines = append(lines, l)
	}
	if len(recent) > 0 {
		lines = append(lines, "")
	}
	tab := ""
	if len(r.shown) > 0 {
		switch x := r.rolls[r.shown[r.cursor]]; {
		case x.Does == character.RollDamage:
			tab = "tab critical hit · "
		case x.Dice.Check() && x.Fails == "":
			tab = "tab advantage · "
		}
	}
	move := "type to find · ↑/↓ move · "
	if len(r.levels) > 1 {
		move = "↑/↓ move · ←/→ level · "
	}
	lines = append(lines, pickDim.Render(cut(move+tab+"enter rolls · esc done")))
	return pickBox.Width(min(maxW+4, w)).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}
