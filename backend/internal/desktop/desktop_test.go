package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

type fakeRunner struct {
	responses map[string]map[string]any
	err       error
	calls     []string
	params    map[string]map[string]any
}

func (f *fakeRunner) Run(_ context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, string(app)+"/"+action)
	if f.params == nil {
		f.params = make(map[string]map[string]any)
	}
	f.params[string(app)+"/"+action] = params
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
		"whatsapp/status": {"ok": true, "installed": true, "running": true, "visible": true, "ready": true, "state": "ready", "window": "WhatsApp"},
		"whatsapp/open":   {"ok": true, "running": true, "visible": true},
	}}
	client := NewClientWithRunner(runner)
	status, err := client.Status(context.Background(), WhatsApp)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !status.Running || !status.Visible || !status.Ready || status.State != "ready" || status.Window != "WhatsApp" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if err := client.Open(context.Background(), WhatsApp); err != nil {
		t.Fatalf("open: %v", err)
	}
	if runner.calls[1] != "whatsapp/open" {
		t.Fatalf("unexpected call: %v", runner.calls)
	}
}

func TestPowerShellWhatsAppStatusInitializesUIAutomation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows UI Automation is only available on Windows")
	}
	status, err := NewClient().Status(context.Background(), WhatsApp)
	if err != nil {
		t.Fatalf("WhatsApp status could not initialize the PowerShell UIA helper: %v", err)
	}
	if status.State == "" {
		t.Fatalf("WhatsApp status did not report a UI readiness state: %+v", status)
	}
}

func TestWhatsAppContactSearchReturnsCandidatesWithoutSelecting(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/search_contacts": {"ok": true, "verified": true, "candidates": []any{"1. Mohan Sharma", "2. Mohan Singh"}},
	}}
	client := NewClientWithRunner(runner)
	candidates, err := client.WhatsAppSearchContacts(context.Background(), "Mohan")
	if err != nil || len(candidates) != 2 {
		t.Fatalf("search candidates = %v, err=%v", candidates, err)
	}
	if runner.calls[0] != "whatsapp/search_contacts" || runner.params[runner.calls[0]]["contact"] != "Mohan" {
		t.Fatalf("search did not use dedicated contact operation: calls=%v params=%v", runner.calls, runner.params)
	}
}

func TestWhatsAppOpenRefusesHiddenProcessWithoutVisibleWindow(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{responses: map[string]map[string]any{
		"whatsapp/open": {"ok": true, "running": true, "visible": false, "state": "hidden_or_not_visible"},
	}})
	if err := client.Open(context.Background(), WhatsApp); err == nil || !strings.Contains(err.Error(), "no visible window") {
		t.Fatalf("expected hidden window error, got %v", err)
	}
}

func TestWindowActionRequiresNativeWindowPostcondition(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows window state is only available on Windows")
	}
	for _, testCase := range []struct {
		name        string
		maximized   bool
		wantFailure bool
	}{
		{name: "maximized state confirmed", maximized: true},
		{name: "not maximized", wantFailure: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runner := &fakeRunner{responses: map[string]map[string]any{
				"generic/maximize": {"ok": true},
				"system/list_windows": {"ok": true, "windows": []any{map[string]any{
					"process": "notepad", "title": "Untitled - Notepad", "maximized": testCase.maximized,
				}}},
			}}
			err := NewClientWithRunner(runner).WindowAction(context.Background(), "maximize", "notepad")
			if testCase.wantFailure && err == nil {
				t.Fatal("expected missing maximize postcondition to fail")
			}
			if !testCase.wantFailure && err != nil {
				t.Fatalf("verified maximize failed: %v", err)
			}
		})
	}
}

func TestWindowRestoreVerifiesRestoredVisibilityWithoutRequiringForeground(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows window state is only available on Windows")
	}
	for _, testCase := range []struct {
		name        string
		minimized   bool
		wantFailure bool
	}{
		{name: "restored but not foreground", minimized: false},
		{name: "still minimized", minimized: true, wantFailure: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runner := &fakeRunner{responses: map[string]map[string]any{
				"generic/restore": {"ok": true},
				"system/list_windows": {"ok": true, "windows": []any{map[string]any{
					"process": "fixture", "title": "Disposable Test Window", "minimized": testCase.minimized, "foreground": false,
				}}},
			}}
			err := NewClientWithRunner(runner).WindowAction(context.Background(), "restore", "Disposable Test Window")
			if testCase.wantFailure && err == nil {
				t.Fatal("expected a still-minimized window to fail restore verification")
			}
			if !testCase.wantFailure && err != nil {
				t.Fatalf("restored window should be verified without foreground focus: %v", err)
			}
		})
	}
}

