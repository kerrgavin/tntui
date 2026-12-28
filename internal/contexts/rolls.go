package contexts

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/character"
	"tntui/internal/dice"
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
	l.lines = append(l.lines, line)
	l.lines = l.lines[max(len(l.lines)-keptRolls, 0):]
	l.last = &namedRoll{name, d}
	return r, line
}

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

// roller is the box that rolls what the character can: r on its screen.
// Typing narrows the list.
type roller struct {
	c      *Characters
	filter string
	rolls  []character.Roll
	shown  []int // of rolls
	cursor int
	// edge is the advantage or disadvantage the player adds to the next
	// d20, and crit makes the next damage a critical hit's.
	edge int
	crit bool
	from int // of the log: what was rolled since it opened
}

func newRoller(c *Characters) *roller {
	r := &roller{c: c, from: len(c.env.rolls.lines)}
	r.load()
	return r
}

func (r *roller) load() {
	r.rolls = r.c.sheet.Rolls()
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

// next is the dice of the roll the cursor is on, as they'll be rolled.
func (r *roller) next(x character.Roll) dice.Dice {
	d := x.Dice
	switch {
	case x.Does == character.RollDamage && r.crit:
		return d.Double()
	case isCheck(x):
		d.Edge = max(min(d.Edge+r.edge, 1), -1)
	}
	return d
}

func isCheck(x character.Roll) bool { return x.Kind != "Features" && x.Does != character.RollDamage }

// key handles a key; closed is when the box goes away.
func (r *roller) key(k tea.KeyPressMsg) (cmd tea.Cmd, closed bool) {
	switch s := k.String(); s {
	case "esc":
		return nil, true
	case "down", "ctrl+n":
		r.moveTo(r.cursor + 1)
	case "up", "ctrl+p":
		r.moveTo(r.cursor - 1)
	case "tab":
		if len(r.shown) == 0 {
			break
		}
		switch x := r.rolls[r.shown[r.cursor]]; {
		case x.Does == character.RollDamage:
			r.crit = !r.crit
		case isCheck(x):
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
	if x.Does == character.RollDamage && r.crit {
		name += ", critical"
	}
	res, line := r.c.env.rolls.roll(name, r.next(x))
	r.edge, r.crit = 0, false
	var cmd tea.Cmd
	switch x.Does {
	case character.RollHit:
		// On to its damage, if that's in the list.
		if at := slices.Index(r.shown, i+1); at >= 0 && r.rolls[i+1].Does == character.RollDamage {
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
	case character.RollDeath:
		line += " · " + r.c.sheet.DeathSave(res.Total, res.Natural)
		r.note(line)
		cmd = r.c.save()
		r.load()
	case character.RollInitiative:
		r.c.sheet.Happened(character.OnInitiative)
		cmd = r.c.save()
	}
	r.c.tell(line)
	return cmd
}

// note puts more in the last line of the log.
func (r *roller) note(line string) {
	l := r.c.env.rolls.lines
	l[len(l)-1] = line
}

func (r *roller) view(w, h int) string {
	maxW := max(min(w-4, 76), 10)
	cut := func(s string) string { return ansi.Truncate(s, maxW, "…") }
	log := r.c.env.rolls.lines
	recent := log[max(len(log)-min(max(h/6, 1), 5), 0):]

	lines := []string{pickTitle.Render(cut("Roll")), "› " + ansi.TruncateLeft(r.filter, max(ansi.StringWidth(r.filter)-maxW+3, 0), "") + "▏"}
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
		what := x.Dice.String()
		if on {
			at = len(list)
			what = r.next(x).String()
			if r.crit {
				what += " critical"
			}
		}
		if x.Type != "" {
			what += " " + x.Type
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
	room := max(h-9-len(recent), 1)
	from := max(min(at-room/2, len(list)-room), 0)
	list = list[from:min(from+room, len(list))]
	for len(list) < min(room, len(r.rolls)) { // the box keeps its size
		list = append(list, "")
	}
	note := ""
	if len(r.shown) > 0 {
		note = r.rolls[r.shown[r.cursor]].Note
	}
	lines = append(append(lines, list...), pickDim.Render(cut(note)))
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
	tab := "tab advantage"
	if len(r.shown) > 0 && r.rolls[r.shown[r.cursor]].Does == character.RollDamage {
		tab = "tab critical hit"
	}
	lines = append(lines, pickDim.Render(cut("type to find · ↑/↓ move · "+tab+" · enter rolls · esc done")))
	return pickBox.Width(min(maxW+4, w)).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}
