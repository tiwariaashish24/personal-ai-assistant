// Package mcpbridge connects the official Go MCP SDK (modelcontextprotocol/go-sdk)
// to both LISA's built-in desktop tools (via in-memory MCP transport) and
// external MCP servers such as @playwright/mcp (via CommandTransport).
package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ToolDef struct {
	Name        string
	Description string
	Parameters  map[string]any
	Server      string
}

type ToolFunc func(ctx context.Context, arguments json.RawMessage) (string, error)

type BrowserMediaResult struct {
	Playing         bool    `json:"playing"`
	Title           string  `json:"title,omitempty"`
	URL             string  `json:"url,omitempty"`
	CurrentTime     float64 `json:"currentTime,omitempty"`
	ActionAttempted bool    `json:"actionAttempted"`
	Verified        bool    `json:"verified"`
}

var ErrNoBrowserMediaSession = errors.New("no Playwright media session is active")

// Hub manages Go MCP SDK servers and client sessions for dynamic tool
// discovery and execution.
type Hub struct {
	mu             sync.Mutex
	server         *mcp.Server
	serverSession  *mcp.ServerSession
	client         *mcp.Client
	builtinSession *mcp.ClientSession

	pwMu      sync.Mutex
	pwSession *mcp.ClientSession
	pwCLIPath string
	pwBrowser string
	pwProfile string
}

func NewHub(repoOrWorkspaceDir string) (*Hub, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "lisa-desktop-mcp", Version: "1.0.0"}, nil)
	cli := mcp.NewClient(&mcp.Implementation{Name: "lisa-engine-client", Version: "1.0.0"}, nil)
	h := &Hub{
		server:    srv,
		client:    cli,
		pwCLIPath: findPlaywrightMCPCLI(repoOrWorkspaceDir),
		pwBrowser: envOrDefault("LISA_PLAYWRIGHT_BROWSER", "chrome"),
		pwProfile: envOrDefault("LISA_PLAYWRIGHT_PROFILE", filepath.Join(os.TempDir(), "lisa-playwright-profile")),
	}
	return h, nil
}

func envOrDefault(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func findPlaywrightMCPCLI(base string) string {
	rel := filepath.Join("electron", "node_modules", "@playwright", "mcp", "cli.js")
	candidates := []string{
		filepath.Join(base, rel),
		filepath.Join(base, "..", rel),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, rel),
			filepath.Join(wd, "..", rel),
			filepath.Join(wd, "..", "..", rel),
		)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, rel),
			filepath.Join(dir, "..", rel),
		)
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			return abs
		}
	}
	return ""
}

// RegisterTool registers a tool on the built-in MCP server so it is exposed
// through standard MCP ListTools/CallTool discovery.
func (h *Hub) RegisterTool(name, description string, inputSchema map[string]any, fn ToolFunc) {
	if inputSchema == nil {
		inputSchema = map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	}
	h.server.AddTool(&mcp.Tool{
		Name:        name,
		Description: description,
		InputSchema: inputSchema,
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var raw json.RawMessage
		if req != nil && req.Params != nil {
			raw = req.Params.Arguments
		}
		if len(raw) == 0 {
			raw = json.RawMessage(`{}`)
		}
		output, err := fn(ctx, raw)
		if err != nil {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
			}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: output}},
		}, nil
	})
}

// ConnectBuiltin links the in-process MCP server and client via InMemoryTransport.
func (h *Hub) ConnectBuiltin(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.builtinSession != nil {
		return nil
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := h.server.Connect(ctx, st, nil)
	if err != nil {
		return fmt.Errorf("connect built-in MCP server: %w", err)
	}
	cs, err := h.client.Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		return fmt.Errorf("connect built-in MCP client: %w", err)
	}
	h.serverSession = ss
	h.builtinSession = cs
	return nil
}

// PlaywrightAvailable reports whether @playwright/mcp and Node are installed.
func (h *Hub) PlaywrightAvailable() bool {
	if h == nil || h.pwCLIPath == "" {
		return false
	}
	_, err := exec.LookPath("node")
	return err == nil
}