func TestWindowActionUsesVerifiedNativeReadbackFromOneCall(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows window state is only available on Windows")
	}
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/restore": {
			"ok":             true,
			"windowVerified": true,
			"window": map[string]any{
				"process": "fixture", "title": "Disposable Test Window", "minimized": false, "foreground": false,
			},
		},
	}}
	if err := NewClientWithRunner(runner).WindowAction(context.Background(), "restore", "Disposable Test Window"); err != nil {
		t.Fatalf("in-process verified restore failed: %v", err)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "generic/restore" {
		t.Fatalf("verified window action made redundant calls: %v", runner.calls)
	}
}

func TestWhatsAppOpenChatChoiceAndDuplicateSendGuard(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/search": {"ok": true, "verified": true, "matched": "Mohan Singh"},
		"whatsapp/send":   {"ok": true, "sent": false, "duplicate": true},
	}}
	client := NewClientWithRunner(runner)
	selection, err := client.WhatsAppOpenChatChoice(context.Background(), "Mohan", 2)
	if err != nil || !selection.Verified || selection.Matched != "Mohan Singh" {
		t.Fatalf("selected WhatsApp candidate = %+v, err=%v", selection, err)
	}
	if got := runner.params["whatsapp/search"]["candidateIndex"]; got != 2 {
		t.Fatalf("candidate index = %v, want 2", got)
	}
	if err := client.WhatsAppSend(context.Background(), "Mohan Singh", "hello"); err == nil || !strings.Contains(err.Error(), "prevent a duplicate") {
		t.Fatalf("expected duplicate-send guard, got %v", err)
	}
}

func TestWhatsAppOpenChatChoiceBindsDisplayedCandidateLabel(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/search": {"ok": true, "verified": true, "matched": "Mohan Singh"},
	}}
	client := NewClientWithRunner(runner)
	selection, err := client.WhatsAppOpenChatChoiceExpected(context.Background(), "Mohan", 2, "2. Mohan Singh")
	if err != nil || !selection.Verified || selection.Matched != "Mohan Singh" {
		t.Fatalf("open bound candidate = %+v, err=%v", selection, err)
	}
	if got := runner.params["whatsapp/search"]["expectedCandidate"]; got != "2. Mohan Singh" {
		t.Fatalf("expected candidate label = %v", got)
	}
}

func TestWhatsAppDraftEditsRequireVerifiedComposer(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/replace_draft_text": {"ok": true, "verified": true},
		"whatsapp/clear_draft":        {"ok": true, "verified": false},
	}}
	client := NewClientWithRunner(runner)
	if err := client.WhatsAppReplaceDraftText(context.Background(), "Mohan", "tomorrow", "Monday"); err != nil {
		t.Fatalf("replace draft phrase: %v", err)
	}
	if got := runner.params["whatsapp/replace_draft_text"]["query"]; got != "tomorrow" {
		t.Fatalf("old phrase = %v", got)
	}
	if err := client.WhatsAppClearDraft(context.Background(), "Mohan"); err == nil {
		t.Fatal("clear draft should fail when the script cannot verify an empty composer")
	}
}

