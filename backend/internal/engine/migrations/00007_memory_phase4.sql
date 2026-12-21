-- +goose Up
CREATE TABLE IF NOT EXISTS memory_node_meta (
    node_id TEXT PRIMARY KEY REFERENCES memory_nodes(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'active',
    superseded_by TEXT NOT NULL DEFAULT '',
    access_count INTEGER NOT NULL DEFAULT 0,
    last_accessed_at TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    sensitive INTEGER NOT NULL DEFAULT 0,
    source_conversation TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS memory_conflicts (
    id TEXT PRIMARY KEY,
    node_id TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE,
    existing_value TEXT NOT NULL,
    proposed_value TEXT NOT NULL,
    proposed_json TEXT NOT NULL,
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    created_at TEXT NOT NULL,
    resolved_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS memory_node_access (
    id TEXT PRIMARY KEY,
    node_id TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE,
    query_summary TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS memory_history_node_created ON memory_history(node_id, created_at DESC);
CREATE INDEX IF NOT EXISTS memory_node_access_node_created ON memory_node_access(node_id, created_at DESC);
CREATE INDEX IF NOT EXISTS memory_conflicts_status_created ON memory_conflicts(status, created_at DESC);
CREATE INDEX IF NOT EXISTS memory_pending_created ON memory_pending(created_at DESC);

INSERT INTO memory_settings(key, value) VALUES('require_approval_sensitive', 'on') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_settings(key, value) VALUES('max_context_chars', '2400') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_settings(key, value) VALUES('stale_days', '90') ON CONFLICT(key) DO NOTHING;

-- +goose Down
DROP INDEX IF EXISTS memory_pending_created;
DROP INDEX IF EXISTS memory_conflicts_status_created;
DROP INDEX IF EXISTS memory_node_access_node_created;
DROP INDEX IF EXISTS memory_history_node_created;
DROP TABLE IF EXISTS memory_node_access;
DROP TABLE IF EXISTS memory_conflicts;
DROP TABLE IF EXISTS memory_node_meta;
