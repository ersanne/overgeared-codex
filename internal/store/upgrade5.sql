-- Turns a database of version 5 into one of version 6.
CREATE TABLE sorting (
    name         TEXT NOT NULL,
    family       TEXT NOT NULL,
    field        TEXT NOT NULL,    -- sort, race or member
    value        TEXT NOT NULL,
    label        TEXT NOT NULL,    -- what qualifies the value, such as half or 9th
    from_chapter INTEGER NOT NULL, -- the chapter that states it
    decided_by   TEXT NOT NULL,    -- person or model
    PRIMARY KEY (name, family, field, value, from_chapter)
) STRICT;
