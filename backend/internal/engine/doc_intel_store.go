package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"lisa/internal/documents"
)

const (
	docMaxFileBytes    = 20 << 20
	docMaxFilesPerScan = 2500
	docMaxChunksPerDoc = 800
	docChunkTargetLen  = 1400
	docIndexWorkers    = 2
)

var (
	docExcludedDirs = map[string]bool{
		"node_modules": true, "vendor": true, ".git": true, "dist": true, "out": true,
		"build": true, "__pycache__": true, ".next": true, ".venv": true, "venv": true,
		".gocache-baseline": true, "bin": true, "obj": true, ".lisa-trash": true,
	}
	docSensitiveFileRE = regexp.MustCompile(`(?i)(^\.env($|\.)|\.(pem|key|pfx|p12|kdbx|crt|der)$|^id_(rsa|ed25519|ecdsa)|credentials\.json$|secrets?\.(json|ya?ml|toml)$|token\.json$)`)
	docFTSCleanRE      = regexp.MustCompile(`[\p{L}\p{N}_]+`)
)

type DocRoot struct {
	ID           string    `json:"id"`
	Path         string    `json:"path"`
	Label        string    `json:"label"`
	WriteAllowed bool      `json:"writeAllowed"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"createdAt"`
}

type DocFileRecord struct {
	ID               string    `json:"id"`
	CanonicalPath    string    `json:"canonicalPath"`
	RootID           string    `json:"rootId,omitempty"`
	Filename         string    `json:"filename"`
	Ext              string    `json:"ext"`
	FileType         string    `json:"fileType"`
	SizeBytes        int64     `json:"sizeBytes"`
	ModifiedAt       time.Time `json:"modifiedAt"`
	CreatedAt        time.Time `json:"createdAt"`
	ContentHash      string    `json:"contentHash"`
	ExtractionStatus string    `json:"extractionStatus"`
	ExtractionError  string    `json:"extractionError,omitempty"`
	PageCount        int       `json:"pageCount"`
	Title            string    `json:"title,omitempty"`
	OCRApplied       bool      `json:"ocrApplied"`
	Summary          string    `json:"summary,omitempty"`
	ReadingProgress  string    `json:"readingProgress,omitempty"`
	LastIndexedAt    time.Time `json:"lastIndexedAt"`
	LastAccessedAt   string    `json:"lastAccessedAt,omitempty"`
	AccessCount      int       `json:"accessCount"`
}