// EnsurePlaywright lazily starts and connects to @playwright/mcp over stdio.
func (h *Hub) EnsurePlaywright(ctx context.Context) (*mcp.ClientSession, error) {
	if !h.PlaywrightAvailable() {
		return nil, errors.New("@playwright/mcp is not available")
	}
	h.pwMu.Lock()
	defer h.pwMu.Unlock()
	if h.pwSession != nil {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := h.pwSession.Ping(pingCtx, nil)
		cancel()
		if err == nil {
			return h.pwSession, nil
		}
		_ = h.pwSession.Close()
		h.pwSession = nil
	}

	_ = os.MkdirAll(h.pwProfile, 0700)
	args := []string{h.pwCLIPath, "--user-data-dir", h.pwProfile}
	if strings.EqualFold(os.Getenv("LISA_PLAYWRIGHT_HEADLESS"), "1") {
		args = append(args, "--headless")
	} else if h.pwBrowser != "" && h.pwBrowser != "default" {
		args = append(args, "--browser", h.pwBrowser)
	}
	cmd := exec.Command("node", args...)
	transport := &mcp.CommandTransport{Command: cmd}
	connectCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	sess, err := h.client.Connect(connectCtx, transport, nil)
	if err != nil && h.pwBrowser != "chromium" && !strings.EqualFold(os.Getenv("LISA_PLAYWRIGHT_HEADLESS"), "1") {
		// Retry with Playwright's bundled chromium if channel binary (chrome/msedge) fails
		retryArgs := []string{h.pwCLIPath, "--user-data-dir", h.pwProfile, "--browser", "chromium"}
		cmd2 := exec.Command("node", retryArgs...)
		sess, err = h.client.Connect(connectCtx, &mcp.CommandTransport{Command: cmd2}, nil)
	}
	if err != nil {
		return nil, fmt.Errorf("connect Playwright MCP: %w", err)
	}
	h.pwSession = sess
	return sess, nil
}

// ListTools dynamically discovers tools from connected MCP sessions.
func (h *Hub) ListTools(ctx context.Context, includePlaywright bool) ([]ToolDef, error) {
	if err := h.ConnectBuiltin(ctx); err != nil {
		return nil, err
	}
	var out []ToolDef
	seen := make(map[string]bool)

	appendFrom := func(serverName string, sess *mcp.ClientSession) error {
		if sess == nil {
			return nil
		}
		res, err := sess.ListTools(ctx, nil)
		if err != nil {
			return err
		}
		for _, t := range res.Tools {
			if t == nil || t.Name == "" || seen[t.Name] {
				continue
			}
			seen[t.Name] = true
			out = append(out, ToolDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  schemaAsMap(t.InputSchema),
				Server:      serverName,
			})
		}
		return nil
	}

	if err := appendFrom("builtin", h.builtinSession); err != nil {
		return nil, err
	}
	if includePlaywright {
		h.pwMu.Lock()
		pw := h.pwSession
		h.pwMu.Unlock()
		if pw != nil {
			_ = appendFrom("playwright", pw)
		}
	}
	return out, nil
}

func schemaAsMap(raw any) map[string]any {
	if raw == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	}
	if m, ok := raw.(map[string]any); ok {
		return m
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	return m
}

// CallTool invokes a named tool across built-in MCP first, then Playwright MCP.
func (h *Hub) CallTool(ctx context.Context, name string, arguments json.RawMessage) (string, error) {
	if err := h.ConnectBuiltin(ctx); err != nil {
		return "", err
	}
	var argsMap any = map[string]any{}
	if len(arguments) > 0 && string(arguments) != "null" {
		_ = json.Unmarshal(arguments, &argsMap)
	}
	if m, ok := argsMap.(map[string]any); ok {
		if name == "browser_navigate" {
			if raw, exists := m["url"].(string); exists {
				validURL, err := validateBrowserURL(raw)
				if err != nil {
					return "", err
				}
				m["url"] = validURL
			}
		}
		if strings.Contains(name, "upload") || strings.Contains(name, "file") {
			return "", errors.New("Browser file uploads require a separate explicit confirmation and approved file path.")
		}
	}
	params := &mcp.CallToolParams{Name: name, Arguments: argsMap}

	if res, err := h.builtinSession.CallTool(ctx, params); err == nil {
		text := extractTextResult(res)
		if res != nil && res.IsError {
			return "", errors.New(text)
		}
		return text, nil
	} else {
		// Check if the error was an actual tool execution failure vs unknown tool
		h.pwMu.Lock()
		pw := h.pwSession
		h.pwMu.Unlock()
		if pw == nil || !strings.HasPrefix(name, "browser_") {
			return "", err
		}
		res2, err2 := pw.CallTool(ctx, params)
		if err2 != nil {
			return "", err2
		}
		text := extractTextResult(res2)
		if res2 != nil && res2.IsError {
			return "", errors.New(text)
		}
		return text, nil
	}
}

