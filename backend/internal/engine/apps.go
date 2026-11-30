package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
		return errors.New("application is not allowed")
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
		"snippingtool", "settings", "clock", "camera", "store", "spotify", "discord", "vlc":
		return true
	default:
		return false
	}
}

// webAppURL maps common web-service names to their canonical URL so JARVIS can
// open them in the browser when the user asks to "open youtube", etc.
func webAppURL(name string) (string, bool) {
	urls := map[string]string{
		"youtube":     "https://www.youtube.com",
		"spotify":     "https://open.spotify.com",
		"gmail":       "https://mail.google.com",
		"google":      "https://www.google.com",
		"maps":        "https://maps.google.com",
		"whatsapp":    "https://web.whatsapp.com",
		"twitter":     "https://twitter.com",
		"x":           "https://x.com",
		"instagram":   "https://www.instagram.com",
		"facebook":    "https://www.facebook.com",
		"github":      "https://github.com",
		"netflix":     "https://www.netflix.com",
		"amazon":      "https://www.amazon.com",
		"reddit":      "https://www.reddit.com",
		"linkedin":    "https://www.linkedin.com",
		"chatgpt":     "https://chat.openai.com",
		"wikipedia":   "https://www.wikipedia.org",
		"drive":       "https://drive.google.com",
		"docs":        "https://docs.google.com",
		"sheets":      "https://sheets.google.com",
		"calendar":    "https://calendar.google.com",
		"meet":        "https://meet.google.com",
		"zoom":        "https://zoom.us",
		"discord":     "https://discord.com/app",
		"slack":       "https://app.slack.com",
		"notion":      "https://www.notion.so",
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
