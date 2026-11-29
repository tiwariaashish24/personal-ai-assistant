package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentDesktopPermissionsAndFileTerminalTools(t *testing.T) {
	assistant, root := newTestEngine(t)

	// 1. Grant all desktop permissions persistently.
	res, err := assistant.Execute("permission grant-all")
	if err != nil {
		t.Fatalf("permission grant-all failed: %v", err)
	}
	if !strings.Contains(res.Output, "Granted persistent") {
		t.Fatalf("unexpected grant-all output: %q", res.Output)
	}

	// 2. Test advanced file operations (copy, move, search).
	src := filepath.Join(root, "note.txt")
	if err := os.WriteFile(src, []byte("hello jarvis"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := assistant.runAITool("copy file", "manage_files_advanced", json.RawMessage(`{"action":"copy","source":"note.txt","destination":"sub/note-copy.txt"}`))
	if err != nil {
		t.Fatalf("copy failed: %v", err)
	}
	if !strings.Contains(out, "Copied") {
		t.Fatalf("unexpected copy output: %q", out)
	}
	out, err = assistant.runAITool("search files", "manage_files_advanced", json.RawMessage(`{"action":"search","pattern":"note-copy"}`))
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if !strings.Contains(out, "note-copy.txt") {
		t.Fatalf("expected note-copy.txt in search results, got %q", out)
	}

	// 3. Test terminal command execution and permission enforcement.
	out, err = assistant.runAITool("run command", "run_terminal_command", json.RawMessage(`{"command":"Write-Output 'jarvis-ok'"}`))
	if err != nil {
		t.Fatalf("run_terminal_command failed: %v", err)
	}
	if !strings.Contains(out, "jarvis-ok") {
		t.Fatalf("expected jarvis-ok, got %q", out)
	}

	if _, err := assistant.Execute("permission set terminal_command * deny"); err != nil {
		t.Fatalf("permission set deny failed: %v", err)
	}
	out, err = assistant.runAITool("run command", "run_terminal_command", json.RawMessage(`{"command":"Write-Output 'blocked'"}`))
	if err != nil {
		t.Fatalf("expected soft denial message, got error: %v", err)
	}
	if !strings.Contains(out, "not permitted") {
		t.Fatalf("expected permission denial message, got %q", out)
	}
}
