package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"lisa/internal/desktop"
	"lisa/internal/mcpbridge"
)

type recordedRunner struct {
	calls []string
	fail  map[string]error
}

func (r *recordedRunner) Run(_ context.Context, app desktop.App, action string, params map[string]any) (map[string]any, error) {
	key := string(app) + "/" + action
	r.calls = append(r.calls, key)
	if err := r.fail[key]; err != nil {
		return nil, err
	}
	if action == "inspect_ui" {
		return map[string]any{"ok": true, "window": "Notepad", "controls": []any{}}, nil
	}
	if app == desktop.WhatsApp && action == "search" {
		contact, _ := params["contact"].(string)
		return map[string]any{"ok": true, "verified": true, "matched": contact}, nil
	}
	if app == desktop.WhatsApp && action == "open" {
		return map[string]any{"ok": true, "running": true, "visible": true}, nil
	}
	if app == desktop.WhatsApp && action == "status" {
		return map[string]any{"ok": true, "installed": true, "running": true, "visible": true, "ready": true, "state": "ready", "window": "WhatsApp"}, nil
	}
	if app == desktop.WhatsApp && action == "read" {
		contact, _ := params["contact"].(string)
		if contact == "" {
			contact = "Mom"
		}
		return map[string]any{"ok": true, "verified": true, "conversation": contact, "messages": []any{}}, nil
	}
	if app == desktop.WhatsApp && (action == "send" || action == "reply") {
		return map[string]any{"ok": true, "sent": true, "verified": true}, nil
	}
	if app == desktop.Generic && action == "type" {
		return map[string]any{"ok": true, "verified": true, "method": "send_input"}, nil
	}
	return map[string]any{"ok": true}, nil
}

func TestPlaywrightToolsRequireExternalPageDisclosureApproval(t *testing.T) {
	definition := chatTool{Type: "function", Function: chatToolFunction{
		Name: "browser_snapshot", Description: "Read the active browser page",
		Parameters: objectSchema(map[string]any{}),
	}}
	metadata := playwrightToolMetadata(definition)
	if metadata.Source != "playwright" || !metadata.Permission.ConfirmAtRegistry || !metadata.Permission.ExternalDisclosure {
		t.Fatalf("Playwright metadata does not gate external page disclosure: %+v", metadata.Permission)
	}
	if prompt := toolConfirmationPrompt(metadata); !strings.Contains(strings.ToLower(prompt), "share content") {
		t.Fatalf("browser confirmation does not explain page disclosure: %q", prompt)
	}

	assistant, _ := newTestEngine(t)
	if assistant.verifierForTool("browser_navigate") == nil || assistant.verifierForTool("browser_click") != nil {
		t.Fatal("Playwright verification should cover navigation only until other action readbacks exist")
	}
	if err := assistant.permissions.Set("browser_automation", "*", "allow"); err != nil {
		t.Fatal(err)
	}
	assistant.ai.provider = "gemini"
	decision, err := assistant.authorizeRegisteredTool(context.Background(), "summarize this browser page", metadata, json.RawMessage(`{}`))
	if err != nil || decision != "confirm" {
		t.Fatalf("remote browser disclosure decision = %q, %v", decision, err)
	}
	assistant.ai.provider = "ollama"
	decision, err = assistant.authorizeRegisteredTool(context.Background(), "summarize this browser page", metadata, json.RawMessage(`{}`))
	if err != nil || decision != "allow" {
		t.Fatalf("local browser disclosure decision = %q, %v", decision, err)
	}
}

func TestTerminalCommandIsNotAdvertisedToAIOrBuiltinMCP(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if _, ok := assistant.toolRegistry.Metadata("run_terminal_command"); ok {
		t.Fatal("arbitrary shell command was registered for agents")
	}
	for _, tool := range assistant.toolRegistry.SelectForInput("show system information", true) {
		if tool.Function.Name == "run_terminal_command" {
			t.Fatal("arbitrary shell command was selected for a system request")
		}
	}
	for _, tool := range selectAIToolsForInput("show system information") {
		if tool.Function.Name == "run_terminal_command" {
			t.Fatal("arbitrary shell command was advertised to the model")
		}
	}
	tools, err := assistant.mcpHub.ListTools(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "run_terminal_command" {
			t.Fatal("arbitrary shell command was advertised through built-in MCP")
		}
	}
}

