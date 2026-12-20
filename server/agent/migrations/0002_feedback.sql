-- notify: the owner acted on this proposal or log (applied, dismissed,
-- undid, or an apply went stale or failed) and Rocky hasn't been told yet.
-- The next message carries a short note and clears it.
ALTER TABLE agent_proposals ADD COLUMN notify INTEGER NOT NULL DEFAULT 0;
