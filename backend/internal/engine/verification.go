package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"lisa/internal/desktop"
	"lisa/internal/integrations"
)

func (e *Engine) verifierForTool(name string) ToolVerifier {
	switch name {
	case "create_file":
		return e.verifyCreatedFile
	case "create_react_project":
		return e.verifyCreatedReactProject
	case "open_app", "manage_applications":
		return e.verifyApplicationManagement
	case "create_directory":
		return e.verifyCreatedDirectory
	case "append_file":
		return e.verifyAppendedFile
	case "manage_files_advanced":
		return e.verifyAdvancedFileOperation
	case "send_whatsapp":
		return providerReceiptVerifier("Sent WhatsApp message ", " to ", "whatsapp_cloud_api")
	case "send_sms":
		return providerReceiptVerifier("Sent SMS ", " to ", "twilio_api")
	case "send_gmail", "reply_gmail", "forward_gmail", "archive_gmail", "trash_gmail":
		return e.verifyGmailAction
	case "whatsapp_desktop":
		return e.verifyWhatsAppDesktopSend
	case "outlook_desktop":
		return e.verifyOutlookDesktopAction
	case "ui_automate":
		return e.verifyUIAutomation
	case "media_control":
		return e.verifyMediaControl
	case "browser_navigate":
		return e.verifyBrowserNavigation
	case "device_control":
		return e.verifyDeviceControl
	default:
		return nil
	}
}

func (e *Engine) verifyUIAutomation(ctx context.Context, _ string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("windows_ui_automation", "The UI action could not be identified for verification."), nil
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	output = strings.TrimSpace(output)
	if output == "" {
		return unverifiedResult("windows_ui_automation", "Windows UI Automation returned no result evidence."), nil
	}
	switch action {
	case "inspect_ui", "find_ui", "read_visible_text", "ocr", "clipboard_get", "list_windows", "active_window", "screen_context", "guide_screen":
		return ToolVerificationResult{
			Status: "observed", Method: "windows_ui_automation", Summary: "Windows returned the requested bounded screen or application observation.",
			Postconditions: []VerificationCheck{{Name: "requested_observation_returned", Status: "passed", Method: "windows_ui_automation"}},
		}, nil
	case "type":
		if args.Text != "" && output == fmt.Sprintf("Typed %d characters; the target value was verified.", len(args.Text)) {
			return verifiedResult("windows_uia_value_readback", "UI Automation read back the requested value from the target element.", "target_value_matches"), nil
		}
		return unverifiedResult("windows_uia_value_readback", "The target element did not provide matching value readback after typing."), nil
	case "select":
		if strings.HasPrefix(output, "Selected ") {
			return verifiedResult("windows_uia_selection_readback", "UI Automation reported the selected option after the selection action.", "selected_option_matches"), nil
		}
		return unverifiedResult("windows_uia_selection_readback", "The application did not expose a verifiable selected option."), nil
	case "clipboard_set":
		if e == nil || e.desktop == nil {
			return unverifiedResult("windows_clipboard_readback", "Clipboard readback is unavailable after the write."), nil
		}
		if ctx == nil {
			ctx = context.Background()
		}
		actual, err := e.desktop.ClipboardGet(ctx)
		if err != nil {
			return unverifiedResult("windows_clipboard_readback", "Windows clipboard content could not be read back after the write."), nil
		}
		if actual != args.Text {
			return failedVerification("windows_clipboard_readback", "Windows clipboard content differs from the requested value.", "clipboard_value_matches"), nil
		}
		return verifiedResult("windows_clipboard_readback", "Windows clipboard readback matches the requested value.", "clipboard_value_matches"), nil
	case "click":
		if strings.Contains(output, "UI Automation accepted the action.") {
			return acceptedUIAction("The UI Automation click was dispatched; the resulting application state was not checked."), nil
		}
		return unverifiedResult("windows_ui_automation", "The click result does not establish that the intended application state changed."), nil
	case "scroll":
		if strings.Contains(output, "position change verified") {
			return verifiedResult("windows_uia_scroll_readback", "Windows UI Automation confirmed the scroll position changed.", "scroll_position_changed"), nil
		}
		return acceptedUIAction("Windows accepted the scroll action, but the application did not expose a verifiable scroll position."), nil
	case "highlight_ui", "clear_highlights", "number_overlay", "mouse_grid_overlay", "press_keys", "mouse_move", "mouse_click", "mouse_drag", "mouse_scroll", "select_text":
		return acceptedUIAction("Windows accepted the UI action, but its resulting application state was not independently checked."), nil
	default:
		return unverifiedResult("windows_ui_automation", "No postcondition verifier is registered for this UI action."), nil
	}
}

func acceptedUIAction(summary string) ToolVerificationResult {
	return ToolVerificationResult{
		Status: "accepted", Method: "windows_ui_automation", Summary: summary,
		Postconditions: []VerificationCheck{{Name: "action_dispatched", Status: "passed", Method: "windows_ui_automation"}, {Name: "resulting_state", Status: "unknown", Method: "windows_ui_automation"}},
	}
}