func TestWhatsAppPreparedReplyBindsQuotedMessage(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/prepare_reply_to_message": {"ok": true, "verified": true, "conversation": "Mohan Singh", "quotedMessage": "I will come tomorrow"},
		"whatsapp/send_prepared_reply":      {"ok": true, "sent": true, "verified": true},
	}}
	client := NewClientWithRunner(runner)
	preview, err := client.WhatsAppPrepareReplyToMessage(context.Background(), "Mohan Singh", "I will come tomorrow", "I will come Monday")
	if err != nil || preview.QuotedMessage != "I will come tomorrow" || preview.Conversation != "Mohan Singh" {
		t.Fatalf("prepared WhatsApp reply preview = %+v, err=%v", preview, err)
	}
	if err := client.WhatsAppSendPreparedReply(context.Background(), preview.Conversation, "I will come tomorrow", preview.QuotedMessage, "I will come Monday"); err != nil {
		t.Fatalf("send prepared WhatsApp reply: %v", err)
	}
	if got := runner.params["whatsapp/send_prepared_reply"]["quotedMessage"]; got != "I will come tomorrow" {
		t.Fatalf("approval-bound quoted message = %v", got)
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

func TestSemanticUIAutomationContracts(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/find_ui": {"ok": true, "elements": []any{
			map[string]any{"index": float64(1), "name": "Search", "automationId": "SearchBox", "controlType": "Edit"},
		}},
		"generic/read_visible_text": {"ok": true, "text": "Visible heading"},
		"generic/select_text":       {"ok": true, "verified": true, "selected": "heading"},
		"generic/click":             {"ok": true, "clicked": "Search", "method": "uia_invoke", "verified": true},
		"generic/type":              {"ok": true, "typed": float64(4), "method": "send_input", "verified": true, "detail": "target value contains the typed text"},
	}}
	client := NewClientWithRunner(runner)
	elements, err := client.FindUIElements(context.Background(), "Notepad", "Search", "Edit", "SearchBox", 5)
	if err != nil || len(elements) != 1 || elements[0].AutomationID != "SearchBox" {
		t.Fatalf("find UI elements = %+v, err=%v", elements, err)
	}
	if runner.params["generic/find_ui"]["role"] != "Edit" {
		t.Fatalf("role was not passed to semantic finder: %+v", runner.params["generic/find_ui"])
	}
	visible, err := client.ReadVisibleText(context.Background(), "Notepad", 10)
	if err != nil || visible != "Visible heading" {
		t.Fatalf("read visible text = %q, err=%v", visible, err)
	}
	if err := client.SelectText(context.Background(), "Notepad", "heading"); err != nil {
		t.Fatalf("select text: %v", err)
	}
	clicked, err := client.ClickUIElement(context.Background(), "Notepad", "Search", "Edit", "SearchBox", 0, false)
	if err != nil || !strings.Contains(clicked, "UI Automation accepted") {
		t.Fatalf("semantic click = %q, err=%v", clicked, err)
	}
	typed, err := client.TypeTextDetailed(context.Background(), "Notepad", "Search", "SearchBox", "test", false)
	if err != nil || !typed.Verified {
		t.Fatalf("typed result = %+v, err=%v", typed, err)
	}
}

func TestForegroundDictationPassesExpectedHWNDWithoutSubmit(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/type": {"ok": true, "typed": float64(5), "method": "send_input", "verified": true},
	}}
	client := NewClientWithRunner(runner)
	result, err := client.TypeTextForeground(context.Background(), "hello", 1234)
	if err != nil || !result.Verified {
		t.Fatalf("foreground type = %+v, err=%v", result, err)
	}
	params := runner.params["generic/type"]
	if params["expectedHwnd"] != int64(1234) || params["submit"] != false {
		t.Fatalf("foreground guard or non-submit setting missing: %#v", params)
	}
	if _, err := client.TypeTextForeground(context.Background(), "hello", 0); err == nil {
		t.Fatal("expected a foreground handle to be required")
	}
}

func TestForegroundShortcutPassesExpectedHWND(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/press_keys": {"ok": true, "pressed": true},
	}}
	client := NewClientWithRunner(runner)
	if err := client.PressKeysForeground(context.Background(), "ctrl+v", 77); err != nil {
		t.Fatal(err)
	}
	params := runner.params["generic/press_keys"]
	if params["expectedHwnd"] != int64(77) || params["keys"] != "ctrl+v" {
		t.Fatalf("foreground shortcut params = %#v", params)
	}
}

func TestClickElementDoesNotRetryAfterAnActionError(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/click": {"ok": false, "error": "UIA_ACTION_OUTCOME_UNKNOWN: inspect before retrying"},
	}}
	client := NewClientWithRunner(runner)
	_, err := client.ClickElement(context.Background(), "Notepad", "Save", "save-button", 0, false)
	if !errors.Is(err, ErrUIActionOutcomeUnknown) || len(runner.calls) != 1 || runner.calls[0] != "generic/click" {
		t.Fatalf("uncertain click error = %v; calls=%v", err, runner.calls)
	}
}

