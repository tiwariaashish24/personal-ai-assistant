package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"jarvis/internal/desktop"
)

func runPowerShellDeviceScript(script string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("device control is only available on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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
		return "", fmt.Errorf("device command failed: %s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func runDeviceControl(action, value string) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	value = strings.TrimSpace(value)

	switch action {
	case "volume_up":
		mc := desktop.NewMediaController()
		if v, err := mc.StepVolume(context.Background(), 10); err == nil {
			return fmt.Sprintf("Volume set to %d%%.", v), nil
		}
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; 1..5 | ForEach-Object { $w.SendKeys([char]175) }`)
		if err != nil {
			return "", err
		}
		return "Increased volume.", nil
	case "volume_down":
		mc := desktop.NewMediaController()
		if v, err := mc.StepVolume(context.Background(), -10); err == nil {
			return fmt.Sprintf("Volume set to %d%%.", v), nil
		}
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; 1..5 | ForEach-Object { $w.SendKeys([char]174) }`)
		if err != nil {
			return "", err
		}
		return "Decreased volume.", nil
	case "volume_mute", "volume_unmute":
		mc := desktop.NewMediaController()
		if _, err := mc.SetMute(context.Background(), action == "volume_mute"); err == nil {
			if action == "volume_mute" {
				return "Muted audio.", nil
			}
			return "Unmuted audio.", nil
		}
		_, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys([char]173)`)
		if err != nil {
			return "", err
		}
		if action == "volume_mute" {
			return "Toggled mute.", nil
		}
		return "Toggled unmute.", nil
	case "set_volume":
		level, err := strconv.Atoi(strings.TrimSuffix(value, "%"))
		if err != nil || level < 0 || level > 100 {
			return "", errors.New("volume level must be between 0 and 100")
		}
		mc := desktop.NewMediaController()
		if actual, err := mc.SetVolume(context.Background(), level); err == nil {
			return fmt.Sprintf("Set volume to %d%%.", actual), nil
		}
		steps := (level + 1) / 2
		script := fmt.Sprintf(`$w = New-Object -ComObject WScript.Shell; 1..50 | ForEach-Object { $w.SendKeys([char]174) }; if (%d -gt 0) { 1..%d | ForEach-Object { $w.SendKeys([char]175) } }`, steps, steps)
		if _, err := runPowerShellDeviceScript(script); err != nil {
			return "", err
		}
		return fmt.Sprintf("Set volume to %d%%.", level), nil
	case "media_play_pause":
		if _, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys([char]179)`); err != nil {
			return "", err
		}
		return "Toggled media play/pause.", nil
	case "media_next":
		if _, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys([char]176)`); err != nil {
			return "", err
		}
		return "Skipped to next track.", nil
	case "media_prev":
		if _, err := runPowerShellDeviceScript(`$w = New-Object -ComObject WScript.Shell; $w.SendKeys([char]177)`); err != nil {
			return "", err
		}
		return "Went to previous track.", nil
	case "set_brightness":
		level, err := strconv.Atoi(strings.TrimSuffix(value, "%"))
		if err != nil || level < 0 || level > 100 {
			return "", errors.New("brightness level must be between 0 and 100")
		}
		script := fmt.Sprintf(`(Get-WmiObject -Namespace root/WMI -Class WmiMonitorBrightnessMethods).WmiSetBrightness(1, %d)`, level)
		if _, err := runPowerShellDeviceScript(script); err != nil {
			return "", err
		}
		return fmt.Sprintf("Set brightness to %d%%.", level), nil
	case "brightness_up", "brightness_down":
		delta := 15
		if action == "brightness_down" {
			delta = -15
		}
		script := fmt.Sprintf(`$cur = (Get-WmiObject -Namespace root/WMI -Class WmiMonitorBrightness).CurrentBrightness; $next = [Math]::Max(5, [Math]::Min(100, $cur + (%d))); (Get-WmiObject -Namespace root/WMI -Class WmiMonitorBrightnessMethods).WmiSetBrightness(1, $next); Write-Output $next`, delta)
		out, err := runPowerShellDeviceScript(script)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Brightness set to %s%%.", out), nil
	case "battery_status":
		out, err := runPowerShellDeviceScript(`$b = Get-CimInstance Win32_Battery | Select-Object -First 1; if (-not $b) { Write-Output 'No battery detected (desktop PC).' } else { $state = if ($b.BatteryStatus -eq 2) { 'charging' } else { 'on battery' }; Write-Output "$($b.EstimatedChargeRemaining)% ($state)" }`)
		if err != nil {
			return "", err
		}
		return "Battery: " + out, nil
	case "lock_screen":
		if runtime.GOOS != "windows" {
			return "", errors.New("lock screen is only available on Windows")
		}
		if err := exec.Command("rundll32.exe", "user32.dll,LockWorkStation").Start(); err != nil {
			return "", err
		}
		return "Locked the screen.", nil
	case "sleep_pc":
		if runtime.GOOS != "windows" {
			return "", errors.New("sleep is only available on Windows")
		}
		if err := exec.Command("rundll32.exe", "powrprof.dll,SetSuspendState", "0,1,0").Start(); err != nil {
			return "", err
		}
		return "Putting the PC to sleep.", nil
	case "shutdown_pc":
		if runtime.GOOS != "windows" {
			return "", errors.New("shutdown is only available on Windows")
		}
		if err := exec.Command("shutdown.exe", "/s", "/t", "0").Start(); err != nil {
			return "", err
		}
		return "Shutting down the PC.", nil
	case "restart_pc":
		if runtime.GOOS != "windows" {
			return "", errors.New("restart is only available on Windows")
		}
		if err := exec.Command("shutdown.exe", "/r", "/t", "0").Start(); err != nil {
			return "", err
		}
		return "Restarting the PC.", nil
	case "screenshot":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		pictures := filepath.Join(home, "Pictures")
		if _, statErr := os.Stat(pictures); statErr != nil {
			pictures = home
		}
		target := filepath.Join(pictures, fmt.Sprintf("jarvis-screenshot-%d.png", time.Now().Unix()))
		escaped := strings.ReplaceAll(target, `'`, `''`)
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $screens = [System.Windows.Forms.Screen]::AllScreens; $left = ($screens.Bounds.Left | Measure-Object -Minimum).Minimum; $top = ($screens.Bounds.Top | Measure-Object -Minimum).Minimum; $right = ($screens.Bounds.Right | Measure-Object -Maximum).Maximum; $bottom = ($screens.Bounds.Bottom | Measure-Object -Maximum).Maximum; $bmp = New-Object System.Drawing.Bitmap($right-$left, $bottom-$top); $g = [System.Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($left, $top, 0, 0, $bmp.Size); $bmp.Save('%s', [System.Drawing.Imaging.ImageFormat]::Png); $g.Dispose(); $bmp.Dispose()`, escaped)
		if _, err := runPowerShellDeviceScript(script); err != nil {
			return "", err
		}
		return "Saved screenshot to " + target, nil
	case "open_folder":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		folderMap := map[string]string{
			"home":      home,
			"desktop":   filepath.Join(home, "Desktop"),
			"downloads": filepath.Join(home, "Downloads"),
			"documents": filepath.Join(home, "Documents"),
			"pictures":  filepath.Join(home, "Pictures"),
			"music":     filepath.Join(home, "Music"),
			"videos":    filepath.Join(home, "Videos"),
		}
		key := strings.ToLower(value)
		target, ok := folderMap[key]
		if !ok {
			return "", fmt.Errorf("unsupported folder %q; try desktop, downloads, documents, pictures, music, or videos", value)
		}
		if runtime.GOOS == "windows" {
			if err := exec.Command("explorer.exe", target).Start(); err != nil {
				return "", err
			}
		} else {
			if err := openURL(target); err != nil {
				return "", err
			}
		}
		return "Opened " + key + " folder.", nil
	case "search_google":
		if value == "" {
			return "", errors.New("search query is required")
		}
		if err := openURL("https://www.google.com/search?q=" + url.QueryEscape(value)); err != nil {
			return "", err
		}
		return "Searching Google for " + value + ".", nil
	case "play_youtube":
		if value == "" {
			return "", errors.New("search query is required")
		}
		if err := openURL("https://www.youtube.com/results?search_query=" + url.QueryEscape(value)); err != nil {
			return "", err
		}
		return "Searching YouTube for " + value + ".", nil
	default:
		return "", fmt.Errorf("unsupported device_control action %q", action)
	}
}
