package desktop

import (
	"context"
	"path/filepath"
	"testing"

	"jarvis/internal/permissions"
)

func TestDiscoveryIndexFuzzyMatchAndPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "perm.db")
	store, err := permissions.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	runner := &fakeRunner{
		responses: map[string]map[string]any{
			"system/discover_apps": {
				"ok": true,
				"apps": []any{
					map[string]any{"name": "Visual Studio Code", "normalizedName": "visual studio code", "source": "start_menu", "execPath": `C:\Program Files\VSCode\Code.exe`, "processName": "Code"},
					map[string]any{"name": "WhatsApp", "normalizedName": "whatsapp", "source": "ms_store", "appId": "5319275A.WhatsAppDesktop_cv1g1gvanyjgm!App"},
					map[string]any{"name": "Microsoft Word", "normalizedName": "microsoft word", "source": "registry_uninstall", "execPath": `C:\Program Files\Office\WINWORD.EXE`, "processName": "WINWORD"},
					map[string]any{"name": "OBS Studio", "normalizedName": "obs studio", "source": "start_menu", "execPath": `C:\Program Files\obs-studio\bin\64bit\obs64.exe`, "processName": "obs64"},
				},
			},
		},
	}
	client := NewClientWithRunner(runner)
	idx := NewDiscoveryIndex(client, store)
	apps, err := idx.Refresh(context.Background())
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(apps) != 4 {
		t.Fatalf("expected 4 apps, got %d", len(apps))
	}

	for _, query := range []string{"vs code", "whatsapp", "word", "obs"} {
		found, ok := idx.FindApp(context.Background(), query)
		if !ok {
			t.Fatalf("expected to find app for %q", query)
		}
		if found.Name == "" {
			t.Fatalf("empty app name for %q", query)
		}
	}

	// Reload from SQLite store in a fresh index without runner
	idx2 := NewDiscoveryIndex(nil, store)
	found, ok := idx2.FindApp(context.Background(), "vscode")
	if !ok || found.ExecPath == "" {
		t.Fatalf("expected persisted app from sqlite cache, got ok=%v app=%+v", ok, found)
	}
}

func TestUIElementCacheAndEnsureRecovery(t *testing.T) {
	CacheUIElement("Notepad", "Save button", "Untitled - Notepad", UIElement{
		Name:         "Save",
		AutomationID: "btnSave",
		ControlType:  "Button",
	})
	cached, ok := CachedUIElement("notepad", "save button")
	if !ok || cached.Element.AutomationID != "btnSave" {
		t.Fatalf("expected cached UI element, got %+v", cached)
	}
	InvalidateUIElementCache("Notepad")
	if _, ok := CachedUIElement("notepad", "save button"); ok {
		t.Fatal("expected cache invalidation")
	}

	runner := &fakeRunner{
		responses: map[string]map[string]any{
			"generic/ensure_app": {"ok": true, "running": true, "visible": true, "window": "Calculator", "hwnd": float64(12345)},
			"generic/click":      {"ok": true, "clicked": "Seven", "method": "uia_mouse"},
			"generic/select":     {"ok": true, "selected": "Option 2", "method": "uia_mouse"},
			"generic/ocr":        {"ok": true, "text": "Hello World", "lines": []any{map[string]any{"text": "Hello World", "x": float64(10), "y": float64(20), "width": float64(100), "height": float64(20)}}},
		},
	}
	client := NewClientWithRunner(runner)
	ensured, err := client.EnsureAppReady(context.Background(), AppEntry{Name: "Calculator"}, 2000)
	if err != nil || !ensured.Running || ensured.HWND != 12345 {
		t.Fatalf("ensure failed: %+v err=%v", ensured, err)
	}
	clicked, err := client.ClickElement(context.Background(), "Calculator", "Seven", "", 0, true)
	if err != nil || clicked == "" {
		t.Fatalf("click failed: %v", err)
	}
	selected, err := client.SelectOption(context.Background(), "Calculator", "", 2)
	if err != nil || selected == "" {
		t.Fatalf("select failed: %v", err)
	}
	ocr, err := client.RunOCR(context.Background(), "Calculator")
	if err != nil || ocr.Text != "Hello World" || len(ocr.Lines) != 1 {
		t.Fatalf("ocr failed: %+v err=%v", ocr, err)
	}
}
