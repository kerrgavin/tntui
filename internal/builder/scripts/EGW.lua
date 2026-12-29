-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Species/Dragonborn (Draconblood)
--- Species/Dragonborn (Draconblood; Black)
--- Species/Dragonborn (Draconblood; Blue)
--- Species/Dragonborn (Draconblood; Brass)
--- Species/Dragonborn (Draconblood; Bronze)
--- Species/Dragonborn (Draconblood; Copper)
--- Species/Dragonborn (Draconblood; Gold)
--- Species/Dragonborn (Draconblood; Green)
--- Species/Dragonborn (Draconblood; Red)
--- Species/Dragonborn (Draconblood; Silver)
--- Species/Dragonborn (Draconblood; White)
function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = 1, reset = "short rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "2d6", [6] = "3d6", [11] = "4d6", [16] = "5d6"})
  c:grant{languages = {"Common", "Draconic"}}
  c:part("Forceful Presence"):use{name = "Forceful Presence", max = 1, reset = "short rest"}
end

--- Species/Dragonborn (Ravenite)
--- Species/Dragonborn (Ravenite; Black)
--- Species/Dragonborn (Ravenite; Blue)
--- Species/Dragonborn (Ravenite; Brass)
--- Species/Dragonborn (Ravenite; Bronze)
--- Species/Dragonborn (Ravenite; Copper)
--- Species/Dragonborn (Ravenite; Gold)
--- Species/Dragonborn (Ravenite; Green)
--- Species/Dragonborn (Ravenite; Red)
--- Species/Dragonborn (Ravenite; Silver)
--- Species/Dragonborn (Ravenite; White)
function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = 1, reset = "short rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "2d6", [6] = "3d6", [11] = "4d6", [16] = "5d6"})
  c:grant{languages = {"Common", "Draconic"}}
  c:part("Vengeful Assault"):use{name = "Vengeful Assault", max = 1, reset = "short rest"}
end
