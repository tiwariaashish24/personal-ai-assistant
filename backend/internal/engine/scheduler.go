package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrDuplicateCommand = errors.New("duplicate command suppressed")
var ErrExecutionLimitReached = errors.New("assistant task execution limit reached")

const maxConcurrentAssistantTasks = 8

type TaskPriority int

const (
	PriorityLow TaskPriority = iota
	PriorityNormal
	PriorityHigh
	PriorityCritical
)

type ScheduledTask struct {
	ID          string       `json:"id"`
	Command     string       `json:"command"`
	Status      TaskStatus   `json:"status"`
	Priority    TaskPriority `json:"priority"`
	RequiresUI  bool         `json:"requiresUi,omitempty"`
	Route       string       `json:"route,omitempty"`
	Output      string       `json:"output,omitempty"`
	Error       string       `json:"error,omitempty"`
	RouteMs     int64        `json:"routeMs,omitempty"`
	ExecMs      int64        `json:"execMs,omitempty"`
	TotalMs     int64        `json:"totalMs,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
	StartedAt   time.Time    `json:"startedAt,omitempty"`
	CompletedAt time.Time    `json:"completedAt,omitempty"`
}

type SubmitOptions struct {
	Command       string
	Priority      TaskPriority
	RequiresUI    bool
	DependsOn     string
	ResourceKey   string
	Timeout       time.Duration
	SkipDedup     bool
	Confirmed     bool
	StreamHandler func(string) error
}

type scheduledEntry struct {
	task        ScheduledTask
	fingerprint string
	cancel      context.CancelFunc
	done        chan struct{}
	result      Result
	err         error
}

// CommandScheduler manages dependency-aware, prioritized, non-blocking concurrent
// command execution with resource locking (keyboard/mouse mutex), duplicate
// transcript suppression, cancellation, and live UI event notifications.
type CommandScheduler struct {
	mu            sync.Mutex
	tasks         map[string]*scheduledEntry
	recentFinger  map[string]time.Time
	activeFinger  map[string]int
	resourceLocks map[string]*sync.Mutex
	kbMouseMu     sync.Mutex
	dedupWindow   time.Duration
	rootCtx       context.Context
	rootCancel    context.CancelFunc
	wg            sync.WaitGroup
	onEvent       func(ScheduledTask)
	closed        bool
}

func NewCommandScheduler(onEvent func(ScheduledTask)) *CommandScheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &CommandScheduler{
		tasks:         make(map[string]*scheduledEntry),
		recentFinger:  make(map[string]time.Time),
		activeFinger:  make(map[string]int),
		resourceLocks: make(map[string]*sync.Mutex),
		dedupWindow:   1500 * time.Millisecond,
		rootCtx:       ctx,
		rootCancel:    cancel,
		onEvent:       onEvent,
	}
}

func (s *CommandScheduler) SetEventHandler(handler func(ScheduledTask)) {
	s.mu.Lock()
	s.onEvent = handler
	s.mu.Unlock()
}

func (s *CommandScheduler) emit(task ScheduledTask) {
	s.mu.Lock()
	handler := s.onEvent
	s.mu.Unlock()
	if handler != nil {
		handler(task)
	}
}

func (s *CommandScheduler) resourceMutex(key string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.resourceLocks[key]
	if !ok {
		m = &sync.Mutex{}
		s.resourceLocks[key] = m
	}
	return m
}

func commandFingerprint(command string) string {
	cleaned := strings.TrimRight(strings.TrimSpace(command), ".!?।,")
	return strings.ToLower(strings.Join(strings.Fields(cleaned), " "))
}

func (s *CommandScheduler) isDuplicateLocked(fp string) bool {
	if fp == "" {
		return false
	}
	now := time.Now()
	if s.activeFinger[fp] > 0 {
		return true
	}
	for k, ts := range s.recentFinger {
		if now.Sub(ts) > s.dedupWindow*2 {
			delete(s.recentFinger, k)
		}
	}
	if prev, ok := s.recentFinger[fp]; ok && now.Sub(prev) < s.dedupWindow {
		return true
	}
	s.recentFinger[fp] = now
	return false
}

// Submit schedules a command onto a goroutine immediately and returns a handle
// that callers can either await or monitor via task events.
func (s *CommandScheduler) Submit(opts SubmitOptions, runner func(context.Context, *ScheduledTask) (Result, error)) (ScheduledTask, <-chan struct{}, *scheduledEntry, error) {
	if runner == nil {
		return ScheduledTask{}, nil, nil, errors.New("scheduler requires a task runner")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	idSuffix, err := newTaskID()
	if err != nil {
		return ScheduledTask{}, nil, nil, fmt.Errorf("create command task id: %w", err)
	}
	id := "cmd-" + idSuffix
	ctx, cancel := context.WithTimeout(s.rootCtx, timeout)
	now := time.Now().UTC()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel()
		return ScheduledTask{}, nil, nil, errors.New("command scheduler is closed")
	}
	fingerprint := commandFingerprint(opts.Command)
	activeCount := 0
	for _, existing := range s.tasks {
		if existing.task.Status == TaskQueued || existing.task.Status == TaskRunning {
			activeCount++
		}
	}
	if activeCount >= maxConcurrentAssistantTasks {
		s.mu.Unlock()
		cancel()
		return ScheduledTask{}, nil, nil, ErrExecutionLimitReached
	}
	if !opts.SkipDedup && opts.Priority < PriorityCritical && s.isDuplicateLocked(fingerprint) {
		s.mu.Unlock()
		cancel()
		return ScheduledTask{}, nil, nil, ErrDuplicateCommand
	}
	var depDone <-chan struct{}
	if opts.DependsOn != "" {
		if dep, ok := s.tasks[opts.DependsOn]; ok {
			depDone = dep.done
		}
	}
	entry := &scheduledEntry{
		fingerprint: fingerprint,
		task: ScheduledTask{
			ID:         id,
			Command:    opts.Command,
			Status:     TaskQueued,
			Priority:   opts.Priority,
			RequiresUI: opts.RequiresUI,
			CreatedAt:  now,
		},
		cancel: cancel,
		done:   make(chan struct{}),
	}
	s.tasks[id] = entry
	if fingerprint != "" {
		s.activeFinger[fingerprint]++
		s.recentFinger[fingerprint] = time.Now()
	}
	s.pruneLocked()
	s.wg.Add(1)
	s.mu.Unlock()

	s.emit(entry.task)
	go s.executeEntry(ctx, entry, depDone, opts.RequiresUI, opts.ResourceKey, runner)
	return entry.task, entry.done, entry, nil
}

func (s *CommandScheduler) executeEntry(
	ctx context.Context,
	entry *scheduledEntry,
	depDone <-chan struct{},
	requiresUI bool,
	resourceKey string,
	runner func(context.Context, *ScheduledTask) (Result, error),
) {
	defer s.wg.Done()
	defer close(entry.done)
	defer entry.cancel()

	// Wait on dependency if this task is chained after another.
	if depDone != nil {
		select {
		case <-depDone:
		case <-ctx.Done():
			s.finishEntry(entry, Result{}, ctx.Err())
			return
		}
	}

	// Acquire keyboard/mouse lock cleanly while remaining cancellable.
	if requiresUI {
		if err := lockCancellable(ctx, &s.kbMouseMu); err != nil {
			s.finishEntry(entry, Result{}, err)
			return
		}
		defer s.kbMouseMu.Unlock()
	}

	// Acquire per-app/resource serialization lock if needed.
	if resourceKey != "" {
		rm := s.resourceMutex(resourceKey)
		if err := lockCancellable(ctx, rm); err != nil {
			s.finishEntry(entry, Result{}, err)
			return
		}
		defer rm.Unlock()
	}

	s.mu.Lock()
	entry.task.Status = TaskRunning
	entry.task.StartedAt = time.Now().UTC()
	snapshot := entry.task
	s.mu.Unlock()
	s.emit(snapshot)

	res, err := invokeScheduledSafe(ctx, &snapshot, runner)
	if res.Confirmation != "" && ctx.Err() != nil {
		if err == nil {
			err = ctx.Err()
		}
		res = Result{}
	}
	s.mu.Lock()
	entry.task.Route = snapshot.Route
	entry.task.RouteMs = snapshot.RouteMs
	entry.task.ExecMs = snapshot.ExecMs
	s.mu.Unlock()
	s.finishEntry(entry, res, err)
}

func lockCancellable(ctx context.Context, mu *sync.Mutex) error {
	acquired := make(chan struct{})
	go func() {
		mu.Lock()
		select {
		case <-ctx.Done():
			mu.Unlock()
		default:
			close(acquired)
		}
	}()
	select {
	case <-acquired:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func invokeScheduledSafe(ctx context.Context, task *ScheduledTask, runner func(context.Context, *ScheduledTask) (Result, error)) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("command panicked: %v", r)
		}
	}()
	return runner(ctx, task)
}

func (s *CommandScheduler) finishEntry(entry *scheduledEntry, res Result, err error) {
	if err == nil && entry.cancel != nil {
		// Preserve non-cancelled completion cleanly.
	}
	s.mu.Lock()
	now := time.Now().UTC()
	entry.task.CompletedAt = now
	entry.task.TotalMs = now.Sub(entry.task.CreatedAt).Milliseconds()
	entry.result = res
	entry.err = err
	if entry.fingerprint != "" && s.activeFinger[entry.fingerprint] > 0 {
		s.activeFinger[entry.fingerprint]--
		if s.activeFinger[entry.fingerprint] == 0 {
			delete(s.activeFinger, entry.fingerprint)
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		entry.task.Status = TaskTimedOut
		entry.task.Error = "command timed out"
	case errors.Is(err, context.Canceled):
		entry.task.Status = TaskCancelled
		entry.task.Error = "cancelled"
	case err != nil:
		entry.task.Status = TaskFailed
		entry.task.Error = err.Error()
	case res.Confirmation != "":
		entry.task.Status = TaskAwaitingApproval
		entry.task.CompletedAt = time.Time{}
		entry.task.Error = ""
	default:
		entry.task.Status = TaskCompleted
		entry.task.Output = res.Output
	}
	snapshot := entry.task
	s.mu.Unlock()
	s.emit(snapshot)
}

// ResolveAwaitingApproval updates the command task that was paused for a
// confirmation. A second confirmation keeps it pending while a multi-step plan
// continues; final success or failure closes its lifecycle.
func (s *CommandScheduler) ResolveAwaitingApproval(command string, result Result, err error) bool {
	if s == nil {
		return false
	}
	fingerprint := commandFingerprint(command)
	s.mu.Lock()
	var entry *scheduledEntry
	for _, candidate := range s.tasks {
		if candidate.fingerprint != fingerprint || candidate.task.Status != TaskAwaitingApproval {
			continue
		}
		if entry == nil || candidate.task.CreatedAt.After(entry.task.CreatedAt) {
			entry = candidate
		}
	}
	if entry == nil {
		s.mu.Unlock()
		return false
	}
	now := time.Now().UTC()
	entry.result, entry.err = result, err
	entry.task.TotalMs = now.Sub(entry.task.CreatedAt).Milliseconds()
	switch {
	case result.Confirmation != "" && err == nil:
		entry.task.Status = TaskAwaitingApproval
		entry.task.CompletedAt = time.Time{}
		entry.task.Error = ""
	case errors.Is(err, context.DeadlineExceeded):
		entry.task.Status = TaskTimedOut
		entry.task.CompletedAt = now
		entry.task.Error = "approved task exceeded its time limit"
	case errors.Is(err, context.Canceled):
		entry.task.Status = TaskCancelled
		entry.task.CompletedAt = now
		entry.task.Error = "approved task was cancelled"
	case err != nil:
		entry.task.Status = TaskFailed
		entry.task.CompletedAt = now
		entry.task.Error = err.Error()
	default:
		entry.task.Status = TaskCompleted
		entry.task.CompletedAt = now
		entry.task.Error = ""
		entry.task.Output = result.Output
	}
	snapshot := entry.task
	s.mu.Unlock()
	s.emit(snapshot)
	return true
}

func (s *CommandScheduler) CancelAwaitingApproval(id string) error {
	if s == nil {
		return errors.New("task scheduler is unavailable")
	}
	s.mu.Lock()
	entry, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("task %q not found", id)
	}
	if entry.task.Status != TaskAwaitingApproval {
		s.mu.Unlock()
		return fmt.Errorf("task %q is not awaiting approval", id)
	}
	entry.task.Status = TaskCancelled
	entry.task.Error = "pending approval was cancelled"
	entry.task.CompletedAt = time.Now().UTC()
	snapshot := entry.task
	s.mu.Unlock()
	s.emit(snapshot)
	return nil
}

func (s *CommandScheduler) ExpireAwaitingApproval(id string) error {
	if s == nil {
		return errors.New("task scheduler is unavailable")
	}
	s.mu.Lock()
	entry, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("task %q not found", id)
	}
	if entry.task.Status != TaskAwaitingApproval {
		s.mu.Unlock()
		return fmt.Errorf("task %q is not awaiting approval", id)
	}
	entry.task.Status = TaskTimedOut
	entry.task.Error = "approval expired"
	entry.task.CompletedAt = time.Now().UTC()
	snapshot := entry.task
	s.mu.Unlock()
	s.emit(snapshot)
	return nil
}

func (s *CommandScheduler) CancelTask(id string) error {
	s.mu.Lock()
	entry, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("task %q not found", id)
	}
	if entry.task.Status != TaskQueued && entry.task.Status != TaskRunning {
		s.mu.Unlock()
		return fmt.Errorf("task %q is no longer active", id)
	}
	cancel := entry.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// CancelAll immediately cancels every queued and running task.
func (s *CommandScheduler) CancelAll() int {
	s.mu.Lock()
	cancels := make([]context.CancelFunc, 0)
	for _, entry := range s.tasks {
		if entry.task.Status == TaskQueued || entry.task.Status == TaskRunning {
			cancels = append(cancels, entry.cancel)
		}
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		if cancel != nil {
			cancel()
		}
	}
	return len(cancels)
}

func (s *CommandScheduler) List() []ScheduledTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ScheduledTask, 0, len(s.tasks))
	for _, entry := range s.tasks {
		out = append(out, entry.task)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *CommandScheduler) ActiveTaskID(command string) string {
	if s == nil {
		return ""
	}
	fingerprint := commandFingerprint(command)
	s.mu.Lock()
	defer s.mu.Unlock()
	var awaitingID string
	for id, entry := range s.tasks {
		if entry.fingerprint != fingerprint {
			continue
		}
		if entry.task.Status == TaskQueued || entry.task.Status == TaskRunning {
			return id
		}
		if entry.task.Status == TaskAwaitingApproval {
			awaitingID = id
		}
	}
	return awaitingID
}

func (s *CommandScheduler) pruneLocked() {
	if len(s.tasks) <= 100 {
		return
	}
	var finished []*scheduledEntry
	for _, entry := range s.tasks {
		if entry.task.Status != TaskQueued && entry.task.Status != TaskRunning && entry.task.Status != TaskAwaitingApproval {
			finished = append(finished, entry)
		}
	}
	sort.Slice(finished, func(i, j int) bool {
		return finished[i].task.CreatedAt.Before(finished[j].task.CreatedAt)
	})
	for _, entry := range finished {
		if len(s.tasks) <= 100 {
			break
		}
		delete(s.tasks, entry.task.ID)
	}
}

func (s *CommandScheduler) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.rootCancel()
		for _, entry := range s.tasks {
			if entry.cancel != nil {
				entry.cancel()
			}
		}
	}
	s.mu.Unlock()
	s.wg.Wait()
}