func TestMCPBridgeDynamicDiscoveryAndExecution(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if assistant.mcpHub == nil {
		t.Fatal("expected built-in MCP hub to be initialized")
	}

	tools, err := assistant.mcpHub.ListTools(context.Background(), false)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) == 0 {
		t.Fatal("expected built-in MCP tools to be discovered")
	}
	hasMediaTool := false
	for _, tool := range tools {
		if tool.Name == "media_control" {
			hasMediaTool = true
			break
		}
	}
	if !hasMediaTool {
		t.Fatal("expected media_control to be registered in MCP tool catalog")
	}

	var observedTools int
	var observedNames []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		observedTools = len(req.Tools)
		for _, tool := range req.Tools {
			observedNames = append(observedNames, tool.Function.Name)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Done via MCP."}}]}`))
	}))
	defer server.Close()

	assistant.ai.endpoint = server.URL + "/v1/chat/completions"
	assistant.ai.model = "qwen2.5:3b"
	assistant.ai.configErr = nil

	out, err := assistant.ai.respond("play a song on Spotify", func(name string, args json.RawMessage) (string, error) {
		return assistant.runAITool("play a song on Spotify", name, args)
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if out != "Done via MCP." {
		t.Fatalf("unexpected AI response: %q", out)
	}
	if observedTools == 0 {
		t.Fatal("media intent received no tools")
	}
	if !slices.Contains(observedNames, "media_control") || slices.Contains(observedNames, "run_terminal_command") {
		t.Fatalf("MCP discovery did not filter by capability: %v", observedNames)
	}
}

func TestWhatsAppSearchWithoutMessageCallsUIAAndVerifies(t *testing.T) {
	runner := &recordedRunner{fail: map[string]error{}}
	assistant := newDesktopTestEngine(t, runner)

	for _, cmd := range []string{
		"search Mom on whatsapp",
		"open Rahul chat on whatsapp",
		"open whatsapp and search Priya",
		"open Ananya on whatsapp",
	} {
		res, err := assistant.Execute(cmd)
		if err != nil {
			t.Fatalf("Execute(%q): %v", cmd, err)
		}
		if !strings.Contains(strings.ToLower(res.Output), "whatsapp chat") {
			t.Fatalf("Execute(%q) output = %q; want verified WhatsApp chat confirmation", cmd, res.Output)
		}
	}

	searchCount := 0
	for _, c := range runner.calls {
		if c == "whatsapp/search" {
			searchCount++
		}
	}
	if searchCount != 4 {
		t.Fatalf("whatsapp/search calls = %d, want 4 (%v)", searchCount, runner.calls)
	}

	runner.fail["whatsapp/search"] = errors.New("chat row not found")
	if _, err := assistant.Execute("search MissingPerson on whatsapp"); err == nil {
		t.Fatal("expected error when WhatsApp search verification fails")
	}
}

func TestMultiStepCommandSplittingAndLiteralQuotes(t *testing.T) {
	runner := &recordedRunner{fail: map[string]error{}}
	assistant := newDesktopTestEngine(t, runner)
	launched := []string{}
	assistant.launch = func(app string, _ ...string) error {
		launched = append(launched, app)
		return nil
	}

	// Sequential compound imperative without requiring "and then"
	res, err := assistant.Execute("open notepad and type hello world")
	if err != nil {
		t.Fatalf("Execute multi-step: %v", err)
	}
	if !strings.Contains(res.Output, "Typed text and verified") {
		t.Fatalf("unexpected multi-step output: %q", res.Output)
	}
	foundType := false
	for _, c := range runner.calls {
		if c == "generic/type" {
			foundType = true
		}
	}
	if len(launched) == 0 || !foundType {
		t.Fatalf("expected launch + generic/type; launched=%v calls=%v", launched, runner.calls)
	}

	// Non-imperative "and" inside literal text must NOT split
	parts := splitMultiStepCommands("type apples and oranges")
	if len(parts) != 1 || parts[0] != "type apples and oranges" {
		t.Fatalf("unexpected split for literal text: %#v", parts)
	}

	// Coherent browser+youtube command must NOT split prematurely
	var openedURL string
	assistant.openURL = func(target string) error {
		openedURL = target
		return nil
	}
	res, handled, err := assistant.tryFastLocalCommand("open youtube in chrome and play blinding lights")
	if err != nil || !handled || openedURL == "" && !strings.Contains(strings.ToLower(res.Output), "chrome") {
		t.Fatalf("unexpected coherent browser play: res=%+v handled=%v err=%v url=%q", res, handled, err, openedURL)
	}
}

func TestMediaPlaybackGSMTCDuckingAndDuplicatePrevention(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var opened []string
	assistant.launch = func(string, ...string) error { return nil }
	assistant.openURL = func(u string) error {
		opened = append(opened, u)
		return nil
	}

	var mediaActions []string
	playingStatus := "Playing"
	currentVol := float64(80)
	assistant.mediaCtrl = desktop.NewMediaControllerWithRunner(func(_ context.Context, action string, params map[string]any) (map[string]any, error) {
		mediaActions = append(mediaActions, action)
		switch action {
		case "sessions":
			return map[string]any{
				"ok":     true,
				"volume": currentVol,
				"muted":  false,
				"sessions": []any{
					map[string]any{
						"appId":  "Chrome",
						"status": playingStatus,
						"title":  "Blinding Lights",
						"artist": "The Weeknd",
					},
				},
			}, nil
		case "volume_get":
			return map[string]any{"ok": true, "volume": currentVol, "muted": false}, nil
		case "volume_set":
			if pct, ok := params["level"].(int); ok {
				currentVol = float64(pct)
			}
			return map[string]any{"ok": true, "volume": currentVol}, nil
		case "pause_others":
			return map[string]any{"ok": true, "paused": 1}, nil
		case "gsmtc_control":
			op, _ := params["op"].(string)
			if op == "pause" || op == "stop" {
				playingStatus = "Paused"
			} else if op == "play" || op == "resume" {
				playingStatus = "Playing"
			}
			return map[string]any{
				"ok": true,
				"session": map[string]any{
					"appId":  "Chrome",
					"status": playingStatus,
					"title":  "Blinding Lights",
					"artist": "The Weeknd",
				},
			}, nil
		default:
			return map[string]any{"ok": true}, nil
		}
	})

	// Play pauses other sessions to prevent overlapping playback
	res, err := assistant.Execute("play blinding lights on youtube")
	if err != nil {
		t.Fatalf("Execute play: %v", err)
	}
	if len(opened) != 1 {
		t.Fatalf("opened URLs = %v, want 1", opened)
	}
	pausedOther := false
	for _, a := range mediaActions {
		if a == "pause_others" {
			pausedOther = true
		}
	}
	if !pausedOther {
		t.Fatalf("expected pause_others to prevent simultaneous playback; actions=%v", mediaActions)
	}

	// Duplicate rapid request within 4s while playing should NOT re-open URL
	resDup, err := assistant.Execute("play blinding lights on youtube")
	if err != nil {
		t.Fatalf("Execute duplicate play: %v", err)
	}
	if !strings.Contains(resDup.Output, "Already playing") || len(opened) != 1 {
		t.Fatalf("expected duplicate suppression; out=%q opened=%v", resDup.Output, opened)
	}

	// Volume duck + restore via media commands (80 -> 80/4 = 20, then restored to 80)
	if _, err := assistant.Execute("media duck"); err != nil {
		t.Fatalf("media duck: %v", err)
	}
	if int(currentVol) != 20 {
		t.Fatalf("expected ducked volume 20 (80/4), got %v", currentVol)
	}
	if _, err := assistant.Execute("media restore"); err != nil {
		t.Fatalf("media restore: %v", err)
	}
	if int(currentVol) != 80 {
		t.Fatalf("expected restored volume 80, got %v", currentVol)
	}

	// Playback controls (English & Hinglish)
	if out, err := assistant.Execute("pause music"); err != nil || !strings.Contains(strings.ToLower(out.Output), "paused") {
		t.Fatalf("pause music failed: out=%q err=%v", out.Output, err)
	}
	if out, err := assistant.Execute("agla gaana"); err != nil || !strings.Contains(strings.ToLower(out.Output), "next") {
		t.Fatalf("agla gaana failed: out=%q err=%v", out.Output, err)
	}
	_ = res
}

func TestBrowserMediaOutcomeNeverRetriesUncertainActionThroughAnotherPlayer(t *testing.T) {
	if output, handled, err := browserMediaCommandOutcome("pause", mcpbridge.BrowserMediaResult{}, mcpbridge.ErrNoBrowserMediaSession); err != nil || handled || output != "" {
		t.Fatalf("missing browser session should allow native routing: output=%q handled=%t err=%v", output, handled, err)
	}
	if output, handled, err := browserMediaCommandOutcome("pause", mcpbridge.BrowserMediaResult{ActionAttempted: false}, nil); err != nil || handled || output != "" {
		t.Fatalf("no media element should allow native routing: output=%q handled=%t err=%v", output, handled, err)
	}
	uncertain := errors.New("browser evaluation transport failed")
	if output, handled, err := browserMediaCommandOutcome("pause", mcpbridge.BrowserMediaResult{}, uncertain); err == nil || !handled || output != "" || !strings.Contains(err.Error(), "not retried") {
		t.Fatalf("uncertain browser outcome must stop routing: output=%q handled=%t err=%v", output, handled, err)
	}
	if output, handled, err := browserMediaCommandOutcome("pause", mcpbridge.BrowserMediaResult{ActionAttempted: true}, nil); err != nil || !handled || !strings.Contains(output, "unverified") {
		t.Fatalf("dispatched unverified browser action = output:%q handled:%t err:%v", output, handled, err)
	}
	if output, handled, err := browserMediaCommandOutcome("pause", mcpbridge.BrowserMediaResult{ActionAttempted: true, Verified: true}, nil); err != nil || !handled || !strings.Contains(output, "paused") {
		t.Fatalf("verified browser action = output:%q handled:%t err:%v", output, handled, err)
	}
}

func TestWindowsMediaOutcomeDoesNotRetryAmbiguousCommand(t *testing.T) {
	uncertain := errors.New("PowerShell operation outcome unknown")
	if output, err := windowsMediaCommandOutcome("toggle", desktop.MediaSession{}, false, uncertain); err == nil || output != "" || !strings.Contains(err.Error(), "not retried") {
		t.Fatalf("uncertain Windows media outcome must stop routing: output=%q err=%v", output, err)
	}
	if output, err := windowsMediaCommandOutcome("pause", desktop.MediaSession{}, true, nil); err != nil || !strings.Contains(output, "state may be unavailable") {
		t.Fatalf("dispatched fallback result = output:%q err:%v", output, err)
	}
}

func TestMediaStatusDegradesToUnknownWhenSessionDetectionFails(t *testing.T) {
	assistant, _ := newTestEngine(t)
	assistant.mediaCtrl = desktop.NewMediaControllerWithRunner(func(_ context.Context, action string, _ map[string]any) (map[string]any, error) {
		if action == "sessions" {
			return nil, errors.New("PowerShell WinRT session query failed")
		}
		return nil, errors.New("unexpected media action")
	})
	result, err := assistant.mediaCommand(context.Background(), []string{"status"})
	if err != nil {
		t.Fatalf("media status should degrade gracefully: %v", err)
	}
	if !strings.Contains(result.Output, "Media status unknown") {
		t.Fatalf("media status output = %q", result.Output)
	}
	data, ok := result.Data.(map[string]any)
	if !ok {
		t.Fatalf("media status data = %#v", result.Data)
	}
	audio, ok := data["audio"].(desktop.AudioState)
	if !ok || audio.Known || audio.Error == "" {
		t.Fatalf("audio status = %#v", data["audio"])
	}
}

func TestNaturalVoiceCleanupAndWhatsAppHinglish(t *testing.T) {
	runner := &recordedRunner{fail: map[string]error{}}
	assistant := newDesktopTestEngine(t, runner)
	launched := []string{}
	assistant.launch = func(app string, _ ...string) error {
		launched = append(launched, app)
		return nil
	}

	if got := cleanVoiceCommand("Hey Lisa, can you please open whats app please?"); got != "open whatsapp" {
		t.Fatalf("cleanVoiceCommand = %q, want %q", got, "open whatsapp")
	}

	// Previously failed with: unknown whatsapp action "kolo"
	out, err := assistant.Execute("whatsapp kolo")
	if err != nil {
		t.Fatalf("Execute(\"whatsapp kolo\"): %v", err)
	}
	if !strings.Contains(strings.ToLower(out.Output), "ready") {
		t.Fatalf("unexpected output: %q", out.Output)
	}

	// Polite wrapper around fast command must resolve without hitting slow Ollama
	if _, handled, err := assistant.tryFastLocalCommand("can you please open notepad please"); err != nil || !handled {
		t.Fatalf("expected fast handling for polite open notepad; handled=%v err=%v", handled, err)
	}
	if len(launched) == 0 {
		t.Fatal("expected notepad launch")
	}

	// Compound WhatsApp search + follow-up "send a message" must not fail on step 2
	compoundOut, err := assistant.Execute("search Rahul on whatsapp and send a message")
	if err != nil {
		t.Fatalf("Execute(\"search Rahul on whatsapp and send a message\"): %v", err)
	}
	if !strings.Contains(compoundOut.Output, "Opened WhatsApp chat for Rahul") || !strings.Contains(compoundOut.Output, "What message") {
		t.Fatalf("unexpected compound output: %q", compoundOut.Output)
	}

	compoundSendOut, err := assistant.Execute("search Rahul on whatsapp and send a message saying see you soon")
	if err != nil {
		t.Fatalf("Execute(\"search Rahul on whatsapp and send a message saying see you soon\"): %v", err)
	}
	if !strings.Contains(compoundSendOut.Confirmation, "Send this WhatsApp message to Rahul") {
		t.Fatalf("expected confirmation prompt for compound send, got Output=%q Confirmation=%q", compoundSendOut.Output, compoundSendOut.Confirmation)
	}
	confirmedSendOut, err := assistant.ExecuteConfirmed("search Rahul on whatsapp and send a message saying see you soon")
	if err != nil {
		t.Fatalf("ExecuteConfirmed compound send: %v", err)
	}
	if !strings.Contains(confirmedSendOut.Output, "Sent and verified WhatsApp message to Rahul") {
		t.Fatalf("unexpected confirmed send output: %q", confirmedSendOut.Output)
	}
}
