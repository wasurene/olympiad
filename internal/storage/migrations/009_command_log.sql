ALTER TABLE command_log ADD COLUMN command_type TEXT;
ALTER TABLE command_log ADD COLUMN request_hash TEXT;
ALTER TABLE command_log ADD COLUMN status_code INTEGER NOT NULL DEFAULT 200;
ALTER TABLE command_log ADD COLUMN profile TEXT;

CREATE TABLE IF NOT EXISTS failure_log (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    moment     TEXT NOT NULL DEFAULT (datetime('now')),
    profile    TEXT,
    command_id TEXT,
    object     TEXT,
    reason     TEXT NOT NULL
);