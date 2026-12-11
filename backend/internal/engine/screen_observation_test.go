package engine

import (
	"context"
	"runtime"
	"testing"

	"lisa/internal/desktop"
	"lisa/internal/permissions"
)

type screenObservationTestRunner struct {
	calls []string
}

func (r *screenObservationTestRunner) Run(_ context.Context, app desktop.App, action string, params map[string]any) (map[string]any, error) {
	r.calls = append(r.calls, string(app)+"/"+action)
	if params["max"] != 60 {
		return map[string]any{"ok": false, "error": "screen context limit was not bounded"}, nil
	}
	return map[string]any{
		"ok":          true,
		"window":      map[string]any{"title": "Editor", "process": "editor.exe"},
		"elements":    []any{map[string]any{"index": float64(1), "name": "Save", "controlType": "Button"}},
		"visibleText": "Document heading",
		"ocrText":     "Save",
	}, nil
}

func TestScreenObservationContextUsesUIAutomationPermission(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("screen observation UI Automation requires Windows")
	}
	assistant, _ := newTestEngine(t)
	runner := &screenObservationTestRunner{}
	assistant.desktop = desktop.NewClientWithRunner(runner)

	permission, handled, err := assistant.tryFastLocalCommand("check screen observation permission")
	permissionData, _ := permission.Data.(map[string]any)
	if err != nil || !handled || permissionData["permitted"] != true {
		t.Fatalf("check screen observation permission = %+v, handled=%v, err=%v", permission, handled, err)
	}

	result, handled, err := assistant.tryFastLocalCommand("observe window Editor")
	if err != nil || !handled || result.Output != "Local screen context updated." {
		t.Fatalf("observe local window context = %+v, handled=%v, err=%v", result, handled, err)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "generic/observe_context" {
		t.Fatalf("unexpected UI Automation calls: %v", runner.calls)
	}

	if err := assistant.permissions.Set("ui_automation", "*", permissions.Deny); err != nil {
		t.Fatal(err)
	}
	_, handled, err = assistant.tryFastLocalCommand("observe window Editor")
	if !handled || err == nil || len(runner.calls) != 1 {
		t.Fatalf("denied observation should fail before UIA: handled=%v err=%v calls=%v", handled, err, runner.calls)
	}
}
