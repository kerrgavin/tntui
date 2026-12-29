# Scripts

What a feature, feat, option, species, background or item does to a character is a small Lua script, in the entry's `script` field.
It says what the entry adds to the sheet, and what happens in play. The books' entries have them too, in their packs.

| An entry's script | Means |
| --- | --- |
| says something | This is what it does; its text isn't read |
| is only a comment | It does nothing the sheet can count |
| is left out | In homebrew, it's read from the text each time, as far as that's understood |

```lua
function character.sheet(c)
  c:use{name = "Lamplight", max = c.pb, reset = "long rest"}
  if not c.armor then c:bonus("ac", 1) end
end

function character.actions(c)
  c:action{name = "Flare", note = "1d8", from = "Lamplight", run = function()
    c:spend("Lamplight")
    c:give_temp_hp(c:roll("1d8"))
  end}
end

function character.on.zero_hp(c, e)
  if c.hp == 0 and c:left("Lamplight") > 0 then
    c:spend("Lamplight")
    c:set_hp(1)
  end
end
```

## What `c` is

`c` is the character who has the entry. The app calls your functions and hands it to them, so you never make it yourself: keep it in
the brackets on the `function` line.

- **A dot looks something up:** `c.level`, `c.pb`, `c.armor`. These can be read, not set.
- **A colon asks or does something:** `c:has("Rage")`, `c:bonus("ac", 1)`.

So this is "if they aren't wearing armor, they get +1 AC":

```lua
function character.sheet(c)
  if not c.armor then c:bonus("ac", 1) end
end
```

Some functions get a second thing: `a` is the attack being worked out, `s` the spell being cast, and `e` what just happened.

## Hooks

| Function | When it runs |
| --- | --- |
| `character.choices(c)` | First: what the player picks |
| `character.scores(c)` | Then, to raise ability scores |
| `character.sheet(c)` | For the rest of the sheet |
| `character.attack(c, a)` | For each attack |
| `character.spell(c, s)` | For each spell that's cast, to change what it rolls |
| `character.actions(c)` | Last: what the player can do, as lines in the tracker |
| `character.on.EVENT(c, e)` | When something happens in play |

The sheet is worked out again after every change, so nothing before the events may count on being called once.

## In your own packs

**In the editor,** the Script field says what's read from the text while it's empty.
- `Enter` edits it in place, `E` in your own editor. In place, lines are numbered and indented for you across the whole screen, and
  `Ctrl-g` lists the functions and calls there are (`↑`/`↓` scroll).
- `s` writes what's read from the text as a script, for you to check and change.
- `o` (`Ctrl-o` while editing) adds a ready-made piece: a bonus, limited uses, a switch, an action, and so on. What it does in a
  function the script has already goes at the end of that one.
- `t` (`Ctrl-t` while editing) tries it on one of your characters, saved or not, and lists what changes on the sheet, and what else
  does with its switches on. If they don't have the entry, it's as if they did; a choice they haven't made gets its first options.
  The character's file isn't touched, and actions and events aren't run.
- `x` clears it, so the text is read again.
- ⚠ marks a script that can't load; the entry isn't saved until it's fixed. `?` marks what goes wrong when it's tried on sample
  characters of several levels, which doesn't stop you saving. While editing, they're beside the line, and the cursor starts there.

**In YAML,** put it beside the entry's text, and `tntui-pack import` checks it:

```yaml
feat:
  - name: Lamplighter
    source: Brew
    entries: You can use shields, and light a lamp a few times a day.
    script: |
      function character.sheet(c)
        c:grant{armor = {"Shields"}}
        c:use{name = "Light a Lamp", max = math.max(1 + c.cha, 1), reset = "long rest"}
      end
```

**5etools homebrew** gets scripts when it's imported, as the books do.

