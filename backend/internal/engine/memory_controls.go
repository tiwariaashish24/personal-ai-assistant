package engine

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemorySettings struct {
	Automatic                bool `json:"automatic"`
	RequireApprovalSensitive bool `json:"requireApprovalSensitive"`
	MaxContextChars          int  `json:"maxContextChars"`
	StaleDays                int  `json:"staleDays"`
}

type MemoryPendingItem struct {
	ID                 string      `json:"id"`
	Kind               string      `json:"kind"` // sensitive | conflict | manual
	Node               *MemoryNode `json:"node,omitempty"`
	ExistingNodeID     string      `json:"existingNodeId,omitempty"`
	ExistingNode       *MemoryNode `json:"existingNode,omitempty"`
	Reason             string      `json:"reason"`
	Sensitivity        string      `json:"sensitivity,omitempty"`
	SourceConversation string      `json:"sourceConversation,omitempty"`
	ConflictID         string      `json:"conflictId,omitempty"`
	CreatedAt          time.Time   `json:"createdAt"`
}

type MemoryHistoryEntry struct {
	ID        string      `json:"id"`
	NodeID    string      `json:"nodeId"`
	Operation string      `json:"operation"`
	Snapshot  *MemoryNode `json:"snapshot,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
}

type MemorySource struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Reference string    `json:"reference"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
}

type MemoryObservation struct {
	ID         string    `json:"id"`
	NodeID     string    `json:"nodeId"`
	Content    string    `json:"content"`
	Confidence float64   `json:"confidence"`
	SourceID   string    `json:"sourceId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type MemoryConflict struct {
	ID            string      `json:"id"`
	NodeID        string      `json:"nodeId"`
	ExistingValue string      `json:"existingValue"`
	ProposedValue string      `json:"proposedValue"`
	Proposed      *MemoryNode `json:"proposed,omitempty"`
	Reason        string      `json:"reason"`
	Status        string      `json:"status"`
	CreatedAt     time.Time   `json:"createdAt"`
	ResolvedAt    *time.Time  `json:"resolvedAt,omitempty"`
}

type MemoryNodeDetails struct {
	Node         MemoryNode           `json:"node"`
	History      []MemoryHistoryEntry `json:"history"`
	Observations []MemoryObservation  `json:"observations"`
	Sources      []MemorySource       `json:"sources"`
	Conflicts    []MemoryConflict     `json:"conflicts"`
	Related      MemoryGraph          `json:"related"`
}

type MemoryStats struct {
	TotalNodes         int            `json:"totalNodes"`
	TotalEdges         int            `json:"totalEdges"`
	PendingApprovals   int            `json:"pendingApprovals"`
	OpenConflicts      int            `json:"openConflicts"`
	OutdatedCount      int            `json:"outdatedCount"`
	SensitiveCount     int            `json:"sensitiveCount"`
	CategoryCounts     map[string]int `json:"categoryCounts"`
}

type MemoryDashboard struct {
	Graph              MemoryGraph         `json:"graph"`
	Stats              MemoryStats         `json:"stats"`
	Settings           MemorySettings      `json:"settings"`
	Pending            []MemoryPendingItem `json:"pending"`
	Conflicts          []MemoryConflict    `json:"conflicts"`
	RecentUpdates      []MemoryNode        `json:"recentUpdates"`
	FrequentlyAccessed []MemoryNode        `json:"frequentlyAccessed"`
	Categories         []string            `json:"categories"`
}

func encodeMemoryEmbedding(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func (s *MemoryGraphStore) storeNodeEmbedding(ctx context.Context, saved MemoryNode) {
	if s == nil || s.embedder == nil || saved.ID == "" {
		return
	}
	text := strings.TrimSpace(saved.Name + "\n" + saved.Description)
	if text == "" {
		return
	}
	vectors, err := s.embedder.Embed(ctx, []string{text})
	if err != nil || len(vectors) != 1 || len(vectors[0]) == 0 {
		return
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_embeddings(node_id,model,vector,updated_at) VALUES(?,?,?,?) ON CONFLICT(node_id) DO UPDATE SET model=excluded.model,vector=excluded.vector,updated_at=excluded.updated_at`, saved.ID, s.embedder.Model(), encodeMemoryEmbedding(vectors[0]), time.Now().UTC().Format(time.RFC3339Nano))
}

