package tui

import (
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// commandBar is the ":" prompt. It edits at the end of the line only, which
// is all short commands need.
type commandBar struct {
	open   bool
	text   string
	cycle  []string // candidates being cycled by repeated Tab
	cyclei int
}

var barKeys = struct{ Complete, Run, Cancel, DelWord, DelLine key.Binding }{
	Complete: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "complete")),
	Run:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "run")),
	Cancel:   key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
	DelWord:  key.NewBinding(key.WithKeys("ctrl+w")),
	DelLine:  key.NewBinding(key.WithKeys("ctrl+u")),
}

// barResult tells the app what the bar did with a key.
type barResult int

const (
	barEditing barResult = iota
	barCancel
	barRun
)

func (b *commandBar) start() { *b = commandBar{open: true} }

// update handles a key while the bar is open.
func (b *commandBar) update(msg tea.KeyPressMsg, reg *Registry) barResult {
	switch {
	case key.Matches(msg, barKeys.Cancel):
		b.open = false
		return barCancel
	case key.Matches(msg, barKeys.Run):
		b.open = false
		return barRun
	case key.Matches(msg, barKeys.Complete):
		b.complete(reg)
		return barEditing
	case key.Matches(msg, barKeys.DelWord):
		t := strings.TrimRight(b.text, " ")
		b.text = t[:strings.LastIndex(t, " ")+1]
	case key.Matches(msg, barKeys.DelLine):
		b.text = ""
	case msg.Code == tea.KeyBackspace:
		if b.text == "" {
			b.open = false // backspace on an empty bar closes it, as in vim
			return barCancel
		}
		_, n := utf8.DecodeLastRuneInString(b.text)
		b.text = b.text[:len(b.text)-n]
	case msg.Text != "":
		b.text += msg.Text
	default:
		return barEditing
	}
	b.cycle = nil
	return barEditing
}

// complete extends the text to the candidates' common prefix; once it is
// there, repeated Tab cycles through the candidates.
func (b *commandBar) complete(reg *Registry) {
	if b.cycle != nil {
		b.cyclei = (b.cyclei + 1) % len(b.cycle)
		b.text = b.cycle[b.cyclei]
		return
	}
	cands := reg.Complete(b.text)
	switch {
	case len(cands) == 0:
		return
	case len(cands) == 1:
		b.text = cands[0]
		return
	}
	if p := commonPrefix(cands); len(p) > len(b.text) {
		b.text = p
		return
	}
	b.cycle, b.cyclei = cands, 0
	b.text = cands[0]
}

var (
	barPrompt = lipgloss.NewStyle().Foreground(lipgloss.BrightCyan).Bold(true)
	barGhost  = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	barCursor = lipgloss.NewStyle().Reverse(true)
)

// view renders the bar as one w-wide line: the prompt, the text, a ghost of
// the first completion, and the other candidates on the right.
func (b *commandBar) view(reg *Registry, w int) string {
	cands := reg.Complete(b.text)
	if b.cycle != nil {
		cands = b.cycle
	}
	ghost := ""
	if len(cands) > 0 && strings.HasPrefix(cands[0], strings.ToLower(b.text)) && b.cycle == nil {
		ghost = cands[0][len(b.text):]
	}
	cursor := " "
	if ghost != "" {
		cursor, ghost = ghost[:1], ghost[1:]
	}
	left := barPrompt.Render(":") + b.text + barCursor.Render(cursor) + barGhost.Render(ghost)
	right := ""
	if len(cands) > 1 && b.text != "" {
		shown := make([]string, len(cands))
		for i, c := range cands { // arguments are shown without the command
			shown[i] = c[strings.LastIndex(c, " ")+1:]
		}
		right = barGhost.Render(strings.Join(shown, " ") + " ")
	}
	if ansi.StringWidth(left)+ansi.StringWidth(right)+2 > w {
		right = ""
	}
	return spread(left, right, w, lipgloss.NewStyle())
}
