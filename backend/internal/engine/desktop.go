package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"lisa/internal/desktop"
	"lisa/internal/integrations"
	"lisa/internal/logx"
)

const desktopPollInterval = 20 * time.Second
const maxPendingAnnouncements = 50

type desktopState struct {
	mu            sync.Mutex
	announcements []desktop.Notification
	seen          map[string]time.Time
}

func (e *Engine) desktopProvider(app desktop.App) string {
	if app == desktop.WhatsApp {
		return integrations.WhatsAppDesktop
	}
	return integrations.Outlook
}

func (e *Engine) desktopAvailable(app desktop.App) (*desktop.Client, error) {
	if e.desktop == nil || !e.desktop.Available() {
		return nil, errors.New("desktop automation is only available on Windows")
	}
	return e.desktop, nil
}

func (e *Engine) openWhatsAppDesktop(ctx context.Context, client *desktop.Client) (string, error) {
	return e.openWhatsAppDesktopInput(ctx, "open whatsapp", client)
}

func (e *Engine) openWhatsAppDesktopInput(ctx context.Context, input string, client *desktop.Client) (string, error) {
	return e.executeAuthorizedOperation(ctx, input, "open_app", "*", "Allow LISA to open WhatsApp Desktop?", false, func(actionCtx context.Context) (string, error) {
		return e.openWhatsAppDesktopAuthorized(actionCtx, client)
	})
}

func (e *Engine) openWhatsAppDesktopAuthorized(ctx context.Context, client *desktop.Client) (string, error) {
	if client == nil {
		return "", errors.New("WhatsApp desktop automation is unavailable")
	}
	if err := client.Open(ctx, desktop.WhatsApp); err != nil {
		return "", err
	}
	status, err := client.Status(ctx, desktop.WhatsApp)
	if err != nil {
		return "", err
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordApp("WhatsApp", status.Window)
	}
	logx.Info("[APP] WhatsApp window found; readiness state=%s", status.State)
	return desktopStatusText("WhatsApp", status), nil
}

// authorizeDesktopAction enforces the emergency stop, saved integration
// permissions, and audit logging for one desktop-app operation. When the
// saved policy requires confirmation it returns needsConfirmation=true so the
// caller can surface a prompt (command path) or queue it (AI tool path).
func (e *Engine) authorizeDesktopAction(
	provider, account, action, resource, prompt string,
	operation func() (string, error),
) (string, bool, error) {
	stopped, err := e.integrations.EmergencyStopped()
	if err != nil {
		return "", false, err
	}
	if stopped {
		return "", false, e.recordProviderActionFailure(provider, account, action, resource,
			errors.New("communication emergency stop is active"), "denied")
	}
	decision, err := e.integrations.PermissionFor(provider, account, action, resource)
	if err != nil {
		return "", false, err
	}
	if decision == integrations.Deny {
		return "", false, e.recordProviderActionFailure(provider, account, action, resource,
			fmt.Errorf("%s is denied by the saved %s permission policy", action, provider), "denied")
	}
	if decision == integrations.Confirm {
		return "", true, nil
	}
	output, err := e.executeAndAudit(integrations.AuditEvent{
		Provider: provider,
		Account:  account,
		Action:   action,
		Target:   resource,
	}, operation)
	if err != nil {
		return "", false, err
	}
	return output, false, nil
}

// runDesktopConfirmed wraps an operation so it executes inside the pending
// confirmation flow used by AI tools.
func (e *Engine) runDesktopConfirmed(
	input, provider, account, action, resource, prompt string,
	operation func() (string, error),
) (string, error) {
	if operation == nil {
		return "", errors.New("cannot queue an incomplete desktop action")
	}
	return e.runDesktopConfirmedContext(input, provider, account, action, resource, prompt, func(context.Context) (string, error) {
		return operation()
	})
}

func (e *Engine) runDesktopConfirmedContext(
	input, provider, account, action, resource, prompt string,
	operation func(context.Context) (string, error),
) (string, error) {
	return e.runDesktopConfirmedWithParentContext(context.Background(), input, provider, account, action, resource, prompt, operation)
}

