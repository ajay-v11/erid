-- Auth module tables. Times are Unix seconds (UTC).

-- The single owner: their ways in and the password sign-in pause.
CREATE TABLE owner (
	id              INTEGER PRIMARY KEY CHECK (id = 1),
	webauthn_id     BLOB    NOT NULL,          -- WebAuthn user handle
	password_hash   TEXT,                      -- argon2id PHC string
	password_set_at INTEGER,
	totp_secret     BLOB,                      -- sealed by SecretBox (plain until step 4)
	totp_set_at     INTEGER,
	totp_last_step  INTEGER NOT NULL DEFAULT 0, -- last accepted 30 s step; anything <= is refused
	fail_count      INTEGER NOT NULL DEFAULT 0, -- consecutive password sign-in failures
	paused_until    INTEGER NOT NULL DEFAULT 0,
	cred_gen        INTEGER NOT NULL DEFAULT 0, -- bumped on any change to the ways in (setup, new passkey, reset)
	setup_failures  INTEGER NOT NULL DEFAULT 0  -- wrong setup codes since the last `erid auth setup`
) STRICT;
INSERT INTO owner (id, webauthn_id) VALUES (1, randomblob(32));

-- Browsers and the app. A device exists from its first POST; it can sign in
-- only once paired_at is set by `erid auth add-device`. AUTOINCREMENT so a
-- removed device's id is never handed to a new one.
CREATE TABLE devices (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	token_hash      BLOB    NOT NULL UNIQUE,   -- SHA-256 of the __Host-erid_device cookie
	user_agent      TEXT    NOT NULL,
	ip              TEXT    NOT NULL,
	created_at      INTEGER NOT NULL,
	last_seen_at    INTEGER NOT NULL,
	expires_at      INTEGER NOT NULL,          -- sliding, 400 days from last use
	pair_code       TEXT    UNIQUE,            -- 6 chars, no dash; NULL once paired
	pair_expires_at INTEGER,
	pair_ip_key     TEXT,                      -- client IP (IPv6: its /64) that asked for the current code
	paired_at       INTEGER
) STRICT;

CREATE TABLE passkeys (
	id            INTEGER PRIMARY KEY,
	credential_id BLOB    NOT NULL UNIQUE,
	credential    TEXT    NOT NULL,            -- webauthn.Credential as JSON
	device_id     INTEGER REFERENCES devices(id) ON DELETE SET NULL,
	created_at    INTEGER NOT NULL,
	last_used_at  INTEGER
) STRICT;

-- One session per device at most. AUTOINCREMENT: ids are never reused.
CREATE TABLE sessions (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	token_hash   BLOB    NOT NULL UNIQUE,      -- SHA-256 of the __Host-erid_session cookie
	device_id    INTEGER NOT NULL UNIQUE REFERENCES devices(id) ON DELETE CASCADE,
	method       TEXT    NOT NULL,             -- passkey | password | setup
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL              -- 90 days from last use
) STRICT;

-- One-time codes from `erid auth setup`. Once redeemed, the row is bound to
-- the device and holds the staged ways in until setup is confirmed.
CREATE TABLE setup_codes (
	id                   INTEGER PRIMARY KEY,
	code_hash            BLOB    NOT NULL UNIQUE,
	created_at           INTEGER NOT NULL,
	expires_at           INTEGER NOT NULL,
	device_id            INTEGER REFERENCES devices(id) ON DELETE CASCADE,
	redeemed_at          INTEGER,
	used_at              INTEGER,
	staged_passkey       TEXT,
	staged_password_hash TEXT,
	staged_totp_secret   BLOB
) STRICT;

-- What happened, never secrets. device_id has no foreign key so the log
-- outlives removed devices.
CREATE TABLE auth_attempts (
	id        INTEGER PRIMARY KEY,
	at        INTEGER NOT NULL,
	event     TEXT    NOT NULL,
	ok        INTEGER NOT NULL,
	device_id INTEGER,
	ip        TEXT    NOT NULL DEFAULT '',
	detail    TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX auth_attempts_at ON auth_attempts (at);
