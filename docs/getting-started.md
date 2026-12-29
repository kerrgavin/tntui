# Getting started

## Install

You need **Go 1.27** or newer, and a terminal with colour. There's nothing to download besides the source: it comes with
packs of the System Reference Document, so it's ready to use once built.

```sh
git clone <this repository>
cd <its folder>
make build      # bin/tntui, the app, and bin/tntui-pack, which manages packs
bin/tntui       # try it from this folder
make install    # optional: tntui works from any folder
```

`make install` copies the binaries to `~/.local/bin` (which must be on your `PATH`) and the packs to
`~/.local/share/tntui/packs`.
- Choose another prefix with `make install PREFIX=$HOME/apps`. `tntui` then needs `-packs` or `$TNTUI_PACKS` to find the
  packs, or `$XDG_DATA_HOME` set to that prefix's `share` folder.
- **If you mean to make homebrew, install first.** The app writes new packs to the folder it reads packs from, so
  yours then live with the installed ones rather than in the source.
- Under WSL, installing also makes launch about twice as fast if the source is on a Windows drive (`/mnt/c`,
  `/mnt/d`), because every file read from there is a round trip to Windows.

## What's in it

The SRD packs hold the content Wizards of the Coast released under CC-BY-4.0: over 300 monsters, over 300 spells, equipment
and magic items, the 12 classes with a subclass each, species, conditions and rules, for both the 2014 (SRD 5.1) and
the 2024 rules (SRD 5.2).

The SRD has no encounter tables, treasure tables or DM reference chapters, so `:tables`, `:loot` and `:screen` start out
empty. `:tables` and `:loot` fill as you [make your own](homebrew.md), or all three from [book packs](packs.md) you build
yourself.

## First steps

`tntui` opens on the home screen, a menu of the others. Try:
1. `m` opens the monsters. Type `/red dragon cr:>15` and press `Enter` to keep the filter.
2. `j` and `k` move through the list, and the stat block beside it follows.
3. `3`, the number on the stat block's pane, moves to it. `]` selects the next link in it and `Enter` follows it. `Esc` comes back.
4. `v` swaps the 2024 version for the 2014 one. `e` limits everything to one edition.
5. `:spells` goes to the spells, and `Ctrl-o` jumps back.
6. `r` on a monster or spell rolls its attacks, damage and saves. `:roll 2d6+3` rolls anything, on any screen.
7. `:new character` makes a character, step by step. See [Characters](characters.md).
8. `?` shows the keys of the screen you're on, and `q` quits.

Then read [Finding your way around](navigation.md) and [Search](search.md).

## Which packs are used

`tntui` uses the first of these that holds packs:
1. `-packs DIR`
2. `$TNTUI_PACKS`
3. `./packs`
4. the installed packs, `~/.local/share/tntui/packs` (or `$XDG_DATA_HOME/tntui/packs`)
5. `./srd-packs`, the ones in the source

[Packs](packs.md) covers adding more.

## Colours

Descriptions are coloured by what the text means.
- Damage types each have their own colour.
- Rolls and DCs, conditions and action economy each have one.
- Links are shown in brackets, `[Fireball]`, coloured by what they lead to: spells, creatures,
  items.
- `?` shows the legend.
- `tntui -no-color` (or `NO_COLOR=1`) keeps bold and italic only. Links keep their brackets.

## Settings and options

Your edition, the books you turned off and whose versions come first are remembered in `~/.config/tntui/settings`
(`$XDG_CONFIG_HOME/tntui/settings`), a short text file. `tntui -reset-settings` starts from the defaults.

| Option | Meaning |
| --- | --- |
| `-packs DIR` | Read packs from this folder |
| `-characters DIR` | Keep characters in this folder (as with `$TNTUI_CHARACTERS`) |
| `-no-scripts` | Don't run the [scripts](scripts.md) in packs, the books' included. Character sheets then leave out what features do |
| `-no-color` | No colours, only bold and italic (as with `$NO_COLOR`) |
| `-debug` | Show load and first-frame times in the bottom bar, then the handling and drawing time of every key |
| `-reset-settings` | Forget the remembered edition and sources |
| `-version` | Print the version |
