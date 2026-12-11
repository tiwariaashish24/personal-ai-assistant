package engine

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"lisa/internal/desktop"
)

func TestScreenGuidanceIntentRequiresContextForFollowUps(t *testing.T) {
	cases := []struct {
		input          string
		hasContext     bool
		wantMatched    bool
		wantReadSelect bool
	}{
		{"What is showing on my screen?", false, true, false},
		{"Which button should I click?", false, true, false},
		{"Where is the settings button?", false, true, false},
		{"Read selected text", false, true, true},
		{"What next?", false, false, false},
		{"What next?", true, true, false},
		{"Explain this", true, true, false},
		{"What time is it?", false, false, false},
	}
	for _, tc := range cases {
		question, readSelection, matched := screenGuidanceQuestion(tc.input, tc.hasContext)
		if matched != tc.wantMatched || readSelection != tc.wantReadSelect {
			t.Errorf("screenGuidanceQuestion(%q, %v) = (%q, %v, %v), want matched=%v selection=%v", tc.input, tc.hasContext, question, readSelection, matched, tc.wantMatched, tc.wantReadSelect)
		}
	}
}

func TestScreenGuidanceRedactsCredentialLinesAndMarksMemoryUntrusted(t *testing.T) {
	observed := desktop.WindowContext{
		Window:       desktop.WindowInfo{Title: "Form"},
		VisibleText:  "Name: Alice\nPassword: abc123\nProject: LISA",
		OCRText:      "Verification code 482190\nStatus: ready",
		SelectedText: "API_KEY=abcDEF1234567890",
		Elements:     []desktop.UIElement{{Index: 1, Name: "Password", ControlType: "Edit", X: 10, Y: 20, Width: 150, Height: 30}},
	}
	if !hasCredentialContent(observed) {
		t.Fatal("credential screen pattern was not detected")
	}
	redacted := redactCredentialLines(observed.VisibleText)
	if strings.Contains(redacted, "abc123") || !strings.Contains(redacted, "[REDACTED sensitive field]") || !strings.Contains(redacted, "Project: LISA") {
		t.Fatalf("credential text was not redacted by line: %q", redacted)
	}
	memory := ScreenGuidanceMemory{Task: "Complete form", Question: "Which button should I click?", Guidance: "Choose Submit.", UpdatedAt: time.Now()}
	content, err := screenContextForGuidance(observed, memory, "What next?", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"abc123", "482190", "abcDEF1234567890"} {
		if strings.Contains(content, secret) {
			t.Fatalf("screen payload contains credential data %q", secret)
		}
	}
	if !strings.Contains(content, "Complete form") || !strings.Contains(content, "Choose Submit.") {
		t.Fatalf("follow-up context was not included: %s", content)
	}
	memory.Snapshot = `{"visibleElements":[{"name":"Save"}]}`
	changed, err := screenContextForGuidance(observed, memory, "Tell me what changed on my screen", true)
	if err != nil || !strings.Contains(changed, "previousScreenContext") || !strings.Contains(changed, "Save") {
		t.Fatalf("screen comparison omitted the previous local context: %s err=%v", changed, err)
	}
	withoutHistory, err := screenContextForGuidance(observed, ScreenGuidanceMemory{}, "Tell me what changed on my screen", false)
	if err != nil || !strings.Contains(withoutHistory, "previousScreenContextAvailable") {
		t.Fatalf("missing screen history was not explicit: %s err=%v", withoutHistory, err)
	}
}

func TestScreenContentReadsAndHighlightsUseExternalDisclosureGate(t *testing.T) {
	for _, action := range []string{"screen_context", "guide_screen", "highlight_ui"} {
		if !isUIPrivateReadAction(action) {
			t.Errorf("%s must request external content approval", action)
		}
	}
	if isUIPrivateReadAction("clear_highlights") {
		t.Error("clearing an overlay should not disclose screen content")
	}
}

