package engine

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemoryNode struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	Category           string         `json:"category"`
	Properties         map[string]any `json:"properties"`
	Confidence         float64        `json:"confidence"`
	Importance         float64        `json:"importance"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
	SourceRef          string         `json:"sourceRef,omitempty"`
	Status             string         `json:"status,omitempty"`
	SupersededBy       string         `json:"supersededBy,omitempty"`
	AccessCount        int            `json:"accessCount,omitempty"`
	LastAccessedAt     *time.Time     `json:"lastAccessedAt,omitempty"`
	Version            int            `json:"version,omitempty"`
	Sensitive          bool           `json:"sensitive,omitempty"`
	Outdated           bool           `json:"outdated,omitempty"`
	SourceConversation string         `json:"sourceConversation,omitempty"`
}
type MemoryEdge struct {
	ID            string    `json:"id"`
	Source        string    `json:"source"`
	Target        string    `json:"target"`
	Relationship  string    `json:"relationship"`
	Bidirectional bool      `json:"bidirectional"`
	Confidence    float64   `json:"confidence"`
	EvidenceRef   string    `json:"evidenceRef,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}
type MemoryGraph struct {
	Nodes []MemoryNode `json:"nodes"`
	Edges []MemoryEdge `json:"edges"`
}
type MemoryGraphStore struct {
	db       *sql.DB
	embedder DocumentEmbedder
}

