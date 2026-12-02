package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func runPowerShellJSONOrText(script string, timeout time.Duration) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("Windows desktop operations are only available on Windows")
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("desktop operation failed: %s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func isWindowsAdmin() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	out, err := runPowerShellJSONOrText(
		`([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)`,
		5*time.Second,
	)
	return err == nil && strings.EqualFold(strings.TrimSpace(out), "True")
}

func inspectDesktop(kind, filter string) (string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	filter = strings.TrimSpace(filter)
	switch kind {
	case "system_summary", "hardware":
		script := `$os = Get-CimInstance Win32_OperatingSystem; $cs = Get-CimInstance Win32_ComputerSystem; $cpu = Get-CimInstance Win32_Processor | Select-Object -First 1; $gpu = Get-CimInstance Win32_VideoController | Select-Object -First 1; $admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator); $freeGB = [Math]::Round($os.FreePhysicalMemory / 1MB, 1); $totalGB = [Math]::Round($cs.TotalPhysicalMemory / 1GB, 1); "Host: $($env:COMPUTERNAME) | User: $($env:USERNAME) | Admin: $admin | OS: $($os.Caption) ($($os.OSArchitecture)) | CPU: $($cpu.Name) | GPU: $($gpu.Name) | RAM: $freeGB GB free / $totalGB GB total"`
		return runPowerShellJSONOrText(script, 10*time.Second)
	case "storage":
		script := `Get-CimInstance Win32_LogicalDisk -Filter "DriveType=3" | ForEach-Object { $free = [Math]::Round($_.FreeSpace / 1GB, 1); $size = [Math]::Round($_.Size / 1GB, 1); "$($_.DeviceID) $free GB free / $size GB total" }`
		return runPowerShellJSONOrText(script, 10*time.Second)
	case "processes":
		escaped := strings.ReplaceAll(filter, `'`, `''`)
		script := fmt.Sprintf(`$f = '%s'; $procs = Get-Process | Where-Object { -not $f -or $_.ProcessName -like "*$f*" } | Sort-Object WorkingSet64 -Descending | Select-Object -First 15; $procs | ForEach-Object { $mb = [Math]::Round($_.WorkingSet64 / 1MB, 0); "$($_.ProcessName) (PID $($_.Id), $mb MB)" }`, escaped)
		out, err := runPowerShellJSONOrText(script, 10*time.Second)
		if err != nil {
			return "", err
		}
		if out == "" {
			return "No matching running processes found.", nil
		}
		return out, nil
	case "windows":
		script := `Get-Process | Where-Object { $_.MainWindowTitle -ne '' } | Select-Object -First 20 | ForEach-Object { "$($_.ProcessName): $($_.MainWindowTitle)" }`
		out, err := runPowerShellJSONOrText(script, 10*time.Second)
		if err != nil {
			return "", err
		}
		if out == "" {
			return "No visible application windows found.", nil
		}
		return out, nil
	case "admin_status":
		if isWindowsAdmin() {
			return "Running with Windows Administrator privileges.", nil
		}
		return "Running as standard user (UAC elevation available when needed).", nil
	default:
		return "", fmt.Errorf("unsupported inspect_desktop kind %q", kind)
	}
}

func manageApplication(action, appName string) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	appName = strings.TrimSpace(appName)
	switch action {
	case "list_installed":
		escaped := strings.ReplaceAll(appName, `'`, `''`)
		script := fmt.Sprintf(`$f = '%s'; $apps = Get-StartApps | Where-Object { -not $f -or $_.Name -like "*$f*" } | Sort-Object Name -Unique | Select-Object -First 30; $apps | ForEach-Object { $_.Name }`, escaped)
		out, err := runPowerShellJSONOrText(script, 12*time.Second)
		if err != nil {
			return "", err
		}
		if out == "" {
			return "No matching installed applications found.", nil
		}
		return out, nil
	case "launch":
		if appName == "" {
			return "", errors.New("app_name is required")
		}
		lower := strings.ToLower(appName)
		if isSupportedApp(lower) {
			if err := startApplication(lower); err == nil {
				return "Launched " + appName + ".", nil
			}
		}
		if url, ok := webAppURL(lower); ok {
			if err := openURL(url); err == nil {
				return "Opened " + appName + " in browser.", nil
			}
		}
		escaped := strings.ReplaceAll(appName, `'`, `''`)
		script := fmt.Sprintf(`$q = '%s'; $app = Get-StartApps | Where-Object { $_.Name -like "*$q*" } | Select-Object -First 1; if ($app) { Start-Process ("shell:AppsFolder\" + $app.AppID); Write-Output ("Launched " + $app.Name) } else { throw "Application '$q' not found" }`, escaped)
		return runPowerShellJSONOrText(script, 12*time.Second)
	case "close":
		if appName == "" {
			return "", errors.New("app_name is required")
		}
		escaped := strings.ReplaceAll(appName, `'`, `''`)
		script := fmt.Sprintf(`$q = '%s'; $procs = Get-Process | Where-Object { $_.ProcessName -like "*$q*" -or $_.MainWindowTitle -like "*$q*" }; if (-not $procs) { throw "No running process matching '$q'" }; $procs | Stop-Process -Force; Write-Output ("Closed " + $q)`, escaped)
		return runPowerShellJSONOrText(script, 10*time.Second)
	case "focus", "restore", "minimize", "maximize", "restart":
		if appName == "" {
			return "", errors.New("app_name is required")
		}
		showCmd := 9
		verb := "Focused"
		switch action {
		case "minimize":
			showCmd = 6
			verb = "Minimized"
		case "maximize":
			showCmd = 3
			verb = "Maximized"
		case "restore":
			showCmd = 9
			verb = "Restored"
		}
		escaped := strings.ReplaceAll(appName, `'`, `''`)
		if action == "restart" {
			script := fmt.Sprintf(`$q = '%s'; $p = Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and ($_.ProcessName -like "*$q*" -or $_.MainWindowTitle -like "*$q*") } | Select-Object -First 1; if (-not $p) { throw "No running window matching '$q'" }; $exe = $p.Path; Stop-Process -Id $p.Id -Force; Start-Sleep -Milliseconds 350; if ($exe -and (Test-Path $exe)) { Start-Process -FilePath $exe }; Write-Output ("Restarted " + $p.ProcessName)`, escaped)
			return runPowerShellJSONOrText(script, 12*time.Second)
		}
		script := fmt.Sprintf(`Add-Type -TypeDefinition 'using System; using System.Runtime.InteropServices; public class Win32Focus { [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd); [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow); }'; $q = '%s'; $p = Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and ($_.ProcessName -like "*$q*" -or $_.MainWindowTitle -like "*$q*") } | Select-Object -First 1; if (-not $p) { throw "No open window matching '$q'" }; [Win32Focus]::ShowWindow($p.MainWindowHandle, %d) | Out-Null; if (%d -ne 6) { [Win32Focus]::SetForegroundWindow($p.MainWindowHandle) | Out-Null }; Write-Output ("%s " + $p.ProcessName)`, escaped, showCmd, showCmd, verb)
		return runPowerShellJSONOrText(script, 10*time.Second)
	default:
		return "", fmt.Errorf("unsupported manage_applications action %q", action)
	}
}

