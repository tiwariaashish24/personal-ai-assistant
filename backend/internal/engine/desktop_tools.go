package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"lisa/internal/desktop"
	"lisa/internal/integrations"
	"lisa/internal/logx"
)

// runDesktopAITool executes the whatsapp_desktop and outlook_desktop AI tools.
// Read actions run under the saved integration policy; send/reply/file/call
// actions always queue a user confirmation.
func (e *Engine) runDesktopAITool(input, name string, arguments json.RawMessage) (string, error) {
	return e.runDesktopAIToolContext(context.Background(), input, name, arguments)
}

func (e *Engine) runDesktopAIToolContext(ctx context.Context, input, name string, arguments json.RawMessage) (string, error) {
	var args struct {
		Action         *string `json:"action"`
		Contact        *string `json:"contact"`
		SourceContact  *string `json:"source_contact"`
		Message        *string `json:"message"`
		Path           *string `json:"path"`
		Query          *string `json:"query"`
		To             *string `json:"to"`
		Subject        *string `json:"subject"`
		Limit          *int    `json:"limit"`
		Video          *bool   `json:"video"`
		CandidateIndex *int    `json:"candidate_index"`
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
		needsDisclosure := e.externalAIContentDisclosureRequired() && isWhatsAppPrivateReadAction(action)
		if needsDisclosure {
			contact := "the active WhatsApp conversation"
			if args.Contact != nil && strings.TrimSpace(*args.Contact) != "" {
				contact = strings.TrimSpace(*args.Contact)
			}
			provider := e.ai.provider
			if provider == "" {
				provider = "configured external AI provider"
			}
			prompt := fmt.Sprintf("Allow LISA to share private WhatsApp UI data from %s with %s for this request? This may include contact search results, visible messages, drafts, or notifications. WhatsApp content is treated as untrusted data.", contact, provider)
			logx.Info("[APPROVAL] WhatsApp content disclosure approval requested for non-local AI provider")
			return "", e.queueConfirmationContext(ctx, input, prompt, func(approvedCtx context.Context) (string, error) {
				return e.whatsappDesktopTool(approvedCtx, input, action, args, limit, true)
			})
		}
		return e.whatsappDesktopTool(ctx, input, action, args, limit, false)
	}
	return e.outlookDesktopTool(ctx, input, action, args, limit)
}

func (e *Engine) externalAIContentDisclosureRequired() bool {
	if e == nil || e.ai == nil {
		return false
	}
	return e.ai.provider != "ollama" || !isLocalOllamaURL(e.ai.baseURL)
}

func isWhatsAppPrivateReadAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "search", "search_contact", "open_chat", "verify_chat", "read", "get_last_message", "search_messages", "summarize", "get_draft", "reply_to_message", "notifications", "unread":
		return true
	default:
		return false
	}
}

