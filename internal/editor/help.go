package editor

import (
	"strings"

	"tntui/internal/markup"
	"tntui/internal/render"
	"tntui/internal/script"
)

// scriptHelp is the help over a script: what docs/scripts.md has more of.
func scriptHelp(h int) string {
	lines := []string{
		boxTitle.Render("What c is"),
		"The character who has this entry. The app hands it to your functions.",
		"A dot looks something up: c.level   A colon does it: c:bonus(\"ac\", 1)",
		"Likewise a is the attack, s the spell, and e what just happened.",
		"",
		boxTitle.Render("Functions a script can define"),
		"character.choices(c)   what the player picks: c:choose{what=…, from={…}}",
		"character.scores(c)    c:raise(\"str\", 2)   c:set_score(\"str\", 19)",
		"character.sheet(c)     c:bonus(\"ac\", 1)   c:grant{skills={…}}   c:armor_class(n)",
		"                       c:use{name=…, max=…, reset=\"long rest\"}   c:dice(name, roll)",
		"                       c:attack{…}   c:spend{…}   c:regain{…}   c:advantage(on, only)",
		"                       c:note(text)   c:switch(name)   c:part(name):…",
		"character.attack(c, a) for each attack: a.name   a:is(\"melee\")   a:add{hit=1}",
		"character.spell(c, s)  for each spell cast: s.name   s:on_list(\"Cleric\")   s:add{damage=1}",
		"character.actions(c)   c:action{name=…, from=…, run=function() … end}",
		"character.on.EVENT(c, e)   " + strings.Join(script.Events[:6], ", ") + ",",
		"                       " + strings.Join(script.Events[6:], ", "),
		"",
		boxTitle.Render("What c knows"),
		"c.level, c.character_level, c.pb, c.rules, c.str … c.cha, c.scores.str,",
		"c.armor, c.shield, c.weapons   c:has(feature)   c:chose(option)",
		"c:column(name)   c:by_level{[1] = 2, [5] = 3}",
		"",
		boxTitle.Render("In actions and events"),
		"c.hp, c.max_hp, c.temp_hp, c.state.NAME   c:left(use)   c:is_on(switch)",
		"c:roll(\"1d8 + 2\")   c:save(\"con\", dc)   c:confirm(text)   c:pick(text, {…})   c:ask_number(text)",
		"c:spend(use, n)   c:regain(use, n)   c:heal(n)   c:hurt(n)   c:set_hp(n)",
		"c:turn_on(switch)   c:add_condition(name)   c:remember(name, value)   c:tell(text)",
		"",
		boxTitle.Render("While editing"),
		"ctrl+o adds a ready-made piece   ctrl+t shows what it does to one of your characters",
		"⚠ is a line that can't load, ? one that goes wrong when it's tried",
		"", dim.Render("docs/scripts.md has them all · any key closes"),
	}
	if len(lines) > h {
		lines = append(lines[:max(h-1, 1)], dim.Render("…"))
	}
	return strings.Join(lines, "\n")
}

// markupHelp is the help over a text field (T70): the text form's syntax
// and the tags the app knows, from the same lists as the spec (T61).
func markupHelp(w, h int) string {
	w = max(w, 30)
	lines := []string{
		boxTitle.Render("Card text"),
		"A paragraph is a line of text; a blank line separates them.",
		"**Name.** starts a named entry; indent its other paragraphs 2 spaces.",
		"- an item in a list    - **Name.** a named item",
		"::: table Caption, then indented | cells |; other ::: blocks nest by indent.",
		"",
		boxTitle.Render("Tags"),
		"{@tag text|source|shown as}: {@spell fireball}, {@creature goblin|MM},",
		"{@condition poisoned}, {@damage 2d6}, {@dice 1d20+3}, {@dc 15}, {@b bold}.",
		"",
	}
	list := func(title string, c markup.Class) {
		text := title + ": " + strings.Join(markup.TagNames(c), ", ")
		for _, l := range render.Wrap([]render.Seg{{Text: text}}, w) {
			lines = append(lines, l.Plain())
		}
	}
	list("Style", markup.ClassStyle)
	list("Mechanics", markup.ClassMechanic)
	list("Links", markup.ClassLink)
	lines = append(lines, "", dim.Render("any key closes"))
	if len(lines) > h {
		lines = append(lines[:max(h-1, 1)], dim.Render("…"))
	}
	return strings.Join(lines, "\n")
}
