package engine

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jarvis/internal/desktop"
	"jarvis/internal/integrations"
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
	rePlayYouTube            = regexp.MustCompile(`(?i)^(?:play|search)\s+(.+?)\s+on\s+youtube$`)
	rePlaySongDirect         = regexp.MustCompile(`(?i)^play\s+(.+)$`)
	reSearchGoogle           = regexp.MustCompile(`(?i)^search\s+(?:google\s+(?:for\s+)?|for\s+)(.+)$`)
	reMoveThisFile           = regexp.MustCompile(`(?i)^move\s+(?:this\s+file|it)\s+to\s+(.+)$`)
	reRenameItTo             = regexp.MustCompile(`(?i)^rename\s+(?:it|this(?:\s+file)?)\s+(?:to\s+)?(.+)$`)
	reMoveNamedFile          = regexp.MustCompile(`(?i)^move\s+file\s+(.+?)\s+to\s+(.+)$`)
	reRenameNamedFile        = regexp.MustCompile(`(?i)^rename\s+file\s+(.+?)\s+to\s+(.+)$`)
	reSelectOrdinal          = regexp.MustCompile(`(?i)^select\s+(?:the\s+)?(first|second|third|fourth|fifth|1st|2nd|3rd|4th|5th|\d+)\s+(?:option|item|result|tab)?$`)
	reSelectOptionNum        = regexp.MustCompile(`(?i)^select\s+option\s+(\d+|first|second|third|fourth|fifth)$`)
	reTypeText               = regexp.MustCompile(`(?i)^type\s+(.+)$`)
	reClickTarget            = regexp.MustCompile(`(?i)^(double\s+click|right\s+click|click)\s+(?:on\s+)?(.+)$`)
	rePressKey               = regexp.MustCompile(`(?i)^press\s+(.+)$`)
	reCopyText               = regexp.MustCompile(`(?i)^copy\s+text\s+(.+)$`)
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
			contact = strings.TrimSpace(working[len(pfx):])
			return contact, body, true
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

