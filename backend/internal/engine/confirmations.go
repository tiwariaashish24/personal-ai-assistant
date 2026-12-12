package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const confirmationLifetime = 5 * time.Minute
const maxPendingConfirmations = 32

type pendingAction struct {
	createdAt  time.Time
	approvalID string
	taskID     string
	ctx        context.Context
	cancel     context.CancelFunc
	execute    func(context.Context) (Result, error)
	resolve    func(string) error
}

func (e *Engine) queueConfirmation(input, prompt string, execute func(context.Context) (string, error)) error {
	if input == "" || execute == nil {
		return errors.New("cannot queue an incomplete confirmation")
	}
	return e.queueResultConfirmation(input, prompt, func(ctx context.Context) (Result, error) {
		output, err := execute(ctx)
		if err != nil {
			return Result{}, err
		}
		return Result{Output: output}, nil
	})
}

func (e *Engine) queueConfirmationContext(parent context.Context, input, prompt string, execute func(context.Context) (string, error)) error {
	if parent == nil {
		return e.queueConfirmation(input, prompt, execute)
	}
	invocation, registered := parent.Value(registeredToolInvocationKey{}).(registeredToolInvocation)
	if !registered || invocation.Verify == nil {
		return e.queueConfirmation(input, prompt, execute)
	}
	return e.queueRegisteredConfirmation(parent, input, prompt, func(approvedCtx context.Context) (ToolExecutionResult, error) {
		if invocation.Authorize != nil {
			var err error
			approvedCtx, err = invocation.Authorize(approvedCtx)
			if err != nil {
				return ToolExecutionResult{}, err
			}
		}
		output, err := execute(approvedCtx)
		if err != nil {
			return ToolExecutionResult{}, err
		}
		return invocation.Verify(approvedCtx, output)
	})
}

func (e *Engine) queueRegisteredConfirmation(parent context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
	if input == "" || execute == nil {
		return errors.New("cannot queue an incomplete tool confirmation")
	}
	if parent != nil {
		if err := parent.Err(); err != nil {
			return err
		}
	}
	var continuation agentApprovalContinuation
	if parent != nil {
		continuation, _ = parent.Value(agentApprovalContinuationContextKey{}).(agentApprovalContinuation)
	}
	err := e.queueResultConfirmationWithResolution(input, prompt, func(ctx context.Context) (Result, error) {
		result, err := execute(ctx)
		if err != nil {
			return Result{}, err
		}
		if continuation.resume != nil {
			return continuation.resume(ctx, result)
		}
		if result.Verification.Status != "verified" && result.Verification.Status != "observed" {
			boundary := &ToolOutcomeBoundaryError{
				Status: result.Verification.Status, Summary: result.Verification.Summary, Attempted: true,
			}
			return Result{Output: boundary.UserMessage(), Data: result.Verification}, boundary
		}
		return Result{Output: result.Output, Data: result.Verification}, nil
	}, continuation.resolve)
	var confirmation *confirmationRequiredError
	if parent != nil && parent.Err() != nil && errors.As(err, &confirmation) {
		// Close the race where task cancellation happens while its approval is
		// being persisted, before CancelScheduledTask can find the pending row.
		e.CancelConfirmation(input)
		return parent.Err()
	}
	return err
}

func (e *Engine) queueResultConfirmation(input, prompt string, execute func(context.Context) (Result, error)) error {
	return e.queueResultConfirmationWithResolution(input, prompt, execute, nil)
}

