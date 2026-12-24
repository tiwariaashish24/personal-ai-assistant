package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DocIndexControlState exposes pause/resume/cancel status for background indexing.
type DocIndexControlState struct {
	State         string `json:"state"` // idle, running, paused, cancelling
	CurrentFile   string `json:"currentFile,omitempty"`
	Scanned       int    `json:"scanned"`
	Indexed       int    `json:"indexed"`
	Failed        int    `json:"failed"`
	LastSource    string `json:"lastSource,omitempty"` // windows_search or walk_dir
	LastUpdatedAt string `json:"lastUpdatedAt"`
}

type docIndexController struct {
	mu      sync.Mutex
	state   string
	paused  bool
	cancel  context.CancelFunc
	current string
	scanned int
	indexed int
	failed  int
	source  string
	updated time.Time
}

var globalDocIdxCtrl = &docIndexController{state: "idle", updated: time.Now().UTC()}

func (c *docIndexController) snapshot() DocIndexControlState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return DocIndexControlState{
		State:         c.state,
		CurrentFile:   c.current,
		Scanned:       c.scanned,
		Indexed:       c.indexed,
		Failed:        c.failed,
		LastSource:    c.source,
		LastUpdatedAt: c.updated.UTC().Format(time.RFC3339),
	}
}

func (c *docIndexController) waitIfPaused(ctx context.Context) error {
	for {
		c.mu.Lock()
		p := c.paused
		c.mu.Unlock()
		if !p {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (s *DocIntelStore) IndexControlState() DocIndexControlState {
	return globalDocIdxCtrl.snapshot()
}

func (s *DocIntelStore) PauseIndex() DocIndexControlState {
	globalDocIdxCtrl.mu.Lock()
	globalDocIdxCtrl.paused = true
	if globalDocIdxCtrl.state == "running" {
		globalDocIdxCtrl.state = "paused"
	}
	globalDocIdxCtrl.updated = time.Now().UTC()
	globalDocIdxCtrl.mu.Unlock()
	return globalDocIdxCtrl.snapshot()
}

func (s *DocIntelStore) ResumeIndex() DocIndexControlState {
	globalDocIdxCtrl.mu.Lock()
	globalDocIdxCtrl.paused = false
	if globalDocIdxCtrl.state == "paused" {
		globalDocIdxCtrl.state = "running"
	}
	globalDocIdxCtrl.updated = time.Now().UTC()
	globalDocIdxCtrl.mu.Unlock()
	return globalDocIdxCtrl.snapshot()
}

func (s *DocIntelStore) CancelIndex() DocIndexControlState {
	globalDocIdxCtrl.mu.Lock()
	cancel := globalDocIdxCtrl.cancel
	globalDocIdxCtrl.paused = false
	if cancel != nil {
		globalDocIdxCtrl.state = "cancelling"
	} else {
		globalDocIdxCtrl.state = "idle"
	}
	globalDocIdxCtrl.updated = time.Now().UTC()
	globalDocIdxCtrl.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return globalDocIdxCtrl.snapshot()
}

// DriveInfo describes an available local drive that the user may explicitly authorize.
type DriveInfo struct {
	Path      string `json:"path"`
	Label     string `json:"label,omitempty"`
	Ready     bool   `json:"ready"`
	TotalGB   int64  `json:"totalGb,omitempty"`
	FreeGB    int64  `json:"freeGb,omitempty"`
}

func (s *DocIntelStore) ListAvailableDrives(ctx context.Context) []DriveInfo {
	if runtime.GOOS != "windows" {
		return []DriveInfo{{Path: "/", Ready: true}}
	}
	out := []DriveInfo{}
	for c := 'C'; c <= 'Z'; c++ {
		p := fmt.Sprintf("%c:\\", c)
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			out = append(out, DriveInfo{Path: p, Ready: true})
		}
	}
	// Best-effort drive labels / free space via PowerShell CIM (bounded 3s).
	psCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(psCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`Get-PSDrive -PSProvider FileSystem | Select-Object Root,Description,@{N='FreeGB';E={[math]::Round($_.Free/1GB)}},@{N='UsedGB';E={[math]::Round($_.Used/1GB)}} | ConvertTo-Json -Compress`)
	if raw, err := cmd.Output(); err == nil && len(raw) > 0 {
		type psDrive struct {
			Root        string `json:"Root"`
			Description string `json:"Description"`
			FreeGB      int64  `json:"FreeGB"`
			UsedGB      int64  `json:"UsedGB"`
		}
		var list []psDrive
		if json.Unmarshal(raw, &list) != nil {
			var single psDrive
			if json.Unmarshal(raw, &single) == nil && single.Root != "" {
				list = []psDrive{single}
			}
		}
		if len(list) > 0 {
			enriched := make([]DriveInfo, 0, len(list))
			for _, d := range list {
				if d.Root == "" {
					continue
				}
				enriched = append(enriched, DriveInfo{
					Path:    d.Root,
					Label:   d.Description,
					Ready:   true,
					FreeGB:  d.FreeGB,
					TotalGB: d.FreeGB + d.UsedGB,
				})
			}
			return enriched
		}
	}
	return out
}

// DiscoverViaWindowsSearch queries the Windows Search Index scoped strictly to an approved root.
// It returns (paths, true) when Windows Search answered, or (nil, false) to trigger bounded WalkDir fallback.
func DiscoverViaWindowsSearch(ctx context.Context, rootPath, query string, maxItems int) ([]string, bool) {
	if runtime.GOOS != "windows" || maxItems <= 0 {
		return nil, false
	}
	cleanRoot := filepath.Clean(rootPath)
	if !strings.HasSuffix(cleanRoot, `\`) {
		cleanRoot += `\`
	}
	scopeURL := "file:" + strings.ReplaceAll(cleanRoot, `\`, `/`)
	safeScope := strings.ReplaceAll(scopeURL, "'", "''")
	safeQ := strings.ReplaceAll(strings.TrimSpace(query), "'", "''")
	where := fmt.Sprintf("SCOPE='%s'", safeScope)
	if safeQ != "" {
		where += fmt.Sprintf(" AND CONTAINS(System.ItemName, '\"*%s*\"')", strings.ReplaceAll(safeQ, `"`, ""))
	}
	sqlText := fmt.Sprintf("SELECT TOP %d System.ItemPathDisplay FROM SYSTEMINDEX WHERE %s", maxItems, where)
	psScript := fmt.Sprintf(`$ErrorActionPreference='Stop';$c=New-Object -ComObject ADODB.Connection;$c.Open('Provider=Search.CollatorDSO;Extended Properties="Application=Windows";');$rs=$c.Execute(%q);$o=@();while(-not $rs.EOF){$p=$rs.Fields.Item(0).Value;if($p){$o+=[string]$p};$rs.MoveNext()};$rs.Close();$c.Close();$o|ConvertTo-Json -Compress`, sqlText)

	qCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(qCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript).Output()
	if err != nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []string{}, true
	}
	var paths []string
	if err := json.Unmarshal(raw, &paths); err != nil {
		var single string
		if json.Unmarshal(raw, &single) == nil && single != "" {
			paths = []string{single}
		} else {
			return nil, false
		}
	}
	filtered := make([]string, 0, len(paths))
	for _, p := range paths {
		if isSensitiveDocPath(p) {
			continue
		}
		filtered = append(filtered, p)
	}
	return filtered, true
}

// SetFavorite marks or unmarks an indexed document as a favorite.
func (s *DocIntelStore) SetFavorite(ctx context.Context, docID string, fav bool) error {
	if s == nil || s.db == nil {
		return errors.New("document index unavailable")
	}
	val := 0
	if fav {
		val = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE doc_files SET is_favorite=? WHERE id=?`, val, strings.TrimSpace(docID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("document not found in index")
	}
	return nil
}

// SetReadingProgress saves the last page, scroll percentage, and short bookmark note for a document.
func (s *DocIntelStore) SetReadingProgress(ctx context.Context, docID string, page, scrollPct int, note string) error {
	if s == nil || s.db == nil {
		return errors.New("document index unavailable")
	}
	if page < 0 {
		page = 0
	}
	if scrollPct < 0 {
		scrollPct = 0
	}
	if scrollPct > 100 {
		scrollPct = 100
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `UPDATE doc_files SET last_page=?, last_scroll_pct=?, reading_progress=?, last_accessed_at=?, access_count=access_count+1 WHERE id=?`,
		page, scrollPct, safeMemoryText(note, 240), now, strings.TrimSpace(docID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("document not found in index")
	}
	s.RecordActivity(ctx, docID, "reading_progress", "", fmt.Sprintf("Page %d (%d%%)", page, scrollPct))
	return nil
}

type DocActivityEntry struct {
	ID           string `json:"id"`
	DocumentID   string `json:"documentId"`
	Filename     string `json:"filename"`
	Action       string `json:"action"`
	ProjectName  string `json:"projectName,omitempty"`
	Summary      string `json:"summary,omitempty"`
	OccurredAt   string `json:"occurredAt"`
}

func (s *DocIntelStore) GetActivityTimeline(ctx context.Context, limit int) ([]DocActivityEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,a.document_id,COALESCE(f.filename,''),a.action,a.project_name,a.summary,a.occurred_at
FROM doc_activity a LEFT JOIN doc_files f ON f.id=a.document_id
ORDER BY a.occurred_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocActivityEntry{}
	for rows.Next() {
		var e DocActivityEntry
		if err := rows.Scan(&e.ID, &e.DocumentID, &e.Filename, &e.Action, &e.ProjectName, &e.Summary, &e.OccurredAt); err == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

type DocFavoriteRecord struct {
	ID              string `json:"id"`
	CanonicalPath   string `json:"canonicalPath"`
	Filename        string `json:"filename"`
	FileType        string `json:"fileType"`
	SizeBytes       int64  `json:"sizeBytes"`
	PageCount       int    `json:"pageCount"`
	LastPage        int    `json:"lastPage"`
	LastScrollPct   int    `json:"lastScrollPct"`
	ReadingProgress string `json:"readingProgress,omitempty"`
}

func (s *DocIntelStore) ListFavorites(ctx context.Context) ([]DocFavoriteRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,canonical_path,filename,file_type,size_bytes,page_count,last_page,last_scroll_pct,reading_progress
FROM doc_files WHERE is_favorite=1 ORDER BY last_accessed_at DESC, modified_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocFavoriteRecord{}
	for rows.Next() {
		var r DocFavoriteRecord
		if err := rows.Scan(&r.ID, &r.CanonicalPath, &r.Filename, &r.FileType, &r.SizeBytes, &r.PageCount, &r.LastPage, &r.LastScrollPct, &r.ReadingProgress); err == nil {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// RunControlledIndex wraps IndexApprovedRoots with pause/resume/cancel lifecycle tracking
// and optional Windows Search API discovery before bounded WalkDir fallback.
func (s *DocIntelStore) RunControlledIndex(parentCtx context.Context, useWindowsSearch bool) (DocIndexRunResult, error) {
	ctx, cancel := context.WithCancel(parentCtx)
	globalDocIdxCtrl.mu.Lock()
	globalDocIdxCtrl.cancel = cancel
	globalDocIdxCtrl.paused = false
	globalDocIdxCtrl.state = "running"
	globalDocIdxCtrl.scanned = 0
	globalDocIdxCtrl.indexed = 0
	globalDocIdxCtrl.failed = 0
	globalDocIdxCtrl.source = "walk_dir"
	globalDocIdxCtrl.updated = time.Now().UTC()
	globalDocIdxCtrl.mu.Unlock()
	defer func() {
		cancel()
		globalDocIdxCtrl.mu.Lock()
		globalDocIdxCtrl.cancel = nil
		globalDocIdxCtrl.paused = false
		globalDocIdxCtrl.state = "idle"
		globalDocIdxCtrl.current = ""
		globalDocIdxCtrl.updated = time.Now().UTC()
		globalDocIdxCtrl.mu.Unlock()
	}()

	if useWindowsSearch && runtime.GOOS == "windows" {
		if roots, err := s.ListRoots(ctx); err == nil && len(roots) > 0 {
			if _, ok := DiscoverViaWindowsSearch(ctx, roots[0].Path, "", 5); ok {
				globalDocIdxCtrl.mu.Lock()
				globalDocIdxCtrl.source = "windows_search"
				globalDocIdxCtrl.mu.Unlock()
			}
		}
	}
	if err := globalDocIdxCtrl.waitIfPaused(ctx); err != nil {
		return DocIndexRunResult{Warnings: []string{"indexing cancelled"}}, err
	}
	res, err := s.IndexApprovedRoots(ctx)
	globalDocIdxCtrl.mu.Lock()
	globalDocIdxCtrl.scanned = res.Scanned
	globalDocIdxCtrl.indexed = res.Indexed
	globalDocIdxCtrl.failed = res.Failed
	globalDocIdxCtrl.mu.Unlock()
	return res, err
}