type DocSearchFilter struct {
	Query         string `json:"query"`
	Ext           string `json:"ext,omitempty"`
	FileType      string `json:"fileType,omitempty"`
	MinSize        int64  `json:"minSize,omitempty"`
	MaxSize        int64  `json:"maxSize,omitempty"`
	ModifiedAfter  string `json:"modifiedAfter,omitempty"`
	ModifiedBefore string `json:"modifiedBefore,omitempty"`
	RootID         string `json:"rootId,omitempty"`
	FavoritesOnly  bool   `json:"favoritesOnly,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

type DocSearchHit struct {
	DocumentID    string    `json:"documentId"`
	CanonicalPath string    `json:"canonicalPath"`
	Filename      string    `json:"filename"`
	Ext           string    `json:"ext"`
	FileType      string    `json:"fileType"`
	SizeBytes     int64     `json:"sizeBytes"`
	ModifiedAt    time.Time `json:"modifiedAt"`
	Page          int       `json:"page,omitempty"`
	Sheet         string    `json:"sheet,omitempty"`
	Slide         int       `json:"slide,omitempty"`
	LineRef       string    `json:"lineRef,omitempty"`
	Heading       string    `json:"heading,omitempty"`
	Snippet       string    `json:"snippet"`
	OCRApplied    bool      `json:"ocrApplied,omitempty"`
	Score         float64   `json:"score"`
	Reasons       []string  `json:"reasons"`
}

type DocIndexStatus struct {
	RootCount       int            `json:"rootCount"`
	IndexedFiles    int            `json:"indexedFiles"`
	TotalChunks     int            `json:"totalChunks"`
	EmbeddedChunks  int            `json:"embeddedChunks"`
	TotalBytes      int64          `json:"totalBytes"`
	FailedFiles     int            `json:"failedFiles"`
	ByType          map[string]int `json:"byType"`
	EmbeddingModel  string         `json:"embeddingModel,omitempty"`
}

type DocIndexRunResult struct {
	Scanned   int      `json:"scanned"`
	Indexed   int      `json:"indexed"`
	Skipped   int      `json:"skipped"`
	Removed   int      `json:"removed"`
	Failed    int      `json:"failed"`
	Warnings  []string `json:"warnings,omitempty"`
	ElapsedMs int64    `json:"elapsedMs"`
}

type DocIntelStore struct {
	db       *sql.DB
	embedder DocumentEmbedder
	parser   *documents.Parser
	mu       sync.Mutex
}

func NewDocIntelStore(db *sql.DB, embedder DocumentEmbedder) *DocIntelStore {
	return &DocIntelStore{
		db:       db,
		embedder: embedder,
		parser:   documents.NewParser(),
	}
}

func isSensitiveDocPath(path string) bool {
	base := filepath.Base(path)
	return docSensitiveFileRE.MatchString(base)
}

func classifyDocType(ext string) string {
	switch strings.ToLower(ext) {
	case ".pdf":
		return "pdf"
	case ".docx", ".doc":
		return "document"
	case ".xlsx", ".xls", ".csv":
		return "spreadsheet"
	case ".pptx", ".ppt":
		return "presentation"
	case ".txt", ".md":
		return "text"
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp":
		return "image"
	case ".json", ".xml", ".yaml", ".yml", ".html":
		return "data"
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".cjs", ".mjs", ".py", ".rs", ".java", ".c", ".cpp", ".h", ".cs", ".sql", ".sh", ".ps1", ".css":
		return "code"
	case ".zip":
		return "archive"
	default:
		return "other"
	}
}

func canonicalCleanPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("path is required")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		// Allow non-existent target inside existing parent directory (e.g. copy/mkdir)
		parent := filepath.Dir(abs)
		if rp, perr := filepath.EvalSymlinks(parent); perr == nil {
			return filepath.Clean(filepath.Join(rp, filepath.Base(abs))), nil
		}
		return filepath.Clean(abs), nil
	}
	return filepath.Clean(resolved), nil
}

func pathWithinRoot(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (s *DocIntelStore) AddRoot(ctx context.Context, rawPath, label string, writeAllowed bool) (DocRoot, error) {
	if s == nil || s.db == nil {
		return DocRoot{}, errors.New("document index unavailable")
	}
	canon, err := canonicalCleanPath(rawPath)
	if err != nil {
		return DocRoot{}, err
	}
	info, err := os.Stat(canon)
	if err != nil || !info.IsDir() {
		return DocRoot{}, errors.New("directory does not exist or is not accessible")
	}
	if strings.TrimSpace(label) == "" {
		label = filepath.Base(canon)
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	wa := 0
	if writeAllowed {
		wa = 1
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO doc_roots(id,path,label,write_allowed,enabled,created_at) VALUES(?,?,?,?,1,?) ON CONFLICT(path) DO UPDATE SET label=excluded.label,write_allowed=excluded.write_allowed,enabled=1`,
		id, canon, safeMemoryText(label, 80), wa, now.Format(time.RFC3339Nano))
	if err != nil {
		return DocRoot{}, err
	}
	roots, err := s.ListRoots(ctx)
	if err != nil {
		return DocRoot{}, err
	}
	for _, r := range roots {
		if strings.EqualFold(r.Path, canon) {
			return r, nil
		}
	}
	return DocRoot{ID: id, Path: canon, Label: label, WriteAllowed: writeAllowed, Enabled: true, CreatedAt: now}, nil
}

