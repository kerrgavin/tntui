-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Artificer/Alchemical Savant
-- One roll, of damage or of healing: no spell has both.
function character.spell(c, s)
  local n = math.max(c.int, 1)
  s:add{damage = n, healing = n, types = {"acid", "fire", "necrotic", "poison"}, once = true}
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
end

--- Cleric/Blessed Strikes
-- Stands in for what the domain has at this level, if the player takes it.
function character.choices(c)
  c:choose{what = "option", from = {"Blessed Strikes", "The domain's own"}}
  if c:chose("Blessed Strikes") then
    c:replace{"Divine Strike", "Potent Spellcasting"}
  end
end

function character.sheet(c)
  if c:chose("Blessed Strikes") then
    c:dice("Blessed Strikes", "1d8")
  end
end

function character.spell(c, s)
  if c:chose("Blessed Strikes") and s.spell_level == 0 then
    s:add{dice = "1d8", type = "radiant", once = true}
  end
end

--- Cleric/Potent Spellcasting
function character.spell(c, s)
  if s.spell_level == 0 and s:on_list("Cleric") then
    s:add{damage = math.max(c.wis, 0)}
  end
end

--- Druid/Circle of Spores
function character.sheet(c)
  c:part("Symbiotic Entity"):spend{name = "Symbiotic Entity", from = "Wild Shape"}
  if c:switch("Symbiotic Entity") then
    c:part("Symbiotic Entity"):attack{weapons = {"melee"}, dice = "1d6"}
  end
end

--- Druid/Symbiotic Entity
function character.sheet(c)
  c:spend{name = "Symbiotic Entity", from = "Wild Shape"}
  if c:switch("Symbiotic Entity") then
    c:attack{weapons = {"melee"}, dice = "1d6"}
  end
end

--- Expert Sidekick/Expertise
function character.choices(c)
  c:choose{what = "expertise", count = 2}
end

--- Fighter/Giant's Might
function character.sheet(c)
  c:use{name = "Giant's Might", max = c.pb, reset = "long rest"}
  c:dice("Giant's Might", c:by_level{[1] = "1d6", [10] = "1d8", [18] = "1d10"})
end

--- Fighter/Psi Warrior
function character.sheet(c)
  c:part("Psionic Power"):use{name = "Psionic Energy Dice", max = 2 * c.pb, reset = "long rest"}
  c:part("Psionic Power"):dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:part("Psionic Power"):use{name = "Recover Psionic Die", max = 1, reset = "short rest"}
  c:part("Psionic Power"):regain{name = "Recover Psionic Die", what = "Psionic Energy Dice", amount = 1}
  c:part("Psionic Power"):spend{name = "Protective Field", from = "Psionic Energy Dice"}
  c:part("Psionic Power"):spend{name = "Psionic Strike", from = "Psionic Energy Dice"}
end

--- Fighter/Psionic Power
function character.sheet(c)
  c:use{name = "Psionic Energy Dice", max = 2 * c.pb, reset = "long rest"}
  c:dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:use{name = "Recover Psionic Die", max = 1, reset = "short rest"}
  c:regain{name = "Recover Psionic Die", what = "Psionic Energy Dice", amount = 1}
  c:spend{name = "Protective Field", from = "Psionic Energy Dice"}
  c:spend{name = "Psionic Strike", from = "Psionic Energy Dice"}
end

--- Fighter/Rune Knight
function character.sheet(c)
  c:part("Giant's Might"):use{name = "Giant's Might", max = c.pb, reset = "long rest"}
  c:part("Giant's Might"):dice("Giant's Might", c:by_level{[1] = "1d6", [10] = "1d8", [18] = "1d10"})
  c:part("Bonus Proficiencies"):grant{languages = {"Giant"}}
  c:part("Bonus Proficiencies"):grant{tools = {"Smith's Tools"}}
end

--- Paladin/Oath of Glory
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Peerless Athlete"):spend{name = "Peerless Athlete", from = "Channel Divinity"}
  c:part("Inspiring Smite"):spend{name = "Inspiring Smite", from = "Channel Divinity"}
end

--- Paladin/Oath of the Watchers
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Watcher's Will"):spend{name = "Watcher's Will", from = "Channel Divinity"}
  c:part("Abjure the Extraplanar"):spend{name = "Abjure the Extraplanar", from = "Channel Divinity"}
end

--- Paladin: Glory/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Peerless Athlete"):spend{name = "Peerless Athlete", from = "Channel Divinity"}
  c:part("Inspiring Smite"):spend{name = "Inspiring Smite", from = "Channel Divinity"}
end

--- Paladin: Watchers/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Watcher's Will"):spend{name = "Watcher's Will", from = "Channel Divinity"}
  c:part("Abjure the Extraplanar"):spend{name = "Abjure the Extraplanar", from = "Channel Divinity"}
end

--- Rogue/Phantom
function character.choices(c)
  c:part("Whispers of the Dead"):choose{what = "skill or tool", change = "short rest"}
end

function character.sheet(c)
  c:part("Wails from the Grave"):use{name = "Wails from the Grave", max = c.pb, reset = "long rest"}
end

--- Rogue/Psionic Power
function character.sheet(c)
  c:use{name = "Psionic Energy Dice", max = 2 * c.pb, reset = "long rest"}
  c:dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:use{name = "Recover Psionic Die", max = 1, reset = "short rest"}
  c:regain{name = "Recover Psionic Die", what = "Psionic Energy Dice", amount = 1}
  c:spend{name = "Psi-Bolstered Knack", from = "Psionic Energy Dice"}
  c:spend{name = "Psychic Whispers", from = "Psionic Energy Dice"}
end

--- Rogue/Soulknife
function character.sheet(c)
  c:part("Psionic Power"):use{name = "Psionic Energy Dice", max = 2 * c.pb, reset = "long rest"}
  c:part("Psionic Power"):dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:part("Psionic Power"):use{name = "Recover Psionic Die", max = 1, reset = "short rest"}
  c:part("Psionic Power"):regain{name = "Recover Psionic Die", what = "Psionic Energy Dice", amount = 1}
  c:part("Psionic Power"):spend{name = "Psi-Bolstered Knack", from = "Psionic Energy Dice"}
  c:part("Psionic Power"):spend{name = "Psychic Whispers", from = "Psionic Energy Dice"}
end

--- Rogue/Whispers of the Dead
function character.choices(c)
  c:choose{what = "skill or tool", change = "short rest"}
end

--- Wizard/Bladesinging
function character.choices(c)
  c:part("Training in War and Song (Bladesinging)"):choose{what = "weapon training"}
end

function character.sheet(c)
  c:part("Training in War and Song (Bladesinging)"):grant{armor = {"Light armor"}, skills = {"Performance"}}
  c:part("Bladesong"):use{name = "Bladesong", max = c.pb, reset = "long rest"}
  if c:switch("Bladesong") and not c.shield then
    c:part("Bladesong"):bonus("ac", math.max(c.int, 1))
    c:part("Bladesong"):bonus("speed", 10)
    c:part("Bladesong"):advantage("Acrobatics")
  end
end

--- Wizard/Bladesong
function character.sheet(c)
  c:use{name = "Bladesong", max = c.pb, reset = "long rest"}
  if c:switch("Bladesong") and not c.shield then
    c:bonus("ac", math.max(c.int, 1))
    c:bonus("speed", 10)
    c:advantage("Acrobatics")
  end
end

--- Wizard/Training in War and Song (Bladesinging)
function character.choices(c)
  c:choose{what = "weapon training"}
end

function character.sheet(c)
  c:grant{armor = {"Light armor"}, skills = {"Performance"}}
end
