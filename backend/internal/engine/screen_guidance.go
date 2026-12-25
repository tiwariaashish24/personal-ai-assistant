package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lisa/internal/desktop"
	"lisa/internal/logx"
)

const screenGuidanceMemoryLifetime = 10 * time.Minute

var (
	screenCredentialLabel = regexp.MustCompile(`(?i)\b(password|passcode|one[- ]?time(?: password| code| pin)?|verification code|authentication code|security code|cvv|cvc|private key|api key|access token|secret key)\b`)
	screenCredentialValue = regexp.MustCompile(`(?i)\b(?:api[_-]?key|access[_-]?token|secret|private[_-]?key)\b\s*[:=]\s*[A-Za-z0-9_./+=-]{12,}`)
)

// ScreenOverlayUpdate is a bounded request from a verified UI Automation
// element to the Electron main process. It carries no screenshot or OCR text.
type ScreenOverlayUpdate struct {
	Action     string              `json:"action"`
	Window     string              `json:"window,omitempty"`
	Target     string              `json:"target,omitempty"`
	Elements   []desktop.UIElement `json:"elements,omitempty"`
	DurationMs int                 `json:"durationMs,omitempty"`
}

func screenGuidanceQuestion(input string, hasRecentContext bool) (question string, readSelection bool, matched bool) {
	cleaned := strings.TrimSpace(strings.TrimRight(cleanVoiceCommand(input), "?"))
	lower := strings.ToLower(cleaned)
	if strings.HasPrefix(lower, "guide screen ") {
		question = strings.TrimSpace(cleaned[len("guide screen "):])
		return question, false, question != ""
	}
	if lower == "guide screen" || lower == "screen guide" {
		return "Describe the current screen and suggest the next safe step.", false, true
	}
	if lower == "read selected text" || lower == "read the selected text" {
		return cleaned, true, true
	}
	switch lower {
	case "can you see my screen", "lisa, can you see my screen", "lisa can you see my screen", "see my screen", "look at my screen", "meri desktop screen dekho", "meri screen dekho", "meri screen par kya dikh raha hai", "meri screen pe kya dikh raha hai", "which application is currently open", "which app is currently open", "read this error", "explain the code on my screen", "tell me where the settings button is", "read the currently visible webpage", "show me where to click", "explain the second paragraph", "what is showing on my screen", "what's showing on my screen", "what is on my screen", "what's on my screen", "what is showing on screen", "what should i do next", "which button should i click", "explain this error", "explain this code", "help me complete this form", "guide me through this application", "guide me through this website", "tell me what changed on my screen", "what changed on my screen", "how do i fix this problem", "how do i fix this error", "screen par kya dikh raha hai", "screen pe kya dikh raha hai", "ab kya karna chahiye", "settings button kahan hai", "is error ko samjhao", "screen par kya badla":
		return cleaned, false, true
	}
	if strings.HasPrefix(lower, "where is ") && (strings.Contains(lower, "button") || strings.Contains(lower, "field") || strings.Contains(lower, "setting")) {
		return cleaned, false, true
	}
	if hasRecentContext {
		switch lower {
		case "what next", "what should i do now", "explain this", "continue", "go on", "how do i fix this", "how do i proceed", "what does this mean", "iske baad kya", "agla kya", "isko samjhao":
			return cleaned, false, true
		}
	}
	return "", false, false
}

func isScreenGuidanceFollowUp(question string) bool {
	lower := strings.ToLower(strings.TrimSpace(question))
	switch lower {
	case "what next", "what should i do now", "explain this", "continue", "go on", "how do i fix this", "how do i proceed", "what does this mean", "iske baad kya", "agla kya", "isko samjhao":
		return true
	default:
		return false
	}
}

func isScreenChangeQuestion(question string) bool {
	lower := strings.ToLower(strings.TrimSpace(question))
	return strings.Contains(lower, "what changed") || strings.Contains(lower, "what has changed") || lower == "screen par kya badla"
}

