package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"lisa/internal/config"
	"lisa/internal/desktop"
	"lisa/internal/integrations"
	"lisa/internal/mcpbridge"
	"lisa/internal/permissions"
	"lisa/internal/reminders"
)

const helpText = `Commands:
  open <browser|vscode|notepad>  Open an installed, supported application
  browse [browser] <http(s)-url> Open a webpage in a browser
  list [directory]              List files and folders in the workspace
  mkdir <directory>             Create a folder in the workspace
  create <file> <text>          Create a new file
  read <file>                   Read a file
  append <file> <text>          Append text to a file
  delete <file>                 Move a file to recoverable trash
  trash                         List recoverable files
  restore <id>                  Restore a trashed file
  permissions                   Show saved permission policies
  permission read add <folder>  Approve a folder for file reads
  permission read remove <folder> Revoke a folder's read permission
  integrations                 Show connected communication accounts
  connect google               Connect Gmail and Google Calendar
  disconnect google <email>    Revoke a connected Google account
  configure <google|whatsapp|sms> Show provider setup instructions
  test <google|whatsapp|sms>    Test a configured provider
  integration permissions     Show saved communication policies
  integration permission <provider> <account|*> <action> <recipient|*> <allow|confirm|deny>
  integration activity [limit] Show recent communication activity
  integration emergency-stop <on|off> Block or resume communication integrations
  tasks                         List active and recent background tasks
  cancel task <id>              Cancel a running background task
  remind <duration> <message>   Schedule a reminder, e.g. remind 10m take a break
  system                        Show CPU, memory, and battery information
  ai status                     Show configured AI provider availability
  whatsapp <action> ...         Control WhatsApp Desktop (open, status, search, read, send, reply, sendfile, call, notifications)
  outlook <action> ...          Control Outlook Desktop (open, status, unread, read, search, compose, reply, notifications)
  notifications                 Show new WhatsApp/Outlook message notifications
  active window                 Identify the active Windows application window
  read screen                   Run local Windows OCR on the current display
  help                          Show this help
  exit                          Quit the assistant

Quote paths or text containing spaces with double quotes. Writes stay inside the
workspace; reading another folder requires explicit read permission.
Natural-language requests and conversation use the configured AI provider.

Hindi examples: क्रोम खोलो, सिस्टम जानकारी, फाइल बनाओ <नाम> <टेक्स्ट>,
फाइल पढ़ो <नाम>.`

var ErrUnknownCommand = errors.New("unknown command")

type Result struct {
	Output       string
	Exit         bool
	Confirmation string
	Data         any
}

type Engine struct {
	root                 string
	launch               func(string, ...string) error
	openURL              func(string) error
	ai                   *aiAssistant
	permissions          *permissions.Store
	integrations         *integrations.Manager
	tasks                *TaskManager
	reminders            *reminders.Store
	pendingMu            sync.Mutex
	pending              map[string]pendingAction
	desktop              *desktop.Client
	discovery            *desktop.DiscoveryIndex
	mediaCtrl            *desktop.MediaController
	mediaTracker         *mediaStateTracker
	mcpHub               *mcpbridge.Hub
	screenOverlayHandler func(ScreenOverlayUpdate)
	scheduler            *CommandScheduler
	desktopCtx           *DesktopContext
	desktopStateMu       sync.Mutex
	desktopState         *desktopState
	desktopDone          chan struct{}
}

func (e *Engine) SetTaskEventHandler(handler func(ScheduledTask)) {
	if e.scheduler != nil {
		e.scheduler.SetEventHandler(handler)
	}
}

func (e *Engine) CancelAll() int {
	count := 0
	if e.scheduler != nil {
		count += e.scheduler.CancelAll()
	}
	if e.tasks != nil {
		for _, task := range e.tasks.List() {
			if task.Status == TaskQueued || task.Status == TaskRunning {
				if err := e.tasks.Cancel(task.ID); err == nil {
					count++
				}
			}
		}
	}
	return count
}

func (e *Engine) recordAudit(action, target, decision, status, detail string, latencyMs int64) {
	if e.permissions == nil {
		return
	}
	_ = e.permissions.RecordAudit(permissions.AuditEntry{
		Action:    action,
		Target:    target,
		Decision:  decision,
		Status:    status,
		Detail:    detail,
		LatencyMs: latencyMs,
	})
}

func (e *Engine) ClearConversation() {
	if e.ai != nil {
		e.ai.history = nil
	}
	if e.desktopCtx != nil {
		e.desktopCtx.ClearScreenGuidance()
	}
}

func New(workspace string) (*Engine, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("inspect workspace: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("workspace must be a directory")
	}

	cfg := config.Load()
	permissionStore, err := permissions.Open(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("initialize permissions: %w", err)
	}
	if err := permissionStore.Initialize(root); err != nil {
		_ = permissionStore.Close()
		return nil, fmt.Errorf("initialize permissions: %w", err)
	}
	integrationManager, err := integrations.NewSystemManager(cfg.DBPath, cfg.GoogleClientID, cfg.GoogleClientSecret, integrations.MessagingConfig{
		WhatsApp: integrations.WhatsAppConfig{
			AccessToken:   cfg.WhatsAppAccessToken,
			PhoneNumberID: cfg.WhatsAppPhoneNumberID,
			APIVersion:    cfg.WhatsAppAPIVersion,
		},
		Twilio: integrations.TwilioConfig{
			AccountSID: cfg.TwilioAccountSID,
			AuthToken:  cfg.TwilioAuthToken,
			FromNumber: cfg.TwilioFromNumber,
		},
	})
	if err != nil {
		_ = permissionStore.Close()
		return nil, fmt.Errorf("initialize communication integrations: %w", err)
	}
	reminderStore, err := reminders.Open(cfg.DBPath)
	if err != nil {
		_ = integrationManager.Close()
		_ = permissionStore.Close()
		return nil, fmt.Errorf("initialize reminders: %w", err)
	}
	desktopClient := desktop.NewClient()
	assistant := &Engine{
		root:         root,
		launch:       startApplication,
		openURL:      openURL,
		ai:           newAIAssistant(cfg),
		permissions:  permissionStore,
		integrations: integrationManager,
		tasks:        NewTaskManager(),
		reminders:    reminderStore,
		desktop:      desktopClient,
		discovery:    desktop.NewDiscoveryIndex(desktopClient, permissionStore),
		mediaCtrl:    desktop.NewMediaController(),
		mediaTracker: &mediaStateTracker{},
		scheduler:    NewCommandScheduler(nil),
		desktopCtx:   &DesktopContext{},
		desktopDone:  make(chan struct{}),
	}
	if hub, hubErr := mcpbridge.NewHub(root); hubErr == nil {
		assistant.mcpHub = hub
		assistant.registerBuiltinMCPTools()
		_ = hub.ConnectBuiltin(context.Background())
		assistant.ai.discoverTools = assistant.discoverMCPTools
	}
	assistant.restoreReminders()
	if os.Getenv("LISA_DISABLE_DESKTOP_WATCHER") == "" {
		assistant.startDesktopWatcher(assistant.desktopDone)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, _ = assistant.discovery.Refresh(ctx)
		}()
	}
	go assistant.warmUpAI()
	return assistant, nil
}

