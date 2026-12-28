-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Barbarian/Fast Movement
function character.sheet(c)
  if c.armor ~= "heavy" then
    c:bonus("speed", 10)
  end
end

--- Barbarian/Rage
function character.sheet(c)
  c:spend{name = "Rage", from = "Rages"}
  if c:switch("Rage") and c.armor ~= "heavy" then
    c:grant{resist = {"bludgeoning", "piercing", "slashing"}}
    c:attack{weapons = {"melee", "unarmed"}, damage = c:column("Rage Damage"), with = "str"}
    c:advantage({"str checks", "str saves"})
  end
end

--- Barbarian/Relentless Rage
-- At 0 hit points while raging, a save that gets harder each time.
function character.on.zero_hp(c, e)
  if c.hp > 0 or not c:is_on("Rage") or e.beyond >= c.max_hp then return end
  local dc = 10 + 5 * (c.state.times or 0)
  c:remember("times", (c.state.times or 0) + 1)
  if c:save("con", dc) then
    c:set_hp(1)
  end
end
function character.on.short_rest(c) c:remember("times", nil) end
function character.on.long_rest(c) c:remember("times", nil) end

--- Barbarian/Unarmored Defense
function character.sheet(c)
  c:armor_class(10 + c.dex + c.con)
end

--- Bard/Bardic Inspiration
function character.sheet(c)
  c:use{name = "Bardic Inspiration", max = math.max(c.cha, 1), reset = "long rest"}
  if c.level >= 5 then
    c:use{name = "Bardic Inspiration", max = math.max(c.cha, 1), reset = "short rest"}
  end
  c:dice("Bardic Inspiration", c:by_level{[1] = "1d6", [5] = "1d8", [10] = "1d10", [15] = "1d12"})
end

--- Bard/Expertise
--- Rogue/Expertise
function character.choices(c)
  c:choose{what = "expertise", count = 2}
end

--- Bard/Jack of All Trades
function character.sheet(c)
  c:bonus({"untrained", "initiative"}, c.pb // 2)
end

--- Bard/Superior Inspiration
function character.sheet(c)
  c:regain{name = "Superior Inspiration", what = "Bardic Inspiration", amount = 1, upto = true, on = "initiative"}
end

--- Cleric/Blessings of Knowledge
function character.choices(c)
  c:choose{what = "language", count = 2}
  c:choose{what = "skill", count = 2, from = {"Arcana", "History", "Nature", "Religion"}}
  c:choose{what = "expertise", count = 2}
end

--- Cleric/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = c:by_level{[2] = 1, [6] = 2, [18] = 3} or 0, reset = "short rest"}
end

--- Cleric/Disciple of Life
function character.spell(c, s)
  if s.spell_level > 0 then
    s:add{name = "Disciple of Life", healing = 2 + s.level}
  end
end

--- Cleric/Divine Strike
function character.sheet(c)
  c:dice("Divine Strike", c:by_level{[8] = "1d8", [14] = "2d8"})
end

--- Cleric/Knowledge Domain
function character.choices(c)
  c:part("Blessings of Knowledge"):choose{what = "language", count = 2}
  c:part("Blessings of Knowledge"):choose{what = "skill", count = 2, from = {"Arcana", "History", "Nature", "Religion"}}
  c:part("Blessings of Knowledge"):choose{what = "expertise", count = 2}
end

--- Cleric/Life Domain
function character.sheet(c)
  c:part("Bonus Proficiency"):grant{armor = {"Heavy armor"}}
end

function character.spell(c, s)
  if s.spell_level > 0 then
    s:add{name = "Disciple of Life", healing = 2 + s.level}
  end
end

--- Cleric/Potent Spellcasting
function character.spell(c, s)
  if s.spell_level == 0 and s:on_list("Cleric") then
    s:add{damage = math.max(c.wis, 0)}
  end
end

--- Cleric/Supreme Healing
function character.spell(c, s)
  s:add{highest = true}
end

