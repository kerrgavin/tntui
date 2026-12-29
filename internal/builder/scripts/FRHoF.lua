-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Cleric/Blessings of Knowledge
function character.choices(c)
  c:choose{what = "tool", from = {"artisan's tools"}}
  c:choose{what = "skill", count = 2, from = {"Arcana", "History", "Nature", "Religion"}}
  c:choose{what = "expertise", count = 2}
end

--- Cleric/Knowledge Domain
function character.choices(c)
  c:part("Blessings of Knowledge"):choose{what = "tool", from = {"artisan's tools"}}
  c:part("Blessings of Knowledge"):choose{what = "skill", count = 2, from = {"Arcana", "History", "Nature", "Religion"}}
  c:part("Blessings of Knowledge"):choose{what = "expertise", count = 2}
end

function character.sheet(c)
  c:part("Mind Magic"):spend{name = "Mind Magic", from = "Channel Divinity"}
end
