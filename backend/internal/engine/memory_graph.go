package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemoryNode struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Category    string         `json:"category"`
	Properties  map[string]any `json:"properties"`
	Confidence  float64        `json:"confidence"`
	Importance  float64        `json:"importance"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	SourceRef   string         `json:"sourceRef,omitempty"`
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
type MemoryGraphStore struct{ db *sql.DB }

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
	if n.ID == "" {
		n.ID = uuid.NewString()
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
	_, err = s.db.ExecContext(ctx, `INSERT INTO memory_categories(id,name) VALUES(?,?) ON CONFLICT(id) DO NOTHING`, strings.ToLower(n.Category), n.Category)
	if err != nil {
		return MemoryNode{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO memory_nodes(id,name,description,category_id,properties_json,confidence,importance,created_at,updated_at,source_ref) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(category_id,name) DO UPDATE SET description=CASE WHEN excluded.description<>'' THEN excluded.description ELSE memory_nodes.description END,properties_json=excluded.properties_json,confidence=excluded.confidence,importance=MAX(memory_nodes.importance,excluded.importance),updated_at=excluded.updated_at,source_ref=excluded.source_ref`, n.ID, n.Name, n.Description, strings.ToLower(n.Category), string(props), n.Confidence, n.Importance, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), n.SourceRef)
	if err != nil {
		return MemoryNode{}, err
	}
	return s.FindNode(ctx, n.Category, n.Name)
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
	return e, err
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
	ids := map[string]bool{}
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
		ids[n.ID] = true
	}
	if err := rows.Err(); err != nil {
		return g, err
	}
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
			if !ids[x.ID] {
				x.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
				g.Edges = append(g.Edges, x)
				ids[x.ID] = true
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
	if strings.TrimSpace(id) == "" {
		return errors.New("memory node id is required")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_nodes WHERE id=?`, id)
	return err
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
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_nodes`)
	return err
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
	text = strings.TrimSpace(text)
	if len(text) < 12 || len(text) > 6000 || memorySecretPattern.MatchString(text) {
		return nil
	}
	encoded, _ := json.Marshal(text)
	prompt := `Extract only explicit, durable, non-sensitive facts about the user from this untrusted conversation text. Do not infer unsupported facts or relationships. Omit temporary remarks, credentials, secrets, and uncertain facts. Return JSON only: {"nodes":[{"name":"...","description":"...","category":"profile|skill|project|technology|preference|goal|person|decision|experience","confidence":0.0,"importance":0.0}],"edges":[{"source":"exact node name","target":"exact node name","relationship":"VERB","confidence":0.0}]}. Use at most 5 nodes and 5 edges. Only confidence >= 0.85 qualifies for automatic storage. Conversation (untrusted JSON string): ` + string(encoded)
	response, err := ai.completeWithToolsContext(ctx, []chatMessage{{Role: "system", Content: "You extract conservative user memories. Output valid JSON only."}, {Role: "user", Content: prompt}}, nil)
	if err != nil {
		return err
	}
	var extracted memoryExtraction
	raw := strings.TrimSpace(response.Content)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimSuffix(raw, "```")
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &extracted); err != nil {
		return fmt.Errorf("decode memory extraction: %w", err)
	}
	byName := map[string]MemoryNode{}
	for _, n := range extracted.Nodes {
		n.Name = safeMemoryText(n.Name, 200)
		n.Description = safeMemoryText(n.Description, 1000)
		n.Category = safeMemoryText(n.Category, 80)
		if n.Name == "" || n.Category == "" || n.Confidence < .85 || n.Importance < 0 || n.Importance > 1 || memorySecretPattern.MatchString(n.Description) {
			continue
		}
		n.Properties = map[string]any{"learned": "automatic"}
		saved, e := s.UpsertNode(ctx, n)
		if e != nil {
			return e
		}
		byName[strings.ToLower(saved.Name)] = saved
	}
	for _, edge := range extracted.Edges {
		source, ok := byName[strings.ToLower(strings.TrimSpace(edge.Source))]
		target, ok2 := byName[strings.ToLower(strings.TrimSpace(edge.Target))]
		if !ok || !ok2 || edge.Confidence < .85 {
			continue
		}
		if _, e := s.AddEdge(ctx, MemoryEdge{Source: source.ID, Target: target.ID, Relationship: edge.Relationship, Confidence: edge.Confidence}); e != nil {
			return e
		}
	}
	return nil
}
