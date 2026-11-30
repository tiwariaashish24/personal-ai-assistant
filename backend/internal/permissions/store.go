package permissions

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	Allow   = "allow"
	Confirm = "confirm"
	Deny    = "deny"
)

type Entry struct {
	Action   string
	Resource string
	Decision string
}

type AuditEntry struct {
	ID        int64     `json:"id"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Decision  string    `json:"decision"`
	Status    string    `json:"status"`
	Detail    string    `json:"detail,omitempty"`
	LatencyMs int64     `json:"latencyMs,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type CachedApp struct {
	Name           string    `json:"name"`
	NormalizedName string    `json:"normalizedName"`
	Source         string    `json:"source"`
	ExecPath       string    `json:"execPath,omitempty"`
	AppID          string    `json:"appId,omitempty"`
	Arguments      string    `json:"arguments,omitempty"`
	ProcessName    string    `json:"processName,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("permission database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve permission database path: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			return nil, fmt.Errorf("create permission database directory: %w", err)
		}
		path = absolute
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open permission database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure permission database: %w", err)
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS permissions (
			action TEXT NOT NULL,
			resource TEXT NOT NULL,
			decision TEXT NOT NULL CHECK (decision IN ('allow', 'confirm', 'deny')),
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (action, resource)
		);
		CREATE TABLE IF NOT EXISTS execution_audit (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			action TEXT NOT NULL,
			target TEXT NOT NULL,
			decision TEXT NOT NULL,
			status TEXT NOT NULL,
			detail TEXT NOT NULL DEFAULT '',
			latency_ms INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS app_cache (
			normalized_name TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			source TEXT NOT NULL,
			exec_path TEXT NOT NULL DEFAULT '',
			app_id TEXT NOT NULL DEFAULT '',
			arguments TEXT NOT NULL DEFAULT '',
			process_name TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize permission database: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Initialize(workspace string) error {
	defaults := []Entry{
		{Action: "open_app", Resource: "*", Decision: Allow},
		{Action: "device_control", Resource: "*", Decision: Allow},
		{Action: "system_access", Resource: "*", Decision: Allow},
		{Action: "manage_apps", Resource: "*", Decision: Allow},
		{Action: "window_control", Resource: "*", Decision: Allow},
		{Action: "ui_automation", Resource: "*", Decision: Allow},
		{Action: "clipboard", Resource: "*", Decision: Allow},
		{Action: "file_operations", Resource: "*", Decision: Allow},
		{Action: "terminal_command", Resource: "*", Decision: Allow},
		{Action: "admin_elevation", Resource: "*", Decision: Confirm},
		{Action: "read_file", Resource: workspace, Decision: Allow},
		{Action: "create_file", Resource: workspace, Decision: Allow},
		{Action: "append_file", Resource: workspace, Decision: Allow},
		{Action: "delete_file", Resource: workspace, Decision: Confirm},
		{Action: "system_monitor", Resource: "*", Decision: Allow},
	}
	for _, entry := range defaults {
		if _, err := s.db.Exec(`
			INSERT OR IGNORE INTO permissions (action, resource, decision)
			VALUES (?, ?, ?)
		`, entry.Action, entry.Resource, entry.Decision); err != nil {
			return fmt.Errorf("initialize %s permission: %w", entry.Action, err)
		}
	}
	return nil
}

func (s *Store) Decision(action, resource string) (string, error) {
	var decision string
	err := s.db.QueryRow(
		`SELECT decision FROM permissions WHERE action = ? AND resource = ?`,
		action, resource,
	).Scan(&decision)
	if err == nil {
		return decision, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read %s permission: %w", action, err)
	}
	err = s.db.QueryRow(
		`SELECT decision FROM permissions WHERE action = ? AND resource = '*'`,
		action,
	).Scan(&decision)
	if errors.Is(err, sql.ErrNoRows) {
		return Deny, nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s default permission: %w", action, err)
	}
	return decision, nil
}

func (s *Store) Set(action, resource, decision string) error {
	if action == "" || resource == "" {
		return errors.New("permission action and resource are required")
	}
	if decision != Allow && decision != Confirm && decision != Deny {
		return fmt.Errorf("unsupported permission decision %q", decision)
	}
	_, err := s.db.Exec(`
		INSERT INTO permissions (action, resource, decision, updated_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(action, resource) DO UPDATE SET
			decision = excluded.decision,
			updated_at = CURRENT_TIMESTAMP
	`, action, resource, decision)
	if err != nil {
		return fmt.Errorf("save %s permission: %w", action, err)
	}
	return nil
}

func (s *Store) ReadFolderDecision(filePath string) (string, error) {
	rows, err := s.db.Query(`SELECT resource, decision FROM permissions WHERE action = 'read_file'`)
	if err != nil {
		return "", fmt.Errorf("list approved read folders: %w", err)
	}
	defer rows.Close()

	bestRoot := ""
	bestDecision := Deny
	for rows.Next() {
		var root string
		var decision string
		if err := rows.Scan(&root, &decision); err != nil {
			return "", fmt.Errorf("read approved folder: %w", err)
		}
		if root == "*" {
			continue
		}
		relative, err := filepath.Rel(root, filePath)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			if len(root) > len(bestRoot) || (len(root) == len(bestRoot) && decision == Deny) {
				bestRoot = root
				bestDecision = decision
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate approved read folders: %w", err)
	}
	if bestRoot == "" {
		return Deny, nil
	}
	return bestDecision, nil
}

func (s *Store) List() ([]Entry, error) {
	rows, err := s.db.Query(`SELECT action, resource, decision FROM permissions ORDER BY action, resource`)
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", err)
	}
	defer rows.Close()

	var entries []Entry
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.Action, &entry.Resource, &entry.Decision); err != nil {
			return nil, fmt.Errorf("read permission: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permissions: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Action == entries[j].Action {
			return entries[i].Resource < entries[j].Resource
		}
		return entries[i].Action < entries[j].Action
	})
	return entries, nil
}

func (s *Store) Revoke(action, resource string) error {
	action = strings.TrimSpace(action)
	if action == "" {
		return errors.New("permission action is required")
	}
	if resource == "" {
		resource = "*"
	}
	return s.Set(action, resource, Deny)
}

func (s *Store) RevokeAllDesktop() error {
	for _, action := range []string{
		"open_app", "device_control", "system_access", "manage_apps",
		"window_control", "ui_automation", "clipboard",
		"file_operations", "terminal_command", "admin_elevation",
	} {
		if err := s.Set(action, "*", Deny); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) RecordAudit(entry AuditEntry) error {
	action := strings.TrimSpace(entry.Action)
	if action == "" {
		return errors.New("audit action is required")
	}
	target := strings.TrimSpace(entry.Target)
	if len(target) > 240 {
		target = target[:240]
	}
	detail := strings.TrimSpace(entry.Detail)
	if len(detail) > 400 {
		detail = detail[:400]
	}
	decision := strings.TrimSpace(entry.Decision)
	if decision == "" {
		decision = Allow
	}
	status := strings.TrimSpace(entry.Status)
	if status == "" {
		status = "completed"
	}
	_, err := s.db.Exec(`
		INSERT INTO execution_audit (action, target, decision, status, detail, latency_ms)
		VALUES (?, ?, ?, ?, ?, ?)
	`, action, target, decision, status, detail, entry.LatencyMs)
	if err != nil {
		return fmt.Errorf("record execution audit: %w", err)
	}
	_, _ = s.db.Exec(`
		DELETE FROM execution_audit
		WHERE id NOT IN (SELECT id FROM execution_audit ORDER BY id DESC LIMIT 2000)
	`)
	return nil
}

func (s *Store) ListAudit(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := s.db.Query(`
		SELECT id, action, target, decision, status, detail, latency_ms, created_at
		FROM execution_audit
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list execution audit: %w", err)
	}
	defer rows.Close()

	var entries []AuditEntry
	for rows.Next() {
		var entry AuditEntry
		var createdRaw string
		if err := rows.Scan(&entry.ID, &entry.Action, &entry.Target, &entry.Decision, &entry.Status, &entry.Detail, &entry.LatencyMs, &createdRaw); err != nil {
			return nil, fmt.Errorf("scan execution audit: %w", err)
		}
		if parsed, err := time.Parse("2006-01-02 15:04:05", createdRaw); err == nil {
			entry.CreatedAt = parsed.UTC()
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) SaveAppCache(entries []CachedApp) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin app cache transaction: %w", err)
	}
	stmt, err := tx.Prepare(`
		INSERT INTO app_cache (normalized_name, name, source, exec_path, app_id, arguments, process_name, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(normalized_name) DO UPDATE SET
			name = excluded.name,
			source = excluded.source,
			exec_path = excluded.exec_path,
			app_id = excluded.app_id,
			arguments = excluded.arguments,
			process_name = excluded.process_name,
			updated_at = CURRENT_TIMESTAMP
	`)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare app cache insert: %w", err)
	}
	defer stmt.Close()

	for _, entry := range entries {
		norm := strings.ToLower(strings.TrimSpace(entry.NormalizedName))
		if norm == "" {
			norm = strings.ToLower(strings.TrimSpace(entry.Name))
		}
		if norm == "" {
			continue
		}
		if _, err := stmt.Exec(norm, entry.Name, entry.Source, entry.ExecPath, entry.AppID, entry.Arguments, entry.ProcessName); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("save cached app %s: %w", entry.Name, err)
		}
	}
	return tx.Commit()
}

func (s *Store) LoadAppCache() ([]CachedApp, error) {
	rows, err := s.db.Query(`
		SELECT normalized_name, name, source, exec_path, app_id, arguments, process_name, updated_at
		FROM app_cache
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("load app cache: %w", err)
	}
	defer rows.Close()

	var apps []CachedApp
	for rows.Next() {
		var item CachedApp
		var updatedRaw string
		if err := rows.Scan(&item.NormalizedName, &item.Name, &item.Source, &item.ExecPath, &item.AppID, &item.Arguments, &item.ProcessName, &updatedRaw); err != nil {
			return nil, fmt.Errorf("scan cached app: %w", err)
		}
		if parsed, err := time.Parse("2006-01-02 15:04:05", updatedRaw); err == nil {
			item.UpdatedAt = parsed.UTC()
		}
		apps = append(apps, item)
	}
	return apps, rows.Err()
}

func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close permission database: %w", err)
	}
	return nil
}
