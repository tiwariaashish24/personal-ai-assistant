package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalVoiceShortcutOnlyAllowsNonSubmittingEdits(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"Control + S", "ctrl+s"},
		{"ctrl+shift+up", "ctrl+shift+up"},
		{"ctrl+shift+left", "ctrl+shift+left"},
		{"ctrl+z", "ctrl+z"},
		{"ctrl+c", "ctrl+c"},
		{"ctrl+v", "ctrl+v"},
		{"enter", ""},
		{"alt+f4", ""},
		{"ctrl+enter", ""},
	} {
		if got := canonicalVoiceShortcut(test.input); got != test.want {
			t.Errorf("canonicalVoiceShortcut(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestVoiceFileSearchMatchesFilenameWordsAcrossSeparators(t *testing.T) {
	if !fileNameMatches("quarterly-report_2026.docx", "Quarterly report") {
		t.Fatal("search should match words separated by punctuation")
	}
	if fileNameMatches("quarterly-summary.docx", "quarterly report") {
		t.Fatal("search should require every query word")
	}
}

func TestVoiceSearchUsesOnlyGrantedFolderNames(t *testing.T) {
	assistant, root := newTestEngine(t)
	if err := os.Mkdir(filepath.Join(root, "documents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "documents", "quarterly-report.docx"), []byte("private body text"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := assistant.findApprovedFiles(context.Background(), "quarterly-report")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "quarterly-report.docx") || strings.Contains(result.Output, "private body text") {
		t.Fatalf("search should return a permitted matching path without reading contents: %q", result.Output)
	}

	if err := assistant.permissions.Set("read_file", root, "deny"); err != nil {
		t.Fatal(err)
	}
	result, err = assistant.findApprovedFiles(context.Background(), "quarterly-report")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Output, "quarterly-report.docx") {
		t.Fatalf("search exposed a filename under a denied folder: %q", result.Output)
	}
}

func TestOpenApprovedFileRequiresReadGrantAndDispatchesFileURI(t *testing.T) {
	assistant, root := newTestEngine(t)
	path := filepath.Join(root, "notes with spaces.md")
	if err := os.WriteFile(path, []byte("local notes"), 0600); err != nil {
		t.Fatal(err)
	}
	var opened string
	assistant.openURL = func(value string) error { opened = value; return nil }
	result, err := assistant.openApprovedFile(context.Background(), "open-file-test", path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "could not be independently verified") || !strings.Contains(opened, "notes%20with%20spaces.md") {
		t.Fatalf("open result/URI = %q / %q", result.Output, opened)
	}
	if err := assistant.permissions.Set("read_file", root, "deny"); err != nil {
		t.Fatal(err)
	}
	opened = ""
	if _, err := assistant.openApprovedFile(context.Background(), "open-file-denied", path); err == nil {
		t.Fatal("expected opening a denied folder file to fail")
	}
	if opened != "" {
		t.Fatal("denied file was dispatched to the OS opener")
	}
}

func TestOpenMatchingFileOpensOnlyOneUnambiguousGrantedMatch(t *testing.T) {
	assistant, root := newTestEngine(t)
	first := filepath.Join(root, "quarterly-report.docx")
	if err := os.WriteFile(first, []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}
	opened := ""
	assistant.openURL = func(value string) error { opened = value; return nil }
	result, err := assistant.ExecuteDesktopVoiceAction(context.Background(), DesktopVoiceAction{
		OperationID: "open-one-match", Action: "open_matching_file", Target: "quarterly report",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if opened == "" || !strings.Contains(opened, "quarterly-report.docx") {
		t.Fatalf("expected the unique approved document to be opened, got %q", opened)
	}

	second := filepath.Join(root, "quarterly-report-final.docx")
	if err := os.WriteFile(second, []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}
	opened = ""
	result, err = assistant.ExecuteDesktopVoiceAction(context.Background(), DesktopVoiceAction{
		OperationID: "open-two-matches", Action: "open_matching_file", Target: "quarterly report",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if opened != "" || !strings.Contains(result.Output, "More than one possible file") {
		t.Fatalf("ambiguous file search should ask for a specific path, got opened=%q result=%q", opened, result.Output)
	}
}

func TestOpenMatchingFileHandlesNoMatchWithoutPanicking(t *testing.T) {
	assistant, _ := newTestEngine(t)
	result, err := assistant.ExecuteDesktopVoiceAction(context.Background(), DesktopVoiceAction{
		OperationID: "open-no-match", Action: "open_matching_file", Target: "missing report",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "No matching filenames") {
		t.Fatalf("unexpected no-match result: %q", result.Output)
	}
}

func TestVoiceFolderSearchAndOpenStayWithinReadGrants(t *testing.T) {
	assistant, root := newTestEngine(t)
	allowed := filepath.Join(root, "invoices")
	denied := filepath.Join(root, "private", "invoices")
	for _, folder := range []string{allowed, denied} {
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := assistant.permissions.Set("read_file", filepath.Join(root, "private"), "deny"); err != nil {
		t.Fatal(err)
	}
	result, err := assistant.findApprovedFolders(context.Background(), "invoices")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, allowed) || strings.Contains(result.Output, denied) {
		t.Fatalf("folder search did not respect read grants: %q", result.Output)
	}

	opened := ""
	assistant.openURL = func(value string) error { opened = value; return nil }
	result, err = assistant.ExecuteDesktopVoiceAction(context.Background(), DesktopVoiceAction{
		OperationID: "open-invoices-folder", Action: "open_matching_folder", Target: "invoices",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if opened == "" || !strings.Contains(opened, "invoices") || !strings.Contains(result.Output, "could not be independently verified") {
		t.Fatalf("expected the unique approved folder to be handed to Explorer, got %q / %q", opened, result.Output)
	}
	if _, err := assistant.openApprovedFolder(context.Background(), "denied-folder", denied); err == nil {
		t.Fatal("opening a denied folder should be refused")
	}
}

func TestVoiceDocumentExtensionAllowlistExcludesExecutableAndMacroFiles(t *testing.T) {
	for _, extension := range []string{".docx", ".pdf", ".xlsx", ".pptx", ".go", ".png"} {
		if !isOpenableDocument(extension) {
			t.Errorf("%s should be openable", extension)
		}
	}
	for _, extension := range []string{".exe", ".ps1.exe", ".docm", ".xlsm", ".bat"} {
		if isOpenableDocument(extension) {
			t.Errorf("%s should not be openable", extension)
		}
	}
}

func TestDesktopVoiceActionRejectsUnknownActionWithoutExecutingIt(t *testing.T) {
	assistant, _ := newTestEngine(t)
	_, err := assistant.ExecuteDesktopVoiceAction(context.Background(), DesktopVoiceAction{
		OperationID: "test", Action: "run_shell", Text: "whoami",
	}, false)
	if err == nil || !strings.Contains(err.Error(), "unsupported desktop voice action") {
		t.Fatalf("unexpected response for unregistered action: %v", err)
	}
}
