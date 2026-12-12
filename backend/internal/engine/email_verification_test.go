package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lisa/internal/integrations"

	"golang.org/x/oauth2"
)

type verificationTestVault struct {
	mu     sync.Mutex
	values map[string][]byte
}

func (v *verificationTestVault) Get(key string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	value, ok := v.values[key]
	if !ok {
		return nil, errors.New("credential not found")
	}
	return append([]byte(nil), value...), nil
}

func (v *verificationTestVault) Set(key string, value []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.values[key] = append([]byte(nil), value...)
	return nil
}

func (v *verificationTestVault) Delete(key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.values, key)
	return nil
}

func TestGmailVerifierChecksMessageMetadataForSendReplyAndMailboxActions(t *testing.T) {
	states := map[string]map[string]any{
		"sent-1": {
			"id": "sent-1", "threadId": "thread-new", "labelIds": []string{"SENT"},
			"payload": map[string]any{"headers": []map[string]string{{"name": "To", "value": "Bob <bob@example.com>"}, {"name": "Subject", "value": "Weekly update"}}},
		},
		"original-1": {
			"id": "original-1", "threadId": "thread-reply", "labelIds": []string{"INBOX"},
			"payload": map[string]any{"headers": []map[string]string{{"name": "From", "value": "Alice <alice@example.com>"}}},
		},
		"reply-1": {
			"id": "reply-1", "threadId": "thread-reply", "labelIds": []string{"SENT"},
			"payload": map[string]any{"headers": []map[string]string{{"name": "To", "value": "alice@example.com"}, {"name": "Subject", "value": "Re: Question"}}},
		},
		"archived-1": {
			"id": "archived-1", "threadId": "thread-archive", "labelIds": []string{"UNREAD"},
			"payload": map[string]any{"headers": []map[string]string{}},
		},
		"trashed-1": {
			"id": "trashed-1", "threadId": "thread-trash", "labelIds": []string{"TRASH"},
			"payload": map[string]any{"headers": []map[string]string{}},
		},
	}
	manager := newVerificationGoogleManager(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Query().Get("format") != "metadata" {
			t.Errorf("unexpected Gmail readback request: %s %s", request.Method, request.URL.String())
			http.Error(writer, "unexpected metadata request", http.StatusBadRequest)
			return
		}
		id := strings.TrimPrefix(request.URL.Path, "/gmail/v1/users/me/messages/")
		state, ok := states[id]
		if !ok {
			http.NotFound(writer, request)
			return
		}
		_ = json.NewEncoder(writer).Encode(state)
	})
	assistant, _ := newTestEngine(t)
	replaceVerificationManager(t, assistant, manager)

	cases := []struct {
		name      string
		arguments string
		output    string
	}{
		{"send_gmail", `{"account":"owner@example.com","recipients":["bob@example.com"],"subject":"Weekly update"}`, "Sent email sent-1 to bob@example.com."},
		{"reply_gmail", `{"account":"owner@example.com","message_id":"original-1","body":"Thanks"}`, "Replied to alice@example.com. Message ID: reply-1."},
		{"archive_gmail", `{"account":"owner@example.com","message_id":"archived-1"}`, "Archived Gmail message archived-1."},
		{"trash_gmail", `{"account":"owner@example.com","message_id":"trashed-1"}`, "Moved Gmail message trashed-1 to Trash."},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := assistant.verifyGmailAction(context.Background(), testCase.name, json.RawMessage(testCase.arguments), testCase.output)
			if err != nil || result.Status != "verified" {
				t.Fatalf("Gmail verification = %+v, err=%v", result, err)
			}
			if strings.Contains(result.Summary, "bob@example.com") || strings.Contains(result.Summary, "alice@example.com") || strings.Contains(result.Summary, "Weekly update") {
				t.Fatalf("verification summary contains private header data: %q", result.Summary)
			}
		})
	}
}

func TestGmailVerifierFailsContradictoryMetadataAndRespectsReadPermission(t *testing.T) {
	manager := newVerificationGoogleManager(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			http.Error(writer, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		_, _ = writer.Write([]byte(`{"id":"sent-1","threadId":"thread-1","labelIds":["SENT"],"payload":{"headers":[{"name":"To","value":"wrong@example.com"},{"name":"Subject","value":"A subject"}]}}`))
	})
	assistant, _ := newTestEngine(t)
	replaceVerificationManager(t, assistant, manager)

	wrongRecipient, err := assistant.verifyGmailAction(context.Background(), "send_gmail", json.RawMessage(`{"account":"owner@example.com","recipients":["right@example.com"],"subject":"A subject"}`), "Sent email sent-1 to right@example.com.")
	if err != nil || wrongRecipient.Status != "failed" {
		t.Fatalf("contradictory recipient evidence = %+v, err=%v", wrongRecipient, err)
	}
	if err := manager.SetAccountPermission(integrations.Google, "owner@example.com", "read_email", "*", integrations.Deny); err != nil {
		t.Fatal(err)
	}
	withoutReadback, err := assistant.verifyGmailAction(context.Background(), "send_gmail", json.RawMessage(`{"account":"owner@example.com","recipients":["right@example.com"],"subject":"A subject"}`), "Sent email sent-1 to right@example.com.")
	if err != nil || withoutReadback.Status != "accepted" || !strings.Contains(withoutReadback.Summary, "read permission") {
		t.Fatalf("permission-limited readback = %+v, err=%v", withoutReadback, err)
	}
}

func TestGmailVerifierKeepsMissingPostconditionMetadataUnverified(t *testing.T) {
	manager := newVerificationGoogleManager(t, func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"id":"sent-1","payload":{"headers":[{"name":"To","value":"bob@example.com"},{"name":"Subject","value":"Weekly update"}]}}`))
	})
	assistant, _ := newTestEngine(t)
	replaceVerificationManager(t, assistant, manager)

	result, err := assistant.verifyGmailAction(context.Background(), "send_gmail", json.RawMessage(`{"account":"owner@example.com","recipients":["bob@example.com"],"subject":"Weekly update"}`), "Sent email sent-1 to bob@example.com.")
	if err != nil || result.Status != "accepted" || !strings.Contains(result.Summary, "labels were not returned") {
		t.Fatalf("missing metadata evidence = %+v, err=%v", result, err)
	}
}

func newVerificationGoogleManager(t *testing.T, handler http.HandlerFunc) *integrations.Manager {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	store, err := integrations.OpenStore(filepath.Join(t.TempDir(), "google.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAccount(integrations.Account{Provider: integrations.Google, Email: "owner@example.com"}); err != nil {
		t.Fatal(err)
	}
	token, err := json.Marshal(&oauth2.Token{AccessToken: "test-access", TokenType: "Bearer", Expiry: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	vault := &verificationTestVault{values: map[string][]byte{"google:owner@example.com": token}}
	manager, err := integrations.NewManager(store, vault, integrations.GoogleOAuthConfig{GmailAPIBase: server.URL + "/gmail/v1/users/me"})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func replaceVerificationManager(t *testing.T, assistant *Engine, replacement *integrations.Manager) {
	t.Helper()
	if assistant.integrations != nil {
		if err := assistant.integrations.Close(); err != nil {
			t.Fatal(err)
		}
	}
	assistant.integrations = replacement
}
