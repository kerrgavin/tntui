# Finding your way around

Each kind of thing has a screen of its own ("context"), laid out for it in panes: a filterable list, and the chosen
entry's card beside it. A `:` command switches between screens, and the rest works as in vim.

`tntui` opens on the home screen: a menu of the screens, with how many entries each holds in the
books in use and, beside it, what the chosen one is for and how to search it.
- `Enter` (or the screen's letter: `m` monsters, `s` spells, `i` items, `c` classes, `f` feats,
  `p` species, `b` backgrounds, `o` options, `n` conditions, `r` rules, `C` your characters, `E` your encounters,
  `t` encounter tables, `l` loot tables, `d` DM screen) opens it.
  `/` filters the menu. Under Tools, "New homebrew" starts `:new` and "Sources" opens `:sources`.
- `:home` comes back from anywhere, on the screen you last chose; `Ctrl-o` also goes back.

In a screen such as monsters:
- Press `/` and type to filter, e.g. `/gob` or `/cr:>5 type:dragon`.
- `Enter` returns to the list, and `j`/`k` move through it.
- `3`, the number on the stat block's pane, moves there, and `1` back to the list. `Tab` goes through the panes in turn. In
  the stat block `j`/`k` scroll.
- `?` shows every key for the current screen.

## Keys everywhere

| Key | Action |
| --- | --- |
| `:roll 2d6+3` | Roll dice: also `1d20+5 adv`, `4d6kh3`; `:roll` alone rolls the same again |
| `:` | Command bar: type a context or command and press `Enter`. `Tab` completes; repeated `Tab` cycles the matches. `Esc` cancels. |
| `Tab` / `Shift-Tab`, `1`–`9` | Move focus between panes |
| `z` | Full screen: the focused pane alone, through followed links and back. `z` again shows every pane |
| `e` | Edition: 2014 & 2024 → 2024 only → 2014 only |
| `Ctrl-o` / `Ctrl-i` | Jump back / forward, as in vim. Following a link, switching context with `:` and starting a search with `/` are jumps. `Ctrl-n` also jumps forward, because most terminals send `Ctrl-i` as `Tab`. |
| `?` | Help for the current screen |
| `q`, `:q` | Quit (`q` closes help first when help is open) |
| `Ctrl-c` | Quit from anywhere |

**Contexts:** `:monsters` (`:mon`), `:spells` (`:sp`), `:items` (`:it`), `:classes` (`:cl`), `:feats`
(`:ft`), `:species` (`:race`, `:spc`), `:backgrounds` (`:bg`), `:options` (`:opt`: invocations,
maneuvers, metamagic, …), `:conditions` (`:co`), `:rules` (`:ru`), `:encounters` (`:enc`), `:tables` (`:tab`: encounter tables),
`:loot` (`:treasure`, `:hoard`: loot tables), `:screen` (`:dm`), `:characters`
(`:char`, `:pc`: see [Characters](characters.md)) and `:home` (`:welcome`).
A unique prefix also works (`:cond`, `:spec`). Each context keeps its state while you are elsewhere.

**Commands:**
- `:sources` (`:src`) picks the books in use. Changes apply at once and lists update in place.
  - `Space` (or `x`) toggles a book.
  - `a`/`n` enable or disable every book shown, so `/adventure` then `n` turns off all
    adventures.
  - `/` filters, and `Esc`, `Enter` or `q` closes.
  - `m` switches between your versions first and the books' versions first.
- `:jumps` (`:ju`) lists the jump history.

## Rolling for a creature

`r` on a monster, in `:monsters` or an encounter, opens a box with everything its stat block can roll. On an encounter table's row
it's `R`.
- Type to find a roll, `Enter` rolls it, `Esc` closes the box.
- **An attack** goes on to its damage, then back for the next one. Types that hit together are rolled together:
  `Rend damage: 18 = 13 slashing [3 4 + 6] + 5 acid`. Damage that's instead of another, or only sometimes, is a line of its own.
  Its condition shows under the list.
