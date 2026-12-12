// Package desktop controls installed Windows desktop apps (WhatsApp Desktop,
// Outlook) through UI Automation via a PowerShell helper. It is best-effort:
// Electron apps expose a limited accessibility tree, so every call returns
// structured errors the engine can surface to the user.
package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed scripts/uia.ps1
var uiaScript string

type App string

const (
	WhatsApp App = "whatsapp"
	Outlook  App = "outlook"
	Generic  App = "generic"
	System   App = "system"
)

type Status struct {
	Installed     bool   `json:"installed"`
	Running       bool   `json:"running"`
	Visible       bool   `json:"visible"`
	Ready         bool   `json:"ready"`
	Authenticated *bool  `json:"authenticated,omitempty"`
	State         string `json:"state,omitempty"`
	Adapter       string `json:"adapter,omitempty"`
	Window        string `json:"window,omitempty"`
	Note          string `json:"note,omitempty"`
}

type Message struct {
	Sender    string `json:"sender,omitempty"`
	Body      string `json:"body"`
	MessageID string `json:"messageId,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
	Outgoing  bool   `json:"outgoing,omitempty"`
}

type ChatSelection struct {
	Chat       string   `json:"chat,omitempty"`
	Matched    string   `json:"matched,omitempty"`
	Verified   bool     `json:"verified"`
	Candidates []string `json:"candidates,omitempty"`
}

type ConversationRead struct {
	Conversation string    `json:"conversation,omitempty"`
	Verified     bool      `json:"verified"`
	Messages     []Message `json:"messages"`
}

type WhatsAppReplyPreview struct {
	Conversation  string `json:"conversation"`
	QuotedMessage string `json:"quotedMessage"`
}

type Notification struct {
	App     string `json:"app"`
	Contact string `json:"contact,omitempty"`
	Title   string `json:"title"`
	Body    string `json:"body,omitempty"`
	Unread  int    `json:"unread,omitempty"`
}

// Runner executes one UI Automation action and returns the decoded JSON
// payload produced by the helper script.
type Runner interface {
	Run(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error)
}

type Client struct {
	runner Runner
}

var ErrUIActionOutcomeUnknown = errors.New("UI action may have been dispatched; inspect the target before retrying")

func NewClient() *Client {
	return &Client{runner: &powershellRunner{}}
}

// NewClientWithRunner builds a client around a custom runner (tests).
func NewClientWithRunner(runner Runner) *Client {
	return &Client{runner: runner}
}

func (c *Client) Available() bool {
	return runtime.GOOS == "windows" && c != nil && c.runner != nil
}

func (c *Client) call(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	if c == nil || c.runner == nil {
		return nil, errors.New("desktop automation is only available on Windows")
	}
	if runtime.GOOS != "windows" {
		return nil, errors.New("desktop automation is only available on Windows")
	}
	if app != WhatsApp && app != Outlook && app != Generic && app != System {
		return nil, fmt.Errorf("unsupported desktop app %q", app)
	}
	if strings.TrimSpace(action) == "" {
		return nil, errors.New("desktop action is required")
	}
	if params == nil {
		params = map[string]any{}
	}
	result, err := c.runner.Run(ctx, app, action, params)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("desktop automation returned no result")
	}
	if ok, _ := result["ok"].(bool); !ok {
		message, _ := result["error"].(string)
		if message == "" {
			message = "desktop automation action failed"
		}
		const unknownOutcomePrefix = "UIA_ACTION_OUTCOME_UNKNOWN:"
		if strings.HasPrefix(message, unknownOutcomePrefix) {
			return nil, fmt.Errorf("%w: %s", ErrUIActionOutcomeUnknown, strings.TrimSpace(strings.TrimPrefix(message, unknownOutcomePrefix)))
		}
		return nil, errors.New(message)
	}
	return result, nil
}

func decodeList[T any](result map[string]any, key string) ([]T, error) {
	raw, ok := result[key]
	if !ok || raw == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode %s result: %w", key, err)
	}
	var items []T
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, fmt.Errorf("decode %s result: %w", key, err)
	}
	return items, nil
}

func (c *Client) Status(ctx context.Context, app App) (Status, error) {
	result, err := c.call(ctx, app, "status", nil)
	if err != nil {
		return Status{}, err
	}
	status := Status{Installed: true}
	if installed, ok := result["installed"].(bool); ok {
		status.Installed = installed
	}
	status.Running, _ = result["running"].(bool)
	status.Visible, _ = result["visible"].(bool)
	status.Ready, _ = result["ready"].(bool)
	status.State, _ = result["state"].(string)
	status.Adapter, _ = result["adapter"].(string)
	if authenticated, ok := result["authenticated"].(bool); ok {
		status.Authenticated = &authenticated
	}
	status.Window, _ = result["window"].(string)
	status.Note, _ = result["note"].(string)
	return status, nil
}

func (c *Client) Open(ctx context.Context, app App) error {
	result, err := c.call(ctx, app, "open", nil)
	if err != nil {
		return err
	}
	if app == WhatsApp {
		if running, _ := result["running"].(bool); !running {
			message, _ := result["error"].(string)
			if message == "" {
				message = "application process or window could not be verified after launch"
			}
			return fmt.Errorf("could not verify %s launch: %s", app, message)
		}
		if visible, _ := result["visible"].(bool); !visible {
			return errors.New("WhatsApp process is running but no visible window is available; restore the app manually before interaction")
		}
	}
	return nil
}

func (c *Client) WhatsAppSearch(ctx context.Context, contact string) error {
	_, err := c.WhatsAppOpenChat(ctx, contact)
	return err
}

// WhatsAppSearchContacts searches the global WhatsApp chat/contact list and
// returns visible candidates without selecting or opening a conversation.
func (c *Client) WhatsAppSearchContacts(ctx context.Context, query string) ([]string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("WhatsApp contact search query is required")
	}
	result, err := c.call(ctx, WhatsApp, "search_contacts", map[string]any{"contact": query})
	if err != nil {
		return nil, err
	}
	return decodeList[string](result, "candidates")
}

func (c *Client) WhatsAppOpenChat(ctx context.Context, contact string) (ChatSelection, error) {
	return c.WhatsAppOpenChatChoice(ctx, contact, 0)
}

func (c *Client) WhatsAppOpenChatChoice(ctx context.Context, contact string, candidateIndex int) (ChatSelection, error) {
	return c.WhatsAppOpenChatChoiceExpected(ctx, contact, candidateIndex, "")
}

func (c *Client) WhatsAppOpenChatChoiceExpected(ctx context.Context, contact string, candidateIndex int, expectedCandidate string) (ChatSelection, error) {
	params := map[string]any{"contact": contact}
	if candidateIndex > 0 {
		params["candidateIndex"] = candidateIndex
	}
	if strings.TrimSpace(expectedCandidate) != "" {
		params["expectedCandidate"] = strings.TrimSpace(expectedCandidate)
	}
	result, err := c.call(ctx, WhatsApp, "search", params)
	if err != nil {
		return ChatSelection{}, err
	}
	selection := ChatSelection{Chat: contact}
	selection.Matched, _ = result["matched"].(string)
	selection.Verified, _ = result["verified"].(bool)
	selection.Candidates, _ = decodeList[string](result, "candidates")
	if !selection.Verified || selection.Matched == "" {
		reason, _ := result["reason"].(string)
		if reason == "" {
			reason = "the conversation header or message composer could not be verified"
		}
		if len(selection.Candidates) > 0 {
			return selection, fmt.Errorf("%s; ask the user to choose a WhatsApp result: %s", reason, strings.Join(selection.Candidates, "; "))
		}
		return selection, fmt.Errorf("could not open WhatsApp chat %q: %s", contact, reason)
	}
	return selection, nil
}

func (c *Client) WhatsAppVerifyChat(ctx context.Context, contact string) (string, error) {
	result, err := c.call(ctx, WhatsApp, "verify_chat", map[string]any{"contact": contact})
	if err != nil {
		return "", err
	}
	verified, _ := result["verified"].(bool)
	conversation, _ := result["conversation"].(string)
	if !verified || conversation == "" {
		return "", errors.New("WhatsApp active conversation header and composer were not verified")
	}
	return conversation, nil
}

func (c *Client) WhatsAppRead(ctx context.Context, limit int) ([]Message, error) {
	conversation, err := c.WhatsAppReadConversation(ctx, "", limit)
	if err != nil {
		return nil, err
	}
	return conversation.Messages, nil
}

func (c *Client) WhatsAppReadConversation(ctx context.Context, contact string, limit int) (ConversationRead, error) {
	result, err := c.call(ctx, WhatsApp, "read", map[string]any{"limit": limit, "contact": contact})
	if err != nil {
		return ConversationRead{}, err
	}
	conversation := ConversationRead{}
	conversation.Conversation, _ = result["conversation"].(string)
	conversation.Verified, _ = result["verified"].(bool)
	if !conversation.Verified || conversation.Conversation == "" {
		return conversation, errors.New("WhatsApp did not verify the active conversation")
	}
	conversation.Messages, err = decodeList[Message](result, "messages")
	if err != nil {
		return ConversationRead{}, err
	}
	return conversation, nil
}

func (c *Client) WhatsAppSend(ctx context.Context, contact, body string) error {
	params := map[string]any{"body": body, "contact": contact}
	result, err := c.call(ctx, WhatsApp, "send", params)
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		if duplicate, _ := result["duplicate"].(bool); duplicate {
			return errors.New("an identical outgoing message is already visible as the latest message; nothing was sent to prevent a duplicate")
		}
		return errors.New("WhatsApp did not confirm that the message was sent")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp send was attempted but the result could not be verified; do not retry until you inspect the chat")
	}
	return nil
}

func (c *Client) WhatsAppReply(ctx context.Context, body string) error {
	return c.WhatsAppReplyTo(ctx, "", body)
}

func (c *Client) WhatsAppReplyTo(ctx context.Context, contact, body string) error {
	result, err := c.call(ctx, WhatsApp, "reply", map[string]any{"body": body, "contact": contact})
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		return errors.New("WhatsApp did not confirm that the reply was sent")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp reply was attempted but the result could not be verified; do not retry until you inspect the chat")
	}
	return nil
}

func (c *Client) WhatsAppReplyToMessage(ctx context.Context, contact, query, body string) error {
	result, err := c.call(ctx, WhatsApp, "reply_to_message", map[string]any{
		"contact": contact, "query": query, "body": body,
	})
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		return errors.New("WhatsApp did not confirm that the specific-message reply was sent")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("specific-message reply was dispatched but could not be verified; inspect the chat before retrying")
	}
	return nil
}

func (c *Client) WhatsAppPrepareReplyToMessage(ctx context.Context, contact, query, body string) (WhatsAppReplyPreview, error) {
	result, err := c.call(ctx, WhatsApp, "prepare_reply_to_message", map[string]any{
		"contact": contact, "query": query, "body": body,
	})
	if err != nil {
		return WhatsAppReplyPreview{}, err
	}
	verified, _ := result["verified"].(bool)
	preview := WhatsAppReplyPreview{}
	preview.Conversation, _ = result["conversation"].(string)
	preview.QuotedMessage, _ = result["quotedMessage"].(string)
	if !verified || preview.Conversation == "" || preview.QuotedMessage == "" {
		return preview, errors.New("WhatsApp could not verify the recipient, quoted message, and unsent reply draft")
	}
	return preview, nil
}

func (c *Client) WhatsAppSendPreparedReply(ctx context.Context, contact, query, quotedMessage, body string) error {
	result, err := c.call(ctx, WhatsApp, "send_prepared_reply", map[string]any{
		"contact": contact, "query": query, "quotedMessage": quotedMessage, "body": body,
	})
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		return errors.New("WhatsApp did not confirm that the prepared reply was sent")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp prepared reply may have been sent but could not be verified; inspect the chat before retrying")
	}
	return nil
}

func (c *Client) WhatsAppForward(ctx context.Context, sourceContact, destinationContact, query string) error {
	result, err := c.call(ctx, WhatsApp, "forward", map[string]any{
		"sourceContact": sourceContact, "contact": destinationContact, "query": query,
	})
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		return errors.New("WhatsApp did not confirm that the message was forwarded")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp forward was dispatched but could not be verified; inspect the destination chat before retrying")
	}
	return nil
}

func (c *Client) WhatsAppDownloadAttachment(ctx context.Context, contact, query, destination string) error {
	result, err := c.call(ctx, WhatsApp, "download_attachment", map[string]any{
		"contact": contact, "query": query, "path": destination,
	})
	if err != nil {
		return err
	}
	if downloaded, _ := result["downloaded"].(bool); !downloaded {
		return errors.New("WhatsApp did not confirm the attachment download")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp attachment download was attempted but could not be verified")
	}
	return nil
}

func (c *Client) WhatsAppDraft(ctx context.Context, contact, body string) error {
	result, err := c.call(ctx, WhatsApp, "draft", map[string]any{"contact": contact, "body": body})
	if err != nil {
		return err
	}
	if drafted, _ := result["drafted"].(bool); !drafted {
		return errors.New("WhatsApp did not confirm the draft was entered")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp draft was entered but could not be verified; inspect it before editing again")
	}
	return nil
}

func (c *Client) WhatsAppGetDraft(ctx context.Context, contact string) (string, error) {
	result, err := c.call(ctx, WhatsApp, "get_draft", map[string]any{"contact": contact})
	if err != nil {
		return "", err
	}
	if verified, _ := result["verified"].(bool); !verified {
		return "", errors.New("WhatsApp draft could not be verified")
	}
	draft, _ := result["draft"].(string)
	return draft, nil
}

func (c *Client) WhatsAppEditDraft(ctx context.Context, contact, body string) error {
	result, err := c.call(ctx, WhatsApp, "edit_draft", map[string]any{"contact": contact, "body": body})
	if err != nil {
		return err
	}
	if drafted, _ := result["drafted"].(bool); !drafted {
		return errors.New("WhatsApp did not confirm the draft was edited")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp draft edit was attempted but could not be verified; inspect it before retrying")
	}
	return nil
}

func (c *Client) WhatsAppReplaceDraftText(ctx context.Context, contact, oldText, newText string) error {
	result, err := c.call(ctx, WhatsApp, "replace_draft_text", map[string]any{
		"contact": contact, "query": oldText, "body": newText,
	})
	if err != nil {
		return err
	}
	if !resultBool(result, "verified") {
		return errors.New("WhatsApp draft phrase replacement could not be verified")
	}
	return nil
}

func (c *Client) WhatsAppClearDraft(ctx context.Context, contact string) error {
	result, err := c.call(ctx, WhatsApp, "clear_draft", map[string]any{"contact": contact})
	if err != nil {
		return err
	}
	if !resultBool(result, "verified") {
		return errors.New("WhatsApp draft could not be verified as cleared")
	}
	return nil
}

func resultBool(result map[string]any, key string) bool {
	value, _ := result[key].(bool)
	return value
}

func (c *Client) WhatsAppVerifySend(ctx context.Context, contact, body string) error {
	result, err := c.call(ctx, WhatsApp, "verify_send", map[string]any{"contact": contact, "body": body})
	if err != nil {
		return err
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp could not verify both the visible outgoing message and cleared composer")
	}
	return nil
}

func (c *Client) WhatsAppSearchMessages(ctx context.Context, contact, query string, limit int) ([]Message, error) {
	result, err := c.call(ctx, WhatsApp, "search_messages", map[string]any{"contact": contact, "query": query, "limit": limit})
	if err != nil {
		return nil, err
	}
	if verified, _ := result["verified"].(bool); !verified {
		return nil, errors.New("WhatsApp did not verify the requested conversation search")
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) WhatsAppSendFile(ctx context.Context, contact, path string) error {
	params := map[string]any{"path": path}
	if contact != "" {
		params["contact"] = contact
	}
	result, err := c.call(ctx, WhatsApp, "send_file", params)
	if err != nil {
		return err
	}
	if sent, _ := result["sent"].(bool); !sent {
		return errors.New("WhatsApp did not confirm that the attachment was sent")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp attachment send was attempted but could not be verified; inspect the chat before retrying")
	}
	return nil
}

func (c *Client) WhatsAppCall(ctx context.Context, contact string, video bool) error {
	params := map[string]any{"video": video}
	if contact != "" {
		params["contact"] = contact
	}
	result, err := c.call(ctx, WhatsApp, "call", params)
	if err != nil {
		return err
	}
	if calling, _ := result["calling"].(bool); !calling {
		return errors.New("WhatsApp did not confirm that the call was started")
	}
	if verified, _ := result["verified"].(bool); !verified {
		return errors.New("WhatsApp call action was dispatched but could not be verified; inspect WhatsApp before retrying")
	}
	return nil
}

func (c *Client) WhatsAppNotifications(ctx context.Context) ([]Notification, error) {
	result, err := c.call(ctx, WhatsApp, "notifications", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[Notification](result, "notifications")
}

func (c *Client) OutlookRead(ctx context.Context, limit int) ([]Message, error) {
	result, err := c.call(ctx, Outlook, "read", map[string]any{"limit": limit})
	if err != nil {
		return nil, err
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) OutlookSearch(ctx context.Context, query string, limit int) ([]Message, error) {
	result, err := c.call(ctx, Outlook, "search", map[string]any{"query": query, "limit": limit})
	if err != nil {
		return nil, err
	}
	return decodeList[Message](result, "messages")
}

func (c *Client) OutlookCompose(ctx context.Context, to, subject, body string) error {
	result, err := c.call(ctx, Outlook, "compose", map[string]any{
		"to": to, "subject": subject, "body": body,
	})
	if err != nil {
		return err
	}
	return requireVerifiedSend(result, "Outlook email")
}

func (c *Client) OutlookReply(ctx context.Context, body string) error {
	result, err := c.call(ctx, Outlook, "reply", map[string]any{"body": body})
	if err != nil {
		return err
	}
	return requireVerifiedSend(result, "Outlook reply")
}

func requireVerifiedSend(result map[string]any, description string) error {
	sent, _ := result["sent"].(bool)
	verified, _ := result["verified"].(bool)
	if sent && verified {
		return nil
	}
	if attempted, _ := result["actionAttempted"].(bool); attempted {
		return fmt.Errorf("%w: %s may have been sent, but this adapter could not verify it; inspect Sent Items before retrying", ErrUIActionOutcomeUnknown, description)
	}
	if sent || verified {
		return fmt.Errorf("%w: %s was reported as sent without verification evidence; inspect Sent Items before retrying", ErrUIActionOutcomeUnknown, description)
	}
	return fmt.Errorf("%w: %s returned without verification evidence; inspect Sent Items before retrying", ErrUIActionOutcomeUnknown, description)
}

func (c *Client) OutlookNotifications(ctx context.Context) ([]Notification, error) {
	result, err := c.call(ctx, Outlook, "notifications", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[Notification](result, "notifications")
}

// powershellRunner locates the embedded helper script once and executes it
// with powershell.exe, passing parameters through an environment variable so
// message text never touches the command line.
type powershellRunner struct {
	once sync.Once
	path string
	err  error
}

func (r *powershellRunner) scriptPath() (string, error) {
	r.once.Do(func() {
		dir := filepath.Join(os.TempDir(), "lisa-desktop")
		if err := os.MkdirAll(dir, 0700); err != nil {
			r.err = fmt.Errorf("create desktop helper directory: %w", err)
			return
		}
		path := filepath.Join(dir, "uia.ps1")
		if existing, err := os.ReadFile(path); err == nil && string(existing) == uiaScript {
			r.path = path
			return
		}
		if err := os.WriteFile(path, []byte(uiaScript), 0600); err != nil {
			r.err = fmt.Errorf("write desktop helper script: %w", err)
			return
		}
		r.path = path
	})
	return r.path, r.err
}

func (r *powershellRunner) Run(ctx context.Context, app App, action string, params map[string]any) (map[string]any, error) {
	script, err := r.scriptPath()
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode desktop parameters: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-App", string(app),
		"-Action", action,
	)
	cmd.Env = append(os.Environ(), "LISA_UIA_PARAMS="+string(encoded))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("desktop automation timed out during %s %s", app, action)
		}
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 500 {
			detail = detail[:500]
		}
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("desktop automation %s %s failed: %s", app, action, detail)
	}
	var result map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		return nil, fmt.Errorf("decode desktop automation response: %w", err)
	}
	return result, nil
}
