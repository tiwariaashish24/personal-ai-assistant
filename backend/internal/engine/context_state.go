package engine

import (
	"strings"
	"sync"
	"time"
)

type UndoAction struct {
	Description string
	Undo        func() (string, error)
}

// DesktopContext tracks active/previous apps, files, contacts, and undoable
// actions so contextual voice commands ("open it", "close this", "undo")
// resolve deterministically without an LLM round-trip.
type DesktopContext struct {
	mu                       sync.RWMutex
	CurrentApp               string
	PreviousApp              string
	LastWindow               string
	LastFile                 string
	LastFolder               string
	LastContact              string
	LastMessage              string
	WhatsAppAdapter          string
	WhatsAppSearchQuery      string
	WhatsAppDraft            string
	WhatsAppCandidates       []string
	WhatsAppSelectedMessage  string
	LastAction               string
	Conversation             string
	Document                 string
	SelectedText             string
	EmailDraft               string
	PendingApproval          string
	TaskState                string
	ScreenWindow             string
	ScreenTask               string
	LastScreenQuestion       string
	LastScreenGuidance       string
	PreviousScreenSnapshot   string
	ScreenGuidanceUpdatedAt  time.Time
	ScreenTarget             string
	ScreenTargetAutomationID string
	ScreenTargetRole         string
	ScreenTargetUpdatedAt    time.Time
	ScreenWindowHWND         int64
	ScreenWindowPID          int64
	UndoStack                []UndoAction
}

// ScreenGuidanceMemory is a short-lived, in-memory summary used to resolve
// follow-up questions. Raw screenshots are never stored here.
type ScreenGuidanceMemory struct {
	Window       string
	WindowHWND   int64
	WindowPID    int64
	Task         string
	Question     string
	Guidance     string
	Snapshot     string
	UpdatedAt    time.Time
	Target       string
	AutomationID string
	Role         string
	TargetAt     time.Time
}

// DesktopContextSnapshot is a point-in-time view of the application state used
// to resolve follow-up commands. It is held in memory only and is never logged.
type DesktopContextSnapshot struct {
	CurrentApp              string   `json:"activeApplication,omitempty"`
	PreviousApp             string   `json:"previousApplication,omitempty"`
	LastWindow              string   `json:"activeWindow,omitempty"`
	LastFile                string   `json:"currentDocument,omitempty"`
	LastFolder              string   `json:"currentFolder,omitempty"`
	LastContact             string   `json:"selectedContact,omitempty"`
	Conversation            string   `json:"activeConversation,omitempty"`
	LastMessage             string   `json:"lastMessage,omitempty"`
	WhatsAppAdapter         string   `json:"whatsappAdapter,omitempty"`
	WhatsAppSearchQuery     string   `json:"whatsappSearchQuery,omitempty"`
	WhatsAppDraft           string   `json:"whatsappDraft,omitempty"`
	WhatsAppCandidates      []string `json:"whatsappSearchResults,omitempty"`
	WhatsAppSelectedMessage string   `json:"whatsappSelectedMessage,omitempty"`
	SelectedText            string   `json:"selectedText,omitempty"`
	EmailDraft              string   `json:"emailDraft,omitempty"`
	LastAction              string   `json:"previousAction,omitempty"`
	PendingApproval         string   `json:"pendingApproval,omitempty"`
	TaskState               string   `json:"taskState,omitempty"`
}

func (c *DesktopContext) RecordApp(appName, windowTitle string) {
	if appName == "" && windowTitle == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if appName != "" && c.CurrentApp != "" && c.CurrentApp != appName {
		c.PreviousApp = c.CurrentApp
	}
	if appName != "" {
		c.CurrentApp = appName
	}
	if windowTitle != "" {
		c.LastWindow = windowTitle
	}
}

func (c *DesktopContext) RecordFile(path string) {
	if path == "" {
		return
	}
	c.mu.Lock()
	c.LastFile = path
	c.Document = path
	c.mu.Unlock()
}

func (c *DesktopContext) RecordFolder(path string) {
	if path == "" {
		return
	}
	c.mu.Lock()
	c.LastFolder = path
	c.mu.Unlock()
}

func (c *DesktopContext) RecordContact(contact, message string) {
	c.mu.Lock()
	if contact != "" {
		c.LastContact = contact
	}
	if message != "" {
		c.LastMessage = message
	}
	c.mu.Unlock()
}

