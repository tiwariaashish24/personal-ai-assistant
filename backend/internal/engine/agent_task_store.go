package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"database/sql"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var agentTaskMigrations embed.FS

type AgentTaskStep struct {
	Sequence  int             `json:"sequence"`
	ID        string          `json:"id,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	Name      string          `json:"name"`
	Status    TaskStatus      `json:"status"`
	Evidence  json.RawMessage `json:"evidence"`
	CreatedAt time.Time       `json:"createdAt"`
}

type AgentTaskRecord struct {
	ID                string          `json:"id"`
	CommandHash       string          `json:"commandHash"`
	Summary           string          `json:"summary"`
	Status            TaskStatus      `json:"status"`
	Priority          TaskPriority    `json:"priority"`
	RequiresUI        bool            `json:"requiresUi"`
	Route             string          `json:"route,omitempty"`
	RouteMs           int64           `json:"routeMs,omitempty"`
	ExecMs            int64           `json:"execMs,omitempty"`
	TotalMs           int64           `json:"totalMs,omitempty"`
	Plan              json.RawMessage `json:"plan"`
	ErrorCode         string          `json:"errorCode,omitempty"`
	CompletionSummary string          `json:"completionSummary,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	StartedAt         time.Time       `json:"startedAt,omitempty"`
	CompletedAt       time.Time       `json:"completedAt,omitempty"`
	UpdatedAt         time.Time       `json:"updatedAt"`
	Steps             []AgentTaskStep `json:"steps,omitempty"`
}

