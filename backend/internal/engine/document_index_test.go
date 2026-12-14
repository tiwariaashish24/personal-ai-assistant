package engine

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"lisa/internal/documents"
)

type testDocumentEmbedder struct {
	model string
	fail  bool
}

func (embedder *testDocumentEmbedder) Model() string { return embedder.model }

func (embedder *testDocumentEmbedder) Embed(ctx context.Context, input []string) ([][]float32, error) {
	if embedder.fail {
		return nil, errors.New("test embedding failure")
	}
	result := make([][]float32, len(input))
	for index, text := range input {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		lower := strings.ToLower(text)
		vector := make([]float32, 3)
		if strings.Contains(lower, "nebula") {
			vector[0] = 1
		} else if strings.Contains(lower, "orchid") {
			vector[1] = 1
		} else {
			vector[2] = 1
		}
		result[index] = vector
	}
	return result, nil
}

func openTestDocumentIndex(t *testing.T, embedder DocumentEmbedder) *DocumentIndexStore {
	t.Helper()
	store, err := OpenAgentTaskStore(filepath.Join(t.TempDir(), "lisa-documents.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	index, err := NewDocumentIndexStore(store.db, embedder)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func sampleIndexedDocument(id, name string) *documents.Document {
	return &documents.Document{
		ID: id, Name: name, Format: "pdf", Untrusted: true,
		Sections: []documents.Section{
			{Index: 1, Kind: "paragraph", Heading: "Astronomy", Text: "A nebula is an interstellar cloud of gas and dust.", Page: 2},
			{Index: 2, Kind: "paragraph", Heading: "Botany", Text: "An orchid is a flowering plant with many varieties.", Page: 5},
		},
		Tables: []documents.Table{{Index: 1, Name: "Readings", Page: 6, Rows: [][]documents.Cell{{{Reference: "A1", Value: "Orchid", Formula: "=A1"}, {Reference: "B1", Value: "12"}}}}},
	}
}

func TestDocumentIndexIsIdempotentAndKeepsPageProvenance(t *testing.T) {
	embedder := &testDocumentEmbedder{model: "local-test"}
	index := openTestDocumentIndex(t, embedder)
	document := sampleIndexedDocument(strings.Repeat("a", 64), "research.pdf")
	first, err := index.Index(context.Background(), document)
	if err != nil {
		t.Fatal(err)
	}
	if first.Reused || !first.SemanticReady || first.ChunkCount != 3 {
		t.Fatalf("unexpected first index: %+v", first)
	}
	second, err := index.Index(context.Background(), document)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Reused {
		t.Fatalf("second index should reuse content and vectors: %+v", second)
	}
	hits, semantic, err := index.Search(context.Background(), []string{document.ID}, "nebula", 5)
	if err != nil {
		t.Fatal(err)
	}
	if !semantic || len(hits) == 0 || hits[0].Page != 2 || hits[0].Heading != "Astronomy" {
		t.Fatalf("search lost semantic relevance or page provenance: semantic=%v hits=%+v", semantic, hits)
	}
}

func TestDocumentIndexFallsBackToKeywordSearchWhenEmbeddingUnavailable(t *testing.T) {
	index := openTestDocumentIndex(t, &testDocumentEmbedder{model: "local-test", fail: true})
	document := sampleIndexedDocument(strings.Repeat("b", 64), "fallback.pdf")
	result, err := index.Index(context.Background(), document)
	if err != nil {
		t.Fatal(err)
	}
	if result.SemanticReady || result.EmbeddedChunks != 0 || result.Warning == "" {
		t.Fatalf("embedding failure did not produce honest keyword fallback: %+v", result)
	}
	hits, semantic, err := index.Search(context.Background(), []string{document.ID}, "orchid", 5)
	if err != nil {
		t.Fatal(err)
	}
	if semantic || len(hits) == 0 || hits[0].Page != 5 {
		t.Fatalf("keyword fallback failed or claimed semantic mode: semantic=%v hits=%+v", semantic, hits)
	}
}

func TestDocumentIndexReembedsWhenConfiguredModelChanges(t *testing.T) {
	firstEmbedder := &testDocumentEmbedder{model: "model-a"}
	index := openTestDocumentIndex(t, firstEmbedder)
	document := sampleIndexedDocument(strings.Repeat("c", 64), "models.pdf")
	if _, err := index.Index(context.Background(), document); err != nil {
		t.Fatal(err)
	}
	secondEmbedder := &testDocumentEmbedder{model: "model-b"}
	index.embedder = secondEmbedder
	result, err := index.Index(context.Background(), document)
	if err != nil {
		t.Fatal(err)
	}
	if result.Reused || result.EmbeddingModel != "model-b" {
		t.Fatalf("index did not refresh vectors for the new model: %+v", result)
	}
}

func TestDocumentIndexReplacementAndRemovalClearChunks(t *testing.T) {
	index := openTestDocumentIndex(t, nil)
	first := sampleIndexedDocument(strings.Repeat("d", 64), "same-name.txt")
	if _, err := index.Index(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	second := sampleIndexedDocument(strings.Repeat("e", 64), "same-name.txt")
	if _, err := index.Index(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	list, err := index.List(context.Background())
	if err != nil || len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("same-name replacement left stale index metadata: list=%+v err=%v", list, err)
	}
	if err := index.Remove(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	list, err = index.List(context.Background())
	if err != nil || len(list) != 0 {
		t.Fatalf("remove left document index metadata: list=%+v err=%v", list, err)
	}
}

func TestDocumentIndexRejectsMalformedIdentifiersAndOversizedQueries(t *testing.T) {
	index := openTestDocumentIndex(t, nil)
	if _, err := index.Index(context.Background(), &documents.Document{ID: "invalid", Name: "bad.txt"}); err == nil {
		t.Fatal("invalid content identifier accepted")
	}
	if _, _, err := index.Search(context.Background(), nil, strings.Repeat("x", 4097), 3); err == nil {
		t.Fatal("oversized search query accepted")
	}
}

func TestDocumentIndexPersistsAcrossRestartAndCanBeCleared(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "persistent-documents.db")
	database, err := OpenAgentTaskStore(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	document := sampleIndexedDocument(strings.Repeat("f", 64), "persistent.md")
	index, err := NewDocumentIndexStore(database.db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := index.Index(context.Background(), document); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenAgentTaskStore(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	index, err = NewDocumentIndexStore(reopened.db, nil)
	if err != nil {
		t.Fatal(err)
	}
	hits, semantic, err := index.Search(context.Background(), []string{document.ID}, "nebula", 3)
	if err != nil {
		t.Fatal(err)
	}
	if semantic || len(hits) == 0 || hits[0].Page != 2 {
		t.Fatalf("persisted keyword index did not retain page evidence: semantic=%v hits=%+v", semantic, hits)
	}
	if err := index.RemoveAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	indexes, err := index.List(context.Background())
	if err != nil || len(indexes) != 0 {
		t.Fatalf("clear did not remove persisted indexes: indexes=%+v err=%v", indexes, err)
	}
}

func TestDocumentIndexHonorsCancelledContextAndReturnsNoUnmatchedEvidence(t *testing.T) {
	index := openTestDocumentIndex(t, nil)
	document := sampleIndexedDocument(strings.Repeat("1", 64), "cancelled.txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := index.Index(ctx, document); !errors.Is(err, context.Canceled) {
		t.Fatalf("index ignored cancellation: %v", err)
	}
	if _, err := index.Index(context.Background(), document); err != nil {
		t.Fatal(err)
	}
	hits, semantic, err := index.Search(context.Background(), []string{document.ID}, "quantumxyz", 3)
	if err != nil || semantic || len(hits) != 0 {
		t.Fatalf("unmatched query returned ungrounded evidence: semantic=%v hits=%+v err=%v", semantic, hits, err)
	}
}
