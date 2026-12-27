-- Scripts for what this book's features do in play. Numbers and names
-- only: no book text. A line "--- Group/Name" starts each, as in effects/.

--- Species/Orc
-- Relentless Endurance: 1 hit point in place of 0.
function character.on.zero_hp(c, e)
  if c.hp == 0 and e.beyond < c.max_hp and c:left("Relentless Endurance") > 0 then
    c:spend("Relentless Endurance")
    c:set_hp(1)
  end
end
