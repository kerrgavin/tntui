-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Species/Dwarf (Kaladesh)
function character.choices(c)
  c:choose{what = "tool", count = 2, from = {"artisan's tools"}}
end

function character.sheet(c)
  c:part("Dwarven Toughness"):bonus("hp", c.level)
  c:grant{languages = {"Common", "Dwarvish"}}
  c:part("Dwarven Resilience"):advantage("saves", "against poison")
end