- **`Tab`** gives a check advantage, then disadvantage, and makes damage a critical hit. A natural 20 to hit does that by itself.
- **Recharge** says whether the ability is back, and **Hit points** rolls them from the stat block's dice.

It only rolls: nothing is taken off anyone's hit points. It reads your homebrew monsters too, where their dice are tags such as
`{@hit 5}`, `{@damage 1d8 + 3}` and `{@recharge 5}`.

## Rolling for a spell

`r` on a spell in `:spells` opens the same box for its attack, damage, healing and other dice.
- **`←` / `→`** goes through the slot levels, and the dice with them: `Fireball damage  10d6 fire` at level 5. For a cantrip it's the
  caster's level.
- What the caster adds, such as a spell attack bonus, shows as a note, as nobody in particular is casting. Casting from a character's
  sheet (`C` in `:characters`) adds it.
- One row is one roll: each of Scorching Ray's rays, or Magic Missile's darts, is another `Enter`.
- A few spells word their higher slots in a way it can't work out. A note then says to see the spell.

In homebrew, the dice are tags: `{@damage 8d6}` in the text, and `{@scaledamage 8d6|3-9|1d6}` for what each slot level adds.

## Lists

| Key | Action |
| --- | --- |
| `j`/`k`, `↓`/`↑` | Next / previous row |
| `gg`/`G`, `Home`/`End` | First / last row |
| `Ctrl-d`/`Ctrl-u`, `PgDn`/`PgUp` (`Ctrl-f`/`Ctrl-b`) | Half page / page |
| `/` | Filter (see [Search](search.md)); `Enter` keeps the filter and returns to the list, `Esc` clears it |
| `v` / `V` | Next version / pick a version (rows with other versions show `⧉N`) |

## Cards

The pane's title names the book in full ("Goblin · Monster Manual (2014), p. 166"), or by its short
label ("MM'14 p166") when the pane is too narrow.

| Key | Action |
| --- | --- |
| `j`/`k`, `gg`/`G`, `Ctrl-d`/`Ctrl-u`, `PgDn`/`PgUp`, `Space` | Scroll |
| `]` / `[` | Select the next / previous link (spells, conditions, items, …) |
| `Enter`, `gd` | Follow the selected link: it opens in its own context, on the exact version linked |
| `Esc` | Go back one step to where the link was followed from, at the same scroll position |
| `l` | In `:monsters`: go to the monster's lair (lair actions, regional effects), at the end of its card |
| `L` | Swap between the card and the entry's lore (ecology, history, culture); the title ends "· lore" |

The bottom bar shows the trail of followed links, e.g. `monsters › Lich › spells › Power Word Kill`.
Switching context with `:` starts a new trail.

**Lore** comes with book packs; the SRD has none. It stays up while you move through the list, until `L` again, and links in it work like
links in a card. Pictures aren't shown; the pane says how many there are. Many items have only
a picture. Entries without lore say so. `:rules` has no lore.

## Classes

`:classes` drills from left to right. It shows two columns at a time and slides as you go deeper; the top
line says where you are (`classes › Fighter › Battle Master › Level 3`). A terminal 200 or more columns
wide shows them all.
1. Pick a class (`v` switches between the 2014 and 2024 versions).
2. `Enter` moves to its subclasses, from every enabled book. `/` filters them; "(class only)" shows
   the class alone.
3. `Enter` moves to the level table, where the chosen subclass's features are merged in and
   highlighted.
4. `Enter` on a level shows its features. A level with several features opens a picker first
   (`1`–`9` or `j`/`k`, then `Enter`) that jumps to the one you pick.

`Esc` goes back one pane. The table's first row is the class overview: hit points, proficiencies,
equipment and multiclassing. `L` shows the subclass's lore beside the lists, or the class's when no
subclass is picked; `L` again brings the level table back.

