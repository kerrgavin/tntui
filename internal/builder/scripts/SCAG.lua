-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

--- Paladin/Channel Divinity
function character.sheet(c)
  c:use{name = "Channel Divinity", max = 1, reset = "short rest"}
end

--- Paladin/Oath of the Crown
function character.sheet(c)
  c:part("Channel Divinity"):use{name = "Channel Divinity", max = 1, reset = "short rest"}
end
