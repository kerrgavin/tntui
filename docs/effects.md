# Effects

An effect is something a feature, feat, trait or invocation does to a character sheet, written as data. The sheet applies them all
the same way, and the builder shows the choices they offer. They come from two places:

1. **The feature's wording.** Books put simple proficiencies alike, so those are read from the text, as are the features
   that say to choose one of several options (`internal/character/wording.go`). What isn't understood in full is reported in the
   sheet's Notes, not guessed at.
2. **The table** in [`internal/effect/official.yaml`](../internal/effect/official.yaml), for the rest. It holds names and numbers
   only: no book text may go in it.

Homebrew packs can't hold effects yet. Their wording is read like any other.

## The table

```yaml
Warlock/Hex Warrior:
  - grant: {armor: [Medium armor, Shields], weapons: [Martial weapons]}
  - attack: {weapons: [not two-handed], pick: true, use: cha}
Feat/Alert|2014:
  - bonus: {initiative: 5}
```

A key is `Class/Feature`, or `Species/`, `Feat/` or `Option/` (invocations, fighting styles, maneuvers). `*/Feature` is any class's.
`|2014` or `|2024` after it limits it to books of those rules. An entry covers the whole feature, so its wording isn't read;
`[]` means there's nothing to do. A subclass's features go under its class.

Each effect does one of these:

| Effect | Fields |
| --- | --- |
| `grant` | Proficiencies: `armor`, `weapons`, `tools`, `languages`, `skills`, `saves` (`wis`) |
| `choose` | `what`: `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training` or `skill or tool`; `count` (1 if left out); `from`: names, a type of tools, or `class` for the class's skills |
| `attack` | `weapons` it covers (any, if left out); `pick: true` for one the player names; `use`: an ability to use if it's better; `proficient: true`; `hit` and `damage` to add |
| `bonus` | Adds to `ac`, `hp`, `initiative`, `speed`, `saves`, `passive-perception`, `spell-dc`, `spell-attack`, `cantrips`, `untrained` (skills without proficiency), or a skill by name |
| `armor-class` | The armor class without armor. The best one counts |
| `use` | Limited uses: `name`, `max` and `reset` (`short rest`, `long rest`, `one per short rest`, `never`) |

and can be limited by `from: 5`, the class level it starts at, and `when`, a list that must all hold: `armor`, `no armor`,
`no heavy armor`, `no shield`, `one weapon`, `feature NAME`.

- **`weapons`** is a list of alternatives. The words of each must all fit: `melee`, `ranged`, `simple`, `martial`, `magic`, `unarmed`, a
  property (`light`), a word of the weapon's name, or `chosen` for the feature's own `weapon training`. `not` turns the next one around.
- **Amounts** are arithmetic on numbers, `level` (of the class; the character's for feats and species), `pb` and abilities
  (`str` … `cha`), with `min` for the least: `1 + cha min 1`. `table NAME` is a column of the class table, and `{2: 1, 17: 2}` changes at
  those levels.

A mistake in the table fails the tests, and so does a key that names no feature of the books in `packs/`.

**Conditions and amounts are kept this simple on purpose.** What needs logic beyond them should come from a script that returns
the same effects, not from more syntax here.
