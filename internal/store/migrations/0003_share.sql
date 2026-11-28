-- ---------- Sharing (Pocket Core spaces) ----------
--
-- A home is shared as a whole: "" only the owner (the default), "household"
-- everyone on this box, "space:<n>" the people in a space made in Core.
-- Everything in the home (appliances, plants, upkeep, the log, meters)
-- follows it. done_by is who wrote a log entry (the owner or someone the
-- home is shared with); NULL for entries from before.

ALTER TABLE homes ADD COLUMN share TEXT NOT NULL DEFAULT '';
CREATE INDEX homes_share ON homes(share) WHERE share <> '';

ALTER TABLE records ADD COLUMN done_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
