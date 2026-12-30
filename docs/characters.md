# Characters

`:characters` (`:char`, `:pc`, or `C` from the home screen) keeps player characters: a step-by-step builder, a sheet worked out
from your packs, and a tracker for what gets used up in play. Roll at your table and type the total, or let tntui roll.

## Making one

`n` (or `:new character` from anywhere) asks for a name and opens the builder. The steps are on the left, the step's choices
beside them, and the card of the highlighted one on the right. `!` marks a step with something still to choose. What the
character has already is listed first, even if it's from the other edition or a book that isn't loaded.

| Key | Action |
| --- | --- |
| `n` / `N` | Next / previous step. Any order works |
| `Enter` | Choose, and go on where there's a single answer |
| `Space` | Turn a choice on or off: skills (`●` proficient, `◆` expertise), feats, options, spells |
| `/` | Search the choices |
| `+` | Feats and options: take one again, where the rules allow it |
| `o` | Also list the other edition's entries |
| `p`, `a` | Spells: prepared or not; list every class's spells. `◆` spells come from the subclass and are always ready |
| `Enter`, `R`, `x` | Hit points: roll a level or type its roll, roll every level that still has the average, take the average |
| `h` `l`, `-` `+`, `J` `K` | Abilities: pick a column, change a score, swap two scores |
| `r` / `a` | Abilities: roll all six scores / fill in the standard array (15, 14, 13, 12, 10, 8) |
| `f`, `-` `+`, `t`, `x` | Equipment: show only armor, weapons and so on; how many, attuned, remove. `Enter` equips |
| `h`, `l`, `x` | Companions: set its hit points, the level its spell was cast at, remove. `Enter` names it |
| `Esc`, `q` | Back to the steps, then the sheet |

Species and backgrounds with three or more variants are one row (`Dragonborn  51 kinds ›`) that `Enter` opens; `/` searches
them all.

The Features step lists what the character's features let you pick: a cleric's Divine Order, weapons for Weapon Mastery, or which
weapon a Hexblade's Hex Warrior is for. `n` passes over it when there's nothing to pick.

In the Abilities step, `r` rolls 4d6 for each score and drops the lowest die, highest score first; the message says what order they
were rolled in. `J`/`K` then move them to where you want them. `r` and `a` ask before replacing scores you rolled or typed.

The Equipment step starts with what the class and the background give: `Enter` on "Fighter's equipment…" asks about each choice
there is, then adds it all, coins too, with armor and weapons equipped. `Esc` on the way adds nothing. The card on the right lists it
first. A character that starts at a higher level gets the same.

In the Details step, `Enter` on Armor or Weapons lists what's carried, to equip; on a proficiency it lists what there is to choose.

- **Every choice is saved when you make it.** There's no save key. Opening the builder on an existing character, or levelling
  up, first copies its file to `<file>.bak`.
- **Nothing is refused.** What looks unfinished is listed under "Still to do", on the builder and the sheet.
- **2014 and 2024 rules** are set per character, whatever edition the other screens show. Changing them moves each choice to
  its other printing, where there is one.
- `U` on the sheet levels up and opens the builder at hit points. `Ctrl-e` opens the builder at any time. `:copy` and
  `:delete` work here too; a deleted character's file is kept, renamed to `<file>.deleted`.

## In play

| Key | Action |
| --- | --- |
| `Enter` / `Esc` | From the list to the tracker / back one pane |
| `-` / `+` | Take damage (temporary hit points go first) / heal |
| `t` | Temporary hit points |
| `Space` / `Backspace` | In the tracker: use one / give one back |
| `s` / `S` | Short rest (asks for hit dice and what they rolled) / long rest |
| `D` | Dawn: magic items get charges back, asking what the dice rolled. A long rest asks about it too |
| `c` | Conditions |
| `r` | Roll: attacks and damage, saves, checks, features' dice. See below |
| `C` | Cast a spell: it takes a slot, and concentration if it needs it, then rolls what the spell rolls |
| `i` | Initiative |
| `Space` on something that's off | Turn it on: Rage, Bladesong. It spends a use, and the sheet's numbers change. `Space` again turns it off; `Backspace` also gives the use back |
| `a` / `x` | In the tracker: add a counter of your own (`Breath Weapon 3 long`) / remove it |

Under a limited use, the tracker lists what spends it, with the cost: `Flurry of Blows −1` under Focus Points. What takes a spell
slot or a hit die is under those, and asks which level of slot. A rest turns off
what's on. What gives something back is there too: `Space` on Arcane Recovery asks which slots, `Convert Spell Slot −slot`
turns one into Sorcery Points, and `Use it again −slot, level 3+` pays to use a feature once more.

### Rolling

**`r` opens the roll box,** with everything the sheet can roll and its bonuses, advantage, exhaustion and conditions counted in.
- Type to find one (`ste` for Stealth, `con` for the Constitution save), `↑`/`↓` move, `Enter` rolls. `Esc` closes it.
- **An attack** goes on to its damage, and then back for the next attack. A natural 20 makes the damage a critical hit's: twice
  the dice.
- **`Tab`** gives the next d20 advantage, then disadvantage. On damage it makes it a critical hit, for one you rolled yourself or a
  feature that needs less than a 20.
