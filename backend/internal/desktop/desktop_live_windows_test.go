package desktop

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLiveWindowsUIAFindsTemporaryWindow is an opt-in integration test for an
// interactive Windows session. The harness must point it at a disposable,
// visible test window by PID; ordinary CI remains isolated and deterministic.
func TestLiveWindowsUIAFindsTemporaryWindow(t *testing.T) {
	pidValue := os.Getenv("LISA_TEST_LIVE_WINDOWS_PID")
	if pidValue == "" {
		t.Skip("set LISA_TEST_LIVE_WINDOWS_PID to a disposable visible test window")
	}
	targetPID, err := strconv.ParseInt(pidValue, 10, 64)
	if err != nil || targetPID <= 0 {
		t.Fatalf("invalid live Windows test PID %q", pidValue)
	}
	expectedTitle := strings.TrimSpace(os.Getenv("LISA_TEST_LIVE_WINDOWS_TITLE"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := NewClient()
	var target WindowInfo
	seenPIDs := make([]int64, 0)
	var lastErr error
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for target.PID == 0 {
		windows, listErr := client.ListWindows(ctx)
		if listErr != nil {
			lastErr = listErr
		} else {
			seenPIDs = seenPIDs[:0]
			for _, window := range windows {
				seenPIDs = append(seenPIDs, window.PID)
				if window.PID != targetPID || window.Title == "" {
					continue
				}
				if expectedTitle != "" && window.Title != expectedTitle {
					continue
				}
				target = window
				break
			}
		}
		if target.PID != 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("live UIA window enumeration timed out; visible window PIDs: %v", seenPIDs)
		case <-deadline.C:
			if lastErr != nil {
				t.Fatalf("UIA did not find the titled test window for PID %d within 5s (last error: %v; visible window PIDs: %v)", targetPID, lastErr, seenPIDs)
			}
			t.Fatalf("UIA did not find a titled window for test PID %d within 5s (visible window PIDs: %v)", targetPID, seenPIDs)
		case <-ticker.C:
		}
	}
	if target.Title == "" {
		t.Fatalf("UIA returned an empty title for test PID %d", targetPID)
	}
	observed, err := client.ObserveWindowContext(ctx, target.Title, 20)
	if err != nil {
		t.Fatalf("live UIA context observation failed: %v", err)
	}
	if observed.Window.PID != targetPID {
		t.Fatalf("UIA observed the wrong process: pid=%d; want pid=%d", observed.Window.PID, targetPID)
	}
	if os.Getenv("LISA_TEST_LIVE_WINDOWS_EXPECT_TEXT") == "1" && strings.TrimSpace(observed.VisibleText) == "" && len(observed.Elements) == 0 {
		t.Fatal("live UIA returned no visible text or accessible elements for the test window")
	}
	boundedElements := 0
	for _, element := range observed.Elements {
		if element.Width > 0 && element.Height > 0 {
			boundedElements++
		}
	}
	if os.Getenv("LISA_TEST_LIVE_WINDOWS_EXPECT_ELEMENTS") == "1" && boundedElements == 0 {
		t.Fatal("live UIA returned no bounded accessible elements for the test window")
	}
	if os.Getenv("LISA_TEST_LIVE_WINDOWS_VERIFY_WINDOW_ACTIONS") == "1" {
		needsRestore := false
		t.Cleanup(func() {
			if !needsRestore {
				return
			}
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cleanupCancel()
			if err := client.WindowAction(cleanupCtx, "restore", target.Title); err != nil {
				t.Log("live UIA fixture restore cleanup could not be verified")
			}
		})
		needsRestore = true
		if err := client.WindowAction(ctx, "minimize", target.Title); err != nil {
			t.Fatal("live UIA minimize action could not be verified")
		}
		if err := client.WindowAction(ctx, "restore", target.Title); err != nil {
			t.Fatal("live UIA restore action could not be verified")
		}
		needsRestore = false
	}
	t.Logf("live Windows UIA verified test window pid=%d process=%q visibleTextCharacters=%d elements=%d boundedElements=%d", targetPID, target.Process, len([]rune(observed.VisibleText)), len(observed.Elements), boundedElements)
}
