-- +goose Up
CREATE TABLE agent_tasks (
    id TEXT PRIMARY KEY,
    command_hash TEXT NOT NULL,
    summary TEXT NOT NULL,
    status TEXT NOT NULL,
    priority INTEGER NOT NULL,
    requires_ui INTEGER NOT NULL DEFAULT 0,
    route TEXT NOT NULL DEFAULT '',
    route_ms INTEGER NOT NULL DEFAULT 0,
    exec_ms INTEGER NOT NULL DEFAULT 0,
    total_ms INTEGER NOT NULL DEFAULT 0,
    plan_json TEXT NOT NULL DEFAULT '[]',
    error_code TEXT NOT NULL DEFAULT '',
    completion_summary TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    started_at TEXT,
    completed_at TEXT,
    updated_at TEXT NOT NULL
);

CREATE INDEX agent_tasks_created_at_idx ON agent_tasks(created_at DESC);
CREATE INDEX agent_tasks_status_idx ON agent_tasks(status);

CREATE TABLE agent_task_steps (
    task_id TEXT NOT NULL REFERENCES agent_tasks(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL,
    evidence_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL,
    PRIMARY KEY (task_id, sequence)
);

CREATE TABLE agent_task_checkpoints (
    task_id TEXT NOT NULL REFERENCES agent_tasks(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    state_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (task_id, sequence)
);

CREATE TABLE agent_task_approvals (
    id TEXT PRIMARY KEY,
    task_id TEXT REFERENCES agent_tasks(id) ON DELETE SET NULL,
    command_hash TEXT NOT NULL,
    summary TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending', 'approved', 'cancelled', 'expired', 'reconfirmation_required')),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    resolved_at TEXT
);

CREATE INDEX agent_task_approvals_state_idx ON agent_task_approvals(state, created_at DESC);

-- +goose Down
DROP TABLE agent_task_approvals;
DROP TABLE agent_task_checkpoints;
DROP TABLE agent_task_steps;
DROP TABLE agent_tasks;
