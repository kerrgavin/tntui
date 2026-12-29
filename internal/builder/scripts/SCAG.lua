-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Cleric/Potent Spellcasting
function character.spell(c, s)
  if s.spell_level == 0 and s:on_list("Cleric") then
    s:add{damage = math.max(c.wis, 0)}
  end
end

--- Paladin/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
end

--- Paladin/Oath of the Crown
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
end