func (e *Engine) runDesktopConfirmedWithParentContext(
	parent context.Context,
	input, provider, account, action, resource, prompt string,
	operation func(context.Context) (string, error),
) (string, error) {
	if input == "" || operation == nil {
		return "", errors.New("cannot queue an incomplete desktop action")
	}
	stopped, err := e.integrations.EmergencyStopped()
	if err != nil {
		return "", err
	}
	if stopped {
		return "", e.recordProviderActionFailure(provider, account, action, resource,
			errors.New("communication emergency stop is active"), "denied")
	}
	decision, err := e.integrations.PermissionFor(provider, account, action, resource)
	if err != nil {
		return "", err
	}
	if decision == integrations.Deny {
		return "", e.recordProviderActionFailure(provider, account, action, resource,
			fmt.Errorf("%s is denied by the saved %s permission policy", action, provider), "denied")
	}
	return "", e.queueConfirmationContext(parent, input, prompt, func(actionCtx context.Context) (string, error) {
		stopped, checkErr := e.integrations.EmergencyStopped()
		if checkErr != nil {
			return "", checkErr
		}
		if stopped {
			return "", e.recordProviderActionFailure(provider, account, action, resource,
				errors.New("communication emergency stop is active"), "denied")
		}
		currentDecision, checkErr := e.integrations.PermissionFor(provider, account, action, resource)
		if checkErr != nil {
			return "", checkErr
		}
		if currentDecision == integrations.Deny {
			return "", e.recordProviderActionFailure(provider, account, action, resource,
				fmt.Errorf("%s is denied by the saved %s permission policy", action, provider), "denied")
		}
		return e.executeAndAudit(integrations.AuditEvent{
			Provider: provider,
			Account:  account,
			Action:   action,
			Target:   resource,
		}, func() (string, error) { return operation(actionCtx) })
	})
}

func (e *Engine) executeDesktopRead(
	provider, account, action, resource string,
	operation func() (string, error),
) (string, error) {
	output, needsConfirmation, err := e.authorizeDesktopAction(provider, account, action, resource, "", operation)
	if err != nil {
		return "", err
	}
	if needsConfirmation {
		return "", errors.New("reading desktop messages requires confirmation; approve the saved integration permission or retry")
	}
	return output, nil
}

func clampLimit(value string, fallback, max int) int {
	limit := fallback
	if strings.TrimSpace(value) != "" {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			limit = parsed
		}
	}
	if limit < 1 {
		limit = fallback
	}
	if limit > max {
		limit = max
	}
	return limit
}

func formatDesktopMessages(messages []desktop.Message) string {
	if len(messages) == 0 {
		return "No visible messages were found."
	}
	var output strings.Builder
	for _, message := range messages {
		sender := message.Sender
		if sender == "" {
			if message.Outgoing {
				sender = "You"
			} else {
				sender = "Them"
			}
		}
		fmt.Fprintf(&output, "%s: %s\n", sender, strings.TrimSpace(message.Body))
	}
	return strings.TrimRight(output.String(), "\n")
}

// ---------- command handlers ----------

