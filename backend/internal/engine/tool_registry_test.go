package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testRegistryDefinition(name string) chatTool {
	return chatTool{
		Type: "function",
		Function: chatToolFunction{
			Name:        name,
			Description: "test tool",
			Parameters: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"value": map[string]any{"type": "string"}},
				"required":             []any{"value"},
				"additionalProperties": false,
			},
		},
	}
}

func TestToolRegistryValidatesSchemaBeforeExecution(t *testing.T) {
	var calls atomic.Int32
	registry := NewToolRegistry(nil, nil)
	var auditName, auditDecision, auditStatus, auditError string
	var auditLatency time.Duration
	registry.audit = func(name, decision, status, code string, latency time.Duration) {
		auditName, auditDecision, auditStatus, auditError, auditLatency = name, decision, status, code, latency
	}
	definition := testRegistryDefinition("echo")
	if err := registry.Register(definition, ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		calls.Add(1)
		return "ok", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute(context.Background(), "read file", "echo", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "JSON Schema") {
		t.Fatalf("missing required property should fail schema validation, got %v", err)
	}
	if _, err := registry.Execute(context.Background(), "read file", "echo", json.RawMessage(`{"value":4}`)); err == nil {
		t.Fatal("wrong JSON Schema property type was accepted")
	}
	if calls.Load() != 0 {
		t.Fatalf("tool ran %d times before arguments passed validation", calls.Load())
	}
	if output, err := registry.Execute(context.Background(), "read file", "echo", json.RawMessage(`{"value":"safe"}`)); err != nil || output != "ok" {
		t.Fatalf("valid call = %q, %v", output, err)
	}
	if auditName != "echo" || auditDecision != "allow" || auditStatus != "completed" || auditError != "" || auditLatency < 0 {
		t.Fatalf("unexpected redacted tool audit: %q %q %q %q %s", auditName, auditDecision, auditStatus, auditError, auditLatency)
	}
	if health := registry.Health(); len(health) != 1 || health[0].LastLatencyMs < 0 {
		t.Fatalf("tool latency was not recorded: %+v", health)
	}
}

func TestToolRegistryRejectsArbitraryShellExecution(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	err := registry.Register(testRegistryDefinition("run_terminal_command"), ToolMetadata{
		Capabilities: []string{string(capabilitySystem)},
		Permission:   ToolPermission{Action: "terminal_command", Resource: "*"},
	}, func(context.Context, string, json.RawMessage) (string, error) {
		t.Fatal("rejected shell tool executor must not run")
		return "", nil
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "arbitrary shell execution") {
		t.Fatalf("shell tool registration error = %v", err)
	}
	if _, ok := registry.Metadata("run_terminal_command"); ok {
		t.Fatal("shell tool remained available in the AI registry")
	}
	if agentCanUseTool(AgentSupervisor, ToolMetadata{Name: "run_terminal_command", Capabilities: []string{string(capabilitySystem)}}) {
		t.Fatal("supervisor accepted arbitrary shell execution")
	}
}

func TestToolRegistryPermissionDenialPreventsExecution(t *testing.T) {
	var calls atomic.Int32
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) {
		return "deny", nil
	}, nil)
	definition := testRegistryDefinition("protected")
	if err := registry.Register(definition, ToolMetadata{Permission: ToolPermission{Action: "browser_automation", Resource: "*"}}, func(context.Context, string, json.RawMessage) (string, error) {
		calls.Add(1)
		return "ran", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute(context.Background(), "browse", "protected", json.RawMessage(`{"value":"x"}`)); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("denied tool returned %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("permission-denied tool executed")
	}
}

func TestRegistryConfirmationPropagatesPermissionApprovalToExecutor(t *testing.T) {
	assistant, _ := newTestEngine(t)
	if err := assistant.permissions.Set("ui_automation", "*", "confirm"); err != nil {
		t.Fatal(err)
	}
	definition := aiToolDefinition("ui_automate")
	metadata := toolMetadataFor(definition)
	var calls atomic.Int32
	registry := NewToolRegistry(assistant.authorizeRegisteredTool, func(ctx context.Context, _ string, _ string, execute func(context.Context) (ToolExecutionResult, error)) error {
		_, err := execute(ctx)
		return err
	})
	if err := registry.Register(definition, metadata, func(ctx context.Context, _ string, _ json.RawMessage) (string, error) {
		allowed, err := assistant.permissionAllowedContext(ctx, "ui_automation", "*")
		if err != nil || !allowed {
			return "", errors.New("confirmed permission was not propagated to the handler")
		}
		calls.Add(1)
		return "executed", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := registry.ExecuteWithVerification(context.Background(), "click a button", "ui_automate", json.RawMessage(`{"action":"read_visible_text"}`))
	if err != nil || calls.Load() != 1 {
		t.Fatalf("confirmed execution calls=%d, err=%v", calls.Load(), err)
	}
}

func TestExecutorConfirmationIsNotTreatedAsPossibleSideEffectAndUsesRegistryVerifier(t *testing.T) {
	assistant, _ := newTestEngine(t)
	var effects atomic.Int32
	definition := testRegistryDefinition("queued_action")
	metadata := ToolMetadata{
		Capabilities: []string{string(capabilityDesktop)},
		Permission:   ToolPermission{Action: "ui_automation", Resource: "*", Owner: "permission manager"},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			return verifiedResult("test_readback", "The requested state was read back.", "state_matches"), nil
		},
	}
	if err := assistant.toolRegistry.Register(definition, metadata, func(ctx context.Context, input string, _ json.RawMessage) (string, error) {
		return "", assistant.queueConfirmationContext(ctx, input, "Perform this action?", func(context.Context) (string, error) {
			effects.Add(1)
			return "completed action", nil
		})
	}, nil); err != nil {
		t.Fatal(err)
	}
	input := "confirm queued action"
	_, err := assistant.toolRegistry.ExecuteWithVerification(context.Background(), input, "queued_action", json.RawMessage(`{"value":"safe"}`))
	var confirmation *confirmationRequiredError
	var attempted *ToolExecutionAttemptError
	if !errors.As(err, &confirmation) || errors.As(err, &attempted) {
		t.Fatalf("queued action error = %v, confirmation=%v attempted=%v", err, confirmation, attempted)
	}
	if effects.Load() != 0 {
		t.Fatalf("action ran before confirmation: %d", effects.Load())
	}
	result, found, err := assistant.executePendingConfirmation(input)
	if err != nil || !found || result.Output != "completed action" || effects.Load() != 1 {
		t.Fatalf("approved tool result=%+v found=%v effects=%d err=%v", result, found, effects.Load(), err)
	}
	evidence, ok := result.Data.(ToolVerificationResult)
	if !ok || evidence.Status != "verified" || evidence.Method != "test_readback" {
		t.Fatalf("approved tool did not pass structured evidence through confirmation: %+v", result.Data)
	}
}

func TestSensitiveDesktopActionsQueueConfirmationBeforeExecution(t *testing.T) {
	assistant, _ := newTestEngine(t)
	tests := []struct {
		tool string
		args string
	}{
		{tool: "ui_automate", args: `{"action":"click","target":"Delete account"}`},
		{tool: "ui_automate", args: `{"action":"mouse_click","x":50,"y":80}`},
		{tool: "ui_automate", args: `{"action":"press_keys","keys":"Alt+F4"}`},
		{tool: "manage_applications", args: `{"action":"close","app_name":"notepad"}`},
		{tool: "manage_applications", args: `{"action":"restart","app_name":"notepad"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.tool+testCase.args, func(t *testing.T) {
			definition := aiToolDefinition(testCase.tool)
			metadata := toolMetadataFor(definition)
			var executions, confirmations atomic.Int32
			registry := NewToolRegistry(assistant.authorizeRegisteredTool, func(context.Context, string, string, func(context.Context) (ToolExecutionResult, error)) error {
				confirmations.Add(1)
				return errors.New("approval pending")
			})
			if err := registry.Register(definition, metadata, func(context.Context, string, json.RawMessage) (string, error) {
				executions.Add(1)
				return "side effect", nil
			}, nil); err != nil {
				t.Fatal(err)
			}
			_, err := registry.Execute(context.Background(), "perform the desktop action", testCase.tool, json.RawMessage(testCase.args))
			if err == nil || !strings.Contains(err.Error(), "approval pending") || confirmations.Load() != 1 || executions.Load() != 0 {
				t.Fatalf("confirmation gate: err=%v confirmations=%d executions=%d", err, confirmations.Load(), executions.Load())
			}
		})
	}
}

func aiToolDefinition(name string) chatTool {
	for _, definition := range aiTools {
		if definition.Function.Name == name {
			return definition
		}
	}
	return chatTool{}
}

func TestToolRegistryFailsClosedWhenPermissionAuthorizerIsMissing(t *testing.T) {
	var calls atomic.Int32
	registry := NewToolRegistry(nil, nil)
	definition := testRegistryDefinition("protected_without_authorizer")
	if err := registry.Register(definition, ToolMetadata{Permission: ToolPermission{Action: "file_operations", Resource: "*"}}, func(context.Context, string, json.RawMessage) (string, error) {
		calls.Add(1)
		return "ran", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute(context.Background(), "read", "protected_without_authorizer", json.RawMessage(`{"value":"x"}`)); err == nil || !strings.Contains(err.Error(), "no configured permission authorizer") {
		t.Fatalf("permission-mapped tool did not fail closed: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("tool ran without a permission authorizer")
	}
}

func TestToolRegistryReturnsStructuredVerificationWithoutReexecutingTool(t *testing.T) {
	var calls atomic.Int32
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) {
		return "allow", nil
	}, nil)
	definition := testRegistryDefinition("verified_action")
	metadata := ToolMetadata{
		Capabilities: []string{string(capabilityFiles)},
		Permission:   ToolPermission{Action: "file_operations", Resource: "workspace"},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			return verifiedResult("test_postcondition", "The expected state was observed.", "state_matches"), nil
		},
	}
	if err := registry.Register(definition, metadata, func(context.Context, string, json.RawMessage) (string, error) {
		calls.Add(1)
		return "action response", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	result, err := registry.ExecuteWithVerification(context.Background(), "do action", "verified_action", json.RawMessage(`{"value":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || result.Output != "action response" || result.Verification.Status != "verified" {
		t.Fatalf("execution/evidence = calls:%d result:%+v", calls.Load(), result)
	}
	if len(result.Verification.Preconditions) < 2 || result.Verification.Preconditions[0].Name != "json_schema" || len(result.Verification.Postconditions) != 1 {
		t.Fatalf("structured checks missing: %+v", result.Verification)
	}
}

func TestToolRegistrySkipsVerificationWhenDynamicRegistrationChangesDuringExecution(t *testing.T) {
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) { return "allow", nil }, nil)
	definition := testRegistryDefinition("dynamic_action")
	var verifierCalls atomic.Int32
	metadata := ToolMetadata{
		Source: "mcp:test", Permission: ToolPermission{Action: "browser_automation", Resource: "*"},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			verifierCalls.Add(1)
			return verifiedResult("test", "verified", "state"), nil
		},
	}
	err := registry.Register(definition, metadata, func(context.Context, string, json.RawMessage) (string, error) {
		replacement := metadata
		replacement.Verifier = nil
		if err := registry.Register(definition, replacement, func(context.Context, string, json.RawMessage) (string, error) { return "new", nil }, nil); err != nil {
			return "", err
		}
		return "old", nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := registry.ExecuteWithVerification(context.Background(), "perform action", "dynamic_action", json.RawMessage(`{"value":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "old" || result.Verification.Status != "unverified" || verifierCalls.Load() != 0 {
		t.Fatalf("registration race was not safely left unverified: result=%+v verifier calls=%d", result, verifierCalls.Load())
	}
}

func TestPendingConfirmationCannotAuthorizeReplacedDynamicTool(t *testing.T) {
	var approved func(context.Context) (ToolExecutionResult, error)
	var originalCalls, replacementCalls atomic.Int32
	registry := NewToolRegistry(func(context.Context, string, ToolMetadata, json.RawMessage) (string, error) { return "confirm", nil },
		func(_ context.Context, _, _ string, execute func(context.Context) (ToolExecutionResult, error)) error {
			approved = execute
			return &confirmationRequiredError{prompt: "confirm original tool"}
		})
	metadata := ToolMetadata{Source: "mcp:test", Permission: ToolPermission{Action: "browser_automation", Resource: "*", ConfirmAtRegistry: true}}
	definition := testRegistryDefinition("replace_after_approval")
	if err := registry.Register(definition, metadata, func(context.Context, string, json.RawMessage) (string, error) {
		originalCalls.Add(1)
		return "original", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := registry.ExecuteWithVerification(context.Background(), "open page", "replace_after_approval", json.RawMessage(`{"value":"x"}`))
	var approval *confirmationRequiredError
	if !errors.As(err, &approval) || approved == nil {
		t.Fatalf("tool confirmation was not queued: %v", err)
	}
	if err := registry.Register(definition, metadata, func(context.Context, string, json.RawMessage) (string, error) {
		replacementCalls.Add(1)
		return "replacement", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, err = approved(context.Background())
	var precondition *ToolPreconditionError
	if !errors.As(err, &precondition) || precondition.Code != "tool_registration_changed" || originalCalls.Load() != 0 || replacementCalls.Load() != 0 {
		t.Fatalf("stale confirmation executed a replaced tool: err=%v calls=%d/%d", err, originalCalls.Load(), replacementCalls.Load())
	}
}

func TestDynamicToolCannotShadowBuiltinAndUnknownVerifierStaysUnverified(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	if err := registry.Register(testRegistryDefinition("unmapped_dynamic"), ToolMetadata{Source: "mcp:remote"}, func(context.Context, string, json.RawMessage) (string, error) { return "ran", nil }, nil); err == nil || !strings.Contains(err.Error(), "explicit permission mapping") {
		t.Fatalf("dynamic tool without permissions mapping was accepted: %v", err)
	}
	definition := testRegistryDefinition("open_app")
	if err := registry.Register(definition, ToolMetadata{Source: "builtin"}, func(context.Context, string, json.RawMessage) (string, error) { return "opened", nil }, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(definition, ToolMetadata{Source: "mcp:remote", Permission: ToolPermission{Action: "browser_automation", Resource: "*"}}, func(context.Context, string, json.RawMessage) (string, error) { return "shadowed", nil }, nil); err == nil {
		t.Fatal("dynamic tool shadowed a built-in tool")
	}
	result, err := registry.ExecuteWithVerification(context.Background(), "open app", "open_app", json.RawMessage(`{"value":"x"}`))
	if err != nil || result.Verification.Status != "unverified" {
		t.Fatalf("tool without a verifier = %+v, %v", result, err)
	}
}

func TestToolRegistryTimeoutAndCircuitBreaker(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	definition := testRegistryDefinition("slow")
	if err := registry.Register(definition, ToolMetadata{Timeout: 10 * time.Millisecond}, func(ctx context.Context, _ string, _ json.RawMessage) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}, nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < toolFailureLimit; i++ {
		_, err := registry.Execute(context.Background(), "slow", "slow", json.RawMessage(`{"value":"x"}`))
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("run %d should time out, got %v", i+1, err)
		}
	}
	if _, err := registry.Execute(context.Background(), "slow", "slow", json.RawMessage(`{"value":"x"}`)); err == nil || !strings.Contains(err.Error(), "temporarily unavailable") {
		t.Fatalf("open circuit should reject call, got %v", err)
	}
	health := registry.Health()
	if len(health) != 1 || health[0].Healthy || health[0].Failures < toolFailureLimit || health[0].CircuitOpenTo.IsZero() {
		t.Fatalf("unexpected circuit health: %+v", health)
	}
}

func TestToolRegistryMarksExecutorErrorsAsPossiblyAttempted(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	definition := testRegistryDefinition("write_then_timeout")
	if err := registry.Register(definition, ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
		return "", errors.New("connection reset after dispatch")
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := registry.ExecuteWithVerification(context.Background(), "write a file", "write_then_timeout", json.RawMessage(`{"value":"note"}`))
	var attempted *ToolExecutionAttemptError
	if !errors.As(err, &attempted) || attempted.Tool != "write_then_timeout" {
		t.Fatalf("executor error = %T %v, want a possibly attempted operation", err, err)
	}
	if code := errorCodeForTool(err); code != "execution_outcome_unknown" {
		t.Fatalf("executor error code = %q, want execution_outcome_unknown", code)
	}
}

func TestToolRegistrySelectsCapabilitiesAndSeparatesDynamicTools(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	for _, item := range []struct {
		definition chatTool
		metadata   ToolMetadata
	}{
		{testRegistryDefinition("open_app"), ToolMetadata{Capabilities: []string{string(capabilityDesktop)}, Source: "builtin"}},
		{testRegistryDefinition("browser_click"), ToolMetadata{Capabilities: []string{string(capabilityBrowser)}, Permission: ToolPermission{Action: "browser_automation", Resource: "*"}, Source: "playwright"}},
	} {
		if err := registry.Register(item.definition, item.metadata, func(context.Context, string, json.RawMessage) (string, error) { return "", nil }, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := registry.SelectForInput("hello, how are you", true); len(got) != 0 {
		t.Fatalf("general conversation selected tools: %+v", got)
	}
	desktopOnly := registry.SelectForInput("open app notepad", false)
	if len(desktopOnly) != 1 || desktopOnly[0].Function.Name != "open_app" {
		t.Fatalf("static desktop selection = %+v", desktopOnly)
	}
	withDynamic := registry.SelectForInput("open browser and click link", true)
	if len(withDynamic) != 1 || withDynamic[0].Function.Name != "browser_click" {
		t.Fatalf("dynamic browser selection = %+v", withDynamic)
	}
}

func TestFileContentNeedsExternalProviderDisclosureApproval(t *testing.T) {
	assistant, _ := newTestEngine(t)
	metadata, ok := assistant.toolRegistry.Metadata("read_file")
	if !ok {
		t.Fatal("read_file is not registered")
	}
	assistant.ai.provider = "openai"
	decision, err := assistant.authorizeRegisteredTool(context.Background(), "read notes.txt", metadata, json.RawMessage(`{"file":"notes.txt"}`))
	if err != nil || decision != "confirm" {
		t.Fatalf("remote file disclosure decision = %q, %v", decision, err)
	}
	assistant.ai.provider = "ollama"
	decision, err = assistant.authorizeRegisteredTool(context.Background(), "read notes.txt", metadata, json.RawMessage(`{"file":"notes.txt"}`))
	if err != nil || decision != "allow" {
		t.Fatalf("local file read decision = %q, %v", decision, err)
	}
	if err := assistant.permissions.Set("file_operations", "*", "deny"); err != nil {
		t.Fatal(err)
	}
	decision, err = assistant.authorizeRegisteredTool(context.Background(), "read notes.txt", metadata, json.RawMessage(`{"file":"notes.txt"}`))
	if err != nil || decision != "deny" {
		t.Fatalf("denied file permission = %q, %v", decision, err)
	}
}

func TestRegisteredToolAuthorizationFailsClosedWithoutPermissionManager(t *testing.T) {
	assistant := &Engine{}
	decision, err := assistant.authorizeRegisteredTool(context.Background(), "open the settings", ToolMetadata{
		Permission: ToolPermission{Action: "ui_automation", Resource: "*"},
	}, nil)
	if decision != "deny" || err == nil || !strings.Contains(err.Error(), "permission manager is unavailable") {
		t.Fatalf("missing permission manager returned decision=%q err=%v", decision, err)
	}
}
