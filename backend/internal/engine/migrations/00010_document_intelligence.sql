-- +goose Up
CREATE TABLE IF NOT EXISTS doc_roots (
    id TEXT PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL DEFAULT '',
    write_allowed INTEGER NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS doc_files (
    id TEXT PRIMARY KEY,
    canonical_path TEXT NOT NULL UNIQUE,
    root_id TEXT REFERENCES doc_roots(id) ON DELETE SET NULL,
    filename TEXT NOT NULL,
    ext TEXT NOT NULL DEFAULT '',
    file_type TEXT NOT NULL DEFAULT 'other',
    size_bytes INTEGER NOT NULL DEFAULT 0,
    modified_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    content_hash TEXT NOT NULL DEFAULT '',
    extraction_status TEXT NOT NULL DEFAULT 'pending',
    extraction_error TEXT NOT NULL DEFAULT '',
    page_count INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL DEFAULT '',
    ocr_applied INTEGER NOT NULL DEFAULT 0,
    summary TEXT NOT NULL DEFAULT '',
    reading_progress TEXT NOT NULL DEFAULT '',
    last_indexed_at TEXT NOT NULL,
    last_accessed_at TEXT NOT NULL DEFAULT '',
    access_count INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS doc_files_filename_idx ON doc_files(filename COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS doc_files_ext_idx ON doc_files(ext);
CREATE INDEX IF NOT EXISTS doc_files_mod_idx ON doc_files(modified_at DESC);
CREATE INDEX IF NOT EXISTS doc_files_access_idx ON doc_files(last_accessed_at DESC);

CREATE TABLE IF NOT EXISTS doc_chunks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id TEXT NOT NULL REFERENCES doc_files(id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    page INTEGER NOT NULL DEFAULT 0,
    sheet TEXT NOT NULL DEFAULT '',
    slide INTEGER NOT NULL DEFAULT 0,
    line_ref TEXT NOT NULL DEFAULT '',
    heading TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    ocr_applied INTEGER NOT NULL DEFAULT 0,
    vector BLOB,
    dimensions INTEGER NOT NULL DEFAULT 0,
    embedding_model TEXT NOT NULL DEFAULT '',
    UNIQUE(document_id, ordinal)
);
CREATE INDEX IF NOT EXISTS doc_chunks_doc_idx ON doc_chunks(document_id, ordinal);

CREATE VIRTUAL TABLE IF NOT EXISTS doc_fts USING fts5(
    document_id UNINDEXED,
    filename,
    heading,
    content,
    page UNINDEXED,
    sheet UNINDEXED,
    line_ref UNINDEXED
);

CREATE TABLE IF NOT EXISTS doc_activity (
    id TEXT PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES doc_files(id) ON DELETE CASCADE,
    action TEXT NOT NULL,
    project_name TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS doc_activity_time_idx ON doc_activity(occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS doc_activity;
DROP TABLE IF EXISTS doc_fts;
DROP TABLE IF EXISTS doc_chunks;
DROP TABLE IF EXISTS doc_files;
DROP TABLE IF EXISTS doc_roots;
