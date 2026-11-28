package desktop

import (
	"context"
	"errors"
	"testing"
)

type fakeRunner struct {
	responses map[string]map[string]any
	err       error
	calls     []string
}

func (f *fakeRunner) Run(_ context.Context, app App, action string, _ map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, string(app)+"/"+action)
	if f.err != nil {
		return nil, f.err
	}
	if response, ok := f.responses[string(app)+"/"+action]; ok {
		return response, nil
	}
	return map[string]any{"ok": true}, nil
}

func TestStatusAndOpen(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/status": {"ok": true, "running": true, "window": "WhatsApp"},
	}}
	client := NewClientWithRunner(runner)
	status, err := client.Status(context.Background(), WhatsApp)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !status.Running || status.Window != "WhatsApp" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if err := client.Open(context.Background(), WhatsApp); err != nil {
		t.Fatalf("open: %v", err)
	}
	if runner.calls[1] != "whatsapp/open" {
		t.Fatalf("unexpected call: %v", runner.calls)
	}
}

func TestReadMessages(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"outlook/read": {"ok": true, "messages": []any{
			map[string]any{"body": "Meeting at 3pm"},
			map[string]any{"body": "Q3 report", "outgoing": true},
		}},
	}}
	client := NewClientWithRunner(runner)
	messages, err := client.OutlookRead(context.Background(), 10)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(messages) != 2 || messages[0].Body != "Meeting at 3pm" || !messages[1].Outgoing {
		t.Fatalf("unexpected messages: %+v", messages)
	}
}

func TestNotifications(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/notifications": {"ok": true, "notifications": []any{
			map[string]any{"app": "whatsapp", "contact": "Mom", "title": "Mom", "body": "hi", "unread": 2},
		}},
	}}
	client := NewClientWithRunner(runner)
	notifications, err := client.WhatsAppNotifications(context.Background())
	if err != nil {
		t.Fatalf("notifications: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Contact != "Mom" || notifications[0].Unread != 2 {
		t.Fatalf("unexpected notifications: %+v", notifications)
	}
}

func TestScriptErrorSurfaces(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/send": {"ok": false, "error": "Could not locate the WhatsApp message box"},
	}}
	client := NewClientWithRunner(runner)
	err := client.WhatsAppSend(context.Background(), "Mom", "hello")
	if err == nil || err.Error() != "Could not locate the WhatsApp message box" {
		t.Fatalf("expected script error, got %v", err)
	}
}

func TestRunnerErrorSurfaces(t *testing.T) {
	runner := &fakeRunner{err: errors.New("powershell exploded")}
	client := NewClientWithRunner(runner)
	if _, err := client.Status(context.Background(), Outlook); err == nil {
		t.Fatal("expected runner error")
	}
}

func TestUnsupportedApp(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{})
	if _, err := client.call(context.Background(), App("teams"), "status", nil); err == nil {
		t.Fatal("expected unsupported app error")
	}
}
