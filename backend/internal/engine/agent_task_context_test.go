package engine

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAgentPlanOutputReferencesRequireDirectDependenciesAndContentFields(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	for _, item := range []struct{ name, field string }{
		{"read_data", "value"}, {"write_body", "body"}, {"execute_command", "command"},
	} {
		definition := outputReferenceToolDefinition(item.name, item.field)
		if err := registry.Register(definition, ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
			return "ok", nil
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	allowed := map[string]struct{}{"read_data": {}, "write_body": {}, "execute_command": {}}
	base := AgentPlan{Goal: "read then write", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_data", Summary: "Read source", Arguments: json.RawMessage(`{"value":"notes.txt"}`)},
		{ID: "write", Agent: AgentFile, Tool: "write_body", Summary: "Use source content", Arguments: json.RawMessage(`{"body":"Summary: {{read.output}}"}`), DependsOn: []string{"read"}},
	}}
	if err := validateAgentPlan(base, registry, allowed); err != nil {
		t.Fatalf("direct content dependency was rejected: %v", err)
	}

	withoutDependency := base
	withoutDependency.Steps = append([]AgentPlanStep(nil), base.Steps...)
	withoutDependency.Steps[1].DependsOn = nil
	if err := validateAgentPlan(withoutDependency, registry, allowed); err == nil || !strings.Contains(err.Error(), "direct dependency") {
		t.Fatalf("missing direct dependency error = %v", err)
	}

	commandPlan := base
	commandPlan.Steps = append([]AgentPlanStep(nil), base.Steps...)
	commandPlan.Steps[1].Tool = "execute_command"
	commandPlan.Steps[1].Summary = "Run a command"
	commandPlan.Steps[1].Arguments = json.RawMessage(`{"command":"{{read.output}}"}`)
	if err := validateAgentPlan(commandPlan, registry, allowed); err == nil || !strings.Contains(err.Error(), "content fields") {
		t.Fatalf("command output reference error = %v", err)
	}
}

func TestAgentSupervisorResolvesBoundedOutputIntoDependentContentField(t *testing.T) {
	registry := NewToolRegistry(nil, nil)
	if err := registry.Register(outputReferenceToolDefinition("read_data", "value"), ToolMetadata{
		Capabilities: []string{string(capabilityFiles)},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			return ToolVerificationResult{Status: "observed", Method: "test_read", Summary: "Local source observed."}, nil
		},
	}, func(context.Context, string, json.RawMessage) (string, error) {
		return "Important note: 42", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	var observedBody string
	if err := registry.Register(outputReferenceToolDefinition("write_body", "body"), ToolMetadata{
		Capabilities: []string{string(capabilityFiles)},
		Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
			return verifiedResult("test_file_write", "The test file postcondition was observed.", "write_completed"), nil
		},
	}, func(_ context.Context, _ string, arguments json.RawMessage) (string, error) {
		var args struct {
			Body string `json:"body"`
		}
		if err := json.Unmarshal(arguments, &args); err != nil {
			return "", err
		}
		observedBody = args.Body
		return "content saved", nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	plan := AgentPlan{Goal: "read then use the result", Steps: []AgentPlanStep{
		{ID: "read", Agent: AgentFile, Tool: "read_data", Summary: "Read source", Arguments: json.RawMessage(`{"value":"notes.txt"}`)},
		{ID: "write", Agent: AgentFile, Tool: "write_body", Summary: "Write a summary", Arguments: json.RawMessage(`{"body":"Summary: {{read.output}}"}`), DependsOn: []string{"read"}},
	}}
	results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "read a file and write a summary then", plan, registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	if observedBody != "Summary: Important note: 42" || len(results) != 2 || results[1].Status != "completed" {
		t.Fatalf("resolved tool body = %q; results = %+v", observedBody, results)
	}
	var storedArguments map[string]string
	if err := json.Unmarshal(results[1].Step.Arguments, &storedArguments); err != nil || storedArguments["body"] != observedBody {
		t.Fatalf("materialized step arguments = %s, err=%v", results[1].Step.Arguments, err)
	}
}

func TestAgentSupervisorRejectsUnverifiedOrOversizedOutputReferencesBeforeDependentAction(t *testing.T) {
	for _, testCase := range []struct {
		name         string
		output       string
		verification string
		dependent    string
	}{
		{name: "unverified source", output: "data", verification: "unverified", dependent: "cancelled"},
		{name: "oversized source", output: strings.Repeat("x", maxAgentStepOutputReferenceBytes+1), verification: "observed", dependent: "failed"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			registry := NewToolRegistry(nil, nil)
			if err := registry.Register(outputReferenceToolDefinition("read_data", "value"), ToolMetadata{
				Capabilities: []string{string(capabilityFiles)},
				Verifier: func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error) {
					if testCase.verification == "unverified" {
						return unverifiedResult("test", "No evidence."), nil
					}
					return ToolVerificationResult{Status: "observed", Method: "test", Summary: "Observed."}, nil
				},
			}, func(context.Context, string, json.RawMessage) (string, error) { return testCase.output, nil }, nil); err != nil {
				t.Fatal(err)
			}
			var dependentCalls atomic.Int32
			if err := registry.Register(outputReferenceToolDefinition("write_body", "body"), ToolMetadata{Capabilities: []string{string(capabilityFiles)}}, func(context.Context, string, json.RawMessage) (string, error) {
				dependentCalls.Add(1)
				return "unexpected", nil
			}, nil); err != nil {
				t.Fatal(err)
			}
			plan := AgentPlan{Goal: "read then write", Steps: []AgentPlanStep{
				{ID: "read", Agent: AgentFile, Tool: "read_data", Summary: "Read source", Arguments: json.RawMessage(`{"value":"notes.txt"}`)},
				{ID: "write", Agent: AgentFile, Tool: "write_body", Summary: "Write body", Arguments: json.RawMessage(`{"body":"{{read.output}}"}`), DependsOn: []string{"read"}},
			}}
			results, err := newMultiAgentSupervisor(registry).ExecutePlan(context.Background(), "read file then write note", plan, registry, nil)
			if err == nil {
				t.Fatalf("output reference failure = %v", err)
			}
			if dependentCalls.Load() != 0 || len(results) != 2 || results[1].Status != testCase.dependent {
				t.Fatalf("dependent action ran after unsafe reference: calls=%d results=%+v", dependentCalls.Load(), results)
			}
		})
	}
}

func TestAgentOutputReferenceMaterializerPreservesJSONAndRejectsMalformedTemplates(t *testing.T) {
	allowed := map[string]struct{}{"read": {}}
	arguments, err := materializeAgentStepArguments(json.RawMessage(`{"body":"{{read.output}}","count":9007199254740991}`), map[string]string{"read": "line 1\nline 2"}, allowed)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Body  string      `json:"body"`
		Count json.Number `json:"count"`
	}
	if err := json.Unmarshal(arguments, &decoded); err != nil || decoded.Body != "line 1\nline 2" || decoded.Count.String() != "9007199254740991" {
		t.Fatalf("materialized JSON = %s, decoded=%+v, err=%v", arguments, decoded, err)
	}
	if err := validateAgentStepOutputReferences(json.RawMessage(`{"body":"{{read.output"}`), allowed); err == nil {
		t.Fatal("malformed output reference was accepted")
	}
	if _, err := materializeAgentStepArguments(json.RawMessage(`{"body":"{{missing.output}}"}`), nil, allowed); err == nil {
		t.Fatal("missing dependency output was accepted")
	}
}

func outputReferenceToolDefinition(name, field string) chatTool {
	return chatTool{Type: "function", Function: chatToolFunction{
		Name: name, Description: "bounded content field test tool",
		Parameters: objectSchema(map[string]any{field: map[string]any{"type": "string"}}, field),
	}}
}