func (e *Engine) verifyCreatedReactProject(ctx context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		ProjectName string `json:"project_name"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.ProjectName) == "" {
		return unverifiedResult("workspace_project_manifest", "The project name was unavailable for scaffold verification."), nil
	}
	name, err := normalizeReactProjectName(args.ProjectName)
	if err != nil {
		return unverifiedResult("workspace_project_manifest", "The project name could not be safely resolved for scaffold verification."), nil
	}
	projectPath := filepath.Join(e.root, name)
	if !withinRoot(e.root, projectPath) {
		return failedVerification("workspace_project_manifest", "The project path is outside the authorized workspace.", "project_within_workspace"), nil
	}
	info, err := os.Lstat(projectPath)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return failedVerification("workspace_project_manifest", "The expected project directory is not present as a regular workspace directory.", "project_directory_exists"), nil
	}
	for _, relative := range []string{"package.json", "index.html", filepath.Join("src", "main.jsx"), filepath.Join("src", "App.jsx"), filepath.Join("src", "index.css")} {
		if err := ctx.Err(); err != nil {
			return unverifiedResult("workspace_project_manifest", "Scaffold verification was interrupted before all expected files could be inspected."), nil
		}
		item, err := os.Lstat(filepath.Join(projectPath, relative))
		if err != nil || !item.Mode().IsRegular() || item.Mode()&os.ModeSymlink != 0 {
			return failedVerification("workspace_project_manifest", "One or more expected React scaffold files are missing or not regular files.", "expected_scaffold_files_exist"), nil
		}
	}
	manifest, err := os.ReadFile(filepath.Join(projectPath, "package.json"))
	if err != nil || len(manifest) > 64<<10 {
		return unverifiedResult("workspace_project_manifest", "The project manifest could not be safely inspected."), nil
	}
	var packageInfo struct {
		Name    string            `json:"name"`
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(manifest, &packageInfo); err != nil || packageInfo.Name != name || packageInfo.Scripts["dev"] != "vite" || packageInfo.Scripts["build"] != "vite build" {
		return failedVerification("workspace_project_manifest", "The project manifest does not match the requested React scaffold.", "project_manifest_matches"), nil
	}
	return verifiedResult("workspace_project_manifest", "The project directory, expected scaffold files, and package manifest were verified in the authorized workspace.", "expected_scaffold_files_exist"), nil
}

func (e *Engine) verifyDeviceControl(ctx context.Context, _ string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		Action string `json:"action"`
		Value  string `json:"value"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("windows_device_state", "The device action could not be identified for post-action verification."), nil
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	switch action {
	case "volume_mute", "volume_unmute", "set_volume", "volume_up", "volume_down":
		if e == nil || e.mediaCtrl == nil {
			return unverifiedResult("windows_audio_endpoint", "Windows audio endpoint readback is unavailable."), nil
		}
		state, err := e.mediaCtrl.GetAudioState(ctx)
		if err != nil {
			return unverifiedResult("windows_audio_endpoint", "Windows did not return a reliable post-action audio state."), nil
		}
		if (action == "volume_mute" || action == "volume_unmute") && !state.MutedKnown {
			return unverifiedResult("windows_audio_endpoint", "Windows did not return a reliable post-action mute state."), nil
		}
		if action != "volume_mute" && action != "volume_unmute" && !state.VolumeKnown {
			return unverifiedResult("windows_audio_endpoint", "Windows did not return a reliable post-action volume state."), nil
		}
		return verifyDeviceVolumeState(action, output, state), nil
	case "set_brightness", "brightness_up", "brightness_down":
		current, err := readDeviceBrightnessValuesContext(ctx)
		if err != nil {
			return unverifiedResult("windows_monitor_brightness", "Windows monitor brightness could not be read after the action."), nil
		}
		return verifyDeviceBrightnessState(output, current), nil
	case "screenshot":
		home, err := os.UserHomeDir()
		if err != nil {
			return unverifiedResult("windows_screenshot_file", "The user screenshot location could not be resolved for postcondition verification."), nil
		}
		return verifyScreenshotFile(output, home), nil
	case "battery_status":
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(output)), "battery:") {
			return ToolVerificationResult{Status: "observed", Method: "windows_battery_query", Summary: "Windows returned a read-only battery status observation.", Postconditions: []VerificationCheck{{Name: "battery_status_returned", Status: "passed", Method: "windows_battery_query"}}}, nil
		}
		return unverifiedResult("windows_battery_query", "A battery state was not returned for observation."), nil
	case "open_folder":
		return e.verifyOpenedUserFolder(ctx, args.Value), nil
	default:
		return unverifiedResult("windows_device_state", "No independent postcondition adapter is defined for this device action."), nil
	}
}

func verifyDeviceVolumeState(action, output string, state desktop.AudioState) ToolVerificationResult {
	switch action {
	case "volume_mute", "volume_unmute":
		if !state.MutedKnown {
			return unverifiedResult("windows_audio_endpoint", "Windows did not report whether the audio endpoint is muted.")
		}
		wantMuted := action == "volume_mute"
		if state.Muted == wantMuted {
			return verifiedResult("windows_audio_endpoint", "Windows audio endpoint mute state matches the requested action.", "mute_state_matches")
		}
		return failedVerification("windows_audio_endpoint", "Windows audio endpoint mute state does not match the requested action.", "mute_state_matches")
	case "set_volume", "volume_up", "volume_down":
		requestedVolume, ok := reportedDeviceVolume(output)
		if !ok {
			return unverifiedResult("windows_audio_endpoint", "The action returned no numeric volume result to compare with Windows audio readback.")
		}
		if state.Volume == requestedVolume {
			return verifiedResult("windows_audio_endpoint", "Windows audio endpoint volume matches the action result.", "volume_matches_action_result")
		}
		return failedVerification("windows_audio_endpoint", "Windows audio endpoint volume differs from the action result.", "volume_matches_action_result")
	default:
		return unverifiedResult("windows_audio_endpoint", "No postcondition is defined for this audio action.")
	}
}

func reportedDeviceVolume(output string) (int, bool) {
	lower := strings.ToLower(output)
	for _, prefix := range []string{"volume set to ", "set volume to "} {
		index := strings.Index(lower, prefix)
		if index < 0 {
			continue
		}
		rest := strings.TrimSpace(output[index+len(prefix):])
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		value := strings.Trim(fields[0], "%.,;:")
		volume, err := strconv.Atoi(value)
		if err == nil && volume >= 0 && volume <= 100 {
			return volume, true
		}
	}
	return 0, false
}

