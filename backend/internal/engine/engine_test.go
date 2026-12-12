package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("LISA_DB_PATH", filepath.Join(t.TempDir(), "permissions.db"))
	t.Setenv("LISA_DISABLE_DESKTOP_WATCHER", "1")
	assistant, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := assistant.Close(); err != nil {
			t.Errorf("close assistant: %v", err)
		}
	})
	return assistant, root
}

func TestAgentDashboardSnapshotUsesEmptyCollections(t *testing.T) {
	assistant, _ := newTestEngine(t)
	snapshot, err := assistant.AgentDashboardSnapshot(100)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Tasks == nil || snapshot.Approvals == nil || snapshot.Tools == nil {
		t.Fatalf("dashboard collections must serialize as arrays, got tasks=%#v approvals=%#v tools=%#v", snapshot.Tasks, snapshot.Approvals, snapshot.Tools)
	}
}

func TestFileCommands(t *testing.T) {
	assistant, root := newTestEngine(t)

	for _, input := range []string{
		`create "notes file.txt" "hello world"`,
		`append "notes file.txt" " again"`,
	} {
		if _, err := assistant.Execute(input); err != nil {
			t.Fatalf("Execute(%q): %v", input, err)
		}
	}

	result, err := assistant.Execute(`read "notes file.txt"`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "hello world again" {
		t.Fatalf("read returned %q", result.Output)
	}

	result, err = assistant.Execute(`delete "notes file.txt"`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Confirmation == "" {
		t.Fatal("expected a confirmation before moving a file to trash")
	}
	if _, err := os.Stat(filepath.Join(root, "notes file.txt")); err != nil {
		t.Fatalf("file was deleted before confirmation: %v", err)
	}
	result, err = assistant.ExecuteConfirmed(`delete "notes file.txt"`)
	if err != nil {
		t.Fatal(err)
	}
	_, confirmationID, ok := strings.Cut(result.Output, "ID: ")
	if !ok || len(confirmationID) != 32 {
		t.Fatalf("delete result did not include a recoverable trash id: %q", result.Output)
	}
	if _, err := os.Stat(filepath.Join(root, "notes file.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected file to be moved to trash, stat error: %v", err)
	}
	if _, err := assistant.Execute(`create "notes file.txt" replacement`); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.Execute("restore " + confirmationID); err == nil {
		t.Fatal("expected restore to refuse overwriting an existing file")
	}
	if err := os.Remove(filepath.Join(root, "notes file.txt")); err != nil {
		t.Fatal(err)
	}
	trash, err := assistant.Execute("trash")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(trash.Output, confirmationID) {
		t.Fatalf("trash listing did not include id %q: %s", confirmationID, trash.Output)
	}
	restored, err := assistant.Execute("restore " + confirmationID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Output != "Restored notes file.txt." {
		t.Fatalf("restore returned %q", restored.Output)
	}
	content, err := os.ReadFile(filepath.Join(root, "notes file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "hello world again" {
		t.Fatalf("restored file contains %q", content)
	}
}

func TestCreateBytesPreservesBinaryFileContents(t *testing.T) {
	assistant, root := newTestEngine(t)
	want := []byte{0, 0xff, 0x80, 'J', 'A', 'R', 'V', 'I', 'S'}
	if _, err := assistant.createBytes("attachment.pdf", want); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "attachment.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("written bytes = %v, want %v", got, want)
	}
}

func TestListFilesIsWorkspaceBoundAndHidesManagedTrash(t *testing.T) {
	assistant, root := newTestEngine(t)
	if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("private contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, trashDirectory), 0700); err != nil {
		t.Fatal(err)
	}

	result, err := assistant.Execute("list")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"docs", "notes.txt"} {
		if !strings.Contains(result.Output, expected) {
			t.Fatalf("listing omitted %q: %s", expected, result.Output)
		}
	}
	for _, unexpected := range []string{"private contents", trashDirectory} {
		if strings.Contains(result.Output, unexpected) {
			t.Fatalf("listing exposed %q: %s", unexpected, result.Output)
		}
	}

	result, err = assistant.Execute(`list "docs"`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "Contents of docs:") || !strings.Contains(result.Output, "(empty)") {
		t.Fatalf("unexpected empty-directory listing: %s", result.Output)
	}
	if _, err := assistant.Execute("list .."); err == nil {
		t.Fatal("expected listing outside the workspace to be rejected")
	}

	output, err := assistant.runAITool("list files", "list_files", []byte(`{"directory":"."}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "notes.txt") || strings.Contains(output, "private contents") {
		t.Fatalf("AI listing returned unexpected content: %s", output)
	}
}

func TestCreateDirectoryIsWorkspaceBound(t *testing.T) {
	assistant, root := newTestEngine(t)
	if err := os.Mkdir(filepath.Join(root, "parent"), 0700); err != nil {
		t.Fatal(err)
	}

	result, err := assistant.Execute(`mkdir "parent/new folder"`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "Created folder parent/new folder." {
		t.Fatalf("unexpected result: %s", result.Output)
	}
	info, err := os.Stat(filepath.Join(root, "parent", "new folder"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatal("created path is not a directory")
	}
	if _, err := assistant.Execute("mkdir ../outside"); err == nil {
		t.Fatal("expected directory creation outside the workspace to be rejected")
	}
	if _, err := assistant.Execute(`mkdir "parent/new folder"`); err == nil {
		t.Fatal("expected existing directory creation to fail")
	}

	output, err := assistant.runAITool("create a folder", "create_directory", []byte(`{"directory":"parent/ai-folder"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "Created folder") {
		t.Fatalf("unexpected AI tool result: %s", output)
	}
}

func TestReadNeedsApprovedFolderAndCanBeRevoked(t *testing.T) {
	assistant, _ := newTestEngine(t)
	folder := t.TempDir()
	path := filepath.Join(folder, "private.txt")
	if err := os.WriteFile(path, []byte("approved"), 0600); err != nil {
		t.Fatal(err)
	}
	quotedPath := `"` + path + `"`
	if _, err := assistant.Execute("read " + quotedPath); err == nil {
		t.Fatal("expected unapproved folder read to be rejected")
	}
	if _, err := assistant.Execute(`permission read add "` + folder + `"`); err != nil {
		t.Fatal(err)
	}
	result, err := assistant.Execute("read " + quotedPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "approved" {
		t.Fatalf("read returned %q", result.Output)
	}
	if _, err := assistant.Execute(`permission read remove "` + folder + `"`); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.Execute("read " + quotedPath); err == nil {
		t.Fatal("expected revoked folder read to be rejected")
	}
}

func TestInternalTrashCannotBeManagedAsWorkspaceFile(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if _, err := assistant.Execute(`create .lisa-trash/file.txt content`); err == nil {
		t.Fatal("expected direct file creation in internal trash to be rejected")
	}
}

func TestDeleteRefusesUnrecognizedExistingTrashDirectory(t *testing.T) {
	assistant, root := newTestEngine(t)
	trashRoot := filepath.Join(root, trashDirectory)
	if err := os.Mkdir(trashRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.Execute("delete keep.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.ExecuteConfirmed("delete keep.txt"); err == nil {
		t.Fatal("expected deletion to reject an unrecognized trash directory")
	}
	if content, err := os.ReadFile(filepath.Join(root, "keep.txt")); err != nil || string(content) != "keep" {
		t.Fatalf("original file was changed: %q, %v", content, err)
	}
}

func TestFileCommandsRejectPathsOutsideWorkspace(t *testing.T) {
	assistant, root := newTestEngine(t)
	outside := filepath.Join(filepath.Dir(root), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	if _, err := assistant.Execute(`read ../outside.txt`); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
	if _, err := assistant.Execute(`create ../outside.txt "changed"`); err == nil {
		t.Fatal("expected create outside workspace to be rejected")
	}
}

func TestFileCommandsRejectSymlinkEscape(t *testing.T) {
	assistant, root := newTestEngine(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := assistant.Execute(`read link.txt`); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestAdvancedFilePathResolutionRejectsSymlinkedParentEscape(t *testing.T) {
	assistant, root := newTestEngine(t)
	outsideRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideRoot, "private.txt"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideRoot, filepath.Join(root, "linked-folder")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := assistant.resolvePermittedDesktopPath(filepath.Join("linked-folder", "private.txt")); err == nil {
		t.Fatal("expected advanced file path resolver to reject a symlinked path escaping the workspace")
	}
}

func TestAdvancedFileOperationsAreCancelableAndDoNotOverwrite(t *testing.T) {
	assistant, root := newTestEngine(t)
	source := filepath.Join(root, "source.txt")
	destination := filepath.Join(root, "destination.txt")
	if err := os.WriteFile(source, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.runAdvancedFileOpContext(context.Background(), "copy", "source.txt", "destination.txt", ""); err == nil {
		t.Fatal("expected existing copy destination to be rejected")
	}
	if current, err := os.ReadFile(destination); err != nil || string(current) != "keep" {
		t.Fatalf("existing copy destination changed: %q, err=%v", current, err)
	}
	if _, err := assistant.runAdvancedFileOpContext(context.Background(), "move", "source.txt", "destination.txt", ""); err == nil {
		t.Fatal("expected existing move destination to be rejected")
	}
	if current, err := os.ReadFile(source); err != nil || string(current) != "source" {
		t.Fatalf("move source changed after refused overwrite: %q, err=%v", current, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := assistant.runAdvancedFileOpContext(ctx, "copy", "source.txt", "new-copy.txt", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled file copy error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "new-copy.txt")); !os.IsNotExist(err) {
		t.Fatalf("cancelled file copy created a destination: err=%v", err)
	}
}

func TestCommandsAndAppAllowlist(t *testing.T) {
	assistant, _ := newTestEngine(t)
	launched := ""
	assistant.launch = func(name string, _ ...string) error {
		launched = name
		return nil
	}

	if _, err := assistant.Execute("open vscode"); err != nil {
		t.Fatal(err)
	}
	if launched != "vscode" {
		t.Fatalf("launched %q, want vscode", launched)
	}
	if _, err := assistant.Execute("open edge"); err != nil {
		t.Fatal(err)
	}
	if launched != "edge" {
		t.Fatalf("launched %q, want edge", launched)
	}
	if _, err := assistant.Execute("open nonexistent_unknown_app_xyz"); err == nil {
		t.Fatal("expected unknown uninstalled app to be rejected")
	}
	if _, err := assistant.Execute("run whoami"); !errors.Is(err, ErrUnknownCommand) {
		t.Fatalf("expected unknown command error, got %v", err)
	}
}

func TestBrowseOpensOnlyHTTPAndHTTPSURLs(t *testing.T) {
	assistant, _ := newTestEngine(t)
	opened := ""
	assistant.openURL = func(value string) error {
		opened = value
		return nil
	}
	assistant.launch = func(name string, args ...string) error {
		if name == "edge" && len(args) == 1 {
			opened = args[0]
			return nil
		}
		return errors.New("unexpected browser launch")
	}

	if _, err := assistant.Execute(`browse "https://example.com/path?q=lisa"`); err != nil {
		t.Fatal(err)
	}
	if opened != "https://example.com/path?q=lisa" {
		t.Fatalf("opened %q", opened)
	}
	if _, err := assistant.Execute(`browse edge "https://example.net"`); err != nil {
		t.Fatal(err)
	}
	if opened != "https://example.net" {
		t.Fatalf("selected browser opened %q", opened)
	}
	if _, err := assistant.Execute("browse javascript:alert(1)"); err == nil {
		t.Fatal("expected non-web URL scheme to be rejected")
	}
	if _, err := assistant.Execute("browse https://"); err == nil {
		t.Fatal("expected URL without a host to be rejected")
	}

	output, err := assistant.runAITool("open the example site", "open_website", []byte(`{"url":"https://example.org","browser":"edge"}`))
	if err != nil {
		t.Fatal(err)
	}
	if opened != "https://example.org" || !strings.Contains(output, "in edge") {
		t.Fatalf("unexpected AI browser result: %q, %q", output, opened)
	}
	if _, err := assistant.runAITool("open website", "open_website", []byte(`{"url":"file:///C:/Windows/win.ini"}`)); err == nil {
		t.Fatal("expected AI tool to reject file URLs")
	}
	if _, err := assistant.Execute(`read "unfinished`); err == nil {
		t.Fatal("expected unclosed quote error")
	}
}

func TestSystemCommand(t *testing.T) {
	assistant, _ := newTestEngine(t)
	result, err := assistant.Execute("system")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"CPU:", "RAM:", "Battery:"} {
		if !strings.Contains(result.Output, label) {
			t.Errorf("system output %q missing %q", result.Output, label)
		}
	}
}

func TestHindiCommands(t *testing.T) {
	assistant, root := newTestEngine(t)
	assistant.launch = func(name string, _ ...string) error {
		if name != "chrome" {
			t.Fatalf("launch called for %q", name)
		}
		return nil
	}

	if _, err := assistant.Execute("क्रोम खोलो"); err != nil {
		t.Fatal(err)
	}
	if _, err := assistant.Execute("फाइल बनाओ नोट्स.txt नमस्ते दुनिया"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, "नोट्स.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "नमस्ते दुनिया" {
		t.Fatalf("file contains %q", content)
	}
	result, err := assistant.Execute("फाइल पढ़ो नोट्स.txt")
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "नमस्ते दुनिया" {
		t.Fatalf("read returned %q", result.Output)
	}
}