// tryFastLocalCommandCtx handles deterministic voice/desktop commands directly
// in Go without waiting for an LLM round-trip.
func (e *Engine) tryFastLocalCommandCtx(ctx context.Context, input string) (Result, bool, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, true, err
	}
	cleaned := strings.TrimSpace(input)
	cleaned = strings.TrimRight(cleaned, ".!?")
	lower := strings.ToLower(cleaned)
	if lower == "" {
		return Result{}, false, nil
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
		res, err := e.browseInBrowser(browser, "https://www.youtube.com/results?search_query="+url.QueryEscape(query))
		return res, true, err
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
			res, err := e.browseInBrowser(browser, targetURL)
			return res, true, err
		}
	}

	// 0c. "open <browser> and navigate youtube and play <song>"
	if m := reOpenBrowserYouTubePlay.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		query := strings.TrimSpace(m[2])
		res, err := e.browseInBrowser(browser, "https://www.youtube.com/results?search_query="+url.QueryEscape(query))
		return res, true, err
	}

	// 0d. "open <browser> and play <song>"
	if m := reOpenBrowserPlay.FindStringSubmatch(cleaned); len(m) == 3 {
		browser := strings.ToLower(strings.TrimSpace(m[1]))
		query := strings.TrimSpace(m[2])
		res, err := e.browseInBrowser(browser, "https://www.youtube.com/results?search_query="+url.QueryEscape(query))
		return res, true, err
	}

	// 0e. "open youtube and play <song>"
	if m := reOpenYouTubePlay.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		if err := e.openURL("https://www.youtube.com/results?search_query=" + url.QueryEscape(query)); err != nil {
			return Result{}, true, err
		}
		return Result{Output: fmt.Sprintf("Opened YouTube and playing %s.", query)}, true, nil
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
			res, err := e.browseInBrowser(browser, targetURL)
			return res, true, err
		}
	}

	// 0g. WhatsApp voice intents (validates recipient & remembers context)
	if contact, body, matched := matchWhatsAppIntent(cleaned); matched {
		if e.desktopCtx != nil && contact != "" {
			e.desktopCtx.RecordContact(contact, body)
		}
		// If an E.164 phone number is targeted and cloud API is configured, defer to AI confirmation tool
		if strings.HasPrefix(contact, "+") || (len(contact) > 0 && contact[0] >= '0' && contact[0] <= '9') {
			if e.integrations != nil && e.integrations.WhatsAppConfigured() {
				return Result{}, false, nil
			}
		}
		if isValidRecipientCandidate(contact) && body != "" {
			if e.integrations != nil {
				if decision, pErr := e.integrations.PermissionFor(integrations.WhatsAppDesktop, "default", "send_message", contact); pErr == nil && decision == integrations.Deny {
					return Result{}, true, fmt.Errorf("sending WhatsApp messages to %s is denied by policy", contact)
				} else if pErr == nil && decision == integrations.Confirm {
					prompt := fmt.Sprintf("Send this WhatsApp message to %s?\n\n%s", contact, body)
					_ = e.queueConfirmation(cleaned, prompt, func() (string, error) {
						if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
							if err := client.WhatsAppSend(context.Background(), contact, body); err != nil {
								return "", err
							}
							return fmt.Sprintf("Sent WhatsApp message to %s.", contact), nil
						}
						return "", fmt.Errorf("WhatsApp desktop automation is unavailable")
					})
					return Result{Confirmation: prompt}, true, nil
				}
			}
			if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
				if err := client.WhatsAppSend(ctx, contact, body); err == nil {
					return Result{Output: fmt.Sprintf("Sent WhatsApp message to %s.", contact)}, true, nil
				}
			}
		}
		if err := e.launch("whatsapp"); err == nil {
			if contact != "" {
				return Result{Output: fmt.Sprintf("Opened WhatsApp for %s.", contact)}, true, nil
			}
			return Result{Output: "Opened WhatsApp. Who would you like to message?"}, true, nil
		}
		_ = e.openURL("https://web.whatsapp.com")
		return Result{Output: "Opened WhatsApp Web."}, true, nil
	}

	// Chained commands ("... and then ...")
	for _, sep := range []string{" and then ", " then "} {
		if idx := strings.Index(lower, sep); idx > 0 {
			part1 := strings.TrimSpace(cleaned[:idx])
			part2 := strings.TrimSpace(cleaned[idx+len(sep):])
			if part1 != "" && part2 != "" {
				r1, ok1, err1 := e.tryFastLocalCommandCtx(ctx, part1)
				if ok1 && err1 == nil {
					r2, ok2, err2 := e.tryFastLocalCommandCtx(ctx, part2)
					if ok2 {
						if err2 != nil {
							return Result{}, true, err2
						}
						return Result{Output: strings.TrimSpace(r1.Output + " " + r2.Output)}, true, nil
					}
				}
			}
		}
	}

	// Contextual commands ("open it", "close this", "move this file", "rename it", "send it", "undo", "previous app", "scroll", "select")
	if res, handled, err := e.tryContextualCommand(ctx, cleaned, lower); handled {
		return res, true, err
	}

	// 1. Direct "open <folder/app/webapp/discovered-app>"
	if strings.HasPrefix(lower, "open ") {
		rawTarget := strings.TrimSpace(cleaned[len("open "):])
		target := strings.ToLower(rawTarget)
		switch target {
		case "desktop", "downloads", "documents", "pictures", "music", "videos", "home":
			if allowed, err := e.permissionAllowed("device_control", "*"); err == nil && allowed {
				out, err := runDeviceControl("open_folder", target)
				if err == nil && e.desktopCtx != nil {
					if home, hErr := os.UserHomeDir(); hErr == nil {
						e.desktopCtx.RecordFolder(filepath.Join(home, strings.Title(target)))
					}
				}
				return Result{Output: out}, true, err
			}
		case "file explorer", "files":
			target = "explorer"
		case "task manager":
			target = "taskmanager"
		case "snipping tool":
			target = "snippingtool"
		case "vs code", "visual studio code":
			target = "vscode"
		}
		if allowed, err := e.permissionAllowed("open_app", "*"); err == nil && allowed {
			if out, err := e.launchWithDiscovery(ctx, target); err == nil {
				return Result{Output: out}, true, nil
			}
		}
	}

	// 1b. Hinglish "<app> kholo" / "<app> band karo"
	if m := reHinglishOpen.FindStringSubmatch(cleaned); len(m) == 2 {
		appName := strings.TrimSpace(m[1])
		if appName != "" {
			if out, err := e.launchWithDiscovery(ctx, appName); err == nil {
				return Result{Output: out}, true, nil
			}
		}
	}
	if m := reHinglishClose.FindStringSubmatch(cleaned); len(m) == 2 {
		appName := strings.TrimSpace(m[1])
		if appName != "" {
			if allowed, err := e.permissionAllowed("manage_apps", "*"); err == nil && allowed {
				out, err := manageApplication("close", appName)
				return Result{Output: out}, true, err
			}
		}
	}

	// 1c. Single-word direct app or website trigger
	switch lower {
	case "whatsapp":
		if err := e.launch("whatsapp"); err == nil {
			return Result{Output: "Opened WhatsApp."}, true, nil
		}
		_ = e.openURL("https://web.whatsapp.com")
		return Result{Output: "Opened WhatsApp Web."}, true, nil
	case "youtube":
		_ = e.openURL("https://www.youtube.com")
		return Result{Output: "Opened YouTube."}, true, nil
	case "gmail", "calendar", "settings", "downloads":
		if lower == "downloads" {
			out, err := runDeviceControl("open_folder", "downloads")
			return Result{Output: out}, true, err
		}
		out, err := e.launchWithDiscovery(ctx, lower)
		return Result{Output: out}, true, err
	case "chrome", "brave", "edge", "firefox", "notepad", "calculator", "calc", "vscode", "spotify", "explorer":
		appName := lower
		if appName == "calc" {
			appName = "calculator"
		}
		if err := e.launch(appName); err != nil {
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
			res, err := e.browse(targetURL)
			return res, true, err
		}
		if strings.Contains(site, ".") && !strings.Contains(site, " ") {
			targetURL := site
			if !strings.HasPrefix(strings.ToLower(site), "http") {
				targetURL = "https://" + site
			}
			res, err := e.browse(targetURL)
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
			if allowed, err := e.permissionAllowed("manage_apps", "*"); err == nil && allowed {
				out, err := manageApplication(spec.action, appName)
				if err == nil && e.desktopCtx != nil && spec.action == "focus" {
					e.desktopCtx.RecordApp(appName, appName)
				}
				return Result{Output: out}, true, err
			}
		}
	}

	// 2b. Direct UI / Keyboard / Mouse / Clipboard fast actions
	if m := reClickTarget.FindStringSubmatch(cleaned); len(m) == 3 && e.desktop != nil && e.desktop.Available() {
		kind := strings.ToLower(m[1])
		target := strings.TrimSpace(m[2])
		out, err := e.desktop.ClickElement(ctx, "", target, "", 0, true)
		_ = kind
		return Result{Output: out}, true, err
	}
	if m := reTypeText.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		err := e.desktop.TypeText(ctx, "", "", m[1], false)
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Typed text."}, true, nil
	}
	if m := rePressKey.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		err := e.desktop.PressKeys(ctx, "", strings.ReplaceAll(m[1], " ", "+"))
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Pressed " + m[1] + "."}, true, nil
	}
	if m := reCopyText.FindStringSubmatch(cleaned); len(m) == 2 && e.desktop != nil && e.desktop.Available() {
		if err := e.desktop.ClipboardSet(ctx, m[1]); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Copied to clipboard."}, true, nil
	}

	// 3. YouTube play direct & Google Search
	if m := rePlayYouTube.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		out, err := runDeviceControl("play_youtube", query)
		return Result{Output: out}, true, err
	}
	if m := rePlaySongDirect.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		if query != "" && !strings.EqualFold(query, "pause") && !strings.EqualFold(query, "music") && !strings.EqualFold(query, "video") {
			out, err := runDeviceControl("play_youtube", query)
			return Result{Output: out}, true, err
		}
	}
	if m := reSearchGoogle.FindStringSubmatch(cleaned); len(m) == 2 {
		query := strings.TrimSpace(m[1])
		if err := e.openURL("https://www.google.com/search?q=" + url.QueryEscape(query)); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Searching Google for " + query + "."}, true, nil
	}

	// 4. Quick answers for time & installed apps
	switch lower {
	case "what time is it", "what is the time", "what's the time", "current time", "time":
		return Result{Output: "The current time is " + time.Now().Format("3:04 PM") + "."}, true, nil
	case "list installed apps", "installed apps", "discover apps":
		if e.discovery != nil {
			apps := e.discovery.Apps(ctx)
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
		out, err := runDeviceControl("set_volume", m[1])
		return Result{Output: out}, true, err
	}
	if m := reSetBrightness.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := runDeviceControl("set_brightness", m[1])
		return Result{Output: out}, true, err
	}
	switch lower {
	case "volume up", "increase volume", "turn up volume", "louder", "awaaz badhao", "awaz badhao", "sound badhao":
		out, err := runDeviceControl("volume_up", "")
		return Result{Output: out}, true, err
	case "volume down", "decrease volume", "turn down volume", "quieter", "awaaz kam karo", "awaz kam karo", "sound kam karo":
		out, err := runDeviceControl("volume_down", "")
		return Result{Output: out}, true, err
	case "mute", "mute volume", "mute audio", "awaaz band karo":
		out, err := runDeviceControl("volume_mute", "")
		return Result{Output: out}, true, err
	case "unmute", "unmute volume", "unmute audio":
		out, err := runDeviceControl("volume_unmute", "")
		return Result{Output: out}, true, err
	case "pause", "pause music", "play music", "resume music", "play pause":
		out, err := runDeviceControl("media_play_pause", "")
		return Result{Output: out}, true, err
	case "next track", "next song", "skip song":
		out, err := runDeviceControl("media_next", "")
		return Result{Output: out}, true, err
	case "previous track", "previous song":
		out, err := runDeviceControl("media_prev", "")
		return Result{Output: out}, true, err
	case "brightness up", "increase brightness":
		out, err := runDeviceControl("brightness_up", "")
		return Result{Output: out}, true, err
	case "brightness down", "decrease brightness":
		out, err := runDeviceControl("brightness_down", "")
		return Result{Output: out}, true, err
	case "take a screenshot", "take screenshot", "screenshot", "screenshot lo":
		out, err := runDeviceControl("screenshot", "")
		return Result{Output: out}, true, err
	case "lock screen", "lock my pc", "lock computer":
		out, err := runDeviceControl("lock_screen", "")
		return Result{Output: out}, true, err
	case "battery", "battery status", "check battery":
		out, err := runDeviceControl("battery_status", "")
		return Result{Output: out}, true, err
	case "minimize all", "show desktop":
		_, err := runPowerShellDeviceScript(`(New-Object -ComObject Shell.Application).MinimizeAll()`)
		return Result{Output: "Showing desktop."}, true, err
	case "switch window":
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys('%{TAB}')`)
		return Result{Output: "Switched window."}, true, err
	case "new tab":
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys('^t')`)
		return Result{Output: "Opened a new tab."}, true, err
	case "close tab":
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys('^w')`)
		return Result{Output: "Closed the tab."}, true, err
	case "refresh", "refresh page", "reload page":
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys('{F5}')`)
		return Result{Output: "Refreshed."}, true, err
	case "copy", "copy this", "copy that":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "ctrl+c")
			return Result{Output: "Copied selection."}, true, err
		}
	case "paste", "paste it", "paste that":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "ctrl+v")
			return Result{Output: "Pasted."}, true, err
		}
	case "cut":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "ctrl+x")
			return Result{Output: "Cut selection."}, true, err
		}
	case "read clipboard", "what is in clipboard", "clipboard":
		if e.desktop != nil && e.desktop.Available() {
			txt, err := e.desktop.ClipboardGet(ctx)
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
			ocr, err := e.desktop.RunOCR(ctx, "")
			if err != nil {
				return Result{}, true, err
			}
			return Result{Output: ocr.Text}, true, nil
		}
	case "running apps", "open windows", "list windows":
		out, err := inspectDesktop("windows", "")
		return Result{Output: out}, true, err
	case "storage", "disk space", "check storage":
		out, err := inspectDesktop("storage", "")
		return Result{Output: out}, true, err
	}

	return Result{}, false, nil
}

