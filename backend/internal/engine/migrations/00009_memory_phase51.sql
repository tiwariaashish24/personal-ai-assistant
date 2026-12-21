-- +goose Up
CREATE TABLE IF NOT EXISTS user_profiles (
    id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL DEFAULT '',
    preferred_name TEXT NOT NULL DEFAULT '',
    education TEXT NOT NULL DEFAULT '',
    background TEXT NOT NULL DEFAULT '',
    interests TEXT NOT NULL DEFAULT '',
    preferred_language TEXT NOT NULL DEFAULT 'English',
    response_length TEXT NOT NULL DEFAULT 'concise',
    expertise_level TEXT NOT NULL DEFAULT 'intermediate',
    coding_languages TEXT NOT NULL DEFAULT '',
    dev_tools TEXT NOT NULL DEFAULT '',
    operating_system TEXT NOT NULL DEFAULT 'Windows',
    communication_style TEXT NOT NULL DEFAULT 'direct',
    learning_preferences TEXT NOT NULL DEFAULT '',
    personalization_enabled INTEGER NOT NULL DEFAULT 1,
    is_active INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
INSERT INTO user_profiles(id, is_active, created_at, updated_at)
VALUES('default', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')
ON CONFLICT(id) DO NOTHING;

CREATE TABLE IF NOT EXISTS memory_project_checkpoints (
    id TEXT PRIMARY KEY,
    profile_id TEXT NOT NULL DEFAULT 'default' REFERENCES user_profiles(id) ON DELETE CASCADE,
    project_name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    repo_ref TEXT NOT NULL DEFAULT '',
    tech_stack TEXT NOT NULL DEFAULT '',
    architecture_decisions TEXT NOT NULL DEFAULT '',
    current_phase TEXT NOT NULL DEFAULT '',
    last_completed_task TEXT NOT NULL DEFAULT '',
    active_task TEXT NOT NULL DEFAULT '',
    pending_tasks_json TEXT NOT NULL DEFAULT '[]',
    known_errors_json TEXT NOT NULL DEFAULT '[]',
    previous_solutions_json TEXT NOT NULL DEFAULT '[]',
    file_refs_json TEXT NOT NULL DEFAULT '[]',
    next_action TEXT NOT NULL DEFAULT '',
    last_activity_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(profile_id, project_name)
);
CREATE INDEX IF NOT EXISTS memory_checkpoints_activity_idx ON memory_project_checkpoints(profile_id, last_activity_at DESC);

CREATE TABLE IF NOT EXISTS memory_conversation_summaries (
    id TEXT PRIMARY KEY,
    profile_id TEXT NOT NULL DEFAULT 'default' REFERENCES user_profiles(id) ON DELETE CASCADE,
    session_id TEXT NOT NULL,
    project_name TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    facts_json TEXT NOT NULL DEFAULT '[]',
    decisions_json TEXT NOT NULL DEFAULT '[]',
    pending_json TEXT NOT NULL DEFAULT '[]',
    open_questions_json TEXT NOT NULL DEFAULT '[]',
    goals_json TEXT NOT NULL DEFAULT '[]',
    corrections_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(profile_id, session_id)
);
CREATE INDEX IF NOT EXISTS memory_summaries_updated_idx ON memory_conversation_summaries(profile_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS memory_category_controls (
    category TEXT PRIMARY KEY,
    enabled INTEGER NOT NULL DEFAULT 1
);

-- +goose Down
DROP TABLE IF EXISTS memory_category_controls;
DROP TABLE IF EXISTS memory_conversation_summaries;
DROP TABLE IF EXISTS memory_project_checkpoints;
DROP TABLE IF EXISTS user_profiles;
