package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestQueuedConfirmationGetsFreshBoundedContext(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var observed context.Context
	err := assistant.queueConfirmation("confirm this", "Allow action?", func(ctx context.Context) (string, error) {
		observed = ctx
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "done", nil
	})
	var required *confirmationRequiredError
	if !errors.As(err, &required) {
		t.Fatalf("queue confirmation error = %v", err)
	}
	result, found, err := assistant.executePendingConfirmation("confirm this")
	if err != nil || !found || result.Output != "done" {
		t.Fatalf("approved result = %+v, found=%v, err=%v", result, found, err)
	}
	if observed == nil || !errors.Is(observed.Err(), context.Canceled) {
		t.Fatalf("approval context was not cancelled after execution: %v", observed)
	}
}

func TestApprovedActionWithUnverifiedEvidenceDoesNotReturnSuccessText(t *testing.T) {
	assistant, _ := newTestEngine(t)
	err := assistant.queueRegisteredConfirmation(context.Background(), "send an email", "Send this message?", func(context.Context) (ToolExecutionResult, error) {
		return ToolExecutionResult{
			Output: "Sent email to person@example.com.",
			Verification: ToolVerificationResult{
				Status: "accepted", Method: "provider_receipt", Summary: "The provider returned a receipt; delivery was not checked.",
			},
		}, nil
	})
	var required *confirmationRequiredError
	if !errors.As(err, &required) {
		t.Fatalf("confirmation queue error = %v", err)
	}
	result, found, err := assistant.executePendingConfirmation("send an email")
	var boundary *ToolOutcomeBoundaryError
	if !found || !errors.As(err, &boundary) || boundary.Status != "accepted" {
		t.Fatalf("unverified approved action result=%+v found=%v err=%v", result, found, err)
	}
	if strings.Contains(result.Output, "Sent email") || !strings.Contains(result.Output, "final outcome is not verified") {
		t.Fatalf("unverified action returned success-like text: %q", result.Output)
	}
}

func TestEmergencyStopCancelsPendingApproval(t *testing.T) {
	assistant, _ := newTestEngine(t)
	err := assistant.queueConfirmation("sensitive action", "Allow action?", func(ctx context.Context) (string, error) {
		return "executed", ctx.Err()
	})
	var required *confirmationRequiredError
	if !errors.As(err, &required) {
		t.Fatalf("queue confirmation error = %v", err)
	}
	assistant.pendingMu.Lock()
	pending := assistant.pending["sensitive action"]
	assistant.pendingMu.Unlock()
	if cancelled := assistant.CancelAll(); cancelled != 1 {
		t.Fatalf("cancelled actions = %d, want 1", cancelled)
	}
	if !errors.Is(pending.ctx.Err(), context.Canceled) {
		t.Fatalf("pending approval context was not cancelled: %v", pending.ctx.Err())
	}
	if _, found, err := assistant.executePendingConfirmation("sensitive action"); err != nil || found {
		t.Fatalf("cancelled approval still executable: found=%v err=%v", found, err)
	}
}

