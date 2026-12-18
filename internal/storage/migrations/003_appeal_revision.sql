CREATE TABLE IF NOT EXISTS appeal_revision (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    appeal_id     INTEGER NOT NULL REFERENCES appeal(id),
    version       INTEGER NOT NULL,
    request       TEXT NOT NULL,
    justification TEXT,
    return_reason TEXT,
    saved_at      TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (appeal_id, version)
);