func (e *Engine) whatsappCommand(fields []string, confirmed bool, input string) (Result, error) {
	client, err := e.desktopAvailable(desktop.WhatsApp)
	if err != nil {
		return Result{}, err
	}
	provider := integrations.WhatsAppDesktop
	ctx := context.Background()
	if len(fields) < 2 {
		output, _, err := e.authorizeDesktopAction(provider, "default", "open_app", "*", "", func() (string, error) {
			return e.openWhatsAppDesktopInput(ctx, input, client)
		})
		return Result{Output: output}, err
	}
	action := strings.ToLower(fields[1])
	switch action {
	case "open", "kholo", "kolo", "chalu":
		if len(fields) > 3 {
			return Result{}, errors.New("usage: whatsapp open")
		}
		output, _, err := e.authorizeDesktopAction(provider, "default", "open_app", "*", "", func() (string, error) {
			return e.openWhatsAppDesktopInput(ctx, input, client)
		})
		return Result{Output: output}, err
	case "status":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: whatsapp status")
		}
		status, err := client.Status(ctx, desktop.WhatsApp)
		if err != nil {
			return Result{}, err
		}
		if !status.Installed {
			return Result{Output: "WhatsApp Desktop does not appear to be installed."}, nil
		}
		return Result{Output: desktopStatusText("WhatsApp Desktop", status)}, nil
	case "search":
		if len(fields) < 3 {
			return Result{}, errors.New("usage: whatsapp search <contact>")
		}
		contact := strings.Join(fields[2:], " ")
		output, err := e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			selection, err := client.WhatsAppOpenChat(ctx, contact)
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", selection.Matched, selection.Matched)
			}
			return "Opened and verified WhatsApp chat with " + selection.Matched + ".", nil
		})
		return Result{Output: output}, err
	case "read":
		limit := 20
		if len(fields) > 2 {
			limit = clampLimit(fields[2], 20, 100)
		}
		var messages []desktop.Message
		output, err := e.executeDesktopRead(provider, "default", "read_messages", "*", func() (string, error) {
			var err error
			contact := ""
			if e.desktopCtx != nil {
				contact = e.desktopCtx.ContextSnapshot().LastContact
			}
			conversation, readErr := client.WhatsAppReadConversation(ctx, contact, limit)
			err = readErr
			if err != nil {
				return "", err
			}
			messages = conversation.Messages
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", conversation.Conversation, conversation.Conversation)
			}
			return formatDesktopMessages(messages), nil
		})
		return Result{Output: output, Data: messagesData(messages)}, err
	case "send":
		if len(fields) < 4 {
			return Result{}, errors.New("usage: whatsapp send <contact> <message>")
		}
		contact := fields[2]
		body := strings.Join(fields[3:], " ")
		prompt := fmt.Sprintf("Send this WhatsApp message to %s?\n\n%s", contact, body)
		return e.confirmedDesktopSend(confirmed, provider, "send_message", contact, prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "send_message", Target: contact,
			}, func() (string, error) {
				if err := client.WhatsAppSend(ctx, contact, body); err != nil {
					return "", err
				}
				if e.desktopCtx != nil {
					e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
					e.desktopCtx.RecordContact(contact, body)
				}
				return "Sent and verified WhatsApp message to " + contact + ".", nil
			})
		})
	case "reply":
		if len(fields) < 3 {
			return Result{}, errors.New("usage: whatsapp reply <message>")
		}
		body := strings.Join(fields[2:], " ")
		contact := ""
		if e.desktopCtx != nil {
			contact = e.desktopCtx.ContextSnapshot().LastContact
		}
		if contact == "" {
			return Result{}, errors.New("no WhatsApp conversation is selected; search a contact first")
		}
		prompt := fmt.Sprintf("Send this WhatsApp reply to %s?\n\n%s", contact, body)
		return e.confirmedDesktopSend(confirmed, provider, "reply_message", contact, prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "reply_message", Target: contact,
			}, func() (string, error) {
				if err := client.WhatsAppReplyTo(ctx, contact, body); err != nil {
					return "", err
				}
				if e.desktopCtx != nil {
					e.desktopCtx.RecordContact(contact, body)
				}
				return "Sent WhatsApp reply.", nil
			})
		})
	case "sendfile":
		if len(fields) < 4 {
			return Result{}, errors.New("usage: whatsapp sendfile <contact> <path>")
		}
		contact := fields[2]
		path := strings.Join(fields[3:], " ")
		resolved, err := filepath.Abs(path)
		if err != nil {
			return Result{}, fmt.Errorf("resolve file path: %w", err)
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			return Result{}, errors.New("sendfile requires an existing file path")
		}
		prompt := fmt.Sprintf("Send file %s to %s on WhatsApp?", resolved, contact)
		return e.confirmedDesktopSend(confirmed, provider, "send_file", contact, prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "send_file", Target: contact,
			}, func() (string, error) {
				if err := client.WhatsAppSendFile(ctx, contact, resolved); err != nil {
					return "", err
				}
				return "Sent " + resolved + " to " + contact + " on WhatsApp.", nil
			})
		})
	case "call":
		if len(fields) > 3 {
			return Result{}, errors.New("usage: whatsapp call [contact] [video]")
		}
		contact := ""
		video := false
		for _, arg := range fields[2:] {
			if strings.EqualFold(arg, "video") {
				video = true
			} else if contact == "" {
				contact = arg
			} else {
				return Result{}, errors.New("usage: whatsapp call [contact] [video]")
			}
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
		return e.confirmedDesktopSend(confirmed, provider, "start_call", target, prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "start_call", Target: target,
			}, func() (string, error) {
				if err := client.WhatsAppCall(ctx, contact, video); err != nil {
					return "", err
				}
				return "Started " + kind + " WhatsApp call" + withContact(contact) + ".", nil
			})
		})
	case "notifications":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: whatsapp notifications")
		}
		return e.desktopNotifications(ctx, client, desktop.WhatsApp)
	default:
		return Result{}, fmt.Errorf("unknown whatsapp action %q; type help for commands", action)
	}
}