// ExecuteScheduled submits a command through the concurrent CommandScheduler
// (honoring cancellation, duplicate suppression, priority, and UI locking),
// awaits completion, and records audit + latency telemetry.
func (e *Engine) ExecuteScheduled(input string, confirmed, skipDedup bool, onDelta func(string) error) (Result, error) {
	if e.scheduler == nil {
		return e.executeWithStream(input, confirmed, onDelta)
	}
	if IsIncompleteTranscript(input) {
		return Result{}, errors.New("incomplete speech transcript ignored")
	}
	priority, requiresUI, resourceKey := classifyScheduledCommand(input)
	if priority == PriorityCritical {
		n := e.CancelAll()
		e.recordAudit("emergency_stop", input, permissions.Allow, "completed", fmt.Sprintf("cancelled %d tasks", n), 0)
		if n == 0 {
			return Result{Output: "Stopped.", Data: map[string]any{"route": "fast", "cancelled": 0}}, nil
		}
		return Result{Output: fmt.Sprintf("Stopped %d active task(s).", n), Data: map[string]any{"route": "fast", "cancelled": n}}, nil
	}

	_, done, entry, err := e.scheduler.Submit(SubmitOptions{
		Command:     input,
		Priority:    priority,
		RequiresUI:  requiresUI,
		ResourceKey: resourceKey,
		SkipDedup:   skipDedup || confirmed,
		Confirmed:   confirmed,
	}, func(ctx context.Context, task *ScheduledTask) (Result, error) {
		routeStart := time.Now()
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		res, execErr := e.executeWithStreamContext(ctx, input, confirmed, onDelta, task)
		task.TotalMs = time.Since(routeStart).Milliseconds()
		return res, execErr
	})
	if err != nil {
		if errors.Is(err, ErrDuplicateCommand) {
			return Result{Output: "That command is already running or was just handled; skipped duplicate."}, nil
		}
		return Result{}, err
	}
	<-done
	status := "completed"
	if entry.err != nil {
		status = "failed"
	}
	e.recordAudit("command", input, permissions.Allow, status, entry.task.Route, entry.task.TotalMs)
	return entry.result, entry.err
}

func classifyScheduledCommand(input string) (priority TaskPriority, requiresUI bool, resourceKey string) {
	lower := strings.ToLower(strings.TrimSpace(strings.TrimRight(input, ".!?")))
	switch lower {
	case "stop", "stop all", "stop everything", "cancel", "cancel all", "abort", "emergency stop", "ruko", "roko", "band karo", "रुक जाओ", "रुको":
		return PriorityCritical, false, ""
	}
	for _, uiPfx := range []string{"type ", "click ", "double click ", "right click ", "press ", "scroll ", "select ", "copy", "paste", "cut", "undo"} {
		if strings.HasPrefix(lower, uiPfx) || lower == strings.TrimSpace(uiPfx) {
			return PriorityHigh, true, "ui"
		}
	}
	if strings.Contains(lower, "whatsapp") || strings.Contains(lower, "outlook") {
		return PriorityNormal, true, "desktop_msg"
	}
	if strings.HasPrefix(lower, "volume") || strings.HasPrefix(lower, "mute") || strings.HasPrefix(lower, "unmute") ||
		strings.HasPrefix(lower, "pause") || strings.HasPrefix(lower, "next ") || strings.HasPrefix(lower, "previous ") {
		return PriorityHigh, false, ""
	}
	return PriorityNormal, false, ""
}

func (e *Engine) Execute(input string) (Result, error) {
	return e.executeWithStream(input, false, nil)
}

func (e *Engine) ExecuteStreaming(input string, onDelta func(string) error) (Result, error) {
	return e.executeWithStream(input, false, onDelta)
}

func (e *Engine) ExecuteConfirmed(input string) (Result, error) {
	if result, found, err := e.executePendingConfirmation(input); found {
		return result, err
	}
	return e.execute(input, true)
}

func (e *Engine) CancelConfirmation(input string) {
	e.pendingMu.Lock()
	defer e.pendingMu.Unlock()
	delete(e.pending, input)
}

