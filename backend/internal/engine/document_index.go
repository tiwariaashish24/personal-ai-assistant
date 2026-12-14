package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"lisa/internal/documents"
)

const (
	maxIndexedChunksPerDocument = 12_000
	maxTotalIndexedChunks       = 10_000
	maxIndexedChunkBytes        = 1800
	maxDocumentSearchRows       = 5000
)

var documentIndexTerms = regexp.MustCompile(`[\p{L}\p{N}]{2,}`)

type DocumentEmbedder interface {
	Model() string
	Embed(context.Context, []string) ([][]float32, error)
}

type DocumentIndexStore struct {
	db       *sql.DB
	embedder DocumentEmbedder
}

type IndexedDocumentStatus struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Digest         string    `json:"digest"`
	ChunkCount     int       `json:"chunkCount"`
	EmbeddedChunks int       `json:"embeddedChunks"`
	EmbeddingModel string    `json:"embeddingModel,omitempty"`
	IndexedAt      time.Time `json:"indexedAt"`
}

type DocumentIndexResult struct {
	IndexedDocumentStatus
	Reused        bool   `json:"reused"`
	SemanticReady bool   `json:"semanticReady"`
	Warning       string `json:"warning,omitempty"`
}

type DocumentSearchHit struct {
	DocumentID   string  `json:"documentId"`
	DocumentName string  `json:"documentName"`
	Page         int     `json:"page,omitempty"`
	Heading      string  `json:"heading,omitempty"`
	Content      string  `json:"content"`
	Score        float64 `json:"score"`
}

type indexedDocumentChunk struct {
	page    int
	heading string
	content string
	digest  string
	vector  []float32
}

func NewDocumentIndexStore(db *sql.DB, embedder DocumentEmbedder) (*DocumentIndexStore, error) {
	if db == nil {
		return nil, errors.New("document index database is required")
	}
	return &DocumentIndexStore{db: db, embedder: embedder}, nil
}

