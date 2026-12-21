-- +goose Up
CREATE TABLE IF NOT EXISTS memory_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO memory_settings(key,value) VALUES('automatic','on') ON CONFLICT(key) DO NOTHING;
CREATE TABLE IF NOT EXISTS memory_pending (id TEXT PRIMARY KEY, payload_json TEXT NOT NULL, created_at TEXT NOT NULL);
-- +goose Down
DROP TABLE IF EXISTS memory_pending;
DROP TABLE IF EXISTS memory_settings;
