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
			fmt.Fprintf(&b, "[%s] %s (%dx%d at %d,%d)\n", el.ControlType, label, el.Width, el.Height, el.X, el.Y)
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
