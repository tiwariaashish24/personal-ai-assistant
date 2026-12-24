package engine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"lisa/internal/permissions"
)

func TestResolveKnownUserFoldersReturnsValidPaths(t *testing.T) {
	folders := ResolveKnownUserFolders()
	for _, key := range []string{"desktop", "documents", "downloads", "pictures", "music", "videos"} {
		p, ok := folders[key]
		if !ok || strings.TrimSpace(p) == "" {
			t.Fatalf("expected resolved path for %s, got %q", key, p)
		}
		if runtime.GOOS == "windows" && !filepath.IsAbs(p) {
			t.Fatalf("expected absolute path for %s, got %q", key, p)
		}
	}
	t.Logf("Resolved folders: desktop=%s documents=%s downloads=%s", folders["desktop"], folders["documents"], folders["downloads"])
}

func TestUnifiedSearchFuzzyRankingExtPermissionsAndDisambiguation(t *testing.T) {
	t.Setenv("LISA_E2E_TEST_MODE", "1")
	ctx := context.Background()
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "ws")
	docRoot := filepath.Join(tmp, "extra_docs")
	deniedSub := filepath.Join(workspace, "private")
	folderMatch := filepath.Join(docRoot, "ProjectAlpha")
	for _, d := range []string{workspace, docRoot, deniedSub, folderMatch} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	write := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(workspace, "resume.pdf"), "exact match")
	write(filepath.Join(workspace, "resume_final_2026.pdf"), "prefix match")
	write(filepath.Join(workspace, "my_resume_draft.docx"), "substring wrong ext")
	write(filepath.Join(workspace, ".env"), "SECRET=do-not-leak")
	write(filepath.Join(deniedSub, "resume_secret.pdf"), "explicit deny")
	write(filepath.Join(docRoot, "resume_backup.pdf"), "approved via doc_roots")

	permStore, err := permissions.Open(filepath.Join(tmp, "perm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer permStore.Close()
	if err := permStore.Initialize(workspace); err != nil {
		t.Fatal(err)
	}
	if err := permStore.Set("read_file", deniedSub, permissions.Deny); err != nil {
		t.Fatal(err)
	}

	taskStore, err := OpenAgentTaskStore(filepath.Join(tmp, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer taskStore.Close()
	di := NewDocIntelStore(taskStore.db, nil)
	if _, err := di.AddRoot(ctx, docRoot, "Extra Docs", false); err != nil {
		t.Fatal(err)
	}

	eng := &Engine{
		root:        workspace,
		permissions: permStore,
		docIntel:    di,
		openURL:     func(string) error { return nil },
	}

	// 1. Exact > prefix > doc_roots union, extension filter (.pdf), explicit deny & .env blocked
	resp, err := eng.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: "resume *.pdf"})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(resp.Results) != 3 {
		t.Fatalf("expected 3 pdf matches (exact, prefix, doc_roots), got %d: %+v", len(resp.Results), resp.Results)
	}
	if resp.Results[0].Name != "resume.pdf" || resp.Results[0].MatchKind != "exact" {
		t.Fatalf("expected exact resume.pdf ranked #1, got %+v", resp.Results[0])
	}
	for _, r := range resp.Results {
		if strings.Contains(r.Name, "secret") || r.Name == ".env" {
			t.Fatalf("denied or sensitive file leaked: %+v", r)
		}
		if r.Ext != ".pdf" {
			t.Fatalf("extension filter leaked %s", r.Name)
		}
	}

	// 2. Fuzzy typo matching ("resmue" -> resume.pdf)
	fuzzy, err := eng.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: "resmue", Extension: "pdf"})
	if err != nil || len(fuzzy.Results) == 0 || fuzzy.Results[0].Name != "resume.pdf" {
		t.Fatalf("expected fuzzy match resume.pdf, got %+v err=%v", fuzzy.Results, err)
	}

	// 3. Folder search across doc_roots
	folders, err := eng.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: "projectalpha", Folders: true})
	if err != nil || len(folders.Results) != 1 || !folders.Results[0].IsDir {
		t.Fatalf("expected ProjectAlpha folder match, got %+v err=%v", folders.Results, err)
	}

	// 4. Multi-match clarification via manage_files_advanced open
	openOut, err := eng.runAdvancedFileOpContext(ctx, "open", "", "", "resume")
	if err != nil || !strings.Contains(openOut, "Which one would you like to open?") {
		t.Fatalf("expected multi-match clarification, got %q err=%v", openOut, err)
	}

	// 5. Missing/deleted file existence check before open
	if _, err := eng.verifyPathExistsForOpen(ctx, filepath.Join(workspace, "deleted_file.pdf"), false); err == nil {
		t.Fatal("expected error for non-existent file")
	}

	// 6. Hinglish intent routing
	hRes, handled, err := eng.executeDocumentIntelIntent(ctx, "projectalpha folder dhundo")
	if !handled || err != nil || !strings.Contains(hRes.Output, "ProjectAlpha") {
		t.Fatalf("expected Hinglish folder search hit, handled=%v out=%q err=%v", handled, hRes.Output, err)
	}

	// 7. Cancelled context fails fast
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := eng.UnifiedFileSearch(cCtx, UnifiedSearchRequest{Query: "resume"}); err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestNaturalIntentAshishResumePDFOnDesktopAndOpen(t *testing.T) {
	req, wantOpen, ok := parseNaturalFileIntent("Find my Ashish Resume PDF on my Desktop and open it.")
	if !ok || !wantOpen {
		t.Fatalf("expected natural intent match with wantOpen=true, got ok=%v wantOpen=%v req=%+v", ok, wantOpen, req)
	}
	if req.Root != "desktop" || req.Extension != ".pdf" || !strings.EqualFold(req.Query, "Ashish Resume") {
		t.Fatalf("unexpected parsed intent: %+v", req)
	}
	// Hinglish variant
	hReq, hOpen, hOk := parseNaturalFileIntent("Desktop par ashish resume pdf dhundo aur kholo")
	if !hOk || !hOpen || hReq.Root != "desktop" || hReq.Extension != ".pdf" {
		t.Fatalf("unexpected Hinglish parsed intent: ok=%v open=%v req=%+v", hOk, hOpen, hReq)
	}
}