**Somebody else's pack** may have scripts; `tntui-pack import` says how many. They can't get at your files or the network (see
[Limits](#limits)). `tntui -no-scripts` runs without any, the books' included, so sheets leave out what features do.

## What `c` knows

| | |
| --- | --- |
| `c.level` | The class's level for a class feature, the character's for the rest |
| `c.character_level`, `c.pb`, `c.rules` | The character's level, proficiency bonus, and `"2014"` or `"2024"` |
| `c.str` … `c.cha`, `c.scores.str` … | Ability modifiers, and the scores |
| `c.armor`, `c.shield`, `c.weapons` | `"light"`, `"medium"`, `"heavy"` or `false`; whether there's a shield; how many weapons are in use |
| `c:has("Rage")` | Whether the character has a feature |
| `c:chose("Bright")` | Whether that option was picked in this entry |
| `c:by_level{[1] = 2, [5] = 3}` | The value for the last of those levels that's reached |
| `c:column("Rages")`, `c:column_dice("Sneak Attack")` | A column of the class table, as a number or as dice |
| `c:part("Keen Sight")` | A trait of a species, or an option of a feature: `c:part("Keen Sight"):bonus(…)` puts its name on the sheet |

Abilities and armor aren't known yet in `character.choices` and `character.scores`.

## Choices

`c:choose{…}`, in `character.choices`, lets the player pick something:

| Field | |
| --- | --- |
| `what` | `option`, `skill`, `expertise`, `tool`, `language`, `save`, `mastery`, `weapon training`, `skill or tool`, `ability`, `ability and save`, `resistance`, `feat` or `cantrip` (one the character knows that deals damage) |
| `count` | How many: 1 if left out |
| `from` | Names, a type of tools (`"artisan's tools"`), or `"class"` for the class's skills. For a cantrip, the classes whose lists it can be on |
| `add`, `max` | For abilities: how much (1), and the highest score (20) |
| `change` | `"short rest"` (or a long one) or `"long rest"`: the player can change it then |

What's picked counts by itself, except an option or cantrip, which the rest of the script asks about:

```lua
function character.choices(c)
  c:choose{what = "option", from = {"Bright", "Dim"}, change = "long rest"}
end

function character.sheet(c)
  if c:chose("Bright") then
    c:part("Bright"):bonus("Perception", 1)
  end
end
```

**Instead of another.** `c:replace("Divine Strike")`, or a list, turns off the scripts of other features of the same class, for one
that stands in for them. After `c:choose`, `c:chose` says what was picked:

```lua
function character.choices(c)
  c:choose{what = "option", from = {"New Way", "Old Way"}}
  if c:chose("New Way") then
    c:replace("Old Trick")
  end
end
```

## Scores

In `character.scores`: `c:raise("str", 2)` or `c:raise({"str", "con"}, 1, 22)` adds to scores, up to 20 or the last number.
`c:set_score("str", 19)` makes one at least that.

## The sheet

In `character.sheet`:

| Call | What it does |
| --- | --- |
| `c:grant{…}` | Gives lists of `armor`, `weapons`, `tools`, `languages`, `skills`, `expertise`, `saves` (`"wis"`), `resist`, `senses` (`"darkvision 60 ft."`), `speeds`, `spells` (`"Light\|XPHB"`) |
| `c:bonus(to, n)` | Adds `n` to one number or a list of them: `ac`, `hp`, `initiative`, `speed`, `saves`, `passive-perception`, `spell-dc`, `spell-attack`, `cantrips`, `checks` (every skill, and initiative), `untrained` (skills without proficiency), or a skill by name |
| `c:armor_class(n)` | An armor class without armor. The best one counts |
| `c:advantage(on, only)`, `c:disadvantage(on, only)` | On `saves`, `checks`, `attacks`, `initiative`, `death saves`, `str checks`, `wis saves` or a skill, or a list. `only` says in words what limits it: `"against being charmed"` |
| `c:attack{…}` | Changes attacks: see below |
| `c:use{…}` | Limited uses: `name`, `max` and `reset` (`short rest`, `long rest`, `one per short rest`, `never` or `dawn`). With `dawn`, `back` is how many come back (`"1d6 + 1"`, `3`); all without it |
| `c:spend{…}` | A line for something, by `name`, that takes `cost` (1) of the limited use named in `from`. Left out for a character without that use. `from` can also be `spell slot` (`cost` is its lowest level), `pact slot` or `hit die` |
| `c:regain{…}` | A line for getting slots or uses back: see below |
| `c:switch(name)` | A switch for the tracker, and whether it's on |
| `c:dice(name, roll)` | What a feature rolls: `"2d6"`, `"1d8 + 3"`. Nothing if `roll` is `nil` |
| `c:note(text)` | Words for the sheet's Notes, about something it can't work out |

**Switches.** `if c:switch("Lamplight") then` is for what counts only while something is on. Turning it on spends what a `c:spend`
of the same name says, or else one of the limited use of that name. A rest turns everything off.

```lua
function character.sheet(c)
  c:use{name = "Lamplight", max = c.pb, reset = "long rest"}
  if c:switch("Lamplight") then
    c:bonus("ac", 1)
  end
end
```

**Speeds** are `"fly 60 ft."`, or `"climb"` alone for one as fast as walking. `"walk 35 ft."` is the least the walking speed can
be; `c:bonus("speed", 10)` adds to it.

**Attacks.** `c:attack` takes `hit` and `damage` to add, `dice` (extra damage dice), `use` (an ability to use if it's better),
`proficient = true`, `with = "str"` (only attacks made with that ability), `pick = true` (one weapon the player names) and
`weapons`. That's a list of alternatives, and the words of each must all fit: `melee`, `ranged`, `simple`, `martial`, `magic`,
`unarmed`, a property (`light`), a word of the weapon's name, `chosen` for the entry's own `weapon training`, or `this` for the
item itself. `not` turns the next one around: `weapons = {"simple melee", "not two-handed"}`.

For more than that, `character.attack(c, a)` runs for each attack: `a.name`, `a.unarmed`, `a:is("simple melee")` and
`a:add{hit = 1, damage = 2, dice = "1d4"}`.

**Spells.** `character.spell(c, s)` runs when a spell is cast, before its dice are rolled. `s` has `name`, `level` (cast at),
`spell_level` (0 for a cantrip), `school` (`"evocation"`), `slot` (whether it took one) and `heals`. `s:on_list("Cleric")` is
whether it's on a class's list, `s:given_by("War Domain")` whether that subclass, feat, species or option gives it, and `s:deals("fire")`, or a list of types, whether it does such damage. `s:add{…}` takes:

| Field | |
| --- | --- |
| `damage`, `healing` | A number to add to each roll of it |
| `dice`, `type` | Dice to add to the damage; `type` if they're of another type than the rest |
| `types` | Only for damage of these types |
| `highest` | `true` for healing dice to count as their highest, without rolling |
| `once` | `true` for one roll of each casting: the box adds it until it's been rolled |
| `name` | What to call it, if not the entry's name. Two features with the same one count once |

```lua
function character.spell(c, s)
  if s.spell_level == 0 and s:deals({"fire", "radiant"}) then
    s:add{damage = c.wis, types = {"fire", "radiant"}, once = true}
  end
end
```

**Giving back.** `c:regain` gives back `amount` (all, without one) of `what`: `spell slots`, `spell levels` (slots whose levels
add up to it), `pact slots`, `exhaustion`, or a limited use by name. `level` is the highest slot it gives, `new = true` makes
one beyond the usual, and `upto = true` means there are that many afterwards. It spends a use of its own `name`, if there is one,
and what `from` says: `spell slot` (of level `cost` or higher), `pact slot`, or `cost` of a limited use. With `on = "short rest"`
it happens by itself; `on = "initiative"` says so in the tracker.

```lua
function character.sheet(c)
  c:use{name = "Trim the Wick", max = 1, reset = "long rest"}
  c:regain{name = "Trim the Wick", what = "spell levels", amount = c.level // 2, level = 5}
end
```

**Charges** are a `use` with the item's name, and what takes some of them a `spend`. The tracker asks what the dice rolled at dawn.
A second item of the same kind gets charges of its own.

```lua
function character.sheet(c)
  c:use{name = "Wand of Lamps", max = 7, reset = "dawn", back = "1d6 + 1"}
  c:spend{name = "Light", from = "Wand of Lamps"}
  c:spend{name = "Daylight", from = "Wand of Lamps", cost = 3}
end
```

## Actions

`c:action{…}`, in `character.actions`, puts a line in the tracker: its `name`, a `note` beside it, and `run`, the function `Enter`
runs. `from` names the limited use it takes, so the line shows how many are left; `run` still has to spend it.

## Events

| Event | What `e` holds |
| --- | --- |
| `damage` | `amount`, `lost` (without what temporary hit points took), `hp` (what's left) |
| `zero_hp` | `amount`, `beyond` (the damage left over at 0); comes after `damage` |
| `heal` | `amount`, `hp` |
| `spend` | `name` (a limited use, or `spell slot`, `pact slot`, `hit die`), `amount`, and `level` for a slot |
| `cast` | `name`, `level` (cast at), `spell_level`, `school`, `concentration`, `slot` (whether it took one) |
| `condition`, `switch` | `name`, `on` |
| `level_up` | `level` |
| `short_rest`, `long_rest`, `dawn`, `initiative` | nothing |

- An event that spends something, or takes hit points, shows what it will do and waits for a yes. Anything else just happens.
- What a script does sets off no more events, so nothing can loop.
- What a rest brings back is part of the rest: it isn't a `heal` or `spend` of its own.

## In play

In actions and events `c` also has `hp`, `max_hp`, `temp_hp`, `ac`, `exhaustion`, `concentrating` (the spell, or false) and
`state`. Only events, and an action's `run`, can use what's under *Ask* and *Do*.

| | |
| --- | --- |
| Look | `c:left(use)`, `c:slots(level)`, `c:is_on(switch)`, `c:has_condition(name)` |
| Ask | `c:roll("2d6 + 3", why)`, `c:save("con", dc, why)` (whether the save was made), `c:ask_number(text, most)`, `c:confirm(text)`, `c:pick(text, {…})` |
| Spend | `c:spend(use, n)`, `c:spend_slot(level)`, `c:spend_hit_die()` |
| Give back | `c:regain(use, n)`, `c:regain_slot(level)` |
| Hit points | `c:heal(n)`, `c:hurt(n)`, `c:set_hp(n)`, `c:give_temp_hp(n)` |
| Change | `c:turn_on(switch)`, `c:turn_off(switch)`, `c:add_condition(name)`, `c:remove_condition(name)`, `c:set_exhaustion(n)` |
| Remember | `c:remember("times", 2)`, read as `c.state.times`; `nil` forgets it |
| Say | `c:tell(text)` |

- `c:roll` and `c:save` ask for the total: the player types it, or has it rolled with the character's bonuses.
  A save that a condition makes the character fail isn't asked for: `c:save` is `false`.
- **All or nothing:** if a script fails, or the player leaves a question with esc, nothing it did counts.
- **It runs again from the top after each answer**, so what comes before a question must not depend on being run once.
  `math.random` gives the same numbers each time.
- `remember` keeps up to 16 numbers, true/false values or short texts for each entry, in the character's file.

## Limits

Scripts can't reach files, the network, the clock or other characters. A call that runs too long or takes too much memory is
stopped. A script that fails is left out, and the sheet's notes name it.

A script can be up to 64 KB long. Of Lua's own functions there are the usual ones for text, tables and numbers; nothing that loads
code or reaches outside.

## Where the books' scripts come from

`tntui-pack build` makes them, from three places. For the same thing, a later one counts over an earlier:
1. **The text.** Books put simple proficiencies, options, limited uses and their costs, an item's charges, extra damage, advantage
   and speeds alike, and what a feature can be used again for (`internal/effect/extract`).
2. **5etools' own fields:** a feat's ability increase, a species' languages, an item's bonus, charges and spells.
3. **Written by hand,** in [`internal/builder/scripts`](../internal/builder/scripts), a file for each book. One of these is the
   entry's whole script. The line above it says whose it is: `--- Class/Feature` (a subclass's features go under its class),
   `--- Species/`, `Feat/`, `Option/`, `Background/` or `Item/` and a name; several such lines share a script. They hold names
   and numbers only: **no book text may go in them.**

The build report's "What entries do to a character" lists features that give a proficiency in words that weren't understood, and
handwritten scripts for nothing there is. In the first case the script has a note, so the sheet says so too.

**Older packs** held this as data, called effects. They still load: it's turned into scripts as they're read, and saving a homebrew
pack keeps them that way. For what's new in the books' own scripts, build the packs again.
