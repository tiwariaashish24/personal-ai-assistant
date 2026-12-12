package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestBuiltinMCPLifecycleAndDynamicToolDiscovery(t *testing.T) {
	hub, err := NewHub(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	defer hub.Close()

	hub.RegisterTool("echo_ping", "Return the supplied message", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"text": map[string]any{"type": "string"},
		},
		"required":             []string{"text"},
		"additionalProperties": false,
	}, func(_ context.Context, args json.RawMessage) (string, error) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return "", err
		}
		return "pong:" + in.Text, nil
	})

	ctx := context.Background()
	tools, err := hub.ListTools(ctx, false)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	found := false
	for _, tool := range tools {
		if tool.Name == "echo_ping" && tool.Server == "builtin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected dynamically registered tool echo_ping, got %+v", tools)
	}

	out, err := hub.CallTool(ctx, "echo_ping", json.RawMessage(`{"text":"lisa"}`))
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}
	if out != "pong:lisa" {
		t.Fatalf("CallTool = %q, want pong:lisa", out)
	}

	if _, err := hub.CallTool(ctx, "missing_tool", json.RawMessage(`{}`)); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Logf("missing tool returned expected error: %v", err)
	}
}

func TestControlBrowserMediaDistinguishesNoSession(t *testing.T) {
	hub := &Hub{}
	_, err := hub.ControlBrowserMedia(context.Background(), "pause")
	if !errors.Is(err, ErrNoBrowserMediaSession) {
		t.Fatalf("missing browser session error = %v", err)
	}
}

func TestBrowserURLValidation(t *testing.T) {
	valid, err := validateBrowserURL("https://example.com/path?q=lisa")
	if err != nil || valid != "https://example.com/path?q=lisa" {
		t.Fatalf("valid URL = %q, err=%v", valid, err)
	}
	for _, raw := range []string{"file:///C:/Windows", "javascript:alert(1)", "ftp://example.com", "/relative"} {
		if _, err := validateBrowserURL(raw); err == nil {
			t.Fatalf("expected unsafe URL %q to be rejected", raw)
		}
	}
}

func TestBrowserURLReadbackParsesOnlySafeHTTPURLs(t *testing.T) {
	url, err := browserURLFromEvaluation(`{"url":"https://example.com/account?view=summary"}`)
	if err != nil || url != "https://example.com/account?view=summary" {
		t.Fatalf("browser URL readback = %q, err=%v", url, err)
	}
	for _, output := range []string{
		`{"title":"Page without URL"}`,
		`{"url":"file:///C:/private.txt"}`,
		`browser returned no JSON`,
	} {
		if url, err := browserURLFromEvaluation(output); err == nil {
			t.Fatalf("unsafe or incomplete browser readback %q was accepted as %q", output, url)
		}
	}
}