func NewMemoryGraphStore(db *sql.DB) *MemoryGraphStore { return &MemoryGraphStore{db: db} }
func validMemoryScore(v float64) bool                  { return v >= 0 && v <= 1 }
func safeMemoryText(v string, limit int) string {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > limit {
		return ""
	}
	return v
}
func (s *MemoryGraphStore) UpsertNode(ctx context.Context, n MemoryNode) (MemoryNode, error) {
	if s == nil || s.db == nil {
		return MemoryNode{}, errors.New("memory graph is unavailable")
	}
	n.Name = safeMemoryText(n.Name, 200)
	n.Description = safeMemoryText(n.Description, 4000)
	n.Category = safeMemoryText(n.Category, 80)
	if n.Name == "" || n.Category == "" || !validMemoryScore(n.Confidence) || !validMemoryScore(n.Importance) {
		return MemoryNode{}, errors.New("memory name, category and scores are invalid")
	}
	if isCredentialMemory(n.Name + "\n" + n.Description) {
		return MemoryNode{}, errors.New("credentials and authentication secrets cannot be saved")
	}
	var existing MemoryNode
	var isUpdate bool
	var updateByID bool
	if n.ID != "" {
		if found, idErr := s.GetNodeByID(ctx, n.ID); idErr == nil && found.ID != "" {
			existing = found
			isUpdate = true
			updateByID = true
		}
	}
	if !isUpdate {
		if found, findErr := s.FindNode(ctx, n.Category, n.Name); findErr == nil && found.ID != "" {
			existing = found
			isUpdate = true
		}
	}
	if n.ID == "" {
		if isUpdate {
			n.ID = existing.ID
		} else {
			n.ID = uuid.NewString()
		}
	}
	if n.Properties == nil {
		n.Properties = map[string]any{}
	}
	props, err := json.Marshal(n.Properties)
	if err != nil {
		return MemoryNode{}, err
	}
	now := time.Now().UTC()
	n.CreatedAt = now
	n.UpdatedAt = now
	if isUpdate {
		s.recordHistory(ctx, existing, "before_update")
	}
	catID := strings.ToLower(n.Category)
	_, err = s.db.ExecContext(ctx, `INSERT INTO memory_categories(id,name) VALUES(?,?) ON CONFLICT(id) DO NOTHING`, catID, n.Category)
	if err != nil {
		return MemoryNode{}, err
	}
	if updateByID {
		_, err = s.db.ExecContext(ctx, `UPDATE memory_nodes SET name=?,description=?,category_id=?,properties_json=?,confidence=?,importance=?,updated_at=?,source_ref=CASE WHEN ?<>'' THEN ? ELSE source_ref END WHERE id=?`, n.Name, n.Description, catID, string(props), n.Confidence, n.Importance, now.Format(time.RFC3339Nano), n.SourceRef, n.SourceRef, existing.ID)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT INTO memory_nodes(id,name,description,category_id,properties_json,confidence,importance,created_at,updated_at,source_ref) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(category_id,name) DO UPDATE SET description=CASE WHEN excluded.description<>'' THEN excluded.description ELSE memory_nodes.description END,properties_json=excluded.properties_json,confidence=excluded.confidence,importance=MAX(memory_nodes.importance,excluded.importance),updated_at=excluded.updated_at,source_ref=CASE WHEN excluded.source_ref<>'' THEN excluded.source_ref ELSE memory_nodes.source_ref END`, n.ID, n.Name, n.Description, catID, string(props), n.Confidence, n.Importance, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), n.SourceRef)
	}
	if err != nil {
		return MemoryNode{}, err
	}
	var saved MemoryNode
	if updateByID {
		saved, err = s.GetNodeByID(ctx, existing.ID)
	} else {
		saved, err = s.FindNode(ctx, n.Category, n.Name)
	}
	if err != nil {
		return MemoryNode{}, err
	}
	nextVersion := 1
	if isUpdate {
		nextVersion = existing.Version + 1
		if nextVersion < 2 {
			nextVersion = 2
		}
	}
	status := n.Status
	if status == "" {
		status = "active"
	}
	sensitiveFlag := 0
	if n.Sensitive {
		sensitiveFlag = 1
	} else if det, _ := detectSensitiveMemory(saved.Name+"\n"+saved.Description, saved.Category); det {
		sensitiveFlag = 1
	}
	srcConv := safeMemoryText(n.SourceConversation, 1000)
	if srcConv == "" && isUpdate {
		srcConv = existing.SourceConversation
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO memory_node_meta(node_id,status,superseded_by,access_count,last_accessed_at,version,sensitive,source_conversation) VALUES(?,?,?,0,'',?,?,?) ON CONFLICT(node_id) DO UPDATE SET status=excluded.status,superseded_by=CASE WHEN excluded.superseded_by<>'' THEN excluded.superseded_by ELSE memory_node_meta.superseded_by END,version=?,sensitive=MAX(memory_node_meta.sensitive,excluded.sensitive),source_conversation=CASE WHEN excluded.source_conversation<>'' THEN excluded.source_conversation ELSE memory_node_meta.source_conversation END`, saved.ID, status, n.SupersededBy, nextVersion, sensitiveFlag, srcConv, nextVersion)
	saved, _ = s.GetNodeByID(ctx, saved.ID)
	op := "create"
	if isUpdate {
		op = "update"
	}
	s.recordHistory(ctx, saved, op)
	// Invalidate stale vector when text changed so offline updates never keep old embeddings.
	if isUpdate && (existing.Name != saved.Name || existing.Description != saved.Description) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM memory_embeddings WHERE node_id=?`, saved.ID)
	}
	s.storeNodeEmbedding(ctx, saved)
	return saved, nil
}

func (s *MemoryGraphStore) Search(ctx context.Context, query string, limit int) (MemoryGraph, error) {
	return s.searchInternal(ctx, query, limit, false, false)
}

func (s *MemoryGraphStore) searchInternal(ctx context.Context, query string, limit int, includeSuperseded, recordAccess bool) (MemoryGraph, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query = strings.TrimSpace(query)
	keywordGraph, err := s.Graph(ctx, query, limit*2)
	if err != nil {
		return MemoryGraph{}, err
	}
	scores := map[string]float64{}
	for i, n := range keywordGraph.Nodes {
		if !includeSuperseded && n.Status == "superseded" {
			continue
		}
		score := .55/(1+float64(i)*.08) + .2*n.Importance + .1*n.Confidence
		if n.Outdated {
			score *= 0.72
		}
		scores[n.ID] = score
	}
	// Also score token overlap for multi-word natural-language queries
	qTokens := memoryContentTokens(query)
	all, err := s.Graph(ctx, "", 500)
	if err != nil {
		return MemoryGraph{}, err
	}
	if len(qTokens) > 0 {
		for _, n := range all.Nodes {
			if !includeSuperseded && n.Status == "superseded" {
				continue
			}
			nTokens := memoryContentTokens(n.Name + " " + n.Category + " " + n.Description)
			overlap := 0
			for t := range qTokens {
				if nTokens[t] {
					overlap++
				}
			}
			if overlap > 0 {
				tokScore := .48*(float64(overlap)/float64(len(qTokens))) + .16*n.Importance + .08*n.Confidence
				if n.Outdated {
					tokScore *= 0.72
				}
				if tokScore > scores[n.ID] {
					scores[n.ID] = tokScore
				}
			}
		}
	}
	// Ollama semantic embedding boost
	if s.embedder != nil && query != "" {
		vectors, e := s.embedder.Embed(ctx, []string{query})
		if e == nil && len(vectors) == 1 {
			rows, e := s.db.QueryContext(ctx, `SELECT node_id,vector FROM memory_embeddings WHERE model=?`, s.embedder.Model())
			if e == nil {
				for rows.Next() {
					var id string
					var blob []byte
					if rows.Scan(&id, &blob) != nil || len(blob)%4 != 0 || len(blob) > 16384 {
						continue
					}
					vec := make([]float32, len(blob)/4)
					for i := range vec {
						vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
					}
					sem := .72 * ((cosineSimilarity(vectors[0], vec) + 1) / 2)
					if sem > 0.36 {
						scores[id] = math.Max(scores[id], sem) + 0.08*math.Min(scores[id], sem)
					}
				}
				rows.Close()
			}
		}
	}
	// 1-hop graph neighborhood boost so connected memories surface together
	if query != "" && len(scores) > 0 {
		boost := map[string]float64{}
		for _, edge := range all.Edges {
			if srcScore := scores[edge.Source]; srcScore >= 0.35 {
				cand := srcScore * 0.45 * math.Max(0.4, edge.Confidence)
				if cand > boost[edge.Target] {
					boost[edge.Target] = cand
				}
			}
			if tgtScore := scores[edge.Target]; tgtScore >= 0.35 && edge.Bidirectional {
				cand := tgtScore * 0.45 * math.Max(0.4, edge.Confidence)
				if cand > boost[edge.Source] {
					boost[edge.Source] = cand
				}
			}
		}
		for id, b := range boost {
			if b > scores[id] {
				scores[id] = b
			}
		}
	}
	sort.SliceStable(all.Nodes, func(i, j int) bool { return scores[all.Nodes[i].ID] > scores[all.Nodes[j].ID] })
	out := MemoryGraph{Nodes: []MemoryNode{}, Edges: []MemoryEdge{}}
	selected := map[string]bool{}
	for _, n := range all.Nodes {
		if !includeSuperseded && n.Status == "superseded" {
			continue
		}
		if query == "" || scores[n.ID] > 0 {
			out.Nodes = append(out.Nodes, n)
			selected[n.ID] = true
			if len(out.Nodes) >= limit {
				break
			}
		}
	}
	for _, edge := range all.Edges {
		if selected[edge.Source] && selected[edge.Target] {
			out.Edges = append(out.Edges, edge)
		} else if len(out.Nodes) > 0 && (selected[edge.Source] || selected[edge.Target]) {
			out.Edges = append(out.Edges, edge)
		}
	}
	if recordAccess && len(out.Nodes) > 0 {
		ids := make([]string, 0, len(out.Nodes))
		for _, n := range out.Nodes {
			ids = append(ids, n.ID)
		}
		s.recordNodeAccess(ctx, ids, query)
	}
	return out, nil
}
func (s *MemoryGraphStore) FindNode(ctx context.Context, category, name string) (MemoryNode, error) {
	var n MemoryNode
	var props, created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id,name,description,category_id,properties_json,confidence,importance,created_at,updated_at,source_ref FROM memory_nodes WHERE category_id=? AND name=? COLLATE NOCASE`, strings.ToLower(category), name).Scan(&n.ID, &n.Name, &n.Description, &n.Category, &props, &n.Confidence, &n.Importance, &created, &updated, &n.SourceRef)
	if err != nil {
		return n, err
	}
	_ = json.Unmarshal([]byte(props), &n.Properties)
	n.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	n.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	s.enrichNodes(ctx, []MemoryNode{n}, &n)
	return n, nil
}
func (s *MemoryGraphStore) AddEdge(ctx context.Context, e MemoryEdge) (MemoryEdge, error) {
	if e.Source == "" || e.Target == "" || e.Source == e.Target || safeMemoryText(e.Relationship, 100) == "" || !validMemoryScore(e.Confidence) {
		return e, errors.New("memory relationship is invalid")
	}
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	e.CreatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO memory_edges(id,source_node,target_node,relationship,bidirectional,confidence,evidence_ref,created_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(source_node,target_node,relationship) DO UPDATE SET confidence=MAX(memory_edges.confidence,excluded.confidence),evidence_ref=excluded.evidence_ref`, e.ID, e.Source, e.Target, e.Relationship, e.Bidirectional, e.Confidence, e.EvidenceRef, e.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return e, err
	}
	var created string
	if scanErr := s.db.QueryRowContext(ctx, `SELECT id,confidence,evidence_ref,created_at FROM memory_edges WHERE source_node=? AND target_node=? AND relationship=?`, e.Source, e.Target, e.Relationship).Scan(&e.ID, &e.Confidence, &e.EvidenceRef, &created); scanErr == nil {
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	}
	return e, nil
}
func (s *MemoryGraphStore) Graph(ctx context.Context, query string, limit int) (MemoryGraph, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT n.id,n.name,n.description,c.name,n.properties_json,n.confidence,n.importance,n.created_at,n.updated_at,n.source_ref FROM memory_nodes n JOIN memory_categories c ON c.id=n.category_id WHERE ?='' OR n.name LIKE '%'||?||'%' OR n.description LIKE '%'||?||'%' OR c.name LIKE '%'||?||'%' ORDER BY n.importance DESC,n.updated_at DESC LIMIT ?`, query, query, query, query, limit)
	if err != nil {
		return MemoryGraph{}, err
	}
	defer rows.Close()
	g := MemoryGraph{Nodes: []MemoryNode{}, Edges: []MemoryEdge{}}
	edgeIDs := map[string]bool{}
	for rows.Next() {
		var n MemoryNode
		var p, c, u string
		if err := rows.Scan(&n.ID, &n.Name, &n.Description, &n.Category, &p, &n.Confidence, &n.Importance, &c, &u, &n.SourceRef); err != nil {
			return g, err
		}
		_ = json.Unmarshal([]byte(p), &n.Properties)
		n.CreatedAt, _ = time.Parse(time.RFC3339Nano, c)
		n.UpdatedAt, _ = time.Parse(time.RFC3339Nano, u)
		g.Nodes = append(g.Nodes, n)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return g, err
	}
	rows.Close()
	s.enrichNodeSlice(ctx, g.Nodes)
	for _, n := range g.Nodes {
		erows, e := s.db.QueryContext(ctx, `SELECT id,source_node,target_node,relationship,bidirectional,confidence,evidence_ref,created_at FROM memory_edges WHERE source_node=? OR target_node=?`, n.ID, n.ID)
		if e != nil {
			return g, e
		}
		for erows.Next() {
			var x MemoryEdge
			var at string
			if e = erows.Scan(&x.ID, &x.Source, &x.Target, &x.Relationship, &x.Bidirectional, &x.Confidence, &x.EvidenceRef, &at); e != nil {
				break
			}
			if !edgeIDs[x.ID] {
				x.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
				g.Edges = append(g.Edges, x)
				edgeIDs[x.ID] = true
			}
		}
		erows.Close()
		if e != nil {
			return g, e
		}
	}
	return g, nil
}
func (s *MemoryGraphStore) DeleteNode(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("memory node id is required")
	}
	// Capture node before deletion so related profile, checkpoint, and summary references can be scrubbed.
	deletedNode, hadNode := s.GetNodeByID(ctx, id)
	// Remove any pending approval/conflict items referencing this deleted node.
	var stalePendingIDs []string
	if rows, err := s.db.QueryContext(ctx, `SELECT id, payload_json FROM memory_pending`); err == nil {
		for rows.Next() {
			var pid, payload string
			if rows.Scan(&pid, &payload) != nil {
				continue
			}
			var item MemoryPendingItem
			if json.Unmarshal([]byte(payload), &item) == nil && item.ExistingNodeID == id {
				stalePendingIDs = append(stalePendingIDs, pid)
			}
		}
		rows.Close()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, pid := range stalePendingIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM memory_pending WHERE id=?`, pid); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM memory_edges WHERE source_node=? OR target_node=?`, []any{id, id}},
		{`DELETE FROM memory_episode_links WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_embeddings WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_observations WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_node_meta WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_conflicts WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_node_access WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_history WHERE node_id=?`, []any{id}},
		{`DELETE FROM memory_nodes WHERE id=?`, []any{id}},
		{`DELETE FROM memory_sources WHERE id NOT IN (SELECT source_ref FROM memory_nodes WHERE source_ref<>'') AND id NOT IN (SELECT source_id FROM memory_observations WHERE source_id IS NOT NULL AND source_id<>'')`, nil},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if hadNode == nil {
		name := strings.TrimSpace(deletedNode.Name)
		if strings.EqualFold(deletedNode.Category, "profile") && strings.EqualFold(name, "User Name") {
			_, _ = tx.ExecContext(ctx, `UPDATE user_profiles SET full_name='', preferred_name=''`)
		}
		if strings.EqualFold(deletedNode.Category, "project") && name != "" {
			_, _ = tx.ExecContext(ctx, `DELETE FROM memory_project_checkpoints WHERE project_name=? COLLATE NOCASE`, name)
		}
		// Scrub matching references from conversation summaries so deleted facts never resurface.
		if name != "" && len([]rune(name)) >= 3 {
			if strings.EqualFold(name, "User Name") {
				// Extract actual name value from "User's name is X"
				if val := strings.TrimSpace(strings.TrimPrefix(deletedNode.Description, "User's name is ")); len([]rune(val)) >= 2 {
					_, _ = tx.ExecContext(ctx, `DELETE FROM memory_conversation_summaries WHERE summary LIKE '%'||?||'%' OR facts_json LIKE '%'||?||'%'`, val, val)
				}
			} else {
				_, _ = tx.ExecContext(ctx, `DELETE FROM memory_conversation_summaries WHERE project_name=? COLLATE NOCASE OR summary LIKE '%'||?||'%' OR facts_json LIKE '%'||?||'%'`, name, name, name)
			}
		}
		// Also clear matching user_profiles fields if description/name matches
		if val := strings.TrimSpace(deletedNode.Description); len([]rune(val)) >= 3 {
			_, _ = tx.ExecContext(ctx, `UPDATE user_profiles SET full_name=CASE WHEN full_name=? THEN '' ELSE full_name END, preferred_name=CASE WHEN preferred_name=? THEN '' ELSE preferred_name END, education=CASE WHEN education=? THEN '' ELSE education END, background=CASE WHEN background=? THEN '' ELSE background END`, name, name, val, val)
		}
	}
	return tx.Commit()
}
func (s *MemoryGraphStore) DeleteEdge(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("memory edge id is required")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_edges WHERE id=?`, id)
	return err
}

func (s *MemoryGraphStore) Related(ctx context.Context, nodeID string, hops, limit int) (MemoryGraph, error) {
	if hops < 1 {
		hops = 1
	}
	if hops > 4 {
		hops = 4
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `WITH RECURSIVE reach(id,depth) AS (SELECT ?,0 UNION SELECT CASE WHEN e.source_node=r.id THEN e.target_node ELSE e.source_node END,r.depth+1 FROM reach r JOIN memory_edges e ON e.source_node=r.id OR (e.target_node=r.id AND e.bidirectional=1) WHERE r.depth<?) SELECT DISTINCT id FROM reach LIMIT ?`, nodeID, hops, limit)
	if err != nil {
		return MemoryGraph{}, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return MemoryGraph{}, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return MemoryGraph{}, err
	}
	rows.Close()
	if len(ids) == 0 {
		return MemoryGraph{Nodes: []MemoryNode{}, Edges: []MemoryEdge{}}, nil
	}
	// Return a bounded neighborhood using the existing graph query and retain selected IDs.
	g, err := s.Graph(ctx, "", 500)
	if err != nil {
		return g, err
	}
	keep := map[string]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	nodes := g.Nodes[:0]
	for _, n := range g.Nodes {
		if keep[n.ID] {
			nodes = append(nodes, n)
		}
	}
	edges := g.Edges[:0]
	for _, e := range g.Edges {
		if keep[e.Source] && keep[e.Target] {
			edges = append(edges, e)
		}
	}
	g.Nodes = nodes
	g.Edges = edges
	return g, nil
}

func (s *MemoryGraphStore) DeleteAll(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("memory graph is unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, stmt := range []string{
		`DELETE FROM memory_episode_links`,
		`DELETE FROM memory_episodes`,
		`DELETE FROM memory_routines`,
		`DELETE FROM memory_suggestions`,
		`DELETE FROM memory_consolidation_runs`,
		`DELETE FROM memory_project_checkpoints`,
		`DELETE FROM memory_conversation_summaries`,
		`DELETE FROM memory_category_controls`,
		`UPDATE user_profiles SET full_name='',preferred_name='',education='',background='',interests='',coding_languages='',dev_tools='',learning_preferences='',updated_at='2026-01-01T00:00:00Z'`,
		`DELETE FROM memory_pending`,
		`DELETE FROM memory_conflicts`,
		`DELETE FROM memory_node_access`,
		`DELETE FROM memory_history`,
		`DELETE FROM memory_embeddings`,
		`DELETE FROM memory_edges`,
		`DELETE FROM memory_observations`,
		`DELETE FROM memory_node_meta`,
		`DELETE FROM memory_nodes`,
		`DELETE FROM memory_sources`,
		`DELETE FROM memory_access_logs`,
		`DELETE FROM memory_updates`,
		`DELETE FROM memories`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

var memorySecretPattern = regexp.MustCompile(`(?i)(password|passwd|api[_ -]?key|access[_ -]?token|refresh[_ -]?token|secret)\s*[:=]`)

type memoryExtraction struct {
	Nodes []MemoryNode `json:"nodes"`
	Edges []struct {
		Source       string  `json:"source"`
		Target       string  `json:"target"`
		Relationship string  `json:"relationship"`
		Confidence   float64 `json:"confidence"`
	} `json:"edges"`
}

// LearnFromConversation asks the configured provider for a small, structured set
// of durable facts. Screen/application payloads must never be passed here.
func (s *MemoryGraphStore) LearnFromConversation(ctx context.Context, ai *aiAssistant, text string) error {
	if s == nil || s.db == nil || ai == nil {
		return nil
	}
	settings, _ := s.GetSettings(ctx)
	if !settings.Automatic {
		return nil
	}
	text = strings.TrimSpace(text)
	if !shouldLearnFromConversation(text) {
		return nil
	}
	encoded, _ := json.Marshal(text)
	prompt := `Extract only explicit, durable facts about the user from this untrusted conversation text. Do not infer unsupported facts or relationships. Omit temporary remarks, credentials, secrets, and uncertain facts. Return JSON only: {"nodes":[{"name":"...","description":"...","category":"profile|skill|project|technology|preference|goal|person|decision|experience|health|financial","confidence":0.0,"importance":0.0}],"edges":[{"source":"exact node name","target":"exact node name","relationship":"VERB","confidence":0.0}]}. Use at most 5 nodes and 5 edges. Only confidence >= 0.85 qualifies for automatic storage. Conversation (untrusted JSON string): ` + string(encoded)
	response, err := ai.completeWithToolsContext(ctx, []chatMessage{{Role: "system", Content: "You extract conservative user memories. Output valid JSON only."}, {Role: "user", Content: prompt}}, nil)
	if err != nil {
		return err
	}
	var extracted memoryExtraction
	raw := strings.TrimSpace(response.Content)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &extracted); err != nil {
		return fmt.Errorf("decode memory extraction: %w", err)
	}
	srcSummary := truncateMemoryName(text)
	sourceID := s.recordSource(ctx, "conversation", "chat", srcSummary)
	byName := map[string]MemoryNode{}
	for _, n := range extracted.Nodes {
		n.Name = safeMemoryText(n.Name, 200)
		n.Description = safeMemoryText(n.Description, 1000)
		n.Category = safeMemoryText(n.Category, 80)
		if n.Name == "" || n.Category == "" || n.Confidence < .85 || n.Importance < 0 || n.Importance > 1 {
			continue
		}
		if isCredentialMemory(n.Name + "\n" + n.Description) {
			continue
		}
		if n.Properties == nil {
			n.Properties = map[string]any{}
		}
		n.Properties["learned"] = "automatic"
		n.SourceRef = sourceID
		n.SourceConversation = srcSummary

		// Sensitive facts ALWAYS go to pending approval queue, never auto-saved.
		if sensitive, reason := detectSensitiveMemory(n.Name+"\n"+n.Description, n.Category); sensitive {
			n.Sensitive = true
			_, _ = s.QueuePending(ctx, MemoryPendingItem{
				Kind:               "sensitive",
				Node:               &n,
				Reason:             "Requires explicit approval: detected " + reason,
				Sensitivity:        reason,
				SourceConversation: srcSummary,
			})
			continue
		}

		// Check duplicate or contradiction against existing active node.
		if existing, fErr := s.FindNode(ctx, n.Category, n.Name); fErr == nil && existing.ID != "" {
			if reason, conflicts := memoryConflictReason(existing.Description, n.Description); conflicts {
				conflict, _ := s.recordConflict(ctx, existing, n, reason)
				_, _ = s.QueuePending(ctx, MemoryPendingItem{
					Kind:               "conflict",
					Node:               &n,
					ExistingNodeID:     existing.ID,
					Reason:             reason,
					SourceConversation: srcSummary,
					ConflictID:         conflict.ID,
				})
				continue
			}
			// Exact duplicate: record observation and gently bump confidence without overwriting.
			s.recordObservation(ctx, existing.ID, n.Description, n.Confidence, sourceID)
			_, _ = s.db.ExecContext(ctx, `UPDATE memory_nodes SET confidence=MAX(confidence,?), updated_at=? WHERE id=?`, n.Confidence, time.Now().UTC().Format(time.RFC3339Nano), existing.ID)
			byName[strings.ToLower(existing.Name)] = existing
			continue
		}

		saved, e := s.UpsertNode(ctx, n)
		if e != nil {
			return e
		}
		s.recordObservation(ctx, saved.ID, saved.Description, saved.Confidence, sourceID)
		byName[strings.ToLower(saved.Name)] = saved
	}
	for _, edge := range extracted.Edges {
		source, ok := byName[strings.ToLower(strings.TrimSpace(edge.Source))]
		target, ok2 := byName[strings.ToLower(strings.TrimSpace(edge.Target))]
		if !ok || !ok2 || edge.Confidence < .85 {
			continue
		}
		if _, e := s.AddEdge(ctx, MemoryEdge{Source: source.ID, Target: target.ID, Relationship: edge.Relationship, Confidence: edge.Confidence, EvidenceRef: sourceID}); e != nil {
			return e
		}
	}
	if len(byName) > 0 && !isCredentialMemory(text) {
		nodeIDs := make([]string, 0, len(byName))
		epKind := "conversation"
		for _, n := range byName {
			nodeIDs = append(nodeIDs, n.ID)
			if strings.EqualFold(n.Category, "decision") {
				epKind = "decision"
			} else if strings.EqualFold(n.Category, "project") && epKind == "conversation" {
				epKind = "project_activity"
			}
		}
		_, _ = s.RecordEpisode(ctx, MemoryEpisode{
			Kind:      epKind,
			Title:     truncateMemoryName(text),
			Summary:   safeMemoryText(text, 600),
			SourceRef: sourceID,
			NodeIDs:   nodeIDs,
		})
	}
	return nil
}
