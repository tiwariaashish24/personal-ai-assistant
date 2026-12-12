package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed scripts/media.ps1
var mediaScript string

type MediaSession struct {
	AppID  string `json:"appId"`
	Status string `json:"status"`
	Title  string `json:"title,omitempty"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
}

type AudioState struct {
	Volume      int            `json:"volume"`
	VolumeKnown bool           `json:"volumeKnown"`
	Muted       bool           `json:"muted"`
	MutedKnown  bool           `json:"mutedKnown"`
	Sessions    []MediaSession `json:"sessions,omitempty"`
	Known       bool           `json:"known"`
	Error       string         `json:"error,omitempty"`
}

var (
	mediaScriptOnce sync.Once
	mediaScriptPath string
	mediaScriptErr  error
)

func ensureMediaScriptPath() (string, error) {
	mediaScriptOnce.Do(func() {
		dir := filepath.Join(os.TempDir(), "lisa-desktop")
		if err := os.MkdirAll(dir, 0700); err != nil {
			mediaScriptErr = fmt.Errorf("create media helper directory: %w", err)
			return
		}
		path := filepath.Join(dir, "media.ps1")
		if existing, err := os.ReadFile(path); err == nil && string(existing) == mediaScript {
			mediaScriptPath = path
			return
		}
		if err := os.WriteFile(path, []byte(mediaScript), 0600); err != nil {
			mediaScriptErr = fmt.Errorf("write media helper script: %w", err)
			return
		}
		mediaScriptPath = path
	})
	return mediaScriptPath, mediaScriptErr
}

func sanitizeJSONControlCharacters(data []byte) []byte {
	sanitized := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for _, value := range data {
		if inString && value < 0x20 {
			continue
		}
		sanitized = append(sanitized, value)
		if !inString {
			if value == '"' {
				inString = true
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if value == '\\' {
			escaped = true
		} else if value == '"' {
			inString = false
		}
	}
	return sanitized
}

func runMediaScript(ctx context.Context, action string, params map[string]any) (map[string]any, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("Windows media automation is only available on Windows")
	}
	script, err := ensureMediaScriptPath()
	if err != nil {
		return nil, err
	}
	if params == nil {
		params = map[string]any{}
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode media params: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-STA", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-Action", action,
	)
	cmd.Env = append(os.Environ(), "LISA_MEDIA_PARAMS="+string(encoded))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		exitCode := -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("media %s failed (powershell.exe -STA -File %s, exit %d): %s", action, script, exitCode, detail)
	}
	var result map[string]any
	response := sanitizeJSONControlCharacters(bytes.TrimSpace(stdout.Bytes()))
	if err := json.Unmarshal(response, &result); err != nil {
		return nil, fmt.Errorf("decode media %s response: %w", action, err)
	}
	if ok, _ := result["ok"].(bool); !ok {
		msg, _ := result["error"].(string)
		if msg == "" {
			msg = "media action failed"
		}
		return nil, errors.New(msg)
	}
	return result, nil
}

// MediaRunner can be overridden in unit tests.
type MediaRunner func(ctx context.Context, action string, params map[string]any) (map[string]any, error)

type MediaController struct {
	runner      MediaRunner
	duckMu      sync.Mutex
	ducked      bool
	savedVolume int
}

func NewMediaController() *MediaController {
	return &MediaController{runner: runMediaScript, savedVolume: -1}
}

func NewMediaControllerWithRunner(r MediaRunner) *MediaController {
	return &MediaController{runner: r, savedVolume: -1}
}

func (m *MediaController) GetAudioState(ctx context.Context) (AudioState, error) {
	res, err := m.runner(ctx, "sessions", nil)
	if err != nil {
		return AudioState{}, err
	}
	state := AudioState{}
	state.Known, _ = res["sessionsKnown"].(bool)
	state.Error, _ = res["mediaError"].(string)
	if v, ok := res["volume"].(float64); ok {
		state.Volume = int(v)
		state.VolumeKnown = true
	}
	if muted, ok := res["muted"].(bool); ok {
		state.Muted = muted
		state.MutedKnown = true
	}
	state.Sessions, _ = decodeList[MediaSession](res, "sessions")
	if _, exists := res["sessionsKnown"]; !exists {
		state.Known = true
	}
	return state, nil
}

func (m *MediaController) GetVolume(ctx context.Context) (int, bool, error) {
	res, err := m.runner(ctx, "volume_get", nil)
	if err != nil {
		return 0, false, err
	}
	vol := 0
	if v, ok := res["volume"].(float64); ok {
		vol = int(v)
	}
	muted, _ := res["muted"].(bool)
	return vol, muted, nil
}

func (m *MediaController) SetVolume(ctx context.Context, percent int) (int, error) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	res, err := m.runner(ctx, "volume_set", map[string]any{"level": percent})
	if err != nil {
		return 0, err
	}
	if v, ok := res["volume"].(float64); ok {
		return int(v), nil
	}
	return percent, nil
}

func (m *MediaController) StepVolume(ctx context.Context, delta int) (int, error) {
	res, err := m.runner(ctx, "volume_step", map[string]any{"delta": delta})
	if err != nil {
		return 0, err
	}
	if v, ok := res["volume"].(float64); ok {
		return int(v), nil
	}
	return 0, nil
}

func (m *MediaController) SetMute(ctx context.Context, muted bool) (bool, error) {
	res, err := m.runner(ctx, "volume_mute", map[string]any{"muted": muted})
	if err != nil {
		return false, err
	}
	out, _ := res["muted"].(bool)
	return out, nil
}

// DuckVolume temporarily lowers volume to ~25% of current (or 15% floor) while
// remembering the exact previous volume so RestoreVolume brings it back cleanly.
func (m *MediaController) DuckVolume(ctx context.Context) (previous, ducked int, changed bool, err error) {
	m.duckMu.Lock()
	defer m.duckMu.Unlock()
	if m.ducked && m.savedVolume >= 0 {
		return m.savedVolume, -1, false, nil
	}
	cur, muted, err := m.GetVolume(ctx)
	if err != nil {
		return 0, 0, false, err
	}
	if muted || cur <= 15 {
		return cur, cur, false, nil
	}
	target := cur / 4
	if target < 12 {
		target = 12
	}
	actual, err := m.SetVolume(ctx, target)
	if err != nil {
		return cur, cur, false, err
	}
	m.savedVolume = cur
	m.ducked = true
	return cur, actual, true, nil
}

func (m *MediaController) RestoreVolume(ctx context.Context) (restored int, changed bool, err error) {
	m.duckMu.Lock()
	defer m.duckMu.Unlock()
	if !m.ducked || m.savedVolume < 0 {
		return 0, false, nil
	}
	prev := m.savedVolume
	m.ducked = false
	m.savedVolume = -1
	actual, err := m.SetVolume(ctx, prev)
	if err != nil {
		return prev, false, err
	}
	return actual, true, nil
}

func (m *MediaController) GSMTCControl(ctx context.Context, op, appFilter string) (MediaSession, bool, error) {
	res, err := m.runner(ctx, "gsmtc_control", map[string]any{
		"op":  op,
		"app": appFilter,
	})
	if err != nil {
		return MediaSession{}, false, err
	}
	fallback, _ := res["fallback"].(bool)
	if raw, ok := res["session"]; ok && raw != nil {
		list, err := decodeList[MediaSession](map[string]any{"s": []any{raw}}, "s")
		if err == nil && len(list) > 0 {
			return list[0], fallback, nil
		}
	}
	return MediaSession{}, fallback, nil
}

func (m *MediaController) PauseOtherSessions(ctx context.Context, exceptAppFilter string) (int, error) {
	res, err := m.runner(ctx, "pause_others", map[string]any{"except": exceptAppFilter})
	if err != nil {
		return 0, err
	}
	if n, ok := res["paused"].(float64); ok {
		return int(n), nil
	}
	return 0, nil
}