type AgentTaskApproval struct {
	ID          string    `json:"id"`
	TaskID      string    `json:"taskId,omitempty"`
	CommandHash string    `json:"commandHash"`
	Summary     string    `json:"summary"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
	ResolvedAt  time.Time `json:"resolvedAt,omitempty"`
}

type AgentTaskStore struct {
	db *sql.DB
}

type PersistedAgentPlanStep struct {
	ID        string    `json:"id"`
	Agent     AgentKind `json:"agent"`
	Tool      string    `json:"tool"`
	DependsOn []string  `json:"dependsOn,omitempty"`
}

type PersistedAgentPlan struct {
	Steps []PersistedAgentPlanStep `json:"steps"`
}

func OpenAgentTaskStore(path string) (*AgentTaskStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("agent task database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve agent task database path: %w", err)
		}
		if err := osMkdirAll(filepath.Dir(absolute)); err != nil {
			return nil, fmt.Errorf("create agent task database directory: %w", err)
		}
		path = absolute
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open agent task database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure agent task database: %w", err)
	}
	if _, err := db.Exec(`PRAGMA secure_delete = ON`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable secure local document deletion: %w", err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable foreign key constraints: %w", err)
	}
	migrationFS, err := fs.Sub(agentTaskMigrations, "migrations")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("load agent task migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrationFS)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure agent task migrations: %w", err)
	}
	if _, err := provider.Up(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate agent task database: %w", err)
	}
	store := &AgentTaskStore{db: db}
	if err := store.recoverInterrupted(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *AgentTaskStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *AgentTaskStore) SaveScheduledTask(task ScheduledTask) error {
	if s == nil || s.db == nil {
		return nil
	}
	if strings.TrimSpace(task.ID) == "" || task.CreatedAt.IsZero() {
		return errors.New("scheduled task id and creation time are required")
	}
	commandHash := taskCommandHash(task.Command)
	summary := taskSummary(task.Command)
	errorCode := taskErrorCode(task.Error, task.Status)
	completion := ""
	if task.Status == TaskCompleted {
		completion = "Backend operation completed; response content omitted from task history."
	}
	plan, _ := json.Marshal([]any{})
	evidence, _ := json.Marshal(map[string]any{
		"route":           task.Route,
		"errorCode":       errorCode,
		"durationMs":      task.TotalMs,
		"resultAvailable": task.Status == TaskCompleted,
	})
	now := time.Now().UTC()
	startedAt, completedAt := nullableTime(task.StartedAt), nullableTime(task.CompletedAt)
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin task history update: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
		INSERT INTO agent_tasks (
			id, command_hash, summary, status, priority, requires_ui, route,
			route_ms, exec_ms, total_ms, plan_json, error_code, completion_summary,
			created_at, started_at, completed_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status, route = excluded.route,
			route_ms = excluded.route_ms, exec_ms = excluded.exec_ms,
			total_ms = excluded.total_ms, error_code = excluded.error_code,
			completion_summary = excluded.completion_summary,
			started_at = COALESCE(excluded.started_at, agent_tasks.started_at),
			completed_at = excluded.completed_at, updated_at = excluded.updated_at
	`, task.ID, commandHash, summary, string(task.Status), int(task.Priority), task.RequiresUI,
		task.Route, task.RouteMs, task.ExecMs, task.TotalMs, string(plan), errorCode, completion,
		task.CreatedAt.UTC().Format(time.RFC3339Nano), startedAt, completedAt, now.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("save task history: %w", err)
	}
	var sequence int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_steps WHERE task_id = ?`, task.ID).Scan(&sequence); err != nil {
		return fmt.Errorf("allocate task step: %w", err)
	}
	var checkpointSequence int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_checkpoints WHERE task_id = ?`, task.ID).Scan(&checkpointSequence); err != nil {
		return fmt.Errorf("allocate task checkpoint: %w", err)
	}
	stepName := taskStepName(task.Status)
	if _, err := tx.Exec(`INSERT INTO agent_task_steps(task_id, sequence, name, status, evidence_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		task.ID, sequence, stepName, string(task.Status), string(evidence), now.Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("save task step: %w", err)
	}
	checkpoint, _ := json.Marshal(map[string]any{"status": task.Status, "route": task.Route, "errorCode": errorCode})
	if _, err := tx.Exec(`INSERT INTO agent_task_checkpoints(task_id, sequence, state_json, created_at) VALUES (?, ?, ?, ?)`,
		task.ID, checkpointSequence, string(checkpoint), now.Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("save task checkpoint: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit task history: %w", err)
	}
	return nil
}

func (s *AgentTaskStore) SaveAgentPlan(taskID string, plan AgentPlan) error {
	if s == nil || s.db == nil {
		return nil
	}
	steps := agentPlanSummaries(plan)
	encoded, err := json.Marshal(PersistedAgentPlan{Steps: steps})
	if err != nil {
		return fmt.Errorf("encode safe task plan: %w", err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin task plan update: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE agent_tasks SET plan_json = ?, updated_at = ? WHERE id = ?`, string(encoded), time.Now().UTC().Format(time.RFC3339Nano), taskID)
	if err != nil {
		return fmt.Errorf("save task plan: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return fmt.Errorf("task %q does not exist", taskID)
	}
	var sequence int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_steps WHERE task_id = ?`, taskID).Scan(&sequence); err != nil {
		return fmt.Errorf("allocate task plan steps: %w", err)
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	for index, step := range steps {
		evidence, _ := json.Marshal(map[string]any{"verification": "pending", "errorCode": ""})
		if _, err := tx.Exec(`INSERT INTO agent_task_steps(task_id, sequence, step_id, tool_name, name, status, evidence_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			taskID, sequence+index, step.ID, step.Tool, step.Tool, string(TaskQueued), string(evidence), stamp); err != nil {
			return fmt.Errorf("save task plan step: %w", err)
		}
		var checkpointSequence int
		if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_checkpoints WHERE task_id = ?`, taskID).Scan(&checkpointSequence); err != nil {
			return fmt.Errorf("allocate plan checkpoint: %w", err)
		}
		checkpoint, _ := json.Marshal(map[string]any{"stepId": step.ID, "status": TaskQueued, "tool": step.Tool})
		if _, err := tx.Exec(`INSERT INTO agent_task_checkpoints(task_id, sequence, state_json, created_at) VALUES (?, ?, ?, ?)`, taskID, checkpointSequence, string(checkpoint), stamp); err != nil {
			return fmt.Errorf("save plan checkpoint: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit task plan: %w", err)
	}
	return nil
}

func (s *AgentTaskStore) ReplaceAgentPlanStep(taskID string, step AgentPlanStep, reasonCode string) error {
	if s == nil || s.db == nil {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin safe plan replacement: %w", err)
	}
	defer tx.Rollback()
	var encoded string
	if err := tx.QueryRow(`SELECT plan_json FROM agent_tasks WHERE id = ?`, taskID).Scan(&encoded); err != nil {
		return fmt.Errorf("load persisted plan for replacement: %w", err)
	}
	persisted, err := decodePersistedAgentPlan([]byte(encoded))
	if err != nil {
		return fmt.Errorf("decode persisted plan for replacement: %w", err)
	}
	found := false
	for index := range persisted.Steps {
		if persisted.Steps[index].ID != step.ID {
			continue
		}
		persisted.Steps[index].Agent = step.Agent
		persisted.Steps[index].Tool = step.Tool
		persisted.Steps[index].DependsOn = append([]string(nil), step.DependsOn...)
		found = true
		break
	}
	if !found {
		return fmt.Errorf("plan step %q does not exist", step.ID)
	}
	updated, err := json.Marshal(persisted)
	if err != nil {
		return fmt.Errorf("encode replaced plan: %w", err)
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`UPDATE agent_tasks SET plan_json = ?, updated_at = ? WHERE id = ?`, string(updated), stamp, taskID); err != nil {
		return fmt.Errorf("save replaced plan: %w", err)
	}
	if _, err := tx.Exec(`UPDATE agent_task_steps SET tool_name = ?, name = ? WHERE task_id = ? AND step_id = ?`, step.Tool, step.Tool, taskID, step.ID); err != nil {
		return fmt.Errorf("update replaced plan step: %w", err)
	}
	var sequence int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_checkpoints WHERE task_id = ?`, taskID).Scan(&sequence); err != nil {
		return fmt.Errorf("allocate replan checkpoint: %w", err)
	}
	checkpoint, _ := json.Marshal(map[string]any{"stepId": step.ID, "tool": step.Tool, "status": "replanned", "reasonCode": boundedText(reasonCode, 64)})
	if _, err := tx.Exec(`INSERT INTO agent_task_checkpoints(task_id, sequence, state_json, created_at) VALUES (?, ?, ?, ?)`, taskID, sequence, string(checkpoint), stamp); err != nil {
		return fmt.Errorf("save replan checkpoint: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit replaced plan step: %w", err)
	}
	return nil
}

