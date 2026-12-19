-- Text Rocky appended to an entry. A save from an editor that started before
-- an append and lacks its text gets the text added back, so a stale draft
-- can't erase it. at is the entry's updated_at after the append.
CREATE TABLE journal_appends (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    day  TEXT NOT NULL,
    text TEXT NOT NULL,
    at   INTEGER NOT NULL
) STRICT;
CREATE INDEX journal_appends_day ON journal_appends(day, at);
