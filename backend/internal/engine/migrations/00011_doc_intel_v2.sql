-- +goose Up
ALTER TABLE doc_files ADD COLUMN is_favorite INTEGER NOT NULL DEFAULT 0;
ALTER TABLE doc_files ADD COLUMN last_page INTEGER NOT NULL DEFAULT 0;
ALTER TABLE doc_files ADD COLUMN last_scroll_pct INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS doc_files_fav_idx ON doc_files(is_favorite DESC, modified_at DESC);

CREATE TABLE IF NOT EXISTS doc_revisions (
    id TEXT PRIMARY KEY,
    document_id TEXT,
    source_path TEXT NOT NULL,
    output_path TEXT NOT NULL,
    action TEXT NOT NULL,
    diff_summary TEXT NOT NULL DEFAULT '',
    previous_hash TEXT NOT NULL DEFAULT '',
    new_hash TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS doc_revisions_time_idx ON doc_revisions(created_at DESC);
CREATE INDEX IF NOT EXISTS doc_revisions_src_idx ON doc_revisions(source_path);

CREATE TABLE IF NOT EXISTS doc_chat_threads (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    doc_ids_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS doc_chat_threads_updated_idx ON doc_chat_threads(updated_at DESC);

CREATE TABLE IF NOT EXISTS doc_chat_messages (
    id TEXT PRIMARY KEY,
    thread_id TEXT NOT NULL REFERENCES doc_chat_threads(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    citations_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS doc_chat_messages_thread_idx ON doc_chat_messages(thread_id, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS doc_chat_messages;
DROP TABLE IF EXISTS doc_chat_threads;
DROP TABLE IF EXISTS doc_revisions;
