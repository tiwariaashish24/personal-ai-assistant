package engine

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lisa/internal/desktop"
	"lisa/internal/integrations"
)

var (
	reOpenSiteInBrowserPlay  = regexp.MustCompile(`(?i)^open\s+(?:youtube|you\s*tube|you\s*to)\s+in\s+(chrome|edge|brave|firefox|opera|vivaldi)\s+(?:and\s+)?(?:play|search)\s+(.+)$`)
	reOpenSiteInBrowser      = regexp.MustCompile(`(?i)^open\s+(.+?)\s+in\s+(chrome|edge|brave|firefox|opera|vivaldi)$`)
	reOpenBrowserYouTubePlay = regexp.MustCompile(`(?i)^open\s+(chrome|edge|brave|firefox|opera|vivaldi)\s+(?:and\s+)?(?:navigate\s+(?:to\s+)?|open\s+|go\s+to\s+)(?:youtube|you\s*tube|you\s*to)\s+(?:and\s+)?(?:play|search)\s+(.+)$`)
	reOpenBrowserSite        = regexp.MustCompile(`(?i)^open\s+(chrome|edge|brave|firefox|opera|vivaldi)\s+(?:and\s+)?(?:navigate\s+(?:to\s+)?|open\s+|go\s+to\s+)(.+)$`)
	reOpenBrowserPlay        = regexp.MustCompile(`(?i)^open\s+(chrome|edge|brave|firefox|opera|vivaldi)\s+(?:and\s+)?(?:play|search)\s+(.+)$`)
	reOpenYouTubePlay        = regexp.MustCompile(`(?i)^open\s+(?:youtube|you\s*tube|you\s*to)\s+(?:and\s+)?(?:play|search)\s+(.+)$`)
	reNavigateSite           = regexp.MustCompile(`(?i)^(?:navigate\s+(?:to\s+)?|go\s+to\s+)(.+)$`)
	reSetVolume              = regexp.MustCompile(`(?i)^(?:set\s+)?volume\s+(?:to\s+)?(\d{1,3})\s*%?$`)
	reSetBrightness          = regexp.MustCompile(`(?i)^(?:set\s+)?brightness\s+(?:to\s+)?(\d{1,3})\s*%?$`)
	rePlayPlatform           = regexp.MustCompile(`(?i)^(?:play|search)\s+(.+?)\s+on\s+(youtube|spotify|windows\s+media\s+player|media\s+player|vlc)$`)
	reHinglishPlayPlatform   = regexp.MustCompile(`(?i)^(youtube|spotify|vlc)\s+(?:par|pe)\s+(.+?)\s+(?:chalao|lagao|bajao|play\s+karo)$`)
	reHinglishPlaySong       = regexp.MustCompile(`(?i)^(.+?)\s+(?:gaana|song|music)\s+(?:chalao|lagao|bajao)$`)
	rePlaySongDirect         = regexp.MustCompile(`(?i)^play\s+(.+)$`)
	reSearchGoogle           = regexp.MustCompile(`(?i)^search\s+(?:google\s+(?:for\s+)?|for\s+)(.+)$`)
	reMoveThisFile           = regexp.MustCompile(`(?i)^move\s+(?:this\s+file|it)\s+to\s+(.+)$`)
	reRenameItTo             = regexp.MustCompile(`(?i)^rename\s+(?:it|this(?:\s+file)?)\s+(?:to\s+)?(.+)$`)
	reMoveNamedFile          = regexp.MustCompile(`(?i)^move\s+file\s+(.+?)\s+to\s+(.+)$`)
	reRenameNamedFile        = regexp.MustCompile(`(?i)^rename\s+file\s+(.+?)\s+to\s+(.+)$`)
	reSelectOrdinal          = regexp.MustCompile(`(?i)^select\s+(?:the\s+)?(first|second|third|fourth|fifth|1st|2nd|3rd|4th|5th|\d+)\s+(?:option|item|result|tab)?$`)
	reSelectOptionNum        = regexp.MustCompile(`(?i)^select\s+option\s+(\d+|first|second|third|fourth|fifth)$`)
	reTypeText               = regexp.MustCompile(`(?i)^type\s+(.+)$`)
	reTypeIntoField          = regexp.MustCompile(`(?i)^(?:type|enter|write)\s+["']?(.+?)["']?\s+(?:in|into)\s+(?:the\s+)?(.+)$`)
	reFillField              = regexp.MustCompile(`(?i)^fill\s+(?:the\s+)?(.+?)\s+(?:with|as)\s+["']?(.+?)["']?$`)
	reHinglishFillField      = regexp.MustCompile(`(?i)^(.+?)\s+(?:me|mein|par|pe)\s+["']?(.+?)["']?\s+(?:likho|type\s+karo|bharo|enter\s+karo)$`)
	reClickAtCoords          = regexp.MustCompile(`(?i)^(double[\s-]+click|right[\s-]+click|middle[\s-]+click|click)\s+(?:at\s+)?(-?\d+)\s*[, ]\s*(-?\d+)$`)
	reMoveMouseCoords        = regexp.MustCompile(`(?i)^move\s+(?:the\s+)?(?:mouse|cursor)\s+(?:to\s+)?(-?\d+)\s*[, ]\s*(-?\d+)$`)
	reDragCoords             = regexp.MustCompile(`(?i)^drag\s+(?:from\s+)?(-?\d+)\s*[, ]\s*(-?\d+)\s+to\s+(-?\d+)\s*[, ]\s*(-?\d+)$`)
	reClickTarget            = regexp.MustCompile(`(?i)^(double[\s-]+click|right[\s-]+click|middle[\s-]+click|left[\s-]+click|click)\s+(?:on\s+)?(?:the\s+)?(.+)$`)
	reHinglishClickTarget    = regexp.MustCompile(`(?i)^(?:is\s+)?(.+?)\s+(?:par|pe)\s+(double[\s-]+click|right[\s-]+click|middle[\s-]+click|click)\s+(?:karo|kar|maro|dabao)$`)
	reScrollCommand          = regexp.MustCompile(`(?i)^(keep\s+scrolling|continuously\s+scroll|smoothly\s+scroll|smooth\s+scroll|scroll)\s+(?:to\s+(?:the\s+)?)?(up|down|left|right|top|bottom)(?:\s+(slowly|slow|fast|smoothly|smooth))?(?:\s+(?:by\s+)?(\d{1,2})(?:\s+(?:units?|lines?|ticks?|steps?))?)?(?:\s+(slowly|slow|fast|smoothly|smooth))?$`)
	reHinglishScroll         = regexp.MustCompile(`(?i)^(neeche|niche|upar|daaye|daye|baaye|baye|left|right|sabse\s+upar|sabse\s+neeche|sabse\s+niche)\s+(?:scroll\s+karo|scroll\s+kar|jao)$`)
	reObserveWindow          = regexp.MustCompile(`(?i)^observe\s+window\s+(.+)$`)
	reHighlightScreenElement = regexp.MustCompile(`(?i)^highlight\s+(?:the\s+)?(?:(first|second|third|fourth|fifth|[1-9]\d*)\s+)?(.+?)(?:\s+in\s+(.+))?$`)
	rePressKey               = regexp.MustCompile(`(?i)^press\s+(.+)$`)
	reCopyText               = regexp.MustCompile(`(?i)^copy\s+text\s+(.+)$`)
	rePasteText              = regexp.MustCompile(`(?i)^paste\s+text\s+(.+)$`)
	reHinglishOpen           = regexp.MustCompile(`(?i)^(.+?)\s+(?:kholo|khol|chalu\s+karo|chalao|open\s+karo)$`)
	reHinglishClose          = regexp.MustCompile(`(?i)^(.+?)\s+(?:band\s+karo|band\s+kar|close\s+karo)$`)
)

// IsIncompleteTranscript returns true for truncated/unstable fragments that end
// mid-clause so speculative incremental speech never misfires incomplete commands.
func IsIncompleteTranscript(input string) bool {
	lower := strings.ToLower(strings.TrimSpace(strings.TrimRight(input, ".!?")))
	if lower == "" {
		return true
	}
	incompleteExact := map[string]bool{
		"open": true, "close": true, "launch": true, "start": true,
		"minimize": true, "maximize": true, "restore": true, "restart": true,
		"focus": true, "switch": true, "switch to": true, "navigate": true,
		"navigate to": true, "go to": true, "play": true, "search": true,
		"search for": true, "send": true, "send message": true,
		"send message to": true, "send whatsapp to": true, "type": true,
		"click": true, "press": true, "move": true, "move this file": true,
		"move this file to": true, "rename": true, "rename it": true,
		"rename it to": true, "set volume": true, "set volume to": true,
		"set brightness": true, "set brightness to": true, "kholo": true,
	}
	if incompleteExact[lower] {
		return true
	}
	for _, trailing := range []string{" to", " in", " on", " for", " with", " saying", " and", " then", " named"} {
		if strings.HasSuffix(lower, trailing) && len(strings.Fields(lower)) <= 5 {
			return true
		}
	}
	return false
}

