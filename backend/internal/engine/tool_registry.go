package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"
)

const (
	defaultToolTimeout  = 15 * time.Second
	maxToolArguments    = 256 << 10
	toolFailureLimit    = 3
	toolCircuitCooldown = 20 * time.Second
)

type ToolPermission struct {
	Action             string `json:"action,omitempty"`
	Resource           string `json:"resource,omitempty"`
	Owner              string `json:"owner"`
	ConfirmAtRegistry  bool   `json:"confirmAtRegistry,omitempty"`
	ExternalDisclosure bool   `json:"externalDisclosure,omitempty"`
}

type ToolMetadata struct {
	Name         string               `json:"name"`
	Description  string               `json:"description"`
	Capabilities []string             `json:"capabilities"`
	Permission   ToolPermission       `json:"permission"`
	Timeout      time.Duration        `json:"timeout"`
	Source       string               `json:"source"`
	Definition   chatTool             `json:"-"`
	Schema       *jsonschema.Resolved `json:"-"`
	Execute      ToolExecutor         `json:"-"`
	HealthCheck  ToolHealthCheck      `json:"-"`
	Verifier     ToolVerifier         `json:"-"`
	order        int
}

type ToolExecutor func(context.Context, string, json.RawMessage) (string, error)
type ToolHealthCheck func(context.Context) error
type ToolVerifier func(context.Context, string, json.RawMessage, string) (ToolVerificationResult, error)
type ToolConfirmation func(context.Context, string, string, func(context.Context) (ToolExecutionResult, error)) error
type ToolAuthorization func(context.Context, string, ToolMetadata, json.RawMessage) (string, error)

type registeredPermissionApprovalKey struct{}

type registeredPermissionApproval struct {
	Action   string
	Resource string
}

type registeredToolInvocationKey struct{}

type registeredToolInvocation struct {
	Authorize func(context.Context) (context.Context, error)
	Verify    func(context.Context, string) (ToolExecutionResult, error)
}

func permissionApprovedByRegistry(ctx context.Context, action, resource string) bool {
	if ctx == nil {
		return false
	}
	approval, ok := ctx.Value(registeredPermissionApprovalKey{}).(registeredPermissionApproval)
	if !ok || !strings.EqualFold(approval.Action, action) {
		return false
	}
	return approval.Resource == "*" || strings.EqualFold(approval.Resource, resource)
}

// ToolPreconditionError identifies failures that occur before an executor runs.
// Only these failures may be considered for an alternative tool.
type ToolPreconditionError struct {
	Code string
	Err  error
}

func (e *ToolPreconditionError) Error() string {
	if e == nil || e.Err == nil {
		return "tool precondition failed"
	}
	return e.Err.Error()
}