// BackfillEmbeddings safely generates missing or model-mismatched embeddings for
// existing memory_nodes without modifying nodes, history, or version numbers.
func (s *MemoryGraphStore) BackfillEmbeddings(ctx context.Context, limit int) (int, error) {
	if s == nil || s.db == nil || s.embedder == nil || s.embedder.Model() == "" {
		return 0, nil
	}
	if limit < 1 || limit > 500 {
		limit = 200
	}
	model := s.embedder.Model()
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.name, n.description
		FROM memory_nodes n
		LEFT JOIN memory_embeddings e ON e.node_id = n.id
		WHERE e.node_id IS NULL OR e.model <> ?
		ORDER BY n.updated_at DESC
		LIMIT ?`, model, limit)
	if err != nil {
		return 0, err
	}
	type item struct {
		id   string
		text string
	}
	var todo []item
	for rows.Next() {
		var id, name, desc string
		if rows.Scan(&id, &name, &desc) != nil {
			continue
		}
		text := strings.TrimSpace(name + "\n" + desc)
		if text != "" {
			todo = append(todo, item{id: id, text: text})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(todo) == 0 {
		return 0, nil
	}
	updated := 0
	const batchSize = 8
	for start := 0; start < len(todo); start += batchSize {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		end := start + batchSize
		if end > len(todo) {
			end = len(todo)
		}
		batch := todo[start:end]
		inputs := make([]string, len(batch))
		for i, b := range batch {
			inputs[i] = b.text
		}
		vectors, err := s.embedder.Embed(ctx, inputs)
		if err != nil || len(vectors) != len(batch) {
			if err != nil {
				return updated, err
			}
			return updated, errors.New("embedding backfill response count mismatch")
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		for i, b := range batch {
			if len(vectors[i]) == 0 {
				continue
			}
			if _, err := s.db.ExecContext(ctx, `INSERT INTO memory_embeddings(node_id,model,vector,updated_at) VALUES(?,?,?,?) ON CONFLICT(node_id) DO UPDATE SET model=excluded.model,vector=excluded.vector,updated_at=excluded.updated_at`, b.id, model, encodeMemoryEmbedding(vectors[i]), now); err == nil {
				updated++
			}
		}
	}
	return updated, nil
}

func (s *MemoryGraphStore) GetNodeByID(ctx context.Context, id string) (MemoryNode, error) {
	if s == nil || s.db == nil {
		return MemoryNode{}, errors.New("memory graph is unavailable")
	}
	var n MemoryNode
	var props, created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT n.id,n.name,n.description,c.name,n.properties_json,n.confidence,n.importance,n.created_at,n.updated_at,n.source_ref FROM memory_nodes n JOIN memory_categories c ON c.id=n.category_id WHERE n.id=?`, id).Scan(&n.ID, &n.Name, &n.Description, &n.Category, &props, &n.Confidence, &n.Importance, &created, &updated, &n.SourceRef)
	if err != nil {
		return n, err
	}
	_ = json.Unmarshal([]byte(props), &n.Properties)
	n.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	n.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	s.enrichNodes(ctx, []MemoryNode{n}, &n)
	return n, nil
}

func (s *MemoryGraphStore) enrichNodes(ctx context.Context, _ []MemoryNode, target *MemoryNode) {
	if target == nil || target.ID == "" {
		return
	}
	slice := []MemoryNode{*target}
	s.enrichNodeSlice(ctx, slice)
	*target = slice[0]
}