func (e *Engine) resolvePermittedDesktopPath(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", errors.New("path is required")
	}
	if !filepath.IsAbs(cleaned) {
		return filepath.Join(e.root, cleaned), nil
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(e.root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return abs, nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		for _, sub := range []string{"Desktop", "Downloads", "Documents", "Pictures", "Music", "Videos"} {
			root := filepath.Join(home, sub)
			if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return abs, nil
			}
		}
	}
	if e.permissions != nil {
		if decision, err := e.permissions.ReadFolderDecision(abs); err == nil && decision == "allow" {
			return abs, nil
		}
	}
	return "", fmt.Errorf("path %q is outside permitted workspace and user folders", abs)
}

func (e *Engine) runAdvancedFileOp(action, source, destination, pattern string) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "move", "rename":
		src, err := e.resolvePermittedDesktopPath(source)
		if err != nil {
			return "", err
		}
		dst, err := e.resolvePermittedDesktopPath(destination)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return "", err
		}
		if err := os.Rename(src, dst); err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordFile(dst)
			e.desktopCtx.PushUndo("Restore "+filepath.Base(dst), func() (string, error) {
				if err := os.Rename(dst, src); err != nil {
					return "", err
				}
				e.desktopCtx.RecordFile(src)
				return fmt.Sprintf("Restored %s to %s.", filepath.Base(dst), src), nil
			})
		}
		return fmt.Sprintf("Moved %s to %s.", src, dst), nil
	case "copy":
		src, err := e.resolvePermittedDesktopPath(source)
		if err != nil {
			return "", err
		}
		dst, err := e.resolvePermittedDesktopPath(destination)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return "", err
		}
		in, err := os.Open(src)
		if err != nil {
			return "", err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return "", err
		}
		defer out.Close()
		if _, err := io.Copy(out, in); err != nil {
			return "", err
		}
		return fmt.Sprintf("Copied %s to %s.", src, dst), nil
	case "search":
		root := e.root
		if strings.TrimSpace(source) != "" {
			resolved, err := e.resolvePermittedDesktopPath(source)
			if err != nil {
				return "", err
			}
			root = resolved
		}
		pat := strings.ToLower(strings.TrimSpace(pattern))
		if pat == "" {
			pat = "*"
		}
		var matches []string
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || len(matches) >= 25 {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			nameMatch := pat == "*" || strings.Contains(strings.ToLower(d.Name()), pat)
			contentMatch := false
			if pat != "*" && (strings.EqualFold(filepath.Ext(d.Name()), ".txt") ||
				strings.EqualFold(filepath.Ext(d.Name()), ".md") ||
				strings.EqualFold(filepath.Ext(d.Name()), ".json") ||
				strings.EqualFold(filepath.Ext(d.Name()), ".csv")) {
				if data, readErr := os.ReadFile(path); readErr == nil && len(data) <= 8*1024*1024 {
					contentMatch = strings.Contains(strings.ToLower(string(data)), pat)
				}
			}
			if nameMatch || contentMatch {
				matches = append(matches, path)
			}
			return nil
		})
		if len(matches) == 0 {
			return "No matching files found.", nil
		}
		return strings.Join(matches, "\n"), nil
	default:
		return "", fmt.Errorf("unsupported file operation %q", action)
	}
}

func (e *Engine) runTerminalCommand(command string, elevated bool) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("command is required")
	}
	if elevated {
		if runtime.GOOS != "windows" {
			return "", errors.New("administrator elevation is only available on Windows")
		}
		escaped := strings.ReplaceAll(command, `'`, `''`)
		script := fmt.Sprintf(`Start-Process powershell.exe -Verb RunAs -Wait -ArgumentList '-NoProfile','-Command','%s'`, escaped)
		if _, err := runPowerShellJSONOrText(script, 60*time.Second); err != nil {
			return "", err
		}
		return "Executed elevated command with Windows Administrator privileges.", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = e.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	combined := strings.TrimSpace(stdout.String())
	if errText := strings.TrimSpace(stderr.String()); errText != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += errText
	}
	if err != nil {
		if combined == "" {
			combined = err.Error()
		}
		return combined, fmt.Errorf("terminal command failed: %s", combined)
	}
	if combined == "" {
		return "Command completed with no output.", nil
	}
	return combined, nil
}
