-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Species/Aasimar
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Healing Hands"):use{name = "Healing Hands", max = 1, reset = "long rest"}
  c:part("Healing Hands"):dice("Healing Hands", c.pb .. "d4")
  c:grant{languages = {"Common"}}
  c:grant{spells = {"light|PHB"}}
  c:part("Celestial Revelation"):use{name = "Celestial Revelation", max = 1, reset = "long rest"}
end

--- Species/Aasimar; Necrotic Shroud
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Healing Hands"):use{name = "Healing Hands", max = 1, reset = "long rest"}
  c:part("Healing Hands"):dice("Healing Hands", c.pb .. "d4")
  c:grant{languages = {"Common"}}
  c:grant{spells = {"light|PHB"}}
  c:part("Celestial Revelation (Necrotic Shroud)"):use{name = "Celestial Revelation (Necrotic Shroud)", max = 1, reset = "long rest"}
end

--- Species/Aasimar; Radiant Consumption
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Healing Hands"):use{name = "Healing Hands", max = 1, reset = "long rest"}
  c:part("Healing Hands"):dice("Healing Hands", c.pb .. "d4")
  c:grant{languages = {"Common"}}
  c:grant{spells = {"light|PHB"}}
  c:part("Celestial Revelation (Radiant Consumption)"):use{name = "Celestial Revelation (Radiant Consumption)", max = 1, reset = "long rest"}
end

--- Species/Aasimar; Radiant Soul
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:part("Healing Hands"):use{name = "Healing Hands", max = 1, reset = "long rest"}
  c:part("Healing Hands"):dice("Healing Hands", c.pb .. "d4")
  c:grant{languages = {"Common"}}
  c:grant{spells = {"light|PHB"}}
  c:part("Celestial Revelation (Radiant Soul)"):use{name = "Celestial Revelation (Radiant Soul)", max = 1, reset = "long rest"}
end

--- Species/Orc
function character.choices(c)
  c:choose{what = "language"}
end

function character.sheet(c)
  c:grant{languages = {"Common"}}
  c:part("Adrenaline Rush"):use{name = "Adrenaline Rush", max = c.pb, reset = "long rest"}
  c:part("Relentless Endurance"):use{name = "Relentless Endurance", max = 1, reset = "long rest"}
end
-- Relentless Endurance: 1 hit point in place of 0.
function character.on.zero_hp(c, e)
  if c.hp == 0 and e.beyond < c.max_hp and c:left("Relentless Endurance") > 0 then
    c:spend("Relentless Endurance")
    c:set_hp(1)
  end
end