func (e *Engine) tryContextualCommand(ctx context.Context, cleaned, lower string) (Result, bool, error) {
	if e.desktopCtx == nil {
		return Result{}, false, nil
	}
	_, previousApp, lastWindow, lastFile, lastFolder, lastContact, lastMessage := e.desktopCtx.Snapshot()

	switch lower {
	case "open it":
		if lastFile != "" {
			if err := e.openURL(lastFile); err != nil {
				return Result{}, true, err
			}
			return Result{Output: "Opened " + filepath.Base(lastFile) + "."}, true, nil
		}
		if lastFolder != "" {
			if err := e.openURL(lastFolder); err != nil {
				return Result{}, true, err
			}
			return Result{Output: "Opened " + lastFolder + "."}, true, nil
		}
		return Result{Output: "Nothing recent in context to open."}, true, nil
	case "close this", "close window", "close active window":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.WindowAction(ctx, "close", "foreground")
			return Result{Output: "Closed active window."}, true, err
		}
	case "minimize this", "minimize window":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.WindowAction(ctx, "minimize", "foreground")
			return Result{Output: "Minimized active window."}, true, err
		}
	case "maximize this", "maximize window":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.WindowAction(ctx, "maximize", "foreground")
			return Result{Output: "Maximized active window."}, true, err
		}
	case "open the previous application", "previous application", "previous app", "switch back", "pichla app kholo":
		target := previousApp
		if target == "" {
			target = lastWindow
		}
		if target != "" {
			out, err := e.launchWithDiscovery(ctx, target)
			return Result{Output: out}, true, err
		}
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "alt+tab")
			return Result{Output: "Switched to previous application."}, true, err
		}
	case "scroll down", "niche scroll karo":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.Scroll(ctx, "", "down", 5)
			return Result{Output: "Scrolled down."}, true, err
		}
	case "scroll up", "upar scroll karo":
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.Scroll(ctx, "", "up", 5)
			return Result{Output: "Scrolled up."}, true, err
		}
	case "send it":
		if isValidRecipientCandidate(lastContact) && lastMessage != "" {
			if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
				if err := client.WhatsAppSend(ctx, lastContact, lastMessage); err == nil {
					return Result{Output: fmt.Sprintf("Sent message to %s.", lastContact)}, true, nil
				}
			}
		}
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "enter")
			return Result{Output: "Triggered send."}, true, err
		}
	case "undo", "undo that", "undo the last action", "undo last action":
		if act, ok := e.desktopCtx.PopUndo(); ok {
			out, err := act.Undo()
			return Result{Output: out}, true, err
		}
		if e.desktop != nil && e.desktop.Available() {
			err := e.desktop.PressKeys(ctx, "", "ctrl+z")
			return Result{Output: "Sent Undo (Ctrl+Z)."}, true, err
		}
	}

	if m := reSelectOrdinal.FindStringSubmatch(cleaned); len(m) == 2 {
		idx := parseOrdinalIndex(m[1])
		if idx > 0 && e.desktop != nil && e.desktop.Available() {
			out, err := e.desktop.SelectOption(ctx, "", "", idx)
			return Result{Output: out}, true, err
		}
	}
	if m := reSelectOptionNum.FindStringSubmatch(cleaned); len(m) == 2 {
		idx := parseOrdinalIndex(m[1])
		if idx > 0 && e.desktop != nil && e.desktop.Available() {
			out, err := e.desktop.SelectOption(ctx, "", "", idx)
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
	home, err := os.UserHomeDir()
	if err != nil {
		return value
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "desktop":
		return filepath.Join(home, "Desktop")
	case "downloads":
		return filepath.Join(home, "Downloads")
	case "documents":
		return filepath.Join(home, "Documents")
	case "pictures":
		return filepath.Join(home, "Pictures")
	case "music":
		return filepath.Join(home, "Music")
	case "videos":
		return filepath.Join(home, "Videos")
	default:
		return value
	}
}