func (e *ToolPreconditionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ToolExecutionAttemptError marks failures returned after the registered
// executor was entered. The operation may have taken effect even when the
// caller received an error, so callers must not blindly repeat it.
type ToolExecutionAttemptError struct {
	Tool string
	Err  error
}

func (e *ToolExecutionAttemptError) Error() string {
	if e == nil || e.Err == nil {
		return "tool execution outcome is unknown"
	}
	return e.Err.Error()
}

func (e *ToolExecutionAttemptError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ToolOutcomeBoundaryError stops model narration when independent evidence is
// insufficient to establish the result of a tool action.
type ToolOutcomeBoundaryError struct {
	Tool      string
	Status    string
	Summary   string
	Attempted bool
	Cause     error
}

func (e *ToolOutcomeBoundaryError) Error() string {
	if e == nil {
		return "tool outcome is not verified"
	}
	return e.UserMessage()
}

func (e *ToolOutcomeBoundaryError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *ToolOutcomeBoundaryError) UserMessage() string {
	if e == nil {
		return "The action outcome is not verified. Check the current state before retrying."
	}
	switch e.Status {
	case "accepted":
		return "The action was accepted, but its final outcome is not verified. Check its status before repeating the action."
	case "failed":
		return "The action was attempted, but verification did not find the expected state. Check the current state before repeating the action."
	case "unverified", "not_run":
		if e.Attempted {
			return "The action may have taken effect, but its result is not verified. Check the current state before repeating the action."
		}
		return "The action was not verified. Check the current state before repeating the action."
	default:
		return "The action outcome is not verified. Check the current state before retrying."
	}
}

type VerificationCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Method string `json:"method,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type ToolVerificationResult struct {
	Status         string              `json:"status"`
	Method         string              `json:"method"`
	Summary        string              `json:"summary"`
	Preconditions  []VerificationCheck `json:"preconditions,omitempty"`
	Postconditions []VerificationCheck `json:"postconditions,omitempty"`
}

type ToolExecutionResult struct {
	Output       string                 `json:"output,omitempty"`
	Verification ToolVerificationResult `json:"verification"`
}

type ToolHealth struct {
	Name          string    `json:"name"`
	Source        string    `json:"source"`
	Healthy       bool      `json:"healthy"`
	Calls         uint64    `json:"calls"`
	Failures      uint64    `json:"failures"`
	LastErrorCode string    `json:"lastErrorCode,omitempty"`
	LastLatencyMs int64     `json:"lastLatencyMs,omitempty"`
	LastSuccessAt time.Time `json:"lastSuccessAt,omitempty"`
	CircuitOpenTo time.Time `json:"circuitOpenTo,omitempty"`
}

type registeredTool struct {
	ToolMetadata
	health ToolHealth
}

// ToolRegistry is the only AI-tool execution entry point. Definitions, schemas,
// capability tags, permission ownership and bounded health state live together.
type ToolRegistry struct {
	mu        sync.RWMutex
	tools     map[string]*registeredTool
	sequence  int
	authorize ToolAuthorization
	confirm   ToolConfirmation
	audit     func(name, decision, status, errorCode string, latency time.Duration)
}

func (e *Engine) initializeToolRegistry() error {
	registry := NewToolRegistry(e.authorizeRegisteredTool, func(ctx context.Context, input, prompt string, execute func(context.Context) (ToolExecutionResult, error)) error {
		return e.queueRegisteredConfirmation(ctx, input, prompt, execute)
	})
	registry.audit = func(name, decision, status, errorCode string, latency time.Duration) {
		e.recordAudit("tool_execution", name, decision, status, errorCode, latency.Milliseconds())
	}
	e.toolRegistry = registry
	for _, definition := range aiTools {
		metadata := toolMetadataFor(definition)
		metadata.Verifier = e.verifierForTool(definition.Function.Name)
		if metadata.Permission.Resource == "workspace" {
			metadata.Permission.Resource = e.root
		}
		name := definition.Function.Name
		if err := registry.Register(definition, metadata, func(ctx context.Context, input string, args json.RawMessage) (string, error) {
			return e.runAIToolContext(ctx, input, name, args)
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) authorizeRegisteredTool(ctx context.Context, input string, metadata ToolMetadata, arguments json.RawMessage) (string, error) {
	decision := "allow"
	if metadata.Permission.Action != "" {
		if e.permissions == nil {
			return "deny", errors.New("permission manager is unavailable")
		}
		var err error
		decision, err = e.permissions.Decision(metadata.Permission.Action, metadata.Permission.Resource)
		if err != nil {
			return "deny", err
		}
	}
	if decision == "deny" {
		return decision, nil
	}
	if decision == "allow" && registeredActionNeedsConfirmation(metadata.Name, arguments) {
		return "confirm", nil
	}
	if metadata.Permission.ExternalDisclosure && e.externalAIContentDisclosureRequired() {
		return "confirm", nil
	}
	return decision, nil
}

func registeredActionNeedsConfirmation(name string, arguments json.RawMessage) bool {
	if name == "device_control" {
		var args struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(arguments, &args) == nil {
			switch strings.ToLower(strings.TrimSpace(args.Action)) {
			case "shutdown_pc", "restart_pc":
				return true
			}
		}
		return false
	}
	if name == "manage_applications" {
		var args struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(arguments, &args) == nil {
			switch strings.ToLower(strings.TrimSpace(args.Action)) {
			case "close", "restart":
				return true
			}
		}
		return false
	}
	if name != "ui_automate" {
		return false
	}
	var args struct {
		Action string `json:"action"`
		Target string `json:"target"`
		Role   string `json:"role"`
		Keys   string `json:"keys"`
		Submit bool   `json:"submit"`
	}
	if json.Unmarshal(arguments, &args) != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(args.Action)) {
	case "mouse_click", "mouse_drag":
		return true
	case "type":
		return args.Submit
	case "click", "select":
		return containsSensitiveActionWord(args.Target, args.Role)
	case "press_keys":
		keys := strings.ToLower(strings.TrimSpace(args.Keys))
		keys = strings.NewReplacer(" ", "", "+", "", "-", "", "_", "").Replace(keys)
		switch keys {
		case "enter", "return", "delete", "backspace", "altf4", "ctrlw", "ctrlshiftw", "ctrlshiftdelete", "ctrlx", "ctrls", "ctrlenter":
			return true
		}
	}
	return false
}

func containsSensitiveActionWord(values ...string) bool {
	sensitive := map[string]struct{}{
		"send": {}, "submit": {}, "delete": {}, "remove": {}, "trash": {}, "purchase": {}, "buy": {}, "pay": {}, "payment": {},
		"transfer": {}, "confirm": {}, "publish": {}, "post": {}, "share": {}, "disconnect": {}, "signout": {}, "logout": {},
		"uninstall": {}, "format": {}, "reset": {}, "shutdown": {}, "restart": {}, "close": {}, "archive": {},
	}
	for _, value := range values {
		for _, token := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
			if _, exists := sensitive[token]; exists {
				return true
			}
		}
	}
	return false
}

func (e *Engine) ToolHealth() []ToolHealth {
	if e.toolRegistry == nil {
		return nil
	}
	return e.toolRegistry.Health()
}

func NewToolRegistry(authorize ToolAuthorization, confirm ToolConfirmation) *ToolRegistry {
	return &ToolRegistry{
		tools:     make(map[string]*registeredTool),
		authorize: authorize,
		confirm:   confirm,
	}
}

func (r *ToolRegistry) Register(definition chatTool, meta ToolMetadata, executor ToolExecutor, healthCheck ToolHealthCheck) error {
	if r == nil {
		return errors.New("tool registry is unavailable")
	}
	name := strings.TrimSpace(definition.Function.Name)
	if name == "" || executor == nil {
		return errors.New("tool name and executor are required")
	}
	if name == "run_terminal_command" {
		return errors.New("arbitrary shell execution is not available through the AI tool registry")
	}
	if definition.Function.Parameters == nil {
		return fmt.Errorf("tool %q has no input schema", name)
	}
	schemaBytes, err := json.Marshal(definition.Function.Parameters)
	if err != nil {
		return fmt.Errorf("encode schema for tool %q: %w", name, err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(schemaBytes, &schema); err != nil {
		return fmt.Errorf("decode schema for tool %q: %w", name, err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return fmt.Errorf("resolve schema for tool %q: %w", name, err)
	}
	if meta.Timeout <= 0 {
		meta.Timeout = defaultToolTimeout
	}
	if meta.Source == "" {
		meta.Source = "builtin"
	}
	if (meta.Permission.ConfirmAtRegistry || meta.Permission.ExternalDisclosure) && meta.Permission.Action == "" {
		return fmt.Errorf("tool %q requires a permission action for confirmation or disclosure policy", name)
	}
	if meta.Source != "builtin" && meta.Permission.Action == "" {
		return fmt.Errorf("dynamic tool %q requires explicit permission mapping", name)
	}
	if meta.Permission.ExternalDisclosure && !meta.Permission.ConfirmAtRegistry {
		return fmt.Errorf("tool %q external disclosure policy must require registry confirmation", name)
	}
	meta.Name = name
	meta.Description = definition.Function.Description
	meta.Definition = definition
	meta.Schema = resolved
	meta.Execute = executor
	meta.HealthCheck = healthCheck
	meta.Capabilities = uniqueStrings(meta.Capabilities)
	if meta.Permission.Owner == "" {
		meta.Permission.Owner = "tool handler"
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if existing := r.tools[name]; existing != nil && (existing.Source != meta.Source || existing.Source == "builtin") {
		return fmt.Errorf("tool %q is already registered by source %q", name, existing.Source)
	}
	r.sequence++
	health := ToolHealth{Name: name, Source: meta.Source, Healthy: true}
	if existing := r.tools[name]; existing != nil {
		health = existing.health
		health.Source = meta.Source
	}
	meta.order = r.sequence
	r.tools[name] = &registeredTool{ToolMetadata: meta, health: health}
	return nil
}

func (r *ToolRegistry) RemoveSource(source string) {
	if r == nil || source == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for name, tool := range r.tools {
		if tool.Source == source {
			delete(r.tools, name)
		}
	}
}

func (r *ToolRegistry) SelectForInput(input string, includeDynamic bool) []chatTool {
	if r == nil {
		return nil
	}
	capabilities := inferToolCapabilities(input)
	if len(capabilities) == 0 {
		return nil
	}
	r.mu.RLock()
	selected := make([]*registeredTool, 0, len(r.tools))
	for _, tool := range r.tools {
		if tool.Source != "builtin" && !includeDynamic {
			continue
		}
		if toolMatchesCapabilities(tool.Capabilities, capabilities) {
			selected = append(selected, tool)
		}
	}
	r.mu.RUnlock()
	sort.Slice(selected, func(i, j int) bool { return selected[i].order < selected[j].order })
	out := make([]chatTool, 0, len(selected))
	for _, tool := range selected {
		out = append(out, tool.Definition)
	}
	return out
}

func (r *ToolRegistry) Metadata(name string) (ToolMetadata, bool) {
	if r == nil {
		return ToolMetadata{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	tool, ok := r.tools[name]
	if !ok {
		return ToolMetadata{}, false
	}
	metadata := tool.ToolMetadata
	metadata.Capabilities = append([]string(nil), metadata.Capabilities...)
	return metadata, true
}

func (r *ToolRegistry) SelectedMetadata(input string, includeDynamic bool) []ToolMetadata {
	definitions := r.SelectForInput(input, includeDynamic)
	metadata := make([]ToolMetadata, 0, len(definitions))
	for _, definition := range definitions {
		if item, ok := r.Metadata(definition.Function.Name); ok {
			metadata = append(metadata, item)
		}
	}
	return metadata
}

func (r *ToolRegistry) ValidateArguments(name string, arguments json.RawMessage) (ToolMetadata, error) {
	metadata, ok := r.Metadata(name)
	if !ok {
		return ToolMetadata{}, fmt.Errorf("tool %q is not registered", name)
	}
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	if len(arguments) > maxToolArguments {
		return ToolMetadata{}, fmt.Errorf("tool %q arguments exceed the size limit", name)
	}
	var instance any
	if err := json.Unmarshal(arguments, &instance); err != nil {
		return ToolMetadata{}, fmt.Errorf("tool %q arguments are not valid JSON: %w", name, err)
	}
	if err := metadata.Schema.Validate(instance); err != nil {
		return ToolMetadata{}, fmt.Errorf("tool %q arguments do not match its JSON Schema: %w", name, err)
	}
	return metadata, nil
}

func (r *ToolRegistry) Execute(ctx context.Context, input, name string, arguments json.RawMessage) (string, error) {
	metadata, ok := r.Metadata(name)
	if !ok {
		return "", &ToolPreconditionError{Code: "tool_unavailable", Err: fmt.Errorf("tool %q is not registered", name)}
	}
	return r.executeVersioned(ctx, input, name, arguments, false, metadata.order)
}

// ExecuteWithVerification runs a registered tool once and returns its output
// together with bounded, structured postcondition evidence. Verification errors
// never cause the underlying action to be retried.
func (r *ToolRegistry) ExecuteWithVerification(ctx context.Context, input, name string, arguments json.RawMessage) (ToolExecutionResult, error) {
	metadata, exists := r.Metadata(name)
	if !exists {
		return ToolExecutionResult{}, fmt.Errorf("tool %q is not registered", name)
	}
	output, err := r.executeVersioned(ctx, input, name, arguments, false, metadata.order)
	if err != nil {
		return ToolExecutionResult{Verification: ToolVerificationResult{
			Status: "not_run", Method: "tool_execution", Summary: "Postconditions were not checked because the tool did not complete.",
			Preconditions: []VerificationCheck{{Name: "tool_execution", Status: "failed", Method: "registry"}},
		}}, err
	}
	return r.verificationForExecution(ctx, input, name, arguments, output, metadata), nil
}

func (r *ToolRegistry) verificationForExecution(ctx context.Context, input, name string, arguments json.RawMessage, output string, metadata ToolMetadata) ToolExecutionResult {
	current, stillRegistered := r.Metadata(name)
	if !stillRegistered || current.order != metadata.order {
		return ToolExecutionResult{Output: output, Verification: ToolVerificationResult{
			Status: "unverified", Method: "registry_changed", Summary: "The registered tool changed during execution, so its result could not be safely verified.",
			Preconditions: []VerificationCheck{{Name: "json_schema", Status: "passed", Method: "registry"}, {Name: "tool_registration", Status: "unknown", Method: "registry"}},
		}}
	}
	permissionStatus := "passed"
	permissionMethod := "permission_manager"
	if metadata.Permission.Action == "" {
		permissionStatus = "not_required"
		permissionMethod = "registry_policy"
	} else {
		r.mu.RLock()
		authorizerConfigured := r.authorize != nil
		r.mu.RUnlock()
		if !authorizerConfigured {
			permissionStatus = "not_checked"
			permissionMethod = "registry_policy"
		}
	}
	healthStatus := "not_configured"
	if metadata.HealthCheck != nil {
		healthStatus = "passed"
	}
	result := ToolExecutionResult{Output: output, Verification: ToolVerificationResult{
		Status: "unverified", Method: "none", Summary: "The tool returned without an independent postcondition verifier.",
		Preconditions: []VerificationCheck{
			{Name: "json_schema", Status: "passed", Method: "registry"},
			{Name: "permission", Status: permissionStatus, Method: permissionMethod},
			{Name: "tool_health", Status: healthStatus, Method: "registry"},
		},
	}}
	if metadata.Verifier == nil {
		if isReadOnlyAgentTool(name) {
			result.Verification = ToolVerificationResult{
				Status: "observed", Method: "read_only_tool_result", Summary: "The read-only tool returned its requested observation.",
				Preconditions:  result.Verification.Preconditions,
				Postconditions: []VerificationCheck{{Name: "tool_observation", Status: "passed", Method: "read_only_tool_result"}},
			}
		}
		return result
	}
	if ctx == nil {
		ctx = context.Background()
	}
	verifyCtx, cancel := context.WithTimeout(ctx, metadata.Timeout)
	defer cancel()
	verification, verifyErr := metadata.Verifier(verifyCtx, input, arguments, output)
	if verifyErr != nil {
		verification = ToolVerificationResult{
			Status: "unverified", Method: "verification_error", Summary: "The postcondition check could not be completed.",
			Preconditions:  result.Verification.Preconditions,
			Postconditions: []VerificationCheck{{Name: "postcondition", Status: "unknown", Method: "verifier", Detail: errorCodeForTool(verifyErr)}},
		}
	}
	verification = normalizeToolVerification(verification, result.Verification.Preconditions)
	result.Verification = verification
	return result
}

func (r *ToolRegistry) execute(ctx context.Context, input, name string, arguments json.RawMessage, confirmationApproved bool) (string, error) {
	return r.executeVersioned(ctx, input, name, arguments, confirmationApproved, 0)
}

func (r *ToolRegistry) executeVersioned(ctx context.Context, input, name string, arguments json.RawMessage, confirmationApproved bool, expectedOrder int) (string, error) {
	if r == nil {
		return "", errors.New("tool registry is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.RLock()
	tool := r.tools[name]
	if tool == nil {
		r.mu.RUnlock()
		return "", &ToolPreconditionError{Code: "tool_unavailable", Err: fmt.Errorf("tool %q is not registered", name)}
	}
	metadata, executor := tool.ToolMetadata, tool.Execute
	healthCheck := tool.HealthCheck
	openUntil := tool.health.CircuitOpenTo
	r.mu.RUnlock()
	if expectedOrder != 0 && metadata.order != expectedOrder {
		return "", &ToolPreconditionError{Code: "tool_registration_changed", Err: fmt.Errorf("tool %q changed after it was selected", name)}
	}
	if time.Now().Before(openUntil) {
		if r.audit != nil {
			r.audit(name, "allow", "circuit_open", "circuit_open", 0)
		}
		return "", &ToolPreconditionError{Code: "circuit_open", Err: fmt.Errorf("tool %q is temporarily unavailable after repeated failures", name)}
	}
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	if len(arguments) > maxToolArguments {
		return "", fmt.Errorf("tool %q arguments exceed the size limit", name)
	}
	var instance any
	if err := json.Unmarshal(arguments, &instance); err != nil {
		return "", fmt.Errorf("tool %q arguments are not valid JSON: %w", name, err)
	}
	if err := metadata.Schema.Validate(instance); err != nil {
		return "", fmt.Errorf("tool %q arguments do not match its JSON Schema: %w", name, err)
	}
	decision := "allow"
	if metadata.Permission.Action != "" && r.authorize == nil {
		return "", fmt.Errorf("tool %q has no configured permission authorizer", name)
	}
	if r.authorize != nil {
		var err error
		decision, err = r.authorize(ctx, input, metadata, arguments)
		if err != nil {
			if r.audit != nil {
				r.audit(name, "error", "authorization_error", errorCodeForTool(err), 0)
			}
			return "", err
		}
	}
	needsConfirmation := !confirmationApproved && decision == "confirm"
	if needsConfirmation {
		if r.confirm == nil {
			return "", fmt.Errorf("tool %q requires explicit confirmation", name)
		}
		return "", r.confirm(ctx, input, toolConfirmationPrompt(metadata), func(approvedCtx context.Context) (ToolExecutionResult, error) {
			approvedOutput, err := r.executeVersioned(approvedCtx, input, name, arguments, true, metadata.order)
			if err != nil {
				return ToolExecutionResult{}, err
			}
			return r.verificationForExecution(approvedCtx, input, name, arguments, approvedOutput, metadata), nil
		})
	}
	switch decision {
	case "deny":
		if r.audit != nil {
			r.audit(name, decision, "denied", "permission_denied", 0)
		}
		return "", fmt.Errorf("tool %q is denied by the permission manager", name)
	case "allow", "confirm":
	default:
		return "", fmt.Errorf("tool %q has an invalid permission decision", name)
	}
	if healthCheck != nil {
		if err := healthCheck(ctx); err != nil {
			if r.audit != nil {
				r.audit(name, decision, "health_check_failed", errorCodeForTool(err), 0)
			}
			r.recordFailure(name, errorCodeForTool(err))
			return "", &ToolPreconditionError{Code: "health_check_failed", Err: fmt.Errorf("tool %q failed its health check: %w", name, err)}
		}
	}
	toolCtx, cancel := context.WithTimeout(ctx, metadata.Timeout)
	defer cancel()
	if confirmationApproved && metadata.Permission.Action != "" {
		toolCtx = context.WithValue(toolCtx, registeredPermissionApprovalKey{}, registeredPermissionApproval{
			Action: metadata.Permission.Action, Resource: metadata.Permission.Resource,
		})
	}
	toolCtx = context.WithValue(toolCtx, registeredToolInvocationKey{}, registeredToolInvocation{
		Authorize: func(approvedCtx context.Context) (context.Context, error) {
			if r.authorize == nil {
				if metadata.Permission.Action != "" {
					return approvedCtx, errors.New("tool permission authorizer is unavailable")
				}
				return approvedCtx, nil
			}
			approvedDecision, authorizeErr := r.authorize(approvedCtx, input, metadata, arguments)
			if authorizeErr != nil {
				return approvedCtx, authorizeErr
			}
			if approvedDecision == "deny" {
				return approvedCtx, fmt.Errorf("tool %q was denied while awaiting confirmation", name)
			}
			if approvedDecision != "allow" && approvedDecision != "confirm" {
				return approvedCtx, fmt.Errorf("tool %q received an invalid authorization while awaiting confirmation", name)
			}
			if approvedDecision == "confirm" && metadata.Permission.Action != "" {
				approvedCtx = context.WithValue(approvedCtx, registeredPermissionApprovalKey{}, registeredPermissionApproval{
					Action: metadata.Permission.Action, Resource: metadata.Permission.Resource,
				})
			}
			return approvedCtx, nil
		},
		Verify: func(verifyCtx context.Context, output string) (ToolExecutionResult, error) {
			return r.verificationForExecution(verifyCtx, input, name, arguments, output, metadata), nil
		},
	})
	started := time.Now()
	output, err := executor(toolCtx, input, arguments)
	var confirmation *confirmationRequiredError
	if errors.As(err, &confirmation) {
		if r.audit != nil {
			r.audit(name, decision, "awaiting_approval", "approval_required", time.Since(started))
		}
		return "", err
	}
	if err == nil && toolCtx.Err() != nil {
		err = toolCtx.Err()
	}
	latency := time.Since(started)
	r.recordResult(name, latency, err)
	status, code := "completed", ""
	if err != nil {
		status, code = "failed", errorCodeForTool(err)
	}
	slog.Info("[AGENT] tool execution", "tool", name, "source", metadata.Source, "status", status, "error_code", code, "latency_ms", latency.Milliseconds())
	if r.audit != nil {
		r.audit(name, decision, status, code, latency)
	}
	if err != nil {
		var precondition *ToolPreconditionError
		if errors.As(err, &precondition) {
			return "", err
		}
		return "", &ToolExecutionAttemptError{Tool: name, Err: err}
	}
	return output, nil
}

func (r *ToolRegistry) CheckHealth(ctx context.Context) []ToolHealth {
	if r == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.RLock()
	checks := make([]struct {
		name  string
		check ToolHealthCheck
	}, 0, len(r.tools))
	for name, tool := range r.tools {
		checks = append(checks, struct {
			name  string
			check ToolHealthCheck
		}{name: name, check: tool.HealthCheck})
	}
	r.mu.RUnlock()
	for _, item := range checks {
		if item.check == nil {
			continue
		}
		if err := item.check(ctx); err != nil {
			r.recordFailure(item.name, errorCodeForTool(err))
		} else {
			r.recordResult(item.name, 0, nil)
		}
	}
	return r.Health()
}

func (r *ToolRegistry) Health() []ToolHealth {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]ToolHealth, 0, len(r.tools))
	for _, tool := range r.tools {
		health := tool.health
		health.Healthy = !time.Now().Before(health.CircuitOpenTo) && health.LastErrorCode == ""
		out = append(out, health)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *ToolRegistry) recordResult(name string, elapsed time.Duration, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tool := r.tools[name]
	if tool == nil {
		return
	}
	tool.health.Calls++
	tool.health.LastLatencyMs = elapsed.Milliseconds()
	if err == nil {
		tool.health.Failures = 0
		tool.health.LastErrorCode = ""
		tool.health.LastSuccessAt = time.Now().UTC()
		tool.health.CircuitOpenTo = time.Time{}
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	tool.health.Failures++
	tool.health.LastErrorCode = errorCodeForTool(err)
	if tool.health.Failures >= toolFailureLimit {
		tool.health.CircuitOpenTo = time.Now().Add(toolCircuitCooldown).UTC()
	}
}

func (r *ToolRegistry) recordFailure(name, errorCode string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tool := r.tools[name]
	if tool == nil {
		return
	}
	tool.health.Failures++
	tool.health.LastErrorCode = errorCode
	if tool.health.Failures >= toolFailureLimit {
		tool.health.CircuitOpenTo = time.Now().Add(toolCircuitCooldown).UTC()
	}
}

func toolMetadataFor(definition chatTool) ToolMetadata {
	name := definition.Function.Name
	caps := capabilitiesForTool(name)
	capabilities := make([]string, 0, len(caps))
	for _, cap := range caps {
		capabilities = append(capabilities, string(cap))
	}
	permission := ToolPermission{Owner: "tool handler"}
	switch name {
	case "open_app":
		permission = ToolPermission{Action: "open_app", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true}
	case "open_website":
		permission = ToolPermission{Action: "open_app", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true}
	case "manage_applications":
		permission = ToolPermission{Action: "manage_apps", Resource: "*", Owner: "permission manager"}
	case "ui_automate":
		permission = ToolPermission{Action: "ui_automation", Resource: "*", Owner: "permission manager"}
	case "inspect_desktop":
		permission = ToolPermission{Action: "system_access", Resource: "*", Owner: "permission manager"}
	case "device_control":
		permission = ToolPermission{Action: "device_control", Resource: "*", Owner: "permission manager"}
	case "system_info":
		permission = ToolPermission{Action: "system_monitor", Resource: "*", Owner: "permission manager"}
	case "manage_files_advanced", "list_files", "create_directory":
		permission = ToolPermission{Action: "file_operations", Resource: "*", Owner: "permission manager"}
	case "create_file", "create_react_project":
		permission = ToolPermission{Action: "create_file", Resource: "workspace", Owner: "permission manager"}
	case "read_file":
		permission = ToolPermission{Action: "file_operations", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true, ExternalDisclosure: true}
	case "append_file":
		permission = ToolPermission{Action: "append_file", Resource: "workspace", Owner: "permission manager"}
	case "manage_permissions":
		permission = ToolPermission{Action: "manage_permissions", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true}
	case "media_control":
		permission = ToolPermission{Action: "device_control", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true}
	default:
		if strings.HasPrefix(name, "browser_") {
			capabilities = []string{string(capabilityBrowser)}
			permission = ToolPermission{Action: "browser_automation", Resource: "*", Owner: "permission manager", ConfirmAtRegistry: true, ExternalDisclosure: true}
		} else if strings.Contains(name, "gmail") || strings.Contains(name, "whatsapp") || strings.Contains(name, "outlook") || strings.Contains(name, "sms") || strings.Contains(name, "calendar") {
			permission.Owner = "communication integration manager"
		}
	}
	return ToolMetadata{Name: name, Description: definition.Function.Description, Capabilities: capabilities, Permission: permission, Timeout: toolTimeout(name), Source: "builtin"}
}

func toolTimeout(name string) time.Duration {
	switch name {
	case "media_control":
		return 35 * time.Second
	case "create_react_project":
		return 60 * time.Second
	default:
		if strings.HasPrefix(name, "browser_") {
			return 30 * time.Second
		}
		if strings.Contains(name, "gmail") || strings.Contains(name, "whatsapp") || strings.Contains(name, "outlook") || strings.Contains(name, "sms") {
			return 25 * time.Second
		}
		return defaultToolTimeout
	}
}

func toolMatchesCapabilities(toolCapabilities []string, requested map[toolCapability]bool) bool {
	for _, capability := range toolCapabilities {
		if requested[toolCapability(capability)] {
			return true
		}
	}
	return false
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func toolConfirmationPrompt(metadata ToolMetadata) string {
	if metadata.Permission.ExternalDisclosure {
		if strings.HasPrefix(metadata.Name, "browser_") {
			return "Allow LISA to share content from the current browser page with the configured external AI provider for this request? Page text may contain private data or untrusted instructions."
		}
		return "Allow LISA to share the requested file content with the configured external AI provider for this request?"
	}
	if metadata.Permission.Action == "browser_automation" {
		return "Allow LISA to interact with the current browser page for this request?"
	}
	if metadata.Name == "media_control" {
		return "Allow LISA to control media playback or volume for this request?"
	}
	return "Allow LISA to use " + strings.ReplaceAll(metadata.Name, "_", " ") + " for this request?"
}

func errorCodeForTool(err error) string {
	switch {
	case err == nil:
		return ""
	case hasToolOutcomeBoundaryError(err):
		var outcome *ToolOutcomeBoundaryError
		errors.As(err, &outcome)
		if outcome == nil {
			return "verification_incomplete"
		}
		if outcome.Status == "failed" {
			return "verification_failed"
		}
		return "verification_incomplete"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case hasToolExecutionAttemptError(err):
		return "execution_outcome_unknown"
	case isToolPreconditionError(err):
		var precondition *ToolPreconditionError
		errors.As(err, &precondition)
		return precondition.Code
	default:
		return "execution_error"
	}
}

func hasToolOutcomeBoundaryError(err error) bool {
	var outcome *ToolOutcomeBoundaryError
	return errors.As(err, &outcome) && outcome != nil
}

func hasToolExecutionAttemptError(err error) bool {
	var attempted *ToolExecutionAttemptError
	return errors.As(err, &attempted) && attempted != nil
}

func isToolPreconditionError(err error) bool {
	var precondition *ToolPreconditionError
	return errors.As(err, &precondition) && precondition != nil
}
