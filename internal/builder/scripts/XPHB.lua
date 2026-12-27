-- Scripts for what this book's features do in play. Numbers and names
-- only: no book text. A line "--- Group/Name" starts each, as in effects/.

--- Barbarian/Relentless Rage
-- At 0 hit points while raging, a save that gets harder each time.
function character.on.zero_hp(c, e)
  if c.hp > 0 or not c:is_on("Rage") or e.beyond >= c.max_hp then return end
  local dc = 10 + 5 * (c.state.times or 0)
  c:remember("times", (c.state.times or 0) + 1)
  if c:confirm("Constitution save, DC " .. dc .. ": made it?") then
    c:set_hp(2 * c.level)
  end
end
function character.on.short_rest(c) c:remember("times", nil) end
function character.on.long_rest(c) c:remember("times", nil) end

--- Fighter/Second Wind
function character.actions(c)
  c:action{name = "Heal", note = "1d10 + " .. c.level, from = "Second Wind", run = function()
    c:spend("Second Wind")
    c:heal(c:roll("1d10 + " .. c.level))
  end}
end

--- Species/Orc
-- Relentless Endurance: 1 hit point in place of 0.
function character.on.zero_hp(c, e)
  if c.hp == 0 and e.beyond < c.max_hp and c:left("Relentless Endurance") > 0 then
    c:spend("Relentless Endurance")
    c:set_hp(1)
  end
end
