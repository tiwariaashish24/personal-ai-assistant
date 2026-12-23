package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryPhase51IdentityContinuityIsolationAndTempMode(t *testing.T) {
	e, store := newMemoryTestEngine(t)
	e.memoryOrchestrator = NewMemoryOrchestrator(e.memoryGraph)
	ctx := context.Background()

	// 1. Deterministic identity capture via ProcessConversationTurn (no LLM required!)
	e.memoryOrchestrator.ProcessConversationTurn(ctx, nil, "My name is Aarav Sharma and I am learning Rust", "Nice to meet you, Aarav!")
	prof, err := e.memoryOrchestrator.GetProfile(ctx)
	if err != nil || prof.FullName != "Aarav Sharma" {
		t.Fatalf("expected profile name Aarav Sharma, got %+v err=%v", prof, err)
	}

	// BuildStartupContext MUST inject identity even on zero-keyword query "What is my name?"
	startup := e.memoryOrchestrator.BuildStartupContext(ctx, "Do you remember me?")
	if !strings.Contains(startup, "Aarav Sharma") || !strings.Contains(startup, "PERSISTENT LOCAL MEMORY") {
		t.Fatalf("expected deterministic identity in startup context, got %q", startup)
	}

	// 2. Temporary conversation mode must NOT persist anything
	e.memoryOrchestrator.SetTemporaryMode(true)
	e.memoryOrchestrator.ProcessConversationTurn(ctx, nil, "My name is Secret Temp User and I am learning Assembly", "Okay")
	profAfterTemp, _ := e.memoryOrchestrator.GetProfile(ctx)
	if profAfterTemp.FullName != "Aarav Sharma" {
		t.Fatalf("temporary mode mutated profile: %+v", profAfterTemp)
	}
	e.memoryOrchestrator.SetTemporaryMode(false)

	// 3. Project checkpoint isolation (Project A vs Project B)
	_, err = e.memoryOrchestrator.UpsertProjectCheckpoint(ctx, ProjectCheckpoint{
		ProjectName:       "Alpha",
		TechStack:         "Go, SQLite",
		CurrentPhase:      "Phase 2",
		LastCompletedTask: "Auth module",
		ActiveTask:        "API tests",
		PendingTasks:      []string{"Deploy Alpha"},
		NextAction:        "Run go test",
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	_, err = e.memoryOrchestrator.UpsertProjectCheckpoint(ctx, ProjectCheckpoint{
		ProjectName:       "Beta",
		TechStack:         "Python, FastAPI",
		CurrentPhase:      "Phase 1",
		LastCompletedTask: "Schema design",
		ActiveTask:        "ETL script",
		PendingTasks:      []string{"Add Beta docs"},
		NextAction:        "Finish parser",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctxAlpha := e.memoryOrchestrator.BuildStartupContext(ctx, "Continue working on Alpha")
	if !strings.Contains(ctxAlpha, "API tests") || strings.Contains(ctxAlpha, "ETL script") {
		t.Fatalf("Alpha context leaked Beta checkpoint: %q", ctxAlpha)
	}
	ctxBeta := e.memoryOrchestrator.BuildStartupContext(ctx, "What is my progress on Beta?")
	if !strings.Contains(ctxBeta, "ETL script") || strings.Contains(ctxBeta, "API tests") {
		t.Fatalf("Beta context leaked Alpha checkpoint: %q", ctxBeta)
	}

	// 4. Per-category control disables preference injection when paused
	if err := e.memoryOrchestrator.SetCategoryEnabled(ctx, "preference", false); err != nil {
		t.Fatal(err)
	}
	ctxNoPref := e.memoryOrchestrator.BuildStartupContext(ctx, "hello")
	if strings.Contains(ctxNoPref, "Preferences:") {
		t.Fatalf("disabled preference category still injected: %q", ctxNoPref)
	}

	// 5. Phase 5.1 NL commands (English + Hindi + Hinglish)
	for _, tc := range []struct{ q, want string }{
		{"What is my name?", "Aarav Sharma"},
		{"mera naam kya hai?", "Aarav Sharma"},
		{"Do you remember me?", "Aarav Sharma"},
		{"Where did we leave off?", "Beta"},
		{"Show my current projects", "Alpha"},
		{"What am I currently learning?", "Rust"},
		{"What are my pending tasks?", "Deploy Alpha"},
		{"Start a temporary conversation", "Temporary conversation started"},
		{"End temporary conversation", "Temporary conversation ended"},
	} {
		res, handled, err := e.executeMemoryIntent(ctx, tc.q)
		if err != nil || !handled || !strings.Contains(res.Output, tc.want) {
			t.Fatalf("intent %q failed: handled=%v err=%v out=%q want=%q", tc.q, handled, err, res.Output, tc.want)
		}
	}

	// 6. Concurrent memory updates (race/deadlock-free)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _ = e.memoryGraph.UpsertNode(ctx, MemoryNode{
				Name:        fmt.Sprintf("Concurrent-%d", idx),
				Category:    "skill",
				Description: "Parallel write verification",
				Confidence:  0.9,
				Importance:  0.7,
			})
		}(i)
	}
	wg.Wait()

	// 7. Complete deletion audit including Phase 5.1 tables
	if err := e.memoryGraph.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"memory_nodes", "memory_edges", "memory_embeddings", "memory_observations",
		"memory_node_meta", "memory_conflicts", "memory_node_access", "memory_history",
		"memory_pending", "memory_sources", "memory_episodes", "memory_episode_links",
		"memory_routines", "memory_suggestions", "memory_consolidation_runs",
		"memory_project_checkpoints", "memory_conversation_summaries", "memory_category_controls",
	} {
		var c int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&c); err != nil || c != 0 {
			t.Fatalf("DeleteAll leaked %d row(s) in %s (err=%v)", c, table, err)
		}
	}
	clearedProf, _ := e.memoryOrchestrator.GetProfile(ctx)
	if clearedProf.FullName != "" || clearedProf.PreferredName != "" {
		t.Fatalf("DeleteAll did not clear user_profiles identity: %+v", clearedProf)
	}
}

func TestMemoryPhase51ScaleBenchmarks(t *testing.T) {
	for _, count := range []int{100, 1000, 10000} {
		t.Run(fmt.Sprintf("%d_nodes", count), func(t *testing.T) {
			e, store := newMemoryTestEngine(t)
			o := NewMemoryOrchestrator(e.memoryGraph)
			ctx := context.Background()
			tx, err := store.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = tx.ExecContext(ctx, `INSERT INTO memory_categories(id,name) VALUES('project','project') ON CONFLICT(id) DO NOTHING`)
			stmt, err := tx.PrepareContext(ctx, `INSERT INTO memory_nodes(id,name,description,category_id,properties_json,confidence,importance,created_at,updated_at,source_ref) VALUES(?,?,?,'project','{}',0.9,0.7,?,?,'')`)
			if err != nil {
				_ = tx.Rollback()
				t.Fatal(err)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			for i := 0; i < count; i++ {
				_, _ = stmt.ExecContext(ctx, fmt.Sprintf("n-%d", i), fmt.Sprintf("Project-%d", i), fmt.Sprintf("Memory description for node %d with Go and SQLite", i), now, now)
			}
			stmt.Close()
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			ctxOut := o.BuildStartupContext(ctx, "Tell me about Project-42")
			elapsed := time.Since(start)
			if ctxOut == "" {
				t.Fatal("expected non-empty startup context")
			}
			t.Logf("scale=%d nodes BuildStartupContext latency=%s bytes=%d", count, elapsed, len(ctxOut))
		})
	}
}
