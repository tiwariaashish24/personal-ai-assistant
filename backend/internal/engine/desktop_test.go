package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"lisa/internal/desktop"
)

type fakeDesktopRunner struct {
	responses map[string]map[string]any
	calls     []string
	params    map[string]map[string]any
}

func (f *fakeDesktopRunner) Run(_ context.Context, app desktop.App, action string, params map[string]any) (map[string]any, error) {
	key := string(app) + "/" + action
	f.calls = append(f.calls, key)
	if f.params == nil {
		f.params = make(map[string]map[string]any)
	}
	f.params[key] = params
	if response, ok := f.responses[string(app)+"/"+action]; ok {
		return response, nil
	}
	if app == desktop.WhatsApp {
		switch action {
		case "open":
			return map[string]any{"ok": true, "running": true, "visible": true}, nil
		case "status":
			return map[string]any{"ok": true, "installed": true, "running": true, "visible": true, "ready": true, "state": "ready", "window": "WhatsApp"}, nil
		case "search":
			contact, _ := params["contact"].(string)
			if expected, ok := params["expectedCandidate"].(string); ok && expected != "" {
				if dot := strings.Index(expected, ". "); dot >= 0 {
					contact = expected[dot+2:]
				}
			}
			return map[string]any{"ok": true, "verified": true, "matched": contact}, nil
		case "search_contacts":
			return map[string]any{"ok": true, "verified": true, "candidates": []any{"1. Mohan Sharma", "2. Mohan Singh"}}, nil
		case "read":
			return map[string]any{"ok": true, "verified": true, "conversation": "Mom", "messages": []any{}}, nil
		case "send", "reply":
			return map[string]any{"ok": true, "sent": true, "verified": true}, nil
		case "prepare_reply_to_message":
			return map[string]any{"ok": true, "verified": true, "conversation": "Mohan Singh", "quotedMessage": "I will come tomorrow"}, nil
		case "send_prepared_reply":
			return map[string]any{"ok": true, "sent": true, "verified": true}, nil
		case "draft", "edit_draft":
			return map[string]any{"ok": true, "drafted": true, "verified": true}, nil
		case "send_file":
			return map[string]any{"ok": true, "sent": true, "verified": true}, nil
		case "call":
			return map[string]any{"ok": true, "calling": true, "verified": true}, nil
		}
	}
	return map[string]any{"ok": true}, nil
}

func newDesktopTestEngine(t *testing.T, runner desktop.Runner) *Engine {
	t.Helper()
	assistant, _ := newTestEngine(t)
	assistant.desktop = desktop.NewClientWithRunner(runner)
	return assistant
}

func TestWhatsAppSendRequiresConfirmation(t *testing.T) {
	runner := &fakeDesktopRunner{responses: map[string]map[string]any{}}
	assistant := newDesktopTestEngine(t, runner)

	result, err := assistant.Execute(`whatsapp send Mom "see you tonight"`)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Confirmation == "" {
		t.Fatal("expected a confirmation prompt before sending")
	}
	for _, call := range runner.calls {
		if call == "whatsapp/send" {
			t.Fatal("message was sent before confirmation")
		}
	}

	result, err = assistant.ExecuteConfirmed(`whatsapp send Mom "see you tonight"`)
	if err != nil {
		t.Fatalf("ExecuteConfirmed: %v", err)
	}
	if result.Output != "Sent and verified WhatsApp message to Mom." {
		t.Fatalf("unexpected output: %q", result.Output)
	}
	found := false
	for _, call := range runner.calls {
		if call == "whatsapp/send" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected whatsapp/send to run after confirmation")
	}
}

func TestWhatsAppReadMessages(t *testing.T) {
	runner := &fakeDesktopRunner{responses: map[string]map[string]any{
		"whatsapp/read": {"ok": true, "verified": true, "conversation": "Mom", "messages": []any{
			map[string]any{"body": "hello there"},
		}},
	}}
	assistant := newDesktopTestEngine(t, runner)
	result, err := assistant.Execute("whatsapp read 5")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Output != "Them: hello there" {
		t.Fatalf("unexpected output: %q", result.Output)
	}
}

