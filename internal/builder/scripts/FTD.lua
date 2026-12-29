-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Species/Dragonborn (Chromatic)
--- Species/Dragonborn (Chromatic; Black)
--- Species/Dragonborn (Chromatic; Blue)
--- Species/Dragonborn (Chromatic; Green)
--- Species/Dragonborn (Chromatic; Red)
--- Species/Dragonborn (Chromatic; White)
function character.choices(c)
  c:choose{what = "language"}
  c:choose{what = "resistance", from = {"acid", "lightning", "poison", "fire", "cold"}}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:grant{languages = {"Common"}}
  c:part("Chromatic Warding"):use{name = "Chromatic Warding", max = 1, reset = "long rest"}
end

--- Species/Dragonborn (Gem)
function character.choices(c)
  c:choose{what = "language"}
  c:choose{what = "resistance", from = {"force", "radiant", "psychic", "thunder", "necrotic"}}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:grant{languages = {"Common"}}
  c:part("Gem Flight"):use{name = "Gem Flight", max = 1, reset = "long rest"}
  if c:switch("Gem Flight") then
    c:part("Gem Flight"):grant{speeds = {"fly"}}
  end
end

--- Species/Dragonborn (Gem; Amethyst)
--- Species/Dragonborn (Gem; Crystal)
--- Species/Dragonborn (Gem; Emerald)
--- Species/Dragonborn (Gem; Sapphire)
--- Species/Dragonborn (Gem; Topaz)
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:grant{languages = {"Common"}}
  c:part("Gem Flight"):use{name = "Gem Flight", max = 1, reset = "long rest"}
  if c:switch("Gem Flight") then
    c:part("Gem Flight"):grant{speeds = {"fly"}}
  end
end

--- Species/Dragonborn (Metallic)
function character.choices(c)
  c:choose{what = "language"}
  c:choose{what = "resistance", from = {"fire", "lightning", "acid", "cold"}}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:grant{languages = {"Common"}}
  c:part("Metallic Breath Weapon"):use{name = "Metallic Breath Weapon", max = 1, reset = "long rest"}
end

--- Species/Dragonborn (Metallic; Brass)
--- Species/Dragonborn (Metallic; Bronze)
--- Species/Dragonborn (Metallic; Copper)
--- Species/Dragonborn (Metallic; Gold)
--- Species/Dragonborn (Metallic; Silver)
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:grant{languages = {"Common"}}
  c:part("Metallic Breath Weapon"):use{name = "Metallic Breath Weapon", max = 1, reset = "long rest"}
end
