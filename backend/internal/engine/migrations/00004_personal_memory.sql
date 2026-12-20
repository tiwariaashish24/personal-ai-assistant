-- +goose Up
CREATE TABLE IF NOT EXISTS memories (
    id TEXT PRIMARY KEY,
    category TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'long_term',
    content TEXT NOT NULL,
    importance REAL NOT NULL DEFAULT 0.5,
    confidence REAL NOT NULL DEFAULT 0.5,
    source TEXT NOT NULL DEFAULT 'user',
    source_ref TEXT NOT NULL DEFAULT '',
    expires_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    accessed_at TEXT NOT NULL DEFAULT '',
    UNIQUE(category, content)
);
CREATE INDEX IF NOT EXISTS memories_category_updated ON memories(category, updated_at DESC);
CREATE INDEX IF NOT EXISTS memories_kind_expiry ON memories(kind, expires_at);
CREATE TABLE IF NOT EXISTS memory_updates (
    id TEXT PRIMARY KEY,
    memory_id TEXT NOT NULL,
    operation TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS memory_access_logs (
    id TEXT PRIMARY KEY,
    memory_id TEXT NOT NULL,
    query_hash TEXT NOT NULL,
    created_at TEXT NOT NULL
);
-- +goose Down
DROP TABLE IF EXISTS memory_access_logs;
DROP TABLE IF EXISTS memory_updates;
DROP TABLE IF EXISTS memories;
