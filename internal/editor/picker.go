package editor

import (
	"cmp"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/schema"
)

// picker is a list to choose from (T69). Typing narrows it (T79), so long
// lists such as every spell are usable: the letters all go to the search,
// and the cursor moves with the arrows, Ctrl-n/p or Ctrl-j/k. A short list
// that can't take new values (T80) has no search: it shows whole, so j/k
// move, Space toggles and a letter jumps to the next option starting with
// it.
type picker struct {
	title    string
	options  []schema.Option
	multi    bool         // Tab toggles; Enter finishes
	open     bool         // values not in the list can be added
	short    bool         // no search: letters move the cursor
	on       map[int]bool // multi: toggled on, by option index
	filter   string
	shown    []int // the options matching the filter, best first
	cur, top int   // the cursor and the first line drawn, in shown (+1 for "add")
	onChoose func(values []string) tea.Cmd
	adds     string // before the typed text, when it can be added: "New encounter: "
	none     string // shown when nothing matches
}

// shortPicker is the most options a picker without search has: a list
// that fits on screen.
const shortPicker = 15

func newPicker(title string, options []schema.Option, multi, open bool) *picker {
	p := &picker{title: title, options: options, multi: multi, open: open, on: map[int]bool{},
		short: !open && len(options) <= shortPicker}
	p.refilter()
	return p
}

// text is what an option shows and is searched by.
func (p *picker) text(i int) string {
	if o := p.options[i]; o.Label != "" {
		return o.Label
	}
	return p.options[i].Value
}

// refilter lists the options matching the filter: those starting with it,
// then those with a word starting with it, then the rest containing it.
func (p *picker) refilter() {
	p.cur, p.top = 0, 0
	f := strings.ToLower(p.filter)
	p.shown = p.shown[:0]
	if f == "" {
		for i := range p.options {
			p.shown = append(p.shown, i)
		}
		return
	}
	var word, inside []int
	for i, o := range p.options {
		t := strings.ToLower(p.text(i))
		v := strings.ToLower(o.Value)
		switch {
		case strings.HasPrefix(t, f) || strings.HasPrefix(v, f):
			p.shown = append(p.shown, i)
		case strings.Contains(t, " "+f) || strings.Contains(t, "("+f):
			word = append(word, i)
		case strings.Contains(t, f) || strings.Contains(v, f):
			inside = append(inside, i)
		}
	}
	p.shown = append(append(p.shown, word...), inside...)
}

// adding reports whether the last line adds the typed text as a value.
func (p *picker) adding() bool {
	f := strings.TrimSpace(p.filter)
	if !p.open || f == "" {
		return false
	}
	for _, o := range p.options {
		if strings.EqualFold(o.Value, f) || strings.EqualFold(o.Label, f) {
			return false
		}
	}
	return true
}

func (p *picker) lines() int {
	if p.adding() {
		return len(p.shown) + 1
	}
	return len(p.shown)
}

func (p *picker) move(d int) { p.cur = max(min(p.cur+d, p.lines()-1), 0) }

// chosen is what's toggled on in a multi picker, in the options' order.
func (p *picker) chosen() []string {
	var values []string
	for i, o := range p.options {
		if p.on[i] {
			values = append(values, o.Value)
		}
	}
	return values
}

// pickKey handles a key in the form's picker. Esc leaves it: a multi
// picker keeps its toggles, as a field keeps its typing.
func (ed *Editor) pickKey(k tea.KeyPressMsg) tea.Cmd {
	s := ed.s
	p := s.pick
	values, state := p.key(k)
	switch state {
	case picking:
		return nil
	case pickLeft:
		s.pick = nil
		if len(s.rows) == 0 { // the pack picker of :new
			return ed.close()
		}
		if !p.multi {
			return nil
		}
		values = p.chosen()
	}
	s.pick = nil
	return p.onChoose(values)
}

type pickState int

const (
	picking pickState = iota
	pickLeft
	picked
)