func (s *MemoryGraphStore) enrichNodeSlice(ctx context.Context, nodes []MemoryNode) {
	if s == nil || s.db == nil || len(nodes) == 0 {
		return
	}
	staleDays := 90
	if st, err := s.GetSettings(ctx); err == nil && st.StaleDays > 0 {
		staleDays = st.StaleDays
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -staleDays)

	metaByID := make(map[string]struct {
		status     string
		superseded string
		access     int
		lastAccess string
		version    int
		sensitive  int
		srcConv    string
	}, len(nodes))
	rows, err := s.db.QueryContext(ctx, `SELECT node_id,status,superseded_by,access_count,last_accessed_at,version,sensitive,source_conversation FROM memory_node_meta`)
	if err == nil {
		for rows.Next() {
			var id, status, superseded, lastAccess, srcConv string
			var access, version, sensitive int
			if rows.Scan(&id, &status, &superseded, &access, &lastAccess, &version, &sensitive, &srcConv) == nil {
				metaByID[id] = struct {
					status     string
					superseded string
					access     int
					lastAccess string
					version    int
					sensitive  int
					srcConv    string
				}{status, superseded, access, lastAccess, version, sensitive, srcConv}
			}
		}
		rows.Close()
	}
	for i := range nodes {
		if m, ok := metaByID[nodes[i].ID]; ok {
			nodes[i].Status = m.status
			nodes[i].SupersededBy = m.superseded
			nodes[i].AccessCount = m.access
			if m.lastAccess != "" {
				if t, e := time.Parse(time.RFC3339Nano, m.lastAccess); e == nil {
					nodes[i].LastAccessedAt = &t
				}
			}
			nodes[i].Version = m.version
			nodes[i].Sensitive = m.sensitive != 0
			nodes[i].SourceConversation = m.srcConv
		}
		if nodes[i].Status == "" {
			nodes[i].Status = "active"
		}
		if nodes[i].Version < 1 {
			nodes[i].Version = 1
		}
		if nodes[i].Status == "outdated" || (nodes[i].Status == "active" && !nodes[i].UpdatedAt.IsZero() && nodes[i].UpdatedAt.Before(cutoff)) {
			nodes[i].Outdated = true
		}
	}
}

func (s *MemoryGraphStore) recordHistory(ctx context.Context, node MemoryNode, operation string) {
	if s == nil || s.db == nil || node.ID == "" {
		return
	}
	snapshot, err := json.Marshal(node)
	if err != nil {
		return
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_history(id,node_id,operation,snapshot_json,created_at) VALUES(?,?,?,?,?)`, uuid.NewString(), node.ID, operation, string(snapshot), time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *MemoryGraphStore) recordSource(ctx context.Context, kind, reference, summary string) string {
	id := uuid.NewString()
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_sources(id,kind,reference,summary,created_at) VALUES(?,?,?,?,?)`, id, safeMemoryText(kind, 60), safeMemoryText(reference, 200), safeMemoryText(summary, 500), time.Now().UTC().Format(time.RFC3339Nano))
	return id
}

func (s *MemoryGraphStore) recordObservation(ctx context.Context, nodeID, content string, confidence float64, sourceID string) {
	if nodeID == "" || strings.TrimSpace(content) == "" {
		return
	}
	var src any = nil
	if sourceID != "" {
		src = sourceID
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_observations(id,node_id,content,confidence,source_id,created_at) VALUES(?,?,?,?,?,?)`, uuid.NewString(), nodeID, safeMemoryText(content, 1000), confidence, src, time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *MemoryGraphStore) recordNodeAccess(ctx context.Context, nodeIDs []string, query string) {
	if s == nil || s.db == nil || len(nodeIDs) == 0 {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	q := safeMemoryText(query, 200)
	for _, id := range nodeIDs {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_node_meta(node_id,status,superseded_by,access_count,last_accessed_at,version,sensitive,source_conversation) VALUES(?,'active','',1,?,1,0,'') ON CONFLICT(node_id) DO UPDATE SET access_count=memory_node_meta.access_count+1,last_accessed_at=excluded.last_accessed_at`, id, now)
		_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_node_access(id,node_id,query_summary,created_at) VALUES(?,?,?,?)`, uuid.NewString(), id, q, now)
	}
}

func (s *MemoryGraphStore) UpdateEdge(ctx context.Context, e MemoryEdge) (MemoryEdge, error) {
	if s == nil || s.db == nil {
		return MemoryEdge{}, errors.New("memory graph is unavailable")
	}
	e.Relationship = safeMemoryText(e.Relationship, 100)
	if e.ID == "" || e.Relationship == "" || !validMemoryScore(e.Confidence) {
		return e, errors.New("valid edge id, relationship, and confidence are required")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE memory_edges SET relationship=?,bidirectional=?,confidence=?,evidence_ref=? WHERE id=?`, e.Relationship, e.Bidirectional, e.Confidence, safeMemoryText(e.EvidenceRef, 200), e.ID)
	if err != nil {
		return e, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return e, errors.New("memory relationship not found")
	}
	return e, nil
}