func extractTextResult(res *mcp.CallToolResult) string {
	if res == nil || len(res.Content) == 0 {
		return ""
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok && tc.Text != "" {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func validateBrowserURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("browser URL is required")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid browser URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("browser navigation only allows http or https URLs")
	}
	if parsed.Hostname() == "" {
		return "", errors.New("browser URL must include a host")
	}
	return parsed.String(), nil
}

// callPlaywright runs a specific Playwright MCP tool and strips Playwright's
// markdown wrapper around browser_evaluate JSON output when needed.
func (h *Hub) callPlaywright(ctx context.Context, tool string, args map[string]any) (string, error) {
	if strings.Contains(strings.ToLower(tool), "upload") || strings.Contains(strings.ToLower(tool), "file") {
		return "", errors.New("Browser file uploads require a separate explicit confirmation and approved file path.")
	}
	if tool == "browser_navigate" {
		if raw, ok := args["url"].(string); ok {
			validURL, err := validateBrowserURL(raw)
			if err != nil {
				return "", err
			}
			args["url"] = validURL
		}
	}
	sess, err := h.EnsurePlaywright(ctx)
	if err != nil {
		return "", err
	}
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{
		Name:      tool,
		Arguments: args,
	})
	if err != nil {
		return "", err
	}
	text := extractTextResult(res)
	if res != nil && res.IsError {
		return "", errors.New(text)
	}
	return text, nil
}

// CurrentBrowserURL reads only the active page URL through Playwright. It does
// not retrieve page text or screenshots, so it can verify navigation without
// retaining page content in task evidence.
func (h *Hub) CurrentBrowserURL(ctx context.Context) (string, error) {
	output, err := h.callPlaywright(ctx, "browser_evaluate", map[string]any{
		"function": `() => JSON.stringify({ url: location.href })`,
	})
	if err != nil {
		return "", err
	}
	return browserURLFromEvaluation(output)
}

func browserURLFromEvaluation(output string) (string, error) {
	jsonLine := extractJSONLine(output)
	if jsonLine == "" {
		return "", errors.New("browser URL readback returned no structured location")
	}
	var location struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(jsonLine), &location); err != nil {
		return "", fmt.Errorf("decode browser URL readback: %w", err)
	}
	if strings.TrimSpace(location.URL) == "" {
		return "", errors.New("browser URL readback was empty")
	}
	return validateBrowserURL(location.URL)
}

// PlayYouTube opens YouTube search in the single Playwright MCP tab (reusing
// existing tabs), clicks the first matching playable video, starts playback, and
// verifies that HTML5 <video> playback actually started.
func (h *Hub) PlayYouTube(ctx context.Context, query string) (BrowserMediaResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return BrowserMediaResult{}, errors.New("song or video query is required")
	}

	// Reuse existing tab index if any
	if tabOut, err := h.callPlaywright(ctx, "browser_tabs", map[string]any{"action": "list"}); err == nil && strings.Contains(tabOut, "0:") {
		_, _ = h.callPlaywright(ctx, "browser_tabs", map[string]any{"action": "select", "index": 0})
	}
	searchURL := "https://www.youtube.com/results?search_query=" + url.QueryEscape(query)
	if _, err := h.callPlaywright(ctx, "browser_navigate", map[string]any{"url": searchURL}); err != nil {
		return BrowserMediaResult{}, err
	}

	// Find first non-ad, non-shorts video link and navigate/click cleanly
	clickScript := `() => {
  const links = Array.from(document.querySelectorAll('ytd-video-renderer a#video-title, a#video-title'));
  for (const a of links) {
    const href = a.getAttribute('href') || '';
    if (href.startsWith('/watch')) {
      a.click();
      return JSON.stringify({ clicked: true, title: (a.textContent || '').trim(), href });
    }
  }
  return JSON.stringify({ clicked: false });
}`
	var clickedInfo struct {
		Clicked bool   `json:"clicked"`
		Title   string `json:"title"`
		Href    string `json:"href"`
	}
	for i := 0; i < 10; i++ {
		evalOut, err := h.callPlaywright(ctx, "browser_evaluate", map[string]any{"function": clickScript})
		if err == nil {
			if jsonStr := extractJSONLine(evalOut); jsonStr != "" {
				_ = json.Unmarshal([]byte(jsonStr), &clickedInfo)
			}
			if clickedInfo.Clicked {
				break
			}
		}
		select {
		case <-ctx.Done():
			return BrowserMediaResult{}, ctx.Err()
		case <-time.After(350 * time.Millisecond):
		}
	}
	if !clickedInfo.Clicked {
		return BrowserMediaResult{}, fmt.Errorf("could not locate a playable YouTube result for %q", query)
	}

	// Verify HTML5 <video> element actually begins playing
	verifyScript := `async () => {
  const v = document.querySelector('video.html5-main-video') || document.querySelector('video');
  if (!v) return JSON.stringify({ playing: false, reason: 'no video element' });
  if (v.paused) { try { await v.play(); } catch (e) {} }
  return JSON.stringify({
    playing: !v.paused && v.readyState >= 2,
    currentTime: v.currentTime || 0,
    title: document.title.replace(/ - YouTube$/i, ''),
    url: location.href
  });
}`
	var res BrowserMediaResult
	for i := 0; i < 12; i++ {
		select {
		case <-ctx.Done():
			return BrowserMediaResult{}, ctx.Err()
		case <-time.After(450 * time.Millisecond):
		}
		evalOut, err := h.callPlaywright(ctx, "browser_evaluate", map[string]any{"function": verifyScript})
		if err != nil {
			continue
		}
		if jsonStr := extractJSONLine(evalOut); jsonStr != "" {
			_ = json.Unmarshal([]byte(jsonStr), &res)
		}
		if res.Playing {
			res.Verified = true
			if res.Title == "" {
				res.Title = clickedInfo.Title
			}
			return res, nil
		}
	}
	res.Verified = false
	if res.Title == "" {
		res.Title = clickedInfo.Title
	}
	return res, nil
}

