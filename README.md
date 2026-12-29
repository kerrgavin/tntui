# tntui

**Terminals and TUIs**: `tntui` is a terminal app for running D&D 5e sessions: monsters, spells, items, classes, conditions and rules, each a few
keystrokes away. It's built for the table, where nobody wants to wait for a page to load. It starts in about 50 ms, answers
every key within a frame, and works offline.

It moves like vim, has a `:` command bar like k9s, and lays out panes for each kind of thing like lazygit.

```
 monsters │ 2014 & 2024 · all sources                                                         : command  ? help  q quit
╭─ 1 Monsters /red dragon cr:>15 ──────────────╮╭─ 3 Adult Red Dragon · System Reference Document 5.2 ─────────────────╮
│/red dragon cr:>15                           2││Adult Red Dragon                                                      │
│Name                 CR Type        Source    ││Huge Dragon (Chromatic), Chaotic Evil                                 │
│Adult Red Dragon     17 dragon      SRD5.2 ⧉2 ││──────────────────────────────────────────────────────────────────────│
│Ancient Red Dragon   24 dragon      SRD5.2 ⧉2 ││AC 19    Initiative +12 (22)                                          │
│                                              ││HP 256 (19d12 + 133)                                                  │
│                                              ││Speed 40 ft., Climb 40 ft., Fly 80 ft.                                │
│                                              ││──────────────────────────────────────────────────────────────────────│
│                                              ││        mod save             mod save             mod save            │
│                                              ││Str  27   +8   +8    Dex  10   +0   +6    Con  25   +7   +7           │
│                                              ││Int  16   +3   +3    Wis  13   +1   +7    Cha  23   +6   +6           │
│                                              ││──────────────────────────────────────────────────────────────────────│
│                                              ││Skills [Perception] +13, [Stealth] +6                                 │
│                                              ││Immunities Fire                                                       │
│                                              ││Senses Blindsight 60 ft., Darkvision 120 ft., Passive Perception 23   │
│                                              ││Languages Common, Draconic                                            │
│                                              ││CR 17 (XP 18,000, or 20,000 in lair; PB +6)                           │
│                                              ││                                                                      │
│                                              ││Traits ───────────────────────────────────────────────────────────────│
│                                              ││Legendary Resistance (3/Day, or 4/Day in Lair). If the dragon fails   │
╰──────────────────────────────────────────────╯│  a saving throw, it can choose to succeed instead.                   │
╭─ 2 Filters ──────────────────────────────────╮│                                                                      │
│CR >15  Type any  Env any                     ││Actions ──────────────────────────────────────────────────────────────│
│Edition both  Sources all                     ││Versions: ▸SRD5.2 · SRD5.1                                         v/V│
╰──────────────────────────────────────────────╯╰──────────────────────────────────────────────────────────────────────╯
```

## What it does

- **Look things up.** Every screen is a list you filter as you type, by name or by what matters: `/cr:>5 type:dragon`,
  `/lvl:3 class:wizard`, `/rarity:rare is:attune`. The card is beside it.
- **Follow links.** The spells, conditions and items in a card's text are links: `Enter` opens one, `Esc` comes back.
- **Play 2014, 2024 or both.** Versions of the same thing are one row. `v` swaps between them, and `e` shows one edition only.
- **Prepare encounters.** Every stat block an encounter needs is on one screen, with XP and difficulty worked out by either
  edition's rules.
- **Use random tables.** Type the number you rolled on an encounter or treasure table, and the stat blocks or item cards of
  that row come up.
- **Keep characters.** Build one step by step with 2014 or 2024 rules, then track its hit points, spell slots, limited uses,
  conditions, concentration and companions. Each is one small file, easy to share.
- **Roll dice, or don't.** `r` rolls for a character, monster or spell with the bonuses worked out, and `:roll 2d6+3` works
  anywhere. If you'd rather roll your own, type the total.
- **Make homebrew.** Each kind of entry has a form shaped like its card: monsters, spells, items, classes and the rest.
  Change a book's entry, and your version takes its place. What it does to a character sheet can be read from its text, or be a
  small [Lua script](docs/scripts.md), which can't reach your files or the network.

It's not a virtual tabletop: apart from your characters' own sheets, initiative and hit points stay at your table.

## Getting started

You need [Go](https://go.dev/dl/) 1.27 or newer. From a clone of this repository:

```sh
make build      # builds bin/tntui and bin/tntui-pack
bin/tntui       # runs it from this folder
make install    # optional: puts tntui in ~/.local/bin, to run from anywhere
```

It comes with the **System Reference Documents** 5.1 (2014 rules) and 5.2 (2024 rules): over 300 monsters, over 300 spells,
equipment, magic items, the 12 classes, conditions and rules. The SRD has no encounter or treasure tables and no DM
reference chapters, so those screens start out empty.

| Key | |
| --- | --- |
| `m` `s` `i` `c` … | From the home screen: open monsters, spells, items, classes, … |
| `:` | Go to a screen from anywhere: `:spells`, `:items`, `:home` |
| `/` | Filter the list; `Enter` keeps the filter, `Esc` clears it |
| `j` `k` | Down and up |
| `1`–`9`, `Tab` | Go to a pane by its number, or to the next one |
| `]` then `Enter` | Pick a link in a card, and follow it |
| `Esc`, `Ctrl-o` | Back |
| `r`, `:roll 2d6+3` | Roll for the monster, spell or character shown; roll any dice |
| `?` | Every key of the screen you're on |
| `q` | Quit |

## Documentation

| | |
| --- | --- |
| [Getting started](docs/getting-started.md) | Installing, first steps, colours and settings |
| [Finding your way around](docs/navigation.md) | Screens, keys, classes, the DM screen, versions and editions |
| [Search](docs/search.md) | The filters of every screen |
| [Encounters and treasure](docs/encounters.md) | Encounters, encounter tables and loot tables |
| [Characters](docs/characters.md) | Making, playing and sharing characters |
| [Homebrew](docs/homebrew.md) | Making and changing entries |
| [Scripts](docs/scripts.md) | What an entry does to a character sheet and in play, in Lua |
| [Packs](docs/packs.md) | Where content comes from: adding, building, importing and exporting |
| [Development](docs/development.md) | Code layout, tests and speed targets |
| [Content schema](docs/content-schema.md), [pack format](docs/pack-format.md) | What packs hold, and the file format |

## Content and licenses

Content is separate from the app, in **packs**, one file per book. This repository has SRD content only, which Wizards of the
Coast released under CC-BY-4.0. The attribution is in [srd-packs/LICENSE.md](srd-packs/LICENSE.md).

You can [build packs of other books](docs/packs.md#building-packs-from-5etools-data) for your own use. They hold copyrighted
text, so only build books you own, and don't share or commit the packs.

[THIRD_PARTY.md](THIRD_PARTY.md) credits [5etools](https://github.com/5etools-mirror-3/5etools-src): the SRD packs are built
from its copy of the SRD, and some of the code is ported from it. This is an unofficial project, not affiliated with or endorsed by Wizards of the Coast.
