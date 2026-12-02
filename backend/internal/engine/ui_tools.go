package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"jarvis/internal/desktop"
)

func (e *Engine) runUIAutomateTool(arguments json.RawMessage) (string, error) {
	var args struct {
		Action    *string `json:"action"`
		Window    *string `json:"window"`
		Target    *string `json:"target"`
		Text      *string `json:"text"`
		Keys      *string `json:"keys"`
		Direction *string `json:"direction"`
		Index     *int    `json:"index"`
		Submit    *bool   `json:"submit"`
		X         *int    `json:"x"`
		Y         *int    `json:"y"`
		ToX       *int    `json:"to_x"`
		ToY       *int    `json:"to_y"`
		Relative  *bool   `json:"relative"`
		Button    *string `json:"button"`
		Double    *bool   `json:"double"`
		Amount    *int    `json:"amount"`
		Columns   *int    `json:"columns"`
		Rows      *int    `json:"rows"`
		Duration  *int    `json:"duration_seconds"`
	}
	if err := decodeToolArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Action == nil {
		return "", errors.New("action is required")
	}
	action := strings.ToLower(strings.TrimSpace(*args.Action))

	permCategory := "ui_automation"
	if action == "clipboard_get" || action == "clipboard_set" {
		permCategory = "clipboard"
	}
	allowed, err := e.permissionAllowed(permCategory, "*")
	if err != nil {
		return "", err
	}
	if !allowed {
		return fmt.Sprintf("%s is not permitted.", permCategory), nil
	}
	if e.desktop == nil || !e.desktop.Available() {
		return "", errors.New("UI automation is only available on Windows")
	}

	ctx := context.Background()
	windowTarget := ""
	if args.Window != nil {
		windowTarget = strings.TrimSpace(*args.Window)
	}
	target := ""
	if args.Target != nil {
		target = strings.TrimSpace(*args.Target)
	}
	index := 0
	if args.Index != nil {
		index = *args.Index
	}

	switch action {
	case "click":
		return e.desktop.ClickElement(ctx, windowTarget, target, "", index, true)
	case "select":
		return e.desktop.SelectOption(ctx, windowTarget, target, index)
	case "type":
		if args.Text == nil || *args.Text == "" {
			return "", errors.New("text is required")
		}
		submit := args.Submit != nil && *args.Submit
		if err := e.desktop.TypeText(ctx, windowTarget, target, *args.Text, submit); err != nil {
			return "", err
		}
		return fmt.Sprintf("Typed %d characters.", len(*args.Text)), nil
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
		if args.Direction != nil && *args.Direction != "" {
			dir = *args.Direction
		}
		if err := e.desktop.Scroll(ctx, windowTarget, dir, 5); err != nil {
			return "", err
		}
		return "Scrolled " + dir + ".", nil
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
		var b strings.Builder
		for _, el := range elements {
			label := el.Name
			if label == "" {
				label = el.AutomationID
			}
			fmt.Fprintf(&b, "%d. [%s] %s (%dx%d at %d,%d)\n", el.Index, el.ControlType, label, el.Width, el.Height, el.X, el.Y)
		}
		return strings.TrimRight(b.String(), "\n"), nil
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
		return txt, nil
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
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "active_window":
		w, err := e.desktop.ActiveWindow(ctx)
		if err != nil {
			return "", err
		}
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