- **At 0 hit points** the death save comes first in the list, and rolling it marks it in the tracker.
- **Conditions** (`c`) give the advantage or disadvantage their rules say, 2014's or 2024's, named under the list: `disadvantage:
  Poisoned`. A save that fails by itself, such as Dexterity while Stunned, says so in place of dice. A companion's count for its rolls.
- **At 0 hit points** the character counts as Unconscious, without setting it.
- What depends on something is only named, for you to judge and press `Tab`: `Frightened: disadvantage while the source of fear is in
  sight`.
- The sheet's own numbers stay as they are without conditions and exhaustion.

**Concentration.** Damage taken while concentrating on a spell asks for the Constitution save, with its DC worked out: `Enter` rolls it,
with advantage from a feature such as War Caster. A total that misses ends the spell; `Esc` keeps it, if there's nothing to save
against. Dropping to 0 hit points, or a condition such as Stunned, ends it without asking.

**Anything that asks for a roll** (a short rest, a wand at dawn, Second Wind, hit points for a level) takes the total you rolled.
`Enter` alone rolls it. Damage and healing take dice too: `-`, then `2d6+3`.

**After `C` casts a spell,** the box opens with what the spell rolls, if anything: your spell attack, then its damage or healing at
the level of the slot, or a cantrip's at your level. Your spellcasting modifier is added where the spell says. `Esc` if you don't
need it. What features add to it is counted, and noted under the list: Agonizing Blast, Empowered Evocation, Disciple of Life and so on.
Something for "one damage roll" is added until you've rolled it. See
[Rolling for a spell](navigation.md#rolling-for-a-spell).

**On a companion's line** in the tracker, `r` rolls for the companion instead, with your spell attack, proficiency bonus and spell's
level where its stat block asks for them. See [Rolling for a creature](navigation.md#rolling-for-a-creature).

**`:roll 2d6+3`** works on every screen: also `:roll 1d20+5 adv` (or `dis`), `:roll 4d6kh3` for the highest three, and `:roll`
alone for the same again.

A result shows each die, with those that don't count in brackets: `22 = 17 (4) + 5`.

**Chosen until a rest** lists what a rest lets you choose again: an armorer's armor model, a Wild Heart's aspect, a hunter's prey or
the weapons for Weapon Mastery. `Space` opens the list. The choice stays through rests until you change it.

Magic items with charges, or that work once a day, are among the limited uses while they're equipped (and attuned, if they need
it), with the spells that take charges under them.

**Companions** are at the end of the tracker: familiars, a ranger's beast, mounts, summoned spirits. "Add a companion…" opens the
builder's list, with those of the character's class and spells first. On a companion's line, `-` `+` `t`, `c` and `r` are about it, not
the character, and `Enter` opens its stat block. Hit points and AC that depend on the character's level, abilities or the spell's
level are worked out from the stat block. A long rest heals companions too.

On the sheet, spells, features, feats and items are links: `]` then `Enter` opens the card, `Esc` comes back.

## What's worked out, and what isn't

Hit points, armor class, saves, skills, attacks, spell slots, save DCs and most classes' limited uses are worked out for you.
Attacks show how: `+5 to hit (Str +3, proficiency +2)`. What features, feats,
species, backgrounds, options and items do comes with them in their packs, as [scripts](scripts.md). The sheet's Notes name
what tntui can't work out.

These still need you:
- **Other bonuses** from feats, features and items. The Details step has a line for each number: `+1` adds to it, `15` replaces it.
  Counted already: most that are always on, and those of magic items you've equipped (and attuned to, if they need it).
  ▲ marks a save or skill that always has advantage and ▼ disadvantage, such as Stealth in heavy armor; those that depend on
  something are listed in words. Some that last a while, such as Rage's, count while they're on in the tracker. Charges of magic items don't.
- **Ability increases** from levels go in the Levels column of the Abilities step. Those of feats are added for you; if the feat
  lets you choose the ability, it's in the Features step.
- **Spells of your choice** from feats and species are yours to add. The ones they name are added.
- **Subclass spells** are added, except where the subclass offers several lists (Circle of the Land).
- **Starting gold** in place of equipment, for 2014 classes, isn't offered: roll it, and type it on the Coins line of the Details step.
- **Multiclassing** isn't in the builder yet. The file holds several classes, and the sheet adds them up.

## Files and sharing

Each character is one YAML file in `~/.local/share/tntui/characters` (`$XDG_DATA_HOME/tntui/characters`). `-characters DIR` or
`$TNTUI_CHARACTERS` picks another folder. To share a character, send the file; copied into that folder, it's listed at the next
key press. You can edit it by hand, even while tntui is running.

The file begins with a header, so you (and tntui) can tell what it needs:

```yaml
format: tntui-character
version: 1
name: Tordek Ironfist
summary: Dwarf Fighter 5
level: 5
rules: "2024"
sources:
  - id: XPHB
    name: Player's Handbook (2024)
```

- **It holds references, not book text** (`Fighter|XPHB`), so it can be shared freely.
- **Books you don't have:** the character still opens. The sheet names the missing books and entries, and works out the rest.
  The SRD packs stand in for the books they cover.
- **Homebrew** is marked `homebrew: true`. Whoever you share with needs the pack too: see
  [Packs](packs.md#export-and-import).
- **A newer `version`** than your tntui knows isn't opened or changed, and the sheet says to update.
- **Top-level keys tntui doesn't know** are kept when it saves.
