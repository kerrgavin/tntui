# Scripts

An entry a character can have (a feature, feat, option, species, background or item) can carry Lua in its `script` field. It says
what the entry does to the sheet, and what happens in play. With a script, the entry's [effects](effects.md) don't count.

This is new: for now only a few features of the books have one, and the editor shows the field as a plain line of text.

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

## Hooks

| Function | When it runs |
| --- | --- |
| `character.choices(c)` | First: what the player picks |
| `character.scores(c)` | Then, to raise ability scores |
| `character.sheet(c)` | For the rest of the sheet |
| `character.attack(c, a)` | For each attack |
| `character.actions(c)` | Last: what the player can do, as lines in the tracker |
| `character.on.EVENT(c, e)` | When something happens in play |

The sheet is worked out again after every change, so nothing in the first five may count on being called once.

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
| Ask | `c:roll("2d6 + 3", why)`, `c:ask_number(text, most)`, `c:confirm(text)`, `c:pick(text, {…})` |
| Spend | `c:spend(use, n)`, `c:spend_slot(level)`, `c:spend_hit_die()` |
| Give back | `c:regain(use, n)`, `c:regain_slot(level)` |
| Hit points | `c:heal(n)`, `c:hurt(n)`, `c:set_hp(n)`, `c:give_temp_hp(n)` |
| Change | `c:turn_on(switch)`, `c:turn_off(switch)`, `c:add_condition(name)`, `c:remove_condition(name)`, `c:set_exhaustion(n)` |
| Remember | `c:remember("times", 2)`, read as `c.state.times`; `nil` forgets it |
| Say | `c:tell(text)` |

- `c:roll` asks the player what the dice came to.
- **All or nothing:** if a script fails, or the player leaves a question with esc, nothing it did counts.
- **It runs again from the top after each answer**, so what comes before a question must not depend on being run once.
  `math.random` gives the same numbers each time.
- `remember` keeps up to 16 numbers, true/false values or short texts for each entry, in the character's file.

## Limits

Scripts can't reach files, the network, the clock or other characters. A call that runs too long or takes too much memory is
stopped. A script that fails is left out, and the sheet's notes name it.