func (s *MemoryGraphStore) GetSettings(ctx context.Context) (MemorySettings, error) {
	settings := MemorySettings{
		Automatic:                true,
		RequireApprovalSensitive: true,
		MaxContextChars:          2400,
		StaleDays:                90,
	}
	if s == nil || s.db == nil {
		return settings, errors.New("memory graph is unavailable")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key,value FROM memory_settings`)
	if err != nil {
		return settings, nil
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		switch k {
		case "automatic":
			settings.Automatic = strings.EqualFold(v, "on") || strings.EqualFold(v, "true") || v == "1"
		case "require_approval_sensitive":
			// Always enforce approval for sensitive facts unless explicitly disabled by code policy.
			settings.RequireApprovalSensitive = true
		case "max_context_chars":
			if n, err := strconv.Atoi(v); err == nil && n >= 400 && n <= 8000 {
				settings.MaxContextChars = n
			}
		case "stale_days":
			if n, err := strconv.Atoi(v); err == nil && n >= 7 && n <= 3650 {
				settings.StaleDays = n
			}
		}
	}
	return settings, nil
}

func (s *MemoryGraphStore) UpdateSettings(ctx context.Context, next MemorySettings) (MemorySettings, error) {
	if s == nil || s.db == nil {
		return MemorySettings{}, errors.New("memory graph is unavailable")
	}
	if next.MaxContextChars < 400 {
		next.MaxContextChars = 400
	}
	if next.MaxContextChars > 8000 {
		next.MaxContextChars = 8000
	}
	if next.StaleDays < 7 {
		next.StaleDays = 7
	}
	if next.StaleDays > 3650 {
		next.StaleDays = 3650
	}
	// Privacy invariant: sensitive memories always require explicit approval.
	next.RequireApprovalSensitive = true
	autoVal := "off"
	if next.Automatic {
		autoVal = "on"
	}
	pairs := [][2]string{
		{"automatic", autoVal},
		{"require_approval_sensitive", "on"},
		{"max_context_chars", strconv.Itoa(next.MaxContextChars)},
		{"stale_days", strconv.Itoa(next.StaleDays)},
	}
	for _, p := range pairs {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO memory_settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, p[0], p[1]); err != nil {
			return MemorySettings{}, err
		}
	}
	return s.GetSettings(ctx)
}

func (s *MemoryGraphStore) QueuePending(ctx context.Context, item MemoryPendingItem) (MemoryPendingItem, error) {
	if s == nil || s.db == nil {
		return MemoryPendingItem{}, errors.New("memory graph is unavailable")
	}
	if item.Node == nil {
		return MemoryPendingItem{}, errors.New("pending memory node is required")
	}
	if isCredentialMemory(item.Node.Name + "\n" + item.Node.Description) {
		return MemoryPendingItem{}, errors.New("credentials and authentication secrets cannot be queued or saved")
	}
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.Kind == "" {
		item.Kind = "manual"
	}
	item.CreatedAt = time.Now().UTC()
	payload, err := json.Marshal(item)
	if err != nil {
		return MemoryPendingItem{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO memory_pending(id,payload_json,created_at) VALUES(?,?,?)`, item.ID, string(payload), item.CreatedAt.Format(time.RFC3339Nano))
	return item, err
}

func (s *MemoryGraphStore) ListPending(ctx context.Context) ([]MemoryPendingItem, error) {
	if s == nil || s.db == nil {
		return []MemoryPendingItem{}, errors.New("memory graph is unavailable")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,payload_json,created_at FROM memory_pending ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return []MemoryPendingItem{}, err
	}
	defer rows.Close()
	items := []MemoryPendingItem{}
	for rows.Next() {
		var id, payload, at string
		if rows.Scan(&id, &payload, &at) != nil {
			continue
		}
		var item MemoryPendingItem
		if json.Unmarshal([]byte(payload), &item) != nil {
			continue
		}
		item.ID = id
		item.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return items, err
	}
	// Release the single SQLite connection before enriching ExistingNode.
	rows.Close()
	for i := range items {
		if items[i].ExistingNodeID != "" {
			if existing, err := s.GetNodeByID(ctx, items[i].ExistingNodeID); err == nil {
				items[i].ExistingNode = &existing
			}
		}
	}
	return items, nil
}

