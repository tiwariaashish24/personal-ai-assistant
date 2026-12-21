package engine

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemoryConsolidationRun struct {
	ID              string    `json:"id"`
	Status          string    `json:"status"`
	DuplicatesFound int       `json:"duplicatesFound"`
	LinksSuggested  int       `json:"linksSuggested"`
	OutdatedFound   int       `json:"outdatedFound"`
	EpisodesGrouped int       `json:"episodesGrouped"`
	Summary         string    `json:"summary"`
	DurationMs      int64     `json:"durationMs"`
	CreatedAt       time.Time `json:"createdAt"`
}

func suggestionFingerprint(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(strings.ToLower(strings.TrimSpace(p))))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// RunConsolidation performs a resource-aware, non-destructive consolidation pass.
// It uses only persisted SQLite graph data and existing float32 embeddings — zero LLM calls.
// Potential duplicates, links, and outdated memories are surfaced as suggestions,
// never destructively merged or silently overwritten.
func (s *MemoryGraphStore) RunConsolidation(ctx context.Context) (MemoryConsolidationRun, error) {
	started := time.Now()
	run := MemoryConsolidationRun{
		ID:        uuid.NewString(),
		Status:    "completed",
		CreatedAt: started.UTC(),
	}
	if s == nil || s.db == nil {
		run.Status = "skipped"
		run.Summary = "Memory store unavailable."
		return run, nil
	}
	settings := s.GetProactiveSettings(ctx)
	if !settings.GlobalEnabled || !settings.ConsolidationEnabled {
		run.Status = "paused"
		run.Summary = "Memory consolidation is paused by user settings."
		return run, nil
	}
	if err := ctx.Err(); err != nil {
		return run, err
	}

	g, err := s.Graph(ctx, "", 300)
	if err != nil {
		run.Status = "failed"
		run.Summary = err.Error()
		return run, err
	}

	// Build linked edge lookup
	linked := map[string]bool{}
	for _, e := range g.Edges {
		linked[e.Source+"|"+e.Target] = true
		linked[e.Target+"|"+e.Source] = true
	}

	// Load existing vectors (if any) without calling Ollama
	vecs := map[string][]float32{}
	if rows, err := s.db.QueryContext(ctx, `SELECT node_id, vector FROM memory_embeddings`); err == nil {
		for rows.Next() {
			var id string
			var blob []byte
			if rows.Scan(&id, &blob) != nil || len(blob)%4 != 0 || len(blob) > 16384 {
				continue
			}
			v := make([]float32, len(blob)/4)
			for i := range v {
				v[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
			}
			vecs[id] = v
		}
		rows.Close()
	}

	// Precompute tokens once
	tokens := make(map[string]map[string]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		tokens[n.ID] = memoryContentTokens(n.Name + " " + n.Description)
	}

	for i := 0; i < len(g.Nodes); i++ {
		if err := ctx.Err(); err != nil {
			return run, err
		}
		a := g.Nodes[i]
		if a.Status == "superseded" {
			continue
		}
		if a.Outdated {
			run.OutdatedFound++
			fp := suggestionFingerprint("outdated", a.ID)
			_, _ = s.CreateSuggestion(ctx, MemorySuggestion{
				Fingerprint:      fp,
				Kind:             "outdated_review",
				Title:            "Review outdated memory: " + a.Name,
				Reason:           fmt.Sprintf("Memory \"%s\" has not been updated recently and may be stale.", a.Name),
				MemoryRefs:       []string{a.ID},
				Confidence:       0.72,
				Priority:         "low",
				SuggestedAction:  fmt.Sprintf("Correct this memory: %s to <updated value>", a.Name),
				RequiresApproval: true,
				ExpiresAt:        time.Now().UTC().Add(14 * 24 * time.Hour),
			})
		}

		for j := i + 1; j < len(g.Nodes); j++ {
			b := g.Nodes[j]
			if b.Status == "superseded" {
				continue
			}
			jac := memoryJaccard(tokens[a.ID], tokens[b.ID])
			sim := 0.0
			if va, ok1 := vecs[a.ID]; ok1 {
				if vb, ok2 := vecs[b.ID]; ok2 && len(va) == len(vb) {
					sim = float64(cosineSimilarity(va, vb))
				}
			}

			// 1. Potential duplicate detection (non-destructive suggestion only)
			sameCat := strings.EqualFold(a.Category, b.Category)
			if sameCat && (jac >= 0.72 || sim >= 0.90) && run.DuplicatesFound < 10 {
				run.DuplicatesFound++
				fp := suggestionFingerprint("dup", minString(a.ID, b.ID), maxString(a.ID, b.ID))
				_, _ = s.CreateSuggestion(ctx, MemorySuggestion{
					Fingerprint:      fp,
					Kind:             "duplicate_review",
					Title:            fmt.Sprintf("Possible duplicate: %s & %s", a.Name, b.Name),
					Reason:           fmt.Sprintf("High similarity in category %q (token overlap %.0f%%, cosine %.2f). Review manually before merging.", a.Category, jac*100, sim),
					MemoryRefs:       []string{a.ID, b.ID},
					Confidence:       math.Min(0.95, math.Max(jac, sim)),
					Priority:         "normal",
					SuggestedAction:  "Open Memory Dashboard to review and merge or delete duplicate.",
					RequiresApproval: true,
					ExpiresAt:        time.Now().UTC().Add(14 * 24 * time.Hour),
				})
				continue
			}

			// 2. Meaningful relationship discovery between unlinked nodes
			if !linked[a.ID+"|"+b.ID] && (jac >= 0.40 || sim >= 0.78) && run.LinksSuggested < 10 {
				run.LinksSuggested++
				fp := suggestionFingerprint("link", minString(a.ID, b.ID), maxString(a.ID, b.ID))
				_, _ = s.CreateSuggestion(ctx, MemorySuggestion{
					Fingerprint:      fp,
					Kind:             "relationship_suggestion",
					Title:            fmt.Sprintf("Link %s ↔ %s?", a.Name, b.Name),
					Reason:           fmt.Sprintf("Related content detected (token overlap %.0f%%, cosine %.2f).", jac*100, sim),
					MemoryRefs:       []string{a.ID, b.ID},
					Confidence:       math.Min(0.9, math.Max(jac, sim*0.9)),
					Priority:         "low",
					SuggestedAction:  fmt.Sprintf("Link %s and %s in the 3D Memory Graph.", a.Name, b.Name),
					RequiresApproval: true,
					ExpiresAt:        time.Now().UTC().Add(14 * 24 * time.Hour),
				})
			}
		}
	}

	// 3. Group unlinked episodes that mention an existing node name
	eps, _ := s.ListEpisodes(ctx, "all", "", time.Time{}, time.Time{}, 50)
	for _, ep := range eps {
		hay := strings.ToLower(ep.Title + " " + ep.Summary)
		for _, n := range g.Nodes {
			if len([]rune(n.Name)) < 3 {
				continue
			}
			if strings.Contains(hay, strings.ToLower(n.Name)) {
				already := false
				for _, id := range ep.NodeIDs {
					if id == n.ID {
						already = true
						break
					}
				}
				if !already {
					ep.NodeIDs = append(ep.NodeIDs, n.ID)
					nodeJSON, _ := json.Marshal(ep.NodeIDs)
					_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_episode_links(episode_id,node_id,relationship) VALUES(?,?,'MENTIONS') ON CONFLICT(episode_id,node_id) DO NOTHING`, ep.ID, n.ID)
					_, _ = s.db.ExecContext(ctx, `UPDATE memory_episodes SET node_ids_json=? WHERE id=?`, string(nodeJSON), ep.ID)
					run.EpisodesGrouped++
				}
			}
		}
	}

	run.DurationMs = time.Since(started).Milliseconds()
	run.Summary = fmt.Sprintf("Checked %d nodes: %d potential duplicates, %d link suggestions, %d outdated, %d episode links added.",
		len(g.Nodes), run.DuplicatesFound, run.LinksSuggested, run.OutdatedFound, run.EpisodesGrouped)
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_consolidation_runs(id,status,duplicates_found,links_suggested,outdated_found,episodes_grouped,summary,duration_ms,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		run.ID, run.Status, run.DuplicatesFound, run.LinksSuggested, run.OutdatedFound, run.EpisodesGrouped, run.Summary, run.DurationMs, run.CreatedAt.Format(time.RFC3339Nano))
	return run, nil
}

func (s *MemoryGraphStore) ListConsolidationRuns(ctx context.Context, limit int) ([]MemoryConsolidationRun, error) {
	if s == nil || s.db == nil {
		return []MemoryConsolidationRun{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,status,duplicates_found,links_suggested,outdated_found,episodes_grouped,summary,duration_ms,created_at FROM memory_consolidation_runs ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return []MemoryConsolidationRun{}, err
	}
	defer rows.Close()
	out := []MemoryConsolidationRun{}
	for rows.Next() {
		var r MemoryConsolidationRun
		var at string
		if rows.Scan(&r.ID, &r.Status, &r.DuplicatesFound, &r.LinksSuggested, &r.OutdatedFound, &r.EpisodesGrouped, &r.Summary, &r.DurationMs, &at) != nil {
			continue
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, r)
	}
	return out, rows.Err()
}

func minString(a, b string) string {
	if a < b {
		return a
	}
	return b
}

func maxString(a, b string) string {
	if a > b {
		return a
	}
	return b
}