func verifyDeviceBrightnessState(output string, current []int) ToolVerificationResult {
	lower := strings.ToLower(output)
	index, prefix := -1, ""
	for _, candidate := range []string{"brightness set to ", "set brightness to "} {
		if found := strings.Index(lower, candidate); found >= 0 {
			index, prefix = found, candidate
			break
		}
	}
	if index < 0 {
		return unverifiedResult("windows_monitor_brightness", "The action returned no numeric brightness result to compare with Windows readback.")
	}
	rest := strings.TrimSpace(output[index+len(prefix):])
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return unverifiedResult("windows_monitor_brightness", "The action returned no numeric brightness result to compare with Windows readback.")
	}
	value := strings.Trim(fields[0], "%.,;:")
	expected, err := strconv.Atoi(value)
	if err != nil || expected < 0 || expected > 100 {
		return unverifiedResult("windows_monitor_brightness", "The action returned an invalid brightness result for comparison.")
	}
	if len(current) == 0 {
		return unverifiedResult("windows_monitor_brightness", "Windows returned no monitor brightness values for comparison.")
	}
	allMatch := true
	for _, level := range current {
		if level != expected {
			allMatch = false
			break
		}
	}
	if allMatch {
		return verifiedResult("windows_monitor_brightness", "Windows monitor brightness matches the action result.", "brightness_matches_action_result")
	}
	return failedVerification("windows_monitor_brightness", "One or more Windows monitor brightness values differ from the action result.", "all_monitor_brightness_values_match")
}

func verifyScreenshotFile(output, home string) ToolVerificationResult {
	const prefix = "Saved screenshot to "
	if !strings.HasPrefix(output, prefix) {
		return unverifiedResult("windows_screenshot_file", "The screenshot action returned no file path for postcondition verification.")
	}
	target := filepath.Clean(strings.TrimSpace(strings.TrimPrefix(output, prefix)))
	if !filepath.IsAbs(target) || !strings.HasPrefix(filepath.Base(target), "lisa-screenshot-") || strings.ToLower(filepath.Ext(target)) != ".png" {
		return unverifiedResult("windows_screenshot_file", "The screenshot path did not match LISA's expected screenshot file format.")
	}
	cleanHome := filepath.Clean(home)
	parent := filepath.Dir(target)
	if parent != cleanHome && parent != filepath.Join(cleanHome, "Pictures") {
		return unverifiedResult("windows_screenshot_file", "The screenshot path was outside the expected user screenshot folders.")
	}
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 8 || info.Mode()&os.ModeSymlink != 0 {
		return failedVerification("windows_screenshot_file", "The expected screenshot file is not present as a regular file.", "screenshot_file_exists")
	}
	file, err := os.Open(target)
	if err != nil {
		return unverifiedResult("windows_screenshot_file", "The screenshot file signature could not be read for verification.")
	}
	defer file.Close()
	header := make([]byte, 8)
	if _, err := io.ReadFull(file, header); err != nil || !bytes.Equal(header, []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		return failedVerification("windows_screenshot_file", "The screenshot output does not have a PNG file signature.", "png_signature")
	}
	return verifiedResult("windows_screenshot_file", "A regular PNG screenshot file was created in the user pictures folder; image data was not retained in task evidence.", "screenshot_file_exists")
}

func (e *Engine) verifyOpenedUserFolder(ctx context.Context, folder string) ToolVerificationResult {
	if e == nil || e.desktop == nil || !e.desktop.Available() {
		return unverifiedResult("windows_window_list", "Windows UI Automation was unavailable to verify the opened folder window.")
	}
	target := strings.ToLower(strings.TrimSpace(folder))
	if target == "home" {
		home, err := os.UserHomeDir()
		if err != nil {
			return unverifiedResult("windows_window_list", "The user folder name was unavailable for window verification.")
		}
		target = strings.ToLower(filepath.Base(home))
	}
	if target == "" {
		return unverifiedResult("windows_window_list", "The requested folder name was unavailable for window verification.")
	}
	windows, err := e.desktop.ListWindows(ctx)
	if err != nil {
		return unverifiedResult("windows_window_list", "Windows UI Automation could not read the folder window state.")
	}
	for _, window := range windows {
		if window.Foreground && strings.EqualFold(strings.TrimSpace(window.Title), target) {
			return verifiedResult("windows_window_list", "A window for the requested user folder is visible.", "target_folder_window_visible")
		}
	}
	return unverifiedResult("windows_window_list", "The requested folder window was not identified; folder opening is not claimed as verified.")
}

func (e *Engine) verifyBrowserNavigation(ctx context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.URL) == "" {
		return unverifiedResult("playwright_current_url", "The requested browser destination was unavailable for navigation readback."), nil
	}
	if e == nil || e.mcpHub == nil {
		return unverifiedResult("playwright_current_url", "The Playwright session was unavailable for navigation readback."), nil
	}
	currentURL, err := e.mcpHub.CurrentBrowserURL(ctx)
	if err != nil {
		return unverifiedResult("playwright_current_url", "The active browser URL could not be read after navigation."), nil
	}
	if !browserNavigationURLsMatch(args.URL, currentURL) {
		return browserNavigationVerification(args.URL, currentURL), nil
	}
	return browserNavigationVerification(args.URL, currentURL), nil
}

func browserNavigationVerification(expected, actual string) ToolVerificationResult {
	if !browserNavigationURLsMatch(expected, actual) {
		return unverifiedResult("playwright_current_url", "The active browser URL did not match the requested destination; navigation is not claimed as verified.")
	}
	return verifiedResult("playwright_current_url", "The active browser URL matches the requested navigation destination.", "destination_url_matches")
}

func browserNavigationURLsMatch(expected, actual string) bool {
	expectedURL, err := url.Parse(strings.TrimSpace(expected))
	if err != nil || !isHTTPBrowserURL(expectedURL) {
		return false
	}
	actualURL, err := url.Parse(strings.TrimSpace(actual))
	if err != nil || !isHTTPBrowserURL(actualURL) {
		return false
	}
	expectedPath, actualPath := expectedURL.EscapedPath(), actualURL.EscapedPath()
	if expectedPath == "" {
		expectedPath = "/"
	}
	if actualPath == "" {
		actualPath = "/"
	}
	return strings.EqualFold(expectedURL.Scheme, actualURL.Scheme) &&
		strings.EqualFold(expectedURL.Hostname(), actualURL.Hostname()) &&
		normalizedBrowserURLPort(expectedURL) == normalizedBrowserURLPort(actualURL) &&
		expectedPath == actualPath && expectedURL.RawQuery == actualURL.RawQuery &&
		expectedURL.Fragment == actualURL.Fragment
}