func (store *DocumentIndexStore) Index(ctx context.Context, document *documents.Document) (DocumentIndexResult, error) {
	if store == nil || store.db == nil || document == nil {
		return DocumentIndexResult{}, errors.New("local document index is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return DocumentIndexResult{}, err
	}
	if !validDocumentIndexID(document.ID) {
		return DocumentIndexResult{}, errors.New("document has an invalid content identifier")
	}
	chunks := buildDocumentChunks(document)
	if len(chunks) == 0 {
		return DocumentIndexResult{}, errors.New("document has no extractable text or table content to index")
	}
	if len(chunks) > maxIndexedChunksPerDocument {
		return DocumentIndexResult{}, errors.New("document exceeds the local index chunk limit")
	}
	var existingDigest string
	var existingCount int
	var existingIndexedAt string
	err := store.db.QueryRowContext(ctx, `SELECT digest, chunk_count, indexed_at FROM shared_document_index WHERE id = ?`, document.ID).Scan(&existingDigest, &existingCount, &existingIndexedAt)
	if err == nil && existingDigest == document.ID && existingCount == len(chunks) {
		var actual int
		if countErr := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shared_document_chunks WHERE document_id = ?`, document.ID).Scan(&actual); countErr == nil && actual == existingCount {
			status, statusErr := store.Get(ctx, document.ID)
			if statusErr == nil {
				canReuse := store.embedder == nil || (status.EmbeddingModel == store.embedder.Model() && status.EmbeddedChunks == status.ChunkCount)
				if canReuse {
					semanticReady := store.embedder != nil && status.EmbeddingModel == store.embedder.Model() && status.EmbeddedChunks == status.ChunkCount && status.ChunkCount > 0
					return DocumentIndexResult{IndexedDocumentStatus: status, Reused: true, SemanticReady: semanticReady}, nil
				}
			}
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return DocumentIndexResult{}, fmt.Errorf("check existing local document index: %w", err)
	}
	var currentChunkCount int
	if err := store.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(chunk_count), 0) FROM shared_document_index WHERE id <> ? AND name <> ?`, document.ID, document.Name).Scan(&currentChunkCount); err != nil {
		return DocumentIndexResult{}, fmt.Errorf("check local document index capacity: %w", err)
	}
	if currentChunkCount+len(chunks) > maxTotalIndexedChunks {
		return DocumentIndexResult{}, errors.New("local document index is full; remove older indexed documents before adding this one")
	}

	warning := ""
	embedder := store.embedder
	if embedder != nil {
		for start := 0; start < len(chunks); start += 8 {
			if err := ctx.Err(); err != nil {
				return DocumentIndexResult{}, err
			}
			end := min(start+8, len(chunks))
			inputs := make([]string, end-start)
			for index := start; index < end; index++ {
				inputs[index-start] = chunks[index].content
			}
			vectors, embedErr := embedder.Embed(ctx, inputs)
			if embedErr != nil || len(vectors) != len(inputs) {
				warning = "Local embedding model was unavailable; keyword search was indexed instead."
				for index := range chunks {
					chunks[index].vector = nil
				}
				embedder = nil
				break
			}
			for index, vector := range vectors {
				if !validVector(vector) {
					warning = "Local embedding output was invalid; keyword search was indexed instead."
					for chunkIndex := range chunks {
						chunks[chunkIndex].vector = nil
					}
					embedder = nil
					break
				}
				chunks[start+index].vector = vector
			}
			if embedder == nil {
				break
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return DocumentIndexResult{}, err
	}
	indexedAt := time.Now().UTC()
	model := ""
	embeddedCount := 0
	if embedder != nil {
		model = embedder.Model()
		for _, chunk := range chunks {
			if len(chunk.vector) > 0 {
				embeddedCount++
			}
		}
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return DocumentIndexResult{}, fmt.Errorf("begin document index update: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_chunks WHERE document_id IN (SELECT id FROM shared_document_index WHERE name = ? AND id <> ?)`, document.Name, document.ID); err != nil {
		return DocumentIndexResult{}, fmt.Errorf("remove replaced document chunks: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_index WHERE name = ? AND id <> ?`, document.Name, document.ID); err != nil {
		return DocumentIndexResult{}, fmt.Errorf("remove replaced document index: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO shared_document_index (id, name, digest, chunk_count, embedded_chunks, embedding_model, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, digest=excluded.digest,
		chunk_count=excluded.chunk_count, embedded_chunks=excluded.embedded_chunks,
		embedding_model=excluded.embedding_model, indexed_at=excluded.indexed_at
	`, document.ID, document.Name, document.ID, len(chunks), embeddedCount, model, indexedAt.Format(time.RFC3339Nano))
	if err != nil {
		return DocumentIndexResult{}, fmt.Errorf("save local document index metadata: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_chunks WHERE document_id = ?`, document.ID); err != nil {
		return DocumentIndexResult{}, fmt.Errorf("replace local document chunks: %w", err)
	}
	for ordinal, chunk := range chunks {
		if err := ctx.Err(); err != nil {
			return DocumentIndexResult{}, err
		}
		var vector any
		dimensions := 0
		if len(chunk.vector) > 0 {
			vector = encodeVector(chunk.vector)
			dimensions = len(chunk.vector)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shared_document_chunks (document_id, ordinal, page, heading, content, content_hash, vector, dimensions)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, document.ID, ordinal, chunk.page, chunk.heading, chunk.content, chunk.digest, vector, dimensions); err != nil {
			return DocumentIndexResult{}, fmt.Errorf("save local document index chunk: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return DocumentIndexResult{}, fmt.Errorf("commit local document index: %w", err)
	}
	return DocumentIndexResult{
		IndexedDocumentStatus: IndexedDocumentStatus{
			ID: document.ID, Name: document.Name, Digest: document.ID, ChunkCount: len(chunks),
			EmbeddedChunks: embeddedCount, EmbeddingModel: model, IndexedAt: indexedAt,
		},
		SemanticReady: embeddedCount == len(chunks) && len(chunks) > 0,
		Warning:       warning,
	}, nil
}

func (store *DocumentIndexStore) Get(ctx context.Context, id string) (IndexedDocumentStatus, error) {
	var status IndexedDocumentStatus
	var indexedAt string
	err := store.db.QueryRowContext(ctx, `
		SELECT id, name, digest, chunk_count, embedded_chunks, embedding_model, indexed_at
		FROM shared_document_index WHERE id = ?
	`, id).Scan(&status.ID, &status.Name, &status.Digest, &status.ChunkCount, &status.EmbeddedChunks, &status.EmbeddingModel, &indexedAt)
	if err != nil {
		return IndexedDocumentStatus{}, err
	}
	status.IndexedAt, err = time.Parse(time.RFC3339Nano, indexedAt)
	return status, err
}

func (store *DocumentIndexStore) List(ctx context.Context) ([]IndexedDocumentStatus, error) {
	rows, err := store.db.QueryContext(ctx, `
		SELECT id, name, digest, chunk_count, embedded_chunks, embedding_model, indexed_at
		FROM shared_document_index ORDER BY indexed_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list local document indexes: %w", err)
	}
	defer rows.Close()
	results := make([]IndexedDocumentStatus, 0)
	for rows.Next() {
		var status IndexedDocumentStatus
		var indexedAt string
		if err := rows.Scan(&status.ID, &status.Name, &status.Digest, &status.ChunkCount, &status.EmbeddedChunks, &status.EmbeddingModel, &indexedAt); err != nil {
			return nil, fmt.Errorf("read local document index status: %w", err)
		}
		status.IndexedAt, err = time.Parse(time.RFC3339Nano, indexedAt)
		if err != nil {
			return nil, fmt.Errorf("read local document index timestamp: %w", err)
		}
		results = append(results, status)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("finish local document index list: %w", err)
	}
	return results, nil
}

func (store *DocumentIndexStore) Search(ctx context.Context, documentIDs []string, query string, limit int) ([]DocumentSearchHit, bool, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 4096 {
		return nil, false, errors.New("enter a search query up to 4096 characters")
	}
	if len(documentIDs) > 10 {
		return nil, false, errors.New("search can compare up to ten indexed documents at a time")
	}
	for _, id := range documentIDs {
		if !validDocumentIndexID(id) {
			return nil, false, errors.New("search contains an invalid document identifier")
		}
	}
	limit = max(1, min(16, limit))
	var queryVector []float32
	semantic := false
	if store.embedder != nil {
		vectors, err := store.embedder.Embed(ctx, []string{query})
		if err == nil && len(vectors) == 1 && validVector(vectors[0]) {
			queryVector = vectors[0]
			semantic = true
		}
	}
	statement := `SELECT c.document_id, d.name, c.page, c.heading, c.content, c.vector, c.dimensions, d.embedding_model
		FROM shared_document_chunks c JOIN shared_document_index d ON d.id=c.document_id`
	args := []any{}
	if len(documentIDs) > 0 {
		placeholders := strings.TrimRight(strings.Repeat("?,", len(documentIDs)), ",")
		statement += ` WHERE c.document_id IN (` + placeholders + `)`
		for _, id := range documentIDs {
			args = append(args, id)
		}
	}
	statement += ` ORDER BY c.document_id, c.ordinal LIMIT ?`
	args = append(args, maxDocumentSearchRows)
	rows, err := store.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, false, fmt.Errorf("search local document chunks: %w", err)
	}
	defer rows.Close()
	terms := documentIndexTerms.FindAllString(strings.ToLower(query), -1)
	uniqueTerms := make(map[string]struct{}, len(terms))
	for _, term := range terms {
		uniqueTerms[term] = struct{}{}
	}
	candidates := make([]DocumentSearchHit, 0, maxDocumentSearchRows)
	semanticUsed := false
	for rows.Next() {
		var hit DocumentSearchHit
		var vectorBytes []byte
		var dimensions int
		var embeddingModel string
		if err := rows.Scan(&hit.DocumentID, &hit.DocumentName, &hit.Page, &hit.Heading, &hit.Content, &vectorBytes, &dimensions, &embeddingModel); err != nil {
			return nil, false, fmt.Errorf("read local document search result: %w", err)
		}
		lexical := lexicalDocumentScore(hit.Content, uniqueTerms)
		score := lexical
		if semantic && embeddingModel == store.embedder.Model() && len(vectorBytes) > 0 && dimensions == len(queryVector) {
			vector, decodeErr := decodeVector(vectorBytes, dimensions)
			if decodeErr == nil {
				cosine := cosineSimilarity(queryVector, vector)
				score = 0.82*((cosine+1)/2) + 0.18*lexical
				semanticUsed = true
			}
		}
		hit.Score = score
		candidates = append(candidates, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("finish local document search: %w", err)
	}
	if len(candidates) == 0 {
		return []DocumentSearchHit{}, false, nil
	}
	semantic = semanticUsed
	maxLexical := 0.0
	for _, candidate := range candidates {
		if candidate.Score > maxLexical {
			maxLexical = candidate.Score
		}
	}
	if !semantic && maxLexical == 0 {
		return []DocumentSearchHit{}, false, nil
	}
	// Keep deterministic source order for equal scores while sorting best matches first.
	for index := range candidates {
		if !semantic && maxLexical > 0 {
			candidates[index].Score /= maxLexical
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates, semantic, nil
}

func (store *DocumentIndexStore) Remove(ctx context.Context, id string) error {
	if !validDocumentIndexID(id) {
		return errors.New("invalid indexed document identifier")
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin local document index removal: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_chunks WHERE document_id = ?`, id); err != nil {
		return fmt.Errorf("remove local document index chunks: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_index WHERE id = ?`, id); err != nil {
		return fmt.Errorf("remove local document index: %w", err)
	}
	return tx.Commit()
}

func (store *DocumentIndexStore) RemoveAll(ctx context.Context) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin local document index clear: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_chunks`); err != nil {
		return fmt.Errorf("clear local document chunks: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_document_index`); err != nil {
		return fmt.Errorf("clear local document index metadata: %w", err)
	}
	return tx.Commit()
}

func buildDocumentChunks(document *documents.Document) []indexedDocumentChunk {
	chunks := make([]indexedDocumentChunk, 0)
	appendContent := func(page int, heading, content string) {
		heading = truncateDocumentHeading(strings.TrimSpace(heading), 200)
		for _, part := range splitDocumentText(content, maxIndexedChunkBytes) {
			chunkContent := part
			if heading != "" {
				chunkContent = heading + "\n" + part
			}
			sum := sha256.Sum256([]byte(chunkContent))
			chunks = append(chunks, indexedDocumentChunk{page: page, heading: heading, content: chunkContent, digest: hex.EncodeToString(sum[:])})
		}
	}
	for _, section := range document.Sections {
		heading := section.Heading
		if heading == "" {
			heading = section.Kind
		}
		appendContent(section.Page, heading, strings.TrimSpace(section.Text))
	}
	if len(chunks) == 0 {
		for _, page := range document.Pages {
			appendContent(page.Number, page.Label, strings.TrimSpace(page.Text))
		}
	}
	for _, table := range document.Tables {
		var lines []string
		for _, row := range table.Rows {
			var cells []string
			for _, cell := range row {
				value := cell.Value
				if cell.Reference != "" {
					value = cell.Reference + ": " + value
				}
				if cell.Formula != "" {
					value += " (formula: " + cell.Formula + ")"
				}
				cells = append(cells, value)
			}
			lines = append(lines, strings.Join(cells, " | "))
		}
		appendContent(table.Page, documentIndexHeading(table.Name, table.Section, fmt.Sprintf("table %d", table.Index)), strings.Join(lines, "\n"))
	}
	return chunks
}

func documentIndexHeading(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func truncateDocumentHeading(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !isUTF8Boundary(value, cut) {
		cut--
	}
	return value[:cut]
}

func splitDocumentText(value string, maxBytes int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	var chunks []string
	var current strings.Builder
	appendWord := func(word string) {
		for len(word) > maxBytes {
			if current.Len() > 0 {
				chunks = append(chunks, current.String())
				current.Reset()
			}
			cut := maxBytes
			for cut > 0 && !isUTF8Boundary(word, cut) {
				cut--
			}
			chunks = append(chunks, word[:cut])
			word = word[cut:]
		}
		if word == "" {
			return
		}
		if current.Len() > 0 && current.Len()+1+len(word) > maxBytes {
			chunks = append(chunks, current.String())
			current.Reset()
		}
		if current.Len() > 0 {
			current.WriteByte(' ')
		}
		current.WriteString(word)
	}
	for _, word := range strings.Fields(value) {
		appendWord(word)
	}
	if current.Len() > 0 {
		chunks = append(chunks, current.String())
	}
	return chunks
}

func isUTF8Boundary(value string, index int) bool {
	return index >= len(value) || (value[index]&0xc0) != 0x80
}

func lexicalDocumentScore(content string, terms map[string]struct{}) float64 {
	if len(terms) == 0 {
		return 0
	}
	words := documentIndexTerms.FindAllString(strings.ToLower(content), -1)
	counts := make(map[string]int, len(terms))
	for _, word := range words {
		if _, ok := terms[word]; ok {
			counts[word]++
		}
	}
	score := 0.0
	for term := range terms {
		count := counts[term]
		if count > 0 {
			score += (1 + math.Log1p(float64(min(count, 8)))) / (1 + math.Log1p(8))
		}
	}
	return score / float64(len(terms))
}

func validDocumentIndexID(id string) bool {
	if len(id) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == sha256.Size
}

func validVector(vector []float32) bool {
	if len(vector) == 0 || len(vector) > 4096 {
		return false
	}
	for _, value := range vector {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

func encodeVector(vector []float32) []byte {
	encoded := make([]byte, len(vector)*4)
	for index, value := range vector {
		binary.LittleEndian.PutUint32(encoded[index*4:], math.Float32bits(value))
	}
	return encoded
}

func decodeVector(encoded []byte, dimensions int) ([]float32, error) {
	if dimensions <= 0 || dimensions > 4096 || len(encoded) != dimensions*4 {
		return nil, errors.New("invalid stored document vector")
	}
	vector := make([]float32, dimensions)
	for index := range vector {
		vector[index] = math.Float32frombits(binary.LittleEndian.Uint32(encoded[index*4:]))
	}
	if !validVector(vector) {
		return nil, errors.New("invalid stored document vector values")
	}
	return vector, nil
}

func cosineSimilarity(left, right []float32) float64 {
	if len(left) == 0 || len(left) != len(right) {
		return 0
	}
	dot, leftNorm, rightNorm := 0.0, 0.0, 0.0
	for index, l := range left {
		r := right[index]
		leftValue, rightValue := float64(l), float64(r)
		dot += leftValue * rightValue
		leftNorm += leftValue * leftValue
		rightNorm += rightValue * rightValue
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0
	}
	similarity := dot / math.Sqrt(leftNorm*rightNorm)
	return max(-1, min(1, similarity))
}
