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
	return runPowerShellJSONOrTextContext(context.Background(), script, timeout)
}

func runPowerShellJSONOrTextContext(parent context.Context, script string, timeout time.Duration) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("Windows desktop operations are only available on Windows")
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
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
	abs := cleaned
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(e.root, abs)
	}
	abs, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if info, err := os.Lstat(abs); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("symbolic links are not supported for desktop file operations")
	} else if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect permitted file path: %w", err)
	}
	resolved, err := resolvePathThroughExistingParent(abs)
	if err != nil {
		return "", fmt.Errorf("resolve permitted file path: %w", err)
	}
	allowedRoots := []string{e.root}
	home, err := os.UserHomeDir()
	if err == nil {
		for _, sub := range []string{"Desktop", "Downloads", "Documents", "Pictures", "Music", "Videos"} {
			allowedRoots = append(allowedRoots, filepath.Join(home, sub))
		}
	}
	for _, allowedRoot := range allowedRoots {
		root, resolveErr := resolvePathThroughExistingParent(allowedRoot)
		if resolveErr == nil && withinRoot(root, resolved) {
			return resolved, nil
		}
	}
	if e.permissions != nil {
		if decision, err := e.permissions.ReadFolderDecision(resolved); err == nil && decision == "allow" {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("path %q is outside permitted workspace and user folders", abs)
}

// resolvePathThroughExistingParent resolves every existing path component,
// then appends the not-yet-created suffix. This lets destination paths with new
// parents be checked without allowing a symlinked parent to escape an approved
// root.
func resolvePathThroughExistingParent(path string) (string, error) {
	current := filepath.Clean(path)
	suffix := make([]string, 0, 4)
	for {
		_, err := os.Lstat(current)
		if err == nil {
			resolved, resolveErr := filepath.EvalSymlinks(current)
			if resolveErr != nil {
				return "", resolveErr
			}
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("path has no existing parent")
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func (e *Engine) runAdvancedFileOp(action, source, destination, pattern string) (string, error) {
	return e.runAdvancedFileOpContext(context.Background(), action, source, destination, pattern)
}

func (e *Engine) runAdvancedFileOpContext(ctx context.Context, action, source, destination, pattern string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for !e.advancedFileMu.TryLock() {
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	defer e.advancedFileMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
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
		if _, err := os.Lstat(dst); err == nil {
			return "", errors.New("destination already exists; choose a new destination to prevent overwriting user data")
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("inspect move destination: %w", err)
		}
		if err := ctx.Err(); err != nil {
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
		if _, err := os.Lstat(dst); err == nil {
			return "", errors.New("destination already exists; choose a new destination to prevent overwriting user data")
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("inspect copy destination: %w", err)
		}
		in, err := os.Open(src)
		if err != nil {
			return "", err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return "", err
		}
		if _, err := copyFileContext(ctx, out, in); err != nil {
			_ = out.Close()
			_ = os.Remove(dst)
			return "", err
		}
		if err := out.Close(); err != nil {
			_ = os.Remove(dst)
			return "", fmt.Errorf("close copy destination: %w", err)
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
		walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if cancelErr := ctx.Err(); cancelErr != nil {
				return cancelErr
			}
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
		if walkErr != nil {
			return "", walkErr
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(matches) == 0 {
			return "No matching files found.", nil
		}
		return strings.Join(matches, "\n"), nil
	default:
		return "", fmt.Errorf("unsupported file operation %q", action)
	}
}

func copyFileContext(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	buffer := make([]byte, 64*1024)
	var copied int64
	for {
		if err := ctx.Err(); err != nil {
			return copied, err
		}
		read, readErr := source.Read(buffer)
		if read > 0 {
			written := 0
			for written < read {
				if err := ctx.Err(); err != nil {
					return copied, err
				}
				count, writeErr := destination.Write(buffer[written:read])
				written += count
				copied += int64(count)
				if writeErr != nil {
					return copied, writeErr
				}
				if count == 0 {
					return copied, io.ErrShortWrite
				}
			}
		}
		if readErr == io.EOF {
			return copied, nil
		}
		if readErr != nil {
			return copied, readErr
		}
	}
}

func (e *Engine) runTerminalCommand(command string, elevated bool) (string, error) {
	return e.runTerminalCommandContext(context.Background(), command, elevated)
}

func (e *Engine) runTerminalCommandContext(parent context.Context, command string, elevated bool) (string, error) {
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
		if _, err := runPowerShellJSONOrTextContext(parent, script, 60*time.Second); err != nil {
			return "", err
		}
		return "Executed elevated command with Windows Administrator privileges.", nil
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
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
