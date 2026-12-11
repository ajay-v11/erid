-- One row per backup run, pruned to 30 days. detail is JSON: the database
-- object, each destination's "ok" or (redacted) error, photo counts.
CREATE TABLE backup_runs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL,
    ok          INTEGER NOT NULL CHECK (ok IN (0, 1)),
    detail      TEXT NOT NULL
) STRICT;

CREATE INDEX backup_runs_started ON backup_runs(started_at);

-- Photos already uploaded, per destination; each goes up once.
CREATE TABLE backup_uploaded (
    dest     TEXT NOT NULL,
    photo_id TEXT NOT NULL,
    at       INTEGER NOT NULL,
    PRIMARY KEY (dest, photo_id)
) STRICT;
