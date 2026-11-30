// Package desktop controls installed Windows desktop apps (WhatsApp Desktop,
// Outlook) through UI Automation via a PowerShell helper. It is best-effort:
// Electron apps expose a limited accessibility tree, so every call returns
// structured errors the engine can surface to the user.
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

//go:embed scripts/uia.ps1
var uiaScript string

type App string

const (
	WhatsApp App = "whatsapp"
	Outlook  App = "outlook"
	Generic  App = "generic"
	System   App = "system"
)

type Status struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Visible   bool   `json:"visible"`
	Window    string `json:"window,omitempty"`
	Note      string `json:"note,omitempty"`
}

type Message struct {
	Sender   string `json:"sender,omitempty"`
	Body     string `json:"body"`
	Outgoing bool   `json:"outgoing,omitempty"`
}

type Notification struct {
	App     string `json:"app"`
	Contact string `json:"contact,omitempty"`
	Title   string `json:"title"`
	Body    string `json:"body,omitempty"`
	Unread  int    `json:"unread,omitempty"`
}

// Runner executes one UI Automation action and returns the decoded JSON
// payload produced by the helper script.
type Runner interface {
	Run(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error)
}

type Client struct {
	runner Runner
}

func NewClient() *Client {
	return &Client{runner: &powershellRunner{}}
}

// NewClientWithRunner builds a client around a custom runner (tests).
func NewClientWithRunner(runner Runner) *Client {
	return &Client{runner: runner}
}

func (c *Client) Available() bool {
	return runtime.GOOS == "windows" && c != nil && c.runner != nil
}

func (c *Client) call(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	if c == nil || c.runner == nil {
		return nil, errors.New("desktop automation is only available on Windows")
	}
	if runtime.GOOS != "windows" {
		return nil, errors.New("desktop automation is only available on Windows")
	}
	if app != WhatsApp && app != Outlook && app != Generic && app != System {
		return nil, fmt.Errorf("unsupported desktop app %q", app)
	}
	if strings.TrimSpace(action) == "" {
		return nil, errors.New("desktop action is required")
	}
	if params == nil {
		params = map[string]any{}
	}
	result, err := c.runner.Run(ctx, app, action, params)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("desktop automation returned no result")
	}
	if ok, _ := result["ok"].(bool); !ok {
		message, _ := result["error"].(string)
		if message == "" {
			message = "desktop automation action failed"
		}
		return nil, errors.New(message)
	}
	return result, nil
}

func decodeList[T any](result map[string]any, key string) ([]T, error) {
	raw, ok := result[key]
	if !ok || raw == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode %s result: %w", key, err)
	}
	var items []T
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, fmt.Errorf("decode %s result: %w", key, err)
	}
	return items, nil
}

func (c *Client) Status(ctx context.Context, app App) (Status, error) {
	result, err := c.call(ctx, app, "status", nil)
	if err != nil {
		return Status{}, err
	}
	status := Status{Installed: true}
	status.Running, _ = result["running"].(bool)
	status.Visible, _ = result["visible"].(bool)
	status.Window, _ = result["window"].(string)
	status.Note, _ = result["note"].(string)
	return status, nil
}

func (c *Client) Open(ctx context.Context, app App) error {
	_, err := c.call(ctx, app, "open", nil)
	return err
}

func (c *Client) WhatsAppSearch(ctx context.Context, contact string) error {
	_, err := c.call(ctx, WhatsApp, "search", map[string]any{"contact": contact})
	return err
}

func (c *Client) WhatsAppRead(ctx context.Context, limit int) ([]Message, error) {
	result, err := c.call(ctx, WhatsApp, "read", map[string]any{"limit": limit})
	if err != nil {
		return nil, err
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) WhatsAppSend(ctx context.Context, contact, body string) error {
	params := map[string]any{"body": body}
	if contact != "" {
		params["contact"] = contact
	}
	_, err := c.call(ctx, WhatsApp, "send", params)
	return err
}

func (c *Client) WhatsAppReply(ctx context.Context, body string) error {
	_, err := c.call(ctx, WhatsApp, "reply", map[string]any{"body": body})
	return err
}

func (c *Client) WhatsAppSendFile(ctx context.Context, contact, path string) error {
	params := map[string]any{"path": path}
	if contact != "" {
		params["contact"] = contact
	}
	_, err := c.call(ctx, WhatsApp, "send_file", params)
	return err
}

func (c *Client) WhatsAppCall(ctx context.Context, contact string, video bool) error {
	params := map[string]any{"video": video}
	if contact != "" {
		params["contact"] = contact
	}
	_, err := c.call(ctx, WhatsApp, "call", params)
	return err
}

func (c *Client) WhatsAppNotifications(ctx context.Context) ([]Notification, error) {
	result, err := c.call(ctx, WhatsApp, "notifications", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[Notification](result, "notifications")
}

func (c *Client) OutlookRead(ctx context.Context, limit int) ([]Message, error) {
	result, err := c.call(ctx, Outlook, "read", map[string]any{"limit": limit})
	if err != nil {
		return nil, err
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) OutlookSearch(ctx context.Context, query string, limit int) ([]Message, error) {
	result, err := c.call(ctx, Outlook, "search", map[string]any{"query": query, "limit": limit})
	if err != nil {
		return nil, err
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) OutlookCompose(ctx context.Context, to, subject, body string) error {
	_, err := c.call(ctx, Outlook, "compose", map[string]any{
		"to": to, "subject": subject, "body": body,
	})
	return err
}

func (c *Client) OutlookReply(ctx context.Context, body string) error {
	_, err := c.call(ctx, Outlook, "reply", map[string]any{"body": body})
	return err
}

func (c *Client) OutlookNotifications(ctx context.Context) ([]Notification, error) {
	result, err := c.call(ctx, Outlook, "notifications", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[Notification](result, "notifications")
}

// powershellRunner locates the embedded helper script once and executes it
// with powershell.exe, passing parameters through an environment variable so
// message text never touches the command line.
type powershellRunner struct {
	once sync.Once
	path string
	err  error
}

func (r *powershellRunner) scriptPath() (string, error) {
	r.once.Do(func() {
		dir := filepath.Join(os.TempDir(), "jarvis-desktop")
		if err := os.MkdirAll(dir, 0700); err != nil {
			r.err = fmt.Errorf("create desktop helper directory: %w", err)
			return
		}
		path := filepath.Join(dir, "uia.ps1")
		if existing, err := os.ReadFile(path); err == nil && string(existing) == uiaScript {
			r.path = path
			return
		}
		if err := os.WriteFile(path, []byte(uiaScript), 0600); err != nil {
			r.err = fmt.Errorf("write desktop helper script: %w", err)
			return
		}
		r.path = path
	})
	return r.path, r.err
}

func (r *powershellRunner) Run(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	script, err := r.scriptPath()
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode desktop parameters: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-App", string(app),
		"-Action", action,
	)
	cmd.Env = append(os.Environ(), "JARVIS_UIA_PARAMS="+string(encoded))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("desktop automation timed out during %s %s", app, action)
		}
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 500 {
			detail = detail[:500]
		}
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("desktop automation %s %s failed: %s", app, action, detail)
	}
	var result map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		return nil, fmt.Errorf("decode desktop automation response: %w", err)
	}
	return result, nil
}