func matchWhatsAppIntent(input string) (contact, body string, matched bool) {
	cleaned := strings.TrimSpace(input)
	lower := strings.ToLower(cleaned)
	if !strings.Contains(lower, "whatsapp") {
		return "", "", false
	}
	if lower == "whatsapp" || lower == "open whatsapp" || lower == "launch whatsapp" || lower == "whatsapp kholo" {
		return "", "", true
	}

	working := cleaned
	if strings.HasPrefix(strings.ToLower(working), "open whatsapp and ") {
		working = strings.TrimSpace(working[len("open whatsapp and "):])
	} else if strings.HasPrefix(strings.ToLower(working), "open whatsapp then ") {
		working = strings.TrimSpace(working[len("open whatsapp then "):])
	}

	lowerWorking := strings.ToLower(working)
	for _, splitWord := range []string{" saying ", " with text ", " that says ", " that "} {
		if idx := strings.Index(lowerWorking, splitWord); idx > 0 {
			body = strings.TrimSpace(working[idx+len(splitWord):])
			working = strings.TrimSpace(working[:idx])
			lowerWorking = strings.ToLower(working)
			break
		}
	}

	prefixes := []string{
		"search for ",
		"search ",
		"find ",
		"open chat with ",
		"chat with ",
		"send a message on whatsapp to ",
		"send message on whatsapp to ",
		"send a message on whatsapp for ",
		"send message on whatsapp for ",
		"send a whatsapp message to ",
		"send whatsapp message to ",
		"send a whatsapp to ",
		"send whatsapp to ",
		"send a message on whatsapp ",
		"send message on whatsapp ",
		"send a whatsapp message ",
		"send whatsapp message ",
		"send a whatsapp ",
		"send whatsapp ",
		"message on whatsapp to ",
		"message on whatsapp ",
	}
	for _, pfx := range prefixes {
		if strings.HasPrefix(lowerWorking, pfx) {
			candidate := strings.TrimSpace(working[len(pfx):])
			for _, sfx := range []string{" on whatsapp", " in whatsapp", " chat on whatsapp", " chat"} {
				if strings.HasSuffix(strings.ToLower(candidate), sfx) {
					candidate = strings.TrimSpace(candidate[:len(candidate)-len(sfx)])
				}
			}
			// Guard against matching unrelated words when prefixed by generic search/find
			if (pfx == "search " || pfx == "search for " || pfx == "find " || pfx == "open chat with " || pfx == "chat with ") &&
				!strings.Contains(lower, "whatsapp") {
				continue
			}
			if pfx == "search " || pfx == "search for " || pfx == "find " || pfx == "open chat with " || pfx == "chat with " {
				// Only accept generic prefix if either stripped "open whatsapp and/then" or ended with whatsapp
				hadWaScope := strings.HasPrefix(lower, "open whatsapp and ") ||
					strings.HasPrefix(lower, "open whatsapp then ") ||
					strings.HasSuffix(lower, " on whatsapp") ||
					strings.HasSuffix(lower, " in whatsapp")
				if !hadWaScope {
					continue
				}
			}
			contact = candidate
			return contact, body, true
		}
	}

	if strings.HasPrefix(lowerWorking, "open ") && strings.HasSuffix(lowerWorking, " on whatsapp") {
		candidate := strings.TrimSpace(working[len("open ") : len(working)-len(" on whatsapp")])
		candidate = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(candidate, " chat"), " Chat"))
		if candidate != "" {
			return candidate, body, true
		}
	}

	if strings.HasPrefix(lowerWorking, "whatsapp ") {
		candidate := strings.TrimSpace(working[len("whatsapp "):])
		if candidate != "" && !strings.EqualFold(candidate, "kholo") {
			return candidate, body, true
		}
	}

	if lowerWorking == "send a message on whatsapp" ||
		lowerWorking == "send message on whatsapp" ||
		lowerWorking == "send a whatsapp message" ||
		lowerWorking == "send whatsapp message" ||
		lowerWorking == "send whatsapp" {
		return "", body, true
	}

	if strings.HasPrefix(lowerWorking, "message ") && strings.HasSuffix(lowerWorking, " on whatsapp") {
		contact = strings.TrimSpace(working[len("message ") : len(working)-len(" on whatsapp")])
		return contact, body, true
	}

	return "", "", false
}

func parseOrdinalIndex(token string) int {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "first", "1st", "1":
		return 1
	case "second", "2nd", "2":
		return 2
	case "third", "3rd", "3":
		return 3
	case "fourth", "4th", "4":
		return 4
	case "fifth", "5th", "5":
		return 5
	default:
		n, err := strconv.Atoi(token)
		if err == nil && n > 0 {
			return n
		}
		return 0
	}
}

func isValidRecipientCandidate(contact string) bool {
	c := strings.ToLower(strings.TrimSpace(contact))
	if c == "" {
		return false
	}
	switch c {
	case "someone", "some one", "anybody", "anyone", "person", "friend":
		return false
	}
	return len([]rune(c)) >= 2
}

// tryFastLocalCommand preserves compatibility for existing callers and tests.
func (e *Engine) tryFastLocalCommand(input string) (Result, bool, error) {
	return e.tryFastLocalCommandCtx(context.Background(), input)
}

func (e *Engine) fastDeviceAction(ctx context.Context, input, action, value string) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "device_control", "*", "Allow LISA to perform this device action?", false, func(actionCtx context.Context) (string, error) {
		return runDeviceControlContext(actionCtx, action, value)
	})
}

func (e *Engine) fastDeviceScript(ctx context.Context, input, script string, forceConfirmation bool, prompt string) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "device_control", "*", prompt, forceConfirmation, func(actionCtx context.Context) (string, error) {
		return runPowerShellDeviceScriptContext(actionCtx, script)
	})
}

func (e *Engine) fastAuthorizedScript(ctx context.Context, input, permission, prompt string, forceConfirmation bool, script string) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, permission, "*", prompt, forceConfirmation, func(actionCtx context.Context) (string, error) {
		return runPowerShellDeviceScriptContext(actionCtx, script)
	})
}

func (e *Engine) fastUIAction(ctx context.Context, input string, forceConfirmation bool, prompt string, action func(context.Context) (string, error)) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "ui_automation", "*", prompt, forceConfirmation, action)
}

func (e *Engine) fastClipboardAction(ctx context.Context, input string, action func(context.Context) (string, error)) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "clipboard", "*", "Allow LISA to access the clipboard?", false, action)
}

