package render

import (
	"flag"
	"os"
	"strings"
	"testing"

	"tntui/internal/body"
)

var preview = flag.String("preview", "", "write the default theme's rendering of the golden fixtures to this file (view with cat or less -R)")

// TestPreview writes a colour preview for reviewing the theme on a real
// terminal: go test ./internal/render -run Preview -preview /tmp/p.ansi
func TestPreview(t *testing.T) {
	if *preview == "" {
		t.Skip("no -preview file")
	}
	r := &Renderer{Theme: DefaultTheme(), Depth: 2}
	var b strings.Builder
	heading := func(s string) {
		b.WriteString("\n" + r.Theme.render(Heading, "═══ "+s+" ═══") + "\n\n")
	}
	heading("Colour legend")
	b.WriteString(strings.Join(r.Theme.Legend(72), "\n") + "\n")
	for _, name := range []string{"goblin-mm", "lich-mm", "adult-red-dragon-xmm"} {
		m, opt := loadMonster(t, name)
		heading(name)
		b.WriteString(r.StatBlock(m, opt, 100).String() + "\n")
	}
	for _, name := range []string{"fireball-phb", "fireball-xphb", "hollow-chime-homebrew"} {
		sp, ed := loadSpell(t, name)
		heading(name)
		b.WriteString(r.SpellCard(sp, ed, 80).String() + "\n")
	}
	for _, f := range ruleFixtures {
		if f.name != "grapple-phb" && f.name != "hide-xphb" {
			continue
		}
		var ru body.Rule
		loadFixture(t, "rules", f.name, &ru)
		heading(f.name)
		b.WriteString(r.RuleCard(&ru, f.kind, 80).String() + "\n")
	}
	if err := os.WriteFile(*preview, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
