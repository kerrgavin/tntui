-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Artificer/Alchemical Savant
-- One roll, of damage or of healing: no spell has both.
function character.spell(c, s)
  local n = math.max(c.int, 1)
  s:add{damage = n, healing = n, types = {"acid", "fire", "poison"}, once = true}
end

--- Artificer/Arcane Firearm
function character.spell(c, s)
  if s:on_list("Artificer") then
    s:add{dice = "1d8", once = true}
  end
end

--- Artificer/Battle Ready
function character.sheet(c)
  c:grant{weapons = {"Martial weapons"}}
  c:attack{weapons = {"magic"}, use = "int"}
end

--- Artificer/Battle Smith
function character.sheet(c)
  c:part("Battle Ready"):grant{weapons = {"Martial weapons"}}
  c:part("Battle Ready"):attack{weapons = {"magic"}, use = "int"}
  c:part("Tool Proficiency"):grant{tools = {"Smith's Tools"}}
  c:part("Restoring or Replacing the Defender"):spend{name = "Restoring or Replacing the Defender", from = "spell slot"}
end

--- Artificer/Guided Precision
-- One damage roll. Hits on what Faerie Fire lights up are the player's to add.
function character.sheet(c)
  c:note(math.max(c.int, 0) .. " more damage once a turn when hitting a target of Faerie Fire. Esc at a save to keep Faerie Fire up: damage doesn't end it")
end

function character.spell(c, s)
  if s:given_by("Cartographer") then
    s:add{damage = math.max(c.int, 0), once = true}
  end
end
