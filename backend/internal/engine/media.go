package engine

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"lisa/internal/desktop"
	"lisa/internal/mcpbridge"
)

type mediaStateTracker struct {
	mu          sync.Mutex
	activeQuery string
	activeApp   string
	startedAt   time.Time
}

func (e *Engine) playMediaRequest(ctx context.Context, query, platform string, allowSimultaneous bool) (string, error) {
	query = strings.TrimSpace(query)
	displayPlatform := strings.ToLower(strings.TrimSpace(platform))
	if displayPlatform == "" {
		displayPlatform = "youtube"
	}
	if displayPlatform == "youtube" {
		displayPlatform = "YouTube"
	}
	return e.executeAuthorizedOperation(ctx, "play "+query, "device_control", "*", fmt.Sprintf("Allow LISA to play %q using %s?", query, displayPlatform), false, func(actionCtx context.Context) (string, error) {
		return e.playMediaRequestAuthorized(actionCtx, query, platform, allowSimultaneous)
	})
}

func (e *Engine) playMediaRequestAuthorized(ctx context.Context, query, platform string, allowSimultaneous bool) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errors.New("song, artist, or playlist query is required")
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	if platform == "" {
		platform = "youtube"
	}

	// Prevent duplicate identical play request within 4s unless explicitly different
	if e.mediaTracker != nil {
		e.mediaTracker.mu.Lock()
		dup := strings.EqualFold(e.mediaTracker.activeQuery, query) &&
			strings.EqualFold(e.mediaTracker.activeApp, platform) &&
			time.Since(e.mediaTracker.startedAt) < 4*time.Second
		e.mediaTracker.mu.Unlock()
		if dup && e.verifyAnyMediaPlaying(ctx) {
			return fmt.Sprintf("Already playing %q on %s.", query, platform), nil
		}
	}

	// Avoid simultaneous audio streams unless explicitly requested
	if !allowSimultaneous {
		if e.mediaCtrl != nil {
			_, _ = e.mediaCtrl.PauseOtherSessions(ctx, platform)
		}
		if e.mcpHub != nil && platform != "youtube" && platform != "chrome" && platform != "brave" && platform != "edge" {
			_, _ = e.mcpHub.ControlBrowserMedia(ctx, "pause")
		}
	}

	var out string
	var err error
	switch platform {
	case "spotify":
		out, err = e.playInSpotify(ctx, query)
	case "wmp", "windows media player", "media player":
		out, err = e.playInMediaPlayer(ctx, query)
	case "vlc":
		out, err = e.playInVLC(ctx, query)
	case "chrome", "edge", "brave", "firefox", "opera", "vivaldi":
		out, err = e.playInYouTube(ctx, query, platform)
	default:
		out, err = e.playInYouTube(ctx, query, "")
	}
	if err != nil {
		return "", err
	}
	if e.mediaTracker != nil {
		e.mediaTracker.mu.Lock()
		e.mediaTracker.activeQuery = query
		e.mediaTracker.activeApp = platform
		e.mediaTracker.startedAt = time.Now()
		e.mediaTracker.mu.Unlock()
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordApp(platform, query)
	}
	return out, nil
}

func (e *Engine) playInYouTube(ctx context.Context, query, browserHint string) (string, error) {
	// Prefer Playwright MCP so LISA clicks the first video result inside a single
	// reusable browser tab and verifies HTML5 <video> playback actually started.
	pwAllowed := os.Getenv("LISA_DISABLE_DESKTOP_WATCHER") == "" && os.Getenv("LISA_DISABLE_PLAYWRIGHT_MCP") == ""
	if pwAllowed && e.mcpHub != nil && e.mcpHub.PlaywrightAvailable() {
		pwCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		res, err := e.mcpHub.PlayYouTube(pwCtx, query)
		cancel()
		if err == nil && res.Verified {
			title := res.Title
			if title == "" {
				title = query
			}
			if browserHint != "" {
				return fmt.Sprintf("Playing %q on YouTube in %s (verified playing).", title, browserHint), nil
			}
			return fmt.Sprintf("Playing %q on YouTube (verified playing).", title), nil
		}
		if err == nil && !res.Verified {
			// Give GSMTC one short check in case video buffered right after DOM check
			if e.verifyAnyMediaPlaying(ctx) {
				title := res.Title
				if title == "" {
					title = query
				}
				return fmt.Sprintf("Playing %q on YouTube (verified active session).", title), nil
			}
			title := res.Title
			if title == "" {
				title = query
			}
			return fmt.Sprintf("Opened %q on YouTube, but playback could not be verified. Select Play if it did not start.", title), nil
		}
	}

	// Browser URL + GSMTC verification fallback when Playwright MCP is unavailable
	searchURL := "https://www.youtube.com/results?search_query=" + url.QueryEscape(query)
	if browserHint != "" {
		if _, err := e.browseInBrowser(browserHint, searchURL); err != nil {
			return "", fmt.Errorf("open YouTube search in %s: %w", browserHint, err)
		}
		return fmt.Sprintf("Opened YouTube for %q in %s.", query, browserHint), nil
	}
	if err := e.openURL(searchURL); err != nil {
		return "", fmt.Errorf("open YouTube search: %w", err)
	}
	return fmt.Sprintf("Opened YouTube search for %q.", query), nil
}

