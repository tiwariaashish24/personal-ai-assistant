-- +goose Up
ALTER TABLE agent_task_steps ADD COLUMN step_id TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_task_steps ADD COLUMN tool_name TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX agent_task_steps_task_step_id
    ON agent_task_steps(task_id, step_id) WHERE step_id <> '';

-- +goose Down
DROP INDEX agent_task_steps_task_step_id;
ALTER TABLE agent_task_steps DROP COLUMN tool_name;
ALTER TABLE agent_task_steps DROP COLUMN step_id;
