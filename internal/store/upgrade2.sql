-- Turns a database of version 2 into one of version 3.
ALTER TABLE event ADD COLUMN owner INTEGER REFERENCES mention;
ALTER TABLE event ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';
