# Homebrew

Everything you can look up, you can also make: spells, monsters, items, classes, encounters and the rest, each with a form
shaped like its card. What you make is in lists, search and links at once, next to everything else.

## Quick start

1. `:new pack` makes a pack to keep your homebrew in. One per campaign or per third-party book works well.
2. `:new spell` (or `monster`, `item`, …) opens the form, with the card beside it.
3. `Enter` edits a field, `Ctrl-s` saves.

To start from something that exists, press `Ctrl-e` on its card for your own version of it, or type `:copy` for a new
entry based on it.

Encounters, encounter tables and loot tables are covered in [Encounters and treasure](encounters.md).

## Commands

- `:new pack` creates a homebrew pack: name, ID (also its file name and its entries' source),
  badge, rules edition, kind and date. It is unlocked, so its entries can be edited.
- `:new <kind>` starts an entry in a homebrew pack. The kinds are `spell`, `monster`, `item`,
  `baseitem` (mundane gear), `variant` (a generic magic variant such as "+1 Weapon"), `property`,
  `mastery`, `feat`, `condition`, `disease`, `status`, `rule`, `action`, `sense`, `skill`,
  `background`, `species`, `option` (an invocation, maneuver or other optional feature),
  `template` (a monster template), `encounter`, `table` (an encounter table), `loot` (a loot table), `class`, `subclass` and `lair` (a legendary group: lair
  actions, regional effects, mythic encounter). With several packs it asks which, offering the last one used
  first; `:new spell <pack id>` skips the question. Tab completes `new`, the kind and the pack ID.
- `Ctrl-e` (or `:edit`) on a card from an unlocked pack edits it. On a locked homebrew pack it says
  why (`tntui-pack unlock <id>`). In `:classes` it acts on the subclass chosen, or else the class.
- **Subclasses** are edited with their features. Their form has:
  - the subclass's name and short name, and its class, picked from those loaded;
  - its features, each a name, a level and its text.

  The note after "Features" gives the class's subclass levels. `o` adds a feature at the next
  one. Saved, it's listed under its class in `:classes`, with its features merged into the level
  table. `Ctrl-e` on a book's subclass makes your version or a new subclass from its features, and
  `:delete` takes a subclass's features with it.
- **Lairs:** a monster form's "Lair and region" picks one of the loaded lairs. `Ctrl-e` on that
  row opens the lair in its own form: yours is edited in place, and a book's gives a new lair
  based on it. `Ctrl-s` there saves it and goes back to the monster with it linked; `esc` goes
  back without saving. Lairs are shared by monsters (every red dragon has the same one), so
  there's no "your version" of a book's lair, only new ones.
- **Classes** are edited the same way, with their level table. Each table column is a label and its
  20 values separated by commas (`2, 2, 3, …`). Mark the features where the subclass gives one
  ("Subclass level"), and subclasses of it pick those levels up. With "(class only)" chosen in
  `:classes`, `Ctrl-e` edits the class. Renaming a class moves its subclasses in the same pack
  with it.
- `Ctrl-e` on a book's card offers to make **your own version** in a homebrew pack: a copy you
  edit, which stays linked to the original. It also offers a new entry based on it, as `:copy` does.
  - Lists show one row for the two, yours first, with both under `v`/`V`.
  - Links to the original open yours, and the original's badge stays in the versions footer.
  - `Ctrl-e` there again edits yours.
  - Rebuilding the book packs (`make packs`) doesn't touch it.
  - `m` in `:sources` puts the books' versions first again.
- `:copy` on any card, a book's or your own, starts **a new entry based on it**: a copy that isn't
  linked to the original, for a named dragon or your own kind of goblin. It's named "Adult Red
  Dragon (copy)" until you rename it, drops the original's aliases, and keeps the rest: stat block,
  tags, links to spells and the legendary group. It gets its own row in lists, and links to the
  original still open the original.
- `:delete` deletes the card's entry from an unlocked homebrew pack, after asking. Deleting your
  version of a book's entry brings the book's back.

## The form

The editor is a form on the left, with the fields in card order, and the card on the right as it
will look.

| Key | Action |
| --- | --- |
| `j`/`k`, `Tab`/`Shift-Tab`, `g`/`G` | Next / previous field, first / last |
| `Enter`, `Space` | Edit the field in place: type a line, toggle yes/no, or pick from a list. On a group or list, go into it |
| `Esc` (while editing) | Leave the field, keeping what you typed or toggled. If it can't be kept (a number that isn't one) the field stays open with the problem; `Esc` again gives up |
| `x` | Clear the field |
| `E` | Edit the field in `$VISUAL` or `$EDITOR` (default `vi`); on a group or list, all of it as JSON. Nothing else starts your editor |
| `o` / `O` | Add an item to a list after / before this one (on the list's own row: at the end / start). `o` on Script: add a ready-made piece |
| `dd` | Delete the list item |
| `s` | On Script: write what's read from the text |
| `t` | On Script: try it on one of your characters |
| `J` / `K` | Move the list item down / up |
| `{` / `}` | Skip to the previous / next list item |
| `?` | Help: the card text syntax and the tags, or on Script what a script can do. `↑`/`↓` scroll it |
| `Ctrl-s` | Save, reload and show the card |
| `Esc`, `q` | Close; asks first if there are unsaved changes |
| `Ctrl-d`/`Ctrl-u` | Scroll the preview |

**Card text** (a spell's text, "At higher levels") is edited in a text area under its field, in the
text form described in [content-schema.md](content-schema.md); the card on the right follows
as you type. `Enter` starts a new line with the same indentation, `Esc` leaves the area, and
`Ctrl-g` shows the help. A line the text form can't read is marked `⚠` with the problem
underneath. `E` opens the same text in your editor instead.

**Lists** of things with parts, such as casting times, show each item's fields, numbered when there
are several. `Enter` on an empty list adds an item. Fields with no form of their own are edited as
JSON in a text area.

If `Esc` and a key typed straight after it arrive together, the terminal can report them as
Alt plus the key; while a field is open the editor reads that as `Esc` and then the key.

**Pickers** search as you type: the options starting with what you typed come first, then those
with a word starting with it, then the rest containing it. Arrows, `Ctrl-n`/`Ctrl-p` or
`Ctrl-j`/`Ctrl-k` move; `Enter` chooses. In a list where several can be chosen, `Tab` toggles and
`Enter` finishes, taking the highlighted match too if you searched. Where values outside the list
are allowed, the last line, `+ what you typed`, adds it. A short fixed list (up to 15 options, such
as school or size) shows whole instead, with no search: `j`/`k` move, a letter jumps to the next
option starting with it, and `Space` or `Tab` toggles.

**References** to other entries are picked from what's loaded rather than typed: a spell's classes,
and the spells in a monster's spellcasting (at will, by uses and by level), which are saved as
`{@spell …}` links. A spell or class printed in several books is one option, listing its printings
("Fireball (PHB'24, PHB'14)"); the link names the printing of the pack's edition, and the card
shows only the name. A value that isn't a plain link, such as `{@spell mage armor} (self only)`, is
kept as written.

**Problems** show in red under their field, and the footer lists which fields have them. Saving is
refused until they're fixed. Text that doesn't read is kept for the next try.
A renamed entry keeps its links (see `tntui-pack rename`).

## Monsters

The form is laid out like a stat block, which previews in the pack's edition (2014 or 2024
layout). Traits, actions, bonus actions, reactions, legendary and mythic actions are lists: each
item has its name (on its numbered row) and its own text, and `o`, `dd` and `J`/`K` add, delete
and move them. A section holding anything other than named items is edited as one text. Next to the fields, dim notes show what the numbers come to: an ability's modifier, the
CR's proficiency bonus and XP, and whether a save or skill bonus is proficient or expertise.
Values a stat block derives from others follow them:
- **Hit points:** the average follows the formula.
- **Saves and skills:** a new one starts proficient, and proficient or expertise bonuses follow the
  ability scores and CR.
- **Passive Perception** follows Wisdom and the Perception skill.
- **Short name:** how the text refers to the creature ("the bog hag") follows the name.

Typing a different value overrides it, and it stays as typed; `x` makes it follow again.

## Items

The lines of an item's card are fields, and they follow what they're made from in the same
way:
- **Type line** ("Ring, Rare (Requires Attunement)"): the types, rarity and attunement.
- **Subtype** ("Martial Weapon, Melee Weapon"): the weapon types.
- **Value and weight** ("1,500 GP", "3 lb."): the value in cp and the weight in lb.

An item can be made from a **base item** and a **variant**, both picked from what's loaded:
- **The base item** gives its damage, properties, mastery, weight and types, and the type line names
  it ("Weapon (Longsword)").
- **The variant** gives its rarity, attunement and text.
- **With both**, the item is named as the variant names it ("+1 Longsword").

Fields you've changed keep your value. Other kinds have lines that follow in the same way: a feat's
header follows its category and prerequisite, an optional feature's type its type codes, and a
skill's subtitle its ability.

## Starting equipment

Classes and backgrounds have **Starting equipment**, which the character builder offers. It's a line for each choice:

```
Chain Mail / Leather Armor; Longbow; 20 Arrow
any martial weapon; Shield / any 2 martial weapons
Explorer's Pack; 5 lamp wicks; 15 gp
```

- **` / `** separates the options to choose from, and **`;`** the things in one. A line with no ` / ` is simply given.
- **A name** is looked up among the items, in the character's edition; a link such as `{@item Longbow|XPHB}` names one exactly.
  Anything else, such as lamp wicks, is added by name.
- **A number** in front is how many. **Coins** are `15 gp`, also in `cp`, `sp`, `ep` and `pp`.
- **`any`** leaves it to the player: `any simple weapon`, `martial weapon` (either also `melee` or `ranged`), `musical instrument`,
  `gaming set`, `artisan's tools`, `arcane focus`, `druidic focus` or `holy symbol`. `any gaming set or musical instrument` works too.

It's separate from the card's text, so describe it there as well.

## Scripts

Feats, features, options, species, backgrounds and items have a Script: what they do to a character sheet and in play, in Lua.
Left empty, it's read from the text, and the row says what's understood. `s` writes that as a script to check and change; `o` adds
a ready-made piece, and `t` shows what it changes for one of your characters. See [scripts.md](scripts.md).

## Tags

Tags come straight after the name in every form: your own labels, such as `curse`, `playtest` or
`setting:eberron`. The picker offers the tags already in use and adds a new one from what you type.
`#curse` in any list's filter finds the entries tagged with it, and the filter pane lists the tags
in use, lit while filtered on. A book's entry is tagged through your version of it.

## Backups and sharing

Saving keeps the last three versions of a pack: `tntui-pack restore Brew` puts the newest back. `tntui-pack export Brew`
writes a pack as readable YAML, and `tntui-pack import` reads it. See [Packs](packs.md#export-and-import).
