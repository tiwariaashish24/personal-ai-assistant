package engine

import (
	"sync"
)

type UndoAction struct {
	Description string
	Undo        func() (string, error)
}

// DesktopContext tracks active/previous apps, files, contacts, and undoable
// actions so contextual voice commands ("open it", "close this", "undo")
// resolve deterministically without an LLM round-trip.
type DesktopContext struct {
	mu           sync.RWMutex
	CurrentApp   string
	PreviousApp  string
	LastWindow   string
	LastFile     string
	LastFolder   string
	LastContact  string
	LastMessage  string
	LastAction   string
	UndoStack    []UndoAction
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
