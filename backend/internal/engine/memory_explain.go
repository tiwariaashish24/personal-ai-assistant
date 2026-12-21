package engine

import (
	"context"
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"time"
)

type MemoryExplanation struct {
	Node            MemoryNode `json:"node"`
	TotalScore      float64    `json:"totalScore"`
	KeywordScore    float64    `json:"keywordScore"`
	TokenScore      float64    `json:"tokenScore"`
	SemanticScore   float64    `json:"semanticScore"`
	GraphBoost      float64    `json:"graphBoost"`
	RecencyScore    float64    `json:"recencyScore"`
	Confidence      float64    `json:"confidence"`
	Importance      float64    `json:"importance"`
	OutdatedPenalty float64    `json:"outdatedPenalty"`
	SourceRefs      []string   `json:"sourceRefs,omitempty"`
	Reasons         []string   `json:"reasons"`
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// SearchWithExplanation returns ranked memory nodes along with transparent
// retrieval score components. It never exposes private model reasoning or credentials.
func (s *MemoryGraphStore) SearchWithExplanation(ctx context.Context, query string, limit int) ([]MemoryExplanation, error) {
	if s == nil || s.db == nil {
		return []MemoryExplanation{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}
	query = strings.TrimSpace(query)
	all, err := s.Graph(ctx, "", 500)
	if err != nil {
		return nil, err
	}
	keywordGraph, _ := s.Graph(ctx, query, limit*2)
	byID := make(map[string]*MemoryExplanation, len(all.Nodes))
	now := time.Now().UTC()

	for _, n := range all.Nodes {
		if n.Status == "superseded" {
			continue
		}
		ageDays := math.Max(0, now.Sub(n.UpdatedAt).Hours()/24)
		recency := math.Exp(-ageDays / 60.0) * 0.12
		refs := []string{}
		if n.SourceRef != "" {
			refs = append(refs, n.SourceRef)
		}
		if n.SourceConversation != "" && !isCredentialMemory(n.SourceConversation) {
			refs = append(refs, n.SourceConversation)
		}
		byID[n.ID] = &MemoryExplanation{
			Node:         n,
			RecencyScore: round4(recency),
			Confidence:   round4(n.Confidence),
			Importance:   round4(n.Importance),
			SourceRefs:   refs,
			Reasons:      []string{},
		}
	}

	for i, n := range keywordGraph.Nodes {
		exp, ok := byID[n.ID]
		if !ok {
			continue
		}
		kw := 0.55 / (1 + float64(i)*0.08)
		exp.KeywordScore = round4(kw)
		if query != "" {
			exp.Reasons = append(exp.Reasons, "keyword match")
		}
	}

	qTokens := memoryContentTokens(query)
	if len(qTokens) > 0 {
		for _, exp := range byID {
			nTokens := memoryContentTokens(exp.Node.Name + " " + exp.Node.Category + " " + exp.Node.Description)
			overlap := 0
			for tok := range qTokens {
				if nTokens[tok] {
					overlap++
				}
			}
			if overlap > 0 {
				exp.TokenScore = round4(0.48 * (float64(overlap) / float64(len(qTokens))))
				exp.Reasons = append(exp.Reasons, "token overlap")
			}
		}
	}

	if s.embedder != nil && query != "" {
		if vectors, e := s.embedder.Embed(ctx, []string{query}); e == nil && len(vectors) == 1 {
			rows, e := s.db.QueryContext(ctx, `SELECT node_id, vector FROM memory_embeddings WHERE model=?`, s.embedder.Model())
			if e == nil {
				for rows.Next() {
					var id string
					var blob []byte
					if rows.Scan(&id, &blob) != nil || len(blob)%4 != 0 || len(blob) > 16384 {
						continue
					}
					exp, ok := byID[id]
					if !ok {
						continue
					}
					vec := make([]float32, len(blob)/4)
					for i := range vec {
						vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
					}
					cos := cosineSimilarity(vectors[0], vec)
					sem := 0.72 * ((cos + 1) / 2)
					if sem > 0.36 {
						exp.SemanticScore = round4(sem)
						exp.Reasons = append(exp.Reasons, "semantic similarity ("+s.embedder.Model()+")")
					}
				}
				rows.Close()
			}
		}
	}

	baseScore := func(exp *MemoryExplanation) float64 {
		best := math.Max(exp.KeywordScore, math.Max(exp.TokenScore, exp.SemanticScore))
		if best == 0 {
			return 0
		}
		return best + 0.16*exp.Importance + 0.08*exp.Confidence + exp.RecencyScore
	}

	// 1-hop graph relationship boost
	for _, edge := range all.Edges {
		if srcExp, ok := byID[edge.Source]; ok {
			if tgtExp, ok2 := byID[edge.Target]; ok2 {
				if bs := baseScore(srcExp); bs >= 0.35 {
					boost := bs * 0.45 * math.Max(0.4, edge.Confidence)
					if boost > tgtExp.GraphBoost {
						tgtExp.GraphBoost = round4(boost)
						tgtExp.Reasons = append(tgtExp.Reasons, "linked via "+edge.Relationship+" from "+srcExp.Node.Name)
					}
				}
				if edge.Bidirectional {
					if bs := baseScore(tgtExp); bs >= 0.35 {
						boost := bs * 0.45 * math.Max(0.4, edge.Confidence)
						if boost > srcExp.GraphBoost {
							srcExp.GraphBoost = round4(boost)
							srcExp.Reasons = append(srcExp.Reasons, "linked via "+edge.Relationship+" from "+tgtExp.Node.Name)
						}
					}
				}
			}
		}
	}

	out := make([]MemoryExplanation, 0, len(byID))
	for _, exp := range byID {
		total := math.Max(baseScore(exp), exp.GraphBoost)
		if exp.Node.Outdated && total > 0 {
			penalty := total * 0.28
			exp.OutdatedPenalty = round4(penalty)
			total -= penalty
			exp.Reasons = append(exp.Reasons, "outdated penalty applied")
		}
		exp.TotalScore = round4(total)
		if query == "" || exp.TotalScore > 0 {
			out = append(out, *exp)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TotalScore > out[j].TotalScore })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