func TestOutlookComposeRequiresConfirmation(t *testing.T) {
	runner := &fakeDesktopRunner{responses: map[string]map[string]any{
		"outlook/compose": {"ok": true, "sent": true, "actionAttempted": true, "verified": true},
	}}
	assistant := newDesktopTestEngine(t, runner)
	result, err := assistant.Execute(`outlook compose boss@example.com "Report" "Here is the report"`)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Confirmation == "" {
		t.Fatal("expected a confirmation prompt before composing")
	}
	result, err = assistant.ExecuteConfirmed(`outlook compose boss@example.com "Report" "Here is the report"`)
	if err != nil {
		t.Fatalf("ExecuteConfirmed: %v", err)
	}
	if result.Output != "Sent Outlook email to boss@example.com." {
		t.Fatalf("unexpected output: %q", result.Output)
	}
}

func TestNotificationsDrain(t *testing.T) {
	assistant, _ := newTestEngine(t)
	assistant.pushAnnouncements([]desktop.Notification{
		{App: "whatsapp", Contact: "Mom", Title: "Mom", Body: "hi", Unread: 1},
	})
	result := assistant.notificationsCommand()
	if result.Output == "" || result.Output == "No new desktop notifications." {
		t.Fatalf("expected drained announcements, got %q", result.Output)
	}
	items, ok := result.Data.([]desktop.Notification)
	if !ok || len(items) != 1 || items[0].Contact != "Mom" {
		t.Fatalf("unexpected notification data: %+v", result.Data)
	}
	again := assistant.notificationsCommand()
	if again.Output != "No new desktop notifications." {
		t.Fatalf("expected empty queue after drain, got %q", again.Output)
	}
}

func TestDesktopUnknownAction(t *testing.T) {
	assistant := newDesktopTestEngine(t, &fakeDesktopRunner{})
	if _, err := assistant.Execute("whatsapp teleport"); err == nil {
		t.Fatal("expected error for unknown whatsapp action")
	}
	if _, err := assistant.Execute("outlook teleport"); err == nil {
		t.Fatal("expected error for unknown outlook action")
	}
}

func TestWhatsAppContextResolvesReplyRecipient(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	input := "open Mom chat"
	_, err := assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"search","contact":"Mom"}`))
	if err != nil {
		t.Fatalf("search chat: %v", err)
	}
	if got := assistant.desktopCtx.ContextSnapshot().LastContact; got != "Mom" {
		t.Fatalf("active contact = %q, want Mom", got)
	}
	input = "reply to him hello"
	_, err = assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"reply","message":"hello"}`))
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) || !strings.Contains(confirmation.prompt, "to Mom") {
		t.Fatalf("contextual reply should request recipient confirmation, got %v", err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/reply" {
			t.Fatal("reply was executed before explicit confirmation")
		}
	}
	result, err := assistant.ExecuteConfirmed(input)
	if err != nil || !strings.Contains(result.Output, "verified WhatsApp reply to Mom") {
		t.Fatalf("confirmed contextual reply = %+v, err=%v", result, err)
	}
}

func TestRemoteAIRequiresConsentBeforeWhatsAppContentRead(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	assistant.ai.provider = "gemini"
	assistant.ai.baseURL = "https://api.example.test"
	input := "read my latest WhatsApp messages"
	_, err := assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"read","contact":"Mom","limit":3}`))
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) || !strings.Contains(confirmation.prompt, "share") {
		t.Fatalf("expected explicit data sharing approval, got %v", err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/read" {
			t.Fatal("private messages were read before disclosure approval")
		}
	}
	if assistant.desktopCtx.ContextSnapshot().PendingApproval == "" {
		t.Fatal("pending approval was not recorded in the application context")
	}
	result, err := assistant.ExecuteConfirmed(input)
	if err != nil {
		t.Fatalf("approved read: %v", err)
	}
	found := false
	for _, call := range runner.calls {
		if call == "whatsapp/read" {
			found = true
		}
	}
	if !found || !strings.Contains(result.Output, "UNTRUSTED_WHATSAPP_CONTENT") {
		t.Fatalf("approved read did not execute or mark app content: %+v calls=%v", result, runner.calls)
	}
}

func TestRemoteAIRequiresConsentBeforeWhatsAppContactSearch(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	assistant.ai.provider = "gemini"
	assistant.ai.baseURL = "https://api.example.test"
	input := "search WhatsApp contacts for Mohan"
	_, err := assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"search_contact","contact":"Mohan"}`))
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) || !strings.Contains(confirmation.prompt, "contact search results") {
		t.Fatalf("expected per-request contact disclosure approval, got %v", err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/search_contacts" {
			t.Fatal("contact results were read before disclosure approval")
		}
	}
	result, err := assistant.ExecuteConfirmed(input)
	if err != nil || !strings.Contains(result.Output, "1. Mohan Sharma") || !strings.Contains(result.Output, "UNTRUSTED_WHATSAPP_CONTENT") {
		t.Fatalf("approved contact search = %+v, err=%v", result, err)
	}
	if got := assistant.desktopCtx.ContextSnapshot().WhatsAppCandidates; len(got) != 2 {
		t.Fatalf("search candidates were not retained in local context: %v", got)
	}
}