func TestClickElementPreflightsCachedAutomationIDBeforeDispatch(t *testing.T) {
	window := "Notepad"
	CacheUIElement(window, "Save", window, UIElement{Name: "Save", AutomationID: "cached-save"})
	t.Cleanup(func() { InvalidateUIElementCache(window) })
	runner := &fakeRunner{responses: map[string]map[string]any{
		"system/active_window": {"ok": true, "window": map[string]any{"hwnd": float64(10), "title": window, "process": "notepad"}},
		"generic/find_ui":      {"ok": true, "elements": []any{}},
		"generic/click":        {"ok": true, "clicked": "Save", "method": "uia_invoke", "verified": true},
	}}
	client := NewClientWithRunner(runner)
	if _, err := client.ClickElement(context.Background(), window, "Save", "", 0, false); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 3 || runner.calls[0] != "system/active_window" || runner.calls[1] != "generic/find_ui" || runner.calls[2] != "generic/click" {
		t.Fatalf("cached click did not use a preflight before one dispatch: %v", runner.calls)
	}
	if automationID, _ := runner.params["generic/click"]["automationId"].(string); automationID != "" {
		t.Fatalf("stale cached automation ID was used after preflight miss: %q", automationID)
	}
}

func TestObserveWindowContextUsesOneBoundedLocalOperation(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/observe_context": {
			"ok":          true,
			"window":      map[string]any{"title": "Editor", "process": "editor.exe", "hwnd": float64(17)},
			"elements":    []any{map[string]any{"index": float64(1), "name": "Save", "controlType": "Button", "x": float64(10), "y": float64(20), "width": float64(40), "height": float64(24)}},
			"visibleText": "Document heading",
			"ocrText":     "Save",
		},
	}}
	client := NewClientWithRunner(runner)
	observed, err := client.ObserveWindowContext(context.Background(), "Editor", 1000)
	if err != nil {
		t.Fatalf("observe window context: %v", err)
	}
	if observed.Window.Title != "Editor" || observed.VisibleText != "Document heading" || observed.OCRText != "Save" || len(observed.Elements) != 1 {
		t.Fatalf("unexpected observed context: %+v", observed)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "generic/observe_context" {
		t.Fatalf("context read used more than one operation: %v", runner.calls)
	}
	if got := runner.params[runner.calls[0]]["max"]; got != 60 {
		t.Fatalf("element limit = %v, want 60", got)
	}
}

func TestObserveWindowContextAllowsOCRFailure(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{responses: map[string]map[string]any{
		"generic/observe_context": {
			"ok":          true,
			"window":      map[string]any{"title": "Editor"},
			"elements":    []any{},
			"visibleText": "Accessible content",
			"ocrError":    "Windows OCR is unavailable for this capture.",
		},
	}})
	observed, err := client.ObserveWindowContext(context.Background(), "Editor", 60)
	if err != nil || observed.VisibleText != "Accessible content" || observed.OCRError == "" {
		t.Fatalf("OCR failure should preserve UIA context: %+v, err=%v", observed, err)
	}
}

func TestWhatsAppActionsRequireVerifiedResults(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{responses: map[string]map[string]any{
		"whatsapp/search": {"ok": true, "verified": false, "candidates": []any{"Mohan Sharma", "Mohan Singh"}},
		"whatsapp/send":   {"ok": true, "sent": true, "verified": false},
	}})
	selection, err := client.WhatsAppOpenChat(context.Background(), "Mohan")
	if err == nil || selection.Verified || len(selection.Candidates) != 2 {
		t.Fatalf("ambiguous chat should be rejected: %+v err=%v", selection, err)
	}
	if err := client.WhatsAppSend(context.Background(), "Mohan", "hello"); err == nil || !strings.Contains(err.Error(), "do not retry") {
		t.Fatalf("unverified send should warn against retry: %v", err)
	}
}

