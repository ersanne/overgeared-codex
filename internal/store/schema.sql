-- What the chapters say. A build replaces these tables. The numbers of mentions
-- and events are those that package codex gives them.
CREATE TABLE chapter (
    number INTEGER PRIMARY KEY,
    model  TEXT NOT NULL,
    prompt TEXT NOT NULL
) STRICT;

-- An entity as one chapter lists it, under the name that chapter uses.
CREATE TABLE mention (
    id          INTEGER PRIMARY KEY,
    chapter     INTEGER NOT NULL REFERENCES chapter,
    name        TEXT NOT NULL,
    named       INTEGER NOT NULL, -- 0 if the chapter gives no name and name is a description
    kind        TEXT NOT NULL,
    description TEXT NOT NULL,
    problems    TEXT NOT NULL,    -- what the checks found, one problem a line
    corrected   INTEGER NOT NULL DEFAULT 0, -- 1 if a person changed or added it
    is_name     TEXT NOT NULL DEFAULT '',   -- the name a person gave the entity, if one did
    is_kind     TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX mention_chapter ON mention (chapter);

CREATE TABLE alias (
    mention INTEGER NOT NULL REFERENCES mention,
    name    TEXT NOT NULL,
    PRIMARY KEY (mention, name)
) STRICT;

-- One fact that a chapter states. The names are kept next to the mentions,
-- because an event can name an entity that its chapter does not list.
CREATE TABLE event (
    id           INTEGER PRIMARY KEY,
    chapter      INTEGER NOT NULL REFERENCES chapter,
    type         TEXT NOT NULL,
    subject      INTEGER REFERENCES mention,
    subject_name TEXT NOT NULL,
    object       INTEGER REFERENCES mention,
    object_name  TEXT NOT NULL,
    source       TEXT NOT NULL,
    time         TEXT NOT NULL,
    summary      TEXT NOT NULL,
    evidence     TEXT NOT NULL,
    problems     TEXT NOT NULL,
    temporary    TEXT NOT NULL DEFAULT '', -- the passing state without which the fact does not hold
    owner        INTEGER REFERENCES mention, -- if the subject is a skill, whose version of it the values describe
    owner_name   TEXT NOT NULL DEFAULT '',
    change       TEXT NOT NULL DEFAULT '', -- what happens to the tie between subject and object
    label        TEXT NOT NULL DEFAULT '', -- what the subject is to the object, or its new state
    speaker      INTEGER REFERENCES mention, -- who makes the claim, if the source is speech
    speaker_name TEXT NOT NULL DEFAULT '',
    corrected    INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX event_chapter ON event (chapter);
CREATE INDEX event_subject ON event (subject);
CREATE INDEX event_object ON event (object);

CREATE TABLE value (
    event     INTEGER NOT NULL REFERENCES event,
    position  INTEGER NOT NULL,
    attribute TEXT NOT NULL,
    value     TEXT NOT NULL,
    kind      TEXT NOT NULL, -- absolute, change or effect
    PRIMARY KEY (event, position)
) STRICT;

-- Where the chapters come from: one row with the directories of the results
-- and of their corrections.
CREATE TABLE origin (
    results     TEXT NOT NULL,
    corrections TEXT NOT NULL
) STRICT;

-- What the model and people decided about two names. A build keeps these. The
-- files of package corrections hold them too, and a build reads them from there.
CREATE TABLE decision (
    a            TEXT NOT NULL,
    a_family     TEXT NOT NULL,
    b            TEXT NOT NULL,
    b_family     TEXT NOT NULL,
    verdict      TEXT NOT NULL,    -- same, different or unsure
    from_chapter INTEGER NOT NULL, -- the names are one from this chapter on
    reason       TEXT NOT NULL,
    seen         INTEGER NOT NULL, -- the last chapter the reason draws on
    decided_by   TEXT NOT NULL,    -- person or model
    model        TEXT NOT NULL,
    PRIMARY KEY (a, a_family, b, b_family)
) STRICT;

-- Who tells a chapter that does not name its narrator, kept like the decisions.
CREATE TABLE narrator (
    chapter INTEGER PRIMARY KEY,
    name    TEXT NOT NULL,
    family  TEXT NOT NULL
) STRICT;

-- The kinds of entities that the chapters file differently, kept like the
-- decisions.
CREATE TABLE kind (
    name   TEXT NOT NULL,
    family TEXT NOT NULL,
    kind   TEXT NOT NULL,
    PRIMARY KEY (name, family)
) STRICT;

-- The sorts, races, factions and links of the names, kept like the decisions.
CREATE TABLE sorting (
    name         TEXT NOT NULL,
    family       TEXT NOT NULL,
    field        TEXT NOT NULL,    -- one of the fields of names.Sorting
    value        TEXT NOT NULL,
    label        TEXT NOT NULL,    -- what qualifies the value, such as half or 9th
    from_chapter INTEGER NOT NULL, -- the chapter that states it
    decided_by   TEXT NOT NULL,    -- person or model
    value_family TEXT NOT NULL DEFAULT '', -- the family of the name in the value of a link
    PRIMARY KEY (name, family, field, value, from_chapter)
) STRICT;
