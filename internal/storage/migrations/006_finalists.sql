CREATE TABLE IF NOT EXISTS quota (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    value      INTEGER NOT NULL CHECK (value > 0),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT OR IGNORE INTO quota (id, value) VALUES (1, 1);

CREATE TABLE IF NOT EXISTS finalist_set (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    protocol_id   INTEGER NOT NULL REFERENCES protocol(id),
    quota         INTEGER NOT NULL CHECK (quota > 0),
    passing_score INTEGER NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS finalist (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    set_id         INTEGER NOT NULL REFERENCES finalist_set(id),
    participant_id INTEGER NOT NULL REFERENCES participant(id),
    total          INTEGER NOT NULL,
    place          INTEGER NOT NULL,
    UNIQUE (set_id, participant_id)
);