func TestSanitizeJSONControlCharacters(t *testing.T) {
	raw := []byte("{\"ok\":true,\"sessions\":[{\"title\":\"Now\a playing\",\"artist\":\"A\\tB\"}]}")
	cleaned := sanitizeJSONControlCharacters(raw)
	var response struct {
		OK       bool `json:"ok"`
		Sessions []struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(cleaned, &response); err != nil {
		t.Fatalf("unmarshal sanitized media response: %v", err)
	}
	if !response.OK || len(response.Sessions) != 1 {
		t.Fatalf("unexpected media response: %+v", response)
	}
	if response.Sessions[0].Title != "Now playing" || response.Sessions[0].Artist != "A\tB" {
		t.Fatalf("unexpected media metadata: %+v", response.Sessions[0])
	}
}

func TestGetAudioStateMarksMuteReadbackKnownOnlyWhenReturned(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		response   map[string]any
		muted      bool
		mutedKnown bool
	}{
		{name: "muted state returned", response: map[string]any{"sessionsKnown": true, "muted": true}, muted: true, mutedKnown: true},
		{name: "mute state omitted", response: map[string]any{"sessionsKnown": true}, mutedKnown: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			controller := NewMediaControllerWithRunner(func(context.Context, string, map[string]any) (map[string]any, error) {
				return testCase.response, nil
			})
			state, err := controller.GetAudioState(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if state.Muted != testCase.muted || state.MutedKnown != testCase.mutedKnown {
				t.Fatalf("mute readback = %+v, want muted=%t known=%t", state, testCase.muted, testCase.mutedKnown)
			}
		})
	}
}

func TestMediaSessionReadbackInitializesCoreAudioBeforeReadingMuteAndVolume(t *testing.T) {
	sessionsIndex := strings.Index(mediaScript, "'sessions' {")
	if sessionsIndex < 0 {
		t.Fatal("media script has no sessions action")
	}
	sessionsAction := mediaScript[sessionsIndex:]
	initializeIndex := strings.Index(sessionsAction, "Initialize-CoreAudio")
	stateReadIndex := strings.Index(sessionsAction, "if ($script:CoreAudioAvailable)")
	if initializeIndex < 0 || stateReadIndex < 0 || initializeIndex > stateReadIndex {
		t.Fatal("sessions action must initialize CoreAudio before reading audio state")
	}
}

func TestDesktopPowerShellScriptsParseOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell parser check")
	}
	for _, sourcePath := range []string{"scripts/media.ps1", "scripts/uia.ps1"} {
		t.Run(sourcePath, func(t *testing.T) {
			script := "$tokens = $null; $errors = $null; $source = [System.IO.File]::ReadAllText('" + sourcePath + "'); [void][System.Management.Automation.Language.Parser]::ParseInput($source, [ref]$tokens, [ref]$errors); if ($errors.Count -gt 0) { exit 1 }"
			command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("PowerShell script failed syntax parsing: %v (%d output bytes)", err, len(output))
			}
		})
	}
}

func TestLiveWindowsAudioReadback(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("LISA_LIVE_WINDOWS_TESTS") != "1" {
		t.Skip("set LISA_LIVE_WINDOWS_TESTS=1 on Windows to probe the default audio endpoint")
	}
	state, err := NewMediaController().GetAudioState(context.Background())
	if err != nil {
		t.Fatalf("live Windows audio readback failed (%T)", err)
	}
	if !state.VolumeKnown || !state.MutedKnown {
		t.Fatalf("live Windows endpoint state was incomplete: volumeKnown=%t muteKnown=%t", state.VolumeKnown, state.MutedKnown)
	}
	t.Logf("live Windows audio readback passed; volumeKnown=%t muteKnown=%t mediaSessionsKnown=%t", state.VolumeKnown, state.MutedKnown, state.Known)
}

func TestLiveWindowsUIAutomationReadback(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("LISA_LIVE_WINDOWS_TESTS") != "1" {
		t.Skip("set LISA_LIVE_WINDOWS_TESTS=1 on Windows to probe UI Automation")
	}
	windows, err := NewClient().ListWindows(context.Background())
	if err != nil {
		t.Fatalf("live Windows UI Automation readback failed (%T)", err)
	}
	if len(windows) == 0 {
		t.Skip("the current Windows session exposed no visible windows; live UI Automation verification is inconclusive")
	}
	t.Logf("live Windows UI Automation readback passed; visible window count=%d", len(windows))
}

