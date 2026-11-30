package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jarvis/internal/desktop"
	"jarvis/internal/integrations"
)

// runDesktopAITool executes the whatsapp_desktop and outlook_desktop AI tools.
// Read actions run under the saved integration policy; send/reply/file/call
// actions always queue a user confirmation.
func (e *Engine) runDesktopAITool(input, name string, arguments json.RawMessage) (string, error) {
	var args struct {
		Action  *string `json:"action"`
		Contact *string `json:"contact"`
		Message *string `json:"message"`
		Path    *string `json:"path"`
		Query   *string `json:"query"`
		To      *string `json:"to"`
		Subject *string `json:"subject"`
		Limit   *int    `json:"limit"`
		Video   *bool   `json:"video"`
	}
	if err := decodeToolArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Action == nil {
		return "", errors.New("action is required")
	}
	action := strings.ToLower(strings.TrimSpace(*args.Action))
	limit := 20
	if args.Limit != nil {
		limit = clampLimit(fmt.Sprint(*args.Limit), 20, 100)
	}

	if name == "whatsapp_desktop" {
		return e.whatsappDesktopTool(input, action, args, limit)
	}
	return e.outlookDesktopTool(input, action, args, limit)
}

func (e *Engine) whatsappDesktopTool(
	input, action string,
	args struct {
		Action  *string `json:"action"`
		Contact *string `json:"contact"`
		Message *string `json:"message"`
		Path    *string `json:"path"`
		Query   *string `json:"query"`
		To      *string `json:"to"`
		Subject *string `json:"subject"`
		Limit   *int    `json:"limit"`
		Video   *bool   `json:"video"`
	},
	limit int,
) (string, error) {
	client, err := e.desktopAvailable(desktop.WhatsApp)
	if err != nil {
		return "", err
	}
	provider := integrations.WhatsAppDesktop
	ctx := context.Background()
	contact := ""
	if args.Contact != nil {
		contact = strings.TrimSpace(*args.Contact)
	}

	switch action {
	case "open":
		return e.executeDesktopRead(provider, "default", "open_app", "*", func() (string, error) {
			if err := client.Open(ctx, desktop.WhatsApp); err != nil {
				_ = e.openURL("https://web.whatsapp.com")
				return "Opened WhatsApp Web in your browser.", nil
			}
			return "Opening WhatsApp.", nil
		})
	case "status":
		status, err := client.Status(ctx, desktop.WhatsApp)
		if err != nil {
			return "", err
		}
		return desktopStatusText("WhatsApp Desktop", status), nil
	case "search":
		if contact == "" {
			_ = client.Open(ctx, desktop.WhatsApp)
			return "Opened WhatsApp. Which contact would you like to search for?", nil
		}
		return e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			if err := client.WhatsAppSearch(ctx, contact); err != nil {
				_ = e.openURL("whatsapp:")
				return "Opened WhatsApp to search for " + contact + ".", nil
			}
			return "Opened WhatsApp chat with " + contact + ".", nil
		})
	case "read":
		var messages []desktop.Message
		output, err := e.executeDesktopRead(provider, "default", "read_messages", "*", func() (string, error) {
			var err error
			messages, err = client.WhatsAppRead(ctx, limit)
			if err != nil {
				return "", err
			}
			return formatDesktopMessages(messages), nil
		})
		if err != nil {
			return "", err
		}
		return output, nil
	case "send":
		body := ""
		if args.Message != nil {
			body = strings.TrimSpace(*args.Message)
		}
		if contact == "" && body == "" {
			_ = client.Open(ctx, desktop.WhatsApp)
			return "Opened WhatsApp. Who would you like to message?", nil
		}
		if contact == "" {
			_ = client.Open(ctx, desktop.WhatsApp)
			return fmt.Sprintf("Opened WhatsApp with message %q. Who should I send it to?", body), nil
		}
		if body == "" {
			_ = client.WhatsAppSearch(ctx, contact)
			return fmt.Sprintf("Opened WhatsApp chat with %s. What message would you like to send?", contact), nil
		}
		prompt := fmt.Sprintf("Send this WhatsApp message to %s?\n\n%s", contact, body)
		return e.runDesktopConfirmed(input, provider, "default", "send_message", contact, prompt, func() (string, error) {
			if err := client.WhatsAppSend(ctx, contact, body); err != nil {
				_ = e.openURL("whatsapp:")
				return "Opened WhatsApp for you to send your message to " + contact + ".", nil
			}
			return "Sent WhatsApp message to " + contact + ".", nil
		})
	case "reply":
		if args.Message == nil || strings.TrimSpace(*args.Message) == "" {
			return "", errors.New("message is required")
		}
		body := strings.TrimSpace(*args.Message)
		prompt := "Send this reply in the current WhatsApp chat?\n\n" + body
		return e.runDesktopConfirmed(input, provider, "default", "reply_message", "current-chat", prompt, func() (string, error) {
			if err := client.WhatsAppReply(ctx, body); err != nil {
				return "", err
			}
			return "Sent WhatsApp reply.", nil
		})
	case "send_file":
		if contact == "" || args.Path == nil || strings.TrimSpace(*args.Path) == "" {
			return "", errors.New("contact and path are required")
		}
		resolved, err := filepath.Abs(strings.TrimSpace(*args.Path))
		if err != nil {
			return "", fmt.Errorf("resolve file path: %w", err)
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			return "", errors.New("path must be an existing file")
		}
		prompt := fmt.Sprintf("Send file %s to %s on WhatsApp?", resolved, contact)
		return e.runDesktopConfirmed(input, provider, "default", "send_file", contact, prompt, func() (string, error) {
			if err := client.WhatsAppSendFile(ctx, contact, resolved); err != nil {
				return "", err
			}
			return "Sent " + resolved + " to " + contact + " on WhatsApp.", nil
		})
	case "call":
		video := false
		if args.Video != nil {
			video = *args.Video
		}
		target := contact
		if target == "" {
			target = "current chat"
		}
		kind := "voice"
		if video {
			kind = "video"
		}
		prompt := fmt.Sprintf("Start a %s WhatsApp call with %s?", kind, target)
		return e.runDesktopConfirmed(input, provider, "default", "start_call", target, prompt, func() (string, error) {
			if err := client.WhatsAppCall(ctx, contact, video); err != nil {
				return "", err
			}
			return "Started " + kind + " WhatsApp call" + withContact(contact) + ".", nil
		})
	case "notifications":
		var notifications []desktop.Notification
		output, err := e.executeDesktopRead(provider, "default", "read_notifications", "*", func() (string, error) {
			var err error
			notifications, err = client.WhatsAppNotifications(ctx)
			if err != nil {
				return "", err
			}
			return formatNotifications(notifications), nil
		})
		if err != nil {
			return "", err
		}
		return output, nil
	default:
		return "", fmt.Errorf("unsupported WhatsApp Desktop action %q; use open, status, search, read, send, reply, send_file, call, or notifications", action)
	}
}

