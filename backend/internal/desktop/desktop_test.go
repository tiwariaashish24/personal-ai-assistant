package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakeRunner struct {
	responses map[string]map[string]any
	err       error
	calls     []string
	params    map[string]map[string]any
}

func (f *fakeRunner) Run(_ context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, string(app)+"/"+action)
	if f.params == nil {
		f.params = make(map[string]map[string]any)
	}
	f.params[string(app)+"/"+action] = params
	if f.err != nil {
		return nil, f.err
	}
	if response, ok := f.responses[string(app)+"/"+action]; ok {
		return response, nil
	}
	return map[string]any{"ok": true}, nil
}

func TestStatusAndOpen(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/status": {"ok": true, "running": true, "window": "WhatsApp"},
	}}
	client := NewClientWithRunner(runner)
	status, err := client.Status(context.Background(), WhatsApp)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !status.Running || status.Window != "WhatsApp" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if err := client.Open(context.Background(), WhatsApp); err != nil {
		t.Fatalf("open: %v", err)
	}
	if runner.calls[1] != "whatsapp/open" {
		t.Fatalf("unexpected call: %v", runner.calls)
	}
}

func TestReadMessages(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"outlook/read": {"ok": true, "messages": []any{
			map[string]any{"body": "Meeting at 3pm"},
			map[string]any{"body": "Q3 report", "outgoing": true},
		}},
	}}
	client := NewClientWithRunner(runner)
	messages, err := client.OutlookRead(context.Background(), 10)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(messages) != 2 || messages[0].Body != "Meeting at 3pm" || !messages[1].Outgoing {
		t.Fatalf("unexpected messages: %+v", messages)
	}
}

func TestNotifications(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/notifications": {"ok": true, "notifications": []any{
			map[string]any{"app": "whatsapp", "contact": "Mom", "title": "Mom", "body": "hi", "unread": 2},
		}},
	}}
	client := NewClientWithRunner(runner)
	notifications, err := client.WhatsAppNotifications(context.Background())
	if err != nil {
		t.Fatalf("notifications: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Contact != "Mom" || notifications[0].Unread != 2 {
		t.Fatalf("unexpected notifications: %+v", notifications)
	}
}

func TestScriptErrorSurfaces(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"whatsapp/send": {"ok": false, "error": "Could not locate the WhatsApp message box"},
	}}
	client := NewClientWithRunner(runner)
	err := client.WhatsAppSend(context.Background(), "Mom", "hello")
	if err == nil || err.Error() != "Could not locate the WhatsApp message box" {
		t.Fatalf("expected script error, got %v", err)
	}
}

func TestSanitizeJSONControlCharacters(t *testing.T) {
	raw := []byte("{\"ok\":true,\"sessions\":[{\"title\":\"Now\a playing\",\"artist\":\"A\\tB\"}]}")
	cleaned := sanitizeJSONControlCharacters(raw)
	var response struct {
		OK       bool `json:"ok"`
		Sessions []struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(cleaned, &response); err != nil {
		t.Fatalf("unmarshal sanitized media response: %v", err)
	}
	if !response.OK || len(response.Sessions) != 1 {
		t.Fatalf("unexpected media response: %+v", response)
	}
	if response.Sessions[0].Title != "Now playing" || response.Sessions[0].Artist != "A\tB" {
		t.Fatalf("unexpected media metadata: %+v", response.Sessions[0])
	}
}

func TestRunnerErrorSurfaces(t *testing.T) {
	runner := &fakeRunner{err: errors.New("powershell exploded")}
	client := NewClientWithRunner(runner)
	if _, err := client.Status(context.Background(), Outlook); err == nil {
		t.Fatal("expected runner error")
	}
}

func TestUnsupportedApp(t *testing.T) {
	client := NewClientWithRunner(&fakeRunner{})
	if _, err := client.call(context.Background(), App("teams"), "status", nil); err == nil {
		t.Fatal("expected unsupported app error")
	}
}

func TestMouseAndGridAutomationContracts(t *testing.T) {
	runner := &fakeRunner{responses: map[string]map[string]any{
		"generic/mouse_move":   {"ok": true, "x": float64(150), "y": float64(220)},
		"generic/mouse_click":  {"ok": true, "x": float64(150), "y": float64(220), "clicked": "middle"},
		"generic/mouse_drag":   {"ok": true, "x": float64(400), "y": float64(500)},
		"generic/mouse_scroll": {"ok": true, "scrolled": "left", "amount": float64(3)},
		"generic/mouse_grid": {
			"ok": true,
			"cells": []any{
				map[string]any{"number": float64(1), "x": float64(0), "y": float64(0), "width": float64(320), "height": float64(240)},
				map[string]any{"number": float64(2), "x": float64(320), "y": float64(0), "width": float64(320), "height": float64(240)},
			},
		},
		"generic/number_overlay":     {"ok": true, "count": float64(12)},
		"generic/mouse_grid_overlay": {"ok": true, "count": float64(9)},
	}}
	client := NewClientWithRunner(runner)

	pos, err := client.MouseMove(context.Background(), 50, -20, true)
	if err != nil || pos.X != 150 || pos.Y != 220 {
		t.Fatalf("relative mouse move = %+v, err=%v", pos, err)
	}
	if got := runner.params["generic/mouse_move"]["relative"]; got != true {
		t.Fatalf("relative parameter = %v", got)
	}
	pos, err = client.MouseClick(context.Background(), 150, 220, "middle", false)
	if err != nil || pos.X != 150 {
		t.Fatalf("middle click = %+v, err=%v", pos, err)
	}
	if err := client.MouseDrag(context.Background(), 100, 100, 400, 500); err != nil {
		t.Fatalf("drag: %v", err)
	}
	if err := client.MouseScroll(context.Background(), "left", 3); err != nil {
		t.Fatalf("horizontal scroll: %v", err)
	}
	cells, err := client.MouseGrid(context.Background(), 2, 2)
	if err != nil || len(cells) != 2 || cells[0].Number != 1 {
		t.Fatalf("mouse grid = %+v, err=%v", cells, err)
	}
	count, err := client.ShowNumberOverlay(context.Background(), "", 20)
	if err != nil || count != 12 {
		t.Fatalf("number overlay = %d, err=%v", count, err)
	}
	count, err = client.ShowMouseGridOverlay(context.Background(), 3, 3, 20)
	if err != nil || count != 9 {
		t.Fatalf("mouse grid overlay = %d, err=%v", count, err)
	}
}