func TestScheduledTaskPausesForApprovalAndSupportsCancellation(t *testing.T) {
	assistant, _ := newTestEngine(t)
	submitAwaiting := func(command string) ScheduledTask {
		t.Helper()
		task, done, _, err := assistant.scheduler.Submit(SubmitOptions{Command: command}, func(context.Context, *ScheduledTask) (Result, error) {
			err := assistant.queueConfirmation(command, "Allow this action?", func(context.Context) (string, error) { return "approved action completed", nil })
			var required *confirmationRequiredError
			if !errors.As(err, &required) {
				return Result{}, err
			}
			return Result{Confirmation: required.prompt}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		<-done
		return task
	}

	approvedTask := submitAwaiting("approve a sensitive action")
	var waiting *ScheduledTask
	for _, task := range assistant.scheduler.List() {
		if task.ID == approvedTask.ID {
			waiting = &task
		}
	}
	if waiting == nil || waiting.Status != TaskAwaitingApproval {
		t.Fatalf("task did not persist its approval wait state: %+v", waiting)
	}
	result, err := assistant.ExecuteScheduled("approve a sensitive action", true, true, nil)
	if err != nil || result.Output != "approved action completed" {
		t.Fatalf("approved scheduled task = %+v, err=%v", result, err)
	}
	for _, task := range assistant.scheduler.List() {
		if task.ID == approvedTask.ID && task.Status != TaskCompleted {
			t.Fatalf("approved task lifecycle did not complete: %+v", task)
		}
	}

	cancelledTask := submitAwaiting("cancel a sensitive action")
	if err := assistant.CancelScheduledTask(cancelledTask.ID); err != nil {
		t.Fatal(err)
	}
	for _, task := range assistant.scheduler.List() {
		if task.ID == cancelledTask.ID && task.Status != TaskCancelled {
			t.Fatalf("cancelled approval task state = %+v", task)
		}
	}
	approvals, err := assistant.agentTasks.ListApprovals(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(approvals) != 2 {
		t.Fatalf("approval history = %+v", approvals)
	}
	states := map[string]bool{}
	for _, approval := range approvals {
		states[approval.State] = true
	}
	if !states["approved"] || !states["cancelled"] {
		t.Fatalf("approval decisions not recorded: %+v", approvals)
	}
}

func TestCancelRunningTaskAlsoCancelsApprovalCreatedDuringShutdownRace(t *testing.T) {
	assistant, _ := newTestEngine(t)
	command := "cancel while approval is being queued"
	approvalQueued := make(chan struct{})
	task, done, _, err := assistant.scheduler.Submit(SubmitOptions{Command: command}, func(ctx context.Context, _ *ScheduledTask) (Result, error) {
		err := assistant.queueConfirmation(command, "Allow this action?", func(context.Context) (string, error) {
			return "unexpected execution", nil
		})
		var required *confirmationRequiredError
		if !errors.As(err, &required) {
			return Result{}, err
		}
		close(approvalQueued)
		<-ctx.Done()
		return Result{Confirmation: required.prompt}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-approvalQueued:
	case <-time.After(time.Second):
		t.Fatal("task did not queue its approval")
	}
	if err := assistant.CancelScheduledTask(task.ID); err != nil {
		t.Fatalf("cancel running task: %v", err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelled task did not finish")
	}
	for _, current := range assistant.scheduler.List() {
		if current.ID == task.ID && current.Status != TaskCancelled {
			t.Fatalf("task status after cancellation = %s, want cancelled", current.Status)
		}
	}
	if _, found, err := assistant.executePendingConfirmation(command); err != nil || found {
		t.Fatalf("cancelled approval remained executable: found=%v err=%v", found, err)
	}
	approvals, err := assistant.agentTasks.ListApprovals(10)
	if err != nil || len(approvals) != 1 || approvals[0].State != "cancelled" {
		t.Fatalf("approval after cancellation = %+v, err=%v", approvals, err)
	}
}

func TestExpiredConfirmationIsNotRecordedAsApproved(t *testing.T) {
	assistant, _ := newTestEngine(t)
	executed := false
	err := assistant.queueConfirmation("expire this", "Allow action?", func(context.Context) (string, error) {
		executed = true
		return "executed", nil
	})
	var required *confirmationRequiredError
	if !errors.As(err, &required) {
		t.Fatalf("queue confirmation error = %v", err)
	}
	assistant.pendingMu.Lock()
	pending := assistant.pending["expire this"]
	pending.createdAt = pending.createdAt.Add(-confirmationLifetime - time.Second)
	assistant.pending["expire this"] = pending
	assistant.pendingMu.Unlock()
	_, found, err := assistant.executePendingConfirmation("expire this")
	if !found || err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired approval result found=%v err=%v", found, err)
	}
	if executed {
		t.Fatal("expired action executed")
	}
	approvals, err := assistant.agentTasks.ListApprovals(10)
	if err != nil || len(approvals) != 1 || approvals[0].State != "expired" {
		t.Fatalf("expired approval persisted as %+v, err=%v", approvals, err)
	}
}
