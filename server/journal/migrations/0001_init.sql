CREATE TABLE journal_entries (
    day        TEXT PRIMARY KEY,
    text       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE moods (
    day        TEXT PRIMARY KEY,
    value      INTEGER NOT NULL CHECK (value BETWEEN 0 AND 4),
    word       TEXT NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE photos (
    id         TEXT PRIMARY KEY,
    mime       TEXT NOT NULL,
    bytes      INTEGER NOT NULL CHECK (bytes > 0),
    width      INTEGER NOT NULL CHECK (width > 0),
    height     INTEGER NOT NULL CHECK (height > 0),
    sha256     TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE moments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    day        TEXT NOT NULL,
    at         INTEGER NOT NULL,
    text       TEXT NOT NULL,
    photo_id   TEXT UNIQUE REFERENCES photos(id),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK (text <> '' OR photo_id IS NOT NULL)
) STRICT;

CREATE INDEX moments_day_at ON moments(day, at, id);

CREATE VIRTUAL TABLE journal_fts USING fts5(
    day UNINDEXED, kind UNINDEXED, source_id UNINDEXED, text,
    tokenize = 'unicode61'
);
CREATE TRIGGER journal_entry_insert AFTER INSERT ON journal_entries BEGIN
    INSERT INTO journal_fts VALUES (new.day, 'entry', new.day, new.text);
END;
CREATE TRIGGER journal_entry_update AFTER UPDATE OF text ON journal_entries
WHEN old.text <> new.text BEGIN
    UPDATE journal_fts SET text = new.text WHERE kind = 'entry' AND source_id = old.day;
END;
CREATE TRIGGER journal_entry_delete AFTER DELETE ON journal_entries BEGIN
    DELETE FROM journal_fts WHERE kind = 'entry' AND source_id = old.day;
END;
CREATE TRIGGER journal_moment_insert AFTER INSERT ON moments BEGIN
    INSERT INTO journal_fts VALUES (new.day, 'moment', new.id, new.text);
END;
CREATE TRIGGER journal_moment_update AFTER UPDATE OF text ON moments
WHEN old.text <> new.text BEGIN
    UPDATE journal_fts SET text = new.text WHERE kind = 'moment' AND source_id = old.id;
END;
CREATE TRIGGER journal_moment_delete AFTER DELETE ON moments BEGIN
    DELETE FROM journal_fts WHERE kind = 'moment' AND source_id = old.id;
END;
