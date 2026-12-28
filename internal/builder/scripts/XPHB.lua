-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Barbarian/Fast Movement
--- Ranger/Roving
function character.sheet(c)
  if c.armor ~= "heavy" then
    c:bonus("speed", 10)
  end
end

--- Barbarian/Persistent Rage
function character.sheet(c)
  c:use{name = "Persistent Rage", max = 1, reset = "long rest"}
  c:regain{name = "Persistent Rage", what = "Rages", on = "initiative"}
end

--- Barbarian/Rage
function character.sheet(c)
  c:spend{name = "Rage", from = "Rages"}
  if c:switch("Rage") and c.armor ~= "heavy" then
    c:grant{resist = {"bludgeoning", "piercing", "slashing"}}
    c:attack{damage = c:column("Rage Damage"), with = "str"}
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
    c:set_hp(2 * c.level)
  end
end
function character.on.short_rest(c) c:remember("times", nil) end
function character.on.long_rest(c) c:remember("times", nil) end

--- Barbarian/Unarmored Defense
function character.sheet(c)
  c:armor_class(10 + c.dex + c.con)
end

--- Barbarian/Weapon Mastery
--- Fighter/Weapon Mastery
function character.choices(c)
  c:choose{what = "mastery", count = c:column("Weapon Mastery"), change = "long rest"}
end

--- Bard/Bardic Inspiration
function character.sheet(c)
  c:use{name = "Bardic Inspiration", max = math.max(c.cha, 1), reset = "long rest"}
  if c.level >= 5 then
    c:use{name = "Bardic Inspiration", max = math.max(c.cha, 1), reset = "short rest"}
  end
  c:dice("Bardic Inspiration", c:column_dice("Bardic Die"))
end

--- Bard/College of Dance
--- Bard/Dazzling Footwork
function character.sheet(c)
  if not c.shield then
    c:part("Unarmored Defense"):armor_class(10 + c.dex + c.cha)
  end
  c:part("Dance Virtuoso"):advantage("Performance", "when you dance")
end

--- Bard/Expertise
--- Ranger/Expertise
--- Rogue/Expertise
function character.choices(c)
  c:choose{what = "expertise", count = 2}
end

--- Bard/Font of Inspiration
function character.sheet(c)
  c:regain{name = "Font of Inspiration", what = "Bardic Inspiration", amount = 1, from = "spell slot"}
end

