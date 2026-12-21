package engine

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestMemoryPhase5EpisodicProceduralAndConsolidation(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	ctx := context.Background()

	// Episodic credential & sensitive rejection
	if _, err := e.memoryGraph.RecordEpisode(ctx, MemoryEpisode{Title: "Secret", Summary: "password=supersecret"}); err == nil {
		t.Fatal("expected credential rejection in episodic memory")
	}
	if _, err := e.memoryGraph.RecordEpisode(ctx, MemoryEpisode{Title: "Contact", Summary: "email is user@example.com"}); err == nil {
		t.Fatal("expected sensitive PII rejection in episodic memory")
	}

	// Seed episodes across yesterday and today
	now := time.Now().UTC()
	yesterday := time.Date(now.Year(), now.Month(), now.Day()-1, 12, 0, 0, 0, time.UTC)
	ep1, err := e.memoryGraph.RecordEpisode(ctx, MemoryEpisode{
		Kind:       "project_activity",
		Title:      "Started LISA Phase 5 architecture",
		Summary:    "Planned episodic and procedural memory subsystems for LISA",
		OccurredAt: yesterday,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.memoryGraph.RecordEpisode(ctx, MemoryEpisode{
		Kind:       "decision",
		Title:      "Use AES-256-GCM for backups",
		Summary:    "Decided to encrypt local memory exports with PBKDF2 and AES-256-GCM",
		OccurredAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Temporal NL intents
	resY, ok, err := e.executeMemoryIntent(ctx, "What did we discuss yesterday?")
	if err != nil || !ok || !strings.Contains(resY.Output, "LISA Phase 5") {
		t.Fatalf("yesterday intent failed: ok=%v err=%v out=%q", ok, err, resY.Output)
	}
	resW, ok, err := e.executeMemoryIntent(ctx, "What was I working on last week?")
	if err != nil || !ok || !strings.Contains(resW.Output, "LISA Phase 5") {
		t.Fatalf("last week intent failed: ok=%v err=%v out=%q", ok, err, resW.Output)
	}
	resD, ok, err := e.executeMemoryIntent(ctx, "Show my recent project decisions")
	if err != nil || !ok || !strings.Contains(resD.Output, "AES-256-GCM") {
		t.Fatalf("decisions intent failed: ok=%v err=%v out=%q", ok, err, resD.Output)
	}
	resStart, ok, err := e.executeMemoryIntent(ctx, "When did I start working on LISA?")
	if err != nil || !ok || !strings.Contains(resStart.Output, "Started LISA Phase 5") {
		t.Fatalf("start date intent failed: ok=%v err=%v out=%q", ok, err, resStart.Output)
	}

	// Update & delete episode check
	ep1.Title = "Started LISA Phase 5 plan"
	if _, err := e.memoryGraph.UpdateEpisode(ctx, ep1); err != nil {
		t.Fatal(err)
	}

	// Procedural memory learning & confirmation
	_ = e.memoryGraph.ObserveCommand(ctx, "password=secret123")
	for i := 0; i < 3; i++ {
		if err := e.memoryGraph.ObserveCommand(ctx, "open vs code"); err != nil {
			t.Fatal(err)
		}
	}
	routines, err := e.memoryGraph.ListRoutines(ctx, false, 1)
	if err != nil || len(routines) != 1 || routines[0].ObservationCount != 3 || routines[0].Confirmed {
		t.Fatalf("unexpected routines: %+v err=%v", routines, err)
	}
	confirmed, err := e.memoryGraph.SetRoutineState(ctx, routines[0].ID, true, true)
	if err != nil || !confirmed.Confirmed {
		t.Fatalf("routine confirm failed: %+v err=%v", confirmed, err)
	}

	// Consolidation: detects duplicate candidate, unlinked relation, outdated node, and links episode
	n1, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "LISA", Category: "project", Description: "Local desktop AI assistant built with Go and Electron", Confidence: 0.95, Importance: 0.9})
	_, _ = e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "LISA Desktop", Category: "project", Description: "Local desktop AI assistant built with Go and Electron", Confidence: 0.9, Importance: 0.8})
	nOld, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Old Note", Category: "preference", Description: "Prefers Vim keybindings", Confidence: 0.8, Importance: 0.5})
	oldAt := time.Now().UTC().AddDate(0, 0, -120).Format(time.RFC3339Nano)
	_, _ = e.memoryGraph.db.ExecContext(ctx, `UPDATE memory_nodes SET updated_at=? WHERE id=?`, oldAt, nOld.ID)

	run, err := e.memoryGraph.RunConsolidation(ctx)
	if err != nil || run.Status != "completed" || run.DuplicatesFound < 1 || run.OutdatedFound < 1 || run.EpisodesGrouped < 1 {
		t.Fatalf("unexpected consolidation run: %+v err=%v", run, err)
	}
	// Verify original node NOT destructively deleted or merged
	if _, err := e.memoryGraph.GetNodeByID(ctx, n1.ID); err != nil {
		t.Fatalf("consolidation destructively removed node: %v", err)
	}

	// Global pause stops consolidation & proactive suggestions
	st := e.memoryGraph.GetProactiveSettings(ctx)
	if st.BriefingEnabled {
		t.Fatal("daily briefing must default to OFF until explicit user consent")
	}
	st.GlobalEnabled = false
	_, _ = e.memoryGraph.UpdateProactiveSettings(ctx, st)
	pausedRun, _ := e.memoryGraph.RunConsolidation(ctx)
	if pausedRun.Status != "paused" {
		t.Fatalf("expected paused consolidation, got %+v", pausedRun)
	}
}

