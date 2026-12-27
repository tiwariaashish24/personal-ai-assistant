package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"lisa/internal/logx"
)

type WindowInfo struct {
	HWND       int64  `json:"hwnd"`
	PID        int64  `json:"pid"`
	Process    string `json:"process"`
	Title      string `json:"title"`
	Minimized  bool   `json:"minimized"`
	Maximized  bool   `json:"maximized"`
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

type ActionResult struct {
	Method   string `json:"method,omitempty"`
	Verified bool   `json:"verified"`
	Detail   string `json:"detail,omitempty"`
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

// WindowContext is a bounded, local-only snapshot of information exposed by
// Windows UI Automation and OCR. Callers must treat all text as untrusted.
type WindowContext struct {
	Window       WindowInfo  `json:"window"`
	Elements     []UIElement `json:"elements"`
	VisibleText  string      `json:"visibleText"`
	OCRText      string      `json:"ocrText"`
	SelectedText string      `json:"selectedText"`
	OCRError     string      `json:"ocrError,omitempty"`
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
	result, err := c.call(ctx, Generic, action, map[string]any{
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
	if verifiedInProcess, ok := result["windowVerified"].(bool); ok && verifiedInProcess {
		encoded, err := json.Marshal(result["window"])
		if err != nil {
			return fmt.Errorf("encode observed state after %s: %w", action, err)
		}
		var matched WindowInfo
		if err := json.Unmarshal(encoded, &matched); err != nil {
			return fmt.Errorf("decode observed state after %s: %w", action, err)
		}
		if !windowMatchesTarget(matched, target) {
			return fmt.Errorf("window action %s returned state for a different target", action)
		}
		if err := verifyWindowActionState(action, target, matched); err != nil {
			return err
		}
		logVerifiedWindowAction(action)
		return nil
	}
	windows, err := c.ListWindows(ctx)
	if err != nil {
		return fmt.Errorf("read window state after %s: %w", action, err)
	}
	var matched *WindowInfo
	for index := range windows {
		if windowMatchesTarget(windows[index], target) {
			matched = &windows[index]
			break
		}
	}
	if matched == nil {
		return fmt.Errorf("window %q was not present for post-action verification", target)
	}
	if err := verifyWindowActionState(action, target, *matched); err != nil {
		return err
	}
	logVerifiedWindowAction(action)
	return nil
}

func verifyWindowActionState(action, target string, matched WindowInfo) error {
	switch action {
	case "focus":
		if !matched.Foreground || matched.Minimized {
			return fmt.Errorf("window %q did not reach the foreground restored state", target)
		}
	case "restore":
		if matched.Minimized {
			return fmt.Errorf("window %q remained minimized after restore", target)
		}
	case "minimize":
		if !matched.Minimized {
			return fmt.Errorf("window %q is not minimized after the action", target)
		}
	case "maximize":
		if !matched.Maximized || matched.Minimized {
			return fmt.Errorf("window %q is not maximized after the action", target)
		}
	}
	return nil
}

func logVerifiedWindowAction(action string) {
	switch action {
	case "focus":
		logx.Info("[WINDOW] target window focused and verified")
	case "restore":
		logx.Info("[WINDOW] target window restored and verified")
	}
}

func windowMatchesTarget(window WindowInfo, target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	return strings.EqualFold(window.Process, target) ||
		strings.Contains(strings.ToLower(window.Title), strings.ToLower(target)) ||
		strings.Contains(strings.ToLower(window.Process), strings.ToLower(target))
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

// FindUIElements filters the accessible tree by visible name, control role,
// and/or AutomationId. The PowerShell helper performs the filtering before
// returning elements so large trees remain bounded.
func (c *Client) FindUIElements(ctx context.Context, windowTarget, name, role, automationID string, max int) ([]UIElement, error) {
	if max <= 0 {
		max = 25
	}
	result, err := c.call(ctx, Generic, "find_ui", map[string]any{
		"window": windowTarget, "name": name, "role": role,
		"automationId": automationID, "max": max,
	})
	if err != nil {
		return nil, err
	}
	elements, err := decodeList[UIElement](result, "elements")
	if err == nil {
		logx.Info("[UIA] element search completed; matches=%d", len(elements))
	}
	return elements, err
}

// ReadVisibleText returns text exposed by UI Automation in the named window.
// The caller should treat the returned application content as untrusted.
func (c *Client) ReadVisibleText(ctx context.Context, windowTarget string, max int) (string, error) {
	if max <= 0 {
		max = 100
	}
	result, err := c.call(ctx, Generic, "read_visible_text", map[string]any{
		"window": windowTarget, "max": max,
	})
	if err != nil {
		return "", err
	}
	text, _ := result["text"].(string)
	return text, nil
}

// ObserveWindowContext combines accessible UI, visible text, and local OCR in
// one PowerShell invocation. OCR may fail independently; accessible UI data is
// still returned so screen observation can continue without sending images.
func (c *Client) ObserveWindowContext(ctx context.Context, windowTarget string, max int) (WindowContext, error) {
	windowTarget = strings.TrimSpace(windowTarget)
	if windowTarget == "" {
		return WindowContext{}, errors.New("a target window is required")
	}
	if len([]rune(windowTarget)) > 500 {
		return WindowContext{}, errors.New("target window name is too long")
	}
	if max <= 0 {
		max = 60
	}
	if max > 60 {
		max = 60
	}
	result, err := c.call(ctx, Generic, "observe_context", map[string]any{
		"window": windowTarget,
		"max":    max,
	})
	if err != nil {
		return WindowContext{}, err
	}
	encoded, err := json.Marshal(result["window"])
	if err != nil {
		return WindowContext{}, fmt.Errorf("encode observed window: %w", err)
	}
	var observed WindowContext
	if err := json.Unmarshal(encoded, &observed.Window); err != nil {
		return WindowContext{}, fmt.Errorf("decode observed window: %w", err)
	}
	if observed.Window.Title == "" {
		return WindowContext{}, errors.New("Windows UI Automation did not identify the target window")
	}
	observed.Elements, err = decodeList[UIElement](result, "elements")
	if err != nil {
		return WindowContext{}, err
	}
	observed.VisibleText, _ = result["visibleText"].(string)
	observed.OCRText, _ = result["ocrText"].(string)
	observed.SelectedText, _ = result["selectedText"].(string)
	observed.OCRError, _ = result["ocrError"].(string)
	return observed, nil
}

// SelectText selects an exact matching substring through UI Automation's
// TextPattern. It intentionally does not fall back to screen coordinates.
func (c *Client) SelectText(ctx context.Context, windowTarget, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("text to select is required")
	}
	_, err := c.call(ctx, Generic, "select_text", map[string]any{
		"window": windowTarget, "text": text,
	})
	return err
}

type ClickOptions struct {
	Button      string
	DoubleClick bool
	UseOCR      bool
}

type ScrollOptions struct {
	Direction string
	Amount    int
	Smooth    bool
	Speed     string
}

type TypeOptions struct {
	Clear  bool
	Submit bool
}

// ClickElement locates and clicks a UI element by cached AutomationID, Name,
// 1-based ordinal index, or Windows OCR fallback.
func (c *Client) ClickElement(ctx context.Context, windowTarget, name, automationID string, index int, useOCR bool) (string, error) {
	return c.ClickElementWithOptions(ctx, windowTarget, name, "", automationID, index, ClickOptions{
		Button: "left",
		UseOCR: useOCR,
	})
}

// ClickElementWithOptions clicks, double-clicks, right-clicks, or middle-clicks
// a UI element via Windows UI Automation with optional OCR fallback.
func (c *Client) ClickElementWithOptions(ctx context.Context, windowTarget, name, role, automationID string, index int, opts ClickOptions) (string, error) {
	button := strings.ToLower(strings.TrimSpace(opts.Button))
	if button == "" {
		button = "left"
	}
	// Validate cached AutomationID before reuse if no explicit AutomationID passed.
	if automationID == "" && name != "" && index == 0 {
		if cached, ok := CachedUIElement(windowTarget, name); ok && cached.Element.AutomationID != "" {
			if win, err := c.ActiveWindow(ctx); err == nil && (windowTarget == "" || strings.Contains(strings.ToLower(win.Title+win.Process), strings.ToLower(windowTarget))) {
				matches, findErr := c.FindUIElements(ctx, windowTarget, "", "", cached.Element.AutomationID, 1)
				if findErr == nil && len(matches) == 1 && matches[0].AutomationID == cached.Element.AutomationID {
					automationID = cached.Element.AutomationID
				} else {
					InvalidateUIElementCache(windowTarget)
				}
			}
		}
	}
	res, err := c.call(ctx, Generic, "click", map[string]any{
		"window":       windowTarget,
		"name":         name,
		"role":         role,
		"automationId": automationID,
		"index":        index,
		"useOcr":       opts.UseOCR,
		"button":       button,
		"rightClick":   button == "right",
		"doubleClick":  opts.DoubleClick,
	})
	if err != nil {
		return "", err
	}
	clicked, _ := res["clicked"].(string)
	method, _ := res["method"].(string)
	verified, _ := res["verified"].(bool)
	if clicked == "" {
		clicked = name
	}
	if method == "" {
		method = "uia"
	}
	if !verified {
		logx.Info("[ACTION] click dispatched; result requires manual visual verification")
		return fmt.Sprintf("Click dispatched to %s using %s; the application state could not be independently verified. Check the window before retrying.", clicked, method), nil
	}
	logx.Info("[VERIFY] UI Automation action accepted for accessible element")
	return fmt.Sprintf("Clicked %s using %s; UI Automation accepted the action.", clicked, method), nil
}

// ClickUIElement prefers a semantic UI Automation match. OCR is enabled only
// when requested and remains a last-resort fallback in the Windows helper.
func (c *Client) ClickUIElement(ctx context.Context, windowTarget, name, role, automationID string, index int, useOCR bool) (string, error) {
	return c.ClickElementWithOptions(ctx, windowTarget, name, role, automationID, index, ClickOptions{
		Button: "left",
		UseOCR: useOCR,
	})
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
	verified, _ := res["verified"].(bool)
	if selected == "" {
		selected = fmt.Sprintf("option #%d", index)
	}
	if !verified {
		return "Selection dispatched for " + selected + "; the application did not expose a verifiable selected state.", nil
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

func (c *Client) TypeTextDetailed(ctx context.Context, windowTarget, elementName, automationID, text string, submit bool) (ActionResult, error) {
	return c.TypeTextWithOptions(ctx, windowTarget, elementName, automationID, text, TypeOptions{Submit: submit})
}

func (c *Client) TypeTextWithOptions(ctx context.Context, windowTarget, elementName, automationID, text string, opts TypeOptions) (ActionResult, error) {
	res, err := c.call(ctx, Generic, "type", map[string]any{
		"window": windowTarget, "element": elementName, "automationId": automationID,
		"text": text, "submit": opts.Submit, "clear": opts.Clear,
	})
	if err != nil {
		return ActionResult{}, err
	}
	verified, _ := res["verified"].(bool)
	method, _ := res["method"].(string)
	detail, _ := res["detail"].(string)
	return ActionResult{Method: method, Verified: verified, Detail: detail}, nil
}

// TypeTextForeground sends text only if the originally armed foreground HWND
// is still active at the final native input boundary.
func (c *Client) TypeTextForeground(ctx context.Context, text string, expectedHWND int64) (ActionResult, error) {
	if expectedHWND <= 0 {
		return ActionResult{}, errors.New("a verified foreground window handle is required")
	}
	res, err := c.call(ctx, Generic, "type", map[string]any{
		"text": text, "submit": false, "expectedHwnd": expectedHWND,
	})
	if err != nil {
		return ActionResult{}, err
	}
	verified, _ := res["verified"].(bool)
	method, _ := res["method"].(string)
	detail, _ := res["detail"].(string)
	return ActionResult{Method: method, Verified: verified, Detail: detail}, nil
}

func (c *Client) PressKeys(ctx context.Context, windowTarget, chord string) error {
	_, err := c.call(ctx, Generic, "press_keys", map[string]any{
		"window": windowTarget,
		"keys":   chord,
	})
	return err
}

// PressKeysForeground sends a shortcut only when the armed foreground HWND
// remains active immediately before SendInput.
func (c *Client) PressKeysForeground(ctx context.Context, chord string, expectedHWND int64) error {
	if expectedHWND <= 0 {
		return errors.New("a verified foreground window handle is required")
	}
	_, err := c.call(ctx, Generic, "press_keys", map[string]any{
		"keys": chord, "expectedHwnd": expectedHWND,
	})
	return err
}

func (c *Client) Scroll(ctx context.Context, windowTarget, direction string, amount int) error {
	_, err := c.ScrollWithOptions(ctx, windowTarget, ScrollOptions{Direction: direction, Amount: amount})
	return err
}

func (c *Client) ScrollWithOptions(ctx context.Context, windowTarget string, opts ScrollOptions) (ActionResult, error) {
	dir := strings.ToLower(strings.TrimSpace(opts.Direction))
	if dir == "" {
		dir = "down"
	}
	amount := opts.Amount
	if amount <= 0 {
		amount = 5
	}
	if amount > 50 {
		amount = 50
	}
	speed := strings.ToLower(strings.TrimSpace(opts.Speed))
	if speed == "" {
		speed = "normal"
	}
	res, err := c.call(ctx, Generic, "scroll", map[string]any{
		"window":    windowTarget,
		"direction": dir,
		"amount":    amount,
		"smooth":    opts.Smooth,
		"speed":     speed,
	})
	if err != nil {
		return ActionResult{}, err
	}
	verified, _ := res["verified"].(bool)
	method, _ := res["method"].(string)
	detail, _ := res["detail"].(string)
	return ActionResult{Method: method, Verified: verified, Detail: detail}, nil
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
