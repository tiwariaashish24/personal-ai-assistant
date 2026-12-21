package engine

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemoryEpisode struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"` // conversation | project_activity | decision | event
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	OccurredAt time.Time `json:"occurredAt"`
	SourceRef  string    `json:"sourceRef,omitempty"`
	NodeIDs    []string  `json:"nodeIds,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func validEpisodeKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "conversation", "project_activity", "decision", "event":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return "conversation"
	}
}

func (s *MemoryGraphStore) RecordEpisode(ctx context.Context, ep MemoryEpisode) (MemoryEpisode, error) {
	if s == nil || s.db == nil {
		return MemoryEpisode{}, errors.New("memory graph is unavailable")
	}
	ep.Kind = validEpisodeKind(ep.Kind)
	ep.Title = safeMemoryText(ep.Title, 240)
	ep.Summary = safeMemoryText(ep.Summary, 2000)
	ep.SourceRef = safeMemoryText(ep.SourceRef, 200)
	if ep.Title == "" {
		return MemoryEpisode{}, errors.New("episode title is required")
	}
	if isCredentialMemory(ep.Title + "\n" + ep.Summary) {
		return MemoryEpisode{}, errors.New("credentials and authentication secrets cannot be stored in episodic memory")
	}
	if sensitive, reason := detectSensitiveMemory(ep.Title+"\n"+ep.Summary, ""); sensitive {
		return MemoryEpisode{}, errors.New("sensitive episodic content (" + reason + ") cannot be stored automatically")
	}
	if ep.ID == "" {
		ep.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if ep.OccurredAt.IsZero() {
		ep.OccurredAt = now
	}
	ep.OccurredAt = ep.OccurredAt.UTC()
	ep.CreatedAt = now
	ep.UpdatedAt = now
	if ep.NodeIDs == nil {
		ep.NodeIDs = []string{}
	}
	// Deduplicate node IDs
	seen := map[string]bool{}
	cleanIDs := make([]string, 0, len(ep.NodeIDs))
	for _, id := range ep.NodeIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	ep.NodeIDs = cleanIDs
	nodeJSON, _ := json.Marshal(ep.NodeIDs)

	_, err := s.db.ExecContext(ctx, `INSERT INTO memory_episodes(id,kind,title,summary,occurred_at,source_ref,node_ids_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		ep.ID, ep.Kind, ep.Title, ep.Summary, ep.OccurredAt.Format(time.RFC3339Nano), ep.SourceRef, string(nodeJSON), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return MemoryEpisode{}, err
	}
	for _, nodeID := range ep.NodeIDs {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_episode_links(episode_id,node_id,relationship) VALUES(?,?,'MENTIONS') ON CONFLICT(episode_id,node_id) DO NOTHING`, ep.ID, nodeID)
	}
	return ep, nil
}

func (s *MemoryGraphStore) UpdateEpisode(ctx context.Context, ep MemoryEpisode) (MemoryEpisode, error) {
	if s == nil || s.db == nil {
		return MemoryEpisode{}, errors.New("memory graph is unavailable")
	}
	ep.ID = strings.TrimSpace(ep.ID)
	ep.Title = safeMemoryText(ep.Title, 240)
	ep.Summary = safeMemoryText(ep.Summary, 2000)
	ep.Kind = validEpisodeKind(ep.Kind)
	if ep.ID == "" || ep.Title == "" {
		return MemoryEpisode{}, errors.New("episode id and title are required")
	}
	if isCredentialMemory(ep.Title + "\n" + ep.Summary) {
		return MemoryEpisode{}, errors.New("credentials and authentication secrets cannot be stored in episodic memory")
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE memory_episodes SET kind=?,title=?,summary=?,updated_at=? WHERE id=?`,
		ep.Kind, ep.Title, ep.Summary, now.Format(time.RFC3339Nano), ep.ID)
	if err != nil {
		return MemoryEpisode{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return MemoryEpisode{}, errors.New("episode not found")
	}
	ep.UpdatedAt = now
	return ep, nil
}

func (s *MemoryGraphStore) DeleteEpisode(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return errors.New("memory graph is unavailable")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("episode id is required")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_episodes WHERE id=?`, id)
	return err
}

func (s *MemoryGraphStore) ListEpisodes(ctx context.Context, kind, query string, since, until time.Time, limit int) ([]MemoryEpisode, error) {
	if s == nil || s.db == nil {
		return []MemoryEpisode{}, errors.New("memory graph is unavailable")
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	where := []string{"1=1"}
	args := []any{}
	if k := strings.TrimSpace(kind); k != "" && !strings.EqualFold(k, "all") {
		where = append(where, "kind=?")
		args = append(args, validEpisodeKind(k))
	}
	if q := strings.TrimSpace(query); q != "" {
		where = append(where, "(title LIKE '%'||?||'%' OR summary LIKE '%'||?||'%')")
		args = append(args, q, q)
	}
	if !since.IsZero() {
		where = append(where, "occurred_at >= ?")
		args = append(args, since.UTC().Format(time.RFC3339Nano))
	}
	if !until.IsZero() {
		where = append(where, "occurred_at <= ?")
		args = append(args, until.UTC().Format(time.RFC3339Nano))
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,title,summary,occurred_at,source_ref,node_ids_json,created_at,updated_at FROM memory_episodes WHERE `+strings.Join(where, " AND ")+` ORDER BY occurred_at DESC LIMIT ?`, args...)
	if err != nil {
		return []MemoryEpisode{}, err
	}
	defer rows.Close()
	out := []MemoryEpisode{}
	for rows.Next() {
		var ep MemoryEpisode
		var occ, nodeJSON, cr, up string
		if rows.Scan(&ep.ID, &ep.Kind, &ep.Title, &ep.Summary, &occ, &ep.SourceRef, &nodeJSON, &cr, &up) != nil {
			continue
		}
		ep.OccurredAt, _ = time.Parse(time.RFC3339Nano, occ)
		ep.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		ep.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
		_ = json.Unmarshal([]byte(nodeJSON), &ep.NodeIDs)
		out = append(out, ep)
	}
	return out, rows.Err()
}

// FirstEpisodeForTopic answers temporal questions such as "When did I start working on LISA?".
func (s *MemoryGraphStore) FirstEpisodeForTopic(ctx context.Context, topic string) (*MemoryEpisode, *MemoryNode, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil, nil, errors.New("topic is required")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,title,summary,occurred_at,source_ref,node_ids_json,created_at,updated_at FROM memory_episodes WHERE title LIKE '%'||?||'%' OR summary LIKE '%'||?||'%' ORDER BY occurred_at ASC LIMIT 1`, topic, topic)
	if err == nil {
		defer rows.Close()
		if rows.Next() {
			var ep MemoryEpisode
			var occ, nodeJSON, cr, up string
			if rows.Scan(&ep.ID, &ep.Kind, &ep.Title, &ep.Summary, &occ, &ep.SourceRef, &nodeJSON, &cr, &up) == nil {
				ep.OccurredAt, _ = time.Parse(time.RFC3339Nano, occ)
				ep.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
				ep.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
				_ = json.Unmarshal([]byte(nodeJSON), &ep.NodeIDs)
				return &ep, nil, nil
			}
		}
	}
	// Fallback to earliest matching node created_at
	g, err := s.Graph(ctx, topic, 20)
	if err != nil || len(g.Nodes) == 0 {
		return nil, nil, nil
	}
	sort.SliceStable(g.Nodes, func(i, j int) bool { return g.Nodes[i].CreatedAt.Before(g.Nodes[j].CreatedAt) })
	earliest := g.Nodes[0]
	return nil, &earliest, nil
}
