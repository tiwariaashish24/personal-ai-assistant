//go:build windows

package documents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowsOCRScriptParsesAsPowerShell(t *testing.T) {
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Skip("Windows PowerShell is unavailable")
	}
	scriptPath := filepath.Join(t.TempDir(), "lisa-document-ocr.ps1")
	if err := os.WriteFile(scriptPath, []byte(windowsOCRScript), 0o600); err != nil {
		t.Fatal(err)
	}
	command := `$tokens = $null; $parseErrors = $null; [void][System.Management.Automation.Language.Parser]::ParseFile($env:LISA_OCR_SCRIPT_CHECK, [ref]$tokens, [ref]$parseErrors); if ($parseErrors.Count -gt 0) { $parseErrors | ForEach-Object { [Console]::Error.WriteLine($_.Message) }; exit 1 }`
	cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", command)
	cmd.Env = append(os.Environ(), "LISA_OCR_SCRIPT_CHECK="+scriptPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("embedded PowerShell OCR script did not parse: %v: %s", err, output)
	}
}

func TestWindowsOCRRuntimeIfOptedIn(t *testing.T) {
	if os.Getenv("LISA_TEST_WINDOWS_OCR") != "1" {
		t.Skip("set LISA_TEST_WINDOWS_OCR=1 to exercise installed Windows OCR runtime")
	}
	_, err := (windowsOCR{}).Image(context.Background(), "probe.png", testPNG(t, 8, 8))
	if err != nil {
		t.Fatalf("Windows OCR runtime could not process a local PNG: %v", err)
	}
}
