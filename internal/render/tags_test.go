package render

import (
	"strings"
	"testing"

	"tntui/internal/model"
)

// Real lines from Goblin|MM, Adult Red Dragon|XMM, Goblin Warrior|XMM and
// Fireball|XPHB.
var tagFixtures = map[string]string{
	"statblock": `[
		{"type": "entries", "name": "Scimitar", "entries": ["{@atk mw} {@hit 4} to hit, reach 5 ft., one target. {@h}5 ({@damage 1d6 + 2}) slashing damage."]},
		{"type": "entries", "name": "Rend", "entries": ["{@atkr m} {@hit 14}, reach 10 ft. {@h}13 ({@damage 1d10 + 8}) Slashing damage plus 5 ({@damage 2d4}) Fire damage."]},
		{"type": "entries", "name": "Fire Breath {@recharge 5}", "entries": ["{@actSave dex} {@dc 21}, each creature in a 60-foot {@variantrule Cone [Area of Effect]|XPHB|Cone}. {@actSaveFail} 59 ({@damage 17d6}) Fire damage. {@actSaveSuccess} Half damage."]},
		{"type": "entries", "name": "Multiattack", "entries": ["The dragon makes three Rend attacks. It can replace one attack with a use of Spellcasting to cast {@spell Scorching Ray|XPHB}."]},
		{"type": "entries", "name": "Shortbow", "entries": ["{@atkr r} {@hit 4}, range 80/320 ft. {@h}5 ({@damage 1d6 + 2}) Piercing damage, plus 2 ({@damage 1d4}) Piercing damage if the attack roll had {@variantrule Advantage|XPHB}."]}
	]`,
	"spell": `[
		"A bright streak flashes from you to a point you choose within range and then blossoms with a low roar into a fiery explosion. Each creature in a 20-foot-radius {@variantrule Sphere [Area of Effect]|XPHB|Sphere} centered on that point makes a Dexterity saving throw, taking {@damage 8d6} Fire damage on a failed save or half as much damage on a successful one.",
		"Flammable objects in the area that aren't being worn or carried start {@hazard burning|XPHB}.",
		{"type": "entries", "name": "Using a Higher-Level Spell Slot", "entries": ["The damage increases by {@scaledamage 8d6|3-9|1d6} for each spell slot level above 3."]},
		"{@b Bold with a {@i nested {@spell light} link}} and {@unknownTag shown text|ignored}."
	]`,
}

func TestTagGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for name, js := range tagFixtures {
		nodes := decode(t, js)
		for _, w := range []int{40, 80} {
			golden(t, "tags_"+name+"_"+fmtInt(w)+".golden", r.Entries(nodes, w).String())
		}
	}
}

// linkText returns the plain text under each link span.
func linkText(d Doc) []string {
	lines := strings.Split(d.Plain(), "\n")
	var out []string
	for _, l := range d.Links {
		runes := []rune(lines[l.Line]) // fixtures are single-width text
		out = append(out, string(runes[l.Start:min(l.End, len(runes))])+"→"+l.Ref.Kind.String()+":"+l.Ref.String())
	}
	return out
}

func TestLinkSpans(t *testing.T) {
	r := NewRenderer()
	nodes := decode(t, `["Cast {@spell Scorching Ray|XPHB} or {@b bold {@creature goblin|mm|a goblin}}, then {@condition prone}."]`)
	d := r.Entries(nodes, 80)
	got := strings.Join(linkText(d), " | ")
	// Spans cover the brackets too.
	want := "[Scorching Ray]→spell:Scorching Ray|XPHB | [a goblin]→monster:goblin|mm | [prone]→condition:prone|PHB"
	if got != want {
		t.Errorf("links:\n got %s\nwant %s", got, want)
	}

	// Wrapping inside a link splits it into one span per line, each over
	// the right cells.
	d = r.Entries(nodes, 24)
	if p := d.Plain(); !strings.HasPrefix(p, "Cast [Scorching Ray] or\nbold [a goblin], then\n[prone].") {
		t.Fatalf("unexpected wrap:\n%s", p)
	}
	got = strings.Join(linkText(d), " | ")
	want = "[Scorching Ray]→spell:Scorching Ray|XPHB | [a goblin]→monster:goblin|mm | [prone]→condition:prone|PHB"
	if got != want {
		t.Errorf("wrapped links:\n got %s\nwant %s", got, want)
	}
	d = r.Entries(nodes, 12)
	var spans []string
	for _, l := range d.Links {
		spans = append(spans, fmtInts([]int{l.Line, l.Start, l.End}))
	}
	// "Scorching Ray" breaks across lines 0 and 1: two spans, same target.
	if len(d.Links) < 2 || d.Links[0].Ref != d.Links[1].Ref || d.Links[0].Line == d.Links[1].Line {
		t.Errorf("a link split by wrapping should give a span per line: %v", spans)
	}
	if strings.Join(linkText(d)[:2], "+") != "[Scorching→spell:Scorching Ray|XPHB+Ray]→spell:Scorching Ray|XPHB" {
		t.Errorf("split link text = %v", linkText(d))
	}

	// Links inside indented, boxed and tabled content are shifted with it.
	nodes = decode(t, `[{"type": "inset", "name": "Box", "entries": [{"type": "list", "items": ["see {@item longsword|phb}"]}]},
		{"type": "table", "colLabels": ["A", "B"], "rows": [["x", "{@spell light}"]]}]`)
	d = r.Entries(nodes, 40)
	got = strings.Join(linkText(d), " | ")
	if got != "[longsword]→item:longsword|phb | [light]→spell:light|PHB" {
		t.Errorf("nested links = %s\n%s\n%+v", got, d.Plain(), d.Links)
	}
	if d.Links[0].Start != 8 { // "│ • see "
		t.Errorf("boxed link starts at %d, want 8", d.Links[0].Start)
	}

	// Non-followable link tags render as text without a span.
	d = r.Entries(decode(t, `["start {@hazard burning|XPHB} now"]`), 40)
	if len(d.Links) != 0 || d.Plain() != "start burning now" {
		t.Errorf("hazard: %q %v", d.Plain(), d.Links)
	}
	_ = model.KindSpell

	// Dice never split across lines.
	d = r.Entries(decode(t, `["{@h}5 ({@damage 1d6 + 2}) slashing"]`), 12)
	if p := d.Plain(); p != "Hit: 5\n(1d6 + 2)\nslashing" {
		t.Errorf("dice wrap:\n%s", p)
	}
}