func (e *Engine) outlookCommand(fields []string, confirmed bool) (Result, error) {
	client, err := e.desktopAvailable(desktop.Outlook)
	if err != nil {
		return Result{}, err
	}
	provider := integrations.Outlook
	ctx := context.Background()
	if len(fields) < 2 {
		return Result{}, errors.New("usage: outlook <open|status|unread|read|search|compose|reply|notifications> ...")
	}
	action := strings.ToLower(fields[1])
	switch action {
	case "open":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: outlook open")
		}
		output, _, err := e.authorizeDesktopAction(provider, "default", "open_app", "*", "", func() (string, error) {
			if err := client.Open(ctx, desktop.Outlook); err != nil {
				return "", err
			}
			return "Opening Outlook.", nil
		})
		return Result{Output: output}, err
	case "status":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: outlook status")
		}
		status, err := client.Status(ctx, desktop.Outlook)
		if err != nil {
			return Result{}, err
		}
		if !status.Installed {
			return Result{Output: "Microsoft Outlook does not appear to be installed."}, nil
		}
		return Result{Output: desktopStatusText("Outlook", status)}, nil
	case "unread":
		if len(fields) > 3 {
			return Result{}, errors.New("usage: outlook unread [limit]")
		}
		limit := 20
		if len(fields) == 3 {
			limit = clampLimit(fields[2], 20, 50)
		}
		return e.outlookRead(ctx, provider, "unread:yes", limit, "unread messages")
	case "read":
		if len(fields) > 3 {
			return Result{}, errors.New("usage: outlook read [limit]")
		}
		limit := 20
		if len(fields) == 3 {
			limit = clampLimit(fields[2], 20, 50)
		}
		return e.outlookRead(ctx, provider, "", limit, "inbox messages")
	case "search":
		if len(fields) < 3 {
			return Result{}, errors.New("usage: outlook search <query>")
		}
		query := strings.Join(fields[2:], " ")
		return e.outlookRead(ctx, provider, query, 20, "search results for "+query)
	case "compose":
		if len(fields) < 5 {
			return Result{}, errors.New("usage: outlook compose <to> <subject> <body>")
		}
		to := fields[2]
		subject := fields[3]
		body := strings.Join(fields[4:], " ")
		prompt := fmt.Sprintf("Send this Outlook email to %s with subject %q?\n\n%s", to, subject, body)
		return e.confirmedDesktopSend(confirmed, provider, "send_message", to, prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "send_message", Target: to,
			}, func() (string, error) {
				if err := client.OutlookCompose(ctx, to, subject, body); err != nil {
					return "", err
				}
				return "Sent Outlook email to " + to + ".", nil
			})
		})
	case "reply":
		if len(fields) < 3 {
			return Result{}, errors.New("usage: outlook reply <body>")
		}
		body := strings.Join(fields[2:], " ")
		prompt := "Send this Outlook reply to the selected message?\n\n" + body
		return e.confirmedDesktopSend(confirmed, provider, "reply_message", "selected-message", prompt, func() (string, error) {
			return e.executeAndAudit(integrations.AuditEvent{
				Provider: provider, Account: "default", Action: "reply_message", Target: "selected-message",
			}, func() (string, error) {
				if err := client.OutlookReply(ctx, body); err != nil {
					return "", err
				}
				return "Sent Outlook reply.", nil
			})
		})
	case "notifications":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: outlook notifications")
		}
		return e.desktopNotifications(ctx, client, desktop.Outlook)
	default:
		return Result{}, fmt.Errorf("unknown outlook action %q; type help for commands", action)
	}
}

