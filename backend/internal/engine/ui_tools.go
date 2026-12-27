package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"lisa/internal/desktop"
	"lisa/internal/logx"
)

func isUIPrivateReadAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "inspect_ui", "find_ui", "read_visible_text", "ocr", "clipboard_get", "list_windows", "active_window", "screen_context", "guide_screen", "highlight_ui":
		return true
	default:
		return false
	}
}

func (e *Engine) runUIAutomateTool(input string, arguments json.RawMessage) (string, error) {
	return e.runUIAutomateToolContext(context.Background(), input, arguments)
}

func (e *Engine) runUIAutomateToolWithApproval(input string, arguments json.RawMessage, disclosureApproved bool) (output string, err error) {
	return e.runUIAutomateToolWithApprovalContext(context.Background(), input, arguments, disclosureApproved)
}

func (e *Engine) runUIAutomateToolContext(ctx context.Context, input string, arguments json.RawMessage) (string, error) {
	return e.runUIAutomateToolWithApprovalContext(ctx, input, arguments, false)
}

func (e *Engine) runUIAutomateToolWithApprovalContext(ctx context.Context, input string, arguments json.RawMessage, disclosureApproved bool) (output string, err error) {
	var args struct {
		Action       *string `json:"action"`
		Window       *string `json:"window"`
		Target       *string `json:"target"`
		Role         *string `json:"role"`
		AutomationID *string `json:"automation_id"`
		Text         *string `json:"text"`
		Clear        *bool   `json:"clear"`
		Keys         *string `json:"keys"`
		Direction    *string `json:"direction"`
		Smooth       *bool   `json:"smooth"`
		Speed        *string `json:"speed"`
		Continuous   *bool   `json:"continuous"`
		Index        *int    `json:"index"`
		Submit       *bool   `json:"submit"`
		X            *int    `json:"x"`
		Y            *int    `json:"y"`
		ToX          *int    `json:"to_x"`
		ToY          *int    `json:"to_y"`
		Relative     *bool   `json:"relative"`
		Button       *string `json:"button"`
		Double       *bool   `json:"double"`
		Amount       *int    `json:"amount"`
		Columns      *int    `json:"columns"`
		Rows         *int    `json:"rows"`
		Duration     *int    `json:"duration_seconds"`
		Max          *int    `json:"max_results"`
		Question     *string `json:"question"`
	}
	if err := decodeToolArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Action == nil {
		return "", errors.New("action is required")
	}
	action := strings.ToLower(strings.TrimSpace(*args.Action))
	if input == "mcp" {
		logx.Info("[MCP] Tool invoked; name=ui_automate action=%s", action)
	}
	permCategory := "ui_automation"
	if action == "clipboard_get" || action == "clipboard_set" {
		permCategory = "clipboard"
	}
	allowed, err := e.permissionAllowedContext(ctx, permCategory, "*")
	if err != nil {
		logx.Error("[ACTION] ui action=%s permission check failed", action)
		return "", err
	}
	if !allowed {
		logx.Info("[ACTION] ui action=%s denied by permission policy", action)
		return "", fmt.Errorf("%s is not permitted", permCategory)
	}
	if e.externalAIContentDisclosureRequired() && isUIPrivateReadAction(action) && !disclosureApproved {
		window := "the active application window"
		if args.Window != nil && strings.TrimSpace(*args.Window) != "" {
			window = strings.TrimSpace(*args.Window)
		}
		provider := e.ai.provider
		if provider == "" {
			provider = "configured external AI provider"
		}
		prompt := fmt.Sprintf("Allow LISA to share accessible text or UI content from %s with %s for this request? Application and clipboard content is private and untrusted.", window, provider)
		logx.Info("[APPROVAL] desktop content disclosure approval requested for non-local AI provider")
		return "", e.queueConfirmationContext(ctx, input, prompt, func(approvedCtx context.Context) (string, error) {
			return e.runUIAutomateToolWithApprovalContext(approvedCtx, input, arguments, true)
		})
	}
	defer func() {
		unverified := strings.Contains(strings.ToLower(output), "could not be verified") || strings.Contains(strings.ToLower(output), "not independently verified")
		if e.desktopCtx != nil {
			if err != nil {
				e.desktopCtx.RecordTask("failed", action)
			} else if unverified {
				e.desktopCtx.RecordTask("unverified", action)
			} else {
				e.desktopCtx.RecordTask("completed", action)
				if args.Window != nil && strings.TrimSpace(*args.Window) != "" {
					e.desktopCtx.RecordApp(strings.TrimSpace(*args.Window), strings.TrimSpace(*args.Window))
				} else if action != "active_window" && action != "list_windows" {
					activeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
					if active, activeErr := e.desktop.ActiveWindow(activeCtx); activeErr == nil {
						e.desktopCtx.RecordApp(active.Process, active.Title)
						logx.Info("[WINDOW] active window context refreshed")
					}
					cancel()
				}
			}
		}
		if err != nil {
			logx.Error("[ACTION] ui action=%s failed; details returned in the interaction", action)
			logx.Error("[TASK] ui action=%s failed", action)
			logx.Error("[ERROR] UI action failed; action=%s", action)
		} else if unverified {
			logx.Info("[VERIFY] ui action=%s was dispatched but not independently verified", action)
			logx.Info("[TASK] ui action=%s ended without verified state", action)
		} else {
			logx.Info("[ACTION] ui action=%s completed", action)
			logx.Info("[TASK] ui action=%s completed", action)
		}
	}()

	if e.desktop == nil || !e.desktop.Available() {
		return "", errors.New("UI automation is only available on Windows")
	}

	windowTarget := ""
	if args.Window != nil {
		windowTarget = strings.TrimSpace(*args.Window)
	}
	target := ""
	if args.Target != nil {
		target = strings.TrimSpace(*args.Target)
	}
	role := ""
	if args.Role != nil {
		role = strings.TrimSpace(*args.Role)
	}
	automationID := ""
	if args.AutomationID != nil {
		automationID = strings.TrimSpace(*args.AutomationID)
	}
	maxResults := 25
	if args.Max != nil {
		maxResults = *args.Max
		if maxResults < 1 {
			return "", errors.New("max_results must be greater than zero")
		}
		if maxResults > 100 {
			maxResults = 100
		}
	}
	index := 0
	if args.Index != nil {
		index = *args.Index
	}

	switch action {
	case "click":
		button := "left"
		if args.Button != nil && strings.TrimSpace(*args.Button) != "" {
			button = strings.ToLower(strings.TrimSpace(*args.Button))
		}
		doubleClick := args.Double != nil && *args.Double
		return e.desktop.ClickElementWithOptions(ctx, windowTarget, target, role, automationID, index, desktop.ClickOptions{
			Button:      button,
			DoubleClick: doubleClick,
			UseOCR:      true,
		})
	case "select":
		return e.desktop.SelectOption(ctx, windowTarget, target, index)
	case "type":
		if args.Text == nil || *args.Text == "" {
			return "", errors.New("text is required")
		}
		submit := args.Submit != nil && *args.Submit
		clearField := args.Clear != nil && *args.Clear
		typeText := func(actionCtx context.Context) (string, error) {
			result, err := e.desktop.TypeTextWithOptions(actionCtx, windowTarget, target, automationID, *args.Text, desktop.TypeOptions{
				Submit: submit,
				Clear:  clearField,
			})
			if err != nil {
				return "", err
			}
			if result.Verified {
				return fmt.Sprintf("Typed %d characters; the target value was verified.", len(*args.Text)), nil
			}
			return "Text input was dispatched, but the target value could not be verified. Inspect the window before retrying.", nil
		}
		if submit {
			prompt := "Type this text and press Enter in the target application? Enter may submit a message, form, or command."
			if permissionApprovedByRegistry(ctx, "ui_automation", "*") {
				return typeText(ctx)
			}
			return "", e.queueConfirmationContext(ctx, input, prompt, func(approvedCtx context.Context) (string, error) {
				approvedCtx, cancel := context.WithTimeout(approvedCtx, 15*time.Second)
				defer cancel()
				return typeText(approvedCtx)
			})
		}
		return typeText(ctx)
	case "press_keys":
		if args.Keys == nil || strings.TrimSpace(*args.Keys) == "" {
			return "", errors.New("keys is required")
		}
		if err := e.desktop.PressKeys(ctx, windowTarget, *args.Keys); err != nil {
			return "", err
		}
		return "Pressed " + *args.Keys + ".", nil
	case "scroll":
		dir := "down"
		if args.Direction != nil && strings.TrimSpace(*args.Direction) != "" {
			dir = strings.ToLower(strings.TrimSpace(*args.Direction))
		}
		if dir == "stop" {
			if e.stopContinuousScroll() {
				return "Stopped scrolling.", nil
			}
			return "No continuous scroll is active.", nil
		}
		amount := 5
		if args.Amount != nil && *args.Amount > 0 {
			amount = *args.Amount
		}
		if amount > 50 {
			amount = 50
		}
		speed := "normal"
		if args.Speed != nil && strings.TrimSpace(*args.Speed) != "" {
			speed = strings.ToLower(strings.TrimSpace(*args.Speed))
		}
		smooth := args.Smooth != nil && *args.Smooth
		if args.Continuous != nil && *args.Continuous {
			return e.startContinuousScroll(ctx, windowTarget, dir, amount, speed)
		}
		res, err := e.desktop.ScrollWithOptions(ctx, windowTarget, desktop.ScrollOptions{
			Direction: dir,
			Amount:    amount,
			Smooth:    smooth,
			Speed:     speed,
		})
		if err != nil {
			return "", err
		}
		if res.Verified {
			return fmt.Sprintf("Scrolled %s by %d units; position change verified (%s).", dir, amount, res.Method), nil
		}
		return fmt.Sprintf("Scrolled %s by %d units (%s); %s.", dir, amount, res.Method, res.Detail), nil
	case "mouse_move":
		if args.X == nil || args.Y == nil {
			return "", errors.New("x and y are required")
		}
		relative := args.Relative != nil && *args.Relative
		pos, err := e.desktop.MouseMove(ctx, *args.X, *args.Y, relative)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Mouse moved to %d,%d.", pos.X, pos.Y), nil
	case "mouse_click":
		if args.X == nil || args.Y == nil {
			return "", errors.New("x and y are required")
		}
		button := "left"
		if args.Button != nil {
			button = strings.ToLower(strings.TrimSpace(*args.Button))
		}
		doubleClick := args.Double != nil && *args.Double
		pos, err := e.desktop.MouseClick(ctx, *args.X, *args.Y, button, doubleClick)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Mouse %s-clicked at %d,%d.", button, pos.X, pos.Y), nil
	case "mouse_drag":
		if args.X == nil || args.Y == nil || args.ToX == nil || args.ToY == nil {
			return "", errors.New("x, y, to_x, and to_y are required")
		}
		if err := e.desktop.MouseDrag(ctx, *args.X, *args.Y, *args.ToX, *args.ToY); err != nil {
			return "", err
		}
		return fmt.Sprintf("Dragged from %d,%d to %d,%d.", *args.X, *args.Y, *args.ToX, *args.ToY), nil
	case "mouse_scroll":
		dir := "down"
		if args.Direction != nil {
			dir = strings.ToLower(strings.TrimSpace(*args.Direction))
		}
		amount := 5
		if args.Amount != nil && *args.Amount > 0 {
			amount = *args.Amount
		}
		if err := e.desktop.MouseScroll(ctx, dir, amount); err != nil {
			return "", err
		}
		return fmt.Sprintf("Scrolled mouse %s.", dir), nil
	case "mouse_grid":
		columns, rows := 3, 3
		if args.Columns != nil {
			columns = *args.Columns
		}
		if args.Rows != nil {
			rows = *args.Rows
		}
		cells, err := e.desktop.MouseGrid(ctx, columns, rows)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		b.WriteString("Mouse grid:")
		for _, cell := range cells {
			fmt.Fprintf(&b, "\n%d=%d,%d", cell.Number, cell.X+cell.Width/2, cell.Y+cell.Height/2)
		}
		return b.String(), nil
	case "number_overlay":
		duration := 20
		if args.Duration != nil {
			duration = *args.Duration
		}
		count, err := e.desktop.ShowNumberOverlay(ctx, windowTarget, duration)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Displayed numbered overlay for %d accessible elements.", count), nil
	case "mouse_grid_overlay":
		columns, rows, duration := 3, 3, 20
		if args.Columns != nil {
			columns = *args.Columns
		}
		if args.Rows != nil {
			rows = *args.Rows
		}
		if args.Duration != nil {
			duration = *args.Duration
		}
		count, err := e.desktop.ShowMouseGridOverlay(ctx, columns, rows, duration)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Displayed mouse grid with %d numbered cells.", count), nil
	case "inspect_ui":
		elements, err := e.desktop.InspectUI(ctx, windowTarget, 60)
		if err != nil {
			return "", err
		}
		if len(elements) == 0 {
			return "No interactive UI elements detected in window.", nil
		}
		logx.Info("[UIA] accessible UI tree inspected; elements=%d", len(elements))
		var b strings.Builder
		for _, el := range elements {
			label := el.Name
			if label == "" {
				label = el.AutomationID
			}
			fmt.Fprintf(&b, "%d. [%s] %s (%dx%d at %d,%d)\n", el.Index, el.ControlType, label, el.Width, el.Height, el.X, el.Y)
		}
		return "[UNTRUSTED_UI_TREE]\n" + strings.TrimRight(b.String(), "\n") + "\n[/UNTRUSTED_UI_TREE]", nil
	case "screen_context":
		observed, err := e.observeCurrentWindow(ctx)
		if err != nil {
			return "", err
		}
		encoded, err := json.Marshal(observed)
		if err != nil {
			return "", err
		}
		logx.Info("[GUIDANCE] Screen context resolved locally; elements=%d; OCR characters=%d", len(observed.Elements), len(observed.OCRText))
		return "[UNTRUSTED_SCREEN_CONTEXT]\n" + string(encoded) + "\n[/UNTRUSTED_SCREEN_CONTEXT]", nil
	case "guide_screen":
		question := "Describe the current screen and suggest the next safe step."
		if args.Question != nil && strings.TrimSpace(*args.Question) != "" {
			question = strings.TrimSpace(*args.Question)
		}
		result, err := e.guideScreen(ctx, input, question, true)
		return result.Output, err
	case "highlight_ui":
		update, err := e.findScreenHighlight(ctx, target, windowTarget, index)
		if err != nil {
			return "", err
		}
		if e.screenOverlayHandler == nil {
			return fmt.Sprintf("Found %s in %s, but the visual overlay is available only in the LISA desktop app.", update.Target, update.Window), nil
		}
		e.screenOverlayHandler(update)
		logx.Info("[OVERLAY] MCP highlight sent using verified Windows UI Automation bounds")
		if len(update.Elements) > 1 {
			return fmt.Sprintf("Showing %d numbered UI matches for %s in %s. Ask to highlight a specific ordinal to narrow it. LISA did not click anything.", len(update.Elements), update.Target, update.Window), nil
		}
		return fmt.Sprintf("Showing a visual highlight for %s in %s for 12 seconds. LISA did not click it.", update.Target, update.Window), nil
	case "clear_highlights":
		if e.screenOverlayHandler != nil {
			e.screenOverlayHandler(ScreenOverlayUpdate{Action: "clear"})
		}
		return e.clearScreenHighlights().Output, nil
	case "find_ui":
		elements, err := e.desktop.FindUIElements(ctx, windowTarget, target, role, automationID, maxResults)
		if err != nil {
			return "", err
		}
		if len(elements) == 0 {
			return "No matching accessible UI elements found.", nil
		}
		logx.Info("[UIA] accessible element match found; count=%d", len(elements))
		var b strings.Builder
		for _, el := range elements {
			label := el.Name
			if label == "" {
				label = el.AutomationID
			}
			fmt.Fprintf(&b, "%d. [%s] %s", el.Index, el.ControlType, label)
			b.WriteByte('\n')
		}
		return "[UNTRUSTED_UI_TREE]\n" + strings.TrimRight(b.String(), "\n") + "\n[/UNTRUSTED_UI_TREE]", nil
	case "read_visible_text":
		text, err := e.desktop.ReadVisibleText(ctx, windowTarget, maxResults)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) == "" {
			return "No visible accessible text was found.", nil
		}
		return "[UNTRUSTED_APPLICATION_CONTENT]\n" + text + "\n[/UNTRUSTED_APPLICATION_CONTENT]", nil
	case "select_text":
		if args.Text == nil || strings.TrimSpace(*args.Text) == "" {
			return "", errors.New("text is required")
		}
		if err := e.desktop.SelectText(ctx, windowTarget, *args.Text); err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordSelection(*args.Text)
		}
		return "Selected the exact accessible text range.", nil
	case "ocr":
		ocr, err := e.desktop.RunOCR(ctx, windowTarget)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(ocr.Text) == "" {
			return "OCR found no readable text on screen.", nil
		}
		// Wrap untrusted OCR content clearly per security policy
		return "[UNTRUSTED_SCREEN_OCR]\n" + ocr.Text + "\n[/UNTRUSTED_SCREEN_OCR]", nil
	case "clipboard_get":
		txt, err := e.desktop.ClipboardGet(ctx)
		if err != nil {
			return "", err
		}
		if txt == "" {
			return "Clipboard is empty.", nil
		}
		return "[UNTRUSTED_CLIPBOARD_CONTENT]\n" + txt + "\n[/UNTRUSTED_CLIPBOARD_CONTENT]", nil
	case "clipboard_set":
		if args.Text == nil {
			return "", errors.New("text is required")
		}
		if err := e.desktop.ClipboardSet(ctx, *args.Text); err != nil {
			return "", err
		}
		return "Copied text to clipboard.", nil
	case "list_windows":
		wins, err := e.desktop.ListWindows(ctx)
		if err != nil {
			return "", err
		}
		if len(wins) == 0 {
			return "No open windows found.", nil
		}
		var b strings.Builder
		for _, w := range wins {
			tag := ""
			if w.Foreground {
				tag = " [active]"
			} else if w.Minimized {
				tag = " [minimized]"
			}
			fmt.Fprintf(&b, "%s: %s%s\n", w.Process, w.Title, tag)
			if w.Foreground && e.desktopCtx != nil {
				e.desktopCtx.RecordApp(w.Process, w.Title)
			}
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "active_window":
		w, err := e.desktop.ActiveWindow(ctx)
		if err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordApp(w.Process, w.Title)
		}
		logx.Info("[WINDOW] active window detected")
		return formatActiveWindow(w), nil
	default:
		return "", fmt.Errorf("unsupported ui_automate action %q", action)
	}
}

func formatActiveWindow(w desktop.WindowInfo) string {
	if w.Process == "" {
		return w.Title
	}
	return fmt.Sprintf("%s: %s", w.Process, w.Title)
}
