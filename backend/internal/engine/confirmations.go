package engine

import (
	"errors"
	"time"
)

const confirmationLifetime = 5 * time.Minute

type pendingAction struct {
	createdAt time.Time
	execute   func() (Result, error)
}

func (e *Engine) queueConfirmation(input, prompt string, execute func() (string, error)) error {
	if input == "" || execute == nil {
		return errors.New("cannot queue an incomplete confirmation")
	}
	return e.queueResultConfirmation(input, prompt, func() (Result, error) {
		output, err := execute()
		if err != nil {
			return Result{}, err
		}
		return Result{Output: output}, nil
	})
}

func (e *Engine) queueResultConfirmation(input, prompt string, execute func() (Result, error)) error {
	if input == "" || execute == nil {
		return errors.New("cannot queue an incomplete confirmation")
	}
	e.pendingMu.Lock()
	defer e.pendingMu.Unlock()
	if e.pending == nil {
		e.pending = make(map[string]pendingAction)
	}
	now := time.Now()
	for command, pending := range e.pending {
		if now.Sub(pending.createdAt) > confirmationLifetime {
			delete(e.pending, command)
		}
	}
	e.pending[input] = pendingAction{
		createdAt: now,
		execute:   execute,
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordPendingApproval(prompt)
		e.desktopCtx.RecordTask("waiting_for_approval", "confirmation")
	}
	return &confirmationRequiredError{prompt: prompt}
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
	if e.desktopCtx != nil {
		e.desktopCtx.ClearPendingApproval()
	}
	if time.Since(pending.createdAt) > confirmationLifetime {
		if e.desktopCtx != nil {
			e.desktopCtx.RecordTask("approval_expired", "confirmation")
		}
		return Result{}, true, errors.New("confirmation expired; repeat the command to request a new confirmation")
	}
	result, err := pending.execute()
	if e.desktopCtx != nil {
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