func isHTTPBrowserURL(parsed *url.URL) bool {
	return parsed != nil && parsed.Opaque == "" && parsed.User == nil && parsed.Hostname() != "" &&
		(strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https"))
}

func normalizedBrowserURLPort(parsed *url.URL) string {
	port := parsed.Port()
	if (strings.EqualFold(parsed.Scheme, "http") && port == "80") ||
		(strings.EqualFold(parsed.Scheme, "https") && port == "443") {
		return ""
	}
	return port
}

const maxFileCopyVerificationSize = 64 << 20

func (e *Engine) verifyAdvancedFileOperation(ctx context.Context, _ string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		Action      string `json:"action"`
		Source      string `json:"source"`
		Destination string `json:"destination"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("authorized_file_postcondition", "The file operation arguments were unavailable for postcondition verification."), nil
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	if action == "search" {
		return ToolVerificationResult{Status: "observed", Method: "workspace_file_search", Summary: "The file search returned its bounded result list.", Postconditions: []VerificationCheck{{Name: "search_result_returned", Status: "passed", Method: "workspace_file_search"}}}, nil
	}
	if action != "copy" && action != "move" && action != "rename" {
		return unverifiedResult("authorized_file_postcondition", "No postcondition is defined for this file operation."), nil
	}
	if strings.TrimSpace(args.Source) == "" || strings.TrimSpace(args.Destination) == "" {
		return unverifiedResult("authorized_file_postcondition", "The source or destination was unavailable for file postcondition verification."), nil
	}
	source, err := e.resolvePermittedDesktopPath(args.Source)
	if err != nil {
		return unverifiedResult("authorized_file_postcondition", "The source is outside the currently permitted file roots; its state was not inspected."), nil
	}
	destination, err := e.resolvePermittedDesktopPath(args.Destination)
	if err != nil {
		return unverifiedResult("authorized_file_postcondition", "The destination is outside the currently permitted file roots; its state was not inspected."), nil
	}
	if filepath.Clean(source) == filepath.Clean(destination) {
		return failedVerification("authorized_file_postcondition", "The source and destination resolve to the same path.", "distinct_paths"), nil
	}
	if action == "move" || action == "rename" {
		if _, err := os.Lstat(source); !os.IsNotExist(err) {
			return failedVerification("authorized_file_postcondition", "The source still exists after the move operation.", "source_removed"), nil
		}
		if _, err := os.Lstat(destination); err != nil {
			return failedVerification("authorized_file_postcondition", "The expected destination was not found after the move operation.", "destination_exists"), nil
		}
		return ToolVerificationResult{Status: "verified", Method: "authorized_file_stat", Summary: "The source is absent and the destination exists after the move operation.", Postconditions: []VerificationCheck{{Name: "source_removed", Status: "passed", Method: "authorized_file_stat"}, {Name: "destination_exists", Status: "passed", Method: "authorized_file_stat"}}}, nil
	}
	sourceInfo, err := os.Lstat(source)
	if err != nil || !sourceInfo.Mode().IsRegular() || sourceInfo.Mode()&os.ModeSymlink != 0 {
		return unverifiedResult("authorized_file_digest", "The copy source could not be safely inspected as a regular file."), nil
	}
	destinationInfo, err := os.Lstat(destination)
	if err != nil || !destinationInfo.Mode().IsRegular() || destinationInfo.Mode()&os.ModeSymlink != 0 {
		return failedVerification("authorized_file_stat", "The expected regular destination file is not present after copy.", "destination_exists"), nil
	}
	if sourceInfo.Size() != destinationInfo.Size() {
		return failedVerification("authorized_file_stat", "The copied file size does not match the source file size.", "destination_size_matches"), nil
	}
	if sourceInfo.Size() < 0 || sourceInfo.Size() > maxFileCopyVerificationSize {
		return unverifiedResult("authorized_file_digest", "The copy completed, but the file exceeds the bounded in-memory digest verification limit."), nil
	}
	sourceDigest, err := digestFile(ctx, source)
	if err != nil {
		return unverifiedResult("authorized_file_digest", "The source could not be read for the bounded copy verification check."), nil
	}
	destinationDigest, err := digestFile(ctx, destination)
	if err != nil {
		return unverifiedResult("authorized_file_digest", "The destination could not be read for the bounded copy verification check."), nil
	}
	if sourceDigest != destinationDigest {
		return failedVerification("authorized_file_digest", "The copied file contents do not match the source file.", "content_digest_matches"), nil
	}
	return verifiedResult("authorized_file_digest", "The copied file matches the source by an in-memory digest; no content or digest was retained.", "content_digest_matches"), nil
}

func digestFile(ctx context.Context, path string) ([sha256.Size]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	defer file.Close()
	hasher := sha256.New()
	buffer := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return [sha256.Size]byte{}, err
		}
		count, readErr := file.Read(buffer)
		if count > 0 {
			_, _ = hasher.Write(buffer[:count])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return [sha256.Size]byte{}, readErr
		}
	}
	var digest [sha256.Size]byte
	copy(digest[:], hasher.Sum(nil))
	return digest, nil
}

func (e *Engine) verifyApplicationManagement(ctx context.Context, name string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		App     string `json:"app"`
		Action  string `json:"action"`
		AppName string `json:"app_name"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("windows_window_list", "The application action could not be identified for state verification."), nil
	}
	if strings.Contains(strings.ToLower(output), "not permitted") {
		return ToolVerificationResult{Status: "not_run", Method: "permission_manager", Summary: "The application action was denied before execution."}, nil
	}
	action, target := strings.ToLower(strings.TrimSpace(args.Action)), strings.TrimSpace(args.AppName)
	if name == "open_app" {
		action, target = "launch", strings.TrimSpace(args.App)
	}
	if action == "list_installed" {
		return ToolVerificationResult{Status: "observed", Method: "start_menu_listing", Summary: "The installed application list was returned as a read-only observation.", Postconditions: []VerificationCheck{{Name: "application_list_returned", Status: "passed", Method: "start_menu_listing"}}}, nil
	}
	if target == "" {
		return unverifiedResult("windows_window_list", "The target application was not supplied for state verification."), nil
	}
	if action == "restart" {
		return unverifiedResult("windows_window_list", "A window was not tracked across the restart, so the new process instance cannot be confirmed."), nil
	}
	if e == nil || e.desktop == nil {
		return unverifiedResult("windows_window_list", "Windows UI Automation is unavailable for window state verification."), nil
	}
	windows, err := e.desktop.ListWindows(ctx)
	if err != nil {
		return unverifiedResult("windows_window_list", "Windows UI Automation could not read the post-action window state."), nil
	}
	targets := []string{target}
	if e.discovery != nil {
		if app, ok := e.discovery.FindCachedApp(target); ok {
			targets = append(targets, app.Name, app.ProcessName)
		}
	}
	return verifyApplicationWindowState(action, targets, windows), nil
}