func (e *Engine) queueResultConfirmationWithResolution(input, prompt string, execute func(context.Context) (Result, error), resolve func(string) error) error {
	if input == "" || execute == nil {
		return errors.New("cannot queue an incomplete confirmation")
	}
	e.pendingMu.Lock()
	unlocked := false
	defer func() {
		if !unlocked {
			e.pendingMu.Unlock()
		}
	}()
	if e.pending == nil {
		e.pending = make(map[string]pendingAction)
	}
	now := time.Now()
	var expired []pendingAction
	for command, pending := range e.pending {
		if now.Sub(pending.createdAt) > confirmationLifetime {
			expired = append(expired, pending)
			delete(e.pending, command)
		}
	}
	old, hadOld := e.pending[input]
	if len(e.pending) >= maxPendingConfirmations && !hadOld {
		e.pendingMu.Unlock()
		unlocked = true
		for _, pending := range expired {
			e.resolvePendingAction(pending, "expired")
		}
		return errors.New("too many pending confirmations; approve or cancel an existing action first")
	}
	if hadOld {
		delete(e.pending, input)
	}
	if hadOld && e.agentTasks != nil && old.approvalID != "" {
		_ = e.agentTasks.ResolveApproval(old.approvalID, "cancelled")
	}
	approvalID := ""
	taskID := ""
	if e.scheduler != nil {
		taskID = e.scheduler.ActiveTaskID(input)
	}
	if e.agentTasks != nil {
		approval, err := e.agentTasks.CreateApproval(input, taskSummary(input), taskID, now.Add(confirmationLifetime))
		if err != nil {
			e.pendingMu.Unlock()
			unlocked = true
			for _, pending := range expired {
				e.resolvePendingAction(pending, "expired")
			}
			if hadOld {
				e.resolvePendingAction(old, "cancelled")
			}
			return fmt.Errorf("persist required confirmation: %w", err)
		}
		approvalID = approval.ID
	}
	ctx, cancel := context.WithTimeout(context.Background(), confirmationLifetime)
	e.pending[input] = pendingAction{
		createdAt:  now,
		approvalID: approvalID,
		taskID:     taskID,
		ctx:        ctx,
		cancel:     cancel,
		execute:    execute,
		resolve:    resolve,
	}
	e.pendingMu.Unlock()
	unlocked = true
	for _, pending := range expired {
		e.resolvePendingAction(pending, "expired")
	}
	if hadOld {
		e.resolvePendingAction(old, "cancelled")
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordPendingApproval(prompt)
		e.desktopCtx.RecordTask("waiting_for_approval", "confirmation")
	}
	return &confirmationRequiredError{prompt: prompt}
}

func (e *Engine) cancelPendingConfirmations() int {
	e.pendingMu.Lock()
	pending := make([]pendingAction, 0, len(e.pending))
	for input, action := range e.pending {
		pending = append(pending, action)
		delete(e.pending, input)
	}
	e.pendingMu.Unlock()
	for _, action := range pending {
		e.resolvePendingAction(action, "cancelled")
	}
	if len(pending) > 0 && e.desktopCtx != nil {
		e.desktopCtx.ClearPendingApproval()
	}
	return len(pending)
}

func (e *Engine) persistInlineConfirmation(input, taskID string) error {
	if e.agentTasks == nil {
		return nil
	}
	_, err := e.agentTasks.CreateApproval(input, taskSummary(input), taskID, time.Now().UTC().Add(confirmationLifetime))
	return err
}

func (e *Engine) consumePersistedConfirmation(input string) error {
	if e.agentTasks == nil {
		return nil
	}
	approved, err := e.agentTasks.ConsumeApproval(input)
	if err != nil {
		return err
	}
	if approved {
		return nil
	}
	reconfirm, err := e.agentTasks.RequiresReconfirmation(input)
	if err != nil {
		return err
	}
	if reconfirm {
		return errors.New("the earlier approval was cleared after restart; repeat the request to obtain a fresh confirmation")
	}
	if commandRequiresExplicitConfirmation(input) {
		return errors.New("this action requires a current confirmation; repeat the request to obtain one")
	}
	return nil
}

func commandRequiresExplicitConfirmation(input string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if strings.HasPrefix(lower, "delete ") || strings.HasPrefix(lower, "integration emergency-stop off") {
		return true
	}
	for _, action := range []string{"send", "reply", "compose", "forward", "call", "send file", "delete", "archive", "trash", "create event", "update event"} {
		if !strings.Contains(lower, action) {
			continue
		}
		for _, provider := range []string{"whatsapp", "outlook", "gmail", "email", "sms", "text message"} {
			if strings.Contains(lower, provider) {
				return true
			}
		}
	}
	for _, action := range []string{"shutdown", "shut down", "restart", "reboot", "sleep computer", "lock computer"} {
		if strings.Contains(lower, action) {
			return true
		}
	}
	return false
}