// key handles a key; values are what was chosen, once picked.
func (p *picker) key(k tea.KeyPressMsg) (values []string, state pickState) {
	if p.short && k.Text != "" && p.shortKey(k.Text) {
		return nil, picking
	}
	switch k.String() {
	case "esc":
		return nil, pickLeft
	case "up", "ctrl+p", "ctrl+k", "shift+tab":
		p.move(-1)
	case "down", "ctrl+n", "ctrl+j":
		p.move(1)
	case "pgup":
		p.move(-10)
	case "pgdown":
		p.move(10)
	case "tab":
		if p.multi && p.cur < len(p.shown) {
			i := p.shown[p.cur]
			p.on[i] = !p.on[i]
		}
		p.move(1)
	case "backspace":
		if p.filter != "" {
			_, n := utf8.DecodeLastRuneInString(p.filter)
			p.filter = p.filter[:len(p.filter)-n]
			p.refilter()
		}
	case "ctrl+u":
		p.filter = ""
		p.refilter()
	case "ctrl+w":
		t := strings.TrimRight(p.filter, " ")
		p.filter = t[:strings.LastIndex(t, " ")+1]
		p.refilter()
	case "enter":
		if p.cur == len(p.shown) && p.adding() {
			v := strings.TrimSpace(p.filter)
			if !p.multi {
				return []string{v}, picked
			}
			p.options = append(p.options, schema.Option{Value: v})
			p.on[len(p.options)-1] = true
			p.filter = ""
			p.refilter()
			return nil, picking
		}
		if p.cur >= len(p.shown) {
			return nil, picking
		}
		i := p.shown[p.cur]
		if !p.multi {
			return []string{p.options[i].Value}, picked
		}
		if p.filter != "" { // a search ends by taking what it found
			p.on[i] = true
		}
		return p.chosen(), picked
	default:
		if k.Text != "" {
			p.filter += k.Text
			p.refilter()
		}
	}
	return nil, picking
}

// shortKey handles a letter in a short picker, reporting whether it did.
func (p *picker) shortKey(text string) bool {
	switch text {
	case "j":
		p.move(1)
	case "k":
		p.move(-1)
	case "g":
		p.cur = 0
	case "G":
		p.move(len(p.shown))
	case " ":
		if p.multi && p.cur < len(p.shown) {
			i := p.shown[p.cur]
			p.on[i] = !p.on[i]
		}
	default:
		t := strings.ToLower(text)
		for d := 1; d <= len(p.shown); d++ {
			j := (p.cur + d) % len(p.shown)
			if strings.HasPrefix(strings.ToLower(p.text(p.shown[j])), t) {
				p.cur = j
				break
			}
		}
	}
	return true
}

// view draws the picker w wide and at most h high: the search, a window of
// the options around the cursor, and the keys.
func (p *picker) view(w, h int) string {
	count := strconv.Itoa(len(p.shown)) + " of " + strconv.Itoa(len(p.options))
	if p.multi {
		count = strconv.Itoa(len(p.chosen())) + " chosen · " + count
	}
	search := "› " + p.filter + "▏"
	lines := []string{boxTitle.Render(p.title),
		search + strings.Repeat(" ", max(w-ansi.StringWidth(search)-len(count), 1)) + dim.Render(count), ""}
	help := "type to search · ↑/↓ move · enter choose · esc leave"
	if p.multi {
		help = "type to search · ↑/↓ move · tab toggle · enter done · esc keep"
	}
	if p.short {
		lines = append(lines[:1], "")
		help = "j/k move · a letter jumps · enter choose · esc leave"
		if p.multi {
			help = "j/k move · space toggle · enter done · esc keep"
		}
	}
	room := max(h-len(lines)-2, 1)
	n := p.lines()
	if p.cur < p.top {
		p.top = p.cur
	}
	if p.cur >= p.top+room {
		p.top = p.cur - room + 1
	}
	p.top = max(min(p.top, n-room), 0)
	for j := p.top; j < min(p.top+room, n); j++ {
		var text string
		if j == len(p.shown) {
			text = "+ " + p.adds + strings.TrimSpace(p.filter)
		} else {
			i := p.shown[j]
			text = p.text(i)
			if p.multi {
				mark := "[ ] "
				if p.on[i] {
					mark = "[x] "
				}
				text = mark + text
			}
		}
		text = ansi.Truncate(text, max(w-2, 4), "…")
		if j == p.cur {
			text = selStyle.Render("▸ " + text)
		} else {
			text = "  " + text
		}
		lines = append(lines, text)
	}
	if n == 0 {
		lines = append(lines, dim.Render("  "+cmp.Or(p.none, "nothing matches")))
	}
	lines = append(lines, "", dim.Render(ansi.Truncate(help, w, "…")))
	return strings.Join(lines, "\n")
}