// ControlBrowserMedia controls playback in the active Playwright browser tab.
func (h *Hub) ControlBrowserMedia(ctx context.Context, op string) (BrowserMediaResult, error) {
	h.pwMu.Lock()
	pw := h.pwSession
	h.pwMu.Unlock()
	if pw == nil {
		return BrowserMediaResult{}, ErrNoBrowserMediaSession
	}
	js := fmt.Sprintf(`async () => {
  const v = document.querySelector('video, audio');
  if (!v) return JSON.stringify({ playing: false, actionAttempted: false, verified: false });
  const op = %q;
  let actionAttempted = false;
  if (op === 'play' || op === 'resume') { actionAttempted = true; await v.play(); }
  else if (op === 'pause') { actionAttempted = true; v.pause(); }
  else if (op === 'stop') { actionAttempted = true; v.pause(); v.currentTime = 0; }
  else if (op === 'toggle') { actionAttempted = true; if (v.paused) await v.play(); else v.pause(); }
  else if (op === 'next') {
    const nextBtn = document.querySelector('.ytp-next-button');
    if (nextBtn) { actionAttempted = true; nextBtn.click(); }
  } else if (op === 'previous') {
    actionAttempted = true; history.back();
  }
  const stateVerified = op === 'play' || op === 'resume' || op === 'toggle'
    ? !v.paused && v.readyState >= 2
    : op === 'pause' || op === 'stop'
      ? v.paused && (op !== 'stop' || v.currentTime === 0)
      : false;
  return JSON.stringify({
    playing: !v.paused && v.readyState >= 2,
    currentTime: v.currentTime || 0,
    title: document.title.replace(/ - YouTube$/i, ''),
    url: location.href,
    actionAttempted,
    verified: actionAttempted && stateVerified
  });
}`, strings.ToLower(strings.TrimSpace(op)))
	evalOut, err := h.callPlaywright(ctx, "browser_evaluate", map[string]any{"function": js})
	if err != nil {
		return BrowserMediaResult{}, fmt.Errorf("browser media action outcome may have changed: %w", err)
	}
	var res BrowserMediaResult
	jsonStr := extractJSONLine(evalOut)
	if jsonStr == "" {
		return BrowserMediaResult{}, errors.New("browser media action returned no postcondition data; do not retry through another player")
	}
	if err := json.Unmarshal([]byte(jsonStr), &res); err != nil {
		return BrowserMediaResult{}, fmt.Errorf("decode browser media postcondition; action outcome may have changed: %w", err)
	}
	return res, nil
}

func extractJSONLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
			return trimmed
		}
		// browser_evaluate often formats string return inside quotes: "\"{...}\""
		if strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
			var unquoted string
			if err := json.Unmarshal([]byte(trimmed), &unquoted); err == nil {
				u := strings.TrimSpace(unquoted)
				if strings.HasPrefix(u, "{") && strings.HasSuffix(u, "}") {
					return u
				}
			}
		}
	}
	return ""
}

func (h *Hub) Close() error {
	var errs []error
	h.pwMu.Lock()
	if h.pwSession != nil {
		if err := h.pwSession.Close(); err != nil {
			errs = append(errs, err)
		}
		h.pwSession = nil
	}
	h.pwMu.Unlock()

	h.mu.Lock()
	if h.builtinSession != nil {
		if err := h.builtinSession.Close(); err != nil {
			errs = append(errs, err)
		}
		h.builtinSession = nil
	}
	if h.serverSession != nil {
		if err := h.serverSession.Close(); err != nil {
			errs = append(errs, err)
		}
		h.serverSession = nil
	}
	h.mu.Unlock()
	return errors.Join(errs...)
}
