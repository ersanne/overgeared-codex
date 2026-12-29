-- Turns a database of version 6 into one of version 7.
ALTER TABLE sorting ADD COLUMN value_family TEXT NOT NULL DEFAULT '';