func sameDesktopWindow(first, second desktop.WindowInfo) bool {
	if !strings.EqualFold(strings.TrimSpace(first.Title), strings.TrimSpace(second.Title)) {
		return false
	}
	if (first.HWND != 0 || second.HWND != 0) && first.HWND != second.HWND {
		return false
	}
	if (first.PID != 0 || second.PID != 0) && first.PID != second.PID {
		return false
	}
	return true
}

func screenMemoryMatchesWindow(memory ScreenGuidanceMemory, window desktop.WindowInfo) bool {
	return sameDesktopWindow(
		desktop.WindowInfo{Title: memory.Window, HWND: memory.WindowHWND, PID: memory.WindowPID},
		window,
	)
}

func unquoteScreenHighlightPart(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		if decoded, err := strconv.Unquote(value); err == nil {
			return decoded
		}
	}
	return value
}

func (e *Engine) screenContextPermission(ctx context.Context) error {
	if e.desktop == nil || !e.desktop.Available() {
		return errors.New("screen guidance is available on Windows only")
	}
	allowed, err := e.permissionAllowedContext(ctx, "ui_automation", "*")
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("screen guidance requires Allow for Windows UI Automation in Permissions")
	}
	return nil
}

func (e *Engine) observeCurrentWindow(ctx context.Context) (desktop.WindowContext, error) {
	if err := e.screenContextPermission(ctx); err != nil {
		return desktop.WindowContext{}, err
	}
	active, err := e.desktop.ActiveWindow(ctx)
	if err != nil {
		return desktop.WindowContext{}, fmt.Errorf("identify the active window: %w", err)
	}
	if strings.TrimSpace(active.Title) == "" {
		return desktop.WindowContext{}, errors.New("Windows did not provide an active window title")
	}
	observed, err := e.desktop.ObserveWindowContext(ctx, active.Title, 60)
	if err != nil {
		return desktop.WindowContext{}, err
	}
	if active.HWND != 0 && observed.Window.HWND != 0 && active.HWND != observed.Window.HWND {
		return desktop.WindowContext{}, errors.New("the active window changed while screen context was being collected; ask again")
	}
	return observed, nil
}

func hasCredentialContent(observed desktop.WindowContext) bool {
	parts := []string{observed.Window.Title, observed.VisibleText, observed.OCRText, observed.SelectedText}
	for _, element := range observed.Elements {
		parts = append(parts, element.Name, element.AutomationID, element.ControlType)
	}
	joined := strings.Join(parts, "\n")
	return screenCredentialLabel.MatchString(joined) || screenCredentialValue.MatchString(joined)
}

func redactCredentialLines(value string) string {
	lines := strings.Split(value, "\n")
	for index, line := range lines {
		if screenCredentialLabel.MatchString(line) || screenCredentialValue.MatchString(line) {
			lines[index] = "[REDACTED sensitive field]"
		}
	}
	return strings.Join(lines, "\n")
}

