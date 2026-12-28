-- Turns a database of version 4 into one of version 5.
CREATE TABLE kind (
    name   TEXT NOT NULL,
    family TEXT NOT NULL,
    kind   TEXT NOT NULL,
    PRIMARY KEY (name, family)
) STRICT;
