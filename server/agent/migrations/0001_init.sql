-- Agent engine: chats, their messages (hidden tool exchanges included),
-- attachments, and proposals and logged changes with their undo.

CREATE TABLE agent_chats (
	id          INTEGER PRIMARY KEY,
	profile     TEXT    NOT NULL,              -- whose chat: "main", ...
	title       TEXT    NOT NULL DEFAULT '',
	mode        TEXT    NOT NULL DEFAULT '',
	model_id    INTEGER,                       -- per-chat model (catalogue ID); NULL = the profile's
	temperature REAL,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL,
	trashed_at  INTEGER                        -- in the trash since; purged after 30 days
) STRICT;

CREATE INDEX agent_chats_by_update ON agent_chats(profile, trashed_at, updated_at);

CREATE TABLE agent_messages (
	id           INTEGER PRIMARY KEY,
	chat_id      INTEGER NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
	seq          INTEGER NOT NULL,
	role         TEXT    NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
	text         TEXT    NOT NULL DEFAULT '',  -- what the model sees
	shown        TEXT    NOT NULL DEFAULT '',  -- what the owner sees, when different
	hidden       INTEGER NOT NULL DEFAULT 0,   -- tool exchanges
	partial      INTEGER NOT NULL DEFAULT 0,   -- stopped or failed mid-reply
	error        TEXT    NOT NULL DEFAULT '',
	tool_calls   TEXT    NOT NULL DEFAULT '[]',
	tool_call_id TEXT    NOT NULL DEFAULT '',
	blocks       TEXT    NOT NULL DEFAULT '[]', -- a backend's native content (Anthropic)
	receipts     TEXT    NOT NULL DEFAULT '[]',
	model        TEXT    NOT NULL DEFAULT '',
	fallback     INTEGER NOT NULL DEFAULT 0,
	context      INTEGER NOT NULL DEFAULT 0,
	exact        INTEGER NOT NULL DEFAULT 0,
	gen          INTEGER NOT NULL DEFAULT 0,
	ms           INTEGER NOT NULL DEFAULT 0,
	cost         REAL    NOT NULL DEFAULT 0,
	currency     TEXT    NOT NULL DEFAULT '',
	summary      TEXT    NOT NULL DEFAULT '',  -- a compaction summary covering the chat through here
	created_at   INTEGER NOT NULL,
	UNIQUE (chat_id, seq)
) STRICT;

CREATE TABLE agent_attachments (
	id         TEXT    PRIMARY KEY,            -- random hex; also the file name
	chat_id    INTEGER NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
	message_id INTEGER REFERENCES agent_messages(id) ON DELETE SET NULL, -- NULL until sent
	kind       TEXT    NOT NULL CHECK (kind IN ('image', 'text')),
	mime       TEXT    NOT NULL,
	name       TEXT    NOT NULL DEFAULT '',
	bytes      INTEGER NOT NULL,
	sha256     TEXT    NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX agent_attachments_by_message ON agent_attachments(message_id);
CREATE INDEX agent_attachments_by_chat ON agent_attachments(chat_id);

CREATE TABLE agent_proposals (
	id          INTEGER PRIMARY KEY,
	chat_id     INTEGER NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
	tool_kind   TEXT    NOT NULL CHECK (tool_kind IN ('log', 'propose')),
	module      TEXT    NOT NULL,              -- the applier
	kind        TEXT    NOT NULL,              -- the tool; a newer pending one supersedes
	title       TEXT    NOT NULL DEFAULT '',
	ops         TEXT    NOT NULL,              -- JSON, opaque to the engine
	preview     TEXT    NOT NULL DEFAULT 'null',
	fingerprint TEXT    NOT NULL DEFAULT '',
	undo        TEXT    NOT NULL DEFAULT 'null',
	can_undo    INTEGER NOT NULL DEFAULT 1,
	status      TEXT    NOT NULL CHECK (status IN ('pending', 'applied', 'dismissed', 'superseded', 'stale', 'failed', 'undone')),
	error       TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
) STRICT;

CREATE INDEX agent_proposals_by_chat ON agent_proposals(chat_id, kind, status);