func TestScreenHighlightCommandUnquotesWindowAndTarget(t *testing.T) {
	input := `highlight "Save button" in "Editor - Untitled"`
	matches := reHighlightScreenElement.FindStringSubmatch(input)
	if len(matches) != 4 {
		t.Fatalf("highlight command did not parse: %#v", matches)
	}
	if got := unquoteScreenHighlightPart(matches[2]); got != "Save button" {
		t.Fatalf("target = %q", got)
	}
	if got := unquoteScreenHighlightPart(matches[3]); got != "Editor - Untitled" {
		t.Fatalf("window = %q", got)
	}
}

func TestScreenHighlightUsesFreshUniqueUIAutomationBounds(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("screen UI Automation is available on Windows only")
	}
	runner := &fakeDesktopRunner{responses: map[string]map[string]any{
		"system/active_window": {"ok": true, "window": map[string]any{"title": "Editor"}},
		"generic/find_ui": {"ok": true, "elements": []any{
			map[string]any{"index": float64(1), "name": "Save", "controlType": "Button", "x": float64(100), "y": float64(200), "width": float64(80), "height": float64(24)},
		}},
	}}
	assistant := newDesktopTestEngine(t, runner)
	assistant.SetScreenOverlayHandler(func(ScreenOverlayUpdate) {})
	result, err := assistant.showScreenHighlight(context.Background(), "Save button", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := result.Data.(map[string]any)
	emitted, _ := data["screenOverlay"].(ScreenOverlayUpdate)
	if !strings.Contains(result.Output, "LISA did not click it") || emitted.Action != "show" || emitted.Window != "Editor" || len(emitted.Elements) != 1 || emitted.Elements[0].Name != "Save" {
		t.Fatalf("verified highlight result = %+v, overlay = %+v", result, emitted)
	}
	if emitted.Elements[0].X != 100 || emitted.Elements[0].Width != 80 {
		t.Fatalf("overlay did not use fresh UIA bounds: %+v", emitted.Elements[0])
	}
}

func TestContextualClickRequiresConfirmationAndRevalidatesHighlightedElement(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("screen UI Automation is available on Windows only")
	}
	runner := &fakeDesktopRunner{responses: map[string]map[string]any{
		"system/active_window": {"ok": true, "window": map[string]any{"title": "Editor"}},
		"generic/find_ui": {"ok": true, "elements": []any{
			map[string]any{"index": float64(1), "name": "Save", "automationId": "save-button", "controlType": "Button", "x": float64(100), "y": float64(200), "width": float64(80), "height": float64(24)},
		}},
		"generic/click": {"ok": true, "clicked": "Save", "method": "InvokePattern", "verified": true},
	}}
	assistant := newDesktopTestEngine(t, runner)
	assistant.SetScreenOverlayHandler(func(ScreenOverlayUpdate) {})
	if _, err := assistant.showScreenHighlight(context.Background(), "Save button", "", 0); err != nil {
		t.Fatal(err)
	}
	result, handled, err := assistant.tryFastLocalCommand("click that button")
	if err != nil || !handled || result.Confirmation == "" {
		t.Fatalf("contextual click should request confirmation: result=%+v handled=%v err=%v", result, handled, err)
	}
	for _, call := range runner.calls {
		if call == "generic/click" {
			t.Fatal("contextual click ran before confirmation")
		}
	}
	confirmed, err := assistant.ExecuteConfirmed("click that button")
	if err != nil || !strings.Contains(confirmed.Output, "UI Automation accepted") {
		t.Fatalf("confirmed UIA click = %+v, err=%v", confirmed, err)
	}
	if confirmed.Data == nil {
		t.Fatal("confirmed click did not clear its stale visual highlight")
	}
	clickCount := 0
	for _, call := range runner.calls {
		if call == "generic/click" {
			clickCount++
		}
	}
	if clickCount != 1 {
		t.Fatalf("click count = %d, want exactly one verified click; calls=%v", clickCount, runner.calls)
	}
}
