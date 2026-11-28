package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