func TestQuotedAndPossessiveGenericFileSearchOpensAndMatches(t *testing.T) {
	t.Setenv("LISA_E2E_TEST_MODE", "1")
	ctx := context.Background()
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	samplePath := filepath.Join(ws, "sample_report.pdf")
	spacedPath := filepath.Join(ws, "quarterly notes.pdf")
	if err := os.WriteFile(samplePath, []byte("generic test pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spacedPath, []byte("generic spaced pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	permStore, err := permissions.Open(filepath.Join(tmp, "perm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer permStore.Close()
	if err := permStore.Initialize(ws); err != nil {
		t.Fatal(err)
	}
	taskStore, err := OpenAgentTaskStore(filepath.Join(tmp, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer taskStore.Close()

	var openedURI string
	eng := &Engine{
		root:        ws,
		permissions: permStore,
		docIntel:    NewDocIntelStore(taskStore.db, nil),
		openURL:     func(u string) error { openedURI = u; return nil },
	}

	// 1. Quoted filename with extension: open "sample_report.pdf"
	res, handled, err := eng.executeDocumentIntelIntent(ctx, `open "sample_report.pdf"`)
	if !handled || err != nil {
		t.Fatalf("expected quoted open to succeed: handled=%v out=%q err=%v", handled, res.Output, err)
	}
	if !strings.Contains(strings.ToLower(openedURI), "sample_report.pdf") {
		t.Fatalf("expected sample_report.pdf to be opened, got URI %q (out=%q)", openedURI, res.Output)
	}

	// 2. Quoted filename with spaces: open "quarterly notes.pdf"
	openedURI = ""
	res, handled, err = eng.executeDocumentIntelIntent(ctx, `open "quarterly notes.pdf"`)
	if !handled || err != nil || !strings.Contains(strings.ToLower(openedURI), "quarterly%20notes.pdf") {
		t.Fatalf("expected spaced quoted open to succeed: handled=%v uri=%q out=%q err=%v", handled, openedURI, res.Output, err)
	}

	// 3. Possessive quoted query strips "'s" and trailing ".pdf" so it matches cleanly
	resp, err := eng.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: `"sample's report.pdf"`})
	if err != nil || len(resp.Results) != 1 || resp.Results[0].Name != "sample_report.pdf" {
		t.Fatalf("expected possessive quoted match for sample_report.pdf, got %+v err=%v", resp.Results, err)
	}

	// 4. AI tool selector includes manage_files_advanced for extension-bearing queries without literal "file"
	tools := selectAIToolsForInput(`open "sample_report.pdf"`)
	foundTool := false
	for _, tl := range tools {
		if tl.Function.Name == "manage_files_advanced" {
			foundTool = true
			break
		}
	}
	if !foundTool {
		t.Fatal(`expected selectAIToolsForInput to include manage_files_advanced for extension-bearing query`)
	}
}
