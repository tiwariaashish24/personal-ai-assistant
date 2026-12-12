package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"lisa/internal/permissions"
)

func TestAuthorizedOperationDenialNeverDispatches(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if err := assistant.permissions.Set("ui_automation", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	dispatched := false
	_, err := assistant.executeAuthorizedOperation(context.Background(), "click Save", "ui_automation", "*", "Confirm?", false, func(context.Context) (string, error) {
		dispatched = true
		return "unexpected", nil
	})
	if err == nil || !strings.Contains(err.Error(), "not permitted") {
		t.Fatalf("expected a permission denial, got %v", err)
	}
	if dispatched {
		t.Fatal("denied operation reached its dispatcher")
	}
}

func TestAuthorizedOperationConfirmationWaitsAndRechecksPolicy(t *testing.T) {
	assistant, _ := newTestEngine(t)
	input := "Close the active window"
	if err := assistant.permissions.Set("ui_automation", "*", permissions.Confirm); err != nil {
		t.Fatal(err)
	}
	dispatched := false
	_, err := assistant.executeAuthorizedOperation(context.Background(), input, "ui_automation", "*", "Close the active window?", false, func(context.Context) (string, error) {
		dispatched = true
		return "closed", nil
	})
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) || confirmation.prompt == "" {
		t.Fatalf("expected a queued confirmation, got %v", err)
	}
	if dispatched {
		t.Fatal("operation dispatched before confirmation")
	}
	if err := assistant.permissions.Set("ui_automation", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.ExecuteConfirmed(input); err == nil || !strings.Contains(err.Error(), "denied while awaiting confirmation") {
		t.Fatalf("expected the approval callback to recheck the revoked policy, got %v", err)
	}
	if dispatched {
		t.Fatal("operation dispatched after its permission was revoked")
	}
}

func TestFastPermissionBoundariesStopLaunchDeviceAndDesktopActions(t *testing.T) {
	assistant, _ := newTestEngine(t)
	launchCalls := 0
	openURLCalls := 0
	assistant.launch = func(string, ...string) error {
		launchCalls++
		return nil
	}
	assistant.openURL = func(string) error {
		openURLCalls++
		return nil
	}

	if err := assistant.permissions.Set("open_app", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	_, _, err := assistant.tryFastLocalCommandCtx(context.Background(), "notepad")
	if err == nil || !strings.Contains(err.Error(), "open_app is not permitted") {
		t.Fatalf("expected app launch denial, got %v", err)
	}
	if launchCalls != 0 {
		t.Fatalf("app launcher called %d times after denial", launchCalls)
	}
	if _, err := assistant.browseContext(context.Background(), "browse https://example.com", "", "https://example.com"); err == nil || !strings.Contains(err.Error(), "open_app is not permitted") {
		t.Fatalf("expected website launch denial, got %v", err)
	}
	if openURLCalls != 0 {
		t.Fatalf("URL opener called %d times after denial", openURLCalls)
	}

	if err := assistant.permissions.Set("device_control", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	_, _, err = assistant.tryFastLocalCommandCtx(context.Background(), "volume up")
	if err == nil || !strings.Contains(err.Error(), "device_control is not permitted") {
		t.Fatalf("expected device control denial before dispatch, got %v", err)
	}

	if err := assistant.permissions.Set("ui_automation", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	dispatched := false
	_, err = assistant.fastUIAction(context.Background(), "type private text", false, "", func(context.Context) (string, error) {
		dispatched = true
		return "", nil
	})
	if err == nil || !strings.Contains(err.Error(), "ui_automation is not permitted") {
		t.Fatalf("expected UI automation denial, got %v", err)
	}
	if dispatched {
		t.Fatal("UI automation dispatcher ran after denial")
	}
}
