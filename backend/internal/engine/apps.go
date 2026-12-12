package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"lisa/internal/desktop"
)

func startApplication(name string, args ...string) error {
	var candidates []string
	switch name {
	case "chrome":
		if runtime.GOOS == "windows" {
			candidates = append(candidates, "chrome.exe",
				filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"))
		} else {
			candidates = []string{"google-chrome", "chromium", "chrome"}
		}
	case "edge":
		if runtime.GOOS == "windows" {
			candidates = []string{"msedge.exe",
				filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe")}
		} else {
			candidates = []string{"microsoft-edge", "microsoft-edge-stable"}
		}
	case "brave":
		if runtime.GOOS == "windows" {
			candidates = []string{"brave.exe",
				filepath.Join(os.Getenv("LOCALAPPDATA"), "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				filepath.Join(os.Getenv("ProgramFiles"), "BraveSoftware", "Brave-Browser", "Application", "brave.exe")}
		} else {
			candidates = []string{"brave-browser", "brave"}
		}
	case "firefox":
		if runtime.GOOS == "windows" {
			candidates = []string{"firefox.exe",
				filepath.Join(os.Getenv("ProgramFiles"), "Mozilla Firefox", "firefox.exe"),
				filepath.Join(os.Getenv("ProgramFiles(x86)"), "Mozilla Firefox", "firefox.exe")}
		} else {
			candidates = []string{"firefox"}
		}
	case "opera":
		if runtime.GOOS == "windows" {
			candidates = []string{"opera.exe",
				filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Opera", "launcher.exe"),
				filepath.Join(os.Getenv("ProgramFiles"), "Opera", "launcher.exe")}
		} else {
			candidates = []string{"opera"}
		}
	case "vivaldi":
		if runtime.GOOS == "windows" {
			candidates = []string{"vivaldi.exe",
				filepath.Join(os.Getenv("LOCALAPPDATA"), "Vivaldi", "Application", "vivaldi.exe"),
				filepath.Join(os.Getenv("ProgramFiles"), "Vivaldi", "Application", "vivaldi.exe")}
		} else {
			candidates = []string{"vivaldi"}
		}
	case "vscode":
		if runtime.GOOS == "windows" {
			candidates = append(candidates, "Code.exe",
				filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Microsoft VS Code", "Code.exe"))
		} else {
			candidates = []string{"code"}
		}
	case "notepad":
		if runtime.GOOS == "windows" {
			candidates = []string{"notepad.exe"}
		} else {
			return errors.New("notepad is only available on Windows")
		}
	case "calculator":
		if runtime.GOOS == "windows" {
			candidates = []string{"calc.exe"}
		} else {
			candidates = []string{"gnome-calculator", "kcalc", "xcalc"}
		}
	case "explorer":
		if runtime.GOOS == "windows" {
			candidates = []string{"explorer.exe"}
		} else {
			candidates = []string{"xdg-open"}
		}
	case "paint":
		if runtime.GOOS == "windows" {
			candidates = []string{"mspaint.exe"}
		} else {
			return errors.New("paint is only available on Windows")
		}
	case "taskmanager":
		if runtime.GOOS == "windows" {
			candidates = []string{"taskmgr.exe"}
		} else {
			return errors.New("task manager is only available on Windows")
		}
	case "snippingtool":
		if runtime.GOOS == "windows" {
			candidates = []string{"SnippingTool.exe", "snippingtool.exe"}
		} else {
			return errors.New("snipping tool is only available on Windows")
		}
	case "settings":
		return openURL("ms-settings:")
	case "clock":
		return openURL("ms-clock:")
	case "camera":
		return openURL("microsoft.windows.camera:")
	case "store":
		return openURL("ms-windows-store:")
	case "spotify":
		if runtime.GOOS == "windows" {
			candidates = []string{"Spotify.exe",
				filepath.Join(os.Getenv("APPDATA"), "Spotify", "Spotify.exe")}
		} else {
			candidates = []string{"spotify"}
		}
	case "discord":
		if runtime.GOOS == "windows" {
			candidates = []string{"Discord.exe",
				filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord", "Update.exe")}
		} else {
			candidates = []string{"discord"}
		}
	case "vlc":
		if runtime.GOOS == "windows" {
			candidates = []string{"vlc.exe",
				filepath.Join(os.Getenv("ProgramFiles"), "VideoLAN", "VLC", "vlc.exe"),
				filepath.Join(os.Getenv("ProgramFiles(x86)"), "VideoLAN", "VLC", "vlc.exe")}
		} else {
			candidates = []string{"vlc"}
		}
	case "whatsapp":
		if runtime.GOOS == "windows" {
			if err := openURL("whatsapp:"); err == nil {
				return nil
			}
			candidates = []string{
				filepath.Join(os.Getenv("LOCALAPPDATA"), "WhatsApp", "WhatsApp.exe"),
				"WhatsApp.exe",
			}
		} else {
			candidates = []string{"whatsapp"}
		}
	default:
		if runtime.GOOS == "windows" {
			if uri, ok := windowsSettingsURI(name); ok {
				return openURL(uri)
			}
		}
		return fmt.Errorf("%s is not a built-in application", name)
	}

	for _, candidate := range candidates {
		path, err := resolveExecutable(candidate)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, args...)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start application: %w", err)
		}
		return cmd.Process.Release()
	}
	return fmt.Errorf("%s was not found; install it or add it to PATH", name)
}

func isSupportedBrowser(name string) bool {
	switch name {
	case "chrome", "edge", "brave", "firefox", "opera", "vivaldi":
		return true
	default:
		return false
	}
}

// isSupportedApp returns true for every app name the backend can open.
func isSupportedApp(name string) bool {
	if isSupportedBrowser(name) {
		return true
	}
	switch name {
	case "vscode", "notepad", "calculator", "explorer", "paint", "taskmanager",
		"snippingtool", "settings", "clock", "camera", "store", "spotify", "discord", "vlc", "whatsapp":
		return true
	default:
		return false
	}
}

// webAppURL maps common web-service names to their canonical URL so LISA can
// open them in the browser when the user asks to "open youtube", etc.
func webAppURL(name string) (string, bool) {
	urls := map[string]string{
		"youtube":       "https://www.youtube.com",
		"spotify":       "https://open.spotify.com",
		"gmail":         "https://mail.google.com",
		"google":        "https://www.google.com",
		"maps":          "https://maps.google.com",
		"whatsapp":      "https://web.whatsapp.com",
		"twitter":       "https://twitter.com",
		"x":             "https://x.com",
		"instagram":     "https://www.instagram.com",
		"facebook":      "https://www.facebook.com",
		"github":        "https://github.com",
		"netflix":       "https://www.netflix.com",
		"amazon":        "https://www.amazon.com",
		"reddit":        "https://www.reddit.com",
		"linkedin":      "https://www.linkedin.com",
		"chatgpt":       "https://chat.openai.com",
		"wikipedia":     "https://www.wikipedia.org",
		"drive":         "https://drive.google.com",
		"docs":          "https://docs.google.com",
		"sheets":        "https://sheets.google.com",
		"calendar":      "https://calendar.google.com",
		"meet":          "https://meet.google.com",
		"zoom":          "https://zoom.us",
		"discord":       "https://discord.com/app",
		"slack":         "https://app.slack.com",
		"notion":        "https://www.notion.so",
		"stackoverflow": "https://stackoverflow.com",
	}
	url, ok := urls[strings.ToLower(strings.TrimSpace(name))]
	return url, ok
}

func openURL(value string) error {
	var executable string
	var args []string
	switch runtime.GOOS {
	case "windows":
		executable = "rundll32.exe"
		args = []string{"url.dll,FileProtocolHandler", value}
	case "darwin":
		executable = "open"
		args = []string{value}
	default:
		executable = "xdg-open"
		args = []string{value}
	}
	path, err := exec.LookPath(executable)
	if err != nil {
		return fmt.Errorf("find browser opener %s: %w", executable, err)
	}
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start browser opener: %w", err)
	}
	return cmd.Process.Release()
}

// windowsSettingsURI resolves common Windows Settings pages to ms-settings URIs.
func windowsSettingsURI(name string) (string, bool) {
	settingsURIs := map[string]string{
		"settings":               "ms-settings:",
		"windows settings":       "ms-settings:",
		"wifi settings":          "ms-settings:network-wifi",
		"wifi":                   "ms-settings:network-wifi",
		"bluetooth":              "ms-settings:bluetooth",
		"display settings":       "ms-settings:display",
		"display":                "ms-settings:display",
		"sound settings":         "ms-settings:sound",
		"sound":                  "ms-settings:sound",
		"windows update":         "ms-settings:windowsupdate",
		"update settings":        "ms-settings:windowsupdate",
		"privacy settings":       "ms-settings:privacy",
		"apps settings":          "ms-settings:appsfeatures",
		"battery settings":       "ms-settings:batterysaver",
		"notifications settings": "ms-settings:notifications",
		"personalization":        "ms-settings:personalization",
	}
	uri, ok := settingsURIs[strings.ToLower(strings.TrimSpace(name))]
	return uri, ok
}

// launchWithDiscovery opens an app via built-in fast paths, web shortcuts, or
// the dynamic Windows application discovery index + 9-step auto-recovery.
func (e *Engine) launchWithDiscovery(ctx context.Context, rawName string, args ...string) (string, error) {
	return e.launchWithDiscoveryInput(ctx, rawName, rawName, args...)
}

func (e *Engine) launchWithDiscoveryInput(ctx context.Context, input, rawName string, args ...string) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "open_app", "*", "Allow LISA to open "+strings.TrimSpace(rawName)+"?", false, func(actionCtx context.Context) (string, error) {
		return e.launchWithDiscoveryAuthorized(actionCtx, rawName, args...)
	})
}

func (e *Engine) launchAppContext(ctx context.Context, input, name string, args ...string) error {
	_, err := e.executeAuthorizedOperation(ctx, input, "open_app", "*", "Allow LISA to open "+strings.TrimSpace(name)+"?", false, func(context.Context) (string, error) {
		if e.launch == nil {
			return "", errors.New("application launcher is unavailable")
		}
		return "", e.launch(name, args...)
	})
	return err
}

func (e *Engine) manageApplicationContext(ctx context.Context, input, action, appName string) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	forceConfirmation := action == "close" || action == "restart"
	prompt := "Allow LISA to " + action + " " + strings.TrimSpace(appName) + "?"
	if action == "close" {
		prompt = "Close " + strings.TrimSpace(appName) + "? Unsaved work may be lost."
	} else if action == "restart" {
		prompt = "Restart " + strings.TrimSpace(appName) + "? Unsaved work may be lost."
	}
	return e.executeAuthorizedOperation(ctx, input, "manage_apps", "*", prompt, forceConfirmation, func(context.Context) (string, error) {
		return manageApplication(action, appName)
	})
}

