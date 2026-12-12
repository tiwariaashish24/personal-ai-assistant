package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

func planTestRegistry(t *testing.T) *ToolRegistry {
	t.Helper()
	registry := NewToolRegistry(nil, nil)
	for _, item := range []struct {
		name string
		caps []string
	}{
		{"read_file", []string{string(capabilityFiles)}},
		{"list_files", []string{string(capabilityFiles)}},
		{"inspect_desktop", []string{string(capabilitySystem)}},
	} {
		if err := registry.Register(testRegistryDefinition(item.name), ToolMetadata{Capabilities: item.caps}, func(context.Context, string, json.RawMessage) (string, error) {
			return item.name + " result", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}

func TestAgentPlanValidationRejectsCyclesAndUnavailableTools(t *testing.T) {
	registry := planTestRegistry(t)
	allowed := map[string]struct{}{"read_file": {}, "list_files": {}}
	plan := AgentPlan{Goal: "inspect files", Steps: []AgentPlanStep{
		{ID: "a", Agent: AgentFile, Tool: "read_file", Summary: "Read a file", Arguments: json.RawMessage(`{"value":"notes.txt"}`), DependsOn: []string{"b"}},
		{ID: "b", Agent: AgentFile, Tool: "list_files", Summary: "List files", Arguments: json.RawMessage(`{"value":"."}`), DependsOn: []string{"a"}},
	}}
	if err := validateAgentPlan(plan, registry, allowed); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cyclic plan validation = %v", err)
	}
	plan.Steps[1].DependsOn = nil
	plan.Steps[1].Tool = "run_terminal_command"
	if err := validateAgentPlan(plan, registry, allowed); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("unavailable tool validation = %v", err)
	}
}

func TestAutonomousPlannerKeepsSingleActionsOnFastPath(t *testing.T) {
	for _, input := range []string{
		"First open app Chrome",
		"First read the file notes.txt",
		"First send a WhatsApp message to Alex",
		"Tell me a joke",
	} {
		if shouldUseAutonomousPlanner(input) {
			t.Errorf("single action or conversation %q unnecessarily entered the planner", input)
		}
	}
	for _, input := range []string{
		"Open Chrome and then navigate to example.com",
		"Read notes then list files",
		"Do these steps: read notes and list files",
	} {
		if !shouldUseAutonomousPlanner(input) {
			t.Errorf("explicit multi-step request %q skipped the planner", input)
		}
	}
}

func TestAgentSupervisorExecutesDependenciesInOrder(t *testing.T) {
	registry := planTestRegistry(t)
	var mu sync.Mutex
	var order []string
	observed := func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
		return ToolVerificationResult{Status: "observed", Method: "test_readback", Summary: "The test read result was observed."}, nil
	}
	for _, name := range []string{"read_file", "list_files"} {
		name := name
		if err := registry.Register(testRegistryDefinition(name+"_order"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}, Verifier: observed}, func(context.Context, string, json.RawMessage) (string, error) {
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			return name + " ok", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	input := "read file and list files then"
	plan := AgentPlan{Goal: "read then list", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_file_order", Summary: "Read", Arguments: json.RawMessage(`{"value":"a"}`)},
		{ID: "list", Agent: AgentFile, Tool: "list_files_order", Summary: "List", Arguments: json.RawMessage(`{"value":"."}`), DependsOn: []string{"read"}},
	}}
	var progress []string
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), input, plan, registry, func(step AgentStepExecution) error {
		progress = append(progress, step.Step.ID+":"+step.Status)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || strings.Join(order, ",") != "read_file,list_files" {
		t.Fatalf("step results/order = %+v / %v", results, order)
	}
	if results[0].Evidence.Status != "observed" || len(results[0].Evidence.Preconditions) < 2 {
		t.Fatalf("step evidence omitted registry/planner preconditions: %+v", results[0].Evidence)
	}
	if strings.Join(progress, ",") != "read:running,read:completed,list:running,list:completed" {
		t.Fatalf("live progress sequence = %v", progress)
	}
}

func TestAgentSupervisorBoundsParallelReadOnlyWork(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var current, maximum atomic.Int32
	for _, item := range []struct {
		name  string
		cap   string
		agent AgentKind
	}{
		{"read_file", string(capabilityFiles), AgentFile},
		{"list_files", string(capabilityFiles), AgentFile},
		{"inspect_desktop", string(capabilitySystem), AgentDesktop},
	} {
		name := item.name
		definition := testRegistryDefinition(name)
		if err := registry.Register(definition, ToolMetadata{Capabilities: []string{item.cap}}, func(ctx context.Context, _ string, _ json.RawMessage) (string, error) {
			active := current.Add(1)
			for old := maximum.Load(); active > old && !maximum.CompareAndSwap(old, active); old = maximum.Load() {
			}
			defer current.Add(-1)
			select {
			case <-time.After(60 * time.Millisecond):
			case <-ctx.Done():
				return "", ctx.Err()
			}
			return name + " ok", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	input := "system status, read file, and list files"
	steps := []AgentPlanStep{
		{ID: "r", Agent: AgentFile, Tool: "read_file", Summary: "Read", Arguments: json.RawMessage(`{"value":"a"}`)},
		{ID: "l", Agent: AgentFile, Tool: "list_files", Summary: "List", Arguments: json.RawMessage(`{"value":"."}`)},
		{ID: "d", Agent: AgentDesktop, Tool: "inspect_desktop", Summary: "Inspect", Arguments: json.RawMessage(`{"value":"window"}`)},
	}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), input, AgentPlan{Goal: "inspect", Steps: steps}, registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || maximum.Load() != 3 {
		t.Fatalf("expected bounded three-way independent reads, results=%d max=%d", len(results), maximum.Load())
	}
}

func TestAgentSupervisorRetriesOnlyReadOnlyTransientFailures(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var attempts atomic.Int32
	if err := registry.Register(testRegistryDefinition("read_file"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		if attempts.Add(1) < 3 {
			return "", errors.New("connection reset by peer")
		}
		return "read complete", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(testRegistryDefinition("list_files"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		return "list complete", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "read and list", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_file", Summary: "Read", Arguments: json.RawMessage(`{"value":"a"}`)},
		{ID: "list", Agent: AgentFile, Tool: "list_files", Summary: "List", Arguments: json.RawMessage(`{"value":"."}`)},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "read file and list files then", plan, registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 3 || len(results) != 2 || results[0].Verification != "observed" || results[0].Evidence.Status != "observed" {
		t.Fatalf("read retry/evidence = attempts:%d results:%+v", attempts.Load(), results)
	}
	if isReadOnlyAgentTool("send_whatsapp") || isReadOnlyAgentTool("append_file") || isReadOnlyAgentTool("browser_click") || isReadOnlyAgentTool("browser_evaluate") {
		t.Fatal("mutating or arbitrary browser tools must not be classified as read-only retry candidates")
	}
	if !isReadOnlyAgentTool("browser_snapshot") || !isReadOnlyAgentTool("browser_console_messages") || !isReadOnlyAgentTool("browser_network_requests") {
		t.Fatal("read-only Playwright observations should be eligible for observed evidence and bounded retries")
	}
}

func TestAgentReadRetryDelayIsExponentialAndCapped(t *testing.T) {
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 800 * time.Millisecond}
	for retry, expected := range want {
		if actual := agentReadRetryDelay(retry); actual != expected {
			t.Fatalf("retry delay %d = %v, want %v", retry, actual, expected)
		}
	}
	if agentReadRetryDelay(-1) != 100*time.Millisecond {
		t.Fatal("negative retry index should use the base delay")
	}
}

func TestAgentSupervisorCancellationStopsReadRetry(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var attempts atomic.Int32
	attempted := make(chan struct{})
	if err := registry.Register(testRegistryDefinition("read_file"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		if attempts.Add(1) == 1 {
			close(attempted)
		}
		return "", errors.New("connection reset by peer")
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(testRegistryDefinition("list_files"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		return "list complete", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-attempted
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	plan := AgentPlan{Goal: "read then list", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_file", Summary: "Read", Arguments: json.RawMessage(`{"value":"a"}`)},
		{ID: "list", Agent: AgentFile, Tool: "list_files", Summary: "List", Arguments: json.RawMessage(`{"value":"."}`), DependsOn: []string{"read"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(ctx, "read file then list", plan, registry, nil)
	if err == nil || !errors.Is(err, context.Canceled) || attempts.Load() != 1 || len(results) < 1 || results[0].Status != "failed" {
		t.Fatalf("cancelled read retry = attempts:%d results:%+v err=%v", attempts.Load(), results, err)
	}
}

func TestFailedPostconditionStopsPlanWithoutRetryingMutation(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var actionCalls atomic.Int32
	var dependentCalls atomic.Int32
	if err := registry.Register(testRegistryDefinition("write_first"), ToolMetadata{
		Capabilities: []string{string(capabilityFiles)},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			return failedVerification("file_postcondition", "Expected file state was not observed.", "file_exists"), nil
		},
	}, func(context.Context, string, json.RawMessage) (string, error) {
		actionCalls.Add(1)
		return "write attempted", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(testRegistryDefinition("write_second"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		dependentCalls.Add(1)
		return "unexpected", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "write two files", Steps: []AgentPlanStep{
		{ID: "first", Agent: AgentFile, Tool: "write_first", Summary: "Write first", Arguments: json.RawMessage(`{"value":"first"}`)},
		{ID: "second", Agent: AgentFile, Tool: "write_second", Summary: "Write second", Arguments: json.RawMessage(`{"value":"second"}`), DependsOn: []string{"first"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "create file first then create file second", plan, registry, nil)
	if err == nil || !strings.Contains(err.Error(), "verification_failed") {
		t.Fatalf("failed postcondition error = %v", err)
	}
	if actionCalls.Load() != 1 || dependentCalls.Load() != 0 || len(results) != 2 || results[0].Evidence.Status != "failed" || results[1].Status != "cancelled" {
		t.Fatalf("verification failure execution = calls:%d results:%+v", actionCalls.Load(), results)
	}
}

func TestUnverifiedMutationDoesNotCompleteOrReleaseDependentSteps(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var mutationCalls atomic.Int32
	var dependentCalls atomic.Int32
	for _, item := range []struct {
		name  string
		calls *atomic.Int32
	}{
		{name: "write_unverified", calls: &mutationCalls},
		{name: "followup_file_action", calls: &dependentCalls},
	} {
		item := item
		if err := registry.Register(testRegistryDefinition(item.name), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
			item.calls.Add(1)
			return "dispatch returned without an independent postcondition", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	plan := AgentPlan{Goal: "send then follow up", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentFile, Tool: "write_unverified", Summary: "Write first file", Arguments: json.RawMessage(`{"value":"message"}`)},
		{ID: "followup", Agent: AgentFile, Tool: "followup_file_action", Summary: "Follow up", Arguments: json.RawMessage(`{"value":"next"}`), DependsOn: []string{"send"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "write a file then follow up with another file", plan, registry, nil)
	if err == nil || !strings.Contains(err.Error(), "verification_incomplete") {
		t.Fatalf("unverified mutation error = %v", err)
	}
	if mutationCalls.Load() != 1 || dependentCalls.Load() != 0 {
		t.Fatalf("unverified plan calls = mutation:%d dependent:%d", mutationCalls.Load(), dependentCalls.Load())
	}
	if len(results) != 2 || results[0].Status != "failed" || results[0].Evidence.Status != "unverified" || results[1].Status != "cancelled" {
		t.Fatalf("unverified mutation plan result = %+v", results)
	}
}

func TestAcceptedProviderReceiptDoesNotReleaseDependentSteps(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var sendCalls atomic.Int32
	var dependentCalls atomic.Int32
	acceptedReceipt := func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
		return ToolVerificationResult{
			Status: "accepted", Method: "provider_receipt", Summary: "The provider returned a receipt; delivery was not checked.",
			Postconditions: []VerificationCheck{{Name: "delivery", Status: "unknown", Method: "provider_receipt"}},
		}, nil
	}
	verified := func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
		return verifiedResult("test", "The dependent observation was verified.", "state_observed"), nil
	}
	for _, item := range []struct {
		name     string
		calls    *atomic.Int32
		verifier ToolVerifier
	}{
		{name: "send_message", calls: &sendCalls, verifier: acceptedReceipt},
		{name: "followup_action", calls: &dependentCalls, verifier: verified},
	} {
		item := item
		if err := registry.Register(testRegistryDefinition(item.name), ToolMetadata{
			Capabilities: []string{string(capabilityCommunication)}, Verifier: item.verifier,
		}, func(context.Context, string, json.RawMessage) (string, error) {
			item.calls.Add(1)
			return "provider receipt returned", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	plan := AgentPlan{Goal: "send and follow up", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentCommunication, Tool: "send_message", Summary: "Send message", Arguments: json.RawMessage(`{"value":"hello"}`)},
		{ID: "followup", Agent: AgentCommunication, Tool: "followup_action", Summary: "Confirm delivery", Arguments: json.RawMessage(`{"value":"check"}`), DependsOn: []string{"send"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "send a message then confirm delivery", plan, registry, nil)
	if err == nil || !strings.Contains(err.Error(), "outcome was not verified") {
		t.Fatalf("accepted receipt should stop the plan with an explicit verification error, got %v", err)
	}
	if sendCalls.Load() != 1 || dependentCalls.Load() != 0 {
		t.Fatalf("accepted plan calls = send:%d dependent:%d", sendCalls.Load(), dependentCalls.Load())
	}
	if len(results) != 2 || results[0].Status != "failed" || results[0].Evidence.Status != "accepted" || results[1].Status != "cancelled" {
		t.Fatalf("accepted receipt plan results = %+v", results)
	}
}

func TestAgentPlanResumesRemainingStepsAfterSensitiveActionApproval(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var sendCalls, followupCalls atomic.Int32
	registry := NewToolRegistry(func(_ context.Context, _ string, metadata ToolMetadata, _ json.RawMessage) (string, error) {
		if metadata.Name == "send_action" {
			return "confirm", nil
		}
		return "allow", nil
	}, func(ctx context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
		return assistant.queueRegisteredConfirmation(ctx, input, prompt, execute)
	})
	verified := func(_ context.Context, _ string, _ json.RawMessage, _ string) (ToolVerificationResult, error) {
		return verifiedResult("test_postcondition", "Expected state was observed.", "state_matches"), nil
	}
	for _, item := range []struct {
		name  string
		meta  ToolMetadata
		calls *atomic.Int32
		text  string
	}{
		{"send_action", ToolMetadata{Capabilities: []string{string(capabilityCommunication)}, Permission: ToolPermission{Action: "send", Resource: "*", ConfirmAtRegistry: true}, Verifier: verified}, &sendCalls, "message accepted"},
		{"followup_action", ToolMetadata{Capabilities: []string{string(capabilityCommunication)}, Verifier: verified}, &followupCalls, "follow-up complete"},
	} {
		item := item
		if err := registry.Register(testRegistryDefinition(item.name), item.meta, func(context.Context, string, json.RawMessage) (string, error) {
			item.calls.Add(1)
			return item.text, nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	assistant.toolRegistry = registry
	input := "send message then check status"
	plan := AgentPlan{Goal: "send then check", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentCommunication, Tool: "send_action", Summary: "Send message", Arguments: json.RawMessage(`{"value":"hello"}`)},
		{ID: "followup", Agent: AgentCommunication, Tool: "followup_action", Summary: "Check status", Arguments: json.RawMessage(`{"value":"message"}`), DependsOn: []string{"send"}},
	}}
	var updates []AgentStepExecution
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), input, plan, registry, func(step AgentStepExecution) error {
		updates = append(updates, step)
		return nil
	})
	var approval *confirmationRequiredError
	if !errors.As(err, &approval) || len(results) != 1 || results[0].Status != "waiting_for_approval" {
		t.Fatalf("initial plan result = %+v, err=%v", results, err)
	}
	if sendCalls.Load() != 0 || followupCalls.Load() != 0 {
		t.Fatalf("actions ran before confirmation: send=%d followup=%d", sendCalls.Load(), followupCalls.Load())
	}
	result, found, err := assistant.executePendingConfirmation(input)
	if err != nil || !found || result.Confirmation != "" {
		t.Fatalf("approved plan result = %+v, found=%v, err=%v", result, found, err)
	}
	if sendCalls.Load() != 1 || followupCalls.Load() != 1 || !strings.Contains(result.Output, "Send message: verified") || !strings.Contains(result.Output, "Check status: verified") {
		t.Fatalf("approved plan did not complete exactly once: result=%q sends=%d followups=%d", result.Output, sendCalls.Load(), followupCalls.Load())
	}
	if len(updates) != 5 || updates[2].Step.ID != "send" || updates[2].Status != "completed" {
		t.Fatalf("step lifecycle updates = %+v", updates)
	}
}

func TestNestedHandlerConfirmationResumesAgentPlanAfterVerification(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var actionCalls, followupCalls atomic.Int32
	verified := func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
		return verifiedResult("test_postcondition", "The requested state was read back.", "state_matches"), nil
	}
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) {
		return "allow", nil
	}, func(ctx context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
		return assistant.queueRegisteredConfirmation(ctx, input, prompt, execute)
	})
	for _, item := range []struct {
		name  string
		calls *atomic.Int32
	}{
		{name: "nested_confirmation", calls: &actionCalls},
		{name: "verified_followup", calls: &followupCalls},
	} {
		item := item
		executor := func(ctx context.Context, input string, _ json.RawMessage) (string, error) {
			if item.name == "nested_confirmation" {
				return "", assistant.queueConfirmationContext(ctx, input, "Perform the nested action?", func(context.Context) (string, error) {
					item.calls.Add(1)
					return "nested action output", nil
				})
			}
			item.calls.Add(1)
			return "follow-up output", nil
		}
		if err := registry.Register(testRegistryDefinition(item.name), ToolMetadata{
			Capabilities: []string{string(capabilityCommunication)}, Verifier: verified,
		}, executor, nil); err != nil {
			t.Fatal(err)
		}
	}
	input := "send a message then check status"
	plan := AgentPlan{Goal: "perform and verify two steps", Steps: []AgentPlanStep{
		{ID: "action", Agent: AgentCommunication, Tool: "nested_confirmation", Summary: "Perform action", Arguments: json.RawMessage(`{"value":"action"}`)},
		{ID: "followup", Agent: AgentCommunication, Tool: "verified_followup", Summary: "Check follow-up", Arguments: json.RawMessage(`{"value":"follow-up"}`), DependsOn: []string{"action"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), input, plan, registry, nil)
	var confirmation *confirmationRequiredError
	if !errors.As(err, &confirmation) || len(results) != 1 || results[0].Status != "waiting_for_approval" {
		t.Fatalf("initial nested confirmation result=%+v err=%v", results, err)
	}
	if actionCalls.Load() != 0 || followupCalls.Load() != 0 {
		t.Fatalf("plan performed work before nested confirmation: action=%d followup=%d", actionCalls.Load(), followupCalls.Load())
	}
	result, found, err := assistant.executePendingConfirmation(input)
	if err != nil || !found || actionCalls.Load() != 1 || followupCalls.Load() != 1 {
		t.Fatalf("approved nested plan result=%+v found=%v action=%d followup=%d err=%v", result, found, actionCalls.Load(), followupCalls.Load(), err)
	}
	if !strings.Contains(result.Output, "Perform action: verified") || !strings.Contains(result.Output, "Check follow-up: verified") {
		t.Fatalf("nested approval did not resume verified plan results: %q", result.Output)
	}
}

func TestScheduledAgentPlanPersistsApprovalResumeAndEvidence(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var taskEventCount atomic.Int32
	assistant.SetTaskEventHandler(func(ScheduledTask) { taskEventCount.Add(1) })
	defer assistant.SetTaskEventHandler(nil)
	var sendCalls, followupCalls atomic.Int32
	registry := NewToolRegistry(func(_ context.Context, _ string, metadata ToolMetadata, _ json.RawMessage) (string, error) {
		if metadata.Name == "send_action" {
			return "confirm", nil
		}
		return "allow", nil
	}, func(ctx context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
		return assistant.queueRegisteredConfirmation(ctx, input, prompt, execute)
	})
	verified := func(_ context.Context, _ string, _ json.RawMessage, _ string) (ToolVerificationResult, error) {
		return verifiedResult("test_postcondition", "Expected state was observed.", "state_matches"), nil
	}
	for _, item := range []struct {
		name  string
		meta  ToolMetadata
		calls *atomic.Int32
	}{
		{"send_action", ToolMetadata{Capabilities: []string{string(capabilityCommunication)}, Permission: ToolPermission{Action: "send", Resource: "*", ConfirmAtRegistry: true}, Verifier: verified}, &sendCalls},
		{"followup_action", ToolMetadata{Capabilities: []string{string(capabilityCommunication)}, Verifier: verified}, &followupCalls},
	} {
		item := item
		if err := registry.Register(testRegistryDefinition(item.name), item.meta, func(context.Context, string, json.RawMessage) (string, error) {
			item.calls.Add(1)
			return item.name + " completed", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	input := "send message then check status"
	plan := AgentPlan{Goal: "send then check", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentCommunication, Tool: "send_action", Summary: "Send message", Arguments: json.RawMessage(`{"value":"hello"}`)},
		{ID: "followup", Agent: AgentCommunication, Tool: "followup_action", Summary: "Check status", Arguments: json.RawMessage(`{"value":"message"}`), DependsOn: []string{"send"}},
	}}
	assistant.toolRegistry = registry
	assistant.planner = staticAgentPlanner{plan: plan}
	_, done, entry, err := assistant.scheduler.Submit(SubmitOptions{Command: input, SkipDedup: true}, func(ctx context.Context, task *ScheduledTask) (Result, error) {
		return assistant.planAndExecute(ctx, input, task)
	})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	first := entry.result
	if err != nil || first.Confirmation == "" || sendCalls.Load() != 0 || followupCalls.Load() != 0 {
		t.Fatalf("initial scheduled plan result=%+v err=%v calls=%d/%d", first, err, sendCalls.Load(), followupCalls.Load())
	}
	var taskID string
	for _, task := range assistant.scheduler.List() {
		if task.Command == input {
			taskID = task.ID
			if task.Status != TaskAwaitingApproval {
				t.Fatalf("scheduled plan status before approval = %q", task.Status)
			}
		}
	}
	if taskID == "" {
		t.Fatal("scheduled plan task was not retained")
	}
	completed, err := assistant.ExecuteScheduled(input, true, true, nil)
	if err != nil || completed.Confirmation != "" || !strings.Contains(completed.Output, "Send message: verified") || !strings.Contains(completed.Output, "Check status: verified") {
		t.Fatalf("resumed scheduled plan = %+v, err=%v", completed, err)
	}
	if sendCalls.Load() != 1 || followupCalls.Load() != 1 {
		t.Fatalf("resumed plan duplicated or skipped tool actions: %d/%d", sendCalls.Load(), followupCalls.Load())
	}
	tasks, err := assistant.ListAgentTasks(10)
	if err != nil || len(tasks) == 0 || tasks[0].ID != taskID || tasks[0].Status != TaskCompleted {
		t.Fatalf("persisted resumed task = %+v, err=%v", tasks, err)
	}
	stepStatuses := map[string]TaskStatus{}
	for _, step := range tasks[0].Steps {
		if step.ID != "" {
			stepStatuses[step.ID] = step.Status
		}
	}
	if stepStatuses["send"] != TaskCompleted || stepStatuses["followup"] != TaskCompleted {
		t.Fatalf("persisted plan step states = %+v", stepStatuses)
	}
	if taskEventCount.Load() < 6 {
		t.Fatalf("dashboard task updates did not include the plan and step changes: %d events", taskEventCount.Load())
	}
	approvals, err := assistant.ListAgentApprovals(10)
	if err != nil || len(approvals) != 1 || approvals[0].State != "approved" || approvals[0].TaskID != taskID {
		t.Fatalf("approval/task linkage = %+v, err=%v", approvals, err)
	}
}

func TestAgentPlanApprovalCancellationUpdatesPendingStep(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var actionCalls atomic.Int32
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) { return "confirm", nil },
		func(ctx context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
			return assistant.queueRegisteredConfirmation(ctx, input, prompt, execute)
		})
	if err := registry.Register(testRegistryDefinition("sensitive_action"), ToolMetadata{
		Capabilities: []string{string(capabilityCommunication)}, Permission: ToolPermission{Action: "send", Resource: "*", ConfirmAtRegistry: true},
	}, func(context.Context, string, json.RawMessage) (string, error) {
		actionCalls.Add(1)
		return "sent", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	input := "send message then check status"
	plan := AgentPlan{Goal: "send then check", Steps: []AgentPlanStep{
		{ID: "send", Agent: AgentCommunication, Tool: "sensitive_action", Summary: "Send", Arguments: json.RawMessage(`{"value":"hello"}`)},
		{ID: "followup", Agent: AgentCommunication, Tool: "sensitive_action", Summary: "Check", Arguments: json.RawMessage(`{"value":"status"}`), DependsOn: []string{"send"}},
	}}
	var updates []AgentStepExecution
	_, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), input, plan, registry, func(step AgentStepExecution) error {
		updates = append(updates, step)
		return nil
	})
	var approval *confirmationRequiredError
	if !errors.As(err, &approval) {
		t.Fatalf("sensitive plan did not request approval: %v", err)
	}
	assistant.CancelConfirmation(input)
	if actionCalls.Load() != 0 || len(updates) != 3 || updates[2].Status != "cancelled" || updates[2].ErrorCode != "approval_cancelled" {
		t.Fatalf("cancelled plan step state=%+v action calls=%d", updates, actionCalls.Load())
	}
}

func TestAgentSupervisorReplansOnlyPreExecutionAvailabilityFailures(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var primaryCalls, alternativeCalls, dependentCalls atomic.Int32
	if err := registry.Register(testRegistryDefinition("primary_action"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		primaryCalls.Add(1)
		return "must not run", nil
	}, func(context.Context) error { return errors.New("provider unavailable") }); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name  string
		calls *atomic.Int32
	}{
		{"alternative_action", &alternativeCalls},
		{"dependent_action", &dependentCalls},
	} {
		item := item
		if err := registry.Register(testRegistryDefinition(item.name), ToolMetadata{
			Capabilities: []string{string(capabilityFiles)},
			Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
				return verifiedResult("test_file_state", "The expected test file state was observed.", "file_state_matches"), nil
			},
		}, func(context.Context, string, json.RawMessage) (string, error) {
			item.calls.Add(1)
			return item.name + " completed", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var replanCalls atomic.Int32
	supervisor := newMultiAgentSupervisor(registry)
	supervisor.replanner = staticAgentReplanner(func(_ context.Context, input string, failed AgentPlanStep, code string, completed []AgentStepExecution, available []ToolMetadata) (AgentPlanStep, error) {
		replanCalls.Add(1)
		if code != "health_check_failed" || failed.Tool != "primary_action" || strings.Contains(fmt.Sprint(completed), "must not run") {
			t.Fatalf("unsafe replan context: code=%q failed=%+v completed=%+v", code, failed, completed)
		}
		if len(available) != 2 || available[0].Name == "primary_action" || available[1].Name == "primary_action" {
			t.Fatalf("unhealthy original tool remained available: %+v", available)
		}
		return AgentPlanStep{ID: failed.ID, Agent: AgentFile, Tool: "alternative_action", Summary: "alternate", Arguments: json.RawMessage(`{"value":"document"}`)}, nil
	})
	plan := AgentPlan{Goal: "perform two operations", Steps: []AgentPlanStep{
		{ID: "primary", Agent: AgentFile, Tool: "primary_action", Summary: "Perform first operation", Arguments: json.RawMessage(`{"value":"document"}`)},
		{ID: "dependent", Agent: AgentFile, Tool: "dependent_action", Summary: "Perform second operation", Arguments: json.RawMessage(`{"value":"result"}`), DependsOn: []string{"primary"}},
	}}
	if available := registry.SelectedMetadata("create file then list files", true); len(available) != 3 {
		t.Fatalf("test registry did not select expected file tools: %+v", available)
	}
	var updates []AgentStepExecution
	results, err := supervisor.ExecutePlan(context.Background(), "create file then list files", plan, registry, func(step AgentStepExecution) error {
		updates = append(updates, step)
		return nil
	})
	if err != nil {
		var precondition *ToolPreconditionError
		stepSafe, firstErr := false, any(nil)
		if len(results) > 0 {
			firstErr = results[0].Err
			var stepPrecondition *ToolPreconditionError
			stepSafe = errors.As(results[0].Err, &stepPrecondition)
		}
		t.Fatalf("plan error %T, safe precondition=%t; step error %T safe=%t; replanner=%T calls=%d: %v; health=%+v", err, errors.As(err, &precondition), firstErr, stepSafe, supervisor.replanner, replanCalls.Load(), err, registry.Health())
	}
	if replanCalls.Load() != 1 || primaryCalls.Load() != 0 || alternativeCalls.Load() != 1 || dependentCalls.Load() != 1 {
		t.Fatalf("replanned calls: replan=%d primary=%d alternative=%d dependent=%d", replanCalls.Load(), primaryCalls.Load(), alternativeCalls.Load(), dependentCalls.Load())
	}
	if len(results) != 2 || results[0].Step.Tool != "alternative_action" || results[0].Status != "completed" || len(updates) != 7 || updates[2].Status != "replanned" {
		t.Fatalf("replanned plan/results = %+v; updates=%+v", results, updates)
	}
}

func TestAgentSupervisorDoesNotReplanAfterExecutorFailure(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	var alternativeCalls, replanCalls atomic.Int32
	if err := registry.Register(testRegistryDefinition("action_failure"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		return "", errors.New("action may have partially completed")
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(testRegistryDefinition("alternative_action"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		alternativeCalls.Add(1)
		return "unexpected", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	supervisor := newMultiAgentSupervisor(registry)
	supervisor.replanner = staticAgentReplanner(func(context.Context, string, AgentPlanStep, string, []AgentStepExecution, []ToolMetadata) (AgentPlanStep, error) {
		replanCalls.Add(1)
		return AgentPlanStep{}, nil
	})
	plan := AgentPlan{Goal: "perform operation", Steps: []AgentPlanStep{{ID: "action", Agent: AgentFile, Tool: "action_failure", Summary: "Perform operation", Arguments: json.RawMessage(`{"value":"document"}`)}}}
	_, err := supervisor.ExecutePlan(context.Background(), "create file then list files", plan, registry, nil)
	if err == nil || replanCalls.Load() != 0 || alternativeCalls.Load() != 0 {
		t.Fatalf("executor failure was retried/replanned: err=%v replans=%d alternatives=%d", err, replanCalls.Load(), alternativeCalls.Load())
	}
}

func TestProviderAgentPlannerUsesGeminiFunctionCalling(t *testing.T) {
	responseBody := `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"submit_task_plan","args":{"goal":"read and list","clarifying_question":"","steps":[{"id":"read","agent":"file","tool":"read_file","summary":"Read a file","arguments":{"file":"notes.txt"}},{"id":"list","agent":"file","tool":"list_files","summary":"List files","arguments":{"directory":"."},"depends_on":["read"]}]}}}]}}]}`
	planner := &ProviderAgentPlanner{
		AI: &aiAssistant{provider: "ollama"}, Provider: "gemini", GeminiKey: "test-key", GeminiModel: "test-model",
		HTTPClient: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			if request.Header.Get("x-goog-api-key") != "test-key" || !strings.Contains(request.URL.Path, "test-model:generateContent") {
				t.Fatalf("Gemini request did not use the configured model and key header")
			}
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["toolConfig"] == nil || body["tools"] == nil {
				t.Fatalf("Gemini request omitted function calling: %#v", body)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseBody)), Header: make(http.Header)}, nil
		})},
	}
	plan, err := planner.Plan(context.Background(), "read notes then list files", []ToolMetadata{
		{Name: "read_file", Description: "Read", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("read_file")},
		{Name: "list_files", Description: "List", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("list_files")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 2 || plan.Steps[1].DependsOn[0] != "read" {
		t.Fatalf("decoded Gemini plan = %+v", plan)
	}
}

func TestProviderAgentPlannerUsesOllamaFunctionCalling(t *testing.T) {
	planArguments := json.RawMessage(`{"goal":"read notes then list files","clarifying_question":"","steps":[{"id":"read","agent":"file","tool":"read_file","summary":"Read a file","arguments":{"file":"notes.txt"}},{"id":"list","agent":"file","tool":"list_files","summary":"List files","arguments":{"directory":"."},"depends_on":["read"]}]}`)
	responseBytes, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
		"role": "assistant", "tool_calls": []any{map[string]any{"id": "plan-1", "type": "function", "function": map[string]any{
			"name": "submit_task_plan", "arguments": string(planArguments),
		}}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	responseBody := string(responseBytes)
	planner := &ProviderAgentPlanner{
		AI: &aiAssistant{
			provider: "ollama", model: "qwen-test", endpoint: "http://ollama.test/v1/chat/completions",
			client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.String() != "http://ollama.test/v1/chat/completions" {
					t.Fatalf("Ollama planner endpoint = %q", request.URL.String())
				}
				var body chatCompletionRequest
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body.Model != "qwen-test" || len(body.Tools) != 1 || body.Tools[0].Function.Name != "submit_task_plan" || body.ToolChoice != "required" {
					t.Fatalf("Ollama request did not use structured task function calling: %+v", body)
				}
				if len(body.Messages) != 2 || body.Messages[0].Role != "system" || !strings.Contains(body.Messages[0].Content, "Available tools and input schemas") || body.Messages[1].Content != "read notes then list files" {
					t.Fatalf("Ollama planner request omitted constraints or task: %+v", body.Messages)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseBody)), Header: make(http.Header)}, nil
			})},
		},
		Provider: "ollama",
	}
	plan, err := planner.Plan(context.Background(), "read notes then list files", []ToolMetadata{
		{Name: "read_file", Description: "Read", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("read_file")},
		{Name: "list_files", Description: "List", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("list_files")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 2 || plan.Steps[1].DependsOn[0] != "read" {
		t.Fatalf("decoded Ollama plan = %+v", plan)
	}
}

func TestProviderAgentPlannerFallsBackToBoundedOllamaJSONWhenFunctionCallIsEmpty(t *testing.T) {
	var functionRequests, jsonRequests int
	planJSON := `{"goal":"list then read","clarifying_question":"","steps":[{"id":"list","agent":"file","tool":"list_files","summary":"List workspace files","arguments":{"directory":"."}},{"id":"read","agent":"file","tool":"read_file","summary":"Read README","arguments":{"file":"README.md"},"depends_on":["list"]}]}`
	planner := &ProviderAgentPlanner{
		AI: &aiAssistant{
			provider: "ollama", model: "qwen-test", baseURL: "http://ollama.test/v1", endpoint: "http://ollama.test/v1/chat/completions",
			client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.Path == "/v1/chat/completions" {
					functionRequests++
					var body chatCompletionRequest
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body.ToolChoice != "required" {
						t.Fatalf("planner function was not required: %#v", body.ToolChoice)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":""},"finish_reason":"stop"}]}`)), Header: make(http.Header)}, nil
				}
				if request.URL.Path != "/api/chat" {
					t.Fatalf("Ollama JSON fallback endpoint = %q", request.URL.Path)
				}
				jsonRequests++
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				format, ok := body["format"].(map[string]any)
				if !ok || format["type"] != "object" {
					t.Fatalf("Ollama fallback omitted JSON Schema format: %#v", body["format"])
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"message":{"role":"assistant","content":` + fmt.Sprintf("%q", planJSON) + `},"done":true}`)), Header: make(http.Header)}, nil
			})},
		},
		Provider: "ollama",
	}
	plan, err := planner.Plan(context.Background(), "list workspace files then read README", []ToolMetadata{
		{Name: "list_files", Description: "List files", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("list_files")},
		{Name: "read_file", Description: "Read a file", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: testRegistryDefinition("read_file")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if functionRequests != 1 || jsonRequests != 1 || len(plan.Steps) != 2 || plan.Steps[1].DependsOn[0] != "list" {
		t.Fatalf("fallback counts or plan = function:%d json:%d plan:%+v", functionRequests, jsonRequests, plan)
	}
}

func TestLiveLocalOllamaAgentPlanner(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("LISA_TEST_OLLAMA_BASE_URL"))
	if baseURL == "" {
		t.Skip("set LISA_TEST_OLLAMA_BASE_URL to run the live local Ollama planner integration test")
	}
	model := strings.TrimSpace(os.Getenv("LISA_TEST_OLLAMA_MODEL"))
	if model == "" {
		model = "qwen2.5:3b"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(baseURL, "/v1") {
		baseURL += "/v1"
	}
	definition := func(name, description string, parameters map[string]any) chatTool {
		return chatTool{Type: "function", Function: chatToolFunction{Name: name, Description: description, Parameters: parameters}}
	}
	tools := []ToolMetadata{
		{
			Name: "list_files", Description: "List files inside a workspace directory without reading their content.",
			Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{},
			Definition: definition("list_files", "List workspace files", objectSchema(map[string]any{"directory": map[string]any{"type": "string"}})),
		},
		{
			Name: "read_file", Description: "Read one regular file in the workspace.",
			Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{},
			Definition: definition("read_file", "Read a workspace file", objectSchema(map[string]any{"file": map[string]any{"type": "string"}}, "file")),
		},
	}
	ai := &aiAssistant{
		client:   &http.Client{Timeout: 90 * time.Second},
		endpoint: baseURL + "/chat/completions",
		provider: "ollama",
		baseURL:  baseURL,
		model:    model,
	}
	planner := &ProviderAgentPlanner{AI: ai, Provider: "ollama"}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	started := time.Now()
	plan, err := planner.Plan(ctx, "List the workspace files, then read the known README.md file at the workspace root. The read step uses the literal path README.md given here; it does not use the list step's output.", tools)
	if err != nil {
		t.Fatalf("live Ollama planner request failed: %v", err)
	}
	if strings.TrimSpace(plan.ClarifyingQuestion) != "" || len(plan.Steps) < 2 {
		t.Fatalf("live Ollama returned a non-executable multi-step plan: %+v", plan)
	}
	registry := NewToolRegistry(nil, nil)
	allowed := make(map[string]struct{}, len(tools))
	for _, metadata := range tools {
		allowed[metadata.Name] = struct{}{}
		if err := registry.Register(metadata.Definition, ToolMetadata{Capabilities: metadata.Capabilities}, func(context.Context, string, json.RawMessage) (string, error) {
			return "", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateAgentPlan(plan, registry, allowed); err != nil {
		t.Fatalf("live Ollama plan failed strict tool/schema/dependency validation: %v; plan=%+v", err, plan)
	}
	t.Logf("live Ollama planner model=%s steps=%d latency=%s", model, len(plan.Steps), time.Since(started).Round(time.Millisecond))
}

func TestProviderAgentReplannerOmitsCompletedToolOutputs(t *testing.T) {
	responseBody := `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"submit_task_plan","args":{"goal":"replace read tool","clarifying_question":"","steps":[{"id":"read","agent":"file","tool":"list_files_alt","summary":"List instead","arguments":{"value":"."}}]}}}]}}]}`
	planner := &ProviderAgentPlanner{
		AI: &aiAssistant{provider: "ollama"}, Provider: "gemini", GeminiKey: "test-key", GeminiModel: "test-model",
		HTTPClient: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			contents := fmt.Sprint(body["contents"])
			if strings.Contains(contents, "private completed tool output") {
				t.Fatal("replanner sent completed tool output to the provider")
			}
			if !strings.Contains(contents, "read file x then list files") || !strings.Contains(contents, "could not start") {
				t.Fatalf("replan request omitted task or failure context: %s", contents)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseBody)), Header: make(http.Header)}, nil
		})},
	}
	definition := testRegistryDefinition("list_files_alt")
	replacement, err := planner.Replan(context.Background(), "read file x then list files", AgentPlanStep{ID: "read", Agent: AgentFile, Tool: "read_file", Summary: "Read a file"}, "health_check_failed", []AgentStepExecution{{Step: AgentPlanStep{ID: "previous"}, Status: "completed", Output: "private completed tool output"}}, []ToolMetadata{{Name: "list_files_alt", Capabilities: []string{string(capabilityFiles)}, Schema: &jsonschema.Resolved{}, Definition: definition}})
	if err != nil {
		t.Fatal(err)
	}
	if replacement.ID != "read" || replacement.Tool != "list_files_alt" {
		t.Fatalf("replacement step = %+v", replacement)
	}
}

func TestDecodeAgentPlanRejectsTrailingAndUnknownFields(t *testing.T) {
	if _, err := decodeAgentPlan([]byte(`{"goal":"x","steps":[]} {}`)); err == nil {
		t.Fatal("trailing JSON value was accepted")
	}
	if _, err := decodeAgentPlan([]byte(`{"goal":"x","steps":[],"unsafe":"yes"}`)); err == nil {
		t.Fatal("unknown plan property was accepted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

type staticAgentPlanner struct{ plan AgentPlan }

func (p staticAgentPlanner) Plan(context.Context, string, []ToolMetadata) (AgentPlan, error) {
	return p.plan, nil
}

type staticAgentReplanner func(context.Context, string, AgentPlanStep, string, []AgentStepExecution, []ToolMetadata) (AgentPlanStep, error)

func (r staticAgentReplanner) Replan(ctx context.Context, input string, failed AgentPlanStep, code string, completed []AgentStepExecution, tools []ToolMetadata) (AgentPlanStep, error) {
	return r(ctx, input, failed, code, completed, tools)
}
