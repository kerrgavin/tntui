-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Rogue/Phantom
function character.choices(c)
  c:part("Whispers of the Dead"):choose{what = "skill or tool", change = "short rest"}
end

function character.sheet(c)
  c:part("Wails from the Grave"):use{name = "Wails from the Grave", max = math.max(c.dex, 1), reset = "long rest"}
end

--- Rogue/Whispers of the Dead
function character.choices(c)
  c:choose{what = "skill or tool", change = "short rest"}
end
