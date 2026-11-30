package engine

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"jarvis/internal/desktop"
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
)

func matchWhatsAppIntent(input string) (contact, body string, matched bool) {
	cleaned := strings.TrimSpace(input)
	lower := strings.ToLower(cleaned)
	if !strings.Contains(lower, "whatsapp") {
		return "", "", false
	}
	if lower == "whatsapp" || lower == "open whatsapp" || lower == "launch whatsapp" {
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

// tryFastLocalCommand handles high-frequency natural-language voice commands
// directly in Go without waiting for an LLM round-trip.
func (e *Engine) tryFastLocalCommand(input string) (Result, bool, error) {
	cleaned := strings.TrimSpace(input)
	cleaned = strings.TrimRight(cleaned, ".!?")
	lower := strings.ToLower(cleaned)
	if lower == "" {
		return Result{}, false, nil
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

	// 0g. WhatsApp voice intents
	if contact, body, matched := matchWhatsAppIntent(cleaned); matched {
		// If an E.164 phone number is targeted and cloud API is configured, defer to AI confirmation tool
		if strings.HasPrefix(contact, "+") || (len(contact) > 0 && contact[0] >= '0' && contact[0] <= '9') {
			if e.integrations != nil && e.integrations.WhatsAppConfigured() {
				return Result{}, false, nil
			}
		}
		if contact != "" && body != "" {
			if client, err := e.desktopAvailable(desktop.WhatsApp); err == nil && client != nil {
				_ = client.WhatsAppSend(context.Background(), contact, body)
				return Result{Output: fmt.Sprintf("Sent WhatsApp message to %s.", contact)}, true, nil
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

	// Chained hand-to-hand fast commands ("... and then ...")
	for _, sep := range []string{" and then ", " then "} {
		if idx := strings.Index(lower, sep); idx > 0 {
			part1 := strings.TrimSpace(cleaned[:idx])
			part2 := strings.TrimSpace(cleaned[idx+len(sep):])
			if part1 != "" && part2 != "" {
				r1, ok1, err1 := e.tryFastLocalCommand(part1)
				if ok1 && err1 == nil {
					r2, ok2, err2 := e.tryFastLocalCommand(part2)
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

	// 1. Direct "open <folder/app/webapp>"
	if strings.HasPrefix(lower, "open ") {
		target := strings.TrimSpace(strings.TrimPrefix(lower, "open "))
		switch target {
		case "desktop", "downloads", "documents", "pictures", "music", "videos", "home":
			if allowed, err := e.permissionAllowed("device_control", "*"); err == nil && allowed {
				out, err := runDeviceControl("open_folder", target)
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
		if isSupportedApp(target) {
			if allowed, err := e.permissionAllowed("open_app", "*"); err == nil && allowed {
				if err := e.launch(target); err != nil {
					return Result{}, true, fmt.Errorf("open %s: %w", target, err)
				}
				return Result{Output: "Opening " + target + "."}, true, nil
			}
		}
		if siteURL, ok := webAppURL(target); ok {
			res, err := e.browse(siteURL)
			return res, true, err
		}
	}

	// 1b. Single-word direct app or website trigger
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
	case "chrome", "brave", "edge", "firefox", "notepad", "calculator", "calc", "vscode", "spotify", "explorer":
		appName := lower
		if appName == "calc" {
			appName = "calculator"
		}
		if err := e.launch(appName); err != nil {
			return Result{}, true, fmt.Errorf("open %s: %w", appName, err)
		}
		return Result{Output: "Opening " + appName + "."}, true, nil
	}

	// 1c. "navigate to <site>"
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

	// 2. "close <app>" / "focus <app>" / "switch to <app>"
	if strings.HasPrefix(lower, "close ") {
		appName := strings.TrimSpace(strings.TrimPrefix(lower, "close "))
		if appName != "" && appName != "tab" && appName != "window" {
			if allowed, err := e.permissionAllowed("manage_apps", "*"); err == nil && allowed {
				out, err := manageApplication("close", appName)
				return Result{Output: out}, true, err
			}
		}
	}
	if strings.HasPrefix(lower, "focus ") || strings.HasPrefix(lower, "switch to ") {
		appName := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(lower, "focus "), "switch to "))
		if appName != "" {
			if allowed, err := e.permissionAllowed("manage_apps", "*"); err == nil && allowed {
				out, err := manageApplication("focus", appName)
				return Result{Output: out}, true, err
			}
		}
	}

	// 3. YouTube play direct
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

	// 4. Quick answers for time
	switch lower {
	case "what time is it", "what is the time", "what's the time", "current time", "time":
		return Result{Output: "The current time is " + time.Now().Format("3:04 PM") + "."}, true, nil
	}

	// 5. Volume, media, brightness, screenshot, lock, battery, desktop shortcuts
	if m := reSetVolume.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := runDeviceControl("set_volume", m[1])
		return Result{Output: out}, true, err
	}
	if m := reSetBrightness.FindStringSubmatch(cleaned); len(m) == 2 {
		out, err := runDeviceControl("set_brightness", m[1])
		return Result{Output: out}, true, err
	}
	switch lower {
	case "volume up", "increase volume", "turn up volume", "louder":
		out, err := runDeviceControl("volume_up", "")
		return Result{Output: out}, true, err
	case "volume down", "decrease volume", "turn down volume", "quieter":
		out, err := runDeviceControl("volume_down", "")
		return Result{Output: out}, true, err
	case "mute", "mute volume", "mute audio":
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
	case "take a screenshot", "take screenshot", "screenshot":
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
	case "running apps", "open windows", "list windows":
		out, err := inspectDesktop("windows", "")
		return Result{Output: out}, true, err
	case "storage", "disk space", "check storage":
		out, err := inspectDesktop("storage", "")
		return Result{Output: out}, true, err
	}

	return Result{}, false, nil
}