func verifyApplicationWindowState(action string, targets []string, windows []desktop.WindowInfo) ToolVerificationResult {
	var matched *desktop.WindowInfo
	for index := range windows {
		for _, target := range targets {
			needle := strings.ToLower(strings.TrimSpace(target))
			if needle == "" {
				continue
			}
			if strings.EqualFold(windows[index].Process, target) ||
				strings.Contains(strings.ToLower(windows[index].Process), needle) ||
				strings.Contains(strings.ToLower(windows[index].Title), needle) {
				matched = &windows[index]
				break
			}
		}
		if matched != nil {
			break
		}
	}
	switch action {
	case "close":
		if matched == nil {
			return verifiedResult("windows_window_list", "The target application window is absent after the close action.", "target_window_absent")
		}
		return failedVerification("windows_window_list", "The target application window remains open after the close action.", "target_window_absent")
	case "launch":
		if matched == nil {
			return failedVerification("windows_window_list", "No matching visible application window was found after launch.", "target_window_visible")
		}
		return verifiedResult("windows_window_list", "A matching application window is present after launch.", "target_window_visible")
	case "minimize":
		if matched != nil && matched.Minimized {
			return verifiedResult("windows_window_list", "The target application window is minimized.", "window_minimized")
		}
		return failedVerification("windows_window_list", "The target application window was not observed in the minimized state.", "window_minimized")
	case "maximize":
		if matched != nil && matched.Maximized && !matched.Minimized {
			return verifiedResult("windows_window_list", "The target application window is maximized.", "window_maximized")
		}
		return failedVerification("windows_window_list", "The target application window was not observed in the maximized state.", "window_maximized")
	case "restore":
		if matched != nil && !matched.Minimized {
			return verifiedResult("windows_window_list", "The target application window is visible and restored.", "window_restored")
		}
		return failedVerification("windows_window_list", "The target application window was not observed in the restored state.", "window_restored")
	case "focus":
		if matched != nil && matched.Foreground && !matched.Minimized {
			return verifiedResult("windows_window_list", "The target application window is in the foreground.", "window_foreground")
		}
		return failedVerification("windows_window_list", "The target application window was not observed in the foreground.", "window_foreground")
	default:
		return unverifiedResult("windows_window_list", "No postcondition is defined for this application action.")
	}
}