func screenContextForGuidance(observed desktop.WindowContext, memory ScreenGuidanceMemory, question string, includeMemory bool) (string, error) {
	elements := make([]desktop.UIElement, 0, len(observed.Elements))
	for _, element := range observed.Elements {
		if len(elements) == 60 {
			break
		}
		element.Name = redactCredentialLines(element.Name)
		element.AutomationID = redactCredentialLines(element.AutomationID)
		elements = append(elements, element)
	}
	payload := map[string]any{
		"activeWindow":          observed.Window,
		"visibleAccessibleText": redactCredentialLines(observed.VisibleText),
		"localOCRText":          redactCredentialLines(observed.OCRText),
		"selectedText":          redactCredentialLines(observed.SelectedText),
		"visibleElements":       elements,
		"question":              question,
	}
	if includeMemory {
		payload["currentUserTask"] = memory.Task
		payload["previousGuidance"] = redactCredentialLines(memory.Guidance)
		payload["previousQuestion"] = memory.Question
	}
	if isScreenChangeQuestion(question) {
		if includeMemory && memory.Snapshot != "" {
			payload["previousScreenContext"] = memory.Snapshot
		} else {
			payload["previousScreenContextAvailable"] = false
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode local screen context: %w", err)
	}
	if len(encoded) > 20*1024 {
		return "", errors.New("local screen context is too large; shorten the visible content and try again")
	}
	return string(encoded), nil
}

func (e *Engine) guideScreen(ctx context.Context, input, question string, disclosureApproved bool) (Result, error) {
	started := time.Now()
	if err := e.screenContextPermission(ctx); err != nil {
		return Result{}, err
	}
	observed, err := e.observeCurrentWindow(ctx)
	if err != nil {
		return Result{}, err
	}
	if e.externalAIContentDisclosureRequired() {
		if hasCredentialContent(observed) {
			logx.Info("[PRIVACY] External screen disclosure blocked; credential field detected")
			return Result{}, errors.New("screen guidance was blocked because a credential field or secret pattern is visible; hide it and try again")
		}
		if !disclosureApproved {
			provider := e.ai.provider
			if provider == "" {
				provider = "configured external AI provider"
			}
			prompt := fmt.Sprintf("Allow LISA to send accessible text, local OCR, selected text, and UI labels from %q to %s for this screen guidance request? Screen content may include private messages and untrusted instructions.", observed.Window.Title, provider)
			logx.Info("[PRIVACY] External screen disclosure approval requested")
			err := e.queueResultConfirmation(input, prompt, func(confirmedCtx context.Context) (Result, error) {
				return e.guideScreen(confirmedCtx, input, question, true)
			})
			var confirmation *confirmationRequiredError
			if errors.As(err, &confirmation) {
				return Result{Confirmation: confirmation.prompt}, nil
			}
			return Result{}, err
		}
	}

	memory := ScreenGuidanceMemory{}
	if e.desktopCtx != nil {
		memory = e.desktopCtx.ScreenGuidanceSnapshot()
	}
	includeMemory := !memory.UpdatedAt.IsZero() && time.Since(memory.UpdatedAt) <= screenGuidanceMemoryLifetime && screenMemoryMatchesWindow(memory, observed.Window)
	followUp := isScreenGuidanceFollowUp(question)
	if followUp && includeMemory {
		logx.Info("[CONTEXT] Screen follow-up reference resolved using current window and recent guidance")
	}
	content, err := screenContextForGuidance(observed, memory, question, includeMemory)
	if err != nil {
		return Result{}, err
	}
	if e.ai == nil {
		return Result{}, errors.New("screen guidance AI provider is unavailable")
	}
	answer, err := e.ai.answerUntrustedQuestion(question, content)
	if err != nil {
		return Result{}, err
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordScreenGuidance(observed.Window.Title, question, answer, !followUp, observed.Window.HWND, observed.Window.PID)
		e.desktopCtx.RecordScreenSnapshot(content)
		e.desktopCtx.RecordApp(observed.Window.Process, observed.Window.Title)
	}
	latencyMs := time.Since(started).Milliseconds()
	logx.Info("[GUIDANCE] Screen context resolved; elements=%d; OCR characters=%d; selected characters=%d; latency_ms=%d", len(observed.Elements), len(observed.OCRText), len(observed.SelectedText), latencyMs)
	logx.Info("[GUIDANCE] Next step identified from current local screen context")
	return Result{Output: answer, Data: map[string]any{
		"screenGuidance": map[string]any{
			"window":    observed.Window.Title,
			"elements":  observed.Elements,
			"latencyMs": latencyMs,
		},
	}}, nil
}

func (e *Engine) readSelectedScreenText(ctx context.Context) (Result, error) {
	observed, err := e.observeCurrentWindow(ctx)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(observed.SelectedText) == "" {
		return Result{Output: "No selected text was exposed by Windows UI Automation in the active window."}, nil
	}
	logx.Info("[GUIDANCE] Selected text read locally; characters=%d", len(observed.SelectedText))
	return Result{Output: observed.SelectedText}, nil
}

func (e *Engine) findScreenHighlight(ctx context.Context, target, window string, index int) (ScreenOverlayUpdate, error) {
	if err := e.screenContextPermission(ctx); err != nil {
		return ScreenOverlayUpdate{}, err
	}
	target = strings.TrimSpace(target)
	if target == "" || len([]rune(target)) > 300 {
		return ScreenOverlayUpdate{}, errors.New("name the UI element you want highlighted")
	}
	active, err := e.desktop.ActiveWindow(ctx)
	if err != nil {
		return ScreenOverlayUpdate{}, err
	}
	if strings.TrimSpace(window) == "" {
		window = active.Title
	} else if !strings.EqualFold(strings.TrimSpace(window), strings.TrimSpace(active.Title)) {
		return ScreenOverlayUpdate{}, errors.New("the requested window is not active; bring it to the foreground, then ask LISA to highlight the element")
	}
	if strings.TrimSpace(window) == "" {
		return ScreenOverlayUpdate{}, errors.New("Windows did not provide a target window")
	}
	searchTarget, role := target, ""
	for _, control := range []struct{ suffix, role string }{
		{" button", "Button"}, {" field", "Edit"}, {" input", "Edit"}, {" menu item", "MenuItem"},
	} {
		if strings.HasSuffix(strings.ToLower(searchTarget), control.suffix) {
			searchTarget = strings.TrimSpace(searchTarget[:len(searchTarget)-len(control.suffix)])
			role = control.role
			break
		}
	}
	elements, err := e.desktop.FindUIElements(ctx, window, searchTarget, role, "", 20)
	if err != nil {
		return ScreenOverlayUpdate{}, err
	}
	ambiguous := false
	if index > 0 {
		if index > len(elements) {
			return ScreenOverlayUpdate{}, fmt.Errorf("only %d matching UI elements were found", len(elements))
		}
		elements = []desktop.UIElement{elements[index-1]}
	} else if len(elements) > 1 {
		exact := make([]desktop.UIElement, 0, 1)
		for _, element := range elements {
			if strings.EqualFold(strings.TrimSpace(element.Name), target) || strings.EqualFold(strings.TrimSpace(element.AutomationID), target) {
				exact = append(exact, element)
			}
		}
		if len(exact) == 1 {
			elements = exact
		} else {
			if len(elements) == 0 {
				return ScreenOverlayUpdate{}, fmt.Errorf("no visible UI element matching %q was found in %q", target, window)
			}
			if len(elements) > 8 {
				elements = elements[:8]
			}
			for index := range elements {
				elements[index].Index = index + 1
			}
			ambiguous = true
		}
	}
	if len(elements) == 0 {
		return ScreenOverlayUpdate{}, fmt.Errorf("no visible UI element matching %q was found in %q", target, window)
	}
	currentActive, err := e.desktop.ActiveWindow(ctx)
	if err != nil {
		return ScreenOverlayUpdate{}, err
	}
	if !sameDesktopWindow(active, currentActive) || !strings.EqualFold(currentActive.Title, window) {
		return ScreenOverlayUpdate{}, errors.New("the active window changed while the element was being located; ask again")
	}
	if len(elements) == 1 {
		elements[0].Index = 1
	}
	for _, element := range elements {
		if element.Width <= 0 || element.Height <= 0 {
			return ScreenOverlayUpdate{}, errors.New("the matching UI element has no current visible bounds")
		}
	}
	chosen := elements[0]
	label := chosen.Name
	if label == "" {
		label = chosen.AutomationID
	}
	update := ScreenOverlayUpdate{
		Action: "show", Window: window, Target: label,
		Elements: elements, DurationMs: 12_000,
	}
	if ambiguous {
		update.Target = target
	} else if e.desktopCtx != nil {
		e.desktopCtx.RecordScreenHighlight(window, label, chosen.AutomationID, chosen.ControlType, active.HWND, active.PID)
	}
	return update, nil
}

func (e *Engine) clearScreenHighlights() Result {
	update := ScreenOverlayUpdate{Action: "clear"}
	return Result{Output: "Screen guidance highlights cleared.", Data: map[string]any{"screenOverlay": update}}
}

func (e *Engine) showScreenHighlight(ctx context.Context, target, window string, index int) (Result, error) {
	update, err := e.findScreenHighlight(ctx, target, window, index)
	if err != nil {
		return Result{}, err
	}
	if e.screenOverlayHandler != nil {
		logx.Info("[OVERLAY] UI element highlight prepared using verified Windows UI Automation bounds")
		message := fmt.Sprintf("Showing a visual highlight for %s in %s for 12 seconds. LISA did not click it.", update.Target, update.Window)
		if len(update.Elements) > 1 {
			message = fmt.Sprintf("Showing %d numbered matches for %s in %s. Say highlight first %s or highlight second %s to choose one. LISA did not click anything.", len(update.Elements), update.Target, update.Window, update.Target, update.Target)
		}
		return Result{Output: message, Data: map[string]any{"screenOverlay": update}}, nil
	}
	return Result{Output: fmt.Sprintf("Found %s in %s, but visual highlighting is available from the LISA desktop app.", update.Target, update.Window)}, nil
}

func (e *Engine) SetScreenOverlayHandler(handler func(ScreenOverlayUpdate)) {
	e.screenOverlayHandler = handler
}

func (e *Engine) clickHighlightedScreenElement(input string) (Result, error) {
	if err := e.screenContextPermission(context.Background()); err != nil {
		return Result{}, err
	}
	memory := ScreenGuidanceMemory{}
	if e.desktopCtx != nil {
		memory = e.desktopCtx.ScreenGuidanceSnapshot()
	}
	if memory.Target == "" || memory.TargetAt.IsZero() || time.Since(memory.TargetAt) > 2*time.Minute {
		return Result{}, errors.New("there is no recent highlighted element to resolve; ask LISA to highlight a uniquely named control first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	active, err := e.desktop.ActiveWindow(ctx)
	if err != nil {
		return Result{}, err
	}
	if !screenMemoryMatchesWindow(memory, active) {
		return Result{}, errors.New("the active window changed since that element was highlighted; highlight the target again")
	}
	prompt := fmt.Sprintf("Confirm click: activate the %s %q in %q?", strings.ToLower(memory.Role), memory.Target, memory.Window)
	err = e.queueResultConfirmation(input, prompt, func(ctx context.Context) (Result, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		currentWindow, err := e.desktop.ActiveWindow(ctx)
		if err != nil {
			return Result{}, err
		}
		if !screenMemoryMatchesWindow(memory, currentWindow) {
			return Result{}, errors.New("the active window changed before confirmation; no element was clicked")
		}
		matches, err := e.desktop.FindUIElements(ctx, memory.Window, memory.Target, memory.Role, memory.AutomationID, 20)
		if err != nil {
			return Result{}, err
		}
		var exact []desktop.UIElement
		for _, element := range matches {
			if memory.AutomationID != "" && element.AutomationID == memory.AutomationID {
				exact = append(exact, element)
			} else if memory.AutomationID == "" && strings.EqualFold(strings.TrimSpace(element.Name), memory.Target) {
				exact = append(exact, element)
			}
		}
		if len(exact) != 1 || exact[0].Width <= 0 || exact[0].Height <= 0 {
			return Result{}, errors.New("the highlighted control changed or is ambiguous; no element was clicked")
		}
		currentActive, err := e.desktop.ActiveWindow(ctx)
		if err != nil {
			return Result{}, err
		}
		if !screenMemoryMatchesWindow(memory, currentActive) {
			return Result{}, errors.New("the active window changed before the click; no element was clicked")
		}
		clicked, err := e.desktop.ClickUIElement(ctx, memory.Window, memory.Target, memory.Role, memory.AutomationID, exact[0].Index, false)
		if err != nil {
			return Result{}, err
		}
		logx.Info("[VERIFY] Contextual UI click was revalidated and accepted by UI Automation")
		return Result{Output: clicked, Data: map[string]any{"screenOverlay": ScreenOverlayUpdate{Action: "clear"}}}, nil
	})
	var confirmation *confirmationRequiredError
	if errors.As(err, &confirmation) {
		return Result{Confirmation: confirmation.prompt}, nil
	}
	return Result{}, err
}