**Options** (invocations, maneuvers, metamagic, …): the table gets a count column when the book's table
lacks one (Metamagic for the Sorcerer, Maneuvers for the Battle Master). A level that grants new
options lists the ones it can take, as links: the class's edition, enabled sources, and level
prerequisites met. `o` (in the table or the detail) opens them in `:options`, filtered with
`ftype:<type code> level:<=N ed:<edition>`; `Esc` comes back.

## DM screen

Its sections come from the Player's Handbook and the Dungeon Master's Guide, so it's empty without [packs of
them](packs.md).

`:screen` (`:dm`) gathers the tables a DM reaches for at the table, numbered on the left:

| # | Section | From |
| --- | --- | --- |
| 1–6 | Actions in Combat, Cover, Improvising Damage, Mobs and Areas, Creature Size, Chases | PHB'24, DMG'24 |
| 7–10 | Typical DCs, Travel (pace, terrain, weather), Light and Vision, Objects | DMG'24, PHB'24 glossary |
| 11–12 | Encounter XP Budget, Magic Item Values | DMG'24 |
| 13–15 | Tracking, Madness, Poisons (no 2024 version) | DMG'14 DM Reference |

`/7` then `Enter` jumps to section 7; any other filter searches the sections. Each section shows its
tables first, then the book's text, under a dim line naming the book, page and chapter. Links work as
in any card. Sections follow the edition and source filters, so with 2014 only, just 13–15 are left.

## Versions and editions

Books go by the short codes 5etools uses: MM is the 2014 Monster Manual and XMM the 2025 one, PHB and XPHB the Player's
Handbooks, DMG and XDMG the Dungeon Master's Guides, SRD51 and SRD52 the two SRDs.

The same thing is often printed more than once: a 2014 and a 2024 version, a monster in MM, MPMM
and XMM, or an adventure's copy of a rulebook spell.
- **One row per thing.** Versions are grouped, and the list shows the one in effect. That is the
  **newest rulebook version** among the books in use. Adventure and playtest versions are listed
  as alternates, even when they are newer.
- **Other versions are marked.** A row with other versions has `⧉N`. Press `v` to step through
  them, or `V` to pick one.
- **What counts as the same thing.** Things are grouped only when the data says one is a reprint
  or copy of the other **under the same name**, plus a reviewed list of exceptions. A name alone is
  never enough. Medusa (MM) and Medusa (XMM) are one group.
- **Renamed reprints are separate entries that link forward.** The 2014 Goblin keeps its own stat
  block, headed by "Newer version: [Goblin Warrior] MM'25". The 2014 Drow links to both Priest
  Acolyte (XMM) and Drow of Lolth (FRAiF). The newer cards link back: Goblin Warrior shows "Earlier version:
  [Goblin] MM'14".
- **Variants are separate entries.** "Balor (Summoner)" or "Draconic Spirit (Red)" have different
  stat blocks, not reprints.

### Edition and books in use

- `e` cycles 2014 & 2024 → 2024 only → 2014 only. The header shows the current state.
- `:sources` picks which books are in use.
- Both change which version is in effect, everywhere at once: lists, links, a class's subclasses.
- "2024 only" is strict. It hides 2014-era books such as XGE and TCE too, so use `:sources` for a
  mix.
- Entities with no edition are always shown.
- **Your versions** of a book's entries (see [Homebrew](homebrew.md#commands)) come first in their versions, so
  they're what lists and links show. `m` in `:sources` switches to the book's versions first.
- **Imported homebrew** (`tntui-pack import-5etools`) isn't yours: the books' versions of the same
  thing come before it, whatever the dates.
- **All three are remembered** between runs, in `~/.config/tntui/settings` (`$XDG_CONFIG_HOME/tntui/settings`).
  The file is short and readable: `edition = 2024`, `disabled = CoS, ToA`, `versions = mine` (or
  `book`).
  - It lists the books turned *off*, so a newly added pack starts on.
  - `tntui -reset-settings` starts from the defaults.

The `ed:` and `src:` search filters do the same for a single search: with `/ed:2014`, the medusa
group shows Medusa (MM) rather than Medusa (XMM).
