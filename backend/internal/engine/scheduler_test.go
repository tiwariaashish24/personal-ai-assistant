package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lisa/internal/desktop"
)

func TestConcurrentSchedulerEnforcesGlobalExecutionLimit(t *testing.T) {
	scheduler := NewCommandScheduler(nil)
	defer scheduler.Close()
	done := make([]<-chan struct{}, 0, maxConcurrentAssistantTasks)
	for index := 0; index < maxConcurrentAssistantTasks; index++ {
		task, taskDone, _, err := scheduler.Submit(SubmitOptions{Command: fmt.Sprintf("limited task %d", index), SkipDedup: true}, func(ctx context.Context, _ *ScheduledTask) (Result, error) {
			<-ctx.Done()
			return Result{}, ctx.Err()
		})
		if err != nil {
			t.Fatalf("submit task %d: %v", index, err)
		}
		if task.ID == "" {
			t.Fatal("scheduler returned an empty task id")
		}
		done = append(done, taskDone)
	}
	const overflowCommand = "retry after execution capacity frees"
	if _, _, _, err := scheduler.Submit(SubmitOptions{Command: overflowCommand}, func(context.Context, *ScheduledTask) (Result, error) {
		return Result{}, nil
	}); !errors.Is(err, ErrExecutionLimitReached) {
		t.Fatalf("overflow task error = %v", err)
	}
	if scheduler.CancelAll() != maxConcurrentAssistantTasks {
		t.Fatal("expected all active tasks to be cancelled")
	}
	for _, taskDone := range done {
		<-taskDone
	}
	_, retryDone, _, err := scheduler.Submit(SubmitOptions{Command: overflowCommand}, func(context.Context, *ScheduledTask) (Result, error) {
		return Result{Output: "accepted after capacity freed"}, nil
	})
	if err != nil {
		t.Fatalf("previously rejected command was incorrectly deduplicated: %v", err)
	}
	<-retryDone
}

func TestSchedulerParallelExecutionAndDuplicatePrevention(t *testing.T) {
	var events []TaskStatus
	var eventsMu sync.Mutex
	s := NewCommandScheduler(func(st ScheduledTask) {
		eventsMu.Lock()
		events = append(events, st.Status)
		eventsMu.Unlock()
	})
	defer s.Close()
	s.dedupWindow = 20 * time.Millisecond

	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	runSlow := func(ctx context.Context, _ *ScheduledTask) (Result, error) {
		cur := concurrent.Add(1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			concurrent.Add(-1)
			return Result{}, ctx.Err()
		}
		concurrent.Add(-1)
		return Result{Output: "ok"}, nil
	}

	_, d1, _, err := s.Submit(SubmitOptions{Command: "open notepad"}, runSlow)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	time.Sleep(35 * time.Millisecond)
	// A repeated command stays suppressed even after the debounce window while
	// its original task is still running.
	if _, _, _, dupErr := s.Submit(SubmitOptions{Command: "open notepad."}, runSlow); dupErr == nil {
		t.Fatal("expected duplicate command to be suppressed")
	}
	// Independent second command runs in parallel
	_, d2, _, err := s.Submit(SubmitOptions{Command: "open calculator"}, runSlow)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	close(release)
	<-d1
	<-d2

	if maxConcurrent.Load() < 2 {
		t.Fatalf("expected parallel execution (>=2 concurrent), got %d", maxConcurrent.Load())
	}
	eventsMu.Lock()
	hasRunning := false
	hasCompleted := false
	for _, ev := range events {
		if ev == TaskRunning {
			hasRunning = true
		}
		if ev == TaskCompleted {
			hasCompleted = true
		}
	}
	eventsMu.Unlock()
	if !hasRunning || !hasCompleted {
		t.Fatalf("expected running and completed task events, got %v", events)
	}
}

