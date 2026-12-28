-- Turns a database of version 1 into one of version 2.
ALTER TABLE event ADD COLUMN temporary TEXT NOT NULL DEFAULT '';

CREATE TABLE narrator (
    chapter INTEGER PRIMARY KEY,
    name    TEXT NOT NULL,
    family  TEXT NOT NULL
) STRICT;

-- Version 1 decided about the narrator of all chapters at once. That holds
-- for the chapters which were loaded at the time.
INSERT OR IGNORE INTO narrator
SELECT m.chapter, d.name, d.family
FROM mention m
JOIN (
    SELECT b AS name, b_family AS family, from_chapter FROM decision
    WHERE a = 'narrator' AND a_family = 'being' AND verdict = 'same'
    UNION ALL
    SELECT a, a_family, from_chapter FROM decision
    WHERE b = 'narrator' AND b_family = 'being' AND verdict = 'same'
) d ON m.chapter >= d.from_chapter
WHERE lower(m.name) = 'the narrator' AND m.kind = 'character';

DELETE FROM decision
WHERE a = 'narrator' AND a_family = 'being' OR b = 'narrator' AND b_family = 'being';