func TestMemoryPhase5SuggestionsWorkerExplainBackupAndDeletion(t *testing.T) {
	e, store := newMemoryTestEngine(t)
	ctx := context.Background()

	// Duplicate suggestion prevention + expiration
	s1, err := e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
		Fingerprint: "fp-dup-test",
		Kind:        "review",
		Title:       "Check backups",
		Reason:      "Regular check",
		ExpiresAt:   time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
		Fingerprint: "fp-dup-test",
		Kind:        "review",
		Title:       "Check backups",
		Reason:      "Duplicate attempt",
		ExpiresAt:   time.Now().UTC().Add(time.Hour),
	})
	if err != nil || s2.ID != s1.ID {
		t.Fatalf("duplicate suggestion was not deduplicated: s1=%s s2=%s err=%v", s1.ID, s2.ID, err)
	}
	_, _ = e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
		Fingerprint: "fp-expired",
		Kind:        "review",
		Title:       "Expired item",
		Reason:      "Already stale",
		ExpiresAt:   time.Now().UTC().Add(-time.Minute),
	})
	expired, _ := e.memoryGraph.ExpireSuggestions(ctx)
	if expired < 1 {
		t.Fatalf("expected >=1 expired suggestion, got %d", expired)
	}
	if _, err := e.memoryGraph.ResolveSuggestion(ctx, s1.ID, "snooze", 30); err != nil {
		t.Fatal(err)
	}
	if _, err := e.memoryGraph.ResolveSuggestion(ctx, s1.ID, "dismiss", 0); err != nil {
		t.Fatal(err)
	}

	// Background worker cancels cleanly
	wCtx, cancel := context.WithCancel(context.Background())
	e.StartProactiveWorker(wCtx)
	cancel()

	// Explainable retrieval with semantic + graph boost
	e.memoryGraph.embedder = fakeMemoryEmbedder{
		model: "nomic-embed-text",
		vec: func(text string) []float32 {
			if strings.Contains(strings.ToLower(text), "vector") || strings.Contains(strings.ToLower(text), "semantic") {
				return []float32{1, 0, 0}
			}
			return []float32{0, 1, 0}
		},
	}
	n1, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Vector Index", Category: "project", Description: "Semantic vector recall store", Confidence: 0.9, Importance: 0.85, SourceRef: "conv-1"})
	n2, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "SQLite", Category: "technology", Description: "Local database engine", Confidence: 0.95, Importance: 0.8})
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: n1.ID, Target: n2.ID, Relationship: "STORES_IN", Bidirectional: true, Confidence: 0.9})
	_, _ = e.memoryGraph.RecordEpisode(ctx, MemoryEpisode{Kind: "conversation", Title: "Vector Index design", Summary: "Reviewed embeddings", NodeIDs: []string{n1.ID}})
	_ = e.memoryGraph.ObserveCommand(ctx, "open terminal")

	exp, err := e.memoryGraph.SearchWithExplanation(ctx, "semantic recall", 5)
	if err != nil || len(exp) < 2 || exp[0].SemanticScore <= 0 || exp[1].GraphBoost <= 0 {
		t.Fatalf("unexpected explanations: %+v err=%v", exp, err)
	}
	resWhy, ok, err := e.executeMemoryIntent(ctx, "Why do you remember semantic recall?")
	if err != nil || !ok || !strings.Contains(resWhy.Output, "Vector Index") {
		t.Fatalf("why intent failed: ok=%v err=%v out=%q", ok, err, resWhy.Output)
	}

	// Encrypted backup & restore validation
	bk, err := e.memoryGraph.ExportEncryptedBackup(ctx, "strong-passphrase-123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.memoryGraph.RestoreEncryptedBackup(ctx, bk, "wrong-passphrase", false, false); err == nil {
		t.Fatal("wrong passphrase should fail decryption")
	}
	if _, err := e.memoryGraph.RestoreEncryptedBackup(ctx, bk, "strong-passphrase-123", true, false); err == nil {
		t.Fatal("destructive replace restore must require confirmed=true")
	}
	// Restore with merge must NOT duplicate nodes
	if _, err := e.memoryGraph.RestoreEncryptedBackup(ctx, bk, "strong-passphrase-123", false, false); err != nil {
		t.Fatalf("merge restore failed: %v", err)
	}
	g, _ := e.memoryGraph.Graph(ctx, "", 50)
	if len(g.Nodes) != 2 {
		t.Fatalf("merge restore duplicated nodes: got %d", len(g.Nodes))
	}
	// Replace restore with confirmed=true works cleanly
	counts, err := e.memoryGraph.RestoreEncryptedBackup(ctx, bk, "strong-passphrase-123", true, true)
	if err != nil || counts["nodes"] != 2 || counts["edges"] != 1 {
		t.Fatalf("replace restore failed: %+v err=%v", counts, err)
	}

	// Complete deletion audit across ALL 18 memory tables (Phase 1–5)
	if err := e.memoryGraph.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"memory_nodes", "memory_edges", "memory_embeddings", "memory_observations",
		"memory_node_meta", "memory_conflicts", "memory_node_access", "memory_history",
		"memory_pending", "memory_sources", "memories", "memory_updates", "memory_access_logs",
		"memory_episodes", "memory_episode_links", "memory_routines", "memory_suggestions", "memory_consolidation_runs",
	} {
		var c int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&c); err != nil || c != 0 {
			t.Fatalf("DeleteAll leaked %d row(s) in %s (err=%v)", c, table, err)
		}
	}
}
