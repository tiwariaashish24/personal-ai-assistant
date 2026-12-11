package engine

import (
	"strings"
	"testing"
)

func TestDesktopContextTracksFollowUpState(t *testing.T) {
	ctx := &DesktopContext{}
	ctx.RecordApp("WhatsApp", "WhatsApp")
	ctx.RecordConversation("WhatsApp", "Mohan", "Mohan")
	ctx.RecordWhatsAppSearchResults("desktop", "Mohan", []string{"1. Mohan Sharma", "2. Mohan Singh"})
	ctx.RecordWhatsAppDraft("Mohan", "hello")
	ctx.RecordWhatsAppSelectedMessage("I will come tomorrow")
	ctx.RecordContact("Mohan", "hello")
	ctx.RecordSelection("selected text")
	ctx.RecordDocument("C:\\docs\\notes.txt")
	ctx.RecordEmailDraft("draft body")
	ctx.RecordTask("waiting_for_approval", "send_message")
	ctx.RecordPendingApproval("send message")

	snapshot := ctx.ContextSnapshot()
	if snapshot.CurrentApp != "WhatsApp" || snapshot.LastContact != "Mohan" || snapshot.Conversation != "Mohan" {
		t.Fatalf("conversation context was not retained: %+v", snapshot)
	}
	if snapshot.LastMessage != "hello" || snapshot.SelectedText != "selected text" || snapshot.LastFile != "C:\\docs\\notes.txt" {
		t.Fatalf("document or selection context was not retained: %+v", snapshot)
	}
	if snapshot.WhatsAppAdapter != "desktop" || snapshot.WhatsAppSearchQuery != "Mohan" || snapshot.WhatsAppDraft != "hello" || snapshot.WhatsAppSelectedMessage != "I will come tomorrow" || len(snapshot.WhatsAppCandidates) != 2 {
		t.Fatalf("WhatsApp search or draft context was not retained: %+v", snapshot)
	}
	ctx.RecordConversation("WhatsApp", "Mohan Sharma", "Mohan Sharma")
	if got := ctx.ContextSnapshot(); got.WhatsAppSearchQuery != "" || len(got.WhatsAppCandidates) != 0 {
		t.Fatalf("stale WhatsApp search choices survived conversation selection: %+v", got)
	}
	if snapshot.EmailDraft != "draft body" || snapshot.PendingApproval == "" || snapshot.TaskState != "waiting_for_approval" {
		t.Fatalf("draft or task context was not retained: %+v", snapshot)
	}
	ctx.ClearPendingApproval()
	ctx.RecordTask("completed", "reply_message")
	if ctx.ContextSnapshot().PendingApproval != "" || ctx.ContextSnapshot().LastAction != "reply_message" {
		t.Fatalf("context transitions were not applied: %+v", ctx.ContextSnapshot())
	}
}

func TestScreenGuidanceMemoryIsBoundedAndResolvesFollowUpsPerWindow(t *testing.T) {
	ctx := &DesktopContext{}
	ctx.RecordScreenGuidance("Editor", "Explain this error", strings.Repeat("guidance ", 600), true)
	first := ctx.ScreenGuidanceSnapshot()
	if first.Window != "Editor" || first.Task != "Explain this error" || len([]rune(first.Guidance)) > 3000 || first.UpdatedAt.IsZero() {
		t.Fatalf("screen guidance memory was not recorded safely: %+v", first)
	}
	ctx.RecordScreenGuidance("Editor", "What next", "Choose the Build menu.", false)
	second := ctx.ScreenGuidanceSnapshot()
	if second.Task != "Explain this error" || second.Question != "What next" || second.Guidance != "Choose the Build menu." {
		t.Fatalf("follow-up replaced or lost screen task context: %+v", second)
	}
	ctx.RecordScreenGuidance("Browser", "Where is Settings?", "Use the top menu.", true)
	third := ctx.ScreenGuidanceSnapshot()
	if third.Window != "Browser" || third.Task != "Where is Settings?" || third.Guidance == first.Guidance {
		t.Fatalf("switching windows retained stale guidance: %+v", third)
	}
	ctx.ClearScreenGuidance()
	if got := ctx.ScreenGuidanceSnapshot(); got.Window != "" || got.Guidance != "" || !got.UpdatedAt.IsZero() {
		t.Fatalf("screen guidance was not cleared: %+v", got)
	}
}

func TestScreenGuidanceMemoryDoesNotCrossWindowHandlesWithSameTitle(t *testing.T) {
	ctx := &DesktopContext{}
	ctx.RecordScreenGuidance("Editor", "Explain this error", "Old window guidance", true, 101, 11)
	ctx.RecordScreenHighlight("Editor", "Save", "save-button", "Button", 101, 11)
	ctx.RecordScreenGuidance("Editor", "Where is Settings?", "New window guidance", true, 202, 22)

	got := ctx.ScreenGuidanceSnapshot()
	if got.WindowHWND != 202 || got.WindowPID != 22 || got.Task != "Where is Settings?" || got.Guidance != "New window guidance" {
		t.Fatalf("same-title window switch retained stale context: %+v", got)
	}
	if got.Target != "" || got.AutomationID != "" || !got.TargetAt.IsZero() {
		t.Fatalf("same-title window switch retained a stale highlighted target: %+v", got)
	}
}