--- Bard/Jack of All Trades
function character.sheet(c)
  c:bonus("untrained", c.pb // 2)
end

--- Bard/Superior Inspiration
function character.sheet(c)
  c:regain{name = "Superior Inspiration", what = "Bardic Inspiration", amount = 2, upto = true, on = "initiative"}
end

--- Bard/Unarmored Defense
function character.sheet(c)
  if not c.shield then
    c:armor_class(10 + c.dex + c.cha)
  end
end

--- Cleric/Blessed Strikes
function character.choices(c)
  c:choose{what = "option", from = {"Divine Strike", "Potent Spellcasting"}}
end

function character.sheet(c)
  if c:chose("Divine Strike") then
    c:part("Divine Strike"):dice("Divine Strike", c:by_level{[7] = "1d8", [14] = "2d8"})
  end
end

function character.spell(c, s)
  if c:chose("Potent Spellcasting") and s.spell_level == 0 and s:on_list("Cleric") then
    s:add{name = "Potent Spellcasting", damage = math.max(c.wis, 0)}
  end
end

--- Cleric/Disciple of Life
function character.spell(c, s)
  if s.slot then
    s:add{name = "Disciple of Life", healing = 2 + s.level}
  end
end

--- Cleric/Divine Order
function character.choices(c)
  c:choose{what = "option", from = {"Protector", "Thaumaturge"}}
end

function character.sheet(c)
  if c:chose("Thaumaturge") then
    c:part("Thaumaturge"):bonus("cantrips", 1)
    c:part("Thaumaturge"):bonus({"Arcana", "Religion"}, math.max(c.wis, 1))
  end
  if c:chose("Protector") then
    c:part("Protector"):grant{weapons = {"Martial weapons"}}
    c:part("Protector"):grant{armor = {"Heavy armor"}}
  end
end

--- Cleric/Divine Strike
function character.sheet(c)
  c:dice("Divine Strike", c:by_level{[7] = "1d8", [14] = "2d8"})
end

--- Cleric/Improved Blessed Strikes
function character.sheet(c)
  c:part("Divine Strike"):dice("Divine Strike", c:by_level{[7] = "1d8", [14] = "2d8"})
end

--- Cleric/Life Domain
function character.sheet(c)
  c:part("Preserve Life"):spend{name = "Preserve Life", from = "Channel Divinity"}
end

function character.spell(c, s)
  if s.slot then
    s:add{name = "Disciple of Life", healing = 2 + s.level}
  end
end

--- Cleric/Supreme Healing
function character.spell(c, s)
  s:add{highest = true}
end

--- Cleric/Thaumaturge
function character.sheet(c)
  c:bonus("cantrips", 1)
  c:bonus({"Arcana", "Religion"}, math.max(c.wis, 1))
end

--- Druid/Archdruid
function character.sheet(c)
  c:part("Evergreen Wild Shape"):regain{name = "Evergreen Wild Shape", what = "Wild Shape", amount = 1, upto = true, on = "initiative"}
  c:part("Nature Magician"):use{name = "Nature Magician", max = 1, reset = "long rest"}
end

--- Druid/Elemental Fury
function character.choices(c)
  c:choose{what = "option", from = {"Potent Spellcasting", "Primal Strike"}}
end

function character.sheet(c)
  if c:chose("Primal Strike") then
    c:part("Primal Strike"):dice("Primal Strike", c:by_level{[7] = "1d8", [15] = "2d8"})
  end
end

-- Shillelagh's damage is its weapon's.
function character.spell(c, s)
  if c:chose("Potent Spellcasting") and s.spell_level == 0 and s:on_list("Druid") and s.name ~= "Shillelagh" then
    s:add{name = "Potent Spellcasting", damage = math.max(c.wis, 0)}
  end
end

--- Druid/Improved Elemental Fury
function character.sheet(c)
  c:part("Primal Strike"):dice("Primal Strike", c:by_level{[7] = "1d8", [15] = "2d8"})
end

--- Druid/Magician
function character.sheet(c)
  c:bonus("cantrips", 1)
  c:bonus({"Arcana", "Nature"}, math.max(c.wis, 1))
end

--- Druid/Natural Recovery
function character.sheet(c)
  c:use{name = "Natural Recovery", max = 1, reset = "long rest"}
  c:regain{name = "Natural Recovery", what = "spell levels", amount = c.level - c.level // 2, level = 5}
end

--- Druid/Primal Order
function character.choices(c)
  c:choose{what = "option", from = {"Magician", "Warden"}}
end

function character.sheet(c)
  if c:chose("Magician") then
    c:part("Magician"):bonus("cantrips", 1)
    c:part("Magician"):bonus({"Arcana", "Nature"}, math.max(c.wis, 1))
  end
  if c:chose("Warden") then
    c:part("Warden"):grant{weapons = {"Martial weapons"}}
    c:part("Warden"):grant{armor = {"Medium armor"}}
  end
end

--- Druid/Primal Strike
function character.sheet(c)
  c:dice("Primal Strike", c:by_level{[7] = "1d8", [15] = "2d8"})
end

--- Druid/Wild Resurgence
function character.sheet(c)
  c:use{name = "Wild Resurgence", max = 1, reset = "long rest"}
  c:regain{name = "Wild Resurgence", what = "spell slots", amount = 1, level = 1, new = true, from = "Wild Shape"}
  c:regain{name = "Regain Wild Shape", what = "Wild Shape", amount = 1, upto = true, from = "spell slot"}
end

--- Feat/Alert
function character.sheet(c)
  c:bonus("initiative", c.pb)
end

--- Feat/Archery
function character.sheet(c)
  c:attack{weapons = {"ranged"}, hit = 2}
end

--- Feat/Crafter
function character.choices(c)
  c:part("Tool Proficiency"):choose{what = "tool", count = 3, from = {"artisan's tools"}}
end

--- Feat/Defense
function character.sheet(c)
  if c.armor then
    c:bonus("ac", 1)
  end
end

--- Feat/Dueling
function character.sheet(c)
  if c.weapons == 1 then
    c:attack{weapons = {"melee not two-handed"}, damage = 2}
  end
end

--- Feat/Lucky
function character.sheet(c)
  c:use{name = "Luck Points", max = c.pb, reset = "long rest"}
end

--- Feat/Resilient
function character.choices(c)
  c:choose{what = "ability and save"}
end

--- Feat/Speedy
function character.choices(c)
  c:choose{what = "ability", from = {"dex", "con"}}
end

function character.sheet(c)
  c:bonus("speed", 10)
end

--- Feat/Tough
function character.sheet(c)
  c:bonus("hp", 2 * c.level)
end

--- Feat/Weapon Master
function character.choices(c)
  c:part("Mastery Property"):choose{what = "mastery", change = "long rest"}
  c:choose{what = "ability", from = {"str", "dex"}}
end

--- Fighter/Action Surge
function character.sheet(c)
  c:use{name = "Action Surge", max = c:by_level{[2] = 1, [17] = 2} or 0, reset = "short rest"}
end

--- Fighter/Battle Master
function character.choices(c)
  c:part("Student of War"):choose{what = "tool", from = {"artisan's tools"}}
  c:part("Student of War"):choose{what = "skill", from = {"class"}}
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

--- Fighter/Psi Warrior
function character.sheet(c)
  c:part("Psionic Power"):use{name = "Psionic Energy Dice", max = c:by_level{[3] = 4, [5] = 6, [9] = 8, [13] = 10, [17] = 12} or 0, reset = "one per short rest"}
  c:part("Psionic Power"):dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:part("Psionic Power"):spend{name = "Protective Field", from = "Psionic Energy Dice"}
  c:part("Psionic Power"):spend{name = "Psionic Strike", from = "Psionic Energy Dice"}
end

--- Fighter/Psionic Power
function character.sheet(c)
  c:use{name = "Psionic Energy Dice", max = c:by_level{[3] = 4, [5] = 6, [9] = 8, [13] = 10, [17] = 12} or 0, reset = "one per short rest"}
  c:dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:spend{name = "Protective Field", from = "Psionic Energy Dice"}
  c:spend{name = "Psionic Strike", from = "Psionic Energy Dice"}
end

--- Fighter/Second Wind
function character.sheet(c)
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
    c:attack{weapons = {"simple melee", "martial melee light", "unarmed"}, use = "dex"}
  end
end

--- Monk/Perfect Focus
function character.sheet(c)
  c:regain{name = "Perfect Focus", what = "Focus Points", amount = 4, upto = true, on = "initiative"}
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

--- Monk/Uncanny Metabolism
function character.sheet(c)
  c:use{name = "Uncanny Metabolism", max = 1, reset = "long rest"}
  c:regain{name = "Uncanny Metabolism", what = "Focus Points", on = "initiative"}
end

--- Option/Agonizing Blast
-- Taken again, it's for another cantrip.
function character.choices(c)
  c:choose{what = "cantrip", from = {"Warlock"}}
end

function character.spell(c, s)
  if s.spell_level == 0 and c:chose(s.name) then
    s:add{damage = math.max(c.cha, 0)}
  end
end

--- Option/Pact of the Blade
function character.sheet(c)
  c:attack{weapons = {"melee"}, pick = true, use = "cha", proficient = true}
end

--- Paladin/Aura of Protection
function character.sheet(c)
  c:bonus("saves", math.max(c.cha, 1))
end

--- Paladin/Lay on Hands
function character.sheet(c)
  c:use{name = "Lay On Hands", max = 5 * c.level, reset = "long rest"}
end

--- Paladin/Oath of Devotion
function character.sheet(c)
  c:part("Sacred Weapon"):spend{name = "Sacred Weapon", from = "Channel Divinity"}
  if c:switch("Sacred Weapon") then
    c:part("Sacred Weapon"):attack{weapons = {"melee"}, pick = true, hit = math.max(c.cha, 1)}
  end
end

--- Paladin/Radiant Strikes
function character.sheet(c)
  c:attack{weapons = {"melee", "unarmed"}, dice = "1d8"}
end

--- Paladin/Sacred Weapon
function character.sheet(c)
  c:spend{name = "Sacred Weapon", from = "Channel Divinity"}
  if c:switch("Sacred Weapon") then
    c:attack{weapons = {"melee"}, pick = true, hit = math.max(c.cha, 1)}
  end
end

--- Paladin/Weapon Mastery
--- Ranger/Weapon Mastery
--- Rogue/Weapon Mastery
function character.choices(c)
  c:choose{what = "mastery", count = 2, change = "long rest"}
end

--- Ranger/Deft Explorer
function character.choices(c)
  c:choose{what = "expertise"}
  c:choose{what = "language", count = 2}
end

--- Ranger/Dread Ambusher
function character.sheet(c)
  c:bonus("initiative", c.wis)
end

--- Ranger/Gloom Stalker
function character.sheet(c)
  c:part("Dread Ambusher"):bonus("initiative", c.wis)
end

--- Ranger/Hunter
function character.choices(c)
  c:part("Hunter's Prey"):choose{what = "option", from = {"Colossus Slayer", "Horde Breaker"}, change = "short rest"}
end

function character.sheet(c)
  if c:chose("Colossus Slayer") then
    c:part("Colossus Slayer"):dice("Colossus Slayer", "1d8")
  end
end

--- Ranger/Hunter's Prey
function character.choices(c)
  c:choose{what = "option", from = {"Colossus Slayer", "Horde Breaker"}, change = "short rest"}
end

function character.sheet(c)
  if c:chose("Colossus Slayer") then
    c:part("Colossus Slayer"):dice("Colossus Slayer", "1d8")
  end
end

--- Ranger/Tireless
function character.sheet(c)
  c:part("Decrease Exhaustion"):regain{name = "Tireless", what = "exhaustion", amount = 1, on = "short rest"}
  c:part("Temporary Hit Points"):use{name = "Temporary Hit Points", max = math.max(c.wis, 1), reset = "long rest"}
end

--- Rogue/Assassin
function character.sheet(c)
  c:part("Assassin's Tools"):grant{tools = {"Disguise Kit", "Poisoner's Kit"}}
  c:part("Initiative"):advantage("initiative")
end

--- Rogue/Assassin's Tools
function character.sheet(c)
  c:grant{tools = {"Disguise Kit", "Poisoner's Kit"}}
end

--- Rogue/Psionic Power
function character.sheet(c)
  c:use{name = "Psionic Energy Dice", max = c:by_level{[3] = 4, [5] = 6, [9] = 8, [13] = 10, [17] = 12} or 0, reset = "one per short rest"}
  c:dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:spend{name = "Psi-Bolstered Knack", from = "Psionic Energy Dice"}
  c:spend{name = "Psychic Whispers", from = "Psionic Energy Dice"}
end

--- Rogue/Sneak Attack
function character.sheet(c)
  c:dice("Sneak Attack", c:column_dice("Sneak Attack"))
end

--- Rogue/Soulknife
function character.sheet(c)
  c:part("Psionic Power"):use{name = "Psionic Energy Dice", max = c:by_level{[3] = 4, [5] = 6, [9] = 8, [13] = 10, [17] = 12} or 0, reset = "one per short rest"}
  c:part("Psionic Power"):dice("Psionic Energy Die", c:by_level{[1] = "1d6", [5] = "1d8", [11] = "1d10", [17] = "1d12"})
  c:part("Psionic Power"):spend{name = "Psi-Bolstered Knack", from = "Psionic Energy Dice"}
  c:part("Psionic Power"):spend{name = "Psychic Whispers", from = "Psionic Energy Dice"}
end

--- Sorcerer/Draconic Resilience
function character.sheet(c)
  c:armor_class(10 + c.dex + c.cha)
  c:bonus("hp", c.level)
end

--- Sorcerer/Draconic Sorcery
function character.sheet(c)
  c:part("Draconic Resilience"):armor_class(10 + c.dex + c.cha)
  c:part("Draconic Resilience"):bonus("hp", c.level)
end

--- Sorcerer/Elemental Affinity
local kinds = {"Acid", "Cold", "Fire", "Lightning", "Poison"}

function character.choices(c)
  c:choose{what = "option", from = kinds}
end

function character.sheet(c)
  for _, kind in ipairs(kinds) do
    if c:chose(kind) then c:grant{resist = {kind:lower()}} end
  end
end

function character.spell(c, s)
  for _, kind in ipairs(kinds) do
    if c:chose(kind) then
      s:add{damage = math.max(c.cha, 0), types = {kind}, once = true}
    end
  end
end

--- Sorcerer/Font of Magic
function character.sheet(c)
  c:part("Converting Spell Slots to Sorcery Points"):regain{name = "Convert Spell Slot", what = "Sorcery Points", amount = "slot level", from = "spell slot"}
  c:part("Creating Spell Slots"):regain{name = "Create Spell Slot", what = "spell slots", amount = 1, level = c:by_level{[1] = 1, [3] = 2, [5] = 3, [7] = 4, [9] = 5}, new = true, from = "Sorcery Points", costs = {2, 3, 5, 6, 7}}
end

--- Sorcerer/Innate Sorcery
function character.sheet(c)
  c:use{name = "Innate Sorcery", max = 2, reset = "long rest"}
  if c:switch("Innate Sorcery") then
    c:bonus("spell-dc", 1)
  end
end

--- Sorcerer/Sorcerous Restoration
function character.sheet(c)
  c:use{name = "Sorcerous Restoration", max = 1, reset = "long rest"}
  c:regain{name = "Sorcerous Restoration", what = "Sorcery Points", amount = c.level // 2}
end

--- Species/Aasimar
function character.sheet(c)
  c:part("Healing Hands"):use{name = "Healing Hands", max = 1, reset = "long rest"}
  c:part("Healing Hands"):dice("Healing Hands", c.pb .. "d4")
  c:grant{spells = {"light|XPHB"}}
  c:part("Celestial Revelation"):use{name = "Celestial Revelation", max = 1, reset = "long rest"}
end

--- Species/Dragonborn
function character.choices(c)
  c:choose{what = "resistance", from = {"acid", "lightning", "fire", "poison", "cold"}}
end

function character.sheet(c)
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:part("Draconic Flight"):use{name = "Draconic Flight", max = 1, reset = "long rest"}
  if c:switch("Draconic Flight") then
    c:part("Draconic Flight"):grant{speeds = {"fly"}}
  end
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
  c:part("Breath Weapon"):use{name = "Breath Weapon", max = c.pb, reset = "long rest"}
  c:part("Breath Weapon"):dice("Breath Weapon", c:by_level{[1] = "1d10", [5] = "2d10", [11] = "3d10", [17] = "4d10"})
  c:part("Draconic Flight"):use{name = "Draconic Flight", max = 1, reset = "long rest"}
  if c:switch("Draconic Flight") then
    c:part("Draconic Flight"):grant{speeds = {"fly"}}
  end
end

--- Species/Dwarf
function character.sheet(c)
  c:part("Dwarven Toughness"):bonus("hp", c.level)
  c:part("Dwarven Resilience"):advantage("saves", "to avoid or end the Poisoned condition")
  c:part("Stonecunning"):use{name = "Stonecunning", max = c.pb, reset = "long rest"}
end

--- Species/Orc
function character.sheet(c)
  c:part("Adrenaline Rush"):use{name = "Adrenaline Rush", max = c.pb, reset = "short rest"}
  c:part("Relentless Endurance"):use{name = "Relentless Endurance", max = 1, reset = "long rest"}
end
-- Relentless Endurance: 1 hit point in place of 0.
function character.on.zero_hp(c, e)
  if c.hp == 0 and e.beyond < c.max_hp and c:left("Relentless Endurance") > 0 then
    c:spend("Relentless Endurance")
    c:set_hp(1)
  end
end

--- Warlock/Magical Cunning
function character.sheet(c)
  c:use{name = "Magical Cunning", max = 1, reset = "long rest"}
  c:regain{name = "Magical Cunning", what = "pact slots", amount = c:by_level{[1] = 1, [11] = 2, [20] = 4}}
end

--- Warlock/Mystic Arcanum
-- Nothing the sheet counts.

--- Warlock/Radiant Soul
function character.sheet(c)
  c:grant{resist = {"radiant"}}
end

function character.spell(c, s)
  s:add{damage = math.max(c.cha, 0), types = {"radiant", "fire"}, once = true}
end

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

--- Wizard/Scholar
function character.choices(c)
  c:choose{what = "expertise", from = {"Arcana", "History", "Investigation", "Medicine", "Nature", "Religion"}}
end

--- Wizard/Signature Spells
function character.sheet(c)
  c:use{name = "Signature Spells", max = 2, reset = "short rest"}
end
