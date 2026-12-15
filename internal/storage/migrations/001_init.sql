CREATE TABLE IF NOT EXISTS participant (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    code       TEXT NOT NULL UNIQUE,
    order_num  INTEGER NOT NULL,
    active     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS round (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    code       TEXT NOT NULL UNIQUE,
    order_num  INTEGER NOT NULL,
    max_points INTEGER NOT NULL CHECK (max_points >= 0),
    active     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS score (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    participant_id INTEGER NOT NULL REFERENCES participant(id),
    round_id       INTEGER NOT NULL REFERENCES round(id),
    value          INTEGER CHECK (value IS NULL OR value >= 0),
    version        INTEGER NOT NULL DEFAULT 1,
    created_at     TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (participant_id, round_id, version)
);

CREATE TABLE IF NOT EXISTS protocol (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    code         TEXT NOT NULL UNIQUE,
    published_at TEXT,
    state        TEXT NOT NULL DEFAULT 'draft'
                 CHECK (state IN ('draft','published'))
);

CREATE TABLE IF NOT EXISTS result (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    protocol_id    INTEGER NOT NULL REFERENCES protocol(id),
    participant_id INTEGER NOT NULL REFERENCES participant(id),
    total          INTEGER NOT NULL,
    place          INTEGER NOT NULL,
    UNIQUE (protocol_id, participant_id)
);

CREATE TABLE IF NOT EXISTS appeal (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    score_id      INTEGER NOT NULL REFERENCES score(id),
    request       TEXT NOT NULL,
    justification TEXT,
    decision      TEXT NOT NULL DEFAULT 'pending'
                  CHECK (decision IN ('pending','accepted','rejected')),
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    decided_at    TEXT
);

CREATE TABLE IF NOT EXISTS operation_history (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    moment      TEXT NOT NULL DEFAULT (datetime('now')),
    profile     TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id   INTEGER,
    old_state   TEXT,
    new_state   TEXT
);

CREATE TABLE IF NOT EXISTS command_log (
    command_id TEXT PRIMARY KEY,
    response   TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);