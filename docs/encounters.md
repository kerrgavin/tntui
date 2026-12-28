# Encounters and treasure

Prepare an encounter with every stat block it needs on one screen, and look up what you rolled on an encounter or
treasure table. The app is a reference: initiative and hit points stay at your table.

- [Encounters](#encounters) are your own.
- [Encounter tables](#encounter-tables) and [loot tables](#loot-tables) come from the books, or are your own. The SRD has
  none, so with only the packs that come with the app these two screens start out empty.

Your own are kept in a [homebrew pack](homebrew.md): `:new pack` makes one.

## Encounters

`:encounters` holds the encounters you've prepared, each with every stat block it needs on one screen.
- **Make one** with `:new encounter`, in a homebrew pack. Adding a creature (`Enter` on "Creatures", then `o`)
  opens a search of every loaded monster; then give it a count (`11`, or dice: `2d6+3`) and a note.
  `v` on a creature switches between its printings.
- **XP and difficulty** are worked out as you type, by the 2014 or 2024 rules. An encounter follows its
  pack's rules unless you choose others. Pick a difficulty to use yours instead: it shows as "Low
  (yours; calculated High)", and `x` goes back to the calculated one. Counts that are dice use their average.
- **Location** groups the list: `Chapter 2 / Goblin Caves`. The places you've used are offered again.

### Running one

Press `Enter` on it. The stat block beside the notes is the highlighted creature's: `j`/`k` move
between them, and past the last one scroll the setup, tactics and treasure. `Enter` moves to the stat block
to scroll it. `r` rolls for the highlighted creature (see [Rolling for a creature](navigation.md#rolling-for-a-creature)).
From either pane `n` / `N` show the next / previous creature, around the ends, `v` shows another printing, and `Esc` goes back one pane.
`Ctrl-e` edits the encounter.

### Filling one while you browse

- **From `:monsters`,** `a` adds the monster shown. The first time, it asks which encounter; type a name to make a
  new one. After that `a` goes straight there until you quit (again for one more), and `A` asks again.
- **From `:tables`,** `a` makes an encounter from the row: its creatures and counts, the table's rules and
  lowest level, and its text as the setup. Dice stay dice (`3d6`), for you to replace with what you rolled.
  "Hobgoblins or orcs" brings both, for you to remove one. Where the text gives no number, the count says so.
- **From `:loot` and `:items`,** `a` adds to the encounter's treasure notes: in `:loot` the row you rolled,
  or on the cards the item shown; in `:items` the item. It goes to the same encounter as monsters do, and
  `A` asks again.

**Treasure to roll:** an encounter's card has a "Loot tables" line: individual treasure and the hoard for
its highest challenge rating, in its rules, and the magic item themes of its 2024 creatures. A 2024
monster's stat block ends with its treasure, as the Monster Manual gives it: "Arcana" opens the Arcana
tables, "Individual" the individual treasure table for its challenge, and "Any" lists the four themes.

## Encounter tables

`:tables` holds the books' random encounter tables (Xanathar's, the DMG, Sigil, the Forgotten Realms
and more). Type what you rolled, or let the app roll; it finds the row and shows the stat block of every creature in it, once per
kind of creature.
1. Pick a table. `/forest level:5` finds the forest table for level 5 characters.
2. `Enter` moves to the table. **Type the number you rolled** (`8`, `73`, or `00` for 100) and the row
   holding it is chosen. A pause of two seconds, or `r`, starts a new roll. `r` then `Enter` rolls the table's dice. `j`/`k` also move.
3. The stat blocks are beside it. `n` / `N` goes to the next / previous creature, and `Enter` moves
   there to scroll and follow links. `Esc` goes back one pane, or, on a table you reached by a link,
   back to where the link was. `R` rolls for the creature shown; `r` is for the table itself.

As in `:classes`, two columns show at a time and slide as you go deeper.

Each creature is the printing the table names, so a 2014 table shows 2014 monsters, even from a book
you've turned off. `v` switches the creature to another printing; in the list, `v` is for the table.
On the table the digits are rolls, so use `Tab` or `Esc` rather than a pane's number to leave it.

**Your own tables** are made with `:new table`, in a homebrew pack; use one pack per third-party book. `Ctrl-e`
on a book's table makes your version of it, and `:copy` a new one from it.
- **Add rows one at a time,** like a monster's actions. `Enter` on "Rows" adds the first, `o` the next. Each has:
  - **Roll:** `1-5`, or just `8`. The next free roll is filled in, so after a row for 1–5, typing `-10` makes 6–10.
  - **Result:** what happens, `1d4 giant boars`. `Enter` after the roll goes straight to it.
- **Monsters and dice are linked for you,** plurals too, in the printing for the table's rules. The preview lists
  every monster linked, with its book. Put a `\` before a word to keep it as text: `on \guard`.
- `dd` deletes a row, `J` / `K` moves it, and `{` / `}` skips from one to the next (in every list in the editor).
- **What looks wrong** is pointed out on its row: names that match no monster, with the closest one
  ("gobblins (Goblin?)"), and rolls in two rows. "Rows" lists the rolls with none. You can save anyway.
- A monster you add to a pack later is linked when you next edit the table.
- **Optional:** paste a whole table from a PDF or website with the cursor on "Rows", and it's split into rows
  for you. `E` there opens them all in `$EDITOR`, a row per line.

## Loot tables

`:loot` holds the books' treasure tables: hoards and individual treasure by challenge rating (2014 and
2024 DMG), the magic item tables (2014 A–I; 2024 by theme and rarity, "Arcana - Rare"), gems and art
objects by value, Fizban's dragon hoards, and the trinket tables. It works like `:tables`:
1. Pick a table. The list runs hoards first, then individual treasure, magic items, gems, art objects,
   trinkets; `/table b` or `/hoard cr:7` finds one.
2. `Enter`, then **type the number you rolled,** or `r` then `Enter` to roll it. A hoard starts with what comes every time (its
   coins), then its rows.
3. The card of every item in the row is beside it, under a bar with its name, and so is every table
   the row sends you to; `n` / `N` moves between them, `v` shows another printing. A table with nothing
   to look up, such as trinkets, shows alone.
- **A row that sends you to another table** ("roll 1d6 times on [Magic Item Table A]") links it: `Enter`
  into the row, `]` to the link, `Enter`, and that table is ready for the next roll. `Esc` comes back to the
  hoard, on the same row.
- **"Found On:"** on an item's card opens the table with the item's row chosen.
- `a` adds the row (or, on the cards, the item) to an encounter's treasure; see Encounters.
- The 2014 and 2024 versions of a table are one entry, as monsters are: `v` in the list swaps them, `e`
  switches the edition.

**Your own loot tables** are made with `:new loot`, in a homebrew pack. They're entered as encounter tables are
(above): `Enter` on "Rows" adds a row, its roll is filled in, and you can paste a whole table or edit it in
`$EDITOR` with `E`. `Ctrl-e` on a book's table makes your version of it, which then takes the book's place in
`:loot` and in links, and `:copy` starts a new table from it.
- **Items, loot tables and dice are linked for you:** "1d4 potions of healing", "a +1 longsword", "roll twice on
  Table B", "2d6 x 10 gp". The preview lists what's linked, with its book.
- **Ordinary words** that are also an item's name are linked only where they look like the item: "a rope", but not
  "a book of poems". Put a `\` before a word to keep it as text: `a \map`.
- **A misspelt item** is pointed out with the closest name: "cloak of protecton (Cloak of Protection?)".
- **Every time** is for what comes with every roll, a line each, such as a hoard's coins. A table can be just that.
- Group, challenge and level are for finding it in `:loot`; leave them if they don't matter.