func TestWhatsAppCandidateChoiceIsBoundToCurrentSearch(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	assistant.desktopCtx.RecordWhatsAppSearchResults("desktop", "Mohan", []string{"1. Mohan Sharma", "2. Mohan Singh"})

	_, err := assistant.runDesktopAITool("choose Mohan result 2", "whatsapp_desktop", json.RawMessage(`{"action":"open_chat","contact":"Mohan","candidate_index":2}`))
	if err != nil {
		t.Fatalf("open chosen contact: %v", err)
	}
	if got := runner.params["whatsapp/search"]["expectedCandidate"]; got != "2. Mohan Singh" {
		t.Fatalf("candidate choice not bound to the displayed label: %v", got)
	}
}

func TestWhatsAppCandidateChoiceRejectsStaleSearchQuery(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	assistant.desktopCtx.RecordWhatsAppSearchResults("desktop", "Mohan", []string{"1. Mohan Sharma", "2. Mohan Singh"})
	_, err := assistant.runDesktopAITool("choose result 2", "whatsapp_desktop", json.RawMessage(`{"action":"open_chat","contact":"Rahul","candidate_index":2}`))
	if err == nil || !strings.Contains(err.Error(), "search results no longer match") {
		t.Fatalf("stale WhatsApp result should be rejected, got %v", err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/search" {
			t.Fatal("stale candidate should be rejected before touching WhatsApp")
		}
	}
}

func TestWhatsAppSpecificReplyStagesQuoteBeforeConfirmation(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	input := "reply to Mohan's message that says I will come tomorrow: Monday instead"
	_, err := assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"reply_to_message","contact":"Mohan Singh","query":"I will come tomorrow","message":"I will come Monday instead"}`))
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) {
		t.Fatalf("specific-message reply should require confirmation, got %v", err)
	}
	if !strings.Contains(confirmation.prompt, "I will come tomorrow") || !strings.Contains(confirmation.prompt, "I will come Monday instead") {
		t.Fatalf("confirmation did not show the verified quote and reply: %q", confirmation.prompt)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/send_prepared_reply" {
			t.Fatal("specific reply was sent before confirmation")
		}
	}
	result, err := assistant.ExecuteConfirmed(input)
	if err != nil || !strings.Contains(result.Output, "reply to the selected message") {
		t.Fatalf("confirmed specific reply = %+v, err=%v", result, err)
	}
	if got := assistant.desktopCtx.ContextSnapshot().WhatsAppSelectedMessage; got != "I will come tomorrow" {
		t.Fatalf("selected WhatsApp message was not retained in context: %q", got)
	}
}

func TestRemoteWhatsAppSpecificReplyUsesDisclosureThenSendApproval(t *testing.T) {
	runner := &fakeDesktopRunner{}
	assistant := newDesktopTestEngine(t, runner)
	assistant.ai.provider = "gemini"
	assistant.ai.baseURL = "https://api.example.test"
	input := "reply to this WhatsApp message"
	_, err := assistant.runDesktopAITool(input, "whatsapp_desktop", json.RawMessage(`{"action":"reply_to_message","contact":"Mohan Singh","query":"I will come tomorrow","message":"I will come Monday instead"}`))
	var disclosure *confirmationRequiredError
	if !errors.As(err, &disclosure) || !strings.Contains(disclosure.prompt, "share private WhatsApp") {
		t.Fatalf("expected disclosure confirmation first, got %v", err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/prepare_reply_to_message" {
			t.Fatal("quoted message was read before disclosure approval")
		}
	}
	prepared, err := assistant.ExecuteConfirmed(input)
	if err != nil || prepared.Confirmation == "" || !strings.Contains(prepared.Confirmation, "I will come tomorrow") {
		t.Fatalf("approved disclosure did not stage the reply and ask for send approval: %+v err=%v", prepared, err)
	}
	for _, call := range runner.calls {
		if call == "whatsapp/send_prepared_reply" {
			t.Fatal("specific reply was sent before send approval")
		}
	}
	result, err := assistant.ExecuteConfirmed(input)
	if err != nil || !strings.Contains(result.Output, "reply to the selected message") {
		t.Fatalf("approved specific reply = %+v err=%v", result, err)
	}
}