func (e *Engine) playInSpotify(ctx context.Context, query string) (string, error) {
	// Spotify URI opens search directly inside Spotify Desktop without duplicate tabs
	if err := e.openURL("spotify:search:" + url.PathEscape(query)); err != nil {
		if _, lErr := e.launchWithDiscovery(ctx, "spotify"); lErr != nil {
			return "", fmt.Errorf("open Spotify for %q: %w", query, lErr)
		}
	}
	if e.desktop != nil && e.desktop.Available() {
		_, _ = e.desktop.EnsureAppReady(ctx, desktop.AppEntry{Name: "Spotify", ProcessName: "Spotify"}, 6000)
		// Press Enter on Top Result or trigger GSMTC Play after search renders
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(1400 * time.Millisecond):
		}
		// Focus & press Enter or click Play button in Spotify UI
		_, err := e.desktop.ClickElement(ctx, "Spotify", "Play", "", 0, false)
		if err != nil {
			_ = e.desktop.PressKeys(ctx, "Spotify", "enter")
			time.Sleep(350 * time.Millisecond)
			if e.mediaCtrl != nil {
				_, _, _ = e.mediaCtrl.GSMTCControl(ctx, "play", "Spotify")
			}
		}
	}
	if e.verifyAppPlaying(ctx, "Spotify") {
		return fmt.Sprintf("Playing %q on Spotify (verified playing).", query), nil
	}
	return fmt.Sprintf("Searched %q in Spotify (auto-playback unverified; click Play if Spotify did not auto-start).", query), nil
}

func (e *Engine) playInMediaPlayer(ctx context.Context, query string) (string, error) {
	if _, err := e.launchWithDiscovery(ctx, "Media Player"); err != nil {
		if err2 := e.openURL("mswindowsmusic:"); err2 != nil {
			return "", fmt.Errorf("open Windows Media Player: %w", err)
		}
	}
	if e.desktop != nil && e.desktop.Available() {
		_, _ = e.desktop.EnsureAppReady(ctx, desktop.AppEntry{Name: "Media Player", ProcessName: "Microsoft.Media.Player"}, 5000)
		_ = e.desktop.PressKeys(ctx, "Media Player", "ctrl+f")
		time.Sleep(250 * time.Millisecond)
		_ = e.desktop.TypeText(ctx, "Media Player", "", query, true)
		time.Sleep(500 * time.Millisecond)
		_, _ = e.desktop.ClickElement(ctx, "Media Player", "Play", "", 0, false)
	}
	if e.verifyAppPlaying(ctx, "ZuneMusic|Media") {
		return fmt.Sprintf("Playing %q in Windows Media Player (verified).", query), nil
	}
	return fmt.Sprintf("Searched %q in Windows Media Player.", query), nil
}

func (e *Engine) playInVLC(ctx context.Context, query string) (string, error) {
	if _, err := e.launchWithDiscovery(ctx, "vlc"); err != nil {
		return "", err
	}
	if e.mediaCtrl != nil {
		sess, _, gErr := e.mediaCtrl.GSMTCControl(ctx, "play", "vlc")
		if gErr == nil && strings.EqualFold(sess.Status, "Playing") {
			return fmt.Sprintf("Playing in VLC (%s).", query), nil
		}
	}
	return "Opened VLC media player.", nil
}

