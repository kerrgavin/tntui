# Effects

An effect is something a feature, feat, trait, option or item does to a character sheet, written as data. The sheet applies them
all the same way, and the builder shows the choices they offer. They're part of each entry, in its pack: features, feats, options,
species, backgrounds and items have an `effects` list.

| An entry's list | Means |
| --- | --- |
| has effects | These are what it does; its text isn't read |
| is empty (`[]`) | It does nothing the sheet can count |
| is left out | They're read from its text each time, as far as that's understood |

## In your own packs

**In the editor,** the Effects row of the form says what's read from the text.
- `s` puts those in the list for you to check and change. `o` adds one of your own, first asking what it does.
- `dd` deletes one. Deleting the last leaves the list empty: it does nothing. `x` on the Effects row goes back to reading the text.

**In YAML,** put them beside the entry's text, and `tntui-pack import` checks them:

```yaml
feat:
  - name: Lamplighter
    source: Brew
    entries: You can use shields, and light a lamp a few times a day.
    effects:
      - grant: {armor: [Shields]}
      - use: {name: Light a Lamp, max: 1 + cha min 1, reset: long rest}
      - when: [no armor]
        bonus: {to: [ac, Stealth], add: 1}
```

**5etools homebrew** gets them when it's imported, as the books do.

## What an effect holds

Each does one of these:

| Effect | Fields |
| --- | --- |
| `grant` | What it gives outright: `armor`, `weapons`, `tools`, `languages`, `skills`, `expertise`, `saves` (`wis`), `resist`, `senses` (`darkvision 60 ft.`), `speeds` (`climb`), `spells` (`Light\|XPHB`) |
| `choose` | What the player picks. `what`: `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance` or `feat`; `count` (1 if left out); `from`: names, a type of tools, or `class` for the class's skills. For abilities, `add` (1) and `max` (20) |
| `attack` | `weapons` it covers (any, if left out); `pick: true` for one the player names; `use`: an ability to use if it's better; `proficient: true`; `hit` and `damage` to add; `dice`: extra damage dice; `with: str`, only for attacks made with that ability |
| `bonus` | Adds `add` to each of `to`: `ac`, `hp`, `initiative`, `speed`, `saves`, `passive-perception`, `spell-dc`, `spell-attack`, `cantrips`, `checks` (every skill, and initiative), `untrained` (skills without proficiency), or a skill by name |
| `ability` | Raises the scores in `of` by `add`, up to `max` (20), or makes them at least `set` |
| `armorClass` | The armor class without armor. The best one counts |
| `use` | Limited uses: `name`, `max` and `reset` (`short rest`, `long rest`, `one per short rest`, `never`, or `dawn` for magic items). With `dawn`, `back` is how many come back (`1d6 + 1`, `3`); all without it |
| `spend` | Something, by `name`, that takes `cost` (1) of the limited use named in `from`: `Ki Points`, `Superiority Dice`. Left out for a character without that use. `from` can also be `spell slot` (`cost` is its lowest level), `pact slot` or `hit die` |
| `regain` | Slots or uses given back: see below |
| `dice` | What a feature rolls: `name` and `roll` |
| `advantage` | Advantage `on` some d20 rolls: `saves`, `checks`, `attacks`, `initiative`, `death saves`, `str checks`, `wis saves`, or a skill. `only` says in words what limits it (`against being charmed`); `disadvantage: true` makes it that |
| `note` | Words for the sheet's Notes, about something it can't work out |

and can have:
- `from: 5`, the level it starts at: the class's for a feature, the character's for the rest.
- `when`, a list that must all hold: `armor`, `no armor`, `no heavy armor`, `no medium armor`, `no shield`, `one weapon`, `feature NAME`, `chose NAME`, `active NAME`.
- `part`, the trait of a species or option of a feature it belongs to.

**Options.** A feature that lets the player pick one of several has a `choose` of `what: option`, and each option's effects say
`when: [chose NAME]`:

```yaml
effects:
  - choose: {what: option, from: [Snuffer, Trimmer]}
  - {part: Snuffer, when: [chose Snuffer], grant: {armor: [Shields]}}
```

