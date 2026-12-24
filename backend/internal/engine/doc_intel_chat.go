package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type DocChatThread struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	DocIDs    []string `json:"docIds"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

type DocChatMessage struct {
	ID        string         `json:"id"`
	ThreadID  string         `json:"threadId"`
	Role      string         `json:"role"`
	Content   string         `json:"content"`
	Citations []DocSearchHit `json:"citations,omitempty"`
	CreatedAt string         `json:"createdAt"`
}

type DocChatReply struct {
	Thread  DocChatThread  `json:"thread"`
	Message DocChatMessage `json:"message"`
}

func (s *DocIntelStore) ListDocChatThreads(ctx context.Context, limit int) ([]DocChatThread, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,title,doc_ids_json,created_at,updated_at FROM doc_chat_threads ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocChatThread{}
	for rows.Next() {
		var t DocChatThread
		var rawIDs string
		if err := rows.Scan(&t.ID, &t.Title, &rawIDs, &t.CreatedAt, &t.UpdatedAt); err == nil {
			_ = json.Unmarshal([]byte(rawIDs), &t.DocIDs)
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (s *DocIntelStore) GetDocChatMessages(ctx context.Context, threadID string) ([]DocChatMessage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,thread_id,role,content,citations_json,created_at FROM doc_chat_messages WHERE thread_id=? ORDER BY created_at ASC`, strings.TrimSpace(threadID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocChatMessage{}
	for rows.Next() {
		var m DocChatMessage
		var rawCites string
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.Role, &m.Content, &rawCites, &m.CreatedAt); err == nil {
			_ = json.Unmarshal([]byte(rawCites), &m.Citations)
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

func (s *DocIntelStore) ChatWithDocuments(ctx context.Context, ai *aiAssistant, threadID string, docIDs []string, question string) (DocChatReply, error) {
	q := strings.TrimSpace(question)
	if q == "" {
		return DocChatReply{}, errors.New("question is required")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tid := strings.TrimSpace(threadID)
	var thread DocChatThread
	if tid != "" {
		var rawIDs string
		if err := s.db.QueryRowContext(ctx, `SELECT id,title,doc_ids_json,created_at,updated_at FROM doc_chat_threads WHERE id=?`, tid).Scan(&thread.ID, &thread.Title, &rawIDs, &thread.CreatedAt, &thread.UpdatedAt); err == nil {
			_ = json.Unmarshal([]byte(rawIDs), &thread.DocIDs)
		} else {
			tid = ""
		}
	}
	if tid == "" {
		tid = uuid.NewString()
		thread = DocChatThread{
			ID:        tid,
			Title:     safeMemoryText(q, 80),
			DocIDs:    docIDs,
			CreatedAt: now,
			UpdatedAt: now,
		}
		rawIDs, _ := json.Marshal(docIDs)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO doc_chat_threads(id,title,doc_ids_json,created_at,updated_at) VALUES(?,?,?,?,?)`, tid, thread.Title, string(rawIDs), now, now); err != nil {
			return DocChatReply{}, err
		}
	} else {
		if len(docIDs) > 0 {
			thread.DocIDs = docIDs
		}
		thread.UpdatedAt = now
		rawIDs, _ := json.Marshal(thread.DocIDs)
		_, _ = s.db.ExecContext(ctx, `UPDATE doc_chat_threads SET doc_ids_json=?, updated_at=? WHERE id=?`, string(rawIDs), now, tid)
	}

	userMsgID := uuid.NewString()
	_, _ = s.db.ExecContext(ctx, `INSERT INTO doc_chat_messages(id,thread_id,role,content,citations_json,created_at) VALUES(?,?,?,?,?,?)`, userMsgID, tid, "user", q, "[]", now)

	// Re-use AnswerQuestion which enforces untrusted document framing and page/sheet/line citations.
	ans, cites, err := s.AnswerQuestion(ctx, ai, q, thread.DocIDs)
	if err != nil {
		return DocChatReply{}, err
	}
	// Strip any prompt-injection echoing notice if answer cites multiple docs.
	if len(cites) > 1 {
		seen := map[string]bool{}
		for _, c := range cites {
			seen[c.Filename] = true
		}
		if len(seen) > 1 {
			ans = fmt.Sprintf("[%d sources cited] %s", len(seen), ans)
		}
	}
	for _, c := range cites {
		if c.DocumentID != "" && c.Page > 0 {
			s.RecordActivity(ctx, c.DocumentID, "chat_citation", "", fmt.Sprintf("Cited page %d", c.Page))
		}
	}
	citeJSON, _ := json.Marshal(cites)
	replyTime := time.Now().UTC().Format(time.RFC3339Nano)
	reply := DocChatMessage{
		ID:        uuid.NewString(),
		ThreadID:  tid,
		Role:      "assistant",
		Content:   ans,
		Citations: cites,
		CreatedAt: replyTime,
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO doc_chat_messages(id,thread_id,role,content,citations_json,created_at) VALUES(?,?,?,?,?,?)`, reply.ID, tid, "assistant", reply.Content, string(citeJSON), replyTime); err != nil {
		return DocChatReply{}, err
	}
	return DocChatReply{Thread: thread, Message: reply}, nil
}