func TestRunnerErrorSurfaces(t *testing.T) {
	runner := &fakeRunner{err: errors.New("powershell exploded")}
	client := NewClientWithRunner(runner)
	if _, err := client.Status(context.Background(), Outlook); err == nil {
		t.Fatal("expected runner error")
	}
}

func TestOutlookComposeRequiresIndependentSendVerification(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"outlook/compose": {"ok": true, "sent": true, "actionAttempted": true, "verified": false},
	}}
	err := NewClientWithRunner(runner).OutlookCompose(context.Background(), "person@example.com", "subject", "body")
	if !errors.Is(err, ErrUIActionOutcomeUnknown) {
		t.Fatalf("unverified Outlook send error = %v, want uncertain-outcome error", err)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "outlook/compose" {
		t.Fatalf("unexpected Outlook send calls: %v", runner.calls)
	}
}

func TestOutlookComposeAcceptsVerifiedSendEvidence(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"outlook/compose": {"ok": true, "sent": true, "actionAttempted": true, "verified": true},
	}}
	if err := NewClientWithRunner(runner).OutlookCompose(context.Background(), "person@example.com", "subject", "body"); err != nil {
		t.Fatalf("verified Outlook send should succeed: %v", err)
	}
}

func TestOutlookReplyRequiresIndependentSendVerification(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"outlook/reply": {"ok": true, "sent": true, "actionAttempted": true, "verified": false},
	}}
	err := NewClientWithRunner(runner).OutlookReply(context.Background(), "reply body")
	if !errors.Is(err, ErrUIActionOutcomeUnknown) {
		t.Fatalf("unverified Outlook reply error = %v, want uncertain-outcome error", err)
	}
}

func TestUnsupportedApp(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{})
	if _, err := client.call(context.Background(), App("teams"), "status", nil); err == nil {
		t.Fatal("expected unsupported app error")
	}
}

func TestMouseAndGridAutomationContracts(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/mouse_move":   {"ok": true, "x": float64(150), "y": float64(220)},
		"generic/mouse_click":  {"ok": true, "x": float64(150), "y": float64(220), "clicked": "middle"},
		"generic/mouse_drag":   {"ok": true, "x": float64(400), "y": float64(500)},
		"generic/mouse_scroll": {"ok": true, "scrolled": "left", "amount": float64(3)},
		"generic/mouse_grid": {
			"ok": true,
			"cells": []any{
				map[string]any{"number": float64(1), "x": float64(0), "y": float64(0), "width": float64(320), "height": float64(240)},
				map[string]any{"number": float64(2), "x": float64(320), "y": float64(0), "width": float64(320), "height": float64(240)},
			},
		},
		"generic/number_overlay":     {"ok": true, "count": float64(12)},
		"generic/mouse_grid_overlay": {"ok": true, "count": float64(9)},
	}}
	client := NewClientWithRunner(runner)

	pos, err := client.MouseMove(context.Background(), 50, -20, true)
	if err != nil || pos.X != 150 || pos.Y != 220 {
		t.Fatalf("relative mouse move = %+v, err=%v", pos, err)
	}
	if got := runner.params["generic/mouse_move"]["relative"]; got != true {
		t.Fatalf("relative parameter = %v", got)
	}
	pos, err = client.MouseClick(context.Background(), 150, 220, "middle", false)
	if err != nil || pos.X != 150 {
		t.Fatalf("middle click = %+v, err=%v", pos, err)
	}
	if err := client.MouseDrag(context.Background(), 100, 100, 400, 500); err != nil {
		t.Fatalf("drag: %v", err)
	}
	if err := client.MouseScroll(context.Background(), "left", 3); err != nil {
		t.Fatalf("horizontal scroll: %v", err)
	}
	cells, err := client.MouseGrid(context.Background(), 2, 2)
	if err != nil || len(cells) != 2 || cells[0].Number != 1 {
		t.Fatalf("mouse grid = %+v, err=%v", cells, err)
	}
	count, err := client.ShowNumberOverlay(context.Background(), "", 20)
	if err != nil || count != 12 {
		t.Fatalf("number overlay = %d, err=%v", count, err)
	}
	count, err = client.ShowMouseGridOverlay(context.Background(), 3, 3, 20)
	if err != nil || count != 9 {
		t.Fatalf("mouse grid overlay = %d, err=%v", count, err)
	}
}