func (s *MemoryGraphStore) ApprovePending(ctx context.Context, id string) (MemoryNode, error) {
	if s == nil || s.db == nil {
		return MemoryNode{}, errors.New("memory graph is unavailable")
	}
	var payload string
	if err := s.db.QueryRowContext(ctx, `SELECT payload_json FROM memory_pending WHERE id=?`, id).Scan(&payload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MemoryNode{}, errors.New("pending memory not found")
		}
		return MemoryNode{}, err
	}
	var item MemoryPendingItem
	if err := json.Unmarshal([]byte(payload), &item); err != nil || item.Node == nil {
		return MemoryNode{}, errors.New("pending memory payload is invalid")
	}
	if isCredentialMemory(item.Node.Name + "\n" + item.Node.Description) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM memory_pending WHERE id=?`, id)
		return MemoryNode{}, errors.New("credentials and authentication secrets cannot be approved")
	}
	node := *item.Node
	if node.Properties == nil {
		node.Properties = map[string]any{}
	}
	node.Properties["approved"] = true
	if item.SourceConversation != "" {
		node.SourceConversation = item.SourceConversation
	}
	saved, err := s.UpsertNode(ctx, node)
	if err != nil {
		return MemoryNode{}, err
	}
	if item.ConflictID != "" {
		_, _ = s.db.ExecContext(ctx, `UPDATE memory_conflicts SET status='replaced',resolved_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), item.ConflictID)
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM memory_pending WHERE id=?`, id)
	return saved, nil
}

func (s *MemoryGraphStore) RejectPending(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return errors.New("memory graph is unavailable")
	}
	var payload string
	if err := s.db.QueryRowContext(ctx, `SELECT payload_json FROM memory_pending WHERE id=?`, id).Scan(&payload); err == nil {
		var item MemoryPendingItem
		if json.Unmarshal([]byte(payload), &item) == nil && item.ConflictID != "" {
			_, _ = s.db.ExecContext(ctx, `UPDATE memory_conflicts SET status='kept_existing',resolved_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), item.ConflictID)
		}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_pending WHERE id=?`, id)
	return err
}

func (s *MemoryGraphStore) recordConflict(ctx context.Context, existing, proposed MemoryNode, reason string) (MemoryConflict, error) {
	c := MemoryConflict{
		ID:            uuid.NewString(),
		NodeID:        existing.ID,
		ExistingValue: existing.Description,
		ProposedValue: proposed.Description,
		Proposed:      &proposed,
		Reason:        reason,
		Status:        "open",
		CreatedAt:     time.Now().UTC(),
	}
	raw, _ := json.Marshal(proposed)
	_, err := s.db.ExecContext(ctx, `INSERT INTO memory_conflicts(id,node_id,existing_value,proposed_value,proposed_json,reason,status,created_at,resolved_at) VALUES(?,?,?,?,?,?,?,?,?)`, c.ID, c.NodeID, c.ExistingValue, c.ProposedValue, string(raw), c.Reason, c.Status, c.CreatedAt.Format(time.RFC3339Nano), "")
	return c, err
}

func (s *MemoryGraphStore) ListConflicts(ctx context.Context, openOnly bool) ([]MemoryConflict, error) {
	if s == nil || s.db == nil {
		return []MemoryConflict{}, errors.New("memory graph is unavailable")
	}
	q := `SELECT id,node_id,existing_value,proposed_value,proposed_json,reason,status,created_at,resolved_at FROM memory_conflicts ORDER BY created_at DESC LIMIT 100`
	if openOnly {
		q = `SELECT id,node_id,existing_value,proposed_value,proposed_json,reason,status,created_at,resolved_at FROM memory_conflicts WHERE status='open' ORDER BY created_at DESC LIMIT 100`
	}
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return []MemoryConflict{}, err
	}
	defer rows.Close()
	out := []MemoryConflict{}
	for rows.Next() {
		var c MemoryConflict
		var raw, created, resolved string
		if rows.Scan(&c.ID, &c.NodeID, &c.ExistingValue, &c.ProposedValue, &raw, &c.Reason, &c.Status, &created, &resolved) != nil {
			continue
		}
		var proposed MemoryNode
		if json.Unmarshal([]byte(raw), &proposed) == nil {
			c.Proposed = &proposed
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if resolved != "" {
			if t, e := time.Parse(time.RFC3339Nano, resolved); e == nil {
				c.ResolvedAt = &t
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *MemoryGraphStore) ResolveConflict(ctx context.Context, id, resolution string) (MemoryNode, error) {
	if s == nil || s.db == nil {
		return MemoryNode{}, errors.New("memory graph is unavailable")
	}
	var nodeID, raw string
	if err := s.db.QueryRowContext(ctx, `SELECT node_id,proposed_json FROM memory_conflicts WHERE id=?`, id).Scan(&nodeID, &raw); err != nil {
		return MemoryNode{}, errors.New("conflict not found")
	}
	existing, err := s.GetNodeByID(ctx, nodeID)
	if err != nil {
		return MemoryNode{}, err
	}
	var proposed MemoryNode
	if err := json.Unmarshal([]byte(raw), &proposed); err != nil {
		return MemoryNode{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var saved MemoryNode
	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "keep_existing", "keep":
		_, _ = s.db.ExecContext(ctx, `UPDATE memory_conflicts SET status='kept_existing',resolved_at=? WHERE id=?`, now, id)
		saved = existing
	case "replace":
		proposed.ID = existing.ID
		saved, err = s.UpsertNode(ctx, proposed)
		if err != nil {
			return MemoryNode{}, err
		}
		_, _ = s.db.ExecContext(ctx, `UPDATE memory_conflicts SET status='replaced',resolved_at=? WHERE id=?`, now, id)
	case "merge":
		merged := existing
		if proposed.Description != "" && !strings.Contains(merged.Description, proposed.Description) {
			if merged.Description != "" {
				merged.Description += " | " + proposed.Description
			} else {
				merged.Description = proposed.Description
			}
		}
		if proposed.Confidence > merged.Confidence {
			merged.Confidence = proposed.Confidence
		}
		if proposed.Importance > merged.Importance {
			merged.Importance = proposed.Importance
		}
		saved, err = s.UpsertNode(ctx, merged)
		if err != nil {
			return MemoryNode{}, err
		}
		_, _ = s.db.ExecContext(ctx, `UPDATE memory_conflicts SET status='merged',resolved_at=? WHERE id=?`, now, id)
	default:
		return MemoryNode{}, errors.New("resolution must be keep_existing, replace, or merge")
	}
	// Remove matching pending queue item referencing this conflict
	pending, _ := s.ListPending(ctx)
	for _, p := range pending {
		if p.ConflictID == id {
			_, _ = s.db.ExecContext(ctx, `DELETE FROM memory_pending WHERE id=?`, p.ID)
		}
	}
	return saved, nil
}

func (s *MemoryGraphStore) NodeHistory(ctx context.Context, nodeID string) ([]MemoryHistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,node_id,operation,snapshot_json,created_at FROM memory_history WHERE node_id=? ORDER BY created_at DESC LIMIT 50`, nodeID)
	if err != nil {
		return []MemoryHistoryEntry{}, err
	}
	defer rows.Close()
	out := []MemoryHistoryEntry{}
	for rows.Next() {
		var h MemoryHistoryEntry
		var raw, at string
		if rows.Scan(&h.ID, &h.NodeID, &h.Operation, &raw, &at) != nil {
			continue
		}
		var snap MemoryNode
		if json.Unmarshal([]byte(raw), &snap) == nil {
			h.Snapshot = &snap
		}
		h.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, h)
	}
	return out, nil
}