func (e *Engine) outlookRead(ctx context.Context, provider, query string, limit int, label string) (Result, error) {
	var messages []desktop.Message
	output, err := e.executeDesktopRead(provider, "default", "read_messages", "*", func() (string, error) {
		var err error
		if query == "" {
			messages, err = e.desktop.OutlookRead(ctx, limit)
		} else {
			messages, err = e.desktop.OutlookSearch(ctx, query, limit)
		}
		if err != nil {
			return "", err
		}
		return formatDesktopMessages(messages), nil
	})
	if err != nil {
		return Result{}, err
	}
	if output == "No visible messages were found." {
		return Result{Output: fmt.Sprintf("No %s found.", label)}, nil
	}
	return Result{Output: output, Data: messagesData(messages)}, nil
}

func (e *Engine) confirmedDesktopSend(confirmed bool, provider, action, target, prompt string, operation func() (string, error)) (Result, error) {
	stopped, err := e.integrations.EmergencyStopped()
	if err != nil {
		return Result{}, err
	}
	if stopped {
		return Result{}, e.recordProviderActionFailure(provider, "default", action, target,
			errors.New("communication emergency stop is active"), "denied")
	}
	decision, err := e.integrations.PermissionFor(provider, "default", action, target)
	if err != nil {
		return Result{}, err
	}
	if decision == integrations.Deny {
		return Result{}, e.recordProviderActionFailure(provider, "default", action, target,
			fmt.Errorf("%s is denied by the saved %s permission policy", action, provider), "denied")
	}
	if !confirmed {
		return Result{Confirmation: prompt}, nil
	}
	output, err := operation()
	if err != nil {
		return Result{}, err
	}
	return Result{Output: output}, nil
}

func desktopStatusText(name string, status desktop.Status) string {
	if !status.Running {
		if !status.Installed {
			return name + " is not installed."
		}
		return name + " is installed but not running."
	}
	if status.State == "authentication_required" {
		return name + " is open and needs manual authentication before automation can continue."
	}
	if status.State == "hidden_or_not_visible" {
		if status.Note != "" {
			return name + " is running, but " + status.Note
		}
		return name + " is running, but its window is not visible."
	}
	if status.State == "accessibility_unavailable" {
		return name + " is visible, but its contact search is not exposed through UI Automation."
	}
	if status.State == "web_detected" {
		return "WhatsApp Web is visible. LISA has not switched adapters or changed the selected account."
	}
	if status.Visible {
		if status.State == "ready" || status.Ready {
			return name + " is ready" + windowSuffix(status.Window) + "."
		}
		if status.State != "" {
			return name + " is visible but not ready (" + status.State + ")."
		}
		return name + " is running" + windowSuffix(status.Window) + "."
	}
	if status.Note != "" {
		return name + " is running, but " + status.Note
	}
	return name + " is running but its window is hidden."
}

func windowSuffix(name string) string {
	if name == "" {
		return ""
	}
	return " (" + name + ")"
}

func withContact(contact string) string {
	if contact == "" {
		return ""
	}
	return " with " + contact
}

func messagesData(messages []desktop.Message) any {
	if len(messages) == 0 {
		return nil
	}
	return messages
}

