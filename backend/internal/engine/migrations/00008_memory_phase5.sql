-- +goose Up
CREATE TABLE IF NOT EXISTS memory_episodes (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL DEFAULT 'conversation',
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    occurred_at TEXT NOT NULL,
    source_ref TEXT NOT NULL DEFAULT '',
    node_ids_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS memory_episodes_occurred_idx ON memory_episodes(occurred_at DESC);
CREATE INDEX IF NOT EXISTS memory_episodes_kind_idx ON memory_episodes(kind, occurred_at DESC);

CREATE TABLE IF NOT EXISTS memory_episode_links (
    episode_id TEXT NOT NULL REFERENCES memory_episodes(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES memory_nodes(id) ON DELETE CASCADE,
    relationship TEXT NOT NULL DEFAULT 'MENTIONS',
    PRIMARY KEY (episode_id, node_id)
);

CREATE TABLE IF NOT EXISTS memory_routines (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    trigger_pattern TEXT NOT NULL UNIQUE,
    actions_json TEXT NOT NULL DEFAULT '[]',
    frequency TEXT NOT NULL DEFAULT 'occasional',
    confidence REAL NOT NULL DEFAULT 0.3,
    observation_count INTEGER NOT NULL DEFAULT 1,
    confirmed INTEGER NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 1,
    last_seen_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS memory_routines_obs_idx ON memory_routines(observation_count DESC, last_seen_at DESC);

CREATE TABLE IF NOT EXISTS memory_suggestions (
    id TEXT PRIMARY KEY,
    fingerprint TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    reason TEXT NOT NULL,
    memory_refs_json TEXT NOT NULL DEFAULT '[]',
    confidence REAL NOT NULL DEFAULT 0.5,
    priority TEXT NOT NULL DEFAULT 'normal',
    suggested_action TEXT NOT NULL DEFAULT '',
    requires_approval INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'open',
    snoozed_until TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    resolved_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS memory_suggestions_status_idx ON memory_suggestions(status, priority, created_at DESC);

CREATE TABLE IF NOT EXISTS memory_consolidation_runs (
    id TEXT PRIMARY KEY,
    status TEXT NOT NULL,
    duplicates_found INTEGER NOT NULL DEFAULT 0,
    links_suggested INTEGER NOT NULL DEFAULT 0,
    outdated_found INTEGER NOT NULL DEFAULT 0,
    episodes_grouped INTEGER NOT NULL DEFAULT 0,
    summary TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS memory_consolidation_created_idx ON memory_consolidation_runs(created_at DESC);

CREATE TABLE IF NOT EXISTS memory_proactive_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
INSERT INTO memory_proactive_settings(key, value) VALUES('global_enabled', 'on') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('consolidation_enabled', 'on') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('consolidation_interval_minutes', '30') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('proactive_enabled', 'on') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('briefing_enabled', 'off') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('briefing_time', '09:00') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('briefing_frequency', 'daily') ON CONFLICT(key) DO NOTHING;
INSERT INTO memory_proactive_settings(key, value) VALUES('last_briefing_date', '') ON CONFLICT(key) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS memory_proactive_settings;
DROP TABLE IF EXISTS memory_consolidation_runs;
DROP TABLE IF EXISTS memory_suggestions;
DROP TABLE IF EXISTS memory_routines;
DROP TABLE IF EXISTS memory_episode_links;
DROP TABLE IF EXISTS memory_episodes;