func TestSchedulerTracksResumesAndCancelsApprovalWaits(t *testing.T) {
	s := NewCommandScheduler(nil)
	defer s.Close()
	task, done, entry, err := s.Submit(SubmitOptions{Command: "sensitive plan"}, func(context.Context, *ScheduledTask) (Result, error) {
		return Result{Confirmation: "Confirm this action"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if entry.task.Status != TaskAwaitingApproval {
		t.Fatalf("task status while awaiting approval = %q", entry.task.Status)
	}
	if !s.ResolveAwaitingApproval(task.Command, Result{Confirmation: "Confirm next action"}, nil) || entry.task.Status != TaskAwaitingApproval {
		t.Fatalf("second approval did not retain waiting state: %+v", entry.task)
	}
	if !s.ResolveAwaitingApproval(task.Command, Result{Output: "all steps complete"}, nil) || entry.task.Status != TaskCompleted || entry.task.Output != "all steps complete" {
		t.Fatalf("approved plan did not complete: %+v", entry.task)
	}

	cancelled, cancelDone, cancelEntry, err := s.Submit(SubmitOptions{Command: "another sensitive plan"}, func(context.Context, *ScheduledTask) (Result, error) {
		return Result{Confirmation: "Confirm this action"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	<-cancelDone
	if err := s.CancelAwaitingApproval(cancelled.ID); err != nil || cancelEntry.task.Status != TaskCancelled {
		t.Fatalf("cancel awaiting approval: status=%q err=%v", cancelEntry.task.Status, err)
	}
}

func TestSchedulerDependentChainAndCancellation(t *testing.T) {
	s := NewCommandScheduler(nil)
	defer s.Close()

	var order []string
	var mu sync.Mutex
	t1, _, _, err := s.Submit(SubmitOptions{Command: "step 1"}, func(ctx context.Context, _ *ScheduledTask) (Result, error) {
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		order = append(order, "first")
		mu.Unlock()
		return Result{Output: "1"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, d2, _, err := s.Submit(SubmitOptions{Command: "step 2", DependsOn: t1.ID}, func(ctx context.Context, _ *ScheduledTask) (Result, error) {
		mu.Lock()
		order = append(order, "second")
		mu.Unlock()
		return Result{Output: "2"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	<-d2
	if strings.Join(order, ",") != "first,second" {
		t.Fatalf("dependent execution order = %v, want [first second]", order)
	}

	// Cancellation test
	started := make(chan struct{})
	tLong, dLong, entryLong, err := s.Submit(SubmitOptions{Command: "long work", SkipDedup: true}, func(ctx context.Context, _ *ScheduledTask) (Result, error) {
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if err := s.CancelTask(tLong.ID); err != nil {
		t.Fatal(err)
	}
	<-dLong
	if entryLong.task.Status != TaskCancelled {
		t.Fatalf("expected cancelled status, got %q", entryLong.task.Status)
	}
	if err := s.CancelTask(tLong.ID); err == nil {
		t.Fatal("completed task was still reported cancellable")
	}
}

func TestContextualCommandsUndoAndIncompleteGate(t *testing.T) {
	assistant, root := newTestEngine(t)

	for _, incomplete := range []string{"open", "navigate to", "send message to", "move this file to", "play"} {
		if !IsIncompleteTranscript(incomplete) {
			t.Fatalf("expected %q to be gated as incomplete", incomplete)
		}
	}
	if IsIncompleteTranscript("open notepad") {
		t.Fatal("complete command flagged as incomplete")
	}

	// Create + rename + undo via DesktopContext
	if _, err := assistant.Execute(`create draft.txt "hello"`); err != nil {
		t.Fatal(err)
	}
	res, handled, err := assistant.tryFastLocalCommand("rename it to renamed.txt")
	if !handled || err != nil {
		t.Fatalf("contextual rename failed: handled=%v err=%v out=%q", handled, err, res.Output)
	}
	if _, statErr := os.Stat(filepath.Join(root, "renamed.txt")); statErr != nil {
		t.Fatalf("expected renamed.txt to exist: %v", statErr)
	}
	res, handled, err = assistant.tryFastLocalCommand("undo the last action")
	if !handled || err != nil {
		t.Fatalf("undo failed: handled=%v err=%v", handled, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "draft.txt")); statErr != nil {
		t.Fatalf("expected draft.txt restored by undo: %v", statErr)
	}

	// Seed dynamic discovery and test launching an arbitrary discovered app + audit log
	assistant.discovery.Seed([]desktop.AppEntry{{
		Name:           "Obsidian Notes",
		NormalizedName: "obsidian notes",
		Source:         "start_menu",
		ExecPath:       `C:\Nonexistent\Obsidian.exe`,
		ProcessName:    "Obsidian",
	}})
	if _, ok := assistant.discovery.FindCachedApp("obsidian notes"); !ok {
		t.Fatal("expected seeded app in discovery index")
	}

	scheduledRes, err := assistant.ExecuteScheduled("what time is it", false, true, nil)
	if err != nil || !strings.Contains(scheduledRes.Output, "The current time is") {
		t.Fatalf("ExecuteScheduled time failed: %+v err=%v", scheduledRes, err)
	}
	auditRes, err := assistant.Execute("audit 5")
	if err != nil || !strings.Contains(auditRes.Output, "what time is it") {
		t.Fatalf("expected audit log to contain scheduled command, got %q err=%v", auditRes.Output, err)
	}

	// Emergency stop test via ExecuteScheduled
	stopRes, err := assistant.ExecuteScheduled("stop", false, true, nil)
	if err != nil || !strings.Contains(stopRes.Output, "Stopped") {
		t.Fatalf("emergency stop failed: %+v err=%v", stopRes, err)
	}
}

func BenchmarkFastLocalRouter(b *testing.B) {
	root := b.TempDir()
	b.Setenv("LISA_DB_PATH", filepath.Join(b.TempDir(), "bench.db"))
	b.Setenv("LISA_DISABLE_DESKTOP_WATCHER", "1")
	assistant, err := New(root)
	if err != nil {
		b.Fatal(err)
	}
	defer assistant.Close()
	assistant.launch = func(string, ...string) error { return nil }
	assistant.openURL = func(string) error { return nil }

	commands := []string{
		"what time is it",
		"open youtube in chrome and play lofi",
		"send message on whatsapp some one",
		"open notepad",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = assistant.tryFastLocalCommand(commands[i%len(commands)])
	}
}