A choice that a rest lets the player change says which: `change: short rest` (or a long one) or `change: long rest`. It stays as
it is until they change it, in the tracker or the builder.

```yaml
effects:
  - choose: {what: option, from: [Bright, Dim], change: long rest}
  - when: [chose Bright]
    bonus: {to: [Perception], add: 1}
```

**Giving back.** `regain` gives back `amount` (all, without one) of `what`: `spell slots`, `spell levels` (slots whose levels
add up to it), `pact slots`, `exhaustion`, or a limited use by name. `level` is the highest slot it gives, `new: true` makes
one beyond the usual, and `upto: true` means there are that many afterwards. It spends a use of its own `name`, if there is one,
and what `for` says: `spell slot` (of level `cost` or higher), `pact slot`, or `cost` of a limited use. With `when: short rest`
it happens by itself; `when: initiative` says so in the tracker.

```yaml
effects:
  - use: {name: Trim the Wick, max: 1, reset: long rest}
  - regain: {name: Trim the Wick, what: spell levels, amount: level / 2, level: 5}
  - regain: {name: Lamplight, what: Lamplight, amount: 1, for: spell slot, cost: 3}
```

**Charges** are a `use` with the item's name, and what takes some of them a `spend`. The tracker asks what the dice rolled at dawn.
A second item of the same kind gets charges of its own.

```yaml
effects:
  - use: {name: Wand of Lamps, max: 7, reset: dawn, back: 1d6 + 1}
  - spend: {name: Light, from: Wand of Lamps}
  - spend: {name: Daylight, from: Wand of Lamps, cost: 3}
```

**Switches.** `when: [active NAME]` makes NAME something the player turns on and off in the tracker, and the effect counts while
it's on. Turning it on spends what a `spend` of the same name says, or else one of the limited use of that name. A rest turns
everything off.

```yaml
effects:
  - use: {name: Lamplight, max: pb, reset: long rest}
  - when: [active Lamplight]
    bonus: {to: [ac], add: 1}
```

**Speeds**, under `grant`, are `fly 60 ft.`, or `climb` alone for one as fast as walking. `walk 35 ft.` is the least the walking
speed can be; `bonus: {to: [speed], add: 10}` adds to it.

**Weapons** are a list of alternatives. The words of each must all fit: `melee`, `ranged`, `simple`, `martial`, `magic`, `unarmed`,
a property (`light`), a word of the weapon's name, `chosen` for the entry's own `weapon training`, or `this` for the item itself. `not`
turns the next one around.

**Amounts** are arithmetic on numbers, `level`, `pb` and abilities (`str` … `cha`), with `min` for the least: `1 + cha min 1`.
`table NAME` is a column of the class table, and `1 at 2 then 2 at 17` changes at those levels.

**Dice** are `2d6`, `1d10 + level` or `pb d4` (as many as the proficiency bonus), with `table NAME` and `then` as above.

**Conditions and amounts are kept this simple on purpose.** What needs logic beyond them should come from a script that returns
the same effects, not from more syntax here.

## Where the books' effects come from

`tntui-pack build` works them out for each entry, from three places. For the same thing, a later one counts over an earlier:
1. **The text.** Books put simple proficiencies, options, limited uses and their costs, an item's charges, extra damage, advantage and speeds alike, and what a feature can be used again for (`internal/effect/extract`).
2. **5etools' own fields:** a feat's ability increase, a species' languages, an item's bonus, charges and spells.
3. **Written by hand,** in [`internal/builder/effects`](../internal/builder/effects), a file for each book. A key is `Class/Feature`
   (a subclass's features go under its class), `Species/Trait`, `Feat/`, `Option/`, `Background/` or `Item/` and a name. These hold
   names and numbers only: **no book text may go in them.**

The build report's "Effects on a character sheet" lists features that give a proficiency in words that weren't understood, and
hand-written keys that name nothing. In the first case the entry has a `note`, so the sheet says so too.

A book pack built before packs held effects still works, with what can be read from its text. The sheet's Notes say to build it
again.