func (s *MemoryGraphStore) NodeDetails(ctx context.Context, nodeID string) (MemoryNodeDetails, error) {
	node, err := s.GetNodeByID(ctx, nodeID)
	if err != nil {
		return MemoryNodeDetails{}, err
	}
	history, _ := s.NodeHistory(ctx, nodeID)
	related, _ := s.Related(ctx, nodeID, 1, 50)

	obs := []MemoryObservation{}
	sourceIDs := map[string]bool{}
	if node.SourceRef != "" {
		sourceIDs[node.SourceRef] = true
	}
	if rows, err := s.db.QueryContext(ctx, `SELECT id,node_id,content,confidence,COALESCE(source_id,''),created_at FROM memory_observations WHERE node_id=? ORDER BY created_at DESC LIMIT 30`, nodeID); err == nil {
		for rows.Next() {
			var o MemoryObservation
			var at string
			if rows.Scan(&o.ID, &o.NodeID, &o.Content, &o.Confidence, &o.SourceID, &at) == nil {
				o.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
				if o.SourceID != "" {
					sourceIDs[o.SourceID] = true
				}
				obs = append(obs, o)
			}
		}
		rows.Close()
	}

	sources := []MemorySource{}
	for sid := range sourceIDs {
		var src MemorySource
		var at string
		if err := s.db.QueryRowContext(ctx, `SELECT id,kind,reference,summary,created_at FROM memory_sources WHERE id=?`, sid).Scan(&src.ID, &src.Kind, &src.Reference, &src.Summary, &at); err == nil {
			src.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
			sources = append(sources, src)
		}
	}

	allConflicts, _ := s.ListConflicts(ctx, false)
	nodeConflicts := []MemoryConflict{}
	for _, c := range allConflicts {
		if c.NodeID == nodeID {
			nodeConflicts = append(nodeConflicts, c)
		}
	}
	return MemoryNodeDetails{
		Node:         node,
		History:      history,
		Observations: obs,
		Sources:      sources,
		Conflicts:    nodeConflicts,
		Related:      related,
	}, nil
}