func decodePersistedAgentPlan(encoded []byte) (PersistedAgentPlan, error) {
	var plan PersistedAgentPlan
	encoded = bytes.TrimSpace(encoded)
	if len(encoded) == 0 {
		return plan, errors.New("persisted plan is empty")
	}
	if encoded[0] == '[' {
		if err := json.Unmarshal(encoded, &plan.Steps); err != nil {
			return PersistedAgentPlan{}, err
		}
		return plan, nil
	}
	if err := json.Unmarshal(encoded, &plan); err != nil {
		return PersistedAgentPlan{}, err
	}
	return plan, nil
}

func (s *AgentTaskStore) UpdateAgentStep(taskID, stepID, status, verification, errorCode string, latency time.Duration) error {
	return s.UpdateAgentStepWithEvidence(taskID, stepID, status, ToolVerificationResult{
		Status: verification, Method: "legacy_status", Summary: "Verification details were not supplied by this execution path.",
	}, errorCode, latency)
}

func (s *AgentTaskStore) UpdateAgentStepWithEvidence(taskID, stepID, status string, verification ToolVerificationResult, errorCode string, latency time.Duration) error {
	if s == nil || s.db == nil {
		return nil
	}
	verification = normalizeToolVerification(verification, verification.Preconditions)
	evidence, err := json.Marshal(map[string]any{
		"verification": verification.Status, "verificationDetails": verification,
		"errorCode": errorCode, "durationMs": latency.Milliseconds(),
	})
	if err != nil {
		return fmt.Errorf("encode task step evidence: %w", err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin task plan step update: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE agent_task_steps SET status = ?, evidence_json = ? WHERE task_id = ? AND step_id = ?`, status, string(evidence), taskID, stepID)
	if err != nil {
		return fmt.Errorf("update task plan step: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return fmt.Errorf("task step %q does not exist", stepID)
	}
	var sequence int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_checkpoints WHERE task_id = ?`, taskID).Scan(&sequence); err != nil {
		return fmt.Errorf("allocate step checkpoint: %w", err)
	}
	checkpoint, _ := json.Marshal(map[string]any{"stepId": stepID, "status": status, "verification": verification.Status, "verificationDetails": verification, "errorCode": errorCode, "durationMs": latency.Milliseconds()})
	if _, err := tx.Exec(`INSERT INTO agent_task_checkpoints(task_id, sequence, state_json, created_at) VALUES (?, ?, ?, ?)`, taskID, sequence, string(checkpoint), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("save step checkpoint: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit task plan step update: %w", err)
	}
	return nil
}

func (s *AgentTaskStore) CreateApproval(command, summary, taskID string, expiresAt time.Time) (AgentTaskApproval, error) {
	if s == nil || s.db == nil {
		return AgentTaskApproval{}, nil
	}
	id, err := newTaskID()
	if err != nil {
		return AgentTaskApproval{}, fmt.Errorf("create approval id: %w", err)
	}
	if strings.TrimSpace(summary) == "" {
		summary = taskSummary(command)
	}
	approval := AgentTaskApproval{
		ID: id, TaskID: taskID, CommandHash: taskCommandHash(command),
		Summary: summary, State: "pending", CreatedAt: time.Now().UTC(), ExpiresAt: expiresAt.UTC(),
	}
	tx, err := s.db.Begin()
	if err != nil {
		return AgentTaskApproval{}, fmt.Errorf("begin pending approval: %w", err)
	}
	defer tx.Rollback()
	var existingID, existingSummary, existingCreatedAt, existingExpiresAt string
	err = tx.QueryRow(`SELECT id, summary, created_at, expires_at FROM agent_task_approvals WHERE command_hash = ? AND state = 'pending' ORDER BY created_at DESC LIMIT 1`, approval.CommandHash).
		Scan(&existingID, &existingSummary, &existingCreatedAt, &existingExpiresAt)
	if err == nil {
		approval.ID, approval.Summary, approval.State = existingID, existingSummary, "pending"
		if approval.CreatedAt, err = time.Parse(time.RFC3339Nano, existingCreatedAt); err != nil {
			return AgentTaskApproval{}, fmt.Errorf("parse existing approval creation time: %w", err)
		}
		if approval.ExpiresAt, err = time.Parse(time.RFC3339Nano, existingExpiresAt); err != nil {
			return AgentTaskApproval{}, fmt.Errorf("parse existing approval expiry time: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return AgentTaskApproval{}, fmt.Errorf("commit existing approval lookup: %w", err)
		}
		return approval, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AgentTaskApproval{}, fmt.Errorf("find existing pending approval: %w", err)
	}
	_, err = tx.Exec(`
		INSERT INTO agent_task_approvals(id, task_id, command_hash, summary, state, created_at, expires_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?)
	`, approval.ID, approval.TaskID, approval.CommandHash, approval.Summary, approval.State,
		approval.CreatedAt.Format(time.RFC3339Nano), approval.ExpiresAt.Format(time.RFC3339Nano))
	if err != nil {
		return AgentTaskApproval{}, fmt.Errorf("save pending approval: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return AgentTaskApproval{}, fmt.Errorf("commit pending approval: %w", err)
	}
	return approval, nil
}

func (s *AgentTaskStore) ResolveApproval(id, state string) error {
	if s == nil || s.db == nil || id == "" {
		return nil
	}
	if state != "approved" && state != "cancelled" && state != "expired" {
		return fmt.Errorf("unsupported approval state %q", state)
	}
	result, err := s.db.Exec(`UPDATE agent_task_approvals SET state = ?, resolved_at = ? WHERE id = ? AND state = 'pending'`,
		state, time.Now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("resolve approval: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return nil
	}
	return nil
}

func (s *AgentTaskStore) RequiresReconfirmation(command string) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM agent_task_approvals WHERE command_hash = ? AND state = 'reconfirmation_required' LIMIT 1`, taskCommandHash(command)).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check approval recovery state: %w", err)
	}
	return true, nil
}

func (s *AgentTaskStore) ConsumeApproval(command string) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, fmt.Errorf("begin approval consumption: %w", err)
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRow(`SELECT id FROM agent_task_approvals WHERE command_hash = ? AND state = 'pending' AND expires_at > ? ORDER BY created_at DESC LIMIT 1`,
		taskCommandHash(command), time.Now().UTC().Format(time.RFC3339Nano)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find pending approval: %w", err)
	}
	if _, err := tx.Exec(`UPDATE agent_task_approvals SET state = 'approved', resolved_at = ? WHERE id = ? AND state = 'pending'`, time.Now().UTC().Format(time.RFC3339Nano), id); err != nil {
		return false, fmt.Errorf("consume pending approval: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit approval consumption: %w", err)
	}
	return true, nil
}

func (s *AgentTaskStore) ListTasks(limit int) ([]AgentTaskRecord, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id, command_hash, summary, status, priority, requires_ui, route, route_ms, exec_ms, total_ms, plan_json, error_code, completion_summary, created_at, started_at, completed_at, updated_at FROM agent_tasks ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list task history: %w", err)
	}
	defer rows.Close()
	var tasks []AgentTaskRecord
	for rows.Next() {
		var task AgentTaskRecord
		var status, createdAt, updatedAt string
		var plan string
		var startedAt, completedAt sql.NullString
		if err := rows.Scan(&task.ID, &task.CommandHash, &task.Summary, &status, &task.Priority, &task.RequiresUI, &task.Route, &task.RouteMs, &task.ExecMs, &task.TotalMs, &plan, &task.ErrorCode, &task.CompletionSummary, &createdAt, &startedAt, &completedAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan task history: %w", err)
		}
		task.Status = TaskStatus(status)
		task.Plan = json.RawMessage(plan)
		if err := parseTaskTimes(&task, createdAt, startedAt, completedAt, updatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task history: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close task history rows: %w", err)
	}
	for i := range tasks {
		steps, err := s.listSteps(tasks[i].ID)
		if err != nil {
			return nil, err
		}
		tasks[i].Steps = steps
	}
	return tasks, nil
}

func (s *AgentTaskStore) ListApprovals(limit int) ([]AgentTaskApproval, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.db.Exec(`UPDATE agent_task_approvals SET state = 'expired', resolved_at = ? WHERE state = 'pending' AND expires_at <= ?`, now, now); err != nil {
		return nil, fmt.Errorf("expire pending approvals: %w", err)
	}
	rows, err := s.db.Query(`SELECT id, COALESCE(task_id, ''), command_hash, summary, state, created_at, expires_at, resolved_at FROM agent_task_approvals ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending approvals: %w", err)
	}
	defer rows.Close()
	var approvals []AgentTaskApproval
	for rows.Next() {
		var approval AgentTaskApproval
		var createdAt, expiresAt string
		var resolvedAt sql.NullString
		if err := rows.Scan(&approval.ID, &approval.TaskID, &approval.CommandHash, &approval.Summary, &approval.State, &createdAt, &expiresAt, &resolvedAt); err != nil {
			return nil, fmt.Errorf("scan pending approval: %w", err)
		}
		var err error
		if approval.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("parse approval creation time: %w", err)
		}
		if approval.ExpiresAt, err = time.Parse(time.RFC3339Nano, expiresAt); err != nil {
			return nil, fmt.Errorf("parse approval expiry time: %w", err)
		}
		if resolvedAt.Valid {
			if approval.ResolvedAt, err = time.Parse(time.RFC3339Nano, resolvedAt.String); err != nil {
				return nil, fmt.Errorf("parse approval resolution time: %w", err)
			}
		}
		approvals = append(approvals, approval)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending approvals: %w", err)
	}
	return approvals, nil
}

func (s *AgentTaskStore) listSteps(taskID string) ([]AgentTaskStep, error) {
	rows, err := s.db.Query(`SELECT sequence, step_id, tool_name, name, status, evidence_json, created_at FROM agent_task_steps WHERE task_id = ? ORDER BY sequence`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task steps: %w", err)
	}
	defer rows.Close()
	var steps []AgentTaskStep
	for rows.Next() {
		var step AgentTaskStep
		var status, evidence, createdAt string
		if err := rows.Scan(&step.Sequence, &step.ID, &step.Tool, &step.Name, &status, &evidence, &createdAt); err != nil {
			return nil, fmt.Errorf("scan task step: %w", err)
		}
		step.Status = TaskStatus(status)
		step.Evidence = json.RawMessage(evidence)
		if step.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("parse task step time: %w", err)
		}
		steps = append(steps, step)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task steps: %w", err)
	}
	return steps, nil
}

