-- What this book's features do, where the 5etools data and their wording don't
-- say enough. Each part is an entry's whole script, after the entries it's for:
-- "--- Class/Feature", or Species, Feat, Option, Background or Item. Names and
-- numbers only: no book text. See docs/scripts.md.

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