func (c *DesktopContext) RecordConversation(app, contact, conversation string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if app != "" {
		if c.CurrentApp != "" && c.CurrentApp != app {
			c.PreviousApp = c.CurrentApp
		}
		c.CurrentApp = app
	}
	if conversation != "" {
		if c.Conversation != "" && c.Conversation != conversation {
			c.LastMessage = ""
			c.WhatsAppDraft = ""
			c.WhatsAppSelectedMessage = ""
			c.WhatsAppCandidates = nil
			c.WhatsAppSearchQuery = ""
		}
		c.Conversation = conversation
		c.LastWindow = conversation
	}
	if contact != "" {
		if c.LastContact != "" && c.LastContact != contact {
			c.LastMessage = ""
			c.WhatsAppDraft = ""
			c.WhatsAppSelectedMessage = ""
			c.WhatsAppCandidates = nil
			c.WhatsAppSearchQuery = ""
		}
		c.LastContact = contact
	}
	if strings.EqualFold(app, "WhatsApp") {
		c.WhatsAppAdapter = "desktop"
		c.WhatsAppSearchQuery = ""
		c.WhatsAppCandidates = nil
	}
}

func (c *DesktopContext) RecordWhatsAppSearchResults(adapter, query string, candidates []string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.WhatsAppAdapter = adapter
	c.WhatsAppSearchQuery = strings.TrimSpace(query)
	c.WhatsAppCandidates = append([]string(nil), candidates...)
	c.mu.Unlock()
}

func (c *DesktopContext) RecordWhatsAppDraft(contact, draft string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if contact != "" && c.LastContact != "" && c.LastContact != contact {
		c.WhatsAppDraft = ""
	}
	if contact != "" {
		c.LastContact = contact
		c.Conversation = contact
		c.CurrentApp = "WhatsApp"
		c.WhatsAppAdapter = "desktop"
	}
	c.WhatsAppDraft = draft
	c.mu.Unlock()
}

func (c *DesktopContext) RecordWhatsAppSelectedMessage(query string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.WhatsAppSelectedMessage = strings.TrimSpace(query)
	c.mu.Unlock()
}

func (c *DesktopContext) RecordDocument(path string) {
	if c == nil || path == "" {
		return
	}
	c.mu.Lock()
	c.Document = path
	c.LastFile = path
	c.mu.Unlock()
}

func (c *DesktopContext) RecordSelection(text string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.SelectedText = text
	c.mu.Unlock()
}

func (c *DesktopContext) RecordEmailDraft(draft string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.EmailDraft = draft
	c.mu.Unlock()
}

func (c *DesktopContext) RecordTask(state, action string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if state != "" {
		c.TaskState = state
	}
	if action != "" {
		c.LastAction = action
	}
	c.mu.Unlock()
}

func (c *DesktopContext) RecordScreenGuidance(window, question, guidance string, newTask bool, identity ...int64) {
	if c == nil {
		return
	}
	window = boundedContextText(window, 500)
	question = boundedContextText(question, 500)
	guidance = boundedContextText(guidance, 3000)
	hwnd, pid := screenWindowIdentity(identity)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !sameScreenWindowIdentity(c.ScreenWindow, c.ScreenWindowHWND, c.ScreenWindowPID, window, hwnd, pid) {
		c.ScreenTask = ""
		c.LastScreenGuidance = ""
		c.PreviousScreenSnapshot = ""
		c.ScreenTarget = ""
		c.ScreenTargetAutomationID = ""
		c.ScreenTargetRole = ""
		c.ScreenTargetUpdatedAt = time.Time{}
	}
	if newTask || c.ScreenTask == "" {
		c.ScreenTask = question
	}
	c.ScreenWindow = window
	c.ScreenWindowHWND = hwnd
	c.ScreenWindowPID = pid
	c.LastScreenQuestion = question
	c.LastScreenGuidance = guidance
	c.ScreenGuidanceUpdatedAt = time.Now()
}

