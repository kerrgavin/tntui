-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Demon Hunter/Deft Explorer
function character.choices(c)
  c:part("Expertise"):choose{what = "expertise", count = 2}
end

--- Rogue/Rakish Audacity
function character.sheet(c)
  c:bonus("initiative", c.cha)
end

--- Rogue/Swashbuckler
function character.sheet(c)
  c:part("Rakish Audacity"):bonus("initiative", c.cha)
end