// tryFastLocalCommandCtx handles deterministic voice/desktop commands directly
// in Go without waiting for an LLM round-trip.
func (e *Engine) tryFastLocalCommandCtx(ctx context.Context, input string) (Result, bool, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, true, err
	}
	cleaned := cleanVoiceCommand(input)
	lower := strings.ToLower(cleaned)
	if lower == "" {
		return Result{}, false, nil
	}
	memory := ScreenGuidanceMemory{}
	if e.desktopCtx != nil {
		memory = e.desktopCtx.ScreenGuidanceSnapshot()
	}
	hasRecentScreenContext := !memory.UpdatedAt.IsZero() && time.Since(memory.UpdatedAt) <= screenGuidanceMemoryLifetime
	if question, readSelection, matched := screenGuidanceQuestion(cleaned, hasRecentScreenContext); matched {
		if readSelection {
			result, err := e.readSelectedScreenText(ctx)
			return result, true, err
		}
		result, err := e.guideScreen(ctx, input, question, false)
		return result, true, err
	}
	switch lower {
	case "clear highlights", "clear highlight", "hide guidance overlay", "stop highlighting":
		return e.clearScreenHighlights(), true, nil
	}
	if match := reHighlightScreenElement.FindStringSubmatch(cleaned); len(match) == 4 {
		index := parseOrdinalIndex(match[1])
		target, window := unquoteScreenHighlightPart(match[2]), unquoteScreenHighlightPart(match[3])
		result, err := e.showScreenHighlight(ctx, target, window, index)
		return result, true, err
	}
	if lower == "check screen observation permission" {
		if e.desktop == nil || !e.desktop.Available() {
			return Result{}, true, errors.New("screen observation is only available on Windows")
		}
		allowed, err := e.permissionAllowed("ui_automation", "*")
		if err != nil {
			return Result{}, true, err
		}
		if !allowed {
			return Result{}, true, errors.New("screen observation requires an Allow decision for Windows UI Automation")
		}
		return Result{Output: "Screen observation permission is available.", Data: map[string]any{"permitted": true}}, true, nil
	}
	if matches := reObserveWindow.FindStringSubmatch(cleaned); len(matches) == 2 {
		if e.desktop == nil || !e.desktop.Available() {
			return Result{}, true, errors.New("screen context observation is only available on Windows")
		}
		allowed, err := e.permissionAllowed("ui_automation", "*")
		if err != nil {
			return Result{}, true, err
		}
		if !allowed {
			return Result{}, true, errors.New("Windows UI Automation is not permitted")
		}
		observed, err := e.desktop.ObserveWindowContext(ctx, strings.TrimSpace(matches[1]), 60)
		if err != nil {
			return Result{}, true, err
		}
		return Result{
			Output: "Local screen context updated.",
			Data:   map[string]any{"screenContext": observed},
		}, true, nil
	}

	// Power transitions are handled locally and always require a second confirmation.
	powerAction, powerVerb := "", ""
	switch lower {
	case "shutdown", "shut down", "shutdown pc", "shut down pc", "shutdown laptop", "shut down laptop", "turn off pc", "turn off laptop":
		powerAction, powerVerb = "shutdown_pc", "shut down"
	case "restart pc", "restart laptop", "reboot", "reboot pc", "reboot laptop":
		powerAction, powerVerb = "restart_pc", "restart"
	}
	if powerAction != "" {
		prompt := "Are you sure you want to " + powerVerb + " this PC?"
		out, err := e.executeAuthorizedOperation(ctx, input, "device_control", "*", prompt, true, func(actionCtx context.Context) (string, error) {
			return runDeviceControlContext(actionCtx, powerAction, "")
		})
		if err != nil {
			var required *confirmationRequiredError
			if errors.As(err, &required) {
				return Result{Confirmation: required.prompt}, true, nil
			}
			return Result{}, true, err
		}
		return Result{Output: out}, true, nil
	}

	// -1. Immediate Stop / Cancel / Abort
	switch lower {
	case "stop", "stop all", "stop everything", "cancel", "cancel all", "abort", "emergency stop",
		"ruko", "roko", "band karo", "रुक जाओ", "रुको":
		cancelled := e.CancelAll()
		if cancelled == 0 {
			return Result{Output: "Stopped."}, true, nil
		}
		return Result{Output: fmt.Sprintf("Stopped %d running task(s).", cancelled)}, true, nil
	}

	// 0a. "open youtube in <browser> and play <song>"
	if m := reOpenSiteInBrowserPlay.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		query := strings.TrimSpace(m[2])
		out, err := e.playMediaRequest(ctx, query, browser, strings.Contains(lower, "simultaneous"))
		return Result{Output: out}, true, err
	}

	// 0b. "open <site> in <browser>"
	if m := reOpenSiteInBrowser.FindStringSubmatch(cleaned); len(m) == 3 {
		site := strings.TrimSpace(m[1])
		browser := strings.ToLower(strings.TrimSpace(m[2]))
		targetURL, ok := webAppURL(site)
		if !ok && strings.Contains(site, ".") && !strings.Contains(site, " ") {
			targetURL = site
			if !strings.HasPrefix(strings.ToLower(site), "http") {
				targetURL = "https://" + site
			}
			ok = true
		}
		if ok {
			res, err := e.browseContext(ctx, input, browser, targetURL)
			return res, true, err
		}
	}

	// 0c. "open <browser> and navigate youtube and play <song>"
	if m := reOpenBrowserYouTubePlay.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		query := strings.TrimSpace(m[2])
		out, err := e.playMediaRequest(ctx, query, browser, strings.Contains(lower, "simultaneous"))
		return Result{Output: out}, true, err
	}

	// 0d. "open <browser> and play <song>"
	if m := reOpenBrowserPlay.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		query := strings.TrimSpace(m[2])
		out, err := e.playMediaRequest(ctx, query, browser, strings.Contains(lower, "simultaneous"))
		return Result{Output: out}, true, err
	}

	// 0e. "open youtube and play <song>"
	if m := reOpenYouTubePlay.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		out, err := e.playMediaRequest(ctx, query, "youtube", strings.Contains(lower, "simultaneous"))
		return Result{Output: out}, true, err
	}

	// 0f. "open <browser> and navigate/open <site>"
	if m := reOpenBrowserSite.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		site := strings.TrimSpace(m[2])
		targetURL, ok := webAppURL(site)
		if !ok && strings.Contains(site, ".") && !strings.Contains(site, " ") {
			if !strings.HasPrefix(strings.ToLower(site), "http") {
				targetURL = "https://" + site
			} else {
				targetURL = site
			}
			ok = true
		}
		if ok {
			res, err := e.browseContext(ctx, input, browser, targetURL)
			return res, true, err
		}
	}

	// 0g. WhatsApp voice intents (validates recipient & remembers context)
	if contact, body, matched := matchWhatsAppIntent(cleaned); matched {
		// If an E.164 phone number is targeted and cloud API is configured, defer to AI confirmation tool
		if strings.HasPrefix(contact, "+") || (len(contact) > 0 && contact[0] >= '0' && contact[0] <= '9') {
			if e.integrations != nil && e.integrations.WhatsAppConfigured() {
				return Result{}, false, nil
			}
		}
		if isValidRecipientCandidate(contact) && body != "" {
			client, err := e.desktopAvailable(desktop.WhatsApp)
			if err != nil {
				return Result{}, true, err
			}
			prompt := fmt.Sprintf("Send this WhatsApp message to %s?\n\n%s", contact, body)
			output, err := e.runDesktopConfirmedContext(input, integrations.WhatsAppDesktop, "default", "send_message", contact, prompt, func(actionCtx context.Context) (string, error) {
				if err := client.WhatsAppSend(actionCtx, contact, body); err != nil {
					return "", err
				}
				if e.desktopCtx != nil {
					e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
					e.desktopCtx.RecordContact(contact, body)
					e.desktopCtx.RecordWhatsAppDraft(contact, "")
				}
				return fmt.Sprintf("Sent and verified WhatsApp message to %s.", contact), nil
			})
			if err != nil {
				var confirmation *confirmationRequiredError
				if errors.As(err, &confirmation) {
					return Result{Confirmation: confirmation.prompt}, true, nil
				}
				return Result{}, true, err
			}
			return Result{Output: output}, true, nil
		}
		// Search / open contact chat without sending when contact is valid and body is empty
		if isValidRecipientCandidate(contact) && body == "" {
			if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
				if sErr := client.WhatsAppSearch(ctx, contact); sErr != nil {
					return Result{}, true, sErr
				}
				if e.desktopCtx != nil {
					e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
				}
				return Result{Output: fmt.Sprintf("Opened WhatsApp chat for %s.", contact)}, true, nil
			}
		}
		if strings.Contains(strings.ToLower(cleaned), "send") && !isValidRecipientCandidate(contact) {
			return Result{Output: "Who should I send the WhatsApp message to?"}, true, nil
		}
		if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
			output, err := e.openWhatsAppDesktopInput(ctx, input, client)
			return Result{Output: output}, true, err
		}
		return Result{}, true, errors.New("WhatsApp Desktop automation is unavailable; no browser adapter was selected")
	}

	// Chained multi-step commands ("... and then ...", "...; ...", or compound "... and <verb> ...")
	if parts := splitMultiStepCommands(cleaned); len(parts) > 1 {
		var outputs []string
		for _, part := range parts {
			if ctx.Err() != nil {
				return Result{}, true, ctx.Err()
			}
			res, handled, err := e.tryFastLocalCommandCtx(ctx, part)
			if !handled {
				// Let full AI multi-step planner handle compound requests with open-ended clauses
				if len(outputs) == 0 {
					return Result{}, false, nil
				}
				return Result{}, true, fmt.Errorf("completed first steps (%s), could not route step %q directly", strings.Join(outputs, "; "), part)
			}
			if err != nil {
				return Result{}, true, err
			}
			if strings.TrimSpace(res.Confirmation) != "" {
				e.rekeyConfirmation(part, cleaned)
				e.rekeyConfirmation(cleaned, input)
				if len(outputs) > 0 {
					res.Confirmation = strings.Join(outputs, " ") + "\n" + res.Confirmation
				}
				return res, true, nil
			}
			if strings.TrimSpace(res.Output) != "" {
				outputs = append(outputs, res.Output)
			}
		}
		return Result{Output: strings.Join(outputs, " ")}, true, nil
	}

	// Contextual commands ("open it", "close this", "move this file", "rename it", "send it", "undo", "previous app", "scroll", "select")
	if res, handled, err := e.tryContextualCommand(ctx, cleaned, lower); handled {
		return res, true, err
	}

	// Follow-up or standalone "send a message [saying <text>]" using last active contact context
	if lower == "send a message" || lower == "send message" ||
		strings.HasPrefix(lower, "send a message ") || strings.HasPrefix(lower, "send message ") {
		msgBody := ""
		for _, sep := range []string{" saying ", " that says ", " with text "} {
			if idx := strings.Index(lower, sep); idx > 0 {
				msgBody = strings.TrimSpace(cleaned[idx+len(sep):])
				break
			}
		}
		lastContact := ""
		if e.desktopCtx != nil {
			lastContact = e.desktopCtx.LastContact
		}
		if lastContact != "" && msgBody != "" {
			client, cErr := e.desktopAvailable(desktop.WhatsApp)
			if cErr != nil {
				return Result{}, true, cErr
			}
			prompt := fmt.Sprintf("Send this WhatsApp message to %s?\n\n%s", lastContact, msgBody)
			output, sendErr := e.runDesktopConfirmedContext(cleaned, integrations.WhatsAppDesktop, "default", "send_message", lastContact, prompt, func(actionCtx context.Context) (string, error) {
				if err := client.WhatsAppSend(actionCtx, lastContact, msgBody); err != nil {
					return "", err
				}
				if e.desktopCtx != nil {
					e.desktopCtx.RecordConversation("WhatsApp", lastContact, lastContact)
					e.desktopCtx.RecordContact(lastContact, msgBody)
					e.desktopCtx.RecordWhatsAppDraft(lastContact, "")
				}
				return fmt.Sprintf("Sent and verified WhatsApp message to %s.", lastContact), nil
			})
			if sendErr != nil {
				var confirmation *confirmationRequiredError
				if errors.As(sendErr, &confirmation) {
					return Result{Confirmation: confirmation.prompt}, true, nil
				}
				return Result{}, true, sendErr
			}
			return Result{Output: output}, true, nil
		}
		if lastContact != "" {
			return Result{Output: fmt.Sprintf("What message would you like to send to %s?", lastContact)}, true, nil
		}
		return Result{Output: "Who would you like to message, and what should it say?"}, true, nil
	}

	// 1. Direct "open <folder/app/webapp/discovered-app>"
	if strings.HasPrefix(lower, "open ") {
		rawTarget := strings.TrimSpace(cleaned[len("open "):])
		target := strings.ToLower(rawTarget)
		switch target {
		case "desktop", "downloads", "documents", "pictures", "music", "videos", "home":
			out, err := e.fastDeviceAction(ctx, input, "open_folder", target)
			if err == nil && e.desktopCtx != nil {
				if home, hErr := os.UserHomeDir(); hErr == nil {
					e.desktopCtx.RecordFolder(filepath.Join(home, strings.Title(target)))
				}
			}
			return Result{Output: out}, true, err
		case "file explorer", "files":
			target = "explorer"
		case "task manager":
			target = "taskmanager"
		case "snipping tool":
			target = "snippingtool"
		case "vs code", "visual studio code":
			target = "vscode"
		}
		out, err := e.launchWithDiscoveryInput(ctx, input, target)
		if err == nil || errors.As(err, new(*confirmationRequiredError)) {
			return Result{Output: out}, true, err
		}
	}

	// 1b. Hinglish "<app> kholo" / "<app> band karo"
	if m := reHinglishOpen.FindStringSubmatch(cleaned); len(m) == 2 {
		appName := strings.TrimSpace(m[1])
		if appName != "" {
			out, err := e.launchWithDiscoveryInput(ctx, input, appName)
			return Result{Output: out}, true, err
		}
	}
	if m := reHinglishClose.FindStringSubmatch(cleaned); len(m) == 2 {
		appName := strings.TrimSpace(m[1])
		if strings.EqualFold(appName, "scroll") || strings.EqualFold(appName, "scrolling") {
			if e.stopContinuousScroll() {
				return Result{Output: "Stopped scrolling."}, true, nil
			}
			return Result{Output: "No continuous scroll is active."}, true, nil
		}
		if appName != "" {
			out, err := e.manageApplicationContext(ctx, input, "close", appName)
			return Result{Output: out}, true, err
		}
	}

	// 1c. Single-word direct app or website trigger
	switch lower {
	case "whatsapp":
		if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
			output, err := e.openWhatsAppDesktopInput(ctx, input, client)
			return Result{Output: output}, true, err
		}
		return Result{}, true, errors.New("WhatsApp Desktop automation is unavailable; no browser adapter was selected")
	case "youtube":
		res, err := e.browseContext(ctx, input, "", "https://www.youtube.com")
		return res, true, err
	case "gmail", "calendar", "settings", "downloads":
		if lower == "downloads" {
			out, err := e.fastDeviceAction(ctx, input, "open_folder", "downloads")
			return Result{Output: out}, true, err
		}
		out, err := e.launchWithDiscoveryInput(ctx, input, lower)
		return Result{Output: out}, true, err
	case "chrome", "brave", "edge", "firefox", "notepad", "calculator", "calc", "vscode", "spotify", "explorer":
		appName := lower
		if appName == "calc" {
			appName = "calculator"
		}
		if err := e.launchAppContext(ctx, input, appName); err != nil {
			return Result{}, true, fmt.Errorf("open %s: %w", appName, err)
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordApp(appName, appName)
		}
		return Result{Output: "Opening " + appName + "."}, true, nil
	}

	// 1d. "navigate to <site>"
	if m := reNavigateSite.FindStringSubmatch(cleaned); len(m) == 2 {
		site := strings.TrimSpace(m[1])
		if targetURL, ok := webAppURL(site); ok {
			res, err := e.browseContext(ctx, input, "", targetURL)
			return res, true, err
		}
		if strings.Contains(site, ".") && !strings.Contains(site, " ") {
			targetURL := site
			if !strings.HasPrefix(strings.ToLower(site), "http") {
				targetURL = "https://" + site
			}
			res, err := e.browseContext(ctx, input, "", targetURL)
			return res, true, err
		}
	}

	// 2. Window lifecycle: close, restart, minimize, maximize, restore, focus, switch
	for _, spec := range []struct {
		prefix string
		action string
	}{
		{"close ", "close"},
		{"restart ", "restart"},
		{"minimize ", "minimize"},
		{"maximize ", "maximize"},
		{"restore ", "restore"},
		{"focus ", "focus"},
		{"switch to ", "focus"},
	} {
		if strings.HasPrefix(lower, spec.prefix) {
			appName := strings.TrimSpace(cleaned[len(spec.prefix):])
			if appName == "" || strings.EqualFold(appName, "tab") || strings.EqualFold(appName, "this") || strings.EqualFold(appName, "window") {
				continue
			}
			out, err := e.manageApplicationContext(ctx, input, spec.action, appName)
			if err == nil && e.desktopCtx != nil && spec.action == "focus" {
				e.desktopCtx.RecordApp(appName, appName)
			}
			return Result{Output: out}, true, err
		}
	}

	// 2b. Direct UI / Keyboard / Mouse / Scroll / Form / Clipboard fast actions
	switch lower {
	case "click that button", "click the highlighted button", "click it", "click that", "press that button":
		result, err := e.clickHighlightedScreenElement(input)
		return result, true, err
	case "click here", "left click here", "right click here", "right-click here", "double click here", "double-click here", "middle click here", "middle-click here":
		if e.desktop != nil && e.desktop.Available() {
			button := "left"
			doubleClick := strings.Contains(lower, "double")
			if strings.Contains(lower, "right") {
				button = "right"
			} else if strings.Contains(lower, "middle") {
				button = "middle"
			}
			var pos desktop.MousePosition
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				cur, curErr := e.desktop.MouseMove(actionCtx, 0, 0, true)
				if curErr != nil {
					return "", curErr
				}
				var clickErr error
				pos, clickErr = e.desktop.MouseClick(actionCtx, cur.X, cur.Y, button, doubleClick)
				return "", clickErr
			})
			label := button + "-clicked"
			if doubleClick {
				label = "double-clicked"
			}
			return Result{Output: fmt.Sprintf("Mouse %s at %d,%d.", label, pos.X, pos.Y)}, true, err
		}
	case "stop scrolling", "cancel scrolling", "scroll stop", "scroll roko", "scroll band karo", "scrolling band karo":
		if e.stopContinuousScroll() {
			return Result{Output: "Stopped scrolling."}, true, nil
		}
		return Result{Output: "No continuous scroll is active."}, true, nil
	}
	if m := reScrollCommand.FindStringSubmatch(cleaned); len(m) >= 3 {
		if e.desktop != nil && e.desktop.Available() {
			prefix := strings.ToLower(m[1])
			dir := strings.ToLower(m[2])
			mod := strings.ToLower(strings.TrimSpace(m[3] + " " + m[5]))
			amount := 5
			if m[4] != "" {
				if parsed, pErr := strconv.Atoi(m[4]); pErr == nil && parsed > 0 {
					amount = parsed
				}
			}
			speed := "normal"
			if strings.Contains(mod, "slow") {
				speed = "slow"
			} else if strings.Contains(mod, "fast") {
				speed = "fast"
			}
			smooth := strings.Contains(prefix, "smooth") || strings.Contains(mod, "smooth") || speed == "slow"
			continuous := strings.Contains(prefix, "keep") || strings.Contains(prefix, "continuously")
			if continuous {
				var out string
				_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
					var innerErr error
					out, innerErr = e.startContinuousScroll(actionCtx, "", dir, amount, speed)
					return out, innerErr
				})
				return Result{Output: out}, true, err
			}
			var res desktop.ActionResult
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				var innerErr error
				res, innerErr = e.desktop.ScrollWithOptions(actionCtx, "", desktop.ScrollOptions{
					Direction: dir,
					Amount:    amount,
					Smooth:    smooth,
					Speed:     speed,
				})
				return res.Detail, innerErr
			})
			if err != nil {
				return Result{}, true, err
			}
			if res.Verified {
				return Result{Output: fmt.Sprintf("Scrolled %s; position change verified.", dir)}, true, nil
			}
			return Result{Output: fmt.Sprintf("Scrolled %s.", dir)}, true, nil
		}
	}
	if m := reHinglishScroll.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		word := strings.ToLower(strings.TrimSpace(m[1]))
		dir := "down"
		switch {
		case strings.Contains(word, "sabse upar"):
			dir = "top"
		case strings.Contains(word, "sabse neeche") || strings.Contains(word, "sabse niche"):
			dir = "bottom"
		case word == "upar":
			dir = "up"
		case word == "daaye" || word == "daye" || word == "right":
			dir = "right"
		case word == "baaye" || word == "baye" || word == "left":
			dir = "left"
		}
		var res desktop.ActionResult
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var innerErr error
			res, innerErr = e.desktop.ScrollWithOptions(actionCtx, "", desktop.ScrollOptions{Direction: dir, Amount: 5})
			return res.Detail, innerErr
		})
		if err != nil {
			return Result{}, true, err
		}
		if res.Verified {
			return Result{Output: fmt.Sprintf("Scrolled %s; position change verified.", dir)}, true, nil
		}
		return Result{Output: fmt.Sprintf("Scrolled %s.", dir)}, true, nil
	}
	if m := reMoveMouseCoords.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		var pos desktop.MousePosition
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var innerErr error
			pos, innerErr = e.desktop.MouseMove(actionCtx, x, y, false)
			return "", innerErr
		})
		return Result{Output: fmt.Sprintf("Moved mouse to %d,%d.", pos.X, pos.Y)}, true, err
	}
	if m := reDragCoords.FindStringSubmatch(cleaned); len(m) == 5 && e.desktop != nil && e.desktop.Available() {
		x1, _ := strconv.Atoi(m[1])
		y1, _ := strconv.Atoi(m[2])
		x2, _ := strconv.Atoi(m[3])
		y2, _ := strconv.Atoi(m[4])
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			return "", e.desktop.MouseDrag(actionCtx, x1, y1, x2, y2)
		})
		return Result{Output: fmt.Sprintf("Dragged from %d,%d to %d,%d.", x1, y1, x2, y2)}, true, err
	}
	if m := reClickAtCoords.FindStringSubmatch(cleaned); len(m) == 4 && e.desktop != nil && e.desktop.Available() {
		kind := strings.ToLower(m[1])
		x, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		button := "left"
		doubleClick := strings.Contains(kind, "double")
		if strings.Contains(kind, "right") {
			button = "right"
		} else if strings.Contains(kind, "middle") {
			button = "middle"
		}
		var pos desktop.MousePosition
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var innerErr error
			pos, innerErr = e.desktop.MouseClick(actionCtx, x, y, button, doubleClick)
			return "", innerErr
		})
		label := button + "-clicked"
		if doubleClick {
			label = "double-clicked"
		}
		return Result{Output: fmt.Sprintf("Mouse %s at %d,%d.", label, pos.X, pos.Y)}, true, err
	}
	if m := reHinglishClickTarget.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		target := strings.TrimSpace(m[1])
		kind := strings.ToLower(m[2])
		button := "left"
		doubleClick := strings.Contains(kind, "double")
		if strings.Contains(kind, "right") {
			button = "right"
		} else if strings.Contains(kind, "middle") {
			button = "middle"
		}
		forceConfirmation := containsSensitiveActionWord(target)
		prompt := ""
		if forceConfirmation {
			prompt = "Confirm activating the " + target + " control?"
		}
		out, err := e.fastUIAction(ctx, input, forceConfirmation, prompt, func(actionCtx context.Context) (string, error) {
			return e.desktop.ClickElementWithOptions(actionCtx, "", target, "", "", 0, desktop.ClickOptions{
				Button:      button,
				DoubleClick: doubleClick,
				UseOCR:      true,
			})
		})
		return Result{Output: out}, true, err
	}
	if m := reClickTarget.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		kind := strings.ToLower(m[1])
		target := strings.TrimSpace(m[2])
		button := "left"
		doubleClick := strings.Contains(kind, "double")
		if strings.Contains(kind, "right") {
			button = "right"
		} else if strings.Contains(kind, "middle") {
			button = "middle"
		}
		forceConfirmation := containsSensitiveActionWord(target)
		prompt := ""
		if forceConfirmation {
			prompt = "Confirm activating the " + target + " control?"
		}
		out, err := e.fastUIAction(ctx, input, forceConfirmation, prompt, func(actionCtx context.Context) (string, error) {
			return e.desktop.ClickElementWithOptions(actionCtx, "", target, "", "", 0, desktop.ClickOptions{
				Button:      button,
				DoubleClick: doubleClick,
				UseOCR:      true,
			})
		})
		return Result{Output: out}, true, err
	}
	if m := reFillField.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		field := strings.TrimSpace(m[1])
		value := strings.TrimSpace(m[2])
		var verification desktop.ActionResult
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var typeErr error
			verification, typeErr = e.desktop.TypeTextWithOptions(actionCtx, "", field, "", value, desktop.TypeOptions{Clear: true})
			return "", typeErr
		})
		if err != nil {
			return Result{}, true, err
		}
		if verification.Verified {
			return Result{Output: fmt.Sprintf("Filled %s and verified the value.", field)}, true, nil
		}
		return Result{Output: fmt.Sprintf("Typed into %s, but the value could not be verified.", field)}, true, nil
	}
	if m := reTypeIntoField.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		value := strings.TrimSpace(m[1])
		field := strings.TrimSpace(m[2])
		var verification desktop.ActionResult
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var typeErr error
			verification, typeErr = e.desktop.TypeTextWithOptions(actionCtx, "", field, "", value, desktop.TypeOptions{})
			return "", typeErr
		})
		if err != nil {
			return Result{}, true, err
		}
		if verification.Verified {
			return Result{Output: fmt.Sprintf("Typed into %s and verified the value.", field)}, true, nil
		}
		return Result{Output: fmt.Sprintf("Typed into %s, but the value could not be verified.", field)}, true, nil
	}
	if m := reHinglishFillField.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		field := strings.TrimSpace(m[1])
		value := strings.TrimSpace(m[2])
		var verification desktop.ActionResult
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var typeErr error
			verification, typeErr = e.desktop.TypeTextWithOptions(actionCtx, "", field, "", value, desktop.TypeOptions{})
			return "", typeErr
		})
		if err != nil {
			return Result{}, true, err
		}
		if verification.Verified {
			return Result{Output: fmt.Sprintf("Typed into %s and verified the value.", field)}, true, nil
		}
		return Result{Output: fmt.Sprintf("Typed into %s, but the value could not be verified.", field)}, true, nil
	}
	if m := reTypeText.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		verified := false
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			verification, typeErr := e.desktop.TypeTextDetailed(actionCtx, "", "", "", m[1], false)
			verified = verification.Verified
			return "", typeErr
		})
		if err != nil {
			return Result{}, true, err
		}
		if verified {
			return Result{Output: "Typed text and verified the target value."}, true, nil
		}
		return Result{Output: "Text input was dispatched, but the target value could not be verified. Inspect the application before retrying."}, true, nil
	}
	if m := rePressKey.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		keys := strings.ReplaceAll(m[1], " ", "+")
		normalizedKeys := strings.NewReplacer(" ", "", "+", "", "-", "", "_", "").Replace(strings.ToLower(keys))
		forceConfirmation := strings.Contains("|enter|return|delete|backspace|altf4|ctrlw|ctrlshiftw|ctrlshiftdelete|ctrlx|ctrls|ctrlenter|", "|"+normalizedKeys+"|")
		_, err := e.fastUIAction(ctx, input, forceConfirmation, "Confirm sending this key combination?", func(actionCtx context.Context) (string, error) {
			return "", e.desktop.PressKeys(actionCtx, "", keys)
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Pressed " + m[1] + "."}, true, nil
	}
	if m := reCopyText.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		_, err := e.fastClipboardAction(ctx, input, func(actionCtx context.Context) (string, error) {
			return "", e.desktop.ClipboardSet(actionCtx, m[1])
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Copied to clipboard."}, true, nil
	}
	if m := rePasteText.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			_, clipErr := e.fastClipboardAction(actionCtx, input, func(clipCtx context.Context) (string, error) {
				return "", e.desktop.ClipboardSet(clipCtx, m[1])
			})
			if clipErr != nil {
				return "", clipErr
			}
			return "", e.desktop.PressKeys(actionCtx, "", "ctrl+v")
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Pasted text."}, true, nil
	}

	// 3. Verified media search & playback (YouTube / Spotify / Media Player / VLC) & Google Search
	simultaneous := strings.Contains(lower, "simultaneous") || strings.Contains(lower, "together")
	if m := rePlayPlatform.FindStringSubmatch(cleaned); len(m) == 3 {
		out, err := e.playMediaRequest(ctx, strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), simultaneous)
		return Result{Output: out}, true, err
	}
	if m := reHinglishPlayPlatform.FindStringSubmatch(cleaned); len(m) == 3 {
		out, err := e.playMediaRequest(ctx, strings.TrimSpace(m[2]), strings.TrimSpace(m[1]), simultaneous)
		return Result{Output: out}, true, err
	}
	if m := reHinglishPlaySong.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := e.playMediaRequest(ctx, strings.TrimSpace(m[1]), "youtube", simultaneous)
		return Result{Output: out}, true, err
	}
	if m := rePlaySongDirect.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		lowerQ := strings.ToLower(query)
		if query != "" && lowerQ != "pause" && lowerQ != "music" && lowerQ != "video" && lowerQ != "media" && lowerQ != "song" {
			out, err := e.playMediaRequest(ctx, query, "youtube", simultaneous)
			return Result{Output: out}, true, err
		}
	}
	if m := reSearchGoogle.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		res, err := e.browseContext(ctx, input, "", "https://www.google.com/search?q="+url.QueryEscape(query))
		if err == nil && res.Output == "" && res.Confirmation == "" {
			res.Output = "Searching Google for " + query + "."
		}
		return res, true, err
	}

	// 4. Quick answers for time & installed apps
	switch lower {
	case "what time is it", "what is the time", "what's the time", "current time", "time":
		return Result{Output: "The current time is " + time.Now().Format("3:04 PM") + "."}, true, nil
	case "list installed apps", "installed apps", "discover apps":
		if e.discovery != nil {
			var apps []desktop.AppEntry
			_, err := e.executeAuthorizedOperation(ctx, input, "system_access", "*", "Allow LISA to inspect installed applications?", false, func(actionCtx context.Context) (string, error) {
				apps = e.discovery.Apps(actionCtx)
				return "", nil
			})
			if err != nil {
				return Result{}, true, err
			}
			if len(apps) > 0 {
				var names []string
				for i, a := range apps {
					if i >= 25 {
						break
					}
					names = append(names, a.Name)
				}
				return Result{Output: fmt.Sprintf("Discovered %d apps (sample: %s).", len(apps), strings.Join(names, ", ")), Data: apps}, true, nil
			}
		}
	}

	// 5. Volume, media, brightness, screenshot, lock, battery, clipboard, desktop shortcuts, Hindi/Hinglish
	if m := reSetVolume.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := e.fastDeviceAction(ctx, input, "set_volume", m[1])
		return Result{Output: out}, true, err
	}
	if m := reSetBrightness.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := e.fastDeviceAction(ctx, input, "set_brightness", m[1])
		return Result{Output: out}, true, err
	}
	switch lower {
	case "volume up", "increase volume", "increase the volume", "turn up volume", "turn up the volume", "louder", "awaaz badhao", "awaz badhao", "sound badhao":
		out, err := e.fastDeviceAction(ctx, input, "volume_up", "")
		return Result{Output: out}, true, err
	case "volume down", "decrease volume", "decrease the volume", "turn down volume", "turn down the volume", "quieter", "awaaz kam karo", "awaz kam karo", "sound kam karo":
		out, err := e.fastDeviceAction(ctx, input, "volume_down", "")
		return Result{Output: out}, true, err
	case "mute", "mute volume", "mute the volume", "mute audio", "awaaz band karo":
		out, err := e.fastDeviceAction(ctx, input, "volume_mute", "")
		return Result{Output: out}, true, err
	case "unmute", "unmute volume", "unmute the volume", "unmute audio", "turn off mute":
		out, err := e.fastDeviceAction(ctx, input, "volume_unmute", "")
		return Result{Output: out}, true, err
	case "pause", "pause music", "pause song", "pause video", "pause media", "gaana roko", "music roko":
		out, err := e.controlMediaPlayback(ctx, "pause", "")
		return Result{Output: out}, true, err
	case "play", "play music", "resume", "resume music", "resume song", "resume video", "resume media", "gaana chalao":
		out, err := e.controlMediaPlayback(ctx, "resume", "")
		return Result{Output: out}, true, err
	case "stop music", "stop song", "stop media", "stop video", "gaana band karo":
		out, err := e.controlMediaPlayback(ctx, "stop", "")
		return Result{Output: out}, true, err
	case "play pause", "toggle music":
		out, err := e.controlMediaPlayback(ctx, "toggle", "")
		return Result{Output: out}, true, err
	case "next track", "next song", "skip song", "next video", "agla gaana":
		out, err := e.controlMediaPlayback(ctx, "next", "")
		return Result{Output: out}, true, err
	case "previous track", "previous song", "previous video", "pichla gaana":
		out, err := e.controlMediaPlayback(ctx, "previous", "")
		return Result{Output: out}, true, err
	case "brightness up", "increase brightness":
		out, err := e.fastDeviceAction(ctx, input, "brightness_up", "")
		return Result{Output: out}, true, err
	case "brightness down", "decrease brightness":
		out, err := e.fastDeviceAction(ctx, input, "brightness_down", "")
		return Result{Output: out}, true, err
	case "take a screenshot", "take screenshot", "screenshot", "screenshot lo":
		out, err := e.fastDeviceAction(ctx, input, "screenshot", "")
		return Result{Output: out}, true, err
	case "lock screen", "lock my pc", "lock computer":
		out, err := e.fastDeviceAction(ctx, input, "lock_screen", "")
		return Result{Output: out}, true, err
	case "battery", "battery status", "check battery":
		out, err := e.fastDeviceAction(ctx, input, "battery_status", "")
		return Result{Output: out}, true, err
	case "minimize all", "show desktop":
		_, err := e.fastAuthorizedScript(ctx, input, "ui_automation", "", false, `(New-Object -ComObject Shell.Application).MinimizeAll()`)
		return Result{Output: "Showing desktop."}, true, err
	case "switch window":
		_, err := e.fastAuthorizedScript(ctx, input, "ui_automation", "", false, `$w = New-Object -ComObject WScript.Shell; $w.SendKeys('%{TAB}')`)
		return Result{Output: "Switched window."}, true, err
	case "new tab":
		_, err := e.fastAuthorizedScript(ctx, input, "browser_automation", "Open a new tab in the active browser?", true, `$w = New-Object -ComObject WScript.Shell; $w.SendKeys('^t')`)
		return Result{Output: "Opened a new tab."}, true, err
	case "close tab":
		_, err := e.fastAuthorizedScript(ctx, input, "browser_automation", "Close the active browser tab? Unsaved changes may be lost.", true, `$w = New-Object -ComObject WScript.Shell; $w.SendKeys('^w')`)
		return Result{Output: "Closed the tab."}, true, err
	case "refresh", "refresh page", "reload page":
		_, err := e.fastAuthorizedScript(ctx, input, "browser_automation", "Reload the active browser page?", true, `$w = New-Object -ComObject WScript.Shell; $w.SendKeys('{F5}')`)
		return Result{Output: "Refreshed."}, true, err
	case "copy", "copy this", "copy that":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				_, clipErr := e.fastClipboardAction(actionCtx, input, func(clipCtx context.Context) (string, error) {
					return "", e.desktop.PressKeys(clipCtx, "", "ctrl+c")
				})
				return "", clipErr
			})
			return Result{Output: "Copied selection."}, true, err
		}
	case "paste", "paste it", "paste that":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				_, clipErr := e.fastClipboardAction(actionCtx, input, func(clipCtx context.Context) (string, error) {
					return "", e.desktop.PressKeys(clipCtx, "", "ctrl+v")
				})
				return "", clipErr
			})
			return Result{Output: "Pasted."}, true, err
		}
	case "cut":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, input, true, "Cut the selected content?", func(actionCtx context.Context) (string, error) {
				_, clipErr := e.fastClipboardAction(actionCtx, input, func(clipCtx context.Context) (string, error) {
					return "", e.desktop.PressKeys(clipCtx, "", "ctrl+x")
				})
				return "", clipErr
			})
			return Result{Output: "Cut selection."}, true, err
		}
	case "redo", "redo that", "redo last action":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.PressKeys(actionCtx, "", "ctrl+y")
			})
			return Result{Output: "Redid last action."}, true, err
		}
	case "select all", "select everything":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.PressKeys(actionCtx, "", "ctrl+a")
			})
			return Result{Output: "Selected all."}, true, err
		}
	case "read clipboard", "what is in clipboard", "clipboard":
		if e.desktop != nil && e.desktop.Available() {
			txt, err := e.fastClipboardAction(ctx, input, func(actionCtx context.Context) (string, error) {
				return e.desktop.ClipboardGet(actionCtx)
			})
			if err != nil {
				return Result{}, true, err
			}
			if txt == "" {
				return Result{Output: "Clipboard is empty."}, true, nil
			}
			return Result{Output: txt}, true, nil
		}
	case "read screen", "screen ocr", "what is on screen":
		if e.desktop != nil && e.desktop.Available() {
			ocrText, err := e.executeAuthorizedOperation(ctx, input, "ui_automation", "*", "Allow LISA to read visible text from the screen?", false, func(actionCtx context.Context) (string, error) {
				ocr, ocrErr := e.desktop.RunOCR(actionCtx, "")
				return ocr.Text, ocrErr
			})
			if err != nil {
				return Result{}, true, err
			}
			return Result{Output: ocrText}, true, nil
		}
	case "active window", "current window":
		if e.desktop == nil || !e.desktop.Available() {
			return Result{}, true, errors.New("active window inspection is only available on Windows")
		}
		var window desktop.WindowInfo
		_, err := e.fastUIAction(ctx, input, false, "", func(actionCtx context.Context) (string, error) {
			var innerErr error
			window, innerErr = e.desktop.ActiveWindow(actionCtx)
			return "", innerErr
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{
			Output: fmt.Sprintf("%s: %s", window.Process, window.Title),
			Data:   map[string]any{"window": window},
		}, true, nil
	case "running apps", "open windows", "list windows":
		out, err := e.executeAuthorizedOperation(ctx, input, "system_access", "*", "Allow LISA to inspect open application windows?", false, func(context.Context) (string, error) {
			return inspectDesktop("windows", "")
		})
		return Result{Output: out}, true, err
	case "storage", "disk space", "check storage":
		out, err := e.executeAuthorizedOperation(ctx, input, "system_access", "*", "Allow LISA to inspect disk usage?", false, func(context.Context) (string, error) {
			return inspectDesktop("storage", "")
		})
		return Result{Output: out}, true, err
	}

	return Result{}, false, nil
}

