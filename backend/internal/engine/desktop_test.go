package engine

import (
	"context"
	"testing"

	"jarvis/internal/desktop"
)

type fakeDesktopRunner struct {
	responses map[string]map[string]any
	calls     []string
}

func (f *fakeDesktopRunner) Run(_ context.Context, app desktop.App, action string, _ map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, string(app)+"/"+action)
	if response, ok := f.responses[string(app)+"/"+action]; ok {
		return response, nil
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
	if result.Output != "Sent WhatsApp message to Mom." {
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
		"whatsapp/read": {"ok": true, "messages": []any{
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
	runner := &fakeDesktopRunner{}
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
