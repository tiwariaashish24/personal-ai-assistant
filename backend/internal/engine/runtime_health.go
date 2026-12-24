package engine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// BackendBuildVersion is verified by Electron during the startup handshake.
	BackendBuildVersion = "6.1.0"
	// BackendRequiredSchemaVersion is the minimum goose migration version expected.
	BackendRequiredSchemaVersion int64 = 11
)

var backendStartTime = time.Now().UTC()

// BackendHealth describes the running Go backend version, database schema,
// process location, resource stats, and available Phase 6.1 capabilities.
type BackendHealth struct {
	BuildVersion          string   `json:"buildVersion"`
	SchemaVersion         int64    `json:"schemaVersion"`
	RequiredSchemaVersion int64    `json:"requiredSchemaVersion"`
	MigrationsOK          bool     `json:"migrationsOk"`
	MigrationError        string   `json:"migrationError,omitempty"`
	PID                   int      `json:"pid"`
	ExecutablePath        string   `json:"executablePath"`
	DBPath                string   `json:"dbPath"`
	IsTempGoBuild         bool     `json:"isTempGoBuild"`
	UptimeMs              int64    `json:"uptimeMs"`
	HeapAllocMB           float64  `json:"heapAllocMb"`
	SysMB                 float64  `json:"sysMb"`
	GoVersion             string   `json:"goVersion"`
	Platform              string   `json:"platform"`
	Capabilities          []string `json:"capabilities"`
}

func (s *AgentTaskStore) SchemaVersion(ctx context.Context) (int64, error) {
	if s == nil || s.db == nil {
		return 0, os.ErrInvalid
	}
	var ver int64
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = 1`).Scan(&ver); err != nil {
		return 0, err
	}
	return ver, nil
}

// HealthCheck reports the live backend version, database schema compatibility,
// and active capabilities for the Electron handshake.
func (e *Engine) HealthCheck(ctx context.Context, dbPath string) BackendHealth {
	exePath, _ := os.Executable()
	cleanExe := filepath.Clean(exePath)
	lowerExe := strings.ToLower(cleanExe)
	isTempBuild := filepath.IsAbs(cleanExe) && (strings.Contains(lowerExe, "go-build") || strings.Contains(lowerExe, `\temp\`) || strings.Contains(lowerExe, "/tmp/"))

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	h := BackendHealth{
		BuildVersion:          BackendBuildVersion,
		RequiredSchemaVersion: BackendRequiredSchemaVersion,
		PID:                   os.Getpid(),
		ExecutablePath:        cleanExe,
		DBPath:                dbPath,
		IsTempGoBuild:         isTempBuild,
		UptimeMs:              time.Since(backendStartTime).Milliseconds(),
		HeapAllocMB:           float64(mem.HeapAlloc) / (1024 * 1024),
		SysMB:                 float64(mem.Sys) / (1024 * 1024),
		GoVersion:             runtime.Version(),
		Platform:              runtime.GOOS + "/" + runtime.GOARCH,
		Capabilities: []string{
			"document_intelligence",
			"fts5_hybrid_search",
			"windows_search_fallback",
			"index_pause_resume_cancel",
			"windows_ocr_pdf",
			"pdf_page_render",
			"document_creation",
			"document_revisions",
			"multi_doc_chat",
			"persistent_memory_v52",
			"mcp_hub",
		},
	}
	if e != nil && e.agentTasks != nil {
		ver, err := e.agentTasks.SchemaVersion(ctx)
		if err != nil {
			h.MigrationError = err.Error()
		} else {
			h.SchemaVersion = ver
			h.MigrationsOK = ver >= BackendRequiredSchemaVersion
			if !h.MigrationsOK {
				h.MigrationError = "database schema version is older than required"
			}
		}
	} else {
		h.MigrationError = "task store not initialized"
	}
	return h
}