func (e *Engine) verifyGmailAction(ctx context.Context, name string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		Account    string   `json:"account"`
		MessageID  string   `json:"message_id"`
		Recipients []string `json:"recipients"`
		Recipient  string   `json:"recipient"`
		Subject    string   `json:"subject"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.Account) == "" {
		return unverifiedResult("gmail_metadata_readback", "The Gmail account or action arguments are unavailable for postcondition verification."), nil
	}
	args.Account = strings.ToLower(strings.TrimSpace(args.Account))
	method := "gmail_message_metadata"
	mutatingSend := name == "send_gmail" || name == "reply_gmail" || name == "forward_gmail"
	messageID := strings.TrimSpace(args.MessageID)
	if mutatingSend {
		prefix, separator := "Message ID: ", "."
		if name == "send_gmail" {
			prefix, separator = "Sent email ", " to "
		}
		var ok bool
		messageID, ok = extractReceiptID(output, prefix, separator)
		if !ok {
			return unverifiedResult(method, "Gmail returned no recognizable message identifier for readback."), nil
		}
	}
	if messageID == "" {
		return unverifiedResult(method, "The target Gmail message is unavailable for postcondition verification."), nil
	}
	if e == nil || e.integrations == nil {
		if mutatingSend {
			return acceptedGmailReceipt("Gmail accepted the send request, but message metadata could not be checked."), nil
		}
		return unverifiedResult(method, "Gmail metadata access is unavailable; the action result remains unverified."), nil
	}
	decision, permissionErr := e.integrations.PermissionFor(integrations.Google, args.Account, "read_email", "*")
	if permissionErr != nil || decision != integrations.Allow {
		if mutatingSend {
			return acceptedGmailReceipt("Gmail accepted the send request; saved read permission does not allow metadata verification."), nil
		}
		return unverifiedResult(method, "Saved Gmail read permission does not allow metadata verification."), nil
	}

	var original integrations.GmailMessageState
	if name == "reply_gmail" {
		original, permissionErr = e.integrations.GetGmailMessageState(ctx, args.Account, args.MessageID)
		if permissionErr != nil {
			return acceptedGmailReceipt("Gmail accepted the reply; the original thread could not be read back for verification."), nil
		}
	}
	state, err := e.integrations.GetGmailMessageState(ctx, args.Account, messageID)
	if err != nil {
		if mutatingSend {
			return acceptedGmailReceipt("Gmail accepted the send request, but metadata readback was unavailable."), nil
		}
		return unverifiedResult(method, "Gmail metadata readback was unavailable; the action result remains unverified."), nil
	}
	checks := make([]VerificationCheck, 0, 3)
	switch name {
	case "send_gmail", "reply_gmail", "forward_gmail":
		if !state.LabelsKnown {
			return acceptedGmailReceipt("Gmail accepted the send request, but message labels were not returned for verification."), nil
		}
		if !hasGmailLabel(state.Labels, "SENT") {
			return failedVerification(method, "Gmail message metadata does not show the message in Sent.", "sent_label"), nil
		}
		checks = append(checks, VerificationCheck{Name: "sent_label", Status: "passed", Method: method})
		expectedRecipients := args.Recipients
		switch name {
		case "forward_gmail":
			expectedRecipients = []string{args.Recipient}
		case "reply_gmail":
			replyTo := strings.TrimSpace(original.Headers["reply-to"])
			if replyTo == "" {
				replyTo = strings.TrimSpace(original.Headers["from"])
			}
			address, parseErr := mail.ParseAddress(replyTo)
			if parseErr != nil {
				return unverifiedResult(method, "The original sender metadata was unavailable for reply-recipient verification."), nil
			}
			expectedRecipients = []string{address.Address}
			if original.ThreadID == "" || state.ThreadID == "" {
				return unverifiedResult(method, "Gmail did not return enough thread metadata to verify the reply relationship."), nil
			}
			if state.ThreadID != original.ThreadID {
				return failedVerification(method, "The Gmail reply is not attached to the original conversation thread.", "reply_thread"), nil
			}
			checks = append(checks, VerificationCheck{Name: "reply_thread", Status: "passed", Method: method})
		}
		if len(expectedRecipients) > 0 {
			if strings.TrimSpace(state.Headers["to"]) == "" {
				return unverifiedResult(method, "Gmail did not return recipient metadata for verification."), nil
			}
			if !gmailRecipientsContain(state.Headers["to"], expectedRecipients) {
				return failedVerification(method, "Gmail message metadata does not contain the expected recipient set.", "recipient_metadata"), nil
			}
			checks = append(checks, VerificationCheck{Name: "recipient_metadata", Status: "passed", Method: method})
		}
		if name == "send_gmail" && args.Subject != "" {
			if strings.TrimSpace(state.Headers["subject"]) == "" {
				return unverifiedResult(method, "Gmail did not return subject metadata for verification."), nil
			}
			if !strings.EqualFold(strings.TrimSpace(state.Headers["subject"]), strings.TrimSpace(args.Subject)) {
				return failedVerification(method, "Gmail message metadata does not match the requested subject.", "subject_metadata"), nil
			}
			checks = append(checks, VerificationCheck{Name: "subject_metadata", Status: "passed", Method: method})
		}
	case "archive_gmail":
		if !state.LabelsKnown {
			return unverifiedResult(method, "Gmail did not return label metadata for archive verification."), nil
		}
		if hasGmailLabel(state.Labels, "INBOX") {
			return failedVerification(method, "Gmail message metadata still includes the Inbox label after archive.", "inbox_label_removed"), nil
		}
		checks = append(checks, VerificationCheck{Name: "inbox_label_removed", Status: "passed", Method: method})
	case "trash_gmail":
		if !state.LabelsKnown {
			return unverifiedResult(method, "Gmail did not return label metadata for trash verification."), nil
		}
		if !hasGmailLabel(state.Labels, "TRASH") {
			return failedVerification(method, "Gmail message metadata does not include the Trash label after trash.", "trash_label"), nil
		}
		checks = append(checks, VerificationCheck{Name: "trash_label", Status: "passed", Method: method})
	default:
		return unverifiedResult(method, "No Gmail postcondition is defined for this action."), nil
	}
	return ToolVerificationResult{
		Status: "verified", Method: method,
		Summary:        "Gmail message metadata confirmed the requested postcondition; message content was not fetched or retained.",
		Postconditions: checks,
	}, nil
}

func acceptedGmailReceipt(summary string) ToolVerificationResult {
	return ToolVerificationResult{
		Status: "accepted", Method: "gmail_api_receipt", Summary: summary,
		Postconditions: []VerificationCheck{{Name: "provider_receipt", Status: "passed", Method: "gmail_api_receipt"}, {Name: "message_metadata", Status: "unknown", Method: "gmail_message_metadata"}},
	}
}

func hasGmailLabel(labels []string, expected string) bool {
	for _, label := range labels {
		if strings.EqualFold(label, expected) {
			return true
		}
	}
	return false
}

func gmailRecipientsContain(header string, expected []string) bool {
	parsed, err := mail.ParseAddressList(header)
	if err != nil || len(parsed) == 0 {
		return false
	}
	actual := make(map[string]struct{}, len(parsed))
	for _, recipient := range parsed {
		actual[strings.ToLower(strings.TrimSpace(recipient.Address))] = struct{}{}
	}
	for _, recipient := range expected {
		address, err := mail.ParseAddress(strings.TrimSpace(recipient))
		if err != nil {
			return false
		}
		if _, ok := actual[strings.ToLower(address.Address)]; !ok {
			return false
		}
	}
	return len(expected) > 0
}

func (e *Engine) verifyCreatedFile(_ context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.File) == "" {
		return unverifiedResult("workspace_file_stat", "The created file could not be identified for a postcondition check."), nil
	}
	path, err := e.newFilePath(args.File)
	if err != nil {
		return failedVerification("workspace_file_stat", "The file creation result did not resolve to an authorized workspace path.", "file_path"), nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return failedVerification("workspace_file_stat", "The tool returned, but the expected regular file is not present.", "file_exists"), nil
	}
	return verifiedResult("workspace_file_stat", "The expected regular file exists in the authorized workspace.", "file_exists"), nil
}

func (e *Engine) verifyCreatedDirectory(_ context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		Directory string `json:"directory"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.Directory) == "" {
		return unverifiedResult("workspace_directory_stat", "The created directory could not be identified for a postcondition check."), nil
	}
	path, err := e.workspaceDirectory(args.Directory)
	if err != nil {
		return failedVerification("workspace_directory_stat", "The tool returned, but the expected directory is not present in the authorized workspace.", "directory_exists"), nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return failedVerification("workspace_directory_stat", "The expected directory postcondition was not met.", "directory_exists"), nil
	}
	return verifiedResult("workspace_directory_stat", "The expected directory exists in the authorized workspace.", "directory_exists"), nil
}