func (s *AgentTaskStore) recoverInterrupted() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin task recovery: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id, status FROM agent_tasks WHERE status IN ('queued', 'running', 'waiting_for_approval')`)
	if err != nil {
		return fmt.Errorf("find interrupted tasks: %w", err)
	}
	type interrupted struct{ id, status string }
	var tasks []interrupted
	for rows.Next() {
		var task interrupted
		if err := rows.Scan(&task.id, &task.status); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read interrupted task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate interrupted tasks: %w", err)
	}
	_ = rows.Close()
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	for _, task := range tasks {
		if _, err := tx.Exec(`UPDATE agent_task_steps SET status = 'interrupted', evidence_json = '{"verification":"not_replayed_after_restart","errorCode":"crash_recovery"}' WHERE task_id = ? AND status IN ('queued', 'running')`, task.id); err != nil {
			return fmt.Errorf("mark interrupted task steps: %w", err)
		}
		if _, err := tx.Exec(`UPDATE agent_tasks SET status = 'interrupted', error_code = 'crash_recovery', completed_at = ?, updated_at = ? WHERE id = ?`, stamp, stamp, task.id); err != nil {
			return fmt.Errorf("mark interrupted task: %w", err)
		}
		var stepSequence, checkpointSequence int
		if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_steps WHERE task_id = ?`, task.id).Scan(&stepSequence); err != nil {
			return fmt.Errorf("allocate recovery step: %w", err)
		}
		if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), 0) + 1 FROM agent_task_checkpoints WHERE task_id = ?`, task.id).Scan(&checkpointSequence); err != nil {
			return fmt.Errorf("allocate recovery checkpoint: %w", err)
		}
		evidence := `{"reason":"process_restart","automaticReplay":false}`
		if _, err := tx.Exec(`INSERT INTO agent_task_steps(task_id, sequence, name, status, evidence_json, created_at) VALUES (?, ?, 'recovery review required', 'interrupted', ?, ?)`, task.id, stepSequence, evidence, stamp); err != nil {
			return fmt.Errorf("save recovery step: %w", err)
		}
		checkpoint := `{"status":"interrupted","automaticReplay":false}`
		if _, err := tx.Exec(`INSERT INTO agent_task_checkpoints(task_id, sequence, state_json, created_at) VALUES (?, ?, ?, ?)`, task.id, checkpointSequence, checkpoint, stamp); err != nil {
			return fmt.Errorf("save recovery checkpoint: %w", err)
		}
	}
	if _, err := tx.Exec(`UPDATE agent_task_approvals SET state = 'reconfirmation_required', resolved_at = ? WHERE state = 'pending'`, stamp); err != nil {
		return fmt.Errorf("require approval reconfirmation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit task recovery: %w", err)
	}
	return nil
}

func parseTaskTimes(task *AgentTaskRecord, createdAt string, startedAt, completedAt sql.NullString, updatedAt string) error {
	var err error
	if task.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return fmt.Errorf("parse task creation time: %w", err)
	}
	if task.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return fmt.Errorf("parse task update time: %w", err)
	}
	if startedAt.Valid {
		if task.StartedAt, err = time.Parse(time.RFC3339Nano, startedAt.String); err != nil {
			return fmt.Errorf("parse task start time: %w", err)
		}
	}
	if completedAt.Valid {
		if task.CompletedAt, err = time.Parse(time.RFC3339Nano, completedAt.String); err != nil {
			return fmt.Errorf("parse task completion time: %w", err)
		}
	}
	return nil
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func taskCommandHash(command string) string {
	hash := sha256.Sum256([]byte(commandFingerprint(command)))
	return hex.EncodeToString(hash[:])
}

func taskSummary(command string) string {
	lower := strings.ToLower(strings.TrimSpace(command))
	switch {
	case strings.Contains(lower, "whatsapp") || strings.Contains(lower, "message") || strings.Contains(lower, "sms"):
		return "Communication action"
	case strings.Contains(lower, "outlook") || strings.Contains(lower, "email") || strings.Contains(lower, "mail"):
		return "Email action"
	case strings.Contains(lower, "screen") || strings.Contains(lower, "window") || strings.Contains(lower, "button"):
		return "Desktop or screen task"
	case strings.Contains(lower, "file") || strings.HasPrefix(lower, "create ") || strings.HasPrefix(lower, "read ") || strings.HasPrefix(lower, "delete "):
		return "File operation"
	case strings.Contains(lower, "play") || strings.Contains(lower, "music") || strings.Contains(lower, "volume"):
		return "Media action"
	default:
		return "Assistant request"
	}
}

func taskStepName(status TaskStatus) string {
	switch status {
	case TaskQueued:
		return "request accepted"
	case TaskRunning:
		return "request executing"
	case TaskAwaitingApproval:
		return "awaiting user approval"
	case TaskCompleted:
		return "request completed"
	case TaskFailed:
		return "request failed"
	case TaskCancelled:
		return "request cancelled"
	case TaskTimedOut:
		return "request timed out"
	case TaskInterrupted:
		return "request interrupted"
	default:
		return "request state updated"
	}
}

func taskErrorCode(message string, status TaskStatus) string {
	lower := strings.ToLower(message)
	switch {
	case status == TaskInterrupted:
		return "crash_recovery"
	case status == TaskCancelled || strings.Contains(lower, "cancel"):
		return "cancelled"
	case status == TaskTimedOut || strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out"):
		return "timeout"
	case strings.Contains(lower, "permission") || strings.Contains(lower, "not permitted") || strings.Contains(lower, "denied"):
		return "permission_denied"
	case strings.Contains(lower, "provider") || strings.Contains(lower, "ollama") || strings.Contains(lower, "gemini"):
		return "provider_error"
	case status == TaskFailed:
		return "execution_error"
	default:
		return ""
	}
}

func osMkdirAll(path string) error {
	return os.MkdirAll(path, 0700)
}