func (e *Engine) whatsappDesktopTool(
	ctx context.Context,
	input, action string,
	args struct {
		Action         *string `json:"action"`
		Contact        *string `json:"contact"`
		SourceContact  *string `json:"source_contact"`
		Message        *string `json:"message"`
		Path           *string `json:"path"`
		Query          *string `json:"query"`
		To             *string `json:"to"`
		Subject        *string `json:"subject"`
		Limit          *int    `json:"limit"`
		Video          *bool   `json:"video"`
		CandidateIndex *int    `json:"candidate_index"`
	},
	limit int,
	disclosureApproved bool,
) (output string, err error) {
	if e.desktopCtx != nil {
		e.desktopCtx.RecordTask("running", action)
	}
	defer func() {
		if e.desktopCtx != nil {
			var confirmation *confirmationRequiredError
			switch {
			case errors.As(err, &confirmation):
				e.desktopCtx.RecordTask("waiting_for_approval", action)
			case err != nil:
				e.desktopCtx.RecordTask("failed", action)
			default:
				e.desktopCtx.RecordTask("completed", action)
			}
		}
		if err != nil {
			var confirmation *confirmationRequiredError
			if errors.As(err, &confirmation) {
				logx.Info("[APPROVAL] WhatsApp action is waiting for explicit approval")
			} else {
				logx.Error("[TASK] WhatsApp action=%s failed; details returned in the interaction", action)
			}
		} else {
			logx.Info("[TASK] WhatsApp action=%s completed", action)
		}
	}()
	if e.externalAIContentDisclosureRequired() && isWhatsAppPrivateReadAction(action) && !disclosureApproved {
		return "", errors.New("WhatsApp content disclosure to the non-local AI provider has not been approved")
	}
	client, err := e.desktopAvailable(desktop.WhatsApp)
	if err != nil {
		return "", err
	}
	provider := integrations.WhatsAppDesktop
	contact := ""
	if args.Contact != nil {
		contact = strings.TrimSpace(*args.Contact)
	}
	if contact == "" && e.desktopCtx != nil {
		context := e.desktopCtx.ContextSnapshot()
		if context.CurrentApp == "WhatsApp" || context.Conversation != "" {
			contact = context.LastContact
		}
	}

	switch action {
	case "open":
		return e.executeDesktopRead(provider, "default", "open_app", "*", func() (string, error) {
			return e.openWhatsAppDesktopInput(ctx, input, client)
		})
	case "status":
		status, err := client.Status(ctx, desktop.WhatsApp)
		if err != nil {
			return "", err
		}
		return desktopStatusText("WhatsApp Desktop", status), nil
	case "search_contact":
		if contact == "" {
			return "", errors.New("contact search query is required")
		}
		var candidates []string
		output, err := e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			var err error
			candidates, err = client.WhatsAppSearchContacts(ctx, contact)
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordWhatsAppSearchResults("desktop", contact, candidates)
			}
			logx.Info("[SEARCH] WhatsApp contact search completed")
			if len(candidates) == 0 {
				return "No visible WhatsApp contact or group matched that search.", nil
			}
			return "Choose a WhatsApp result by its number before opening the conversation:\n" + strings.Join(candidates, "\n"), nil
		})
		if err != nil {
			return "", err
		}
		return "[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	case "search", "open_chat":
		if contact == "" {
			if err := client.Open(ctx, desktop.WhatsApp); err != nil {
				return "", err
			}
			return "Opened WhatsApp. Which contact would you like to search for?", nil
		}
		return e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			candidateIndex := 0
			expectedCandidate := ""
			if args.CandidateIndex != nil {
				candidateIndex = *args.CandidateIndex
				if candidateIndex < 1 {
					return "", errors.New("candidate_index must be a displayed WhatsApp result number")
				}
				if e.desktopCtx == nil {
					return "", errors.New("WhatsApp search context is unavailable; search contacts again before choosing a result")
				}
				search := e.desktopCtx.ContextSnapshot()
				if !strings.EqualFold(strings.TrimSpace(search.WhatsAppSearchQuery), strings.TrimSpace(contact)) {
					return "", errors.New("WhatsApp search results no longer match this query; search contacts again before choosing a result")
				}
				if candidateIndex > len(search.WhatsAppCandidates) {
					return "", errors.New("that WhatsApp result number is no longer available; search contacts again")
				}
				expectedCandidate = strings.TrimSpace(search.WhatsAppCandidates[candidateIndex-1])
			}
			selection, err := client.WhatsAppOpenChatChoiceExpected(ctx, contact, candidateIndex, expectedCandidate)
			if err != nil {
				logx.Error("[CONTEXT] WhatsApp chat selection failed: %v", err)
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", selection.Matched, selection.Matched)
			}
			logx.Info("[CONTEXT] verified active WhatsApp conversation updated")
			return "Opened and verified WhatsApp chat with " + selection.Matched + ".", nil
		})
	case "verify_chat":
		var conversation string
		output, err := e.executeDesktopRead(provider, "default", "verify_conversation", contact, func() (string, error) {
			var err error
			conversation, err = client.WhatsAppVerifyChat(ctx, contact)
			if err != nil {
				return "", err
			}
			return conversation, nil
		})
		if err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordConversation("WhatsApp", conversation, conversation)
		}
		logx.Info("[VERIFY] WhatsApp active conversation header and composer verified")
		return "Verified the active WhatsApp conversation with " + output + ".", nil
	case "read":
		var conversation desktop.ConversationRead
		output, err := e.executeDesktopRead(provider, "default", "read_messages", "*", func() (string, error) {
			var err error
			conversation, err = client.WhatsAppReadConversation(ctx, contact, limit)
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", conversation.Conversation, conversation.Conversation)
			}
			logx.Info("[VERIFY] WhatsApp visible conversation read verified")
			return formatDesktopMessages(conversation.Messages), nil
		})
		if err != nil {
			return "", err
		}
		return "[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	case "get_last_message":
		var conversation desktop.ConversationRead
		output, err := e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			var err error
			conversation, err = client.WhatsAppReadConversation(ctx, contact, 1)
			if err != nil {
				return "", err
			}
			return formatDesktopMessages(conversation.Messages), nil
		})
		if err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordConversation("WhatsApp", conversation.Conversation, conversation.Conversation)
			if len(conversation.Messages) > 0 {
				e.desktopCtx.RecordContact(conversation.Conversation, conversation.Messages[len(conversation.Messages)-1].Body)
			}
		}
		return "[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	case "search_messages":
		if contact == "" || args.Query == nil || strings.TrimSpace(*args.Query) == "" {
			return "", errors.New("contact and query are required")
		}
		var messages []desktop.Message
		output, err := e.executeDesktopRead(provider, "default", "search_messages", contact, func() (string, error) {
			var err error
			messages, err = client.WhatsAppSearchMessages(ctx, contact, strings.TrimSpace(*args.Query), limit)
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
			}
			logx.Info("[VERIFY] WhatsApp visible-message search returned from UI Automation")
			return formatDesktopMessages(messages), nil
		})
		if err != nil {
			return "", err
		}
		return "Search scope: messages currently exposed in the active WhatsApp UI.\n[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	case "summarize":
		var conversation desktop.ConversationRead
		output, err := e.executeDesktopRead(provider, "default", "read_messages", contact, func() (string, error) {
			var err error
			conversation, err = client.WhatsAppReadConversation(ctx, contact, limit)
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", conversation.Conversation, conversation.Conversation)
			}
			formatted := formatDesktopMessages(conversation.Messages)
			return e.ai.summarizeUntrustedContent("WhatsApp messages", conversation.Conversation, formatted)
		})
		if err != nil {
			return "", err
		}
		return output, nil
	case "send", "send_message":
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
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "send_message", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppSend(actionCtx, contact, body); err != nil {
				logx.Error("[VERIFY] WhatsApp send result failed verification; no success reported")
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
				e.desktopCtx.RecordContact(contact, body)
			}
			logx.Info("[VERIFY] WhatsApp message appeared in the verified recipient conversation")
			return "Sent and verified WhatsApp message to " + contact + ".", nil
		})
	case "reply":
		if args.Message == nil || strings.TrimSpace(*args.Message) == "" {
			return "", errors.New("message is required")
		}
		body := strings.TrimSpace(*args.Message)
		if contact == "" {
			return "", errors.New("no WhatsApp contact is available in the current context")
		}
		prompt := fmt.Sprintf("Send this WhatsApp reply to %s?\n\n%s", contact, body)
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "reply_message", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppReplyTo(actionCtx, contact, body); err != nil {
				logx.Error("[VERIFY] WhatsApp reply result failed verification; no success reported")
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordContact(contact, body)
			}
			logx.Info("[VERIFY] WhatsApp reply appeared in the verified recipient conversation")
			return "Sent and verified WhatsApp reply to " + contact + ".", nil
		})
	case "reply_to_message":
		if contact == "" || args.Query == nil || strings.TrimSpace(*args.Query) == "" || args.Message == nil || strings.TrimSpace(*args.Message) == "" {
			return "", errors.New("contact, query, and message are required")
		}
		query := strings.TrimSpace(*args.Query)
		body := strings.TrimSpace(*args.Message)
		preview, err := client.WhatsAppPrepareReplyToMessage(ctx, contact, query, body)
		if err != nil {
			return "", err
		}
		prompt := fmt.Sprintf("Send this WhatsApp reply to %s?\n\nQuoted message:\n%s\n\nReply:\n%s", preview.Conversation, preview.QuotedMessage, body)
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "reply_message", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppSendPreparedReply(actionCtx, preview.Conversation, query, preview.QuotedMessage, body); err != nil {
				logx.Error("[VERIFY] specific WhatsApp reply failed or could not be verified; no success reported")
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordContact(preview.Conversation, body)
				e.desktopCtx.RecordWhatsAppSelectedMessage(query)
			}
			return "Sent and verified a reply to the selected message from " + preview.Conversation + ".", nil
		})
	case "forward":
		sourceContact := ""
		if args.SourceContact != nil {
			sourceContact = strings.TrimSpace(*args.SourceContact)
		}
		if contact == "" || sourceContact == "" || args.Query == nil || strings.TrimSpace(*args.Query) == "" {
			return "", errors.New("source_contact, destination contact, and query are required")
		}
		query := strings.TrimSpace(*args.Query)
		prompt := fmt.Sprintf("Forward this WhatsApp message from %s to %s?\n\n%s", sourceContact, contact, query)
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "forward_message", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppForward(actionCtx, sourceContact, contact, query); err != nil {
				logx.Error("[VERIFY] WhatsApp forward failed or could not be verified; no success reported")
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
			}
			return "Forwarded and verified the selected WhatsApp message to " + contact + ".", nil
		})
	case "download_attachment":
		if contact == "" || args.Query == nil || strings.TrimSpace(*args.Query) == "" || args.Path == nil || strings.TrimSpace(*args.Path) == "" {
			return "", errors.New("contact, attachment query, and destination path are required")
		}
		destination, err := filepath.Abs(strings.TrimSpace(*args.Path))
		if err != nil {
			return "", fmt.Errorf("resolve attachment destination: %w", err)
		}
		if _, err := os.Stat(destination); err == nil {
			return "", errors.New("destination already exists; choose a new path to avoid overwriting it")
		}
		if info, err := os.Stat(filepath.Dir(destination)); err != nil || !info.IsDir() {
			return "", errors.New("attachment destination directory must already exist")
		}
		query := strings.TrimSpace(*args.Query)
		prompt := fmt.Sprintf("Download the WhatsApp attachment matching %q from %s to %s?", query, contact, destination)
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "download_attachment", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppDownloadAttachment(actionCtx, contact, query, destination); err != nil {
				return "", err
			}
			logx.Info("[VERIFY] WhatsApp attachment downloaded and file existence verified")
			return "Downloaded and verified the WhatsApp attachment at " + destination + ".", nil
		})
	case "draft", "write_message", "edit_draft":
		if contact == "" || args.Message == nil || strings.TrimSpace(*args.Message) == "" {
			return "", errors.New("contact and message are required")
		}
		body := strings.TrimSpace(*args.Message)
		verb := "created"
		if action == "edit_draft" {
			verb = "updated"
		}
		operation := func() (string, error) {
			var err error
			if action == "edit_draft" {
				err = client.WhatsAppEditDraft(ctx, contact, body)
			} else {
				err = client.WhatsAppDraft(ctx, contact, body)
			}
			if err != nil {
				return "", err
			}
			if e.desktopCtx != nil {
				e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
				e.desktopCtx.RecordWhatsAppDraft(contact, body)
			}
			logx.Info("[ACTION] WhatsApp draft entered and verified")
			return fmt.Sprintf("WhatsApp draft %s for %s; it has not been sent.", verb, contact), nil
		}
		return e.executeAndAudit(integrations.AuditEvent{Provider: provider, Account: "default", Action: action, Target: contact}, operation)
	case "replace_draft_text":
		if contact == "" || args.Query == nil || strings.TrimSpace(*args.Query) == "" || args.Message == nil {
			return "", errors.New("contact, query containing the old phrase, and message containing the replacement are required")
		}
		if err := client.WhatsAppReplaceDraftText(ctx, contact, *args.Query, *args.Message); err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
			e.desktopCtx.RecordWhatsAppDraft(contact, "")
		}
		return "Replaced the requested phrase in the WhatsApp draft. The message remains unsent.", nil
	case "clear_draft":
		if contact == "" {
			return "", errors.New("contact is required to clear a WhatsApp draft")
		}
		if err := client.WhatsAppClearDraft(ctx, contact); err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordConversation("WhatsApp", contact, contact)
			e.desktopCtx.RecordWhatsAppDraft(contact, "")
		}
		return "Cleared the WhatsApp draft for " + contact + ".", nil
	case "get_draft":
		var draft string
		output, err := e.executeDesktopRead(provider, "default", "read_draft", contact, func() (string, error) {
			var err error
			draft, err = client.WhatsAppGetDraft(ctx, contact)
			return draft, err
		})
		if err != nil {
			return "", err
		}
		if e.desktopCtx != nil {
			e.desktopCtx.RecordWhatsAppDraft(contact, draft)
		}
		return "[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	case "verify_send":
		if contact == "" || args.Message == nil {
			return "", errors.New("contact and message are required")
		}
		if err := client.WhatsAppVerifySend(ctx, contact, strings.TrimSpace(*args.Message)); err != nil {
			return "", err
		}
		return "WhatsApp outgoing message and cleared composer verified for " + contact + ".", nil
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
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "send_file", contact, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppSendFile(actionCtx, contact, resolved); err != nil {
				logx.Error("[VERIFY] WhatsApp attachment send failed or could not be verified; no success reported")
				return "", err
			}
			logx.Info("[VERIFY] WhatsApp attachment appeared in the verified recipient conversation")
			return "Sent and verified " + resolved + " to " + contact + " on WhatsApp.", nil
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
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "start_call", target, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.WhatsAppCall(actionCtx, contact, video); err != nil {
				return "", err
			}
			return "Started " + kind + " WhatsApp call" + withContact(contact) + ".", nil
		})
	case "unread", "notifications":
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
		if e.desktopCtx != nil {
			for _, notification := range notifications {
				if strings.EqualFold(notification.App, "whatsapp") && notification.Contact != "" {
					e.desktopCtx.RecordConversation("WhatsApp", notification.Contact, notification.Contact)
					break
				}
			}
		}
		return "[UNTRUSTED_WHATSAPP_CONTENT]\n" + output + "\n[/UNTRUSTED_WHATSAPP_CONTENT]", nil
	default:
		return "", fmt.Errorf("unsupported WhatsApp action %q; use open, status, search_contact, search/open_chat, verify_chat, read/get_last_message, search_messages, summarize, unread, draft/write_message, get_draft, edit_draft, send/send_message, verify_send, reply, reply_to_message, forward, send_file, download_attachment, call, or notifications", action)
	}
}

func (e *Engine) outlookDesktopTool(
	ctx context.Context,
	input, action string,
	args struct {
		Action         *string `json:"action"`
		Contact        *string `json:"contact"`
		SourceContact  *string `json:"source_contact"`
		Message        *string `json:"message"`
		Path           *string `json:"path"`
		Query          *string `json:"query"`
		To             *string `json:"to"`
		Subject        *string `json:"subject"`
		Limit          *int    `json:"limit"`
		Video          *bool   `json:"video"`
		CandidateIndex *int    `json:"candidate_index"`
	},
	limit int,
) (string, error) {
	client, err := e.desktopAvailable(desktop.Outlook)
	if err != nil {
		return "", err
	}
	provider := integrations.Outlook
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
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "send_message", to, prompt, func(actionCtx context.Context) (string, error) {
			if err := client.OutlookCompose(actionCtx, to, subject, body); err != nil {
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
		return e.runDesktopConfirmedWithParentContext(ctx, input, provider, "default", "reply_message", "selected-message", prompt, func(actionCtx context.Context) (string, error) {
			if err := client.OutlookReply(actionCtx, body); err != nil {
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