func (e *Engine) verifyAppendedFile(_ context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		File string `json:"file"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil || strings.TrimSpace(args.File) == "" {
		return unverifiedResult("authorized_file_tail", "The append target could not be identified for a postcondition check."), nil
	}
	path, err := e.existingFilePath(args.File)
	if err != nil {
		return failedVerification("authorized_file_tail", "The expected file is no longer present in the authorized workspace.", "file_exists"), nil
	}
	if e.permissions == nil {
		return unverifiedResult("authorized_file_tail", "File read permission could not be checked; appended contents were not inspected."), nil
	}
	decision, err := e.permissions.ReadFolderDecision(path)
	if err != nil || decision != "allow" {
		return unverifiedResult("authorized_file_tail", "The append operation completed, but read permission is not available for a content postcondition check."), nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return failedVerification("authorized_file_tail", "The expected regular file is not present after the append operation.", "file_exists"), nil
	}
	if len(args.Text) == 0 {
		return unverifiedResult("authorized_file_tail", "An empty append has no content change that can be independently verified."), nil
	}
	if int64(len(args.Text)) > info.Size() {
		return failedVerification("authorized_file_tail", "The expected appended text is longer than the resulting file.", "appended_suffix"), nil
	}
	file, err := os.Open(path)
	if err != nil {
		return unverifiedResult("authorized_file_tail", "The file could not be opened for the permitted tail check."), nil
	}
	defer file.Close()
	actual := make([]byte, len(args.Text))
	if _, err := file.ReadAt(actual, info.Size()-int64(len(actual))); err != nil {
		return unverifiedResult("authorized_file_tail", "The appended file tail could not be read completely."), nil
	}
	if !bytes.Equal(actual, []byte(args.Text)) {
		return failedVerification("authorized_file_tail", "The resulting file does not end with the requested appended text.", "appended_suffix"), nil
	}
	return verifiedResult("authorized_file_tail", "The authorized file ends with the requested appended text; the content was not retained in task history.", "appended_suffix"), nil
}

func (e *Engine) verifyWhatsAppDesktopSend(ctx context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		Action  string `json:"action"`
		Contact string `json:"contact"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("whatsapp_ui_readback", "The outgoing WhatsApp action could not be identified for readback."), nil
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	switch action {
	case "send", "send_message", "reply", "reply_to_message":
	default:
		return unverifiedResult("whatsapp_ui_readback", "This WhatsApp action has no independent postcondition adapter."), nil
	}
	if strings.TrimSpace(args.Contact) == "" || strings.TrimSpace(args.Message) == "" {
		return unverifiedResult("whatsapp_ui_readback", "The intended conversation or outgoing text is unavailable for readback."), nil
	}
	client, err := e.desktopAvailable(desktop.WhatsApp)
	if err != nil {
		return unverifiedResult("whatsapp_ui_readback", "The WhatsApp UI is unavailable for readback."), nil
	}
	if err := client.WhatsAppVerifySend(ctx, args.Contact, args.Message); err != nil {
		return failedVerification("whatsapp_ui_readback", "The outgoing message could not be verified in the intended WhatsApp conversation.", "outgoing_message_visible"), nil
	}
	return verifiedResult("whatsapp_ui_readback", "The outgoing message and cleared composer were verified in the intended WhatsApp conversation.", "outgoing_message_visible"), nil
}

func (e *Engine) verifyOutlookDesktopAction(_ context.Context, _ string, arguments json.RawMessage, output string) (ToolVerificationResult, error) {
	var args struct {
		Action  string `json:"action"`
		To      string `json:"to"`
		Subject string `json:"subject"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("outlook_desktop", "The Outlook action could not be identified for result verification."), nil
	}
	if strings.TrimSpace(output) == "" {
		return unverifiedResult("outlook_desktop", "Outlook returned no result evidence for this action."), nil
	}
	switch strings.ToLower(strings.TrimSpace(args.Action)) {
	case "compose":
		expected := "Sent Outlook email to " + strings.TrimSpace(args.To) + "."
		if strings.TrimSpace(args.To) == "" || strings.TrimSpace(args.Subject) == "" || strings.TrimSpace(output) != expected {
			return unverifiedResult("outlook_object_model_sent_items", "The desktop adapter did not confirm a newly created matching Sent Items entry."), nil
		}
		// OutlookCompose only returns this receipt after the adapter finds a new
		// Sent Items item matching the requested recipient and subject.
		return verifiedResult("outlook_object_model_sent_items", "A new matching email was found in Outlook Sent Items after dispatch.", "new_matching_sent_item"), nil
	case "reply":
		if strings.TrimSpace(output) != "Sent Outlook reply." {
			return unverifiedResult("outlook_object_model_sent_items", "The desktop adapter did not confirm a new reply in the selected conversation."), nil
		}
		// OutlookReply only returns this receipt after the adapter finds a new
		// Sent Items item with the selected message's conversation ID.
		return verifiedResult("outlook_object_model_sent_items", "A new reply was found in the selected Outlook conversation's Sent Items thread.", "new_reply_in_conversation"), nil
	case "open", "status", "read", "unread", "search", "notifications":
		return ToolVerificationResult{
			Status: "observed", Method: "outlook_ui_automation", Summary: "Outlook returned the requested local UI observation.",
			Postconditions: []VerificationCheck{{Name: "outlook_observation_returned", Status: "passed", Method: "outlook_ui_automation"}},
		}, nil
	default:
		return unverifiedResult("outlook_desktop", "No result verifier is registered for this Outlook action."), nil
	}
}

func (e *Engine) verifyMediaControl(ctx context.Context, _ string, arguments json.RawMessage, _ string) (ToolVerificationResult, error) {
	var args struct {
		Action   string `json:"action"`
		Query    string `json:"query"`
		Platform string `json:"platform"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return unverifiedResult("windows_media_session", "The media action could not be identified for a state check."), nil
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	if action != "play_song" && action != "play" && action != "resume" && action != "pause" && action != "stop" {
		return unverifiedResult("windows_media_session", "No postcondition is defined for this media action."), nil
	}
	if e.mediaCtrl == nil {
		return unverifiedResult("windows_media_session", "Windows media session state is unavailable."), nil
	}
	state, err := e.mediaCtrl.GetAudioState(ctx)
	if err != nil || !state.Known {
		return unverifiedResult("windows_media_session", "Windows did not provide a reliable media session snapshot."), nil
	}
	platform := strings.ToLower(strings.TrimSpace(args.Platform))
	query := strings.ToLower(strings.TrimSpace(args.Query))
	matchingSession := false
	playing := false
	for _, session := range state.Sessions {
		appID := strings.ToLower(session.AppID)
		if platform != "" && !mediaPlatformMatches(platform, appID) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(session.Title+" "+session.Artist), query) {
			continue
		}
		matchingSession = true
		playing = strings.EqualFold(session.Status, "playing")
		if action == "play_song" || action == "play" || action == "resume" {
			if playing {
				return verifiedResult("windows_media_session", "A matching Windows media session is currently playing.", "matching_session_playing"), nil
			}
		} else if !playing {
			return verifiedResult("windows_media_session", "The targeted Windows media session is no longer playing.", "session_not_playing"), nil
		}
	}
	if !matchingSession {
		return unverifiedResult("windows_media_session", "No matching Windows media session was found; playback state remains unverified."), nil
	}
	if playing {
		return failedVerification("windows_media_session", "The targeted Windows media session is still playing.", "session_not_playing"), nil
	}
	return failedVerification("windows_media_session", "No matching Windows media session is currently playing.", "matching_session_playing"), nil
}