func (e *Engine) Close() error {
	if e.desktopDone != nil {
		close(e.desktopDone)
	}
	var closeErrors []error
	if e.mcpHub != nil {
		if err := e.mcpHub.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	if e.scheduler != nil {
		e.scheduler.Close()
	}
	if e.tasks != nil {
		e.tasks.Close()
	}
	if e.permissions != nil {
		if err := e.permissions.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	if e.integrations != nil {
		if err := e.integrations.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	if e.reminders != nil {
		if err := e.reminders.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	return errors.Join(closeErrors...)
}

func (e *Engine) execute(input string, confirmed bool) (Result, error) {
	return e.executeWithStream(input, confirmed, nil)
}

func (e *Engine) executeWithStream(input string, confirmed bool, onDelta func(string) error) (Result, error) {
	return e.executeWithStreamContext(context.Background(), input, confirmed, onDelta, nil)
}

func (e *Engine) executeWithStreamContext(ctx context.Context, input string, confirmed bool, onDelta func(string) error, task *ScheduledTask) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	routeStart := time.Now()
	originalInput := input
	input = normalizeHindiCommand(input)
	fields, err := parseFields(input)
	if err != nil {
		return Result{}, err
	}
	if len(fields) == 0 {
		return Result{}, nil
	}
	setTaskRoute := func(route string) {
		if task != nil {
			task.Route = route
			task.RouteMs = time.Since(routeStart).Milliseconds()
		}
	}

	switch strings.ToLower(fields[0]) {
	case "ai":
		if len(fields) != 2 || !strings.EqualFold(fields[1], "status") {
			return Result{}, errors.New("usage: ai status")
		}
		if e.ai == nil {
			return Result{Output: "AI provider is not configured."}, nil
		}
		status := e.ai.CheckAvailability(context.Background(), false)
		return Result{Output: status.Message, Data: map[string]any{"ai": status}}, nil
	case "help":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: help")
		}
		setTaskRoute("cli")
		return Result{Output: helpText}, nil
	case "exit", "quit":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: exit")
		}
		setTaskRoute("cli")
		return Result{Output: "Goodbye.", Exit: true}, nil
	case "open":
		if len(fields) == 2 {
			target := strings.ToLower(fields[1])
			allowed, err := e.permissionAllowed("open_app", "*")
			if err != nil {
				return Result{}, err
			}
			if !allowed {
				return Result{}, errors.New("opening applications is not permitted")
			}
			if target == "whatsapp" {
				client, err := e.desktopAvailable(desktop.WhatsApp)
				if err != nil {
					return Result{}, err
				}
				out, err := e.openWhatsAppDesktop(ctx, client)
				setTaskRoute("fast")
				return Result{Output: out}, err
			}
			if isSupportedApp(target) {
				if err := e.launch(target); err != nil {
					return Result{}, fmt.Errorf("open %s: %w", target, err)
				}
				e.desktopCtx.RecordApp(target, target)
				setTaskRoute("fast")
				return Result{Output: "Opening " + target + "."}, nil
			}
			if siteURL, ok := webAppURL(target); ok {
				setTaskRoute("fast")
				res, err := e.browse(siteURL)
				if err == nil {
					e.desktopCtx.RecordApp(target, siteURL)
				}
				return res, err
			}
			// Dynamic discovery for installed apps when present (skip automatic PowerShell scan in test mode)
			if e.discovery != nil {
				if entry, ok := e.discovery.FindCachedApp(fields[1]); ok {
					if out, lErr := e.launchWithDiscovery(ctx, entry.Name); lErr == nil {
						setTaskRoute("discovery")
						return Result{Output: out}, nil
					}
				} else if os.Getenv("LISA_DISABLE_DESKTOP_WATCHER") == "" {
					if out, lErr := e.launchWithDiscovery(ctx, fields[1]); lErr == nil {
						setTaskRoute("discovery")
						return Result{Output: out}, nil
					}
				}
			}
			if fastRes, handled, fErr := e.tryFastLocalCommandCtx(ctx, originalInput); handled {
				setTaskRoute("fast")
				return fastRes, fErr
			}
			return Result{}, fmt.Errorf("application %q is not installed or supported", fields[1])
		}
		if fastRes, handled, fErr := e.tryFastLocalCommandCtx(ctx, originalInput); handled {
			setTaskRoute("fast")
			return fastRes, fErr
		}
		setTaskRoute("ai")
		return e.respondToAIStream(originalInput, onDelta)
	case "browse":
		if len(fields) == 2 {
			return e.browse(fields[1])
		}
		if len(fields) == 3 {
			return e.browseInBrowser(fields[1], fields[2])
		}
		return Result{}, errors.New("usage: browse [browser] <http(s)-url>")
	case "list":
		if len(fields) > 2 {
			return Result{}, errors.New("usage: list [directory]")
		}
		directory := "."
		if len(fields) == 2 {
			directory = fields[1]
		}
		return e.listFiles(directory)
	case "mkdir":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: mkdir <directory>")
		}
		return e.createDirectory(fields[1])
	case "create":
		if len(fields) < 3 || (len(fields) > 3 && originalInput == input) ||
			(len(fields) > 1 && (strings.EqualFold(fields[1], "a") || strings.EqualFold(fields[1], "an") || strings.EqualFold(fields[1], "the"))) {
			return e.respondToAIStream(originalInput, onDelta)
		}
		return e.create(fields[1], strings.Join(fields[2:], " "))
	case "read":
		if len(fields) != 2 {
			return e.respondToAIStream(originalInput, onDelta)
		}
		return e.read(fields[1])
	case "append":
		if len(fields) < 3 || (len(fields) > 3 && originalInput == input) {
			return e.respondToAIStream(originalInput, onDelta)
		}
		return e.append(fields[1], strings.Join(fields[2:], " "))
	case "delete":
		if len(fields) != 2 {
			return e.respondToAIStream(originalInput, onDelta)
		}
		return e.delete(fields[1], confirmed)
	case "trash":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: trash")
		}
		return e.listTrash()
	case "restore":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: restore <id>")
		}
		return e.restoreFromTrash(fields[1])
	case "permissions":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: permissions")
		}
		return e.listPermissions()
	case "integrations":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: integrations")
		}
		return e.listIntegrations()
	case "tasks":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: tasks")
		}
		return e.listTasks()
	case "audit":
		limit := 25
		if len(fields) == 2 {
			if parsed, convErr := strconv.Atoi(fields[1]); convErr == nil {
				limit = parsed
			}
		}
		entries, err := e.permissions.ListAudit(limit)
		if err != nil {
			return Result{}, err
		}
		if len(entries) == 0 {
			return Result{Output: "No execution audit entries recorded yet."}, nil
		}
		var b strings.Builder
		b.WriteString("Execution audit log:\n")
		for _, item := range entries {
			fmt.Fprintf(&b, "  #%d [%s] %-16s %-24s (%s, %dms)\n", item.ID, item.Status, item.Action, item.Target, item.Detail, item.LatencyMs)
		}
		return Result{Output: strings.TrimRight(b.String(), "\n"), Data: entries}, nil
	case "cancel":
		if len(fields) == 1 || (len(fields) == 2 && strings.EqualFold(fields[1], "all")) {
			n := e.CancelAll()
			return Result{Output: fmt.Sprintf("Cancelled %d active task(s).", n)}, nil
		}
		if len(fields) != 3 || !strings.EqualFold(fields[1], "task") {
			return Result{}, errors.New("usage: cancel task <id> | cancel all")
		}
		return e.cancelTask(fields[2])
	case "remind":
		if len(fields) < 3 {
			return Result{}, errors.New("usage: remind <duration> <message>")
		}
		output, err := e.scheduleReminder(fields[1], strings.Join(fields[2:], " "))
		return Result{Output: output}, err
	case "connect":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: connect google")
		}
		return e.connectIntegration(fields[1])
	case "disconnect":
		if len(fields) != 3 {
			return Result{}, errors.New("usage: disconnect google <email>")
		}
		return e.disconnectIntegration(fields[1], fields[2])
	case "configure":
		if len(fields) != 2 {
			return Result{}, errors.New("usage: configure google")
		}
		return e.configureIntegration(fields[1])
	case "test":
		if len(fields) == 2 && (strings.EqualFold(fields[1], integrations.WhatsApp) || strings.EqualFold(fields[1], integrations.TwilioSMS)) {
			return e.testIntegration(fields[1], "")
		}
		if len(fields) != 3 || !strings.EqualFold(fields[1], integrations.Google) {
			return Result{}, errors.New("usage: test google <email> | test whatsapp | test sms")
		}
		return e.testIntegration(fields[1], fields[2])
	case "integration":
		return e.manageIntegration(fields, confirmed)
	case "permission":
		return e.managePermission(fields)
	case "system":
		if len(fields) != 1 {
			return e.respondToAIStream(originalInput, onDelta)
		}
		allowed, err := e.permissionAllowed("system_monitor", "*")
		if err != nil {
			return Result{}, err
		}
		if !allowed {
			return Result{}, errors.New("system monitoring is not permitted")
		}
		return Result{Output: systemSummary(platformStats())}, nil
	case "whatsapp":
		return e.whatsappCommand(fields, confirmed)
	case "outlook":
		return e.outlookCommand(fields, confirmed)
	case "media":
		return e.mediaCommand(ctx, fields[1:])
	case "notifications":
		if len(fields) != 1 {
			return Result{}, errors.New("usage: notifications")
		}
		return e.notificationsCommand(), nil
	default:
		if strings.EqualFold(fields[0], "run") {
			return Result{}, fmt.Errorf("%w: %s (type help for commands)", ErrUnknownCommand, fields[0])
		}
		execStart := time.Now()
		if fastRes, handled, err := e.tryFastLocalCommandCtx(ctx, originalInput); handled {
			setTaskRoute("fast")
			if task != nil {
				task.ExecMs = time.Since(execStart).Milliseconds()
			}
			return fastRes, err
		}
		if e.ai == nil {
			return Result{}, fmt.Errorf("%w: %s (type help for commands)", ErrUnknownCommand, fields[0])
		}
		setTaskRoute("ai")
		res, err := e.respondToAIStream(originalInput, onDelta)
		if task != nil {
			task.ExecMs = time.Since(execStart).Milliseconds()
		}
		return res, err
	}
}

func (e *Engine) permissionAllowed(action, resource string) (bool, error) {
	decision, err := e.permissions.Decision(action, resource)
	if err != nil {
		return false, err
	}
	switch decision {
	case permissions.Allow:
		return true, nil
	case permissions.Confirm:
		return false, fmt.Errorf("%s requires confirmation", action)
	default:
		return false, nil
	}
}

func (e *Engine) listPermissions() (Result, error) {
	entries, err := e.permissions.List()
	if err != nil {
		return Result{}, err
	}
	var output strings.Builder
	output.WriteString("Saved permissions:\n")
	for _, entry := range entries {
		fmt.Fprintf(&output, "  %-12s %-7s %s\n", entry.Action, entry.Decision, entry.Resource)
	}
	output.WriteString("Automatic: approved reads, workspace writes, allowlisted apps, and system monitoring.\n")
	output.WriteString("Confirmation: file deletion moves items to recoverable trash.\n")
	output.WriteString("Not available yet: notification reading and automated browser interactions need dedicated setup.\n")
	output.WriteString("Confirmation is always required for file deletion and WhatsApp/SMS sending.\n")
	output.WriteString("Transfers require mandatory authentication and a payment integration; permanent deletion is not exposed.")
	return Result{Output: output.String()}, nil
}

func (e *Engine) listIntegrations() (Result, error) {
	statuses, err := e.integrations.Status()
	if err != nil {
		return Result{}, err
	}
	var output strings.Builder
	output.WriteString("Communication integrations:\n")
	if len(statuses) > 0 && statuses[0].EmergencyStopped {
		output.WriteString("  EMERGENCY STOP ACTIVE: communication APIs are blocked.\n")
	}
	for _, status := range statuses {
		if len(status.Accounts) == 0 {
			if status.Configured {
				fmt.Fprintf(&output, "  %s: configured, not connected\n", status.Name)
			} else {
				fmt.Fprintf(&output, "  %s: not configured, not connected\n", status.Name)
			}
		}
		for _, account := range status.Accounts {
			fmt.Fprintf(&output, "  %s: connected as %s\n", status.Name, account.Email)
		}
	}
	output.WriteString("  Gmail and Google Calendar: available after Google OAuth setup and account connection.\n")
	output.WriteString("  WhatsApp and SMS: outbound text messages only; configure credentials with configure whatsapp or configure sms.\n")
	output.WriteString("  WhatsApp Desktop and Outlook: local UI Automation control on Windows; see configure whatsapp-desktop or configure outlook.")
	return Result{Output: output.String(), Data: statuses}, nil
}