func (e *Engine) desktopNotifications(ctx context.Context, client *desktop.Client, app desktop.App) (Result, error) {
	var notifications []desktop.Notification
	output, err := e.executeDesktopRead(e.desktopProvider(app), "default", "read_notifications", "*", func() (string, error) {
		var err error
		if app == desktop.WhatsApp {
			notifications, err = client.WhatsAppNotifications(ctx)
		} else {
			notifications, err = client.OutlookNotifications(ctx)
		}
		if err != nil {
			return "", err
		}
		if len(notifications) == 0 {
			return "No unread desktop notifications found.", nil
		}
		var builder strings.Builder
		for _, n := range notifications {
			fmt.Fprintf(&builder, "%s: %s", n.Title, n.Body)
			if n.Unread > 0 {
				fmt.Fprintf(&builder, " (%d unread)", n.Unread)
			}
			builder.WriteString("\n")
		}
		return strings.TrimRight(builder.String(), "\n"), nil
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Output: output, Data: notifications}, nil
}

// ---------- announcement watcher ----------

func (e *Engine) pushAnnouncements(items []desktop.Notification) {
	e.desktopStateMu.Lock()
	defer e.desktopStateMu.Unlock()
	if e.desktopState == nil {
		e.desktopState = &desktopState{seen: map[string]time.Time{}}
	}
	state := e.desktopState
	now := time.Now()
	for key, seenAt := range state.seen {
		if now.Sub(seenAt) > 24*time.Hour {
			delete(state.seen, key)
		}
	}
	for _, item := range items {
		key := fmt.Sprintf("%s|%s|%s|%s", item.App, item.Contact, item.Title, item.Body)
		if _, exists := state.seen[key]; exists {
			continue
		}
		state.seen[key] = now
		state.announcements = append(state.announcements, item)
	}
	if len(state.announcements) > maxPendingAnnouncements {
		state.announcements = state.announcements[len(state.announcements)-maxPendingAnnouncements:]
	}
}

func (e *Engine) drainAnnouncements() []desktop.Notification {
	e.desktopStateMu.Lock()
	defer e.desktopStateMu.Unlock()
	if e.desktopState == nil || len(e.desktopState.announcements) == 0 {
		return nil
	}
	items := e.desktopState.announcements
	e.desktopState.announcements = nil
	return items
}

func (e *Engine) notificationsCommand() Result {
	items := e.drainAnnouncements()
	if len(items) == 0 {
		return Result{Output: "No new desktop notifications."}
	}
	var output strings.Builder
	for _, item := range items {
		where := item.Contact
		if where == "" {
			where = item.App
		}
		fmt.Fprintf(&output, "%s: %s", item.App, where)
		if item.Body != "" {
			fmt.Fprintf(&output, " — %s", item.Body)
		}
		output.WriteString("\n")
	}
	return Result{Output: strings.TrimRight(output.String(), "\n"), Data: items}
}

func (e *Engine) pollDesktopNotifications(ctx context.Context) {
	if e.desktop == nil || !e.desktop.Available() {
		return
	}
	stopped, err := e.integrations.EmergencyStopped()
	if err != nil || stopped {
		return
	}
	var found []desktop.Notification
	pollCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if items, err := e.desktop.WhatsAppNotifications(pollCtx); err == nil {
		found = append(found, items...)
	}
	if items, err := e.desktop.OutlookNotifications(pollCtx); err == nil {
		found = append(found, items...)
	}
	if len(found) > 0 {
		e.pushAnnouncements(found)
	}
}

func (e *Engine) startDesktopWatcher(done <-chan struct{}) {
	if e.desktop == nil || !e.desktop.Available() {
		return
	}
	go func() {
		// Let the apps finish launching before the first poll.
		select {
		case <-time.After(15 * time.Second):
		case <-done:
			return
		}
		ticker := time.NewTicker(desktopPollInterval)
		defer ticker.Stop()
		for {
			e.pollDesktopNotifications(context.Background())
			select {
			case <-ticker.C:
			case <-done:
				return
			}
		}
	}()
}
