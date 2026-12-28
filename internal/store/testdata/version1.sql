-- What the chapters say. A build replaces these tables.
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
    problems    TEXT NOT NULL     -- what the checks found, one problem a line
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
    problems     TEXT NOT NULL
) STRICT;
CREATE INDEX event_chapter ON event (chapter);
CREATE INDEX event_subject ON event (subject);
CREATE INDEX event_object ON event (object);

CREATE TABLE value (
    event     INTEGER NOT NULL REFERENCES event,
    position  INTEGER NOT NULL,
    attribute TEXT NOT NULL,
    value     TEXT NOT NULL,
    kind      TEXT NOT NULL, -- absolute or delta
    PRIMARY KEY (event, position)
) STRICT;

-- What the model and people decided about two names. A build keeps these.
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