func (c *DesktopContext) ScreenGuidanceSnapshot() ScreenGuidanceMemory {
	if c == nil {
		return ScreenGuidanceMemory{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return ScreenGuidanceMemory{
		Window: c.ScreenWindow, WindowHWND: c.ScreenWindowHWND, WindowPID: c.ScreenWindowPID,
		Task: c.ScreenTask, Question: c.LastScreenQuestion,
		Guidance: c.LastScreenGuidance, UpdatedAt: c.ScreenGuidanceUpdatedAt,
		Snapshot: c.PreviousScreenSnapshot,
		Target:   c.ScreenTarget, AutomationID: c.ScreenTargetAutomationID,
		Role: c.ScreenTargetRole, TargetAt: c.ScreenTargetUpdatedAt,
	}
}

func (c *DesktopContext) RecordScreenSnapshot(snapshot string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.PreviousScreenSnapshot = boundedContextText(snapshot, 7000)
	c.mu.Unlock()
}

func (c *DesktopContext) RecordScreenHighlight(window, target, automationID, role string, identity ...int64) {
	if c == nil {
		return
	}
	hwnd, pid := screenWindowIdentity(identity)
	c.mu.Lock()
	if !sameScreenWindowIdentity(c.ScreenWindow, c.ScreenWindowHWND, c.ScreenWindowPID, window, hwnd, pid) {
		c.ScreenTask = ""
		c.LastScreenQuestion = ""
		c.LastScreenGuidance = ""
		c.PreviousScreenSnapshot = ""
		c.ScreenGuidanceUpdatedAt = time.Time{}
	}
	c.ScreenWindow = boundedContextText(window, 500)
	c.ScreenWindowHWND = hwnd
	c.ScreenWindowPID = pid
	c.ScreenTarget = boundedContextText(target, 300)
	c.ScreenTargetAutomationID = boundedContextText(automationID, 200)
	c.ScreenTargetRole = boundedContextText(role, 80)
	c.ScreenTargetUpdatedAt = time.Now()
	c.mu.Unlock()
}

func (c *DesktopContext) ClearScreenGuidance() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ScreenWindow = ""
	c.ScreenWindowHWND = 0
	c.ScreenWindowPID = 0
	c.ScreenTask = ""
	c.LastScreenQuestion = ""
	c.LastScreenGuidance = ""
	c.PreviousScreenSnapshot = ""
	c.ScreenGuidanceUpdatedAt = time.Time{}
	c.ScreenTarget = ""
	c.ScreenTargetAutomationID = ""
	c.ScreenTargetRole = ""
	c.ScreenTargetUpdatedAt = time.Time{}
	c.mu.Unlock()
}

func screenWindowIdentity(identity []int64) (hwnd, pid int64) {
	if len(identity) > 0 {
		hwnd = identity[0]
	}
	if len(identity) > 1 {
		pid = identity[1]
	}
	return hwnd, pid
}

func sameScreenWindowIdentity(oldTitle string, oldHWND, oldPID int64, title string, hwnd, pid int64) bool {
	if !strings.EqualFold(oldTitle, title) {
		return false
	}
	if (oldHWND != 0 || hwnd != 0) && oldHWND != hwnd {
		return false
	}
	if (oldPID != 0 || pid != 0) && oldPID != pid {
		return false
	}
	return true
}

func boundedContextText(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}
	return value
}

func (c *DesktopContext) RecordPendingApproval(action string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.PendingApproval = action
	c.mu.Unlock()
}

func (c *DesktopContext) ClearPendingApproval() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.PendingApproval = ""
	c.mu.Unlock()
}

func (c *DesktopContext) ContextSnapshot() DesktopContextSnapshot {
	if c == nil {
		return DesktopContextSnapshot{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return DesktopContextSnapshot{
		CurrentApp: c.CurrentApp, PreviousApp: c.PreviousApp, LastWindow: c.LastWindow,
		LastFile: c.LastFile, LastFolder: c.LastFolder, LastContact: c.LastContact,
		Conversation: c.Conversation, LastMessage: c.LastMessage, SelectedText: c.SelectedText,
		WhatsAppAdapter: c.WhatsAppAdapter, WhatsAppSearchQuery: c.WhatsAppSearchQuery,
		WhatsAppDraft: c.WhatsAppDraft, WhatsAppSelectedMessage: c.WhatsAppSelectedMessage,
		WhatsAppCandidates: append([]string(nil), c.WhatsAppCandidates...),
		EmailDraft:         c.EmailDraft, LastAction: c.LastAction, PendingApproval: c.PendingApproval,
		TaskState: c.TaskState,
	}
}

func (c *DesktopContext) Snapshot() (currentApp, previousApp, lastWindow, lastFile, lastFolder, lastContact, lastMessage string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.CurrentApp, c.PreviousApp, c.LastWindow, c.LastFile, c.LastFolder, c.LastContact, c.LastMessage
}

func (c *DesktopContext) PushUndo(description string, fn func() (string, error)) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.UndoStack = append(c.UndoStack, UndoAction{
		Description: description,
		Undo:        fn,
	})
	if len(c.UndoStack) > 25 {
		c.UndoStack = c.UndoStack[len(c.UndoStack)-25:]
	}
}

func (c *DesktopContext) PopUndo() (UndoAction, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.UndoStack) == 0 {
		return UndoAction{}, false
	}
	last := c.UndoStack[len(c.UndoStack)-1]
	c.UndoStack = c.UndoStack[:len(c.UndoStack)-1]
	return last, true
}

func (c *DesktopContext) PeekUndo() (UndoAction, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.UndoStack) == 0 {
		return UndoAction{}, false
	}
	return c.UndoStack[len(c.UndoStack)-1], true
}
