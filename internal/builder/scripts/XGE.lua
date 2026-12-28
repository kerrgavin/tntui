-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Barbarian/Raging Storm
--- Barbarian/Storm Soul
-- Nothing the sheet counts.

--- Cleric/Potent Spellcasting
function character.spell(c, s)
  if s.spell_level == 0 and s:on_list("Cleric") then
    s:add{damage = math.max(c.wis, 0)}
  end
end

--- Fighter/Ever-Ready Shot
function character.sheet(c)
  c:regain{name = "Ever-Ready Shot", what = "Arcane Shot", amount = 1, upto = true, on = "initiative"}
end

--- Fighter/Tireless Spirit
function character.sheet(c)
  c:regain{name = "Tireless Spirit", what = "Fighting Spirit", amount = 1, upto = true, on = "initiative"}
end

--- Monk/Path of the Kensei
--- Monk/Way of the Kensei
function character.choices(c)
  c:part("Kensei Weapons"):choose{what = "weapon training", count = c:by_level{[3] = 2, [6] = 3, [11] = 4, [17] = 5} or 0}
  c:part("Way of the Brush"):choose{what = "tool", from = {"Calligrapher's Supplies", "Painter's Supplies"}}
end

function character.sheet(c)
  if not c.armor and not c.shield then
    c:part("Kensei Weapons"):attack{weapons = {"chosen"}, use = "dex"}
  end
end

--- Paladin/Oath of Conquest
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Conquering Presence"):spend{name = "Conquering Presence", from = "Channel Divinity"}
  c:part("Guided Strike"):spend{name = "Guided Strike", from = "Channel Divinity"}
end

--- Paladin/Oath of Redemption
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Emissary of Peace"):spend{name = "Emissary of Peace", from = "Channel Divinity"}
  c:part("Rebuke the Violent"):spend{name = "Rebuke the Violent", from = "Channel Divinity"}
end

--- Paladin: Conquest/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Conquering Presence"):spend{name = "Conquering Presence", from = "Channel Divinity"}
  c:part("Guided Strike"):spend{name = "Guided Strike", from = "Channel Divinity"}
end

--- Paladin: Redemption/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Emissary of Peace"):spend{name = "Emissary of Peace", from = "Channel Divinity"}
  c:part("Rebuke the Violent"):spend{name = "Rebuke the Violent", from = "Channel Divinity"}
end

--- Ranger/Dread Ambusher
function character.sheet(c)
  c:bonus("initiative", c.wis)
end

--- Ranger/Gloom Stalker
function character.sheet(c)
  c:part("Dread Ambusher"):bonus("initiative", c.wis)
end

--- Rogue/Rakish Audacity
function character.sheet(c)
  c:bonus("initiative", c.cha)
end

--- Rogue/Swashbuckler
function character.sheet(c)
  c:part("Rakish Audacity"):bonus("initiative", c.cha)
end

--- Warlock/Hex Warrior
function character.sheet(c)
  c:grant{armor = {"Medium armor", "Shields"}, weapons = {"Martial weapons"}}
  c:attack{weapons = {"not two-handed"}, pick = true, use = "cha"}
end

--- Warlock/Hexblade's Curse
function character.sheet(c)
  c:use{name = "Hexblade's Curse", max = 1, reset = "short rest"}
  if c:switch("Hexblade's Curse") then
    c:attack{damage = c.pb}
  end
end

--- Warlock/Radiant Soul
function character.sheet(c)
  c:grant{resist = {"radiant"}}
end

function character.spell(c, s)
  s:add{damage = math.max(c.cha, 0), types = {"radiant", "fire"}, once = true}
end

--- Warlock/The Hexblade
function character.sheet(c)
  c:part("Hexblade's Curse"):use{name = "Hexblade's Curse", max = 1, reset = "short rest"}
  if c:switch("Hexblade's Curse") then
    c:part("Hexblade's Curse"):attack{damage = c.pb}
  end
  c:part("Hex Warrior"):grant{armor = {"Medium armor", "Shields"}, weapons = {"Martial weapons"}}
  c:part("Hex Warrior"):attack{weapons = {"not two-handed"}, pick = true, use = "cha"}
end
