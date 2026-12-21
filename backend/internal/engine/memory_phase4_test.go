package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeMemoryEmbedder struct {
	model string
	vec   func(text string) []float32
}

func (f fakeMemoryEmbedder) Model() string { return f.model }
func (f fakeMemoryEmbedder) Embed(_ context.Context, input []string) ([][]float32, error) {
	out := make([][]float32, len(input))
	for i, s := range input {
		out[i] = f.vec(s)
	}
	return out, nil
}

func newMemoryTestEngine(t *testing.T) (*Engine, *AgentTaskStore) {
	t.Helper()
	store, err := OpenAgentTaskStore("file:" + t.Name() + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mg := NewMemoryGraphStore(store.db)
	return &Engine{memoryGraph: mg, ai: &aiAssistant{client: &http.Client{Timeout: 5 * time.Second}}}, store
}

func TestMemoryPrivacyCredentialsAndPendingApproval(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	ctx := context.Background()

	// Credentials must be rejected everywhere
	for _, secret := range []string{
		"Remember this: API key: sk-1234567890abcdefghijklmnop",
		"Remember that my password=supersecret",
		"Remember this: token: eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.signature",
	} {
		if _, handled, err := e.executeMemoryIntent(ctx, secret); !handled || err == nil {
			t.Fatalf("expected credential rejection for %q: handled=%v err=%v", secret, handled, err)
		}
	}
	if _, err := e.memoryGraph.QueuePending(ctx, MemoryPendingItem{
		Kind: "manual",
		Node: &MemoryNode{Name: "Key", Description: "api_key=abcdef12345", Category: "user_fact"},
	}); err == nil {
		t.Fatal("QueuePending accepted credential")
	}

	// Sensitive information must NEVER be silently stored — queued for approval
	res, handled, err := e.executeMemoryIntent(ctx, "Remember that my email is alice@example.com")
	if err != nil || !handled || !strings.Contains(strings.ToLower(res.Output), "approval") {
		t.Fatalf("expected sensitive pending approval, got: %+v handled=%v err=%v", res, handled, err)
	}
	all, _ := e.memoryGraph.Graph(ctx, "", 50)
	if len(all.Nodes) != 0 {
		t.Fatalf("sensitive memory was stored before approval: %+v", all.Nodes)
	}
	pending, err := e.memoryGraph.ListPending(ctx)
	if err != nil || len(pending) != 1 {
		t.Fatalf("expected 1 pending item, got %+v err=%v", pending, err)
	}

	// Approve pending item -> moves to active graph
	saved, err := e.memoryGraph.ApprovePending(ctx, pending[0].ID)
	if err != nil || !saved.Sensitive {
		t.Fatalf("ApprovePending failed: %+v err=%v", saved, err)
	}
	all, _ = e.memoryGraph.Graph(ctx, "", 50)
	if len(all.Nodes) != 1 {
		t.Fatalf("expected 1 node after approval, got %d", len(all.Nodes))
	}

	// Rejecting another sensitive fact keeps it out of the graph
	_, _, err = e.executeMemoryIntent(ctx, "Remember that my blood type is O positive")
	if err != nil {
		t.Fatal(err)
	}
	pending, _ = e.memoryGraph.ListPending(ctx)
	if len(pending) != 1 {
		t.Fatalf("expected 1 new pending item, got %d", len(pending))
	}
	if err := e.memoryGraph.RejectPending(ctx, pending[0].ID); err != nil {
		t.Fatal(err)
	}
	all, _ = e.memoryGraph.Graph(ctx, "", 50)
	if len(all.Nodes) != 1 {
		t.Fatalf("rejected memory leaked into graph: %+v", all.Nodes)
	}
}

func TestMemoryContradictionConflictResolutionAndHistory(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	ctx := context.Background()

	// Seed existing preference
	orig, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{
		Name: "Editor theme", Category: "preference", Description: "Prefers dark mode in VS Code", Confidence: 0.9, Importance: 0.7,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate AI extraction returning conflicting preference (light vs dark)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"nodes\":[{\"name\":\"Editor theme\",\"description\":\"Prefers light mode in VS Code\",\"category\":\"preference\",\"confidence\":0.92,\"importance\":0.7}],\"edges\":[]}"}}]}`))
	}))
	defer srv.Close()
	e.ai.endpoint = srv.URL + "/v1/chat/completions"
	e.ai.model = "qwen2.5:3b"

	if err := e.memoryGraph.LearnFromConversation(ctx, e.ai, "Actually I prefer light mode in VS Code now"); err != nil {
		t.Fatal(err)
	}

	// Existing node must NOT be silently overwritten!
	after, _ := e.memoryGraph.GetNodeByID(ctx, orig.ID)
	if !strings.Contains(after.Description, "dark mode") {
		t.Fatalf("conflicting extraction silently overwrote existing memory: %q", after.Description)
	}
	conflicts, err := e.memoryGraph.ListConflicts(ctx, true)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("expected 1 open conflict, got %+v err=%v", conflicts, err)
	}

	// Merge resolution updates version history and preserves both details
	merged, err := e.memoryGraph.ResolveConflict(ctx, conflicts[0].ID, "merge")
	if err != nil {
		t.Fatal(err)
	}
	if merged.Version < 2 || !strings.Contains(merged.Description, "dark mode") || !strings.Contains(merged.Description, "light mode") {
		t.Fatalf("unexpected merged node: %+v", merged)
	}
	history, err := e.memoryGraph.NodeHistory(ctx, orig.ID)
	if err != nil || len(history) < 2 {
		t.Fatalf("expected version history entries, got %+v err=%v", history, err)
	}

	// Pausing automatic learning prevents extraction from saving
	if _, err := e.memoryGraph.UpdateSettings(ctx, MemorySettings{Automatic: false, MaxContextChars: 2400, StaleDays: 90}); err != nil {
		t.Fatal(err)
	}
	if err := e.memoryGraph.LearnFromConversation(ctx, e.ai, "I prefer using light mode forever"); err != nil {
		t.Fatal(err)
	}
	if open, _ := e.memoryGraph.ListConflicts(ctx, true); len(open) != 0 {
		t.Fatalf("paused automatic memory still created conflict: %+v", open)
	}
}

func TestMemoryNaturalLanguageCommandsAndGraphTraversal(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	ctx := context.Background()

	// Seed rich personal graph
	profile, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Ashish", Category: "profile", Description: "Software engineer building AI desktop assistants", Confidence: 0.95, Importance: 0.9})
	skill, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Go programming", Category: "skill", Description: "Backend services and concurrency", Confidence: 0.9, Importance: 0.8})
	proj, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "LISA", Category: "project", Description: "Personal desktop assistant with Neural Memory", Confidence: 0.98, Importance: 0.95})
	dec, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "SQLite graph choice", Category: "decision", Description: "Chose local SQLite for privacy-first graph persistence", Confidence: 0.95, Importance: 0.85})
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: profile.ID, Target: proj.ID, Relationship: "BUILDS", Bidirectional: true, Confidence: 0.95})
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: proj.ID, Target: skill.ID, Relationship: "USES", Bidirectional: true, Confidence: 0.9})
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: proj.ID, Target: dec.ID, Relationship: "DECIDED", Bidirectional: true, Confidence: 0.9})

	checks := []struct {
		cmd  string
		want string
	}{
		{"What do you know about me?", "LISA"},
		{"Show my profile", "Ashish"},
		{"Show my skills", "Go programming"},
		{"Show my projects", "LISA"},
		{"Show previous decisions", "SQLite graph choice"},
		{"What did we discuss about my project LISA?", "Neural Memory"},
		{"Show everything connected to my project LISA", "BUILDS"},
		{"Update my information: LISA to Go and Electron desktop assistant with 3D Neural Memory", "v2"},
		{"Correct this memory: LISA to Privacy-first desktop assistant", "v3"},
	}
	for _, tc := range checks {
		res, handled, err := e.executeMemoryIntent(ctx, tc.cmd)
		if err != nil || !handled || !strings.Contains(res.Output, tc.want) {
			t.Fatalf("intent %q failed: handled=%v err=%v out=%q want=%q", tc.cmd, handled, err, res.Output, tc.want)
		}
	}

	// Forget single exact memory
	res, handled, err := e.executeMemoryIntent(ctx, "Forget this information: SQLite graph choice")
	if err != nil || !handled || !strings.Contains(res.Output, "removed") {
		t.Fatalf("forget failed: %+v handled=%v err=%v", res, handled, err)
	}

	// Verify outdated detection & dashboard snapshot stats
	oldTime := time.Now().UTC().AddDate(0, 0, -120).Format(time.RFC3339Nano)
	_, _ = e.memoryGraph.db.ExecContext(ctx, `UPDATE memory_nodes SET updated_at=? WHERE id=?`, oldTime, skill.ID)
	dash, err := e.memoryGraph.DashboardSnapshot(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if dash.Stats.TotalNodes != 3 || dash.Stats.OutdatedCount != 1 {
		t.Fatalf("unexpected dashboard stats: %+v", dash.Stats)
	}
	if dash.Stats.CategoryCounts["project"] != 1 {
		t.Fatalf("unexpected category counts: %+v", dash.Stats.CategoryCounts)
	}

	// Verify edge update
	edge := dash.Graph.Edges[0]
	edge.Relationship = "OWNS_PROJECT"
	edge.EvidenceRef = "conv-123"
	if _, err := e.memoryGraph.UpdateEdge(ctx, edge); err != nil {
		t.Fatalf("UpdateEdge failed: %v", err)
	}
}

func TestMemoryHybridSemanticRetrievalAndAccessTracking(t *testing.T) {
	e, _ := newMemoryTestEngine(t)
	ctx := context.Background()
	e.memoryGraph.embedder = fakeMemoryEmbedder{
		model: "fake-embed",
		vec: func(text string) []float32 {
			lower := strings.ToLower(text)
			switch {
			case strings.Contains(lower, "vector") || strings.Contains(lower, "semantic") || strings.Contains(lower, "embeddings"):
				return []float32{1, 0, 0}
			case strings.Contains(lower, "guitar") || strings.Contains(lower, "music"):
				return []float32{0, 1, 0}
			default:
				return []float32{0, 0, 1}
			}
		},
	}

	n1, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Neural Retrieval", Category: "project", Description: "Uses vector embeddings for recall", Confidence: 0.9, Importance: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	// Trigger ON CONFLICT update and confirm embedding stays attached to n1.ID
	n1Updated, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Neural Retrieval", Category: "project", Description: "Uses vector embeddings for fast recall", Confidence: 0.95, Importance: 0.85})
	if err != nil || n1Updated.ID != n1.ID {
		t.Fatalf("unexpected upsert result: %+v err=%v", n1Updated, err)
	}
	n2, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Hobby", Category: "preference", Description: "Likes playing guitar on weekends", Confidence: 0.8, Importance: 0.5})
	neighbor, _ := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Ollama", Category: "technology", Description: "Local LLM runtime", Confidence: 0.9, Importance: 0.7})
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: n1.ID, Target: neighbor.ID, Relationship: "POWERED_BY", Bidirectional: true, Confidence: 0.9})

	// Semantic query shares NO keywords with "vector embeddings" except via embedding vector
	ctxBlock := e.memoryGraph.FormatContext(ctx, "how does semantic recall work?", 5)
	if !strings.Contains(ctxBlock, "Neural Retrieval") || !strings.Contains(ctxBlock, "Ollama") {
		t.Fatalf("expected semantic + 1-hop graph context, got: %q", ctxBlock)
	}
	if strings.Contains(ctxBlock, n2.Name) {
		// Acceptable only if low ranked, verify Neural Retrieval ranked first
		if strings.Index(ctxBlock, "Neural Retrieval") > strings.Index(ctxBlock, n2.Name) {
			t.Fatalf("semantic match did not outrank unrelated memory: %q", ctxBlock)
		}
	}

	// Verify access count incremented on retrieval
	reloaded, _ := e.memoryGraph.GetNodeByID(ctx, n1.ID)
	if reloaded.AccessCount < 1 {
		t.Fatalf("expected access count >= 1, got %d", reloaded.AccessCount)
	}

	// Trivial desktop/media commands must skip retrieval and learning
	if got := e.memoryGraph.FormatContext(ctx, "play a song on Spotify", 5); got != "" {
		t.Fatalf("expected empty context for trivial media command, got %q", got)
	}
	if shouldLearnFromConversation("play a song on Spotify") {
		t.Fatal("shouldLearnFromConversation returned true for trivial media command")
	}
}

type failingMemoryEmbedder struct{}

func (failingMemoryEmbedder) Model() string { return "offline-test" }
func (failingMemoryEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, http.ErrServerClosed
}

func TestMemoryPhase41RegressionsAndRestartPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "phase41.db")
	ctx := context.Background()

	// Session 1: Create, rename/recategorize by ID, duplicate edge ID check, sensitive pending, source row
	store1, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	mg1 := NewMemoryGraphStore(store1.db)
	e1 := &Engine{memoryGraph: mg1}

	a, err := mg1.UpsertNode(ctx, MemoryNode{Name: "Aurora", Category: "project", Description: "Desktop AI", Confidence: 0.95, Importance: 0.9})
	if err != nil {
		t.Fatal(err)
	}
	b, err := mg1.UpsertNode(ctx, MemoryNode{Name: "Go", Category: "technology", Description: "Backend language", Confidence: 0.9, Importance: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := mg1.UpsertNode(ctx, MemoryNode{ID: b.ID, Name: "Golang", Category: "skill", Description: "Renamed skill", Confidence: 0.92, Importance: 0.85})
	if err != nil {
		t.Fatalf("rename/recategorize by ID failed: %v", err)
	}
	if renamed.ID != b.ID || renamed.Name != "Golang" || renamed.Category != "skill" || renamed.Version < 2 {
		t.Fatalf("unexpected renamed node: %+v", renamed)
	}

	edge1, err := mg1.AddEdge(ctx, MemoryEdge{Source: a.ID, Target: renamed.ID, Relationship: "USES", Bidirectional: true, Confidence: 0.9})
	if err != nil {
		t.Fatal(err)
	}
	edge2, err := mg1.AddEdge(ctx, MemoryEdge{Source: a.ID, Target: renamed.ID, Relationship: "USES", Bidirectional: true, Confidence: 0.96, EvidenceRef: "conv-2"})
	if err != nil {
		t.Fatal(err)
	}
	if edge2.ID != edge1.ID {
		t.Fatalf("duplicate AddEdge returned new ID %q instead of persisted ID %q", edge2.ID, edge1.ID)
	}
	if _, err := mg1.UpdateEdge(ctx, MemoryEdge{ID: edge2.ID, Relationship: "BUILT_WITH", Bidirectional: true, Confidence: 0.97, EvidenceRef: "conv-3"}); err != nil {
		t.Fatalf("UpdateEdge using returned duplicate ID failed: %v", err)
	}

	_ = mg1.recordSource(ctx, "conversation", "chat", "seed summary")
	if _, _, err := e1.executeMemoryIntent(ctx, "Remember that my email is phase41@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := store1.Close(); err != nil {
		t.Fatal(err)
	}

	// Session 2: Reopen same SQLite DB with offline failing embedder
	store2, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	mg2 := NewMemoryGraphStore(store2.db)
	mg2.embedder = failingMemoryEmbedder{}

	dash, err := mg2.DashboardSnapshot(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if dash.Stats.TotalNodes != 2 || dash.Stats.TotalEdges != 1 || dash.Stats.PendingApprovals != 1 {
		t.Fatalf("restart persistence mismatch: %+v", dash.Stats)
	}
	if dash.Graph.Edges[0].Relationship != "BUILT_WITH" {
		t.Fatalf("expected updated edge after restart, got %+v", dash.Graph.Edges[0])
	}
	// Offline embedder must gracefully fall back to keyword/token + graph retrieval
	offlineCtx := mg2.FormatContext(ctx, "tell me about Aurora", 5)
	if !strings.Contains(offlineCtx, "Aurora") || !strings.Contains(offlineCtx, "Golang") {
		t.Fatalf("expected offline fallback context to include Aurora and neighbor Golang, got %q", offlineCtx)
	}

	// DeleteAll must clear nodes, pending items, conflicts, and sources
	if err := mg2.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	dashAfter, err := mg2.DashboardSnapshot(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if dashAfter.Stats.TotalNodes != 0 || dashAfter.Stats.TotalEdges != 0 || dashAfter.Stats.PendingApprovals != 0 {
		t.Fatalf("DeleteAll left lingering records: %+v", dashAfter.Stats)
	}
	var srcCount int
	if err := store2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_sources`).Scan(&srcCount); err != nil || srcCount != 0 {
		t.Fatalf("DeleteAll left %d memory_sources rows (err=%v)", srcCount, err)
	}
}