func (e *Engine) tryContextualCommand(ctx context.Context, cleaned, lower string) (Result, bool, error) {
	if e.desktopCtx == nil {
		return Result{}, false, nil
	}
	_, previousApp, lastWindow, lastFile, lastFolder, lastContact, _ := e.desktopCtx.Snapshot()
	whatsAppDraft := e.desktopCtx.ContextSnapshot().WhatsAppDraft

	switch lower {
	case "open it":
		if lastFile != "" {
			_, err := e.executeAuthorizedOperation(ctx, cleaned, "open_app", "*", "Allow LISA to open the recent file locally?", false, func(actionCtx context.Context) (string, error) {
				if actionErr := actionCtx.Err(); actionErr != nil {
					return "", actionErr
				}
				return "", e.openURL(lastFile)
			})
			if err != nil {
				return Result{}, true, err
			}
			return Result{Output: "Opened " + filepath.Base(lastFile) + "."}, true, nil
		}
		if lastFolder != "" {
			_, err := e.executeAuthorizedOperation(ctx, cleaned, "open_app", "*", "Allow LISA to open the recent folder locally?", false, func(actionCtx context.Context) (string, error) {
				if actionErr := actionCtx.Err(); actionErr != nil {
					return "", actionErr
				}
				return "", e.openURL(lastFolder)
			})
			if err != nil {
				return Result{}, true, err
			}
			return Result{Output: "Opened " + lastFolder + "."}, true, nil
		}
		return Result{Output: "Nothing recent in context to open."}, true, nil
	case "close this", "close window", "close active window":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, true, "Close the active window? Unsaved work may be lost.", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.WindowAction(actionCtx, "close", "foreground")
			})
			return Result{Output: "Closed active window."}, true, err
		}
	case "minimize this", "minimize window":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.WindowAction(actionCtx, "minimize", "foreground")
			})
			return Result{Output: "Minimized active window."}, true, err
		}
	case "maximize this", "maximize window":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.WindowAction(actionCtx, "maximize", "foreground")
			})
			return Result{Output: "Maximized active window."}, true, err
		}
	case "open the previous application", "previous application", "previous app", "switch back", "pichla app kholo":
		target := previousApp
		if target == "" {
			target = lastWindow
		}
		if target != "" {
			out, err := e.launchWithDiscoveryInput(ctx, cleaned, target)
			return Result{Output: out}, true, err
		}
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.PressKeys(actionCtx, "", "alt+tab")
			})
			return Result{Output: "Switched to previous application."}, true, err
		}
	case "scroll down", "niche scroll karo":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.Scroll(actionCtx, "", "down", 5)
			})
			return Result{Output: "Scrolled down."}, true, err
		}
	case "scroll up", "upar scroll karo":
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.Scroll(actionCtx, "", "up", 5)
			})
			return Result{Output: "Scrolled up."}, true, err
		}
	case "send it":
		if isValidRecipientCandidate(lastContact) && whatsAppDraft != "" {
			client, err := e.desktopAvailable(desktop.WhatsApp)
			if err != nil {
				return Result{}, true, err
			}
			prompt := fmt.Sprintf("Send this WhatsApp draft to %s?\n\n%s", lastContact, whatsAppDraft)
			output, err := e.runDesktopConfirmedContext(cleaned, integrations.WhatsAppDesktop, "default", "send_message", lastContact, prompt, func(actionCtx context.Context) (string, error) {
				if err := client.WhatsAppSend(actionCtx, lastContact, whatsAppDraft); err != nil {
					return "", err
				}
				e.desktopCtx.RecordConversation("WhatsApp", lastContact, lastContact)
				e.desktopCtx.RecordWhatsAppDraft(lastContact, "")
				return fmt.Sprintf("Sent and verified WhatsApp message to %s.", lastContact), nil
			})
			if err != nil {
				var confirmation *confirmationRequiredError
				if errors.As(err, &confirmation) {
					return Result{Confirmation: confirmation.prompt}, true, nil
				}
				return Result{}, true, err
			}
			return Result{Output: output}, true, nil
		}
		return Result{Output: "There is no verified WhatsApp draft to send."}, true, nil
	case "undo", "undo that", "undo the last action", "undo last action":
		if act, ok := e.desktopCtx.PeekUndo(); ok {
			out, err := e.executeAuthorizedOperation(ctx, cleaned, "file_operations", "*", "Undo the recent file operation: "+act.Description+"?", false, func(actionCtx context.Context) (string, error) {
				if err := actionCtx.Err(); err != nil {
					return "", err
				}
				current, exists := e.desktopCtx.PopUndo()
				if !exists || current.Description != act.Description {
					return "", errors.New("the pending undo action changed; inspect the task history and retry")
				}
				return current.Undo()
			})
			return Result{Output: out}, true, err
		}
		if e.desktop != nil && e.desktop.Available() {
			_, err := e.fastUIAction(ctx, cleaned, true, "Undo the active application's last action?", func(actionCtx context.Context) (string, error) {
				return "", e.desktop.PressKeys(actionCtx, "", "ctrl+z")
			})
			return Result{Output: "Sent Undo (Ctrl+Z)."}, true, err
		}
	}

	if m := reSelectOrdinal.FindStringSubmatch(cleaned); len(m) == 2 {
		idx := parseOrdinalIndex(m[1])
		if idx > 0 && e.desktop != nil && e.desktop.Available() {
			var out string
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				var innerErr error
				out, innerErr = e.desktop.SelectOption(actionCtx, "", "", idx)
				return out, innerErr
			})
			return Result{Output: out}, true, err
		}
	}
	if m := reSelectOptionNum.FindStringSubmatch(cleaned); len(m) == 2 {
		idx := parseOrdinalIndex(m[1])
		if idx > 0 && e.desktop != nil && e.desktop.Available() {
			var out string
			_, err := e.fastUIAction(ctx, cleaned, false, "", func(actionCtx context.Context) (string, error) {
				var innerErr error
				out, innerErr = e.desktop.SelectOption(actionCtx, "", "", idx)
				return out, innerErr
			})
			return Result{Output: out}, true, err
		}
	}

	if m := reMoveThisFile.FindStringSubmatch(cleaned); len(m) == 2 && lastFile != "" {
		dest := resolveNamedUserFolder(strings.TrimSpace(m[1]))
		if !strings.Contains(dest, string(filepath.Separator)) && !strings.Contains(dest, "/") {
			dest = filepath.Join(filepath.Dir(lastFile), dest)
		}
		if info, err := os.Stat(dest); err == nil && info.IsDir() {
			dest = filepath.Join(dest, filepath.Base(lastFile))
		}
		out, err := e.runAdvancedFileOp("move", lastFile, dest, "")
		return Result{Output: out}, true, err
	}
	if m := reRenameItTo.FindStringSubmatch(cleaned); len(m) == 2 && lastFile != "" {
		newName := strings.TrimSpace(m[1])
		dest := filepath.Join(filepath.Dir(lastFile), newName)
		out, err := e.runAdvancedFileOp("rename", lastFile, dest, "")
		return Result{Output: out}, true, err
	}
	if m := reMoveNamedFile.FindStringSubmatch(cleaned); len(m) == 3 {
		src := resolveNamedUserFolder(strings.TrimSpace(m[1]))
		dst := resolveNamedUserFolder(strings.TrimSpace(m[2]))
		out, err := e.runAdvancedFileOp("move", src, dst, "")
		return Result{Output: out}, true, err
	}
	if m := reRenameNamedFile.FindStringSubmatch(cleaned); len(m) == 3 {
		src := strings.TrimSpace(m[1])
		newName := strings.TrimSpace(m[2])
		dst := newName
		if !filepath.IsAbs(dst) {
			dst = filepath.Join(filepath.Dir(src), newName)
		}
		out, err := e.runAdvancedFileOp("rename", src, dst, "")
		return Result{Output: out}, true, err
	}

	return Result{}, false, nil
}