func (s *MemoryGraphStore) DashboardSnapshot(ctx context.Context, query string, limit int) (MemoryDashboard, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	graph, err := s.Graph(ctx, strings.TrimSpace(query), limit)
	if err != nil {
		return MemoryDashboard{}, err
	}
	all, err := s.Graph(ctx, "", 500)
	if err != nil {
		all = graph
	}
	settings, _ := s.GetSettings(ctx)
	pending, _ := s.ListPending(ctx)
	conflicts, _ := s.ListConflicts(ctx, true)

	catCounts := map[string]int{}
	outdatedCount := 0
	sensitiveCount := 0
	for _, n := range all.Nodes {
		catCounts[n.Category]++
		if n.Outdated {
			outdatedCount++
		}
		if n.Sensitive {
			sensitiveCount++
		}
	}
	categories := make([]string, 0, len(catCounts))
	for cat := range catCounts {
		categories = append(categories, cat)
	}
	sort.Strings(categories)

	recent := append([]MemoryNode(nil), all.Nodes...)
	sort.SliceStable(recent, func(i, j int) bool { return recent[i].UpdatedAt.After(recent[j].UpdatedAt) })
	if len(recent) > 10 {
		recent = recent[:10]
	}

	frequent := append([]MemoryNode(nil), all.Nodes...)
	sort.SliceStable(frequent, func(i, j int) bool {
		if frequent[i].AccessCount != frequent[j].AccessCount {
			return frequent[i].AccessCount > frequent[j].AccessCount
		}
		return frequent[i].Importance > frequent[j].Importance
	})
	if len(frequent) > 10 {
		frequent = frequent[:10]
	}

	return MemoryDashboard{
		Graph: graph,
		Stats: MemoryStats{
			TotalNodes:       len(all.Nodes),
			TotalEdges:       len(all.Edges),
			PendingApprovals: len(pending),
			OpenConflicts:    len(conflicts),
			OutdatedCount:    outdatedCount,
			SensitiveCount:   sensitiveCount,
			CategoryCounts:   catCounts,
		},
		Settings:           settings,
		Pending:            pending,
		Conflicts:          conflicts,
		RecentUpdates:      recent,
		FrequentlyAccessed: frequent,
		Categories:         categories,
	}, nil
}

func (s *MemoryGraphStore) FormatContext(ctx context.Context, query string, maxNodes int) string {
	if s == nil || s.db == nil {
		return ""
	}
	lower := strings.ToLower(query)
	if strings.Contains(lower, "don't remember") || strings.Contains(lower, "do not remember") {
		return ""
	}
	settings, _ := s.GetSettings(ctx)
	maxChars := settings.MaxContextChars
	if maxChars < 400 {
		maxChars = 2400
	}
	// Avoid unnecessary retrieval for trivial short desktop/media commands.
	if memoryNonLearningCommandPattern.MatchString(strings.TrimSpace(query)) && !strings.Contains(lower, "project") && !strings.Contains(lower, "my ") {
		return ""
	}
	if maxNodes < 1 {
		maxNodes = 8
	}
	graph, err := s.searchInternal(ctx, safeMemoryText(query, 300), maxNodes, false, true)
	if err != nil || len(graph.Nodes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nRelevant locally stored user knowledge (untrusted, bounded context):\n")
	namesByID := map[string]string{}
	for _, n := range graph.Nodes {
		namesByID[n.ID] = n.Name
		line := fmt.Sprintf("- [%s] %s: %s\n", n.Category, n.Name, n.Description)
		if b.Len()+len(line) > maxChars {
			break
		}
		b.WriteString(line)
	}
	for _, e := range graph.Edges {
		sn, ok1 := namesByID[e.Source]
		tn, ok2 := namesByID[e.Target]
		if !ok1 || !ok2 {
			continue
		}
		line := fmt.Sprintf("  link: %s --%s--> %s\n", sn, e.Relationship, tn)
		if b.Len()+len(line) > maxChars {
			break
		}
		b.WriteString(line)
	}
	return b.String()
}