func (e *Engine) executePendingConfirmation(input string) (Result, bool, error) {
	e.pendingMu.Lock()
	pending, found := e.pending[input]
	if found {
		delete(e.pending, input)
	}
	e.pendingMu.Unlock()
	if !found {
		return Result{}, false, nil
	}
	defer pending.cancel()
	if e.desktopCtx != nil {
		e.desktopCtx.ClearPendingApproval()
	}
	if time.Since(pending.createdAt) > confirmationLifetime || pending.ctx.Err() != nil {
		e.resolvePendingAction(pending, "expired")
		if e.desktopCtx != nil {
			e.desktopCtx.RecordTask("approval_expired", "confirmation")
		}
		return Result{}, true, fmt.Errorf("confirmation expired; repeat the command to request a new confirmation: %w", context.DeadlineExceeded)
	}
	if e.agentTasks != nil && pending.approvalID != "" {
		if err := e.agentTasks.ResolveApproval(pending.approvalID, "approved"); err != nil {
			return Result{}, true, fmt.Errorf("record confirmation decision: %w", err)
		}
	}
	result, err := pending.execute(pending.ctx)
	if e.desktopCtx != nil {
		if result.Confirmation != "" {
			e.desktopCtx.RecordTask("waiting_for_approval", "confirmation")
			return result, true, nil
		}
		var confirmation *confirmationRequiredError
		if errors.As(err, &confirmation) {
			e.desktopCtx.RecordTask("waiting_for_approval", "confirmation")
			return Result{Confirmation: confirmation.prompt}, true, nil
		}
		if err != nil {
			e.desktopCtx.RecordTask("failed", "confirmed_action")
		} else {
			e.desktopCtx.RecordTask("completed", "confirmed_action")
		}
	}
	return result, true, err
}

func (e *Engine) cancelPendingApprovalTask(taskID string) error {
	e.pendingMu.Lock()
	var command string
	var pending pendingAction
	for candidate, action := range e.pending {
		if action.taskID == taskID {
			command, pending = candidate, action
			delete(e.pending, candidate)
			break
		}
	}
	e.pendingMu.Unlock()
	if command == "" {
		return fmt.Errorf("task %q has no cancellable pending approval", taskID)
	}
	e.resolvePendingAction(pending, "cancelled")
	if e.desktopCtx != nil {
		e.desktopCtx.ClearPendingApproval()
	}
	return nil
}

func (e *Engine) resolvePendingAction(pending pendingAction, status string) {
	if pending.cancel != nil {
		pending.cancel()
	}
	resolvePendingStep(pending, status)
	if e.agentTasks != nil && pending.approvalID != "" {
		if err := e.agentTasks.ResolveApproval(pending.approvalID, status); err != nil {
			slog.Error("[APPROVAL] unable to persist decision", "status", status, "error", err)
		}
	}
	if e.scheduler != nil && pending.taskID != "" {
		if status == "expired" {
			_ = e.scheduler.ExpireAwaitingApproval(pending.taskID)
		} else if status == "cancelled" {
			_ = e.scheduler.CancelAwaitingApproval(pending.taskID)
		}
	}
}

func resolvePendingStep(pending pendingAction, status string) {
	if pending.resolve == nil {
		return
	}
	if err := pending.resolve(status); err != nil {
		slog.Error("[TASK] unable to record approval resolution", "status", status, "error", err)
	}
}

func (e *Engine) rekeyConfirmation(fromInput, toInput string) {
	if fromInput == "" || toInput == "" || fromInput == toInput {
		return
	}
	e.pendingMu.Lock()
	defer e.pendingMu.Unlock()
	if pending, ok := e.pending[fromInput]; ok {
		delete(e.pending, fromInput)
		e.pending[toInput] = pending
	}
}
