package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"lisa/internal/config"
)

func TestOllamaDocumentEmbedderUsesLocalEmbedAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/embed" {
			t.Errorf("embedding endpoint path = %q", request.URL.Path)
		}
		var body struct {
			Model    string   `json:"model"`
			Input    []string `json:"input"`
			Truncate bool     `json:"truncate"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if body.Model != "nomic-embed-text" || len(body.Input) != 2 || body.Truncate {
			t.Errorf("unexpected embedding request: %+v", body)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"embeddings":[[1,0],[0,1]]}`))
	}))
	defer server.Close()

	embedder := newOllamaDocumentEmbedder(&config.Config{
		AIProvider: "ollama", AIBaseURL: server.URL + "/v1", OllamaEmbeddingModel: "nomic-embed-text",
	})
	if embedder == nil {
		t.Fatal("expected local Ollama embedder")
	}
	vectors, err := embedder.Embed(context.Background(), []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || vectors[0][0] != 1 || vectors[1][1] != 1 {
		t.Fatalf("unexpected local vectors: %#v", vectors)
	}
}

func TestOllamaDocumentEmbedderRequiresLocalConfiguredOllama(t *testing.T) {
	for _, cfg := range []*config.Config{
		{AIProvider: "openai", AIBaseURL: "http://127.0.0.1:11434/v1", OllamaEmbeddingModel: "nomic-embed-text"},
		{AIProvider: "ollama", AIBaseURL: "https://example.com/v1", OllamaEmbeddingModel: "nomic-embed-text"},
		{AIProvider: "ollama", AIBaseURL: "http://127.0.0.1:11434/v1"},
	} {
		if embedder := newOllamaDocumentEmbedder(cfg); embedder != nil {
			t.Fatalf("unsafe or incomplete embedding configuration accepted: %+v", cfg)
		}
	}
}

func TestOllamaDocumentEmbedderRejectsInconsistentVectors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"embeddings":[[1,0],[0]]}`))
	}))
	defer server.Close()
	embedder := newOllamaDocumentEmbedder(&config.Config{AIProvider: "ollama", AIBaseURL: server.URL, OllamaEmbeddingModel: "local"})
	if _, err := embedder.Embed(context.Background(), []string{"one", "two"}); err == nil {
		t.Fatal("inconsistent vectors accepted")
	}
}