func TestMemoryPhase42BackfillInvalidationAndFullDeletionAudit(t *testing.T) {
	e, store := newMemoryTestEngine(t)
	ctx := context.Background()

	// Verify PRAGMA foreign_keys = ON
	var fk int
	if err := store.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("expected PRAGMA foreign_keys = 1, got %d (err=%v)", fk, err)
	}

	// Seed two nodes while embedder is nil, plus a stale model embedding on node B
	a, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "Project Orion", Category: "project", Description: "Local vector search assistant", Confidence: 0.9, Importance: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{Name: "SQLite Storage", Category: "technology", Description: "Embedded relational database", Confidence: 0.9, Importance: 0.7})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = e.memoryGraph.AddEdge(ctx, MemoryEdge{Source: a.ID, Target: b.ID, Relationship: "STORES_IN", Bidirectional: true, Confidence: 0.9})
	srcID := e.memoryGraph.recordSource(ctx, "conversation", "chat", "orion note")
	_, _ = store.db.ExecContext(ctx, `UPDATE memory_nodes SET source_ref=? WHERE id=?`, srcID, a.ID)
	e.memoryGraph.recordObservation(ctx, a.ID, "uses vector search", 0.9, srcID)
	_, _ = e.memoryGraph.recordConflict(ctx, a, MemoryNode{Name: "Project Orion", Category: "project", Description: "Cloud database"}, "conflict")
	_, _ = e.memoryGraph.QueuePending(ctx, MemoryPendingItem{Kind: "conflict", ExistingNodeID: a.ID, Node: &MemoryNode{Name: "Project Orion", Category: "project", Description: "Cloud database"}, Reason: "conflict"})
	_, _ = store.db.ExecContext(ctx, `INSERT INTO memory_embeddings(node_id,model,vector,updated_at) VALUES(?,?,?,?)`, b.ID, "old-model", encodeMemoryEmbedding([]float32{0.1, 0.2}), time.Now().UTC().Format(time.RFC3339Nano))

	// Attach live-like fake embedder and backfill existing nodes WITHOUT duplicates or version bumps
	e.memoryGraph.embedder = fakeMemoryEmbedder{
		model: "nomic-embed-text",
		vec: func(text string) []float32 {
			if strings.Contains(text, "Orion") {
				return []float32{1, 0, 0}
			}
			return []float32{0, 1, 0}
		},
	}
	updated, err := e.memoryGraph.BackfillEmbeddings(ctx, 50)
	if err != nil || updated != 2 {
		t.Fatalf("expected 2 backfilled embeddings, got updated=%d err=%v", updated, err)
	}
	// Second backfill must be a no-op
	if updated2, err := e.memoryGraph.BackfillEmbeddings(ctx, 50); err != nil || updated2 != 0 {
		t.Fatalf("expected idempotent backfill 0, got %d err=%v", updated2, err)
	}
	reloadedA, _ := e.memoryGraph.GetNodeByID(ctx, a.ID)
	if reloadedA.Version != 1 {
		t.Fatalf("backfill mutated node version: got %d", reloadedA.Version)
	}
	var nodeCount int
	_ = store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_nodes`).Scan(&nodeCount)
	if nodeCount != 2 {
		t.Fatalf("backfill duplicated nodes: got %d", nodeCount)
	}

	// Updating node text while embedder is offline MUST invalidate stale embedding
	e.memoryGraph.embedder = failingMemoryEmbedder{}
	if _, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{ID: b.ID, Name: "SQLite Storage", Category: "technology", Description: "Updated description offline", Confidence: 0.92, Importance: 0.75}); err != nil {
		t.Fatal(err)
	}
	var bEmbCount int
	_ = store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_embeddings WHERE node_id=?`, b.ID).Scan(&bEmbCount)
	if bEmbCount != 0 {
		t.Fatalf("expected stale embedding to be invalidated on offline text update, found %d", bEmbCount)
	}

	// Audit DeleteNode across EVERY referencing table
	if err := e.memoryGraph.DeleteNode(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	for _, tableCheck := range []struct {
		name string
		sql  string
	}{
		{"memory_nodes", `SELECT COUNT(*) FROM memory_nodes WHERE id='` + a.ID + `'`},
		{"memory_edges", `SELECT COUNT(*) FROM memory_edges WHERE source_node='` + a.ID + `' OR target_node='` + a.ID + `'`},
		{"memory_embeddings", `SELECT COUNT(*) FROM memory_embeddings WHERE node_id='` + a.ID + `'`},
		{"memory_observations", `SELECT COUNT(*) FROM memory_observations WHERE node_id='` + a.ID + `'`},
		{"memory_node_meta", `SELECT COUNT(*) FROM memory_node_meta WHERE node_id='` + a.ID + `'`},
		{"memory_conflicts", `SELECT COUNT(*) FROM memory_conflicts WHERE node_id='` + a.ID + `'`},
		{"memory_node_access", `SELECT COUNT(*) FROM memory_node_access WHERE node_id='` + a.ID + `'`},
		{"memory_history", `SELECT COUNT(*) FROM memory_history WHERE node_id='` + a.ID + `'`},
		{"memory_pending", `SELECT COUNT(*) FROM memory_pending`},
		{"memory_sources", `SELECT COUNT(*) FROM memory_sources WHERE id='` + srcID + `'`},
	} {
		var c int
		if err := store.db.QueryRowContext(ctx, tableCheck.sql).Scan(&c); err != nil || c != 0 {
			t.Fatalf("DeleteNode leaked %d row(s) in %s (err=%v)", c, tableCheck.name, err)
		}
	}

	// Audit DeleteAll across ALL memory tables including legacy Phase 1 tables
	_, _ = store.db.ExecContext(ctx, `INSERT INTO memories(id,category,content,created_at,updated_at) VALUES('m1','fact','legacy','2026-01-01','2026-01-01')`)
	_, _ = store.db.ExecContext(ctx, `INSERT INTO memory_updates(id,memory_id,operation,created_at) VALUES('u1','m1','create','2026-01-01')`)
	_, _ = store.db.ExecContext(ctx, `INSERT INTO memory_access_logs(id,memory_id,query_hash,created_at) VALUES('a1','m1','hash','2026-01-01')`)
	if err := e.memoryGraph.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"memory_nodes", "memory_edges", "memory_embeddings", "memory_observations",
		"memory_node_meta", "memory_conflicts", "memory_node_access", "memory_history",
		"memory_pending", "memory_sources", "memories", "memory_updates", "memory_access_logs",
	} {
		var c int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&c); err != nil || c != 0 {
			t.Fatalf("DeleteAll leaked %d row(s) in %s (err=%v)", c, table, err)
		}
	}
}