--- Druid/Circle of the Land
function character.sheet(c)
  c:part("Natural Recovery"):use{name = "Natural Recovery", max = 1, reset = "long rest"}
  c:part("Natural Recovery"):regain{name = "Natural Recovery", what = "spell levels", amount = c.level - c.level // 2, level = 5}
end

--- Druid/Natural Recovery
function character.sheet(c)
  c:use{name = "Natural Recovery", max = 1, reset = "long rest"}
  c:regain{name = "Natural Recovery", what = "spell levels", amount = c.level - c.level // 2, level = 5}
end

--- Druid/Wild Shape
function character.sheet(c)
  c:use{name = "Wild Shape", max = 2, reset = "short rest"}
end

--- Feat/Alert
function character.sheet(c)
  c:bonus("initiative", 5)
end

--- Feat/Lucky
function character.sheet(c)
  c:use{name = "Luck Points", max = 3, reset = "long rest"}
end

--- Feat/Mobile
function character.sheet(c)
  c:bonus("speed", 10)
end

--- Feat/Observant
function character.choices(c)
  c:choose{what = "ability", from = {"int", "wis"}}
end

function character.sheet(c)
  c:bonus("passive-perception", 5)
end

--- Feat/Resilient
function character.choices(c)
  c:choose{what = "ability and save"}
end

--- Feat/Tough
function character.sheet(c)
  c:bonus("hp", 2 * c.level)
end

--- Feat/Weapon Master
function character.choices(c)
  c:choose{what = "weapon training", count = 4}
  c:choose{what = "ability", from = {"str", "dex"}}
end

--- Fighter/Action Surge
function character.sheet(c)
  c:use{name = "Action Surge", max = c:by_level{[2] = 1, [17] = 2} or 0, reset = "short rest"}
end

--- Fighter/Battle Master
function character.choices(c)
  c:part("Student of War"):choose{what = "tool", from = {"artisan's tools"}}
end

function character.sheet(c)
  c:part("Superiority Dice"):use{name = "Superiority Dice", max = c:by_level{[3] = 4, [7] = 5, [15] = 6} or 0, reset = "short rest"}
  c:part("Superiority Dice"):dice("Superiority Die", c:by_level{[3] = "1d8", [10] = "1d10", [18] = "1d12"})
end

--- Fighter/Combat Superiority
function character.sheet(c)
  c:part("Superiority Dice"):use{name = "Superiority Dice", max = c:by_level{[3] = 4, [7] = 5, [15] = 6} or 0, reset = "short rest"}
  c:part("Superiority Dice"):dice("Superiority Die", c:by_level{[3] = "1d8", [10] = "1d10", [18] = "1d12"})
end

--- Fighter/Indomitable
function character.sheet(c)
  c:use{name = "Indomitable", max = c:by_level{[9] = 1, [13] = 2, [17] = 3} or 0, reset = "long rest"}
end

--- Fighter/Relentless
function character.sheet(c)
  c:regain{name = "Relentless", what = "Superiority Dice", amount = 1, upto = true, on = "initiative"}
end

--- Fighter/Second Wind
function character.sheet(c)
  c:use{name = "Second Wind", max = 1, reset = "short rest"}
  c:dice("Second Wind", "1d10" .. " + " .. c.level)
end
function character.actions(c)
  c:action{name = "Heal", note = "1d10 + " .. c.level, from = "Second Wind", run = function()
    c:spend("Second Wind")
    c:heal(c:roll("1d10 + " .. c.level))
  end}
end

--- Monk/Martial Arts
function character.sheet(c)
  if not c.armor and not c.shield then
    c:attack{weapons = {"simple melee not two-handed not heavy", "shortsword", "unarmed"}, use = "dex"}
  end
end

--- Monk/Perfect Self
function character.sheet(c)
  c:regain{name = "Perfect Self", what = "Ki Points", amount = 4, upto = true, on = "initiative"}
end

--- Monk/Unarmored Defense
function character.sheet(c)
  if not c.shield then
    c:armor_class(10 + c.dex + c.wis)
  end
end

--- Monk/Unarmored Movement
function character.sheet(c)
  if not c.armor and not c.shield then
    c:bonus("speed", c:column("Unarmored Movement"))
  end
end

--- Option/Agonizing Blast
function character.spell(c, s)
  if s.name == "Eldritch Blast" then
    s:add{damage = math.max(c.cha, 0)}
  end
end

--- Option/Archery
function character.sheet(c)
  c:attack{weapons = {"ranged"}, hit = 2}
end

--- Option/Defense
function character.sheet(c)
  if c.armor then
    c:bonus("ac", 1)
  end
end

--- Option/Dueling
function character.sheet(c)
  if c.weapons == 1 then
    c:attack{weapons = {"melee not two-handed"}, damage = 2}
  end
end

--- Option/Pact of the Blade
function character.sheet(c)
  c:attack{weapons = {"melee"}, pick = true, proficient = true}
  if c:has("Hex Warrior") then
    c:attack{weapons = {"melee"}, pick = true, use = "cha"}
  end
end

--- Paladin/Aura of Protection
function character.sheet(c)
  c:bonus("saves", math.max(c.cha, 1))
end

--- Paladin/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
end

--- Paladin/Divine Sense
function character.sheet(c)
  c:use{name = "Divine Sense", max = math.max(1 + c.cha, 1), reset = "long rest"}
end

--- Paladin/Improved Divine Smite
function character.sheet(c)
  c:attack{weapons = {"melee"}, dice = "1d8"}
end

--- Paladin/Lay on Hands
function character.sheet(c)
  c:use{name = "Lay On Hands", max = 5 * c.level, reset = "long rest"}
end

--- Paladin/Oath of Devotion
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Sacred Weapon"):spend{name = "Sacred Weapon", from = "Channel Divinity"}
  if c:switch("Sacred Weapon") then
    c:part("Sacred Weapon"):attack{pick = true, hit = math.max(c.cha, 1)}
  end
  c:part("Turn the Unholy"):spend{name = "Turn the Unholy", from = "Channel Divinity"}
end

--- Paladin/Oath of Vengeance
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Abjure Enemy"):spend{name = "Abjure Enemy", from = "Channel Divinity"}
  c:part("Vow of Enmity"):spend{name = "Vow of Enmity", from = "Channel Divinity"}
end

--- Paladin/Oath of the Ancients
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Nature's Wrath"):spend{name = "Nature's Wrath", from = "Channel Divinity"}
  c:part("Turn the Faithless"):spend{name = "Turn the Faithless", from = "Channel Divinity"}
end

--- Paladin/Sacred Oath
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
end

--- Paladin/Sacred Weapon
function character.sheet(c)
  c:spend{name = "Sacred Weapon", from = "Channel Divinity"}
  if c:switch("Sacred Weapon") then
    c:attack{pick = true, hit = math.max(c.cha, 1)}
  end
end

--- Paladin: Ancients/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Nature's Wrath"):spend{name = "Nature's Wrath", from = "Channel Divinity"}
  c:part("Turn the Faithless"):spend{name = "Turn the Faithless", from = "Channel Divinity"}
end

--- Paladin: Devotion/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Sacred Weapon"):spend{name = "Sacred Weapon", from = "Channel Divinity"}
  if c:switch("Sacred Weapon") then
    c:part("Sacred Weapon"):attack{pick = true, hit = math.max(c.cha, 1)}
  end
  c:part("Turn the Unholy"):spend{name = "Turn the Unholy", from = "Channel Divinity"}
end

--- Paladin: Vengeance/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
  c:part("Abjure Enemy"):spend{name = "Abjure Enemy", from = "Channel Divinity"}
  c:part("Vow of Enmity"):spend{name = "Vow of Enmity", from = "Channel Divinity"}
end

--- Ranger/Colossus Slayer
function character.sheet(c)
  c:dice("Colossus Slayer", "1d8")
end

--- Ranger/Hunter
function character.choices(c)
  c:part("Hunter's Prey"):choose{what = "option", from = {"Colossus Slayer", "Giant Killer", "Horde Breaker"}}
end

function character.sheet(c)
  if c:chose("Colossus Slayer") then
    c:part("Colossus Slayer"):dice("Colossus Slayer", "1d8")
  end
end

--- Ranger/Hunter's Prey
function character.choices(c)
  c:choose{what = "option", from = {"Colossus Slayer", "Giant Killer", "Horde Breaker"}}
end

function character.sheet(c)
  if c:chose("Colossus Slayer") then
    c:part("Colossus Slayer"):dice("Colossus Slayer", "1d8")
  end
end

--- Rogue/Sneak Attack
function character.sheet(c)
  c:dice("Sneak Attack", c:column_dice("Sneak Attack"))
end

--- Sorcerer/Draconic Bloodline
function character.sheet(c)
  c:part("Draconic Resilience"):armor_class(13 + c.dex)
  c:part("Draconic Resilience"):bonus("hp", c.level)
end

--- Sorcerer/Draconic Resilience
function character.sheet(c)
  c:armor_class(13 + c.dex)
  c:bonus("hp", c.level)
end

--- Sorcerer/Elemental Affinity
-- The type of its dragon ancestor.
local kinds = {"Acid", "Cold", "Fire", "Lightning", "Poison"}

function character.choices(c)
  c:choose{what = "option", from = kinds}
end

function character.sheet(c)
  c:spend{name = "Elemental Affinity", from = "Sorcery Points"}
end

function character.spell(c, s)
  for _, kind in ipairs(kinds) do
    if c:chose(kind) then
      s:add{damage = math.max(c.cha, 0), types = {kind}, once = true}
    end
  end
end

--- Sorcerer/Flexible Casting
--- Sorcerer/Font of Magic
function character.sheet(c)
  c:part("Creating Spell Slots"):regain{name = "Create Spell Slot", what = "spell slots", amount = 1, level = 5, new = true, from = "Sorcery Points", costs = {2, 3, 5, 6, 7}}
  c:part("Converting a Spell Slot to Sorcery Points"):regain{name = "Convert Spell Slot", what = "Sorcery Points", amount = "slot level", from = "spell slot"}
end

--- Sorcerer/Sorcerous Restoration
function character.sheet(c)
  c:regain{name = "Sorcerous Restoration", what = "Sorcery Points", amount = 4, on = "short rest"}
end

--- Species/Dragonborn
function character.choices(c)
  c:choose{what = "resistance", from = {"acid", "cold", "fire", "lightning", "poison"}}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = 1, reset = "short rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "2d6", [6] = "3d6", [11] = "4d6", [16] = "5d6"})
  c:grant{languages = {"Common", "Draconic"}}
end

--- Species/Dragonborn (Black)
--- Species/Dragonborn (Blue)
--- Species/Dragonborn (Brass)
--- Species/Dragonborn (Bronze)
--- Species/Dragonborn (Copper)
--- Species/Dragonborn (Gold)
--- Species/Dragonborn (Green)
--- Species/Dragonborn (Red)
--- Species/Dragonborn (Silver)
--- Species/Dragonborn (White)
function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = 1, reset = "short rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "2d6", [6] = "3d6", [11] = "4d6", [16] = "5d6"})
  c:grant{languages = {"Common", "Draconic"}}
end

--- Species/Dwarf (Hill)
function character.choices(c)
  c:choose{what = "tool", from = {"Smith's Tools", "Brewer's Supplies", "Mason's Tools"}}
end

function character.sheet(c)
  c:part("Dwarven Toughness"):bonus("hp", c.level)
  c:grant{languages = {"Common", "Dwarvish"}}
  c:grant{weapons = {"Battleaxe", "Handaxe", "Light hammer", "Warhammer"}}
  c:part("Dwarven Resilience"):advantage("saves", "against poison")
end

--- Species/Half-Orc
function character.sheet(c)
  c:grant{skills = {"Intimidation"}}
  c:grant{languages = {"Common", "Orc"}}
  c:part("Relentless Endurance"):use{name = "Relentless Endurance", max = 1, reset = "long rest"}
end
-- Relentless Endurance: 1 hit point in place of 0.
function character.on.zero_hp(c, e)
  if c.hp == 0 and e.beyond < c.max_hp and c:left("Relentless Endurance") > 0 then
    c:spend("Relentless Endurance")
    c:set_hp(1)
  end
end

--- Warlock/Eldritch Master
function character.sheet(c)
  c:use{name = "Eldritch Master", max = 1, reset = "long rest"}
  c:regain{name = "Eldritch Master", what = "pact slots"}
end

--- Warlock/Mystic Arcanum (6th level)
--- Warlock/Mystic Arcanum (7th level)
--- Warlock/Mystic Arcanum (8th level)
--- Warlock/Mystic Arcanum (9th level)
-- Nothing the sheet counts.

--- Wizard/Arcane Recovery
function character.sheet(c)
  c:use{name = "Arcane Recovery", max = 1, reset = "long rest"}
  c:regain{name = "Arcane Recovery", what = "spell levels", amount = c.level - c.level // 2, level = 5}
end

--- Wizard/Empowered Evocation
function character.spell(c, s)
  if s.school == "evocation" and s:on_list("Wizard") then
    s:add{damage = math.max(c.int, 0), once = true}
  end
end

--- Wizard/Signature Spells
function character.sheet(c)
  c:use{name = "Signature Spells", max = 2, reset = "short rest"}
end
