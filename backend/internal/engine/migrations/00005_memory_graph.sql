-- +goose Up
CREATE TABLE IF NOT EXISTS memory_categories (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, color TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS memory_nodes (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', category_id TEXT NOT NULL REFERENCES memory_categories(id),
 properties_json TEXT NOT NULL DEFAULT '{}', confidence REAL NOT NULL DEFAULT 0.5, importance REAL NOT NULL DEFAULT 0.5,
 created_at TEXT NOT NULL, updated_at TEXT NOT NULL, source_ref TEXT NOT NULL DEFAULT '', UNIQUE(category_id,name)
);
CREATE INDEX IF NOT EXISTS memory_nodes_name ON memory_nodes(name COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS memory_edges (
 id TEXT PRIMARY KEY, source_node TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE,
 target_node TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE, relationship TEXT NOT NULL,
 bidirectional INTEGER NOT NULL DEFAULT 0, confidence REAL NOT NULL DEFAULT 0.5, evidence_ref TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL,
 UNIQUE(source_node,target_node,relationship)
);
CREATE TABLE IF NOT EXISTS memory_embeddings (node_id TEXT PRIMARY KEY REFERENCES memory_nodes(id) ON DELETE CASCADE, model TEXT NOT NULL, vector BLOB NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS memory_sources (id TEXT PRIMARY KEY, kind TEXT NOT NULL, reference TEXT NOT NULL DEFAULT '', summary TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS memory_observations (id TEXT PRIMARY KEY, node_id TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE, content TEXT NOT NULL, confidence REAL NOT NULL, source_id TEXT REFERENCES memory_sources(id) ON DELETE SET NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS memory_history (id TEXT PRIMARY KEY, node_id TEXT NOT NULL, operation TEXT NOT NULL, snapshot_json TEXT NOT NULL DEFAULT '{}', created_at TEXT NOT NULL);
-- +goose Down
DROP TABLE IF EXISTS memory_history;
DROP TABLE IF EXISTS memory_observations;
DROP TABLE IF EXISTS memory_embeddings;
DROP TABLE IF EXISTS memory_edges;
DROP TABLE IF EXISTS memory_nodes;
DROP TABLE IF EXISTS memory_sources;
DROP TABLE IF EXISTS memory_categories;
