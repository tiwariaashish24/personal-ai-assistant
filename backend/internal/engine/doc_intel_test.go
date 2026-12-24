package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentIntelligenceSecurityIndexingFTS5SpreadsheetAndRepo(t *testing.T) {
	e, store := newMemoryTestEngine(t)
	di := NewDocIntelStore(store.db, nil)
	e.docIntel = di
	ctx := context.Background()

	// Create an approved sandbox dir + an outside dir to test path traversal defense
	root := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(outsideFile, []byte("outside secret"), 0600)

	// Populate test files
	_ = os.WriteFile(filepath.Join(root, "resume_2026.md"), []byte("# Ashish Resume\nSenior Go engineer building distributed SQLite systems."), 0600)
	_ = os.WriteFile(filepath.Join(root, "expenses.csv"), []byte("item,amount\nCloud,100\nDomain,25.5\nCloud,100\nMisc,\n"), 0600)
	_ = os.WriteFile(filepath.Join(root, "memory.go"), []byte("package demo\nfunc LoadPersistentMemory() {}\n"), 0600)
	_ = os.WriteFile(filepath.Join(root, ".env"), []byte("API_KEY=should-never-be-indexed"), 0600)
	_ = os.WriteFile(filepath.Join(root, "dup_copy.md"), []byte("# Ashish Resume\nSenior Go engineer building distributed SQLite systems."), 0600)

	if _, err := di.AddRoot(ctx, root, "Sandbox", false); err != nil {
		t.Fatal(err)
	}

	// Security: outside paths & sensitive .env files MUST be blocked
	if _, _, err := di.AuthorizePath(ctx, outsideFile, false); err == nil {
		t.Fatal("expected outside path authorization failure")
	}
	if _, _, err := di.AuthorizePath(ctx, filepath.Join(root, ".env"), false); err == nil {
		t.Fatal("expected .env sensitive file rejection")
	}
	if _, _, err := di.AuthorizePath(ctx, filepath.Join(root, "resume_2026.md"), true); err == nil {
		t.Fatal("expected read-only root to deny write authorization")
	}

	// Run incremental indexing twice (second run MUST skip unchanged files!)
	run1, err := di.IndexApprovedRoots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if run1.Indexed != 4 {
		t.Fatalf("expected 4 non-sensitive files indexed (.env excluded), got %+v", run1)
	}
	run2, err := di.IndexApprovedRoots(ctx)
	if err != nil || run2.Skipped != 4 || run2.Indexed != 0 {
		t.Fatalf("expected incremental skip of all 4 files, got %+v err=%v", run2, err)
	}

	// Hybrid FTS5 search
	hits, err := di.Search(ctx, DocSearchFilter{Query: "distributed SQLite"})
	if err != nil || len(hits) == 0 || !strings.Contains(hits[0].Filename, "resume") && !strings.Contains(hits[0].Filename, "dup_copy") {
		t.Fatalf("unexpected FTS5 search hits: %+v err=%v", hits, err)
	}

	// Deterministic spreadsheet arithmetic (sum=225.5, avg=75.17, 1 duplicate row, 1 missing value)
	sa, err := di.AnalyzeSpreadsheet(ctx, filepath.Join(root, "expenses.csv"))
	if err != nil || len(sa.Sheets) != 1 {
		t.Fatalf("AnalyzeSpreadsheet failed: %+v err=%v", sa, err)
	}
	col := sa.Sheets[0].Columns[1]
	if col.Sum != 225.5 || col.MissingCount != 1 || sa.Sheets[0].DuplicateRows != 1 {
		t.Fatalf("unexpected deterministic spreadsheet stats: sheet=%+v col=%+v", sa.Sheets[0], col)
	}

	// Source code inspection
	repo, err := di.InspectRepository(ctx, root, "Persistent")
	if err != nil || len(repo.Symbols) != 1 || !strings.Contains(repo.Symbols[0], "LoadPersistentMemory") {
		t.Fatalf("InspectRepository failed: %+v err=%v", repo, err)
	}

	// Duplicate detection by SHA-256
	dups, err := di.FindDuplicates(ctx)
	if err != nil || len(dups) != 1 || len(dups[0].Paths) != 2 {
		t.Fatalf("expected 1 duplicate group of 2 files, got %+v err=%v", dups, err)
	}

	// Storage analytics
	st, err := di.AnalyzeStorage(ctx, root)
	if err != nil || st.FileCount != 4 || st.TotalBytes == 0 {
		t.Fatalf("unexpected storage report: %+v err=%v", st, err)
	}

	// English + Hinglish NL commands
	res, ok, err := e.executeDocumentIntelIntent(ctx, "Hey LISA, mera resume dhundo")
	if err != nil || !ok || !strings.Contains(res.Output, "resume_2026.md") {
		t.Fatalf("Hinglish resume intent failed: ok=%v err=%v out=%q", ok, err, res.Output)
	}
	resGo, ok, err := e.executeDocumentIntelIntent(ctx, "Find the Go file responsible for memory")
	if err != nil || !ok || !strings.Contains(resGo.Output, "memory.go") {
		t.Fatalf("Go code intent failed: ok=%v err=%v out=%q", ok, err, resGo.Output)
	}

	// Offline Document Q&A (graceful fallback with citations)
	ans, cites, err := di.AnswerQuestion(ctx, nil, "distributed SQLite", nil)
	if err != nil || len(cites) == 0 || !strings.Contains(ans, "resume") && !strings.Contains(ans, "dup_copy") {
		t.Fatalf("AnswerQuestion failed: ans=%q cites=%d err=%v", ans, len(cites), err)
	}

	// Complete deletion audit across doc_files, doc_chunks, doc_fts, doc_activity
	if err := di.ClearIndex(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"doc_files", "doc_chunks", "doc_fts", "doc_activity"} {
		var c int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&c); err != nil || c != 0 {
			t.Fatalf("ClearIndex leaked %d rows in %s (err=%v)", c, table, err)
		}
	}
}