func mediaPlatformMatches(platform, appID string) bool {
	switch platform {
	case "spotify":
		return strings.Contains(appID, "spotify")
	case "wmp", "windows media player", "media player":
		return strings.Contains(appID, "zunemusic") || strings.Contains(appID, "media.player") || strings.Contains(appID, "wmplayer")
	case "vlc":
		return strings.Contains(appID, "vlc")
	case "youtube", "chrome", "edge", "brave", "firefox", "opera", "vivaldi":
		return strings.Contains(appID, "chrome") || strings.Contains(appID, "edge") || strings.Contains(appID, "firefox") || strings.Contains(appID, "brave") || strings.Contains(appID, "opera") || strings.Contains(appID, "vivaldi")
	default:
		return true
	}
}

func providerReceiptVerifier(prefix, separator, method string) ToolVerifier {
	return func(_ context.Context, _ string, _ json.RawMessage, output string) (ToolVerificationResult, error) {
		_, ok := extractReceiptID(output, prefix, separator)
		if !ok {
			return unverifiedResult(method, "The provider response did not include a recognizable message receipt."), nil
		}
		return ToolVerificationResult{
			Status: "accepted", Method: method, Summary: "The provider returned a message identifier; delivery or recipient visibility was not checked.",
			Postconditions: []VerificationCheck{{Name: "provider_receipt", Status: "passed", Method: method, Detail: "message identifier returned"}, {Name: "delivery", Status: "unknown", Method: method}},
		}, nil
	}
}

func providerMessageIDVerifier(method string) ToolVerifier {
	return func(_ context.Context, _ string, _ json.RawMessage, output string) (ToolVerificationResult, error) {
		if _, ok := extractReceiptID(output, "Message ID: ", "."); !ok {
			return unverifiedResult(method, "The provider response did not include a recognizable message receipt."), nil
		}
		return ToolVerificationResult{
			Status: "accepted", Method: method, Summary: "The provider returned a message identifier; delivery or recipient visibility was not checked.",
			Postconditions: []VerificationCheck{{Name: "provider_receipt", Status: "passed", Method: method, Detail: "message identifier returned"}, {Name: "delivery", Status: "unknown", Method: method}},
		}, nil
	}
}

func extractReceiptID(output, prefix, separator string) (string, bool) {
	start := strings.Index(output, prefix)
	if start < 0 {
		return "", false
	}
	start += len(prefix)
	rest := output[start:]
	end := strings.Index(rest, separator)
	if end < 0 {
		return "", false
	}
	id := strings.Trim(strings.TrimSpace(rest[:end]), ".,;:")
	return id, id != "" && len(id) <= 256
}

func verifiedResult(method, summary, postcondition string) ToolVerificationResult {
	return ToolVerificationResult{Status: "verified", Method: method, Summary: summary, Postconditions: []VerificationCheck{{Name: postcondition, Status: "passed", Method: method}}}
}

func failedVerification(method, summary, postcondition string) ToolVerificationResult {
	return ToolVerificationResult{Status: "failed", Method: method, Summary: summary, Postconditions: []VerificationCheck{{Name: postcondition, Status: "failed", Method: method}}}
}

func unverifiedResult(method, summary string) ToolVerificationResult {
	return ToolVerificationResult{Status: "unverified", Method: method, Summary: summary, Postconditions: []VerificationCheck{{Name: "postcondition", Status: "unknown", Method: method}}}
}

func normalizeToolVerification(result ToolVerificationResult, preconditions []VerificationCheck) ToolVerificationResult {
	allowed := map[string]bool{"verified": true, "accepted": true, "observed": true, "failed": true, "unverified": true, "not_run": true}
	if strings.TrimSpace(result.Status) == "" {
		result.Status = "not_run"
	}
	if !allowed[result.Status] {
		result.Status = "unverified"
	}
	result.Method = boundedText(result.Method, 80)
	result.Summary = boundedText(result.Summary, 240)
	if result.Method == "" {
		result.Method = "unknown"
	}
	if result.Summary == "" {
		result.Summary = "No verification summary was provided."
	}
	result.Preconditions = normalizeVerificationChecks(preconditions)
	result.Postconditions = normalizeVerificationChecks(result.Postconditions)
	return result
}

func normalizeVerificationChecks(checks []VerificationCheck) []VerificationCheck {
	if len(checks) > 8 {
		checks = checks[:8]
	}
	result := make([]VerificationCheck, 0, len(checks))
	for _, check := range checks {
		check.Name = boundedText(check.Name, 80)
		check.Method = boundedText(check.Method, 80)
		check.Detail = boundedText(check.Detail, 120)
		switch check.Status {
		case "passed", "failed", "unknown", "not_run", "not_configured", "not_checked", "not_required":
		default:
			check.Status = "unknown"
		}
		if check.Name != "" {
			result = append(result, check)
		}
	}
	return result
}

func boundedText(value string, max int) string {
	value = strings.TrimSpace(value)
	if max <= 0 {
		return ""
	}
	if len(value) <= max {
		return value
	}
	suffix := "…"
	if max < len(suffix) {
		suffix = strings.Repeat(".", max)
	}
	limit := max - len(suffix)
	end := 0
	for index, character := range value {
		width := utf8.RuneLen(character)
		if index+width > limit {
			break
		}
		end = index + width
	}
	return value[:end] + suffix
}
