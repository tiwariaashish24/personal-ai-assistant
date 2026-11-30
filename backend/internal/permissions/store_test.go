package permissions

import (
	"path/filepath"
	"testing"
)

func TestPermissionDecisionsPersistAndUseMostSpecificReadFolder(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "permissions.db")
	workspace := filepath.Join(t.TempDir(), "workspace")
	approvedFolder := filepath.Join(t.TempDir(), "approved")
	nestedFolder := filepath.Join(approvedFolder, "private")

	store, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Initialize(workspace); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("read_file", approvedFolder, Allow); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("read_file", nestedFolder, Deny); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Initialize(workspace); err != nil {
		t.Fatal(err)
	}

	decision, err := store.ReadFolderDecision(filepath.Join(approvedFolder, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if decision != Allow {
		t.Fatalf("approved folder decision = %q, want allow", decision)
	}
	decision, err = store.ReadFolderDecision(filepath.Join(nestedFolder, "secret.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if decision != Deny {
		t.Fatalf("nested folder decision = %q, want deny", decision)
	}
	decision, err = store.Decision("delete_file", workspace)
	if err != nil {
		t.Fatal(err)
	}
	if decision != Confirm {
		t.Fatalf("delete decision = %q, want confirm", decision)
	}

	if err := store.RecordAudit(AuditEntry{
		Action:    "open_app",
		Target:    "notepad",
		Decision:  Allow,
		Status:    "completed",
		LatencyMs: 12,
	}); err != nil {
		t.Fatal(err)
	}
	audit, err := store.ListAudit(10)
	if err != nil || len(audit) != 1 || audit[0].Target != "notepad" {
		t.Fatalf("unexpected audit entries: %+v, err=%v", audit, err)
	}
	if err := store.SaveAppCache([]CachedApp{{
		Name:           "Notepad",
		NormalizedName: "notepad",
		Source:         "system32",
		ExecPath:       `C:\Windows\System32\notepad.exe`,
	}}); err != nil {
		t.Fatal(err)
	}
	cached, err := store.LoadAppCache()
	if err != nil || len(cached) != 1 || cached[0].ExecPath == "" {
		t.Fatalf("unexpected cached apps: %+v, err=%v", cached, err)
	}
	if err := store.Revoke("open_app", "*"); err != nil {
		t.Fatal(err)
	}
	if revoked, _ := store.Decision("open_app", "*"); revoked != Deny {
		t.Fatalf("expected revoked decision deny, got %q", revoked)
	}
}