func (e *Engine) launchWithDiscoveryAuthorized(ctx context.Context, rawName string, args ...string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(rawName))
	if name == "" {
		return "", errors.New("application name is required")
	}
	if uri, ok := windowsSettingsURI(name); ok {
		if err := e.openURL(uri); err != nil {
			return "", err
		}
		e.desktopCtx.RecordApp(name, "Settings")
		return "Opened " + name + ".", nil
	}
	if isSupportedApp(name) || name == "whatsapp" {
		if err := e.launch(name, args...); err == nil {
			e.desktopCtx.RecordApp(name, name)
			return "Opening " + name + ".", nil
		}
	}
	if siteURL, ok := webAppURL(name); ok && len(args) == 0 {
		res, err := e.browseContext(ctx, "open "+rawName, "", siteURL)
		if err == nil {
			e.desktopCtx.RecordApp(name, siteURL)
		}
		return res.Output, err
	}
	if e.discovery != nil && e.desktop != nil && e.desktop.Available() {
		var entry desktop.AppEntry
		var ok bool
		if os.Getenv("LISA_DISABLE_DESKTOP_WATCHER") != "" {
			entry, ok = e.discovery.FindCachedApp(rawName)
		} else {
			entry, ok = e.discovery.FindApp(ctx, rawName)
		}
		if ok {
			ensureCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			ensured, err := e.desktop.EnsureAppReady(ensureCtx, entry, 8000)
			if err == nil {
				winTitle := ensured.Window
				if winTitle == "" {
					winTitle = entry.Name
				}
				e.desktopCtx.RecordApp(entry.Name, winTitle)
				return "Opened " + entry.Name + ".", nil
			}
			// Direct executable launch fallback if EnsureAppReady timed out waiting for UIA
			if entry.ExecPath != "" {
				cmd := exec.Command(entry.ExecPath, args...)
				if startErr := cmd.Start(); startErr == nil {
					_ = cmd.Process.Release()
					e.desktopCtx.RecordApp(entry.Name, entry.Name)
					return "Launched " + entry.Name + ".", nil
				}
			}
			if entry.AppID != "" {
				if out, mErr := manageApplication("launch", entry.Name); mErr == nil {
					e.desktopCtx.RecordApp(entry.Name, entry.Name)
					return out, nil
				}
			}
			return "", err
		}
	}
	if siteURL, ok := webAppURL(name); ok {
		res, err := e.browseContext(ctx, "open "+rawName, "", siteURL)
		return res.Output, err
	}
	return "", fmt.Errorf("application %q was not found", rawName)
}

func resolveExecutable(candidate string) (string, error) {
	if filepath.IsAbs(candidate) {
		info, err := os.Stat(candidate)
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return "", errors.New("executable path is a directory")
		}
		return candidate, nil
	}
	return exec.LookPath(candidate)
}
