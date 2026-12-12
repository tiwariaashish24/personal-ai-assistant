package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAgentTaskStorePersistsLifecycleWithoutPrivatePayload(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	store, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC()
	task := ScheduledTask{
		ID: "cmd-test-1", Command: `send WhatsApp to Mom "private phrase 8675309"`,
		Status: TaskQueued, Priority: PriorityNormal, CreatedAt: created,
	}
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	task.Status = TaskRunning
	task.StartedAt = created.Add(time.Second)
	task.Route = "mcp"
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	task.Status = TaskCompleted
	task.CompletedAt = created.Add(2 * time.Second)
	task.Output = "private phrase 8675309"
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tasks, err := store.ListTasks(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].Status != TaskCompleted || len(tasks[0].Steps) != 3 {
		t.Fatalf("persisted task = %+v", tasks)
	}
	if tasks[0].Summary != "Communication action" || tasks[0].Route != "mcp" {
		t.Fatalf("task summary/route = %q/%q", tasks[0].Summary, tasks[0].Route)
	}
	dbBytes, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(dbBytes), "private phrase") || strings.Contains(string(dbBytes), "8675309") {
		t.Fatal("private command or output content was persisted")
	}
}

func TestAgentTaskStorePersistsPlanMetadataWithoutArgumentsOrOutputs(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	store, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC()
	task := ScheduledTask{ID: "cmd-plan-1", Command: "read a private file and list files then", Status: TaskRunning, CreatedAt: now, StartedAt: now}
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "private details are not stored", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_file", Summary: "Read document", Arguments: json.RawMessage(`{"file":"secret.txt"}`)},
		{ID: "list", Agent: AgentFile, Tool: "list_files", Summary: "List documents", Arguments: json.RawMessage(`{"directory":"."}`), DependsOn: []string{"read"}},
	}}
	if err := store.SaveAgentPlan(task.ID, plan); err != nil {
		t.Fatal(err)
	}
	verification := ToolVerificationResult{Status: "observed", Method: "read_only_tool_result", Summary: "The read-only tool returned its requested observation."}
	if err := store.UpdateAgentStepWithEvidence(task.ID, "read", "completed", verification, "", 40*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	tasks, err := store.ListTasks(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || len(tasks[0].Steps) != 3 || len(tasks[0].Plan) == 0 {
		t.Fatalf("persisted plan/task = %+v", tasks)
	}
	var summaries PersistedAgentPlan
	if err := json.Unmarshal(tasks[0].Plan, &summaries); err != nil {
		t.Fatal(err)
	}
	if len(summaries.Steps) != 2 || summaries.Steps[0].Tool == "" || len(summaries.Steps[1].DependsOn) != 1 || summaries.Steps[1].DependsOn[0] != "read" {
		t.Fatalf("safe plan summary = %+v", summaries)
	}
	var evidence map[string]any
	if err := json.Unmarshal(tasks[0].Steps[1].Evidence, &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence["verification"] != "observed" || evidence["durationMs"] != float64(40) {
		t.Fatalf("step evidence = %#v", evidence)
	}
	verificationDetails, ok := evidence["verificationDetails"].(map[string]any)
	if !ok || verificationDetails["status"] != "observed" || verificationDetails["method"] != "read_only_tool_result" {
		t.Fatalf("structured verification evidence = %#v", evidence["verificationDetails"])
	}
	var checkpointCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM agent_task_checkpoints WHERE task_id = ?`, task.ID).Scan(&checkpointCount); err != nil {
		t.Fatal(err)
	}
	if checkpointCount != 4 {
		t.Fatalf("persisted checkpoints = %d, want lifecycle + 2 plan + 1 result", checkpointCount)
	}
	task.Status = TaskCompleted
	task.CompletedAt = time.Now().UTC()
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatalf("persist completion after plan checkpoints: %v", err)
	}
	dbBytes, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(dbBytes), "secret.txt") || strings.Contains(string(dbBytes), "private details") {
		t.Fatal("plan arguments or goal text were persisted")
	}
}

func TestDecodePersistedAgentPlanSupportsLegacyArrayShape(t *testing.T) {
	plan, err := decodePersistedAgentPlan([]byte(` [{"id":"step","agent":"file","tool":"read_file"}] `))
	if err != nil || len(plan.Steps) != 1 || plan.Steps[0].ID != "step" {
		t.Fatalf("legacy plan decode = %+v, err=%v", plan, err)
	}
}

func TestAgentTaskStorePersistsReplacementToolAndSafeCheckpoint(t *testing.T) {
	store, err := OpenAgentTaskStore(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC()
	task := ScheduledTask{ID: "cmd-replan", Command: "create file then list files", Status: TaskRunning, CreatedAt: now, StartedAt: now}
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "create then list", Steps: []AgentPlanStep{{ID: "write", Agent: AgentFile, Tool: "create_file", Summary: "Create", Arguments: json.RawMessage(`{"file":"private.txt","text":"private contents"}`)}}}
	if err := store.SaveAgentPlan(task.ID, plan); err != nil {
		t.Fatal(err)
	}
	replacement := AgentPlanStep{ID: "write", Agent: AgentFile, Tool: "create_file_fallback", Summary: "Create", DependsOn: nil}
	if err := store.ReplaceAgentPlanStep(task.ID, replacement, "health_check_failed"); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAgentStepWithEvidence(task.ID, replacement.ID, "replanned", ToolVerificationResult{Status: "not_run", Method: "pre_execution_replan", Summary: "The failed tool did not run."}, "health_check_failed", 0); err != nil {
		t.Fatal(err)
	}
	tasks, err := store.ListTasks(10)
	if err != nil || len(tasks) != 1 || len(tasks[0].Steps) != 2 || tasks[0].Steps[1].Tool != "create_file_fallback" || tasks[0].Steps[1].Status != "replanned" {
		t.Fatalf("replanned task = %+v, err=%v", tasks, err)
	}
	var persisted PersistedAgentPlan
	if err := json.Unmarshal(tasks[0].Plan, &persisted); err != nil || len(persisted.Steps) != 1 || persisted.Steps[0].Tool != "create_file_fallback" {
		t.Fatalf("persisted replacement plan = %+v, err=%v", persisted, err)
	}
	var checkpoint string
	if err := store.db.QueryRow(`SELECT state_json FROM agent_task_checkpoints WHERE task_id = ? ORDER BY sequence DESC LIMIT 1`, task.ID).Scan(&checkpoint); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(checkpoint, "private contents") || strings.Contains(checkpoint, "private.txt") || !strings.Contains(checkpoint, "health_check_failed") {
		t.Fatalf("replan checkpoint leaked private data or omitted reason: %s", checkpoint)
	}
}

func TestAgentTaskStoreCrashRecoveryRequiresFreshApproval(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	store, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC()
	task := ScheduledTask{ID: "cmd-running", Command: `send WhatsApp "do not resend"`, Status: TaskRunning, CreatedAt: created, StartedAt: created}
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "send only after approval", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentCommunication, Tool: "send_whatsapp", Summary: "Send communication"},
		{ID: "verify", Agent: AgentCommunication, Tool: "whatsapp_desktop", Summary: "Inspect communication result", DependsOn: []string{"send"}},
	}}
	if err := store.SaveAgentPlan(task.ID, plan); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAgentStep(task.ID, "send", "running", "", "", 0); err != nil {
		t.Fatal(err)
	}
	approval, err := store.CreateApproval(task.Command, taskSummary(task.Command), task.ID, created.Add(confirmationLifetime))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tasks, err := store.ListTasks(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].Status != TaskInterrupted || tasks[0].ErrorCode != "crash_recovery" {
		t.Fatalf("recovered task = %+v", tasks)
	}
	if got := tasks[0].Steps[len(tasks[0].Steps)-1].Name; got != "recovery review required" {
		t.Fatalf("recovery step = %q", got)
	}
	if tasks[0].Steps[1].Status != TaskInterrupted || tasks[0].Steps[2].Status != TaskInterrupted {
		t.Fatalf("planned steps after recovery = %q/%q, want interrupted", tasks[0].Steps[1].Status, tasks[0].Steps[2].Status)
	}
	var checkpointCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM agent_task_checkpoints WHERE task_id = ?`, task.ID).Scan(&checkpointCount); err != nil {
		t.Fatal(err)
	}
	if checkpointCount != 5 {
		t.Fatalf("recovery checkpoints = %d, want 5", checkpointCount)
	}
	approvals, err := store.ListApprovals(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(approvals) != 1 || approvals[0].ID != approval.ID || approvals[0].State != "reconfirmation_required" {
		t.Fatalf("recovered approvals = %+v", approvals)
	}
	if approvals[0].Summary != "Communication action" {
		t.Fatalf("approval summary contains action payload: %q", approvals[0].Summary)
	}
}

func TestAgentTaskStoreCrashRecoveryInterruptsApprovalWait(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	store, err := OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC()
	task := ScheduledTask{ID: "cmd-awaiting-approval", Command: "send sensitive note", Status: TaskAwaitingApproval, CreatedAt: created, StartedAt: created}
	if err := store.SaveScheduledTask(task); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateApproval(task.Command, taskSummary(task.Command), task.ID, created.Add(confirmationLifetime)); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = OpenAgentTaskStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tasks, err := store.ListTasks(10)
	if err != nil || len(tasks) != 1 || tasks[0].Status != TaskInterrupted || tasks[0].ErrorCode != "crash_recovery" {
		t.Fatalf("recovered approval-wait task = %+v, err=%v", tasks, err)
	}
	approvals, err := store.ListApprovals(10)
	if err != nil || len(approvals) != 1 || approvals[0].State != "reconfirmation_required" {
		t.Fatalf("approval recovery = %+v, err=%v", approvals, err)
	}
}

func TestExecuteConfirmedCannotReplayApprovalAfterRestart(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "lisa.db")
	t.Setenv("LISA_DB_PATH", dbPath)
	t.Setenv("LISA_DISABLE_DESKTOP_WATCHER", "1")
	filePath := filepath.Join(root, "safe.txt")
	if err := os.WriteFile(filePath, []byte("keep until approval"), 0600); err != nil {
		t.Fatal(err)
	}

	assistant, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	queued, err := assistant.Execute("delete safe.txt")
	if err != nil || queued.Confirmation == "" {
		t.Fatalf("expected deletion confirmation, result=%+v error=%v", queued, err)
	}
	if err := assistant.Close(); err != nil {
		t.Fatal(err)
	}

	assistant, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer assistant.Close()
	if _, err := assistant.ExecuteConfirmed("delete safe.txt"); err == nil || !strings.Contains(err.Error(), "approval was cleared after restart") {
		t.Fatalf("stale confirmation should be rejected, got %v", err)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("file changed before fresh confirmation: %v", err)
	}
	fresh, err := assistant.Execute("delete safe.txt")
	if err != nil || fresh.Confirmation == "" {
		t.Fatalf("fresh request should require confirmation, result=%+v error=%v", fresh, err)
	}
	if _, err := assistant.ExecuteConfirmed("delete safe.txt"); err != nil {
		t.Fatalf("freshly confirmed deletion: %v", err)
	}
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("file was not moved to recoverable trash after fresh confirmation: %v", err)
	}
}
