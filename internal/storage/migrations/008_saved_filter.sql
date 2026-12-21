CREATE TABLE IF NOT EXISTS saved_filter (
    code          TEXT PRIMARY KEY,
    criteria      TEXT NOT NULL,
    protocol_from INTEGER NOT NULL REFERENCES protocol(id),
    protocol_to   INTEGER NOT NULL REFERENCES protocol(id),
    version_key   TEXT NOT NULL,
    snapshot      TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);