func resolveNamedUserFolder(value string) string {
	if resolved, ok := ResolveUserFolderPath(value); ok {
		return resolved
	}
	return value
}

var commandLeadVerbs = []string{
	"open ", "launch ", "start ", "close ", "quit ", "exit ",
	"focus ", "switch to ", "minimize ", "maximize ", "restore ", "restart ",
	"type ", "click ", "double click ", "right click ", "press ", "copy ", "paste", "scroll ", "select ",
	"play ", "pause", "resume", "stop ", "next ", "previous ", "skip ",
	"search ", "find ", "navigate ", "go to ",
	"set volume", "volume ", "mute", "unmute", "set brightness", "brightness ",
	"take screenshot", "take a screenshot", "screenshot", "lock ",
	"send ", "message ", "whatsapp ", "outlook ",
	"create ", "read ", "list ", "delete ", "move ", "rename ", "remind ",
}

func startsWithCommandVerb(clause string) bool {
	lower := strings.ToLower(strings.TrimSpace(clause))
	for _, v := range commandLeadVerbs {
		if strings.HasPrefix(lower, v) || lower == strings.TrimSpace(v) {
			return true
		}
	}
	return false
}

var (
	reWhatsAppMishear = regexp.MustCompile(`(?i)\bwhats\s+app\b`)
	reYouTubeMishear  = regexp.MustCompile(`(?i)\byou\s*tube\b|\bu\s*tube\b`)
	reKholoMishear    = regexp.MustCompile(`(?i)\b(kolo|kholna)\b`)
	rePolitePrefix    = regexp.MustCompile(`(?i)^(?:(?:hey|hi|ok|okay)\s+)?lisa[\s,.:;!?-]+|^(?:please|can you please|can you|could you please|could you|would you please|would you|will you|kindly|just)\s+`)
	rePoliteSuffix    = regexp.MustCompile(`(?i)[\s,]+please$`)
)

func cleanVoiceCommand(input string) string {
	s := strings.TrimSpace(input)
	s = strings.TrimRight(s, ".!?।")
	s = reWhatsAppMishear.ReplaceAllString(s, "whatsapp")
	s = reYouTubeMishear.ReplaceAllString(s, "youtube")
	s = reKholoMishear.ReplaceAllString(s, "kholo")
	for i := 0; i < 3; i++ {
		next := strings.TrimSpace(rePolitePrefix.ReplaceAllString(s, ""))
		if next == s {
			break
		}
		s = next
	}
	s = strings.TrimSpace(rePoliteSuffix.ReplaceAllString(s, ""))
	return strings.TrimRight(s, ".!?।")
}

// splitMultiStepCommands splits sequential multi-action instructions like
// "open notepad and type hello" or "set volume to 40 and play blinding lights"
// while leaving quoted text and non-imperative "and" phrases intact.
func splitMultiStepCommands(input string) []string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	var quote rune
	n := len(trimmed)
	for i := 0; i < n; {
		r := rune(trimmed[i])
		if r == '"' || r == '\'' {
			if quote == 0 {
				quote = r
			} else if quote == r {
				quote = 0
			}
			cur.WriteByte(trimmed[i])
			i++
			continue
		}
		if quote == 0 {
			rest := trimmed[i:]
			lowerRest := strings.ToLower(rest)
			if strings.HasPrefix(rest, "; ") {
				part := strings.TrimSpace(cur.String())
				if part != "" {
					out = append(out, part)
					cur.Reset()
				}
				i += 2
				continue
			}
			matchedSep := ""
			for _, sep := range []string{" and then ", " then "} {
				if strings.HasPrefix(lowerRest, sep) {
					matchedSep = sep
					break
				}
			}
			if matchedSep != "" {
				lhs := strings.TrimSpace(cur.String())
				rhs := strings.TrimSpace(rest[len(matchedSep):])
				if lhs != "" && rhs != "" {
					out = append(out, lhs)
					cur.Reset()
					i += len(matchedSep)
					continue
				}
			}
			if strings.HasPrefix(lowerRest, " and ") {
				lhs := strings.TrimSpace(cur.String())
				rhs := strings.TrimSpace(rest[len(" and "):])
				if lhs != "" && rhs != "" && startsWithCommandVerb(lhs) && startsWithCommandVerb(rhs) {
					out = append(out, lhs)
					cur.Reset()
					i += len(" and ")
					continue
				}
			}
		}
		cur.WriteByte(trimmed[i])
		i++
	}
	if last := strings.TrimSpace(cur.String()); last != "" {
		out = append(out, last)
	}
	return out
}
