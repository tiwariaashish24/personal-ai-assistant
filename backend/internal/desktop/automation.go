package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type WindowInfo struct {
	HWND       int64  `json:"hwnd"`
	PID        int64  `json:"pid"`
	Process    string `json:"process"`
	Title      string `json:"title"`
	Minimized  bool   `json:"minimized"`
	Foreground bool   `json:"foreground"`
}

type UIElement struct {
	Index        int    `json:"index"`
	Name         string `json:"name"`
	AutomationID string `json:"automationId"`
	ControlType  string `json:"controlType"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

type OCRLine struct {
	Text   string `json:"text"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type OCRResult struct {
	Text  string    `json:"text"`
	Lines []OCRLine `json:"lines"`
}

type MousePosition struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type MouseGridCell struct {
	Number int `json:"number"`
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type EnsureResult struct {
	Running bool   `json:"running"`
	Visible bool   `json:"visible"`
	Window  string `json:"window,omitempty"`
	HWND    int64  `json:"hwnd,omitempty"`
	PID     int64  `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
}

type cachedElementEntry struct {
	WindowTitle string
	Element     UIElement
	CachedAt    time.Time
}

var (
	uiCacheMu sync.RWMutex
	uiCache   = make(map[string]cachedElementEntry)
)

const uiElementCacheTTL = 2 * time.Minute

func elementCacheKey(windowPattern, query string) string {
	return strings.ToLower(strings.TrimSpace(windowPattern)) + "::" + strings.ToLower(strings.TrimSpace(query))
}

func CacheUIElement(windowPattern, query, windowTitle string, el UIElement) {
	if strings.TrimSpace(query) == "" {
		return
	}
	uiCacheMu.Lock()
	uiCache[elementCacheKey(windowPattern, query)] = cachedElementEntry{
		WindowTitle: windowTitle,
		Element:     el,
		CachedAt:    time.Now(),
	}
	uiCacheMu.Unlock()
}

func CachedUIElement(windowPattern, query string) (cachedElementEntry, bool) {
	uiCacheMu.RLock()
	entry, ok := uiCache[elementCacheKey(windowPattern, query)]
	uiCacheMu.RUnlock()
	if !ok || time.Since(entry.CachedAt) > uiElementCacheTTL {
		return cachedElementEntry{}, false
	}
	return entry, true
}

func InvalidateUIElementCache(windowPattern string) {
	prefix := strings.ToLower(strings.TrimSpace(windowPattern)) + "::"
	uiCacheMu.Lock()
	for k := range uiCache {
		if strings.HasPrefix(k, prefix) {
			delete(uiCache, k)
		}
	}
	uiCacheMu.Unlock()
}

func (c *Client) DiscoverApps(ctx context.Context) ([]AppEntry, error) {
	result, err := c.call(ctx, System, "discover_apps", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[AppEntry](result, "apps")
}

func (c *Client) ListWindows(ctx context.Context) ([]WindowInfo, error) {
	result, err := c.call(ctx, System, "list_windows", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[WindowInfo](result, "windows")
}

func (c *Client) ActiveWindow(ctx context.Context) (WindowInfo, error) {
	result, err := c.call(ctx, System, "active_window", nil)
	if err != nil {
		return WindowInfo{}, err
	}
	raw, ok := result["window"]
	if !ok || raw == nil {
		return WindowInfo{}, errors.New("no active window")
	}
	list, err := decodeList[WindowInfo](map[string]any{"w": []any{raw}}, "w")
	if err != nil || len(list) == 0 {
		return WindowInfo{}, errors.New("could not decode active window")
	}
	return list[0], nil
}

// EnsureAppReady guarantees an application is running, restored from minimized
// or tray state, visible, and responsive — retrying safely once if transient.
func (c *Client) EnsureAppReady(ctx context.Context, entry AppEntry, timeoutMs int) (EnsureResult, error) {
	if timeoutMs <= 0 {
		timeoutMs = 8000
	}
	params := map[string]any{
		"name":        entry.Name,
		"execPath":    entry.ExecPath,
		"appId":       entry.AppID,
		"arguments":   entry.Arguments,
		"processName": entry.ProcessName,
		"timeoutMs":   timeoutMs,
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		result, err := c.call(ctx, Generic, "ensure_app", params)
		if err == nil {
			res := EnsureResult{}
			res.Running, _ = result["running"].(bool)
			res.Visible, _ = result["visible"].(bool)
			res.Window, _ = result["window"].(string)
			res.Process, _ = result["process"].(string)
			if hwnd, ok := result["hwnd"].(float64); ok {
				res.HWND = int64(hwnd)
			}
			if pid, ok := result["pid"].(float64); ok {
				res.PID = int64(pid)
			}
			if res.Running {
				return res, nil
			}
			lastErr = fmt.Errorf("%s started but did not become ready", entry.Name)
		} else {
			lastErr = err
		}
		if ctx.Err() != nil {
			return EnsureResult{}, ctx.Err()
		}
		select {
		case <-ctx.Done():
			return EnsureResult{}, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return EnsureResult{}, lastErr
}

func (c *Client) WindowAction(ctx context.Context, action, target string) error {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "focus", "restore", "minimize", "maximize", "close", "restart":
	default:
		return fmt.Errorf("unsupported window action %q", action)
	}
	InvalidateUIElementCache(target)
	action = strings.ToLower(strings.TrimSpace(action))
	_, err := c.call(ctx, Generic, action, map[string]any{
		"window": target,
	})
	if err != nil {
		return err
	}
	if action == "close" {
		for attempt := 0; attempt < 5; attempt++ {
			windows, listErr := c.ListWindows(ctx)
			if listErr == nil {
				found := false
				for _, window := range windows {
					if strings.Contains(strings.ToLower(window.Title+" "+window.Process), strings.ToLower(strings.TrimSpace(target))) {
						found = true
						break
					}
				}
				if !found {
					return nil
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
		return errors.New("window close could not be verified")
	}
	return nil
}

func (c *Client) InspectUI(ctx context.Context, windowTarget string, max int) ([]UIElement, error) {
	if max <= 0 {
		max = 100
	}
	result, err := c.call(ctx, Generic, "inspect_ui", map[string]any{
		"window": windowTarget,
		"max":    max,
	})
	if err != nil {
		return nil, err
	}
	return decodeList[UIElement](result, "elements")
}

// ClickElement locates and clicks a UI element by cached AutomationID, Name,
// 1-based ordinal index, or Windows OCR fallback.
func (c *Client) ClickElement(ctx context.Context, windowTarget, name, automationID string, index int, useOCR bool) (string, error) {
	// Validate cached AutomationID before reuse if no explicit AutomationID passed.
	if automationID == "" && name != "" && index == 0 {
		if cached, ok := CachedUIElement(windowTarget, name); ok && cached.Element.AutomationID != "" {
			if win, err := c.ActiveWindow(ctx); err == nil && (windowTarget == "" || strings.Contains(strings.ToLower(win.Title+win.Process), strings.ToLower(windowTarget))) {
				automationID = cached.Element.AutomationID
			}
		}
	}
	res, err := c.call(ctx, Generic, "click", map[string]any{
		"window":       windowTarget,
		"name":         name,
		"automationId": automationID,
		"index":        index,
		"useOcr":       useOCR,
	})
	if err != nil && automationID != "" && name != "" {
		// Stale cache fallback: invalidate and retry by name/OCR.
		InvalidateUIElementCache(windowTarget)
		res, err = c.call(ctx, Generic, "click", map[string]any{
			"window": windowTarget,
			"name":   name,
			"index":  index,
			"useOcr": useOCR,
		})
	}
	if err != nil {
		return "", err
	}
	clicked, _ := res["clicked"].(string)
	method, _ := res["method"].(string)
	if clicked == "" {
		clicked = name
	}
	return fmt.Sprintf("Clicked %s (%s).", clicked, method), nil
}

func (c *Client) SelectOption(ctx context.Context, windowTarget, name string, index int) (string, error) {
	res, err := c.call(ctx, Generic, "select", map[string]any{
		"window": windowTarget,
		"name":   name,
		"index":  index,
		"useOcr": name != "",
	})
	if err != nil {
		return "", err
	}
	selected, _ := res["selected"].(string)
	if selected == "" {
		selected = fmt.Sprintf("option #%d", index)
	}
	return "Selected " + selected + ".", nil
}

func (c *Client) TypeText(ctx context.Context, windowTarget, elementName, text string, submit bool) error {
	_, err := c.call(ctx, Generic, "type", map[string]any{
		"window":  windowTarget,
		"element": elementName,
		"text":    text,
		"submit":  submit,
	})
	return err
}

func (c *Client) PressKeys(ctx context.Context, windowTarget, chord string) error {
	_, err := c.call(ctx, Generic, "press_keys", map[string]any{
		"window": windowTarget,
		"keys":   chord,
	})
	return err
}

func (c *Client) Scroll(ctx context.Context, windowTarget, direction string, amount int) error {
	if amount <= 0 {
		amount = 5
	}
	_, err := c.call(ctx, Generic, "scroll", map[string]any{
		"window":    windowTarget,
		"direction": direction,
		"amount":    amount,
	})
	return err
}

func (c *Client) MouseMove(ctx context.Context, x, y int, relative bool) (MousePosition, error) {
	result, err := c.call(ctx, Generic, "mouse_move", map[string]any{
		"x": x, "y": y, "relative": relative,
	})
	if err != nil {
		return MousePosition{}, err
	}
	return MousePosition{
		X: intValue(result["x"]),
		Y: intValue(result["y"]),
	}, nil
}

func (c *Client) MouseClick(ctx context.Context, x, y int, button string, doubleClick bool) (MousePosition, error) {
	result, err := c.call(ctx, Generic, "mouse_click", map[string]any{
		"x": x, "y": y, "button": button, "doubleClick": doubleClick,
	})
	if err != nil {
		return MousePosition{}, err
	}
	return MousePosition{
		X: intValue(result["x"]),
		Y: intValue(result["y"]),
	}, nil
}

func (c *Client) MouseDrag(ctx context.Context, fromX, fromY, toX, toY int) error {
	_, err := c.call(ctx, Generic, "mouse_drag", map[string]any{
		"fromX": fromX, "fromY": fromY, "toX": toX, "toY": toY,
	})
	return err
}

func (c *Client) MouseScroll(ctx context.Context, direction string, amount int) error {
	if amount <= 0 {
		amount = 5
	}
	_, err := c.call(ctx, Generic, "mouse_scroll", map[string]any{
		"direction": direction, "amount": amount,
	})
	return err
}

func (c *Client) MouseGrid(ctx context.Context, columns, rows int) ([]MouseGridCell, error) {
	if columns < 2 {
		columns = 3
	}
	if rows < 2 {
		rows = 3
	}
	result, err := c.call(ctx, Generic, "mouse_grid", map[string]any{
		"columns": columns, "rows": rows,
	})
	if err != nil {
		return nil, err
	}
	return decodeList[MouseGridCell](result, "cells")
}

func (c *Client) ShowNumberOverlay(ctx context.Context, windowTarget string, durationSeconds int) (int, error) {
	if durationSeconds < 5 {
		durationSeconds = 20
	}
	if durationSeconds > 60 {
		durationSeconds = 60
	}
	result, err := c.call(ctx, Generic, "number_overlay", map[string]any{
		"window": windowTarget, "durationSeconds": durationSeconds,
	})
	if err != nil {
		return 0, err
	}
	return intValue(result["count"]), nil
}

func (c *Client) ShowMouseGridOverlay(ctx context.Context, columns, rows, durationSeconds int) (int, error) {
	if columns < 2 {
		columns = 3
	}
	if rows < 2 {
		rows = 3
	}
	if durationSeconds < 5 {
		durationSeconds = 20
	}
	if durationSeconds > 60 {
		durationSeconds = 60
	}
	result, err := c.call(ctx, Generic, "mouse_grid_overlay", map[string]any{
		"columns": columns, "rows": rows, "durationSeconds": durationSeconds,
	})
	if err != nil {
		return 0, err
	}
	return intValue(result["count"]), nil
}

func intValue(value any) int {
	switch number := value.(type) {
	case float64:
		return int(number)
	case float32:
		return int(number)
	case int:
		return number
	case int64:
		return int(number)
	default:
		return 0
	}
}

func (c *Client) RunOCR(ctx context.Context, windowTarget string) (OCRResult, error) {
	result, err := c.call(ctx, Generic, "ocr", map[string]any{
		"window": windowTarget,
	})
	if err != nil {
		return OCRResult{}, err
	}
	text, _ := result["text"].(string)
	lines, err := decodeList[OCRLine](result, "lines")
	if err != nil {
		return OCRResult{Text: text}, nil
	}
	return OCRResult{Text: text, Lines: lines}, nil
}

func (c *Client) ClipboardGet(ctx context.Context) (string, error) {
	result, err := c.call(ctx, System, "clipboard_get", nil)
	if err != nil {
		return "", err
	}
	text, _ := result["text"].(string)
	return text, nil
}

func (c *Client) ClipboardSet(ctx context.Context, text string) error {
	_, err := c.call(ctx, System, "clipboard_set", map[string]any{"text": text})
	return err
}