func (e *Engine) verifyAnyMediaPlaying(ctx context.Context) bool {
	if e.mediaCtrl == nil {
		return false
	}
	st, err := e.mediaCtrl.GetAudioState(ctx)
	if err != nil {
		return false
	}
	for _, s := range st.Sessions {
		if strings.EqualFold(s.Status, "Playing") {
			return true
		}
	}
	return false
}

func (e *Engine) verifyAppPlaying(ctx context.Context, pattern string) bool {
	if e.mediaCtrl == nil {
		return false
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		st, err := e.mediaCtrl.GetAudioState(ctx)
		if err == nil {
			for _, s := range st.Sessions {
				if strings.EqualFold(s.Status, "Playing") &&
					(pattern == "" || strings.Contains(strings.ToLower(s.AppID), strings.ToLower(pattern))) {
					return true
				}
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(350 * time.Millisecond):
		}
	}
	return false
}

func (e *Engine) controlMediaPlayback(ctx context.Context, op, appFilter string) (string, error) {
	return e.executeAuthorizedOperation(ctx, "media "+strings.TrimSpace(op), "device_control", "*", "Allow LISA to control media playback?", false, func(actionCtx context.Context) (string, error) {
		return e.controlMediaPlaybackAuthorized(actionCtx, op, appFilter)
	})
}

func (e *Engine) controlMediaPlaybackAuthorized(ctx context.Context, op, appFilter string) (string, error) {
	op = strings.ToLower(strings.TrimSpace(op))
	// Check Playwright MCP active tab if targeting YouTube/browser or active session
	if e.mcpHub != nil && (appFilter == "" || strings.Contains(strings.ToLower(appFilter), "youtube") || strings.Contains(strings.ToLower(appFilter), "browser")) {
		browserResult, browserErr := e.mcpHub.ControlBrowserMedia(ctx, op)
		if output, handled, outcomeErr := browserMediaCommandOutcome(op, browserResult, browserErr); outcomeErr != nil || handled {
			return output, outcomeErr
		}
	}
	if e.mediaCtrl != nil {
		sess, fallback, err := e.mediaCtrl.GSMTCControl(ctx, op, appFilter)
		return windowsMediaCommandOutcome(op, sess, fallback, err)
	}
	return runDeviceControlContext(ctx, map[string]string{
		"play":     "media_play_pause",
		"pause":    "media_play_pause",
		"resume":   "media_play_pause",
		"toggle":   "media_play_pause",
		"next":     "media_next",
		"previous": "media_prev",
	}[op], "")
}

func browserMediaCommandOutcome(op string, result mcpbridge.BrowserMediaResult, err error) (string, bool, error) {
	if err != nil {
		if errors.Is(err, mcpbridge.ErrNoBrowserMediaSession) {
			return "", false, nil
		}
		return "", true, fmt.Errorf("browser media action outcome is uncertain; it was not retried through another player: %w", err)
	}
	if !result.ActionAttempted {
		return "", false, nil
	}
	if !result.Verified {
		return fmt.Sprintf("Browser media %s command was sent; playback state is unverified.", op), true, nil
	}
	state := "paused"
	if result.Playing {
		state = "playing"
	}
	if op == "stop" {
		state = "stopped"
	}
	if result.Title != "" {
		return fmt.Sprintf("Media %s: %s.", state, result.Title), true, nil
	}
	return fmt.Sprintf("Media %s.", state), true, nil
}

func windowsMediaCommandOutcome(op string, session desktop.MediaSession, fallback bool, err error) (string, error) {
	if err != nil {
		return "", fmt.Errorf("Windows media action outcome is uncertain; it was not retried through another player: %w", err)
	}
	if fallback {
		return fmt.Sprintf("Sent media %s command; playback state may be unavailable.", op), nil
	}
	detail := session.Title
	if session.Artist != "" && detail != "" {
		detail += " — " + session.Artist
	}
	if detail != "" {
		return fmt.Sprintf("Media %s (%s): %s.", strings.ToLower(session.Status), op, detail), nil
	}
	return fmt.Sprintf("Media %s (%s).", strings.ToLower(session.Status), op), nil
}

func (e *Engine) currentMediaStatus(ctx context.Context) (desktop.AudioState, error) {
	if e.mediaCtrl == nil {
		return desktop.AudioState{}, errors.New("media controller unavailable")
	}
	return e.mediaCtrl.GetAudioState(ctx)
}