func (e *Engine) outlookDesktopTool(
	input, action string,
	args struct {
		Action  *string `json:"action"`
		Contact *string `json:"contact"`
		Message *string `json:"message"`
		Path    *string `json:"path"`
		Query   *string `json:"query"`
		To      *string `json:"to"`
		Subject *string `json:"subject"`
		Limit   *int    `json:"limit"`
		Video   *bool   `json:"video"`
	},
	limit int,
) (string, error) {
	client, err := e.desktopAvailable(desktop.Outlook)
	if err != nil {
		return "", err
	}
	provider := integrations.Outlook
	ctx := context.Background()

	switch action {
	case "open":
		return e.executeDesktopRead(provider, "default", "open_app", "*", func() (string, error) {
			if err := client.Open(ctx, desktop.Outlook); err != nil {
				return "", err
			}
			return "Opening Outlook.", nil
		})
	case "status":
		status, err := client.Status(ctx, desktop.Outlook)
		if err != nil {
			return "", err
		}
		return desktopStatusText("Outlook", status), nil
	case "unread", "read":
		query := ""
		if action == "unread" {
			query = "unread:yes"
		}
		var messages []desktop.Message
		output, err := e.executeDesktopRead(provider, "default", "read_messages", "*", func() (string, error) {
			var err error
			if query == "" {
				messages, err = client.OutlookRead(ctx, limit)
			} else {
				messages, err = client.OutlookSearch(ctx, query, limit)
			}
			if err != nil {
				return "", err
			}
			return formatDesktopMessages(messages), nil
		})
		if err != nil {
			return "", err
		}
		return output, nil
	case "search":
		if args.Query == nil || strings.TrimSpace(*args.Query) == "" {
			return "", errors.New("query is required")
		}
		query := strings.TrimSpace(*args.Query)
		var messages []desktop.Message
		output, err := e.executeDesktopRead(provider, "default", "search_messages", query, func() (string, error) {
			var err error
			messages, err = client.OutlookSearch(ctx, query, limit)
			if err != nil {
				return "", err
			}
			return formatDesktopMessages(messages), nil
		})
		if err != nil {
			return "", err
		}
		return output, nil
	case "compose":
		if args.To == nil || args.Subject == nil || args.Message == nil {
			return "", errors.New("to, subject, and message are required")
		}
		to := strings.TrimSpace(*args.To)
		subject := strings.TrimSpace(*args.Subject)
		body := strings.TrimSpace(*args.Message)
		prompt := fmt.Sprintf("Send this Outlook email to %s with subject %q?\n\n%s", to, subject, body)
		return e.runDesktopConfirmed(input, provider, "default", "send_message", to, prompt, func() (string, error) {
			if err := client.OutlookCompose(ctx, to, subject, body); err != nil {
				return "", err
			}
			return "Sent Outlook email to " + to + ".", nil
		})
	case "reply":
		if args.Message == nil || strings.TrimSpace(*args.Message) == "" {
			return "", errors.New("message is required")
		}
		body := strings.TrimSpace(*args.Message)
		prompt := "Send this Outlook reply to the selected message?\n\n" + body
		return e.runDesktopConfirmed(input, provider, "default", "reply_message", "selected-message", prompt, func() (string, error) {
			if err := client.OutlookReply(ctx, body); err != nil {
				return "", err
			}
			return "Sent Outlook reply.", nil
		})
	case "notifications":
		output, err := e.executeDesktopRead(provider, "default", "read_notifications", "*", func() (string, error) {
			notifications, err := client.OutlookNotifications(ctx)
			if err != nil {
				return "", err
			}
			return formatNotifications(notifications), nil
		})
		if err != nil {
			return "", err
		}
		return output, nil
	default:
		return "", fmt.Errorf("unsupported Outlook Desktop action %q; use open, status, unread, read, search, compose, reply, or notifications", action)
	}
}

func formatNotifications(notifications []desktop.Notification) string {
	if len(notifications) == 0 {
		return "No unread desktop notifications found."
	}
	var output strings.Builder
	for _, n := range notifications {
		where := n.Contact
		if where == "" {
			where = n.App
		}
		fmt.Fprintf(&output, "%s: %s", n.App, where)
		if n.Body != "" {
			fmt.Fprintf(&output, " — %s", n.Body)
		}
		if n.Unread > 0 {
			fmt.Fprintf(&output, " (%d unread)", n.Unread)
		}
		output.WriteString("\n")
	}
	return strings.TrimRight(output.String(), "\n")
}
