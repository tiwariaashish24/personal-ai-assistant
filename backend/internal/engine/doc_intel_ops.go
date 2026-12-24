package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type FileOpResult struct {
	Action      string `json:"action"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination,omitempty"`
	DryRun      bool   `json:"dryRun,omitempty"`
	Planned     int    `json:"planned,omitempty"`
	Applied     int    `json:"applied,omitempty"`
	Items       []FileOrganizeItem `json:"items,omitempty"`
	Message     string `json:"message"`
}

type FileOrganizeItem struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Category string `json:"category"`
}

func (s *DocIntelStore) CopyFile(ctx context.Context, srcRaw, dstRaw string, overwriteConfirmed bool) (FileOpResult, error) {
	src, _, err := s.AuthorizePath(ctx, srcRaw, false)
	if err != nil {
		return FileOpResult{}, err
	}
	dst, _, err := s.AuthorizePath(ctx, dstRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	if strings.EqualFold(src, dst) {
		return FileOpResult{}, errors.New("source and destination paths are identical")
	}
	srcInfo, err := os.Stat(src)
	if err != nil || srcInfo.IsDir() {
		return FileOpResult{}, errors.New("source must be an existing file")
	}
	if _, err := os.Stat(dst); err == nil && !overwriteConfirmed {
		return FileOpResult{}, errors.New("destination already exists; explicit confirmation is required to overwrite")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return FileOpResult{}, err
	}
	in, err := os.Open(src)
	if err != nil {
		return FileOpResult{}, err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return FileOpResult{}, err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return FileOpResult{}, err
	}
	if err := out.Close(); err != nil {
		return FileOpResult{}, err
	}
	_, _ = s.RecordRevision(ctx, src, dst, "copy", fmt.Sprintf("Copied %s to %s", filepath.Base(src), filepath.Base(dst)))
	return FileOpResult{Action: "copy", Source: src, Destination: dst, Applied: 1, Message: fmt.Sprintf("Copied %s to %s.", filepath.Base(src), dst)}, nil
}

func (s *DocIntelStore) MoveFile(ctx context.Context, srcRaw, dstRaw string, confirmed bool) (FileOpResult, error) {
	if !confirmed {
		return FileOpResult{}, errors.New("explicit confirmation is required to move a file")
	}
	src, _, err := s.AuthorizePath(ctx, srcRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	dst, _, err := s.AuthorizePath(ctx, dstRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	if _, err := os.Stat(src); err != nil {
		return FileOpResult{}, errors.New("source file not found")
	}
	if _, err := os.Stat(dst); err == nil {
		return FileOpResult{}, errors.New("destination already exists; refusing automatic overwrite")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return FileOpResult{}, err
	}
	if err := os.Rename(src, dst); err != nil {
		return FileOpResult{}, err
	}
	_, _ = s.RecordRevision(ctx, src, dst, "move", fmt.Sprintf("Moved %s to %s", src, dst))
	return FileOpResult{Action: "move", Source: src, Destination: dst, Applied: 1, Message: fmt.Sprintf("Moved %s to %s.", filepath.Base(src), dst)}, nil
}

func (s *DocIntelStore) RenameFile(ctx context.Context, srcRaw, newName string, confirmed bool) (FileOpResult, error) {
	cleanName := strings.TrimSpace(newName)
	if cleanName == "" || strings.ContainsAny(cleanName, `/\:*?"<>|`) || cleanName == "." || cleanName == ".." {
		return FileOpResult{}, errors.New("invalid target filename")
	}
	src, _, err := s.AuthorizePath(ctx, srcRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	dst := filepath.Join(filepath.Dir(src), cleanName)
	return s.MoveFile(ctx, src, dst, confirmed)
}

func (s *DocIntelStore) CreateFolder(ctx context.Context, dirRaw string) (FileOpResult, error) {
	dst, _, err := s.AuthorizePath(ctx, dirRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return FileOpResult{}, err
	}
	return FileOpResult{Action: "mkdir", Destination: dst, Applied: 1, Message: fmt.Sprintf("Folder ready: %s", dst)}, nil
}

func (s *DocIntelStore) OpenFile(ctx context.Context, rawPath string) (FileOpResult, error) {
	canon, _, err := s.AuthorizePath(ctx, rawPath, false)
	if err != nil {
		return FileOpResult{}, err
	}
	if _, err := os.Stat(canon); err != nil {
		return FileOpResult{}, errors.New("file not found")
	}
	if runtime.GOOS == "windows" {
		if err := exec.CommandContext(ctx, "cmd.exe", "/c", "start", "", canon).Start(); err != nil {
			return FileOpResult{}, err
		}
	}
	return FileOpResult{Action: "open", Source: canon, Applied: 1, Message: fmt.Sprintf("Opened %s.", filepath.Base(canon))}, nil
}

func (s *DocIntelStore) OpenContainingFolder(ctx context.Context, rawPath string) (FileOpResult, error) {
	canon, _, err := s.AuthorizePath(ctx, rawPath, false)
	if err != nil {
		return FileOpResult{}, err
	}
	if runtime.GOOS == "windows" {
		if err := exec.CommandContext(ctx, "explorer.exe", "/select,"+canon).Start(); err != nil {
			return FileOpResult{}, err
		}
	}
	return FileOpResult{Action: "reveal", Source: canon, Applied: 1, Message: fmt.Sprintf("Revealed %s in Explorer.", filepath.Base(canon))}, nil
}

// OrganizeByType groups top-level files inside an approved directory into category subfolders.
// When apply is false (or confirmed is false), it returns a dry-run preview without moving anything.
func (s *DocIntelStore) OrganizeByType(ctx context.Context, dirRaw string, apply, confirmed bool) (FileOpResult, error) {
	canon, _, err := s.AuthorizePath(ctx, dirRaw, apply)
	if err != nil {
		return FileOpResult{}, err
	}
	entries, err := os.ReadDir(canon)
	if err != nil {
		return FileOpResult{}, err
	}
	items := []FileOrganizeItem{}
	for _, ent := range entries {
		if ent.IsDir() || isSensitiveDocPath(ent.Name()) {
			continue
		}
		cat := classifyDocType(filepath.Ext(ent.Name()))
		folder := strings.ToUpper(cat[:1]) + cat[1:]
		if cat == "other" {
			folder = "Other"
		}
		from := filepath.Join(canon, ent.Name())
		to := filepath.Join(canon, folder, ent.Name())
		items = append(items, FileOrganizeItem{From: from, To: to, Category: folder})
	}
	if !apply || !confirmed {
		return FileOpResult{
			Action:  "organize_by_type",
			Source:  canon,
			DryRun:  true,
			Planned: len(items),
			Items:   items,
			Message: fmt.Sprintf("Preview: %d file(s) would be organized into type folders. Confirm to apply.", len(items)),
		}, nil
	}
	applied := 0
	for _, it := range items {
		if _, err := os.Stat(it.To); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(it.To), 0o755); err != nil {
			continue
		}
		if err := os.Rename(it.From, it.To); err == nil {
			applied++
			_, _ = s.RecordRevision(ctx, it.From, it.To, "organize", "Organized into "+it.Category)
		}
	}
	return FileOpResult{
		Action:  "organize_by_type",
		Source:  canon,
		DryRun:  false,
		Planned: len(items),
		Applied: applied,
		Items:   items,
		Message: fmt.Sprintf("Organized %d of %d file(s) into type folders.", applied, len(items)),
	}, nil
}

type UnusedLargeReport struct {
	LargeFiles  []DocFileRecord `json:"largeFiles"`
	UnusedFiles []DocFileRecord `json:"unusedFiles"`
}

func (s *DocIntelStore) FindUnusedAndLargeFiles(ctx context.Context, dirRaw string, minBytes int64, unusedDays int) (UnusedLargeReport, error) {
	canon, _, err := s.AuthorizePath(ctx, dirRaw, false)
	if err != nil {
		return UnusedLargeReport{}, err
	}
	if minBytes <= 0 {
		minBytes = 5 << 20
	}
	if unusedDays <= 0 {
		unusedDays = 90
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -unusedDays)
	out := UnusedLargeReport{LargeFiles: []DocFileRecord{}, UnusedFiles: []DocFileRecord{}}
	_ = filepath.WalkDir(canon, func(p string, d fs.DirEntry, wErr error) error {
		if ctx.Err() != nil || wErr != nil {
			return nil
		}
		if d.IsDir() {
			if docExcludedDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if isSensitiveDocPath(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		entry := DocFileRecord{Filename: d.Name(), CanonicalPath: p, SizeBytes: info.Size(), ModifiedAt: info.ModTime().UTC()}
		if info.Size() >= minBytes {
			out.LargeFiles = append(out.LargeFiles, entry)
		}
		if info.ModTime().UTC().Before(cutoff) {
			out.UnusedFiles = append(out.UnusedFiles, entry)
		}
		return nil
	})
	sort.Slice(out.LargeFiles, func(i, j int) bool { return out.LargeFiles[i].SizeBytes > out.LargeFiles[j].SizeBytes })
	sort.Slice(out.UnusedFiles, func(i, j int) bool { return out.UnusedFiles[i].ModifiedAt.Before(out.UnusedFiles[j].ModifiedAt) })
	if len(out.LargeFiles) > 50 {
		out.LargeFiles = out.LargeFiles[:50]
	}
	if len(out.UnusedFiles) > 50 {
		out.UnusedFiles = out.UnusedFiles[:50]
	}
	return out, nil
}

type DocCompareResult struct {
	FirstPath    string   `json:"firstPath"`
	SecondPath   string   `json:"secondPath"`
	FirstName    string   `json:"firstName"`
	SecondName   string   `json:"secondName"`
	FirstPages   int      `json:"firstPages"`
	SecondPages  int      `json:"secondPages"`
	AddedLines   []string `json:"addedLines"`
	RemovedLines []string `json:"removedLines"`
	Summary      string   `json:"summary"`
}

func (s *DocIntelStore) CompareDocuments(ctx context.Context, firstRaw, secondRaw string) (DocCompareResult, error) {
	d1, err := s.ReadFilePreview(ctx, firstRaw)
	if err != nil {
		return DocCompareResult{}, err
	}
	d2, err := s.ReadFilePreview(ctx, secondRaw)
	if err != nil {
		return DocCompareResult{}, err
	}
	lines1 := splitNonEmptyLines(d1.ExtractedText)
	lines2 := splitNonEmptyLines(d2.ExtractedText)
	set1 := map[string]bool{}
	set2 := map[string]bool{}
	for _, l := range lines1 {
		set1[l] = true
	}
	for _, l := range lines2 {
		set2[l] = true
	}
	added := []string{}
	removed := []string{}
	for _, l := range lines2 {
		if !set1[l] && len(added) < 40 {
			added = append(added, l)
		}
	}
	for _, l := range lines1 {
		if !set2[l] && len(removed) < 40 {
			removed = append(removed, l)
		}
	}
	return DocCompareResult{
		FirstPath:    firstRaw,
		SecondPath:   secondRaw,
		FirstName:    d1.Name,
		SecondName:   d2.Name,
		FirstPages:   d1.PageCount,
		SecondPages:  d2.PageCount,
		AddedLines:   added,
		RemovedLines: removed,
		Summary:      fmt.Sprintf("Compared %s (%d pages) vs %s (%d pages): +%d added, -%d removed unique lines.", d1.Name, d1.PageCount, d2.Name, d2.PageCount, len(added), len(removed)),
	}, nil
}

func splitNonEmptyLines(text string) []string {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		t := strings.TrimSpace(l)
		if t != "" {
			out = append(out, safeMemoryText(t, 200))
		}
	}
	return out
}

type DocRevision struct {
	ID           string `json:"id"`
	DocumentID   string `json:"documentId,omitempty"`
	SourcePath   string `json:"sourcePath"`
	OutputPath   string `json:"outputPath"`
	Action       string `json:"action"`
	DiffSummary  string `json:"diffSummary"`
	PreviousHash string `json:"previousHash,omitempty"`
	NewHash      string `json:"newHash,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

func (s *DocIntelStore) RecordRevision(ctx context.Context, src, dst, action, summary string) (DocRevision, error) {
	if s == nil || s.db == nil {
		return DocRevision{}, errors.New("document store unavailable")
	}
	prevHash, _ := sha256File(src)
	newHash, _ := sha256File(dst)
	var docID string
	_ = s.db.QueryRowContext(ctx, `SELECT id FROM doc_files WHERE canonical_path=?`, src).Scan(&docID)
	rev := DocRevision{
		ID:           uuid.NewString(),
		DocumentID:   docID,
		SourcePath:   src,
		OutputPath:   dst,
		Action:       action,
		DiffSummary:  safeMemoryText(summary, 300),
		PreviousHash: prevHash,
		NewHash:      newHash,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO doc_revisions(id,document_id,source_path,output_path,action,diff_summary,previous_hash,new_hash,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		rev.ID, rev.DocumentID, rev.SourcePath, rev.OutputPath, rev.Action, rev.DiffSummary, rev.PreviousHash, rev.NewHash, rev.CreatedAt)
	return rev, err
}

func (s *DocIntelStore) ListRevisions(ctx context.Context, limit int) ([]DocRevision, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,COALESCE(document_id,''),source_path,output_path,action,diff_summary,previous_hash,new_hash,created_at FROM doc_revisions ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocRevision{}
	for rows.Next() {
		var r DocRevision
		if err := rows.Scan(&r.ID, &r.DocumentID, &r.SourcePath, &r.OutputPath, &r.Action, &r.DiffSummary, &r.PreviousHash, &r.NewHash, &r.CreatedAt); err == nil {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}