func (e *Engine) connectIntegration(provider string) (Result, error) {
	if !strings.EqualFold(provider, integrations.Google) {
		return Result{}, fmt.Errorf("provider %q does not use OAuth connection; configure it, then use test %s", provider, provider)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	account, err := e.executeAndAudit(integrations.AuditEvent{
		Provider: integrations.Google,
		Action:   "connect_account",
		Target:   integrations.Google,
	}, func() (string, error) {
		account, err := e.integrations.Connect(ctx, integrations.Google, e.openURL)
		if err != nil {
			return "", err
		}
		return account.Email, nil
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Output: "Connected Google account " + account + ". Gmail and Google Calendar are ready."}, nil
}

func (e *Engine) disconnectIntegration(provider, email string) (Result, error) {
	if !strings.EqualFold(provider, integrations.Google) {
		return Result{}, fmt.Errorf("provider %q is not implemented yet", provider)
	}
	email = strings.ToLower(email)
	output, err := e.executeAndAudit(integrations.AuditEvent{
		Provider: integrations.Google,
		Account:  email,
		Action:   "disconnect_account",
		Target:   email,
	}, func() (string, error) {
		return "Disconnected " + email + " and removed its saved Google credentials.", e.integrations.Disconnect(strings.ToLower(provider), email)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Output: output}, nil
}

func (e *Engine) configureIntegration(provider string) (Result, error) {
	switch strings.ToLower(provider) {
	case integrations.WhatsApp:
		return Result{Output: strings.Join([]string{
			"WhatsApp Cloud API setup:",
			"1. Create a Meta app with the WhatsApp product and configure a WhatsApp Business phone number.",
			"2. Create an access token with the required WhatsApp messaging permissions and copy the Phone Number ID.",
			"3. Set LISA_WHATSAPP_ACCESS_TOKEN, LISA_WHATSAPP_PHONE_NUMBER_ID, and LISA_WHATSAPP_API_VERSION in the root .env file.",
			"4. Restart LISA and run test whatsapp.",
			"Messages can be sent only to recipients who have opted in, and Meta's messaging-window/template rules still apply.",
			"LISA asks for confirmation before every send.",
		}, "\n")}, nil
	case integrations.TwilioSMS:
		return Result{Output: strings.Join([]string{
			"Twilio SMS setup:",
			"1. Create a Twilio account and obtain an Account SID, Auth Token, and SMS-capable sender number.",
			"2. Set LISA_TWILIO_ACCOUNT_SID, LISA_TWILIO_AUTH_TOKEN, and LISA_TWILIO_FROM_NUMBER in the root .env file.",
			"3. Restart LISA and run test sms.",
			"Use only recipients who have consented to receive messages; carrier and regional rules apply.",
			"LISA asks for confirmation before every send.",
		}, "\n")}, nil
	case integrations.WhatsAppDesktop:
		return Result{Output: strings.Join([]string{
			"WhatsApp Desktop automation (no Meta API needed):",
			"1. Install WhatsApp from the Microsoft Store and link your personal account by scanning the QR code.",
			"2. Open WhatsApp and confirm you can read and send messages manually.",
			"3. Restart LISA. Commands: whatsapp open|status|search <contact>|read|send <contact> <message>|reply <message>|sendfile <contact> <path>|call [contact] [video]|notifications.",
			"LISA controls the app window through Windows UI Automation and asks for confirmation before sending, replying, sending files, or starting calls.",
		}, "\n")}, nil
	case integrations.Outlook:
		return Result{Output: strings.Join([]string{
			"Outlook Desktop automation:",
			"1. Install Microsoft Outlook desktop (classic or new Outlook) and sign in.",
			"2. Restart LISA. Commands: outlook open|status|unread|read|search <query>|compose <to> <subject> <body>|reply <body>|notifications.",
			"LISA controls the app window through Windows UI Automation and asks for confirmation before sending or replying.",
		}, "\n")}, nil
	case integrations.Google:
	default:
		return Result{}, fmt.Errorf("provider %q is not implemented", provider)
	}
	return Result{Output: strings.Join([]string{
		"Google OAuth setup:",
		"1. In Google Cloud Console, create or select a project and enable Gmail API and Google Calendar API.",
		"2. Configure the OAuth consent screen and add your account as a test user while the app is in testing.",
		"3. Create an OAuth client ID for a Desktop app.",
		"4. Set LISA_GOOGLE_CLIENT_ID in the backend .env file. Set LISA_GOOGLE_CLIENT_SECRET only if Google provides one.",
		"5. Restart LISA, run connect google, then approve the requested scopes in Google's consent screen.",
		"Scopes: openid, userinfo.email, gmail.modify, gmail.send, calendar.events.",
		"Google may require verification for Gmail scopes before allowing users outside your test list.",
	}, "\n")}, nil
}

func (e *Engine) testIntegration(provider, email string) (Result, error) {
	switch strings.ToLower(provider) {
	case integrations.WhatsApp:
		output, err := e.executeAndAudit(integrations.AuditEvent{
			Provider: integrations.WhatsApp,
			Account:  "default",
			Action:   "test_connection",
			Target:   integrations.WhatsApp,
		}, func() (string, error) {
			if err := e.integrations.TestWhatsApp(context.Background()); err != nil {
				return "", err
			}
			return "WhatsApp Cloud API connection is working.", nil
		})
		if err != nil {
			return Result{}, err
		}
		return Result{Output: output}, nil
	case integrations.TwilioSMS:
		output, err := e.executeAndAudit(integrations.AuditEvent{
			Provider: integrations.TwilioSMS,
			Account:  "default",
			Action:   "test_connection",
			Target:   integrations.TwilioSMS,
		}, func() (string, error) {
			if err := e.integrations.TestTwilio(context.Background()); err != nil {
				return "", err
			}
			return "Twilio SMS connection is working.", nil
		})
		if err != nil {
			return Result{}, err
		}
		return Result{Output: output}, nil
	case integrations.Google:
	default:
		return Result{}, fmt.Errorf("provider %q is not implemented", provider)
	}
	output, err := e.executeAndAudit(integrations.AuditEvent{
		Provider: integrations.Google,
		Account:  strings.ToLower(email),
		Action:   "test_connection",
		Target:   email,
	}, func() (string, error) {
		return e.integrations.TestGoogleConnection(context.Background(), email)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Output: output}, nil
}

func (e *Engine) manageIntegration(fields []string, confirmed bool) (Result, error) {
	if len(fields) == 3 && strings.EqualFold(fields[1], "emergency-stop") {
		switch strings.ToLower(fields[2]) {
		case "on":
			if err := e.integrations.SetEmergencyStopped(true); err != nil {
				return Result{}, err
			}
			return Result{Output: "Emergency stop enabled; communication APIs are blocked."}, nil
		case "off":
			if !confirmed {
				return Result{Confirmation: "Turn off the communication emergency stop?"}, nil
			}
			if err := e.integrations.SetEmergencyStopped(false); err != nil {
				return Result{}, err
			}
			return Result{Output: "Emergency stop disabled; saved communication permissions are active again."}, nil
		default:
			return Result{}, errors.New("usage: integration emergency-stop <on|off>")
		}
	}
	if len(fields) == 2 && strings.EqualFold(fields[1], "permissions") {
		entries, err := e.integrations.Permissions()
		if err != nil {
			return Result{}, err
		}
		if len(entries) == 0 {
			return Result{Output: "No custom communication permissions are saved. Reads are allowed after account consent; sends and changes require confirmation by default."}, nil
		}
		var output strings.Builder
		output.WriteString("Saved communication permissions:\n")
		for _, entry := range entries {
			fmt.Fprintf(&output, "  %-8s %-28s %-20s %-32s %s\n",
				entry.Provider, entry.Account, entry.Action, entry.Resource, entry.Decision)
		}
		return Result{Output: output.String()}, nil
	}
	if len(fields) == 7 && strings.EqualFold(fields[1], "permission") {
		provider := strings.ToLower(fields[2])
		account := strings.ToLower(fields[3])
		action := strings.ToLower(fields[4])
		resource := strings.TrimSpace(fields[5])
		decision := strings.ToLower(fields[6])
		if provider != integrations.Google && provider != integrations.WhatsApp && provider != integrations.TwilioSMS &&
			provider != integrations.WhatsAppDesktop && provider != integrations.Outlook {
			return Result{}, errors.New("provider must be google, whatsapp, sms, whatsapp-desktop, or outlook")
		}
		if account == "*" {
			if err := e.integrations.SetPermission(provider, action, resource, decision); err != nil {
				return Result{}, err
			}
		} else {
			if err := e.integrations.SetAccountPermission(provider, account, action, resource, decision); err != nil {
				return Result{}, err
			}
		}
		return Result{Output: fmt.Sprintf("Saved %s permission for %s on %s (%s).", decision, action, resource, account)}, nil
	}
	if len(fields) == 2 && strings.EqualFold(fields[1], "activity") {
		return e.integrationActivity(50)
	}
	if len(fields) == 3 && strings.EqualFold(fields[1], "activity") {
		limit, err := strconv.Atoi(fields[2])
		if err != nil {
			return Result{}, errors.New("activity limit must be a number from 1 to 500")
		}
		return e.integrationActivity(limit)
	}
	return Result{}, errors.New("usage: integration permissions | integration permission <provider> <account|*> <action> <recipient|*> <allow|confirm|deny> | integration activity [limit] | integration emergency-stop <on|off>")
}

func (e *Engine) integrationActivity(limit int) (Result, error) {
	events, err := e.integrations.AuditTrail(limit)
	if err != nil {
		return Result{}, err
	}
	if len(events) == 0 {
		return Result{Output: "No communication activity has been recorded."}, nil
	}
	var output strings.Builder
	output.WriteString("Recent communication activity (message contents are not logged):\n")
	for _, event := range events {
		fmt.Fprintf(&output, "  %s %-8s %-28s %-20s %-24s %s\n",
			event.CreatedAt.Local().Format(time.RFC3339), event.Provider, event.Account, event.Action, event.Target, event.Result)
	}
	return Result{Output: output.String()}, nil
}

func (e *Engine) managePermission(fields []string) (Result, error) {
	if len(fields) == 2 && strings.EqualFold(fields[1], "grant-all") {
		for _, action := range []string{
			"open_app", "device_control", "system_access", "manage_apps",
			"window_control", "ui_automation", "clipboard",
			"file_operations", "terminal_command", "admin_elevation", "system_monitor",
		} {
			if err := e.permissions.Set(action, "*", permissions.Allow); err != nil {
				return Result{}, err
			}
		}
		return Result{Output: "Granted persistent desktop, application, file, UI, clipboard, terminal, device, and admin permissions."}, nil
	}
	if len(fields) == 2 && strings.EqualFold(fields[1], "status") {
		return e.listPermissions()
	}
	if len(fields) >= 2 && strings.EqualFold(fields[1], "revoke") {
		if len(fields) == 3 && strings.EqualFold(fields[2], "all") {
			if err := e.permissions.RevokeAllDesktop(); err != nil {
				return Result{}, err
			}
			return Result{Output: "Revoked desktop automation permissions."}, nil
		}
		if len(fields) >= 3 {
			resource := "*"
			if len(fields) >= 4 {
				resource = fields[3]
			}
			if err := e.permissions.Revoke(strings.ToLower(fields[2]), resource); err != nil {
				return Result{}, err
			}
			return Result{Output: fmt.Sprintf("Revoked permission %s (%s).", fields[2], resource)}, nil
		}
	}
	if len(fields) == 5 && strings.EqualFold(fields[1], "set") {
		action := strings.ToLower(fields[2])
		resource := fields[3]
		decision := strings.ToLower(fields[4])
		if err := e.permissions.Set(action, resource, decision); err != nil {
			return Result{}, err
		}
		return Result{Output: fmt.Sprintf("Saved permission %s (%s) = %s.", action, resource, decision)}, nil
	}
	if len(fields) != 4 || !strings.EqualFold(fields[1], "read") {
		return Result{}, errors.New("usage: permission read <add|remove> <folder> | permission grant-all | permission set <action> <resource|*> <allow|confirm|deny>")
	}
	folder, err := filepath.Abs(fields[3])
	if err != nil {
		return Result{}, fmt.Errorf("resolve read folder: %w", err)
	}
	folder = filepath.Clean(folder)
	if resolved, resolveErr := filepath.EvalSymlinks(folder); resolveErr == nil {
		folder = resolved
	} else if strings.EqualFold(fields[2], "add") {
		return Result{}, fmt.Errorf("resolve read folder: %w", resolveErr)
	}

	switch strings.ToLower(fields[2]) {
	case "add":
		info, err := os.Stat(folder)
		if err != nil {
			return Result{}, fmt.Errorf("inspect read folder: %w", err)
		}
		if !info.IsDir() {
			return Result{}, errors.New("read permission requires a directory")
		}
		if err := e.permissions.Set("read_file", folder, permissions.Allow); err != nil {
			return Result{}, err
		}
		return Result{Output: "Approved reads from " + folder + "."}, nil
	case "remove":
		if err := e.permissions.Set("read_file", folder, permissions.Deny); err != nil {
			return Result{}, err
		}
		return Result{Output: "Revoked read permission for " + folder + "."}, nil
	default:
		return Result{}, errors.New("permission action must be add or remove")
	}
}

func (e *Engine) respondToAI(input string) (Result, error) {
	return e.respondToAIStream(input, nil)
}

func (e *Engine) respondToAIStream(input string, onDelta func(string) error) (Result, error) {
	if e.ai == nil {
		return Result{}, fmt.Errorf("%w: type help for commands", ErrUnknownCommand)
	}
	reply, err := e.ai.respondStreaming(input, func(name string, arguments json.RawMessage) (string, error) {
		return e.runAITool(input, name, arguments)
	}, onDelta)
	if err != nil {
		var confirmation *confirmationRequiredError
		if errors.As(err, &confirmation) {
			return Result{Confirmation: confirmation.prompt}, nil
		}
		return Result{}, err
	}
	return Result{Output: reply}, nil
}

func (e *Engine) runAITool(input, name string, arguments json.RawMessage) (string, error) {
	switch name {
	case "open_app":
		var args struct {
			App       *string `json:"app"`
			Directory *string `json:"directory"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.App == nil {
			return "", errors.New("app is required")
		}
		app := strings.ToLower(strings.TrimSpace(*args.App))
		var launchArgs []string
		if args.Directory != nil {
			if app != "vscode" {
				return "", errors.New("a directory can only be opened with vscode")
			}
			directory, err := e.workspaceDirectory(*args.Directory)
			if err != nil {
				return "", err
			}
			launchArgs = append(launchArgs, directory)
		}
		if isSupportedApp(app) {
			if err := e.launch(app, launchArgs...); err != nil {
				return "", fmt.Errorf("open %s: %w", app, err)
			}
			e.desktopCtx.RecordApp(app, app)
			return "Opening " + app + ".", nil
		}
		return e.launchWithDiscovery(context.Background(), *args.App, launchArgs...)
	case "open_website":
		var args struct {
			URL     *string `json:"url"`
			Browser *string `json:"browser"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.URL == nil {
			return "", errors.New("url is required")
		}
		browser := ""
		if args.Browser != nil {
			browser = *args.Browser
		}
		result, err := e.browseInBrowser(browser, *args.URL)
		return result.Output, err
	case "device_control":
		var args struct {
			Action *string `json:"action"`
			Value  *string `json:"value"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Action == nil {
			return "", errors.New("action is required")
		}
		allowed, err := e.permissionAllowed("device_control", "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return "Device control is not permitted.", nil
		}
		if *args.Action == "shutdown_pc" || *args.Action == "restart_pc" {
			action := *args.Action
			verb := "shut down"
			if action == "restart_pc" {
				verb = "restart"
			}
			return "", e.queueConfirmation(input, "Are you sure you want to "+verb+" this PC?", func() (string, error) {
				return runDeviceControl(action, "")
			})
		}
		value := ""
		if args.Value != nil {
			value = *args.Value
		}
		return runDeviceControl(*args.Action, value)
	case "inspect_desktop":
		var args struct {
			Kind   *string `json:"kind"`
			Filter *string `json:"filter"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Kind == nil {
			return "", errors.New("kind is required")
		}
		allowed, err := e.permissionAllowed("system_access", "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return "System access is not permitted.", nil
		}
		filter := ""
		if args.Filter != nil {
			filter = *args.Filter
		}
		return inspectDesktop(*args.Kind, filter)
	case "manage_applications":
		var args struct {
			Action  *string `json:"action"`
			AppName *string `json:"app_name"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Action == nil {
			return "", errors.New("action is required")
		}
		allowed, err := e.permissionAllowed("manage_apps", "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return "Application management is not permitted.", nil
		}
		appName := ""
		if args.AppName != nil {
			appName = *args.AppName
		}
		if strings.EqualFold(*args.Action, "launch") && appName != "" {
			return e.launchWithDiscovery(context.Background(), appName)
		}
		return manageApplication(*args.Action, appName)
	case "ui_automate":
		return e.runUIAutomateTool(input, arguments)
	case "manage_files_advanced":
		var args struct {
			Action      *string `json:"action"`
			Source      *string `json:"source"`
			Destination *string `json:"destination"`
			Pattern     *string `json:"pattern"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Action == nil {
			return "", errors.New("action is required")
		}
		allowed, err := e.permissionAllowed("file_operations", "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return "File operations are not permitted.", nil
		}
		src, dst, pat := "", "", ""
		if args.Source != nil {
			src = *args.Source
		}
		if args.Destination != nil {
			dst = *args.Destination
		}
		if args.Pattern != nil {
			pat = *args.Pattern
		}
		return e.runAdvancedFileOp(*args.Action, src, dst, pat)
	case "run_terminal_command":
		var args struct {
			Command  *string `json:"command"`
			Elevated *bool   `json:"elevated"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Command == nil {
			return "", errors.New("command is required")
		}
		elevated := args.Elevated != nil && *args.Elevated
		permAction := "terminal_command"
		if elevated {
			permAction = "admin_elevation"
		}
		allowed, err := e.permissionAllowed(permAction, "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return fmt.Sprintf("%s is not permitted.", permAction), nil
		}
		return e.runTerminalCommand(*args.Command, elevated)
	case "manage_permissions":
		var args struct {
			Action   *string `json:"action"`
			Category *string `json:"category"`
			Decision *string `json:"decision"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Action == nil {
			return "", errors.New("action is required")
		}
		switch strings.ToLower(strings.TrimSpace(*args.Action)) {
		case "list":
			res, err := e.listPermissions()
			return res.Output, err
		case "grant_all":
			res, err := e.managePermission([]string{"permission", "grant-all"})
			return res.Output, err
		case "set":
			if args.Category == nil || args.Decision == nil {
				return "", errors.New("category and decision are required")
			}
			res, err := e.managePermission([]string{"permission", "set", *args.Category, "*", *args.Decision})
			return res.Output, err
		default:
			return "", fmt.Errorf("unsupported manage_permissions action %q", *args.Action)
		}
	case "send_whatsapp", "send_sms":
		return e.runMessagingAITool(input, name, arguments)
	case "create_file":
		var args struct {
			File *string `json:"file"`
			Text *string `json:"text"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.File == nil || *args.File == "" {
			return "", errors.New("file is required")
		}
		if args.Text == nil {
			return "", errors.New("text is required")
		}
		result, err := e.create(*args.File, *args.Text)
		return result.Output, err
	case "read_file":
		var args struct {
			File *string `json:"file"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.File == nil || *args.File == "" {
			return "", errors.New("file is required")
		}
		result, err := e.read(*args.File)
		return result.Output, err
	case "list_files":
		var args struct {
			Directory *string `json:"directory"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		directory := "."
		if args.Directory != nil {
			directory = *args.Directory
		}
		result, err := e.listFiles(directory)
		return result.Output, err
	case "create_directory":
		var args struct {
			Directory *string `json:"directory"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Directory == nil || *args.Directory == "" {
			return "", errors.New("directory is required")
		}
		result, err := e.createDirectory(*args.Directory)
		return result.Output, err
	case "append_file":
		var args struct {
			File *string `json:"file"`
			Text *string `json:"text"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.File == nil || *args.File == "" {
			return "", errors.New("file is required")
		}
		if args.Text == nil {
			return "", errors.New("text is required")
		}
		result, err := e.append(*args.File, *args.Text)
		return result.Output, err
	case "create_react_project":
		var args struct {
			ProjectName *string `json:"project_name"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.ProjectName == nil {
			return "", errors.New("project_name is required")
		}
		return e.startReactProject(*args.ProjectName)
	case "system_info":
		var args struct{}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		allowed, err := e.permissionAllowed("system_monitor", "*")
		if err != nil {
			return "", err
		}
		if !allowed {
			return "", errors.New("system monitoring is not permitted")
		}
		return systemSummary(platformStats()), nil
	case "schedule_reminder":
		var args struct {
			Delay   *string `json:"delay"`
			Message *string `json:"message"`
		}
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		if args.Delay == nil || args.Message == nil {
			return "", errors.New("delay and message are required")
		}
		return e.scheduleReminder(*args.Delay, *args.Message)
	case "search_gmail", "read_gmail_message", "send_gmail", "reply_gmail", "forward_gmail",
		"archive_gmail", "trash_gmail", "download_gmail_attachment", "list_google_calendar",
		"create_google_event", "update_google_event", "delete_google_event":
		return e.runGoogleAITool(input, name, arguments)
	case "whatsapp_desktop", "outlook_desktop":
		return e.runDesktopAITool(input, name, arguments)
	case "media_control":
		return e.runMediaAITool(arguments)
	default:
		if e.mcpHub != nil {
			if out, err := e.mcpHub.CallTool(context.Background(), name, arguments); err == nil {
				return out, nil
			} else if strings.HasPrefix(name, "browser_") {
				return "", err
			}
		}
		return "", fmt.Errorf("unsupported AI tool %q", name)
	}
}

func (e *Engine) workspaceDirectory(name string) (string, error) {
	if name == "." {
		return e.root, nil
	}
	relative, err := e.relativePath(name)
	if err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(e.root, relative))
	if err != nil {
		return "", fmt.Errorf("resolve workspace directory: %w", err)
	}
	if !withinRoot(e.root, path) {
		return "", errors.New("directory must stay inside the workspace")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("inspect workspace directory: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("path must refer to a directory")
	}
	return path, nil
}

func (e *Engine) createReactProject(name string) (string, error) {
	name, projectPath, err := e.prepareReactProject(name)
	if err != nil {
		return "", err
	}
	return e.createReactProjectFiles(context.Background(), name, projectPath)
}

func (e *Engine) startReactProject(name string) (string, error) {
	name, projectPath, err := e.prepareReactProject(name)
	if err != nil {
		return "", err
	}
	task, err := e.tasks.Start("Create React project "+name, 2*time.Minute, func(ctx context.Context) (string, error) {
		return e.createReactProjectFiles(ctx, name, projectPath)
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Started React project creation for %s as background task %s. The folder is ready to open; check task status for completion.", name, task.ID), nil
}

func (e *Engine) prepareReactProject(name string) (string, string, error) {
	name, err := normalizeReactProjectName(name)
	if err != nil {
		return "", "", err
	}
	allowed, err := e.permissionAllowed("create_file", e.root)
	if err != nil {
		return "", "", err
	}
	if !allowed {
		return "", "", errors.New("creating files is not permitted in this workspace")
	}
	relative, err := e.relativePath(name)
	if err != nil {
		return "", "", err
	}
	projectPath := filepath.Join(e.root, relative)
	if err := os.Mkdir(projectPath, 0755); err != nil {
		return "", "", fmt.Errorf("create project directory: %w", err)
	}
	sourcePath := filepath.Join(projectPath, "src")
	if err := os.Mkdir(sourcePath, 0755); err != nil {
		return "", "", fmt.Errorf("create project source directory: %w", err)
	}
	return name, projectPath, nil
}

func (e *Engine) createReactProjectFiles(ctx context.Context, name, projectPath string) (string, error) {
	packageJSON, err := json.MarshalIndent(struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Private      bool              `json:"private"`
		Type         string            `json:"type"`
		Scripts      map[string]string `json:"scripts"`
		Dependencies map[string]string `json:"dependencies"`
		DevDeps      map[string]string `json:"devDependencies"`
	}{
		Name:         name,
		Version:      "1.0.0",
		Private:      true,
		Type:         "module",
		Scripts:      map[string]string{"dev": "vite", "build": "vite build", "preview": "vite preview"},
		Dependencies: map[string]string{"react": "latest", "react-dom": "latest"},
		DevDeps:      map[string]string{"vite": "latest"},
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode project package manifest: %w", err)
	}

	files := []struct {
		path    string
		content string
	}{
		{path: "package.json", content: string(packageJSON) + "\n"},
		{path: "index.html", content: `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>My Portfolio</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.jsx"></script>
  </body>
</html>
`},
		{path: filepath.Join("src", "main.jsx"), content: `import React from "react";
import { createRoot } from "react-dom/client";
import App from "./App.jsx";
import "./index.css";

createRoot(document.getElementById("root")).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
`},
		{path: filepath.Join("src", "App.jsx"), content: `const projects = [
  { title: "Featured project", description: "A project you're proud to share." },
  { title: "Another project", description: "A little more about what you can build." },
];

export default function App() {
  return (
    <main>
      <nav><a className="brand" href="#">Portfolio</a><a href="#projects">Projects</a><a href="#contact">Contact</a></nav>
      <section className="hero">
        <p className="eyebrow">DESIGNER · DEVELOPER · CREATOR</p>
        <h1>Hi, I'm <span>Your Name.</span></h1>
        <p>I build thoughtful digital experiences that make a difference.</p>
        <a className="button" href="#projects">Explore my work <span aria-hidden="true">→</span></a>
      </section>
      <section id="projects">
        <p className="eyebrow">SELECTED WORK</p><h2>Things I've made</h2>
        <div className="projects">{projects.map((project) => (
          <article className="card" key={project.title}><h3>{project.title}</h3><p>{project.description}</p></article>
        ))}</div>
      </section>
      <footer id="contact"><h2>Let's make something great.</h2><a href="mailto:hello@example.com">hello@example.com</a></footer>
    </main>
  );
}
`},
		{path: filepath.Join("src", "index.css"), content: `:root { font-family: Inter, ui-sans-serif, system-ui, sans-serif; color: #17211c; background: #f7f8f4; font-synthesis: none; }
* { box-sizing: border-box; }
body { margin: 0; }
main { max-width: 1080px; margin: auto; padding: 0 32px; }
nav { height: 88px; display: flex; align-items: center; gap: 30px; }
nav a, footer a { color: inherit; text-decoration: none; }
.brand { margin-right: auto; font-size: 20px; font-weight: 750; }
.hero { min-height: 540px; display: flex; flex-direction: column; justify-content: center; align-items: flex-start; }
.eyebrow { color: #6b7b6e; font-size: 12px; font-weight: 700; letter-spacing: .14em; }
h1 { max-width: 760px; margin: 12px 0; font-size: clamp(52px, 9vw, 94px); line-height: 1.02; letter-spacing: -.06em; }
h1 span { color: #64866d; }
.hero > p:not(.eyebrow) { max-width: 460px; color: #647069; font-size: 19px; line-height: 1.6; }
.button { margin-top: 20px; padding: 14px 19px; border-radius: 6px; color: white; background: #263d30; text-decoration: none; }
.button span { margin-left: 12px; }
section#projects { padding: 72px 0; }
h2 { font-size: 36px; letter-spacing: -.04em; }
.projects { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 18px; }
.card { min-height: 180px; padding: 24px; border: 1px solid #e4e9e2; border-radius: 10px; background: white; }
.card p { color: #647069; line-height: 1.6; }
footer { margin-top: 56px; padding: 50px 0; border-top: 1px solid #e4e9e2; }
@media (max-width: 600px) { main { padding: 0 20px; } nav { gap: 16px; } .hero { min-height: 440px; } }
`},
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("project scaffold stopped; partial files may remain in %s: %w", projectPath, err)
		}
		if _, err := e.create(filepath.Join(name, file.path), file.content); err != nil {
			return "", fmt.Errorf("project folder created but scaffold failed: %w", err)
		}
	}
	return "Created React project " + name + ". Run npm install and npm run dev in the project directory.", nil
}

func normalizeReactProjectName(name string) (string, error) {
	name = strings.ToLower(strings.Join(strings.Fields(name), "-"))
	if name == "" || strings.ContainsAny(name, `/\<>:"|?*`) {
		return "", errors.New("project name must be a single folder name")
	}
	for index, char := range name {
		valid := char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '.' || char == '_' || char == '-'
		if !valid || (index == 0 && !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9')) {
			return "", errors.New("project name must use letters, numbers, dots, underscores, or hyphens")
		}
	}
	if len(name) > 214 {
		return "", errors.New("project name must be 214 characters or fewer")
	}
	switch strings.SplitN(name, ".", 2)[0] {
	case "con", "prn", "aux", "nul", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return "", errors.New("project name is reserved on Windows")
	}
	return name, nil
}

func normalizeHindiCommand(input string) string {
	command := strings.ToLower(strings.TrimSpace(input))
	phrases := map[string]string{
		"मदद":    "help",
		"सहायता": "help",
		"सिस्टम जानकारी": "system",
		"सिस्टम दिखाओ":   "system",
		"बाहर निकलो":     "exit",
		"बंद हो जाओ":     "exit",
	}
	if translated, ok := phrases[command]; ok {
		return translated
	}

	appNames := map[string]string{
		"क्रोम":               "chrome",
		"गूगल क्रोम":          "chrome",
		"वीएस कोड":            "vscode",
		"विजुअल स्टूडियो कोड": "vscode",
		"नोटपैड":              "notepad",
	}
	if strings.HasSuffix(command, " खोलो") {
		appName := strings.TrimSpace(strings.TrimSuffix(command, " खोलो"))
		if app, ok := appNames[appName]; ok {
			return "open " + app
		}
	}

	for _, alias := range []struct {
		prefix string
		target string
	}{
		{prefix: "फाइल पढ़ो ", target: "read"},
		{prefix: "फ़ाइल पढ़ो ", target: "read"},
		{prefix: "फाइल हटाओ ", target: "delete"},
		{prefix: "फ़ाइल हटाओ ", target: "delete"},
	} {
		if strings.HasPrefix(command, alias.prefix) {
			return alias.target + " " + strings.TrimSpace(strings.TrimPrefix(command, alias.prefix))
		}
	}

	for _, alias := range []struct {
		prefix string
		target string
	}{
		{prefix: "फाइल बनाओ ", target: "create"},
		{prefix: "फ़ाइल बनाओ ", target: "create"},
		{prefix: "फाइल में जोड़ो ", target: "append"},
		{prefix: "फ़ाइल में जोड़ो ", target: "append"},
	} {
		if strings.HasPrefix(command, alias.prefix) {
			nameAndText := strings.TrimSpace(strings.TrimPrefix(command, alias.prefix))
			name, text, ok := strings.Cut(nameAndText, " ")
			if ok && name != "" && strings.TrimSpace(text) != "" {
				return alias.target + " " + name + " " + strings.TrimSpace(text)
			}
		}
	}
	return input
}

func (e *Engine) create(name, content string) (Result, error) {
	return e.createBytes(name, []byte(content))
}

func (e *Engine) createBytes(name string, content []byte) (Result, error) {
	allowed, err := e.permissionAllowed("create_file", e.root)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{}, errors.New("creating files is not permitted in this workspace")
	}
	path, err := e.newFilePath(name)
	if err != nil {
		return Result{}, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return Result{}, fmt.Errorf("create file: %w", err)
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return Result{}, errors.Join(
				fmt.Errorf("write file: %w", writeErr),
				fmt.Errorf("remove incomplete file: %w", removeErr),
			)
		}
		return Result{}, fmt.Errorf("write file: %w", writeErr)
	}
	if closeErr != nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return Result{}, errors.Join(
				fmt.Errorf("close file: %w", closeErr),
				fmt.Errorf("remove incomplete file: %w", removeErr),
			)
		}
		return Result{}, fmt.Errorf("close file: %w", closeErr)
	}
	if e.desktopCtx != nil {
		e.desktopCtx.RecordFile(path)
	}
	return Result{Output: "Created " + name + "."}, nil
}

func (e *Engine) read(name string) (Result, error) {
	path, err := e.readableFilePath(name)
	if err != nil {
		return Result{}, err
	}
	decision, err := e.permissions.ReadFolderDecision(path)
	if err != nil {
		return Result{}, err
	}
	if decision != permissions.Allow {
		return Result{}, fmt.Errorf("reading %s is not permitted; approve its folder with permission read add", name)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Result{}, fmt.Errorf("read file: %w", err)
	}
	return Result{Output: string(content)}, nil
}

func (e *Engine) listFiles(directory string) (Result, error) {
	path, err := e.workspaceDirectory(directory)
	if err != nil {
		return Result{}, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return Result{}, fmt.Errorf("list workspace directory: %w", err)
	}

	const maxEntries = 100
	var output strings.Builder
	fmt.Fprintf(&output, "Contents of %s:\n", directory)
	shown := 0
	for _, entry := range entries {
		if filepath.Clean(directory) == "." && strings.EqualFold(entry.Name(), trashDirectory) {
			continue
		}
		if shown == maxEntries {
			fmt.Fprintf(&output, "\nShowing the first %d entries; use a subdirectory to narrow the listing.", maxEntries)
			break
		}
		output.WriteString(entry.Name())
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			output.WriteString(" [symbolic link]")
		case entry.IsDir():
			output.WriteString(" [folder]")
		}
		output.WriteByte('\n')
		shown++
	}
	if shown == 0 {
		output.WriteString("(empty)")
	}
	return Result{Output: strings.TrimRight(output.String(), "\n")}, nil
}

func (e *Engine) browse(value string) (Result, error) {
	return e.browseInBrowser("", value)
}

func (e *Engine) browseInBrowser(browser, value string) (Result, error) {
	target, err := url.ParseRequestURI(value)
	if err != nil || target.Host == "" || target.User != nil {
		return Result{}, errors.New("URL must be an absolute HTTP or HTTPS address")
	}
	if scheme := strings.ToLower(target.Scheme); scheme != "http" && scheme != "https" {
		return Result{}, errors.New("URL must use HTTP or HTTPS")
	}
	browser = strings.ToLower(strings.TrimSpace(browser))
	if browser == "" {
		if err := e.openURL(target.String()); err != nil {
			return Result{}, fmt.Errorf("open webpage: %w", err)
		}
		return Result{Output: "Opened " + target.String() + " in your default browser."}, nil
	}
	if !isSupportedBrowser(browser) {
		return Result{}, errors.New("browser must be chrome, edge, brave, firefox, opera, or vivaldi")
	}
	if err := e.launch(browser, target.String()); err != nil {
		return Result{}, fmt.Errorf("open webpage: %w", err)
	}
	return Result{Output: "Opened " + target.String() + " in " + browser + "."}, nil
}

func (e *Engine) createDirectory(name string) (Result, error) {
	allowed, err := e.permissionAllowed("create_file", e.root)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{}, errors.New("creating folders is not permitted in this workspace")
	}
	relative, err := e.relativePath(name)
	if err != nil {
		return Result{}, err
	}
	parent, err := e.workspaceDirectory(filepath.Dir(relative))
	if err != nil {
		return Result{}, err
	}
	path := filepath.Join(parent, filepath.Base(relative))
	if !withinRoot(e.root, path) {
		return Result{}, errors.New("directory path must stay inside the workspace")
	}
	if err := os.Mkdir(path, 0755); err != nil {
		return Result{}, fmt.Errorf("create directory: %w", err)
	}
	return Result{Output: "Created folder " + name + "."}, nil
}

func (e *Engine) append(name, content string) (Result, error) {
	allowed, err := e.permissionAllowed("append_file", e.root)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{}, errors.New("appending files is not permitted in this workspace")
	}
	path, err := e.existingFilePath(name)
	if err != nil {
		return Result{}, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return Result{}, fmt.Errorf("open file: %w", err)
	}
	_, writeErr := file.WriteString(content)
	closeErr := file.Close()
	if writeErr != nil {
		return Result{}, fmt.Errorf("append to file: %w", writeErr)
	}
	if closeErr != nil {
		return Result{}, fmt.Errorf("close file: %w", closeErr)
	}
	return Result{Output: "Updated " + name + "."}, nil
}

func (e *Engine) delete(name string, confirmed bool) (Result, error) {
	path, err := e.existingFilePath(name)
	if err != nil {
		return Result{}, err
	}
	decision, err := e.permissions.Decision("delete_file", e.root)
	if err != nil {
		return Result{}, err
	}
	if decision == permissions.Deny {
		return Result{}, errors.New("deleting files is not permitted in this workspace")
	}
	if decision == permissions.Confirm && !confirmed {
		return Result{Confirmation: fmt.Sprintf("Move %q to recoverable trash?", name)}, nil
	}
	id, err := e.moveToTrash(path)
	if err != nil {
		return Result{}, err
	}
	return Result{Output: fmt.Sprintf("Moved %s to recoverable trash. ID: %s", name, id)}, nil
}

func (e *Engine) readableFilePath(name string) (string, error) {
	var path string
	if filepath.IsAbs(name) {
		linkInfo, err := os.Lstat(name)
		if err != nil {
			return "", fmt.Errorf("inspect file: %w", err)
		}
		if linkInfo.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not supported")
		}
		path, err = filepath.EvalSymlinks(name)
		if err != nil {
			return "", fmt.Errorf("resolve file: %w", err)
		}
		if e.isInternalTrashPath(path) {
			return "", errors.New("trash storage is managed by LISA")
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("inspect file: %w", err)
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("path must refer to a regular file")
		}
		return path, nil
	}
	return e.existingFilePath(name)
}

func (e *Engine) newFilePath(name string) (string, error) {
	relative, err := e.relativePath(name)
	if err != nil {
		return "", err
	}
	target := filepath.Join(e.root, relative)
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return "", fmt.Errorf("resolve file directory: %w", err)
	}
	if !withinRoot(e.root, parent) {
		return "", errors.New("file path must stay inside the workspace")
	}
	return filepath.Join(parent, filepath.Base(target)), nil
}

func (e *Engine) existingFilePath(name string) (string, error) {
	relative, err := e.relativePath(name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(e.root, relative)
	linkInfo, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect file: %w", err)
	}
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("symbolic links are not supported")
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve file: %w", err)
	}
	if !withinRoot(e.root, target) {
		return "", errors.New("file path must stay inside the workspace")
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("inspect file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("path must refer to a regular file")
	}
	return target, nil
}

func (e *Engine) relativePath(name string) (string, error) {
	if name == "" || filepath.IsAbs(name) {
		return "", errors.New("file path must be relative to the workspace")
	}
	path := filepath.Clean(name)
	if strings.EqualFold(path, trashDirectory) || strings.HasPrefix(strings.ToLower(path), strings.ToLower(trashDirectory+string(filepath.Separator))) {
		return "", errors.New("trash storage is managed by LISA")
	}
	if path == "." || path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator)) {
		return "", errors.New("file path must stay inside the workspace")
	}
	if !withinRoot(e.root, filepath.Join(e.root, path)) {
		return "", errors.New("file path must stay inside the workspace")
	}
	return path, nil
}

func (e *Engine) isInternalTrashPath(path string) bool {
	relative, err := filepath.Rel(e.root, path)
	if err != nil {
		return false
	}
	return strings.EqualFold(relative, trashDirectory) ||
		strings.HasPrefix(strings.ToLower(relative), strings.ToLower(trashDirectory+string(filepath.Separator)))
}

func withinRoot(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func parseFields(input string) ([]string, error) {
	var fields []string
	var current strings.Builder
	inQuotes := false
	started := false

	for _, char := range input {
		switch {
		case char == '"':
			inQuotes = !inQuotes
			started = true
		case !inQuotes && (char == ' ' || char == '\t'):
			if started {
				fields = append(fields, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(char)
			started = true
		}
	}
	if inQuotes {
		return nil, errors.New("unclosed double quote")
	}
	if started {
		fields = append(fields, current.String())
	}
	return fields, nil
}
