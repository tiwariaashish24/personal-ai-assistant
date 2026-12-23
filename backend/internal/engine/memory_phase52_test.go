package engine

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryPhase52DeterministicRecallGreetingContinueAndScrubbing(t *testing.T) {
	e, store := newMemoryTestEngine(t)
	e.memoryOrchestrator = NewMemoryOrchestrator(e.memoryGraph)
	ctx := context.Background()

	// Seed profile & project checkpoint via conversation turns
	e.memoryOrchestrator.ProcessConversationTurn(ctx, nil, "My name is Ananya Verma. My education is B.Tech Computer Science. My background is backend engineer.", "Got it!")
	_, err := e.memoryOrchestrator.UpsertProjectCheckpoint(ctx, ProjectCheckpoint{
		ProjectName:       "Orion",
		CurrentPhase:      "Phase 3",
		LastCompletedTask: "Auth page",
		ActiveTask:        "Dashboard charts",
		NextAction:        "Add unit tests",
		PendingTasks:      []string{"Review PR"},
		TechStack:         "Go, React",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Incremental work progress update during active project conversation
	e.memoryOrchestrator.ProcessConversationTurn(ctx, nil, "Active task: Telemetry panel. Completed: Graph zoom fix. Next step: Run smoke tests. Todo: Update docs.", "Saved.")
	cp, err := e.memoryOrchestrator.GetProjectCheckpoint(ctx, "Orion")
	if err != nil {
		t.Fatal(err)
	}
	if cp.ActiveTask != "Telemetry panel" || cp.LastCompletedTask != "Graph zoom fix" || cp.NextAction != "Run smoke tests" {
		t.Fatalf("incremental checkpoint update mismatch: %+v", cp)
	}

	// Exact deterministic recall (English, Hindi, Hinglish) — ZERO confusion between fields!
	checks := []struct{ q, want, notWant string }{
		{"What is my name?", "Ananya Verma", ""},
		{"who am i", "Ananya Verma", ""},
		{"mera naam kya hai?", "Ananya Verma", ""},
		{"What is my education?", "B.Tech Computer Science", ""},
		{"meri education kya hai?", "B.Tech Computer Science", ""},
		{"What is my background?", "backend engineer", ""},
		{"What is the active task on Orion?", "Telemetry panel", "Run smoke tests"},
		{"What is the last completed task on Orion?", "Graph zoom fix", "Telemetry panel"},
		{"What is the next action on Orion?", "Run smoke tests", "Graph zoom fix"},
		{"agla step kya hai Orion ka?", "Run smoke tests", ""},
		{"aakhiri kaam on Orion?", "Graph zoom fix", ""},
		{"Continue my previous work", "No external actions were executed", ""},
	}
	// Declarative multi-field statement must NOT be hijacked as a recall question!
	if _, handled, _ := e.executeMemoryIntent(ctx, "My name is Test. My education is M.Tech AI. My background is researcher."); handled {
		t.Fatal("declarative introduction was mistakenly intercepted as a recall query")
	}
	for _, tc := range checks {
		res, handled, err := e.executeMemoryIntent(ctx, tc.q)
		if err != nil || !handled || !strings.Contains(res.Output, tc.want) {
			t.Fatalf("query %q failed: handled=%v err=%v out=%q want=%q", tc.q, handled, err, res.Output, tc.want)
		}
		if tc.notWant != "" && strings.Contains(res.Output, tc.notWant) {
			t.Fatalf("query %q confused fields: out=%q unexpectedly contains %q", tc.q, res.Output, tc.notWant)
		}
	}

	// Optional personalized startup greeting
	greeting := e.memoryOrchestrator.GetStartupGreeting(ctx)
	if !strings.Contains(greeting, "Ananya Verma") || !strings.Contains(greeting, "Orion") {
		t.Fatalf("unexpected startup greeting: %q", greeting)
	}
	prof, _ := e.memoryOrchestrator.GetProfile(ctx)
	prof.PersonalizationEnabled = false
	_, _ = e.memoryOrchestrator.UpdateProfile(ctx, prof)
	if got := e.memoryOrchestrator.GetStartupGreeting(ctx); got != "" {
		t.Fatalf("greeting should be empty when personalization is disabled, got %q", got)
	}

	// Cross-table deletion scrubbing: deleting User Name clears user_profiles AND referencing summaries
	nameNode, err := e.memoryGraph.FindNode(ctx, "profile", "User Name")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.memoryGraph.DeleteNode(ctx, nameNode.ID); err != nil {
		t.Fatal(err)
	}
	profAfter, _ := e.memoryOrchestrator.GetProfile(ctx)
	if profAfter.FullName != "" || profAfter.PreferredName != "" {
		t.Fatalf("DeleteNode(User Name) leaked into user_profiles: %+v", profAfter)
	}
	var sumCount int
	_ = store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_conversation_summaries WHERE summary LIKE '%Ananya Verma%'`).Scan(&sumCount)
	if sumCount != 0 {
		t.Fatalf("DeleteNode(User Name) left %d referencing summary rows", sumCount)
	}

	// Deleting a project node removes its matching checkpoint
	projNode, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Orion", Category: "project", Description: "Test project", Confidence: 0.9, Importance: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.memoryGraph.DeleteNode(ctx, projNode.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.memoryOrchestrator.GetProjectCheckpoint(ctx, "Orion"); err == nil {
		t.Fatal("DeleteNode(Orion project) did not remove matching checkpoint")
	}
}

func TestMemoryPhase52ConcurrentStressAndMemoryAudit(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	e.memoryOrchestrator = NewMemoryOrchestrator(e.memoryGraph)
	ctx := context.Background()

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				_, _ = e.memoryGraph.UpsertNode(ctx, MemoryNode{
					Name:        fmt.Sprintf("Stress-%d-%d", id, i),
					Category:    "project",
					Description: "Concurrent stress verification item",
					Confidence:  0.9,
					Importance:  0.7,
				})
				e.memoryOrchestrator.ProcessConversationTurn(ctx, nil, fmt.Sprintf("Working on stress task %d-%d", id, i), "ok")
				if i%5 == 0 {
					_ = e.memoryOrchestrator.BuildStartupContext(ctx, "stress task")
				}
			}
		}(g)
	}
	wg.Wait()
	elapsed := time.Since(start)
	if _, err := e.memoryGraph.RunConsolidation(ctx); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("stress: 8 goroutines x 15 iterations completed in %s; heap_alloc=%dKB -> %dKB", elapsed, before.HeapAlloc/1024, after.HeapAlloc/1024)
}
