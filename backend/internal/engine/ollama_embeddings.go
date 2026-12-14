package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"lisa/internal/config"
)

const maxOllamaEmbeddingResponse = 8 << 20

type ollamaDocumentEmbedder struct {
	client   *http.Client
	endpoint string
	model    string
}

func newOllamaDocumentEmbedder(cfg *config.Config) DocumentEmbedder {
	if cfg == nil || strings.ToLower(strings.TrimSpace(cfg.AIProvider)) != "ollama" || strings.TrimSpace(cfg.OllamaEmbeddingModel) == "" {
		return nil
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.AIBaseURL), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:11434/v1"
	}
	if !isLocalOllamaURL(baseURL) {
		return nil
	}
	baseURL = strings.TrimSuffix(baseURL, "/v1")
	return &ollamaDocumentEmbedder{
		client:   &http.Client{Timeout: 75 * time.Second},
		endpoint: baseURL + "/api/embed",
		model:    strings.TrimSpace(cfg.OllamaEmbeddingModel),
	}
}

func (embedder *ollamaDocumentEmbedder) Model() string {
	if embedder == nil {
		return ""
	}
	return embedder.model
}

func (embedder *ollamaDocumentEmbedder) Embed(ctx context.Context, input []string) ([][]float32, error) {
	if embedder == nil || embedder.client == nil || embedder.model == "" || len(input) == 0 || len(input) > 8 {
		return nil, errors.New("local embedding request is invalid")
	}
	for _, text := range input {
		if len(text) == 0 || len(text) > maxIndexedChunkBytes+256 {
			return nil, errors.New("local embedding input exceeds its size limit")
		}
	}
	requestBody, err := json.Marshal(struct {
		Model     string   `json:"model"`
		Input     []string `json:"input"`
		Truncate  bool     `json:"truncate"`
		KeepAlive string   `json:"keep_alive"`
	}{Model: embedder.model, Input: input, Truncate: false, KeepAlive: "5m"})
	if err != nil {
		return nil, fmt.Errorf("encode local embedding request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, embedder.endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return nil, fmt.Errorf("create local embedding request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := embedder.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call local Ollama embedding endpoint: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxOllamaEmbeddingResponse+1))
	if err != nil {
		return nil, fmt.Errorf("read local embedding response: %w", err)
	}
	if len(body) > maxOllamaEmbeddingResponse {
		return nil, errors.New("local embedding response exceeded 8 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("local Ollama embedding endpoint returned HTTP %d", response.StatusCode)
	}
	var decoded struct {
		Embeddings [][]float32 `json:"embeddings"`
		Error      string      `json:"error"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("decode local embedding response: %w", err)
	}
	if decoded.Error != "" {
		return nil, errors.New("local Ollama embedding model returned an error")
	}
	if len(decoded.Embeddings) != len(input) {
		return nil, errors.New("local embedding response count did not match request")
	}
	dimension := len(decoded.Embeddings[0])
	if dimension == 0 || dimension > 4096 {
		return nil, errors.New("local embedding dimensions are outside the supported range")
	}
	for _, vector := range decoded.Embeddings {
		if len(vector) != dimension {
			return nil, errors.New("local embedding vectors have inconsistent dimensions")
		}
		for _, value := range vector {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return nil, errors.New("local embedding response contains non-finite values")
			}
		}
	}
	return decoded.Embeddings, nil
}
