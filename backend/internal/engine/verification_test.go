package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"lisa/internal/desktop"
	"lisa/internal/permissions"
)

func TestFileVerificationChecksPostconditionsWithoutPersistingContents(t *testing.T) {
	assistant, root := newTestEngine(t)
	createdPath := filepath.Join(root, "created.txt")
	if err := os.WriteFile(createdPath, []byte("private file text"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := assistant.verifyCreatedFile(context.Background(), "", json.RawMessage(`{"file":"created.txt"}`), "")
	if err != nil || created.Status != "verified" || created.Method != "workspace_file_stat" {
		t.Fatalf("created-file evidence = %+v, err=%v", created, err)
	}

	appendPath := filepath.Join(root, "append.txt")
	if err := os.WriteFile(appendPath, []byte("prefix tail"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := assistant.permissions.Set("read_file", root, permissions.Allow); err != nil {
		t.Fatal(err)
	}
	arguments := json.RawMessage(`{"file":"append.txt","text":" tail"}`)
	appended, err := assistant.verifyAppendedFile(context.Background(), "", arguments, "")
	if err != nil || appended.Status != "verified" || appended.Method != "authorized_file_tail" {
		t.Fatalf("append evidence = %+v, err=%v", appended, err)
	}
	if appended.Summary == "" || strings.Contains(appended.Summary, "prefix tail") || strings.Contains(appended.Summary, " tail") {
		t.Fatalf("append evidence unexpectedly contains file content: %+v", appended)
	}
	if err := os.WriteFile(appendPath, []byte("prefix changed"), 0600); err != nil {
		t.Fatal(err)
	}
	failed, err := assistant.verifyAppendedFile(context.Background(), "", arguments, "")
	if err != nil || failed.Status != "failed" {
		t.Fatalf("mismatched append evidence = %+v, err=%v", failed, err)
	}
}

func TestUIAutomationVerifierSeparatesObservationFromActionAcceptance(t *testing.T) {
	assistant := &Engine{}
	tests := []struct {
		name      string
		arguments string
		output    string
		want      string
	}{
		{name: "read observation", arguments: `{"action":"read_visible_text"}`, output: "[UNTRUSTED_APPLICATION_CONTENT]private text", want: "observed"},
		{name: "verified typed value", arguments: `{"action":"type","text":"hello"}`, output: "Typed 5 characters; the target value was verified.", want: "verified"},
		{name: "unverified typed value", arguments: `{"action":"type","text":"hello"}`, output: "Text input was dispatched, but the target value could not be verified. Inspect the window before retrying.", want: "unverified"},
		{name: "UIA selection readback", arguments: `{"action":"select"}`, output: "Selected option #2.", want: "verified"},
		{name: "click accepted without app state", arguments: `{"action":"click"}`, output: "Clicked Save using UIA; UI Automation accepted the action.", want: "accepted"},
		{name: "unsupported postcondition", arguments: `{"action":"custom_action"}`, output: "Done.", want: "unverified"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := assistant.verifyUIAutomation(context.Background(), "", json.RawMessage(testCase.arguments), testCase.output)
			if err != nil || result.Status != testCase.want {
				t.Fatalf("UI verification = %+v, err=%v, want status %q", result, err, testCase.want)
			}
			if strings.Contains(result.Summary, "private text") || strings.Contains(result.Summary, "Save") {
				t.Fatalf("verification summary retained UI content: %q", result.Summary)
			}
		})
	}
}

func TestAcceptedUIActionIsNotConsideredPlanCompletion(t *testing.T) {
	if code := agentVerificationFailureCode("accepted"); code != "verification_incomplete" {
		t.Fatalf("accepted UI action error code = %q, want verification_incomplete", code)
	}
}

func TestAdvancedFileVerifierChecksMoveAndCopyWithoutRetainingContent(t *testing.T) {
	assistant, root := newTestEngine(t)
	source := filepath.Join(root, "source.txt")
	destination := filepath.Join(root, "copy.txt")
	content := "private source contents"
	if err := os.WriteFile(source, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	copyArgs := json.RawMessage(`{"action":"copy","source":"source.txt","destination":"copy.txt"}`)
	verifiedCopy, err := assistant.verifyAdvancedFileOperation(context.Background(), "", copyArgs, "Copied source.txt to copy.txt.")
	if err != nil || verifiedCopy.Status != "verified" || strings.Contains(verifiedCopy.Summary, content) {
		t.Fatalf("copy evidence = %+v, err=%v", verifiedCopy, err)
	}
	if err := os.WriteFile(destination, []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	failedCopy, err := assistant.verifyAdvancedFileOperation(context.Background(), "", copyArgs, "Copied source.txt to copy.txt.")
	if err != nil || failedCopy.Status != "failed" {
		t.Fatalf("mismatched copy evidence = %+v, err=%v", failedCopy, err)
	}

	movedDestination := filepath.Join(root, "move-destination.txt")
	if err := os.WriteFile(movedDestination, []byte("moved"), 0600); err != nil {
		t.Fatal(err)
	}
	moveArgs := json.RawMessage(`{"action":"move","source":"move-source.txt","destination":"move-destination.txt"}`)
	verifiedMove, err := assistant.verifyAdvancedFileOperation(context.Background(), "", moveArgs, "Moved source.")
	if err != nil || verifiedMove.Status != "verified" {
		t.Fatalf("move evidence = %+v, err=%v", verifiedMove, err)
	}
}

func TestProviderReceiptMeansAcceptedNotDelivered(t *testing.T) {
	verify := providerReceiptVerifier("Sent WhatsApp message ", " to ", "whatsapp_cloud_api")
	result, err := verify(context.Background(), "", nil, "Sent WhatsApp message wamid.123 to +15551234567.")
	if err != nil || result.Status != "accepted" || result.Method != "whatsapp_cloud_api" {
		t.Fatalf("receipt evidence = %+v, err=%v", result, err)
	}
	if len(result.Postconditions) != 2 || result.Postconditions[1].Name != "delivery" || result.Postconditions[1].Status != "unknown" {
		t.Fatalf("provider delivery was incorrectly implied: %+v", result.Postconditions)
	}
}

func TestOutlookDesktopSendRequiresAdapterSentItemsEvidence(t *testing.T) {
	verifier := (&Engine{}).verifierForTool("outlook_desktop")
	if verifier == nil {
		t.Fatal("outlook_desktop has no execution verifier")
	}
	composeArgs := json.RawMessage(`{"action":"compose","to":"person@example.com","subject":"Quarterly report"}`)
	verified, err := verifier(context.Background(), "", composeArgs, "Sent Outlook email to person@example.com.")
	if err != nil || verified.Status != "verified" || verified.Method != "outlook_object_model_sent_items" {
		t.Fatalf("Outlook compose verification = %+v, err=%v", verified, err)
	}
	wrongReceipt, err := verifier(context.Background(), "", composeArgs, "Sent Outlook email to other@example.com.")
	if err != nil || wrongReceipt.Status != "unverified" {
		t.Fatalf("mismatched Outlook receipt = %+v, err=%v", wrongReceipt, err)
	}
	reply, err := verifier(context.Background(), "", json.RawMessage(`{"action":"reply","message":"Thanks"}`), "Sent Outlook reply.")
	if err != nil || reply.Status != "verified" || reply.Postconditions[0].Name != "new_reply_in_conversation" {
		t.Fatalf("Outlook reply verification = %+v, err=%v", reply, err)
	}
	read, err := verifier(context.Background(), "", json.RawMessage(`{"action":"read"}`), "No visible messages were found.")
	if err != nil || read.Status != "observed" {
		t.Fatalf("Outlook read observation = %+v, err=%v", read, err)
	}
}

func TestBrowserNavigationRequiresExactURLReadback(t *testing.T) {
	matching := browserNavigationVerification("https://EXAMPLE.com:443", "https://example.com/")
	if matching.Status != "verified" || matching.Method != "playwright_current_url" {
		t.Fatalf("matching navigation evidence = %+v", matching)
	}
	for _, observed := range []string{
		"https://example.com/different",
		"https://example.com/?other=private",
		"file:///C:/private.txt",
		"not a URL",
	} {
		result := browserNavigationVerification("https://example.com/", observed)
		if result.Status != "unverified" || strings.Contains(result.Summary, observed) {
			t.Fatalf("mismatched navigation was not safely left unverified: %+v", result)
		}
	}
}

func TestMediaVerifierChecksTargetedSessionState(t *testing.T) {
	assistant, _ := newTestEngine(t)
	sessionStatus := "Playing"
	assistant.mediaCtrl = desktop.NewMediaControllerWithRunner(func(context.Context, string, map[string]any) (map[string]any, error) {
		return map[string]any{
			"sessionsKnown": true,
			"sessions":      []any{map[string]any{"appId": "Spotify", "status": sessionStatus, "title": "Known Song", "artist": "Known Artist"}},
		}, nil
	})
	args := json.RawMessage(`{"action":"play_song","query":"Known Song","platform":"spotify"}`)
	verified, err := assistant.verifyMediaControl(context.Background(), "", args, "")
	if err != nil || verified.Status != "verified" || verified.Method != "windows_media_session" {
		t.Fatalf("playing media evidence = %+v, err=%v", verified, err)
	}
	sessionStatus = "Paused"
	failed, err := assistant.verifyMediaControl(context.Background(), "", args, "")
	if err != nil || failed.Status != "failed" {
		t.Fatalf("paused media evidence = %+v, err=%v", failed, err)
	}
}

func TestDeviceControlVerifierMapsToReadbackVerifier(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if assistant.verifierForTool("device_control") == nil {
		t.Fatal("device_control has no postcondition verifier")
	}
}

func TestDeviceVolumeVerificationRequiresMatchingReadback(t *testing.T) {
	tests := []struct {
		name   string
		action string
		output string
		state  desktop.AudioState
		want   string
	}{
		{name: "volume match", action: "set_volume", output: "Set volume to 40%.", state: desktop.AudioState{Volume: 40, VolumeKnown: true}, want: "verified"},
		{name: "volume mismatch", action: "set_volume", output: "Set volume to 40%.", state: desktop.AudioState{Volume: 41, VolumeKnown: true}, want: "failed"},
		{name: "volume result missing", action: "volume_up", output: "Increased volume.", state: desktop.AudioState{Volume: 40, VolumeKnown: true}, want: "unverified"},
		{name: "mute match", action: "volume_mute", output: "Muted audio.", state: desktop.AudioState{Muted: true, MutedKnown: true}, want: "verified"},
		{name: "mute unavailable", action: "volume_mute", output: "Muted audio.", state: desktop.AudioState{Muted: true}, want: "unverified"},
		{name: "unmute mismatch", action: "volume_unmute", output: "Unmuted audio.", state: desktop.AudioState{Muted: true, MutedKnown: true}, want: "failed"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := verifyDeviceVolumeState(testCase.action, testCase.output, testCase.state)
			if result.Status != testCase.want {
				t.Fatalf("volume verification = %+v, want %s", result, testCase.want)
			}
		})
	}
}

func TestDeviceBrightnessVerificationParsesBothActionOutputs(t *testing.T) {
	for _, output := range []string{"Brightness set to 65%.", "Set brightness to 65%."} {
		if result := verifyDeviceBrightnessState(output, []int{65}); result.Status != "verified" {
			t.Errorf("matching brightness output %q = %+v", output, result)
		}
		if result := verifyDeviceBrightnessState(output, []int{64}); result.Status != "failed" {
			t.Errorf("mismatching brightness output %q = %+v", output, result)
		}
	}
	for _, output := range []string{"Brightness changed.", "Set brightness to one hundred."} {
		if result := verifyDeviceBrightnessState(output, []int{65}); result.Status != "unverified" {
			t.Errorf("invalid brightness output %q = %+v", output, result)
		}
	}
	if result := verifyDeviceBrightnessState("Set brightness to 65%.", []int{65, 64}); result.Status != "failed" {
		t.Fatalf("mixed multi-monitor readback = %+v", result)
	}
}

func TestScreenshotVerificationChecksOnlyExpectedPNGSignature(t *testing.T) {
	home := t.TempDir()
	pictures := filepath.Join(home, "Pictures")
	if err := os.Mkdir(pictures, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(pictures, "lisa-screenshot-123.png")
	args := "Saved screenshot to " + target
	if result := verifyScreenshotFile(args, home); result.Status != "failed" {
		t.Fatalf("missing screenshot should fail verification: %+v", result)
	}
	if err := os.WriteFile(target, []byte{137, 80, 78, 71, 13, 10, 26, 10}, 0600); err != nil {
		t.Fatal(err)
	}
	if result := verifyScreenshotFile(args, home); result.Status != "verified" || strings.Contains(result.Summary, target) {
		t.Fatalf("valid screenshot evidence = %+v", result)
	}
	outside := filepath.Join(t.TempDir(), "lisa-screenshot-456.png")
	if result := verifyScreenshotFile("Saved screenshot to "+outside, home); result.Status != "unverified" {
		t.Fatalf("outside screenshot path should remain unverified: %+v", result)
	}
}

func TestCancelledDeviceActionDoesNotDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runDeviceControlContext(ctx, "brightness_up", ""); err != context.Canceled {
		t.Fatalf("cancelled device action error = %v, want context.Canceled", err)
	}
}

func TestApplicationWindowVerificationUsesObservedNativeState(t *testing.T) {
	tests := []struct {
		name    string
		action  string
		window  desktop.WindowInfo
		present bool
		status  string
	}{
		{name: "launch visible", action: "launch", window: desktop.WindowInfo{Process: "Code", Title: "Project - Visual Studio Code"}, present: true, status: "verified"},
		{name: "missing launch", action: "launch", status: "failed"},
		{name: "minimize", action: "minimize", window: desktop.WindowInfo{Process: "notepad", Minimized: true}, present: true, status: "verified"},
		{name: "maximize", action: "maximize", window: desktop.WindowInfo{Process: "notepad", Maximized: true}, present: true, status: "verified"},
		{name: "maximize contradicted", action: "maximize", window: desktop.WindowInfo{Process: "notepad", Foreground: true}, present: true, status: "failed"},
		{name: "restore without foreground", action: "restore", window: desktop.WindowInfo{Process: "notepad", Foreground: false, Minimized: false}, present: true, status: "verified"},
		{name: "restore still minimized", action: "restore", window: desktop.WindowInfo{Process: "notepad", Minimized: true}, present: true, status: "failed"},
		{name: "focus requires foreground", action: "focus", window: desktop.WindowInfo{Process: "notepad", Foreground: false}, present: true, status: "failed"},
		{name: "focus foreground", action: "focus", window: desktop.WindowInfo{Process: "notepad", Foreground: true}, present: true, status: "verified"},
		{name: "close absent", action: "close", status: "verified"},
		{name: "close remains", action: "close", window: desktop.WindowInfo{Process: "notepad"}, present: true, status: "failed"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var windows []desktop.WindowInfo
			if testCase.present {
				windows = []desktop.WindowInfo{testCase.window}
			}
			result := verifyApplicationWindowState(testCase.action, []string{"notepad", "Code"}, windows)
			if result.Status != testCase.status {
				t.Fatalf("window verification = %+v, want status %q", result, testCase.status)
			}
		})
	}
}

func TestVerificationNormalizationBoundsAndSanitizesFields(t *testing.T) {
	result := normalizeToolVerification(ToolVerificationResult{
		Status: "invalid-status", Method: strings.Repeat("m", 200), Summary: strings.Repeat("s", 500),
		Postconditions: []VerificationCheck{{Name: "expected", Status: "surprise", Method: "test", Detail: strings.Repeat("d", 200)}},
	}, nil)
	if result.Status != "unverified" || len(result.Method) > 80 || len(result.Summary) > 240 || len(result.Postconditions) != 1 || result.Postconditions[0].Status != "unknown" || len(result.Postconditions[0].Detail) > 120 {
		t.Fatalf("verification was not normalized: %+v", result)
	}
}

func TestBoundedTextDoesNotSplitUTF8Characters(t *testing.T) {
	value := boundedText("नमस्ते world", 6)
	if len(value) > 6 || !utf8.ValidString(value) || !strings.HasSuffix(value, "…") {
		t.Fatalf("bounded text = %q, bytes=%d, valid UTF-8=%t", value, len(value), utf8.ValidString(value))
	}
}
