-- +goose Up
CREATE TABLE IF NOT EXISTS shared_document_index (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    digest TEXT NOT NULL,
    chunk_count INTEGER NOT NULL,
    embedded_chunks INTEGER NOT NULL DEFAULT 0,
    embedding_model TEXT NOT NULL DEFAULT '',
    indexed_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS shared_document_chunks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id TEXT NOT NULL,
    ordinal INTEGER NOT NULL,
    page INTEGER NOT NULL DEFAULT 0,
    heading TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    vector BLOB,
    dimensions INTEGER NOT NULL DEFAULT 0,
    UNIQUE(document_id, ordinal),
    FOREIGN KEY(document_id) REFERENCES shared_document_index(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_shared_document_chunks_document
    ON shared_document_chunks(document_id, ordinal);

-- +goose Down
DROP INDEX IF EXISTS idx_shared_document_chunks_document;
DROP TABLE IF EXISTS shared_document_chunks;
DROP TABLE IF EXISTS shared_document_index;