func (s *DocIntelStore) ListRoots(ctx context.Context) ([]DocRoot, error) {
	if s == nil || s.db == nil {
		return []DocRoot{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,path,label,write_allowed,enabled,created_at FROM doc_roots ORDER BY created_at DESC`)
	if err != nil {
		return []DocRoot{}, err
	}
	defer rows.Close()
	out := []DocRoot{}
	for rows.Next() {
		var r DocRoot
		var wa, en int
		var at string
		if rows.Scan(&r.ID, &r.Path, &r.Label, &wa, &en, &at) != nil {
			continue
		}
		r.WriteAllowed = wa != 0
		r.Enabled = en != 0
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *DocIntelStore) RemoveRoot(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return errors.New("document index unavailable")
	}
	id = strings.TrimSpace(id)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Remove indexed files, FTS5 entries, chunks, and activity belonging to this root.
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_fts WHERE document_id IN (SELECT id FROM doc_files WHERE root_id=?)`, id)
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_chunks WHERE document_id IN (SELECT id FROM doc_files WHERE root_id=?)`, id)
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_activity WHERE document_id IN (SELECT id FROM doc_files WHERE root_id=?)`, id)
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_files WHERE root_id=?`, id)
	if _, err := tx.ExecContext(ctx, `DELETE FROM doc_roots WHERE id=?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AuthorizePath verifies that rawPath resolves canonically inside an enabled
// approved root (preventing traversal and symlink/junction escapes) and is not sensitive.
func (s *DocIntelStore) AuthorizePath(ctx context.Context, rawPath string, requireWrite bool) (string, DocRoot, error) {
	canon, err := canonicalCleanPath(rawPath)
	if err != nil {
		return "", DocRoot{}, err
	}
	if isSensitiveDocPath(canon) {
		return "", DocRoot{}, errors.New("access to sensitive credential files is blocked")
	}
	roots, err := s.ListRoots(ctx)
	if err != nil {
		return "", DocRoot{}, err
	}
	for _, r := range roots {
		if !r.Enabled {
			continue
		}
		if pathWithinRoot(canon, r.Path) {
			if requireWrite && !r.WriteAllowed {
				return "", DocRoot{}, errors.New("write permission is not enabled for this directory")
			}
			return canon, r, nil
		}
	}
	return "", DocRoot{}, errors.New("path is outside all user-approved document directories")
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, docMaxFileBytes+1)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type docChunkDraft struct {
	page       int
	sheet      string
	slide      int
	lineRef    string
	heading    string
	content    string
	hash       string
	ocrApplied bool
}

func splitDocChunk(base docChunkDraft, text string) []docChunkDraft {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []docChunkDraft
	runes := []rune(text)
	for start := 0; start < len(runes); start += docChunkTargetLen {
		end := start + docChunkTargetLen
		if end > len(runes) {
			end = len(runes)
		}
		piece := strings.TrimSpace(string(runes[start:end]))
		if piece == "" {
			continue
		}
		sum := sha256.Sum256([]byte(piece))
		c := base
		c.content = piece
		c.hash = hex.EncodeToString(sum[:12])
		out = append(out, c)
		if len(out) >= docMaxChunksPerDoc {
			break
		}
	}
	return out
}

func extractChunksFromParsed(doc *documents.Document) ([]docChunkDraft, bool) {
	var chunks []docChunkDraft
	ocrUsed := false
	for _, p := range doc.Pages {
		if p.OCRApplied {
			ocrUsed = true
		}
		chunks = append(chunks, splitDocChunk(docChunkDraft{page: p.Number, heading: p.Label, ocrApplied: p.OCRApplied}, p.Text)...)
		if len(chunks) >= docMaxChunksPerDoc {
			return chunks[:docMaxChunksPerDoc], ocrUsed
		}
	}
	if len(chunks) == 0 {
		for _, sec := range doc.Sections {
			lineRef := ""
			if sec.Start > 0 {
				lineRef = fmt.Sprintf("L%d-%d", sec.Start, sec.End)
			}
			slide := 0
			if strings.EqualFold(doc.Format, "PPTX") {
				slide = sec.Page
			}
			text := strings.TrimSpace(sec.Heading + "\n" + sec.Text)
			chunks = append(chunks, splitDocChunk(docChunkDraft{page: sec.Page, slide: slide, lineRef: lineRef, heading: sec.Heading}, text)...)
			if len(chunks) >= docMaxChunksPerDoc {
				return chunks[:docMaxChunksPerDoc], ocrUsed
			}
		}
	}
	for _, tbl := range doc.Tables {
		var b strings.Builder
		for rIdx, row := range tbl.Rows {
			if rIdx >= 120 {
				break
			}
			cells := make([]string, 0, len(row))
			for _, cell := range row {
				if cell.Formula != "" {
					cells = append(cells, fmt.Sprintf("%s (=%s)", cell.Value, cell.Formula))
				} else {
					cells = append(cells, cell.Value)
				}
			}
			b.WriteString(strings.Join(cells, " | "))
			b.WriteByte('\n')
		}
		chunks = append(chunks, splitDocChunk(docChunkDraft{page: tbl.Page, sheet: tbl.Name, heading: tbl.Name}, b.String())...)
		if len(chunks) >= docMaxChunksPerDoc {
			return chunks[:docMaxChunksPerDoc], ocrUsed
		}
	}
	if len(chunks) == 0 && strings.TrimSpace(doc.ExtractedText) != "" {
		chunks = append(chunks, splitDocChunk(docChunkDraft{heading: doc.Title}, doc.ExtractedText)...)
	}
	return chunks, ocrUsed
}

func (s *DocIntelStore) IndexFile(ctx context.Context, rawPath, rootID string) (DocFileRecord, bool, error) {
	if s == nil || s.db == nil {
		return DocFileRecord{}, false, errors.New("document index unavailable")
	}
	canon, err := canonicalCleanPath(rawPath)
	if err != nil {
		return DocFileRecord{}, false, err
	}
	if isSensitiveDocPath(canon) {
		return DocFileRecord{}, false, errors.New("sensitive file excluded from indexing")
	}
	info, err := os.Stat(canon)
	if err != nil || info.IsDir() {
		return DocFileRecord{}, false, errors.New("file not accessible")
	}
	if info.Size() > docMaxFileBytes {
		return DocFileRecord{}, false, errors.New("file exceeds 20 MiB indexing limit")
	}
	ext := strings.ToLower(filepath.Ext(canon))
	modStr := info.ModTime().UTC().Format(time.RFC3339Nano)

	// Incremental skip: unchanged size + modification timestamp
	var existingID, existingMod string
	var existingSize int64
	if err := s.db.QueryRowContext(ctx, `SELECT id,size_bytes,modified_at FROM doc_files WHERE canonical_path=?`, canon).Scan(&existingID, &existingSize, &existingMod); err == nil {
		if existingSize == info.Size() && existingMod == modStr {
			if rec, gErr := s.GetFile(ctx, existingID); gErr == nil {
				return rec, true, nil
			}
		}
	}

	hash, err := sha256File(canon)
	if err != nil {
		return DocFileRecord{}, false, err
	}
	now := time.Now().UTC()
	docID := existingID
	if docID == "" {
		docID = uuid.NewString()
	}
	rec := DocFileRecord{
		ID:               docID,
		CanonicalPath:    canon,
		RootID:           rootID,
		Filename:         filepath.Base(canon),
		Ext:              ext,
		FileType:         classifyDocType(ext),
		SizeBytes:        info.Size(),
		ModifiedAt:       info.ModTime().UTC(),
		CreatedAt:        info.ModTime().UTC(),
		ContentHash:      hash,
		ExtractionStatus: "metadata_only",
		LastIndexedAt:    now,
	}

	var chunks []docChunkDraft
	contentBytes, readErr := os.ReadFile(canon)
	if readErr == nil && len(contentBytes) > 0 && len(contentBytes) <= docMaxFileBytes {
		parseCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		parsed, parseErr := s.parser.Parse(parseCtx, rec.Filename, contentBytes)
		cancel()
		if parseErr == nil && parsed != nil {
			rec.ExtractionStatus = "indexed"
			rec.PageCount = parsed.PageCount
			rec.Title = safeMemoryText(parsed.Title, 200)
			chunks, rec.OCRApplied = extractChunksFromParsed(parsed)
			rec.Summary = safeMemoryText(parsed.ExtractedText, 300)
		} else if parseErr != nil {
			if errors.Is(parseErr, documents.ErrUnsupportedFormat) {
				rec.ExtractionStatus = "metadata_only"
			} else {
				rec.ExtractionStatus = "failed"
				rec.ExtractionError = safeMemoryText(parseErr.Error(), 240)
			}
		}
	}

	// Optional batch embeddings (Nomic 768-dim, <= 8 chunks per request, capped at 32 chunks/doc for RTX 2050 budget)
	var vectors [][]float32
	embModel := ""
	if s.embedder != nil && len(chunks) > 0 {
		embLimit := len(chunks)
		if embLimit > 32 {
			embLimit = 32
		}
		vectors = make([][]float32, len(chunks))
		for start := 0; start < embLimit; start += 8 {
			if ctx.Err() != nil {
				break
			}
			end := start + 8
			if end > embLimit {
				end = embLimit
			}
			inputs := make([]string, end-start)
			for i := start; i < end; i++ {
				inputs[i-start] = chunks[i].content
			}
			if vs, e := s.embedder.Embed(ctx, inputs); e == nil && len(vs) == len(inputs) {
				embModel = s.embedder.Model()
				for i, v := range vs {
					if validVector(v) {
						vectors[start+i] = v
					}
				}
			} else {
				break // Graceful fallback to FTS5 if Ollama offline
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DocFileRecord{}, false, err
	}
	defer tx.Rollback()
	ocrInt := 0
	if rec.OCRApplied {
		ocrInt = 1
	}
	var rootArg any
	if rec.RootID != "" {
		rootArg = rec.RootID
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO doc_files(id,canonical_path,root_id,filename,ext,file_type,size_bytes,modified_at,created_at,content_hash,extraction_status,extraction_error,page_count,title,ocr_applied,summary,last_indexed_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(canonical_path) DO UPDATE SET root_id=excluded.root_id,filename=excluded.filename,ext=excluded.ext,file_type=excluded.file_type,size_bytes=excluded.size_bytes,modified_at=excluded.modified_at,content_hash=excluded.content_hash,extraction_status=excluded.extraction_status,extraction_error=excluded.extraction_error,page_count=excluded.page_count,title=excluded.title,ocr_applied=excluded.ocr_applied,summary=excluded.summary,last_indexed_at=excluded.last_indexed_at`,
		rec.ID, rec.CanonicalPath, rootArg, rec.Filename, rec.Ext, rec.FileType, rec.SizeBytes, modStr, rec.CreatedAt.Format(time.RFC3339Nano), rec.ContentHash, rec.ExtractionStatus, rec.ExtractionError, rec.PageCount, rec.Title, ocrInt, rec.Summary, now.Format(time.RFC3339Nano))
	if err != nil {
		return DocFileRecord{}, false, err
	}
	_ = tx.QueryRowContext(ctx, `SELECT id FROM doc_files WHERE canonical_path=?`, rec.CanonicalPath).Scan(&rec.ID)
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_chunks WHERE document_id=?`, rec.ID)
	_, _ = tx.ExecContext(ctx, `DELETE FROM doc_fts WHERE document_id=?`, rec.ID)
	for ord, ch := range chunks {
		var vecArg any
		dims := 0
		model := ""
		if ord < len(vectors) && len(vectors[ord]) > 0 {
			vecArg = encodeVector(vectors[ord])
			dims = len(vectors[ord])
			model = embModel
		}
		chOCR := 0
		if ch.ocrApplied {
			chOCR = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO doc_chunks(document_id,ordinal,page,sheet,slide,line_ref,heading,content,content_hash,ocr_applied,vector,dimensions,embedding_model) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			rec.ID, ord, ch.page, ch.sheet, ch.slide, ch.lineRef, ch.heading, ch.content, ch.hash, chOCR, vecArg, dims, model); err != nil {
			return DocFileRecord{}, false, err
		}
		_, _ = tx.ExecContext(ctx, `INSERT INTO doc_fts(document_id,filename,heading,content,page,sheet,line_ref) VALUES(?,?,?,?,?,?,?)`,
			rec.ID, rec.Filename, ch.heading, ch.content, ch.page, ch.sheet, ch.lineRef)
	}
	if err := tx.Commit(); err != nil {
		return DocFileRecord{}, false, err
	}
	return rec, false, nil
}

func (s *DocIntelStore) IndexApprovedRoots(ctx context.Context) (DocIndexRunResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	res := DocIndexRunResult{Warnings: []string{}}
	roots, err := s.ListRoots(ctx)
	if err != nil {
		return res, err
	}
	type job struct {
		path   string
		rootID string
	}
	var jobs []job
	seen := map[string]bool{}
	for _, r := range roots {
		if !r.Enabled {
			continue
		}
		_ = filepath.WalkDir(r.Path, func(p string, d fs.DirEntry, wErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if wErr != nil {
				return nil
			}
			if d.IsDir() {
				if docExcludedDirs[strings.ToLower(d.Name())] {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 || isSensitiveDocPath(p) {
				return nil
			}
			if len(jobs) >= docMaxFilesPerScan {
				return fs.SkipAll
			}
			canon, cErr := canonicalCleanPath(p)
			if cErr != nil || !pathWithinRoot(canon, r.Path) {
				return nil
			}
			seen[canon] = true
			jobs = append(jobs, job{path: canon, rootID: r.ID})
			return nil
		})
	}
	res.Scanned = len(jobs)

	// Remove stale DB entries whose files no longer exist inside approved roots
	if rows, err := s.db.QueryContext(ctx, `SELECT id, canonical_path FROM doc_files`); err == nil {
		var staleIDs []string
		for rows.Next() {
			var id, cp string
			if rows.Scan(&id, &cp) == nil && !seen[cp] {
				if _, statErr := os.Stat(cp); os.IsNotExist(statErr) {
					staleIDs = append(staleIDs, id)
				}
			}
		}
		rows.Close()
		for _, id := range staleIDs {
			if s.RemoveFile(ctx, id) == nil {
				res.Removed++
			}
		}
	}

	// Bounded worker pool (index writes serialize through SQLite MaxOpenConns=1)
	sem := make(chan struct{}, docIndexWorkers)
	var wg sync.WaitGroup
	var resMu sync.Mutex
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(jb job) {
			defer wg.Done()
			defer func() { <-sem }()
			_, skipped, err := s.IndexFile(ctx, jb.path, jb.rootID)
			resMu.Lock()
			if err != nil {
				res.Failed++
			} else if skipped {
				res.Skipped++
			} else {
				res.Indexed++
			}
			resMu.Unlock()
		}(j)
	}
	wg.Wait()
	res.ElapsedMs = time.Since(start).Milliseconds()
	return res, nil
}

func (s *DocIntelStore) GetFile(ctx context.Context, id string) (DocFileRecord, error) {
	var r DocFileRecord
	var mod, cr, li string
	var rootID sql.NullString
	var ocr int
	err := s.db.QueryRowContext(ctx, `SELECT id,canonical_path,root_id,filename,ext,file_type,size_bytes,modified_at,created_at,content_hash,extraction_status,extraction_error,page_count,title,ocr_applied,summary,reading_progress,last_indexed_at,last_accessed_at,access_count FROM doc_files WHERE id=?`, id).
		Scan(&r.ID, &r.CanonicalPath, &rootID, &r.Filename, &r.Ext, &r.FileType, &r.SizeBytes, &mod, &cr, &r.ContentHash, &r.ExtractionStatus, &r.ExtractionError, &r.PageCount, &r.Title, &ocr, &r.Summary, &r.ReadingProgress, &li, &r.LastAccessedAt, &r.AccessCount)
	if err != nil {
		return r, err
	}
	r.RootID = rootID.String
	r.OCRApplied = ocr != 0
	r.ModifiedAt, _ = time.Parse(time.RFC3339Nano, mod)
	r.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	r.LastIndexedAt, _ = time.Parse(time.RFC3339Nano, li)
	return r, nil
}

func (s *DocIntelStore) RemoveFile(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return errors.New("document index unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, stmt := range []string{
		`DELETE FROM doc_fts WHERE document_id=?`,
		`DELETE FROM doc_chunks WHERE document_id=?`,
		`DELETE FROM doc_activity WHERE document_id=?`,
		`DELETE FROM doc_files WHERE id=?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *DocIntelStore) ClearIndex(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("document index unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, stmt := range []string{
		`DELETE FROM doc_fts`,
		`DELETE FROM doc_chunks`,
		`DELETE FROM doc_activity`,
		`DELETE FROM doc_chat_messages`,
		`DELETE FROM doc_chat_threads`,
		`DELETE FROM doc_revisions`,
		`DELETE FROM doc_files`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *DocIntelStore) Status(ctx context.Context) DocIndexStatus {
	st := DocIndexStatus{ByType: map[string]int{}}
	if s == nil || s.db == nil {
		return st
	}
	if s.embedder != nil {
		st.EmbeddingModel = s.embedder.Model()
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_roots WHERE enabled=1`).Scan(&st.RootCount)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(size_bytes),0) FROM doc_files`).Scan(&st.IndexedFiles, &st.TotalBytes)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_files WHERE extraction_status='failed'`).Scan(&st.FailedFiles)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_chunks`).Scan(&st.TotalChunks)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_chunks WHERE vector IS NOT NULL AND dimensions>0`).Scan(&st.EmbeddedChunks)
	if rows, err := s.db.QueryContext(ctx, `SELECT file_type, COUNT(*) FROM doc_files GROUP BY file_type`); err == nil {
		for rows.Next() {
			var ft string
			var c int
			if rows.Scan(&ft, &c) == nil {
				st.ByType[ft] = c
			}
		}
		rows.Close()
	}
	return st
}

func (s *DocIntelStore) RecordActivity(ctx context.Context, docID, action, projectName, summary string) {
	if s == nil || s.db == nil || docID == "" {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.db.ExecContext(ctx, `INSERT INTO doc_activity(id,document_id,action,project_name,summary,occurred_at) VALUES(?,?,?,?,?,?)`,
		uuid.NewString(), docID, safeMemoryText(action, 40), safeMemoryText(projectName, 120), safeMemoryText(summary, 400), now)
	_, _ = s.db.ExecContext(ctx, `UPDATE doc_files SET last_accessed_at=?, access_count=access_count+1 WHERE id=?`, now, docID)
}

func (s *DocIntelStore) RecentDocuments(ctx context.Context, limit int) ([]DocFileRecord, error) {
	if s == nil || s.db == nil {
		return []DocFileRecord{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM doc_files ORDER BY CASE WHEN last_accessed_at<>'' THEN last_accessed_at ELSE modified_at END DESC LIMIT ?`, limit)
	if err != nil {
		return []DocFileRecord{}, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	out := make([]DocFileRecord, 0, len(ids))
	for _, id := range ids {
		if rec, e := s.GetFile(ctx, id); e == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

func buildFTSQuery(raw string) string {
	toks := docFTSCleanRE.FindAllString(strings.ToLower(raw), -1)
	if len(toks) == 0 {
		return ""
	}
	parts := make([]string, 0, min(len(toks), 8))
	for _, t := range toks {
		if len([]rune(t)) < 2 {
			continue
		}
		parts = append(parts, `"`+t+`"*`)
		if len(parts) >= 8 {
			break
		}
	}
	return strings.Join(parts, " OR ")
}

// Search executes hybrid retrieval combining filename matching, fuzzy overlap,
// SQLite FTS5 BM25, optional Nomic 768-dim cosine similarity, metadata filters,
// recency, and previous access history.
func (s *DocIntelStore) Search(ctx context.Context, f DocSearchFilter) ([]DocSearchHit, error) {
	if s == nil || s.db == nil {
		return []DocSearchHit{}, nil
	}
	limit := f.Limit
	if limit < 1 || limit > 50 {
		limit = 20
	}
	q := strings.TrimSpace(f.Query)
	lowerQ := strings.ToLower(q)

	// Load candidate files matching metadata filters
	where := []string{"1=1"}
	args := []any{}
	if f.Ext != "" {
		ext := strings.ToLower(strings.TrimSpace(f.Ext))
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		where = append(where, "ext=?")
		args = append(args, ext)
	}
	if f.FileType != "" && !strings.EqualFold(f.FileType, "all") {
		where = append(where, "file_type=?")
		args = append(args, strings.ToLower(strings.TrimSpace(f.FileType)))
	}
	if f.MinSize > 0 {
		where = append(where, "size_bytes>=?")
		args = append(args, f.MinSize)
	}
	if f.MaxSize > 0 {
		where = append(where, "size_bytes<=?")
		args = append(args, f.MaxSize)
	}
	if f.ModifiedAfter != "" {
		where = append(where, "modified_at>=?")
		args = append(args, f.ModifiedAfter)
	}
	if f.ModifiedBefore != "" {
		where = append(where, "modified_at<=?")
		args = append(args, f.ModifiedBefore)
	}
	if f.RootID != "" {
		where = append(where, "root_id=?")
		args = append(args, f.RootID)
	}
	if f.FavoritesOnly {
		where = append(where, "is_favorite=1")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,canonical_path,filename,ext,file_type,size_bytes,modified_at,summary,ocr_applied,access_count FROM doc_files WHERE `+strings.Join(where, " AND ")+` ORDER BY modified_at DESC LIMIT 500`, args...)
	if err != nil {
		return []DocSearchHit{}, err
	}
	type fileMeta struct {
		rec     DocFileRecord
		reasons []string
	}
	files := map[string]*fileMeta{}
	hits := map[string]*DocSearchHit{}
	now := time.Now().UTC()
	for rows.Next() {
		var r DocFileRecord
		var mod string
		var ocr int
		if rows.Scan(&r.ID, &r.CanonicalPath, &r.Filename, &r.Ext, &r.FileType, &r.SizeBytes, &mod, &r.Summary, &ocr, &r.AccessCount) != nil {
			continue
		}
		r.ModifiedAt, _ = time.Parse(time.RFC3339Nano, mod)
		r.OCRApplied = ocr != 0
		files[r.ID] = &fileMeta{rec: r}
		// Base filename & recency matching
		score := 0.0
		reasons := []string{}
		if q == "" {
			score = 0.3
			reasons = append(reasons, "recent file")
		} else {
			fn := strings.ToLower(r.Filename)
			if strings.Contains(fn, lowerQ) {
				score += 0.65
				reasons = append(reasons, "filename match")
			} else {
				qToks := docFTSCleanRE.FindAllString(lowerQ, -1)
				matched := 0
				for _, t := range qToks {
					if len([]rune(t)) >= 2 && strings.Contains(fn, t) {
						matched++
					}
				}
				if matched > 0 && len(qToks) > 0 {
					score += 0.45 * (float64(matched) / float64(len(qToks)))
					reasons = append(reasons, "fuzzy filename")
				}
			}
		}
		ageDays := math.Max(0, now.Sub(r.ModifiedAt).Hours()/24)
		if score > 0 {
			score += 0.08 * math.Exp(-ageDays/30.0)
			if r.AccessCount > 0 {
				score += math.Min(0.1, float64(r.AccessCount)*0.02)
			}
			hits[r.ID] = &DocSearchHit{
				DocumentID: r.ID, CanonicalPath: r.CanonicalPath, Filename: r.Filename,
				Ext: r.Ext, FileType: r.FileType, SizeBytes: r.SizeBytes, ModifiedAt: r.ModifiedAt,
				Snippet: safeMemoryText(r.Summary, 260), OCRApplied: r.OCRApplied, Score: score, Reasons: reasons,
			}
		}
	}
	rows.Close()

	// FTS5 full-text search (joins doc_files directly so matches beyond the top-500 recent window are never dropped)
	if ftsQ := buildFTSQuery(q); ftsQ != "" {
		ftsSQL := `SELECT f.document_id, f.heading, snippet(doc_fts, 3, '[', ']', '…', 20), f.page, f.sheet, f.line_ref, bm25(doc_fts),
d.canonical_path, d.filename, d.ext, d.file_type, d.size_bytes, d.modified_at, d.ocr_applied
FROM doc_fts f JOIN doc_files d ON d.id = f.document_id
WHERE doc_fts MATCH ? AND ` + strings.ReplaceAll(strings.Join(where, " AND "), "modified_at", "d.modified_at") + `
ORDER BY bm25(doc_fts) LIMIT 40`
		ftsArgs := append([]any{ftsQ}, args...)
		if frows, err := s.db.QueryContext(ctx, ftsSQL, ftsArgs...); err == nil {
			for frows.Next() {
				var docID, heading, snip, sheet, lineRef, canonPath, filename, ext, ftype, modStr string
				var page, ocrInt int
				var sizeBytes int64
				var rank float64
				if frows.Scan(&docID, &heading, &snip, &page, &sheet, &lineRef, &rank, &canonPath, &filename, &ext, &ftype, &sizeBytes, &modStr, &ocrInt) != nil {
					continue
				}
				modTime, _ := time.Parse(time.RFC3339Nano, modStr)
				ftsScore := 0.55 / (1 + math.Max(0, -rank)*0.1)
				if cur, exists := hits[docID]; exists {
					cur.Score += ftsScore
					cur.Snippet = snip
					cur.Heading = heading
					cur.Page = page
					cur.Sheet = sheet
					cur.LineRef = lineRef
					cur.Reasons = append(cur.Reasons, "full-text match")
				} else {
					hits[docID] = &DocSearchHit{
						DocumentID: docID, CanonicalPath: canonPath, Filename: filename,
						Ext: ext, FileType: ftype, SizeBytes: sizeBytes, ModifiedAt: modTime,
						Page: page, Sheet: sheet, LineRef: lineRef, Heading: heading, Snippet: snip,
						OCRApplied: ocrInt != 0, Score: ftsScore, Reasons: []string{"full-text match"},
					}
				}
			}
			frows.Close()
		}
	}

	// Optional Nomic semantic vector similarity boost
	if q != "" && s.embedder != nil {
		if qv, err := s.embedder.Embed(ctx, []string{q}); err == nil && len(qv) == 1 && validVector(qv[0]) {
			if vrows, err := s.db.QueryContext(ctx, `SELECT document_id, page, sheet, line_ref, heading, content, vector, dimensions FROM doc_chunks WHERE embedding_model=? AND vector IS NOT NULL LIMIT 1000`, s.embedder.Model()); err == nil {
				for vrows.Next() {
					var docID, sheet, lineRef, heading, content string
					var page, dims int
					var blob []byte
					if vrows.Scan(&docID, &page, &sheet, &lineRef, &heading, &content, &blob, &dims) != nil {
						continue
					}
					fm, ok := files[docID]
					if !ok || dims != len(qv[0]) {
						continue
					}
					vec, dErr := decodeVector(blob, dims)
					if dErr != nil {
						continue
					}
					sem := 0.72 * ((cosineSimilarity(qv[0], vec) + 1) / 2)
					if sem < 0.45 {
						continue
					}
					if cur, exists := hits[docID]; exists {
						if sem > cur.Score*0.6 {
							cur.Score += sem * 0.5
							cur.Reasons = append(cur.Reasons, "semantic match")
						}
					} else {
						hits[docID] = &DocSearchHit{
							DocumentID: docID, CanonicalPath: fm.rec.CanonicalPath, Filename: fm.rec.Filename,
							Ext: fm.rec.Ext, FileType: fm.rec.FileType, SizeBytes: fm.rec.SizeBytes, ModifiedAt: fm.rec.ModifiedAt,
							Page: page, Sheet: sheet, LineRef: lineRef, Heading: heading, Snippet: safeMemoryText(content, 240),
							OCRApplied: fm.rec.OCRApplied, Score: sem, Reasons: []string{"semantic match"},
						}
					}
				}
				vrows.Close()
			}
		}
	}

	out := make([]DocSearchHit, 0, len(hits))
	for _, h := range hits {
		h.Score = math.Round(h.Score*1000) / 1000
		out = append(out, *h)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if f.Offset > 0 {
		if f.Offset >= len(out) {
			return []DocSearchHit{}, nil
		}
		out = out[f.Offset:]
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
