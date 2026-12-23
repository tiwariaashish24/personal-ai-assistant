package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"lisa/internal/documents"
	"lisa/internal/engine"
	"lisa/internal/logx"
)

func main() {
	workspace := flag.String("workspace", ".", "directory where file commands are allowed")
	stdio := flag.Bool("stdio", false, "read and write JSON-lines commands on stdin and stdout")
	flag.Parse()

	assistant, err := engine.New(*workspace)
	if err != nil {
		logx.Error("initialize assistant: %v", err)
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	defer func() {
		if err := assistant.Close(); err != nil {
			logx.Error("close assistant: %v", err)
		}
	}()

	if *stdio {
		if err := runStdio(assistant); err != nil {
			logx.Error("stdio command loop failed: %v", err)
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	fmt.Println("LISA assistant. Type help for commands, or exit to quit.")
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		command := scanner.Text()
		result, err := assistant.Execute(command)
		if err == nil && result.Confirmation != "" {
			fmt.Printf("%s [y/N]: ", result.Confirmation)
			if !scanner.Scan() {
				break
			}
			if strings.EqualFold(strings.TrimSpace(scanner.Text()), "y") {
				result, err = assistant.ExecuteConfirmed(command)
			} else {
				assistant.CancelConfirmation(command)
				result.Output = "Cancelled. No changes were made."
			}
		}
		if err != nil {
			logx.Error("command failed: %v", err)
			fmt.Fprintln(os.Stderr, "Error:", err)
			continue
		}
		if result.Output != "" {
			fmt.Println(result.Output)
		}
		if result.Exit {
			return
		}
	}

	if err := scanner.Err(); err != nil {
		logx.Error("read command input: %v", err)
		fmt.Fprintln(os.Stderr, "Error reading input:", err)
		os.Exit(1)
	}
}

type stdioRequest struct {
	ID                   string                     `json:"id,omitempty"`
	Command              string                     `json:"command"`
	DesktopVoiceAction   *engine.DesktopVoiceAction `json:"desktopVoiceAction,omitempty"`
	AgentDashboard       bool                       `json:"agentDashboard,omitempty"`
	MemoryGraph              bool                   `json:"memoryGraph,omitempty"`
	MemoryDashboard          bool                   `json:"memoryDashboard,omitempty"`
	MemorySearch             string                 `json:"memorySearch,omitempty"`
	MemoryNode               *engine.MemoryNode     `json:"memoryNode,omitempty"`
	MemoryNodeDetails        string                 `json:"memoryNodeDetails,omitempty"`
	MemoryEdge               *engine.MemoryEdge     `json:"memoryEdge,omitempty"`
	MemoryEdgeUpdate         *engine.MemoryEdge     `json:"memoryEdgeUpdate,omitempty"`
	MemoryDeleteNode         string                 `json:"memoryDeleteNode,omitempty"`
	MemoryDeleteEdge         string                 `json:"memoryDeleteEdge,omitempty"`
	MemoryDeleteAll          bool                   `json:"memoryDeleteAll,omitempty"`
	MemoryRelated            string                 `json:"memoryRelated,omitempty"`
	MemorySettingsGet        bool                   `json:"memorySettingsGet,omitempty"`
	MemorySettingsSet        *engine.MemorySettings `json:"memorySettingsSet,omitempty"`
	MemoryPendingList        bool                   `json:"memoryPendingList,omitempty"`
	MemoryPendingApprove     string                 `json:"memoryPendingApprove,omitempty"`
	MemoryPendingReject      string                 `json:"memoryPendingReject,omitempty"`
	MemoryConflictsList      bool                   `json:"memoryConflictsList,omitempty"`
	MemoryConflictResolve    *memoryConflictResolve `json:"memoryConflictResolve,omitempty"`
	MemoryBackfillEmbeddings   bool                        `json:"memoryBackfillEmbeddings,omitempty"`
	MemoryEpisodesList         bool                        `json:"memoryEpisodesList,omitempty"`
	MemoryEpisodeKind          string                      `json:"memoryEpisodeKind,omitempty"`
	MemoryEpisodeSave          *engine.MemoryEpisode       `json:"memoryEpisodeSave,omitempty"`
	MemoryEpisodeDelete        string                      `json:"memoryEpisodeDelete,omitempty"`
	MemoryRoutinesList         bool                        `json:"memoryRoutinesList,omitempty"`
	MemoryRoutineSet           *memoryRoutineSetReq        `json:"memoryRoutineSet,omitempty"`
	MemoryRoutineDelete        string                      `json:"memoryRoutineDelete,omitempty"`
	MemorySuggestionsList      bool                        `json:"memorySuggestionsList,omitempty"`
	MemorySuggestionResolve    *memorySuggestionResolveReq `json:"memorySuggestionResolve,omitempty"`
	MemoryDailyBriefing        bool                        `json:"memoryDailyBriefing,omitempty"`
	MemoryConsolidate          bool                        `json:"memoryConsolidate,omitempty"`
	MemoryConsolidationRuns    bool                        `json:"memoryConsolidationRuns,omitempty"`
	MemoryProactiveSettingsGet bool                        `json:"memoryProactiveSettingsGet,omitempty"`
	MemoryProactiveSettingsSet *engine.ProactiveSettings   `json:"memoryProactiveSettingsSet,omitempty"`
	MemoryExplainSearch        string                      `json:"memoryExplainSearch,omitempty"`
	MemoryBackupExport         string                      `json:"memoryBackupExport,omitempty"`
	MemoryBackupRestore        *memoryBackupRestoreReq     `json:"memoryBackupRestore,omitempty"`
	MemoryProfileGet           bool                        `json:"memoryProfileGet,omitempty"`
	MemoryProfileSet           *engine.UserProfile         `json:"memoryProfileSet,omitempty"`
	MemoryCheckpointsList      bool                        `json:"memoryCheckpointsList,omitempty"`
	MemoryCheckpointSave       *engine.ProjectCheckpoint   `json:"memoryCheckpointSave,omitempty"`
	MemoryCheckpointDelete     string                      `json:"memoryCheckpointDelete,omitempty"`
	MemorySummariesList        bool                        `json:"memorySummariesList,omitempty"`
	MemorySummaryDelete        string                      `json:"memorySummaryDelete,omitempty"`
	MemoryCategoryControlsGet  bool                        `json:"memoryCategoryControlsGet,omitempty"`
	MemoryCategoryControlSet   *memoryCategoryControlReq   `json:"memoryCategoryControlSet,omitempty"`
	MemoryTemporarySet         *bool                       `json:"memoryTemporarySet,omitempty"`
	MemoryDiagnosticsGet       bool                        `json:"memoryDiagnosticsGet,omitempty"`
	MemoryStartupGreeting      bool                        `json:"memoryStartupGreeting,omitempty"`
	MemoryContinueWork         string                      `json:"memoryContinueWork,omitempty"`
	MemoryContinueWorkLatest   bool                        `json:"memoryContinueWorkLatest,omitempty"`
	CancelScheduledTask      string                 `json:"cancelScheduledTask,omitempty"`
	ClearConversation    bool                       `json:"clearConversation,omitempty"`
	Confirmed            bool                       `json:"confirmed,omitempty"`
	CancelConfirmation   bool                       `json:"cancelConfirmation,omitempty"`
	CancelAll            bool                       `json:"cancelAll,omitempty"`
	SkipDedup            bool                       `json:"skipDedup,omitempty"`
	Stream               bool                       `json:"stream,omitempty"`
	ParseDocumentPath    string                     `json:"parseDocumentPath,omitempty"`
	IndexDocumentPath    string                     `json:"indexDocumentPath,omitempty"`
	DocumentName         string                     `json:"documentName,omitempty"`
	DocumentJobID        string                     `json:"documentJobId,omitempty"`
	CancelDocument       string                     `json:"cancelDocument,omitempty"`
	DocumentQuestion     string                     `json:"documentQuestion,omitempty"`
	DocumentEvidence     []engine.DocumentEvidence  `json:"documentEvidence,omitempty"`
	ListDocumentIndexes  bool                       `json:"listDocumentIndexes,omitempty"`
	DocumentSearchIDs    []string                   `json:"documentSearchIds,omitempty"`
	DocumentSearchQuery  string                     `json:"documentSearchQuery,omitempty"`
	RemoveDocumentIndex  string                     `json:"removeDocumentIndex,omitempty"`
	ClearDocumentIndexes bool                       `json:"clearDocumentIndexes,omitempty"`
}

type memoryConflictResolve struct {
	ID         string `json:"id"`
	Resolution string `json:"resolution"`
}

type memoryRoutineSetReq struct {
	ID        string `json:"id"`
	Confirmed bool   `json:"confirmed"`
	Enabled   bool   `json:"enabled"`
}

type memorySuggestionResolveReq struct {
	ID            string `json:"id"`
	Action        string `json:"action"`
	SnoozeMinutes int    `json:"snoozeMinutes"`
}

type memoryBackupRestoreReq struct {
	Backup     engine.EncryptedMemoryBackup `json:"backup"`
	Passphrase string                       `json:"passphrase"`
	Replace    bool                         `json:"replace"`
	Confirmed  bool                         `json:"confirmed"`
}

type memoryCategoryControlReq struct {
	Category string `json:"category"`
	Enabled  bool   `json:"enabled"`
}

type stdioResponse struct {
	ID           string `json:"id,omitempty"`
	Event        string `json:"event,omitempty"`
	Stream       bool   `json:"stream,omitempty"`
	Delta        string `json:"delta,omitempty"`
	Output       string `json:"output,omitempty"`
	Exit         bool   `json:"exit,omitempty"`
	Error        string `json:"error,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`
	Data         any    `json:"data,omitempty"`
}

func runStdio(assistant *engine.Engine) error {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	writer := bufio.NewWriter(os.Stdout)
	var writeMu sync.Mutex
	var wg sync.WaitGroup
	var eventsEnabled sync.Once
	var documentJobsMu sync.Mutex
	documentJobs := make(map[string]context.CancelFunc)
	documentWorkers := make(chan struct{}, 2)

	writeResponse := func(resp stdioResponse) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := json.NewEncoder(writer).Encode(resp); err != nil {
			return fmt.Errorf("encode response: %w", err)
		}
		if err := writer.Flush(); err != nil {
			return fmt.Errorf("write response: %w", err)
		}
		return nil
	}
	assistant.SetScreenOverlayHandler(func(update engine.ScreenOverlayUpdate) {
		_ = writeResponse(stdioResponse{Event: "screen_overlay", Data: update})
	})

	handleRequest := func(request stdioRequest) {
		response := stdioResponse{ID: request.ID}
		if request.DesktopVoiceAction != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			result, err := assistant.ExecuteDesktopVoiceAction(ctx, *request.DesktopVoiceAction, request.Confirmed)
			cancel()
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = result.Output
				response.Confirmation = result.Confirmation
				response.Data = result.Data
			}
		} else if request.AgentDashboard {
			snapshot, err := assistant.AgentDashboardSnapshot(100)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = snapshot
			}
		} else if request.MemoryDashboard {
			dashboard, err := assistant.MemoryDashboard(context.Background(), request.MemorySearch, 300)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = dashboard
			}
		} else if request.MemoryGraph || request.MemorySearch != "" {
			graph, err := assistant.MemoryGraph(context.Background(), request.MemorySearch, 200)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = graph
			}
		} else if request.MemoryNodeDetails != "" {
			details, err := assistant.MemoryNodeDetails(context.Background(), request.MemoryNodeDetails)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = details
			}
		} else if request.MemoryRelated != "" {
			graph, err := assistant.RelatedMemories(context.Background(), request.MemoryRelated)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = graph
			}
		} else if request.MemoryNode != nil {
			node, err := assistant.UpsertMemoryNode(context.Background(), *request.MemoryNode)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = node
			}
		} else if request.MemoryEdge != nil {
			edge, err := assistant.AddMemoryEdge(context.Background(), *request.MemoryEdge)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = edge
			}
		} else if request.MemoryEdgeUpdate != nil {
			edge, err := assistant.UpdateMemoryEdge(context.Background(), *request.MemoryEdgeUpdate)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = edge
			}
		} else if request.MemoryDeleteAll {
			if err := assistant.DeleteAllMemories(context.Background()); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "All memories cleared."
			}
		} else if request.MemoryDeleteNode != "" || request.MemoryDeleteEdge != "" {
			var err error
			if request.MemoryDeleteNode != "" {
				err = assistant.DeleteMemoryNode(context.Background(), request.MemoryDeleteNode)
			} else {
				err = assistant.DeleteMemoryEdge(context.Background(), request.MemoryDeleteEdge)
			}
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Memory graph updated."
			}
		} else if request.MemorySettingsGet {
			settings, err := assistant.GetMemorySettings(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = settings
			}
		} else if request.MemorySettingsSet != nil {
			settings, err := assistant.UpdateMemorySettings(context.Background(), *request.MemorySettingsSet)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = settings
			}
		} else if request.MemoryPendingList {
			items, err := assistant.ListPendingMemories(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemoryPendingApprove != "" {
			saved, err := assistant.ApprovePendingMemory(context.Background(), request.MemoryPendingApprove)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = saved
			}
		} else if request.MemoryPendingReject != "" {
			if err := assistant.RejectPendingMemory(context.Background(), request.MemoryPendingReject); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Pending memory rejected."
			}
		} else if request.MemoryConflictsList {
			conflicts, err := assistant.ListMemoryConflicts(context.Background(), true)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = conflicts
			}
		} else if request.MemoryConflictResolve != nil {
			saved, err := assistant.ResolveMemoryConflict(context.Background(), request.MemoryConflictResolve.ID, request.MemoryConflictResolve.Resolution)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = saved
			}
		} else if request.MemoryBackfillEmbeddings {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			updated, err := assistant.BackfillMemoryEmbeddings(ctx, 200)
			cancel()
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = map[string]any{"updated": updated}
			}
		} else if request.MemoryEpisodesList {
			eps, err := assistant.ListMemoryEpisodes(context.Background(), request.MemoryEpisodeKind, request.MemorySearch, 100)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = eps
			}
		} else if request.MemoryEpisodeSave != nil {
			var ep engine.MemoryEpisode
			var err error
			if request.MemoryEpisodeSave.ID != "" {
				ep, err = assistant.UpdateMemoryEpisode(context.Background(), *request.MemoryEpisodeSave)
			} else {
				ep, err = assistant.RecordMemoryEpisode(context.Background(), *request.MemoryEpisodeSave)
			}
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = ep
			}
		} else if request.MemoryEpisodeDelete != "" {
			if err := assistant.DeleteMemoryEpisode(context.Background(), request.MemoryEpisodeDelete); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Episode deleted."
			}
		} else if request.MemoryRoutinesList {
			items, err := assistant.ListMemoryRoutines(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemoryRoutineSet != nil {
			r, err := assistant.SetMemoryRoutineState(context.Background(), request.MemoryRoutineSet.ID, request.MemoryRoutineSet.Confirmed, request.MemoryRoutineSet.Enabled)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = r
			}
		} else if request.MemoryRoutineDelete != "" {
			if err := assistant.DeleteMemoryRoutine(context.Background(), request.MemoryRoutineDelete); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Routine deleted."
			}
		} else if request.MemorySuggestionsList {
			items, err := assistant.GenerateProactiveSuggestions(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemorySuggestionResolve != nil {
			sg, err := assistant.ResolveMemorySuggestion(context.Background(), request.MemorySuggestionResolve.ID, request.MemorySuggestionResolve.Action, request.MemorySuggestionResolve.SnoozeMinutes)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = sg
			}
		} else if request.MemoryDailyBriefing {
			b, err := assistant.GenerateDailyBriefing(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = b
			}
		} else if request.MemoryConsolidate {
			run, err := assistant.RunMemoryConsolidation(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = run
			}
		} else if request.MemoryConsolidationRuns {
			runs, err := assistant.ListMemoryConsolidationRuns(context.Background(), 15)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = runs
			}
		} else if request.MemoryProactiveSettingsGet {
			response.Data = assistant.GetProactiveSettings(context.Background())
		} else if request.MemoryProactiveSettingsSet != nil {
			st, err := assistant.UpdateProactiveSettings(context.Background(), *request.MemoryProactiveSettingsSet)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = st
			}
		} else if request.MemoryExplainSearch != "" {
			items, err := assistant.ExplainMemorySearch(context.Background(), request.MemoryExplainSearch, 10)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemoryBackupExport != "" {
			bk, err := assistant.ExportMemoryBackup(context.Background(), request.MemoryBackupExport)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = bk
			}
		} else if request.MemoryBackupRestore != nil {
			counts, err := assistant.RestoreMemoryBackup(context.Background(), request.MemoryBackupRestore.Backup, request.MemoryBackupRestore.Passphrase, request.MemoryBackupRestore.Replace, request.MemoryBackupRestore.Confirmed)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = counts
			}
		} else if request.MemoryProfileGet {
			p, err := assistant.GetUserProfile(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = p
			}
		} else if request.MemoryProfileSet != nil {
			p, err := assistant.UpdateUserProfile(context.Background(), *request.MemoryProfileSet)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = p
			}
		} else if request.MemoryCheckpointsList {
			items, err := assistant.ListProjectCheckpoints(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemoryCheckpointSave != nil {
			cp, err := assistant.UpsertProjectCheckpoint(context.Background(), *request.MemoryCheckpointSave)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = cp
			}
		} else if request.MemoryCheckpointDelete != "" {
			if err := assistant.DeleteProjectCheckpoint(context.Background(), request.MemoryCheckpointDelete); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Project checkpoint deleted."
			}
		} else if request.MemorySummariesList {
			items, err := assistant.ListConversationSummaries(context.Background())
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = items
			}
		} else if request.MemorySummaryDelete != "" {
			if err := assistant.DeleteConversationSummary(context.Background(), request.MemorySummaryDelete); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Conversation summary deleted."
			}
		} else if request.MemoryCategoryControlsGet {
			response.Data = assistant.GetMemoryCategoryControls(context.Background())
		} else if request.MemoryCategoryControlSet != nil {
			if err := assistant.SetMemoryCategoryEnabled(context.Background(), request.MemoryCategoryControlSet.Category, request.MemoryCategoryControlSet.Enabled); err != nil {
				response.Error = err.Error()
			} else {
				response.Data = assistant.GetMemoryCategoryControls(context.Background())
			}
		} else if request.MemoryTemporarySet != nil {
			response.Data = map[string]any{"temporaryMode": assistant.SetTemporaryConversation(*request.MemoryTemporarySet)}
		} else if request.MemoryDiagnosticsGet {
			response.Data = assistant.MemoryDiagnosticsSnapshot(context.Background())
		} else if request.MemoryStartupGreeting {
			response.Output = assistant.GetStartupGreeting(context.Background())
		} else if request.MemoryContinueWorkLatest || request.MemoryContinueWork != "" {
			cp, summary, err := assistant.ContinuePreviousWork(context.Background(), request.MemoryContinueWork)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = summary
				response.Data = cp
			}
		} else if request.CancelScheduledTask != "" {
			if err := assistant.CancelScheduledTask(request.CancelScheduledTask); err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Cancellation requested."
			}
		} else if request.ClearConversation {
			assistant.ClearConversation()
		} else if request.CancelAll {
			n := assistant.CancelAll()
			response.Output = fmt.Sprintf("Cancelled %d active task(s).", n)
		} else if request.CancelConfirmation {
			assistant.CancelConfirmation(request.Command)
			response.Output = "Cancelled. No changes were made."
		} else {
			var result engine.Result
			var err error
			var onDelta func(string) error
			if request.Stream {
				onDelta = func(delta string) error {
					return writeResponse(stdioResponse{ID: request.ID, Stream: true, Delta: delta})
				}
			}
			if request.ID != "" {
				result, err = assistant.ExecuteScheduled(request.Command, request.Confirmed, request.SkipDedup, onDelta)
			} else if request.Confirmed {
				result, err = assistant.ExecuteConfirmed(request.Command)
			} else if request.Stream {
				result, err = assistant.ExecuteStreaming(request.Command, onDelta)
			} else {
				result, err = assistant.Execute(request.Command)
			}
			if err != nil {
				logx.Error("command failed: %v", err)
				response.Error = err.Error()
			} else {
				response.Output = result.Output
				response.Exit = result.Exit
				response.Confirmation = result.Confirmation
				response.Data = result.Data
			}
		}
		_ = writeResponse(response)
	}

	cancelDocument := func(id string) bool {
		documentJobsMu.Lock()
		cancel, exists := documentJobs[id]
		documentJobsMu.Unlock()
		if exists {
			cancel()
		}
		return exists
	}

	cancelDocuments := func() int {
		documentJobsMu.Lock()
		cancels := make([]context.CancelFunc, 0, len(documentJobs))
		for _, cancel := range documentJobs {
			cancels = append(cancels, cancel)
		}
		documentJobsMu.Unlock()
		for _, cancel := range cancels {
			cancel()
		}
		return len(cancels)
	}

	startDocumentJob := func(request stdioRequest, indexDocument bool) {
		response := stdioResponse{ID: request.ID}
		documentPath := request.ParseDocumentPath
		if indexDocument {
			documentPath = request.IndexDocumentPath
		}
		if request.ID == "" || request.DocumentJobID == "" || len(request.DocumentJobID) > 128 || len(request.DocumentName) > 240 || len(documentPath) > 4096 {
			response.Error = "Invalid document processing request."
			_ = writeResponse(response)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		documentJobsMu.Lock()
		if len(documentJobs) >= 4 {
			documentJobsMu.Unlock()
			cancel()
			response.Error = "LISA already has four document processing jobs queued or running."
			_ = writeResponse(response)
			return
		}
		if _, exists := documentJobs[request.DocumentJobID]; exists {
			documentJobsMu.Unlock()
			cancel()
			response.Error = "This document processing job is already running."
			_ = writeResponse(response)
			return
		}
		documentJobs[request.DocumentJobID] = cancel
		documentJobsMu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			startedAt := time.Now()
			select {
			case documentWorkers <- struct{}{}:
				defer func() { <-documentWorkers }()
			case <-ctx.Done():
			}
			if ctx.Err() != nil {
				response.Error = "Document processing was cancelled."
			} else {
				parser := documents.NewParser()
				parser.Progress = func(stage string) {
					if stage == "extracting" {
						logx.Info("[PARSER] Local document structure extraction started (request_id=%s)", request.DocumentJobID)
					}
					if stage == "ocr" {
						logx.Info("[OCR] Local document OCR started (request_id=%s)", request.DocumentJobID)
					}
					if stage == "indexing" {
						logx.Info("[EMBEDDING] Local document chunk indexing started (request_id=%s)", request.DocumentJobID)
					}
					_ = writeResponse(stdioResponse{Event: "document_progress", Data: map[string]string{
						"jobId": request.DocumentJobID,
						"stage": stage,
					}})
				}
				parsed, err := documents.ParseFileWithParser(ctx, parser, request.DocumentName, documentPath)
				if err != nil {
					if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
						response.Error = "Document processing was cancelled or timed out."
					} else {
						response.Error = err.Error()
					}
					logx.Error("[ERROR] Local document processing failed (request_id=%s, duration_ms=%d)", request.DocumentJobID, time.Since(startedAt).Milliseconds())
				} else if indexDocument {
					if parser.Progress != nil {
						parser.Progress("indexing")
					}
					indexed, indexErr := assistant.IndexDocument(ctx, parsed)
					if indexErr != nil {
						if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
							response.Error = "Document indexing was cancelled or timed out."
						} else {
							response.Error = indexErr.Error()
						}
						logx.Error("[ERROR] Local document indexing failed (request_id=%s, duration_ms=%d)", request.DocumentJobID, time.Since(startedAt).Milliseconds())
					} else {
						response.Data = indexed
						logx.Info("[EMBEDDING] Local document indexed (request_id=%s, chunks=%d, embedded_chunks=%d, duration_ms=%d)", request.DocumentJobID, indexed.ChunkCount, indexed.EmbeddedChunks, time.Since(startedAt).Milliseconds())
					}
				} else {
					response.Data = parsed
					logx.Info("[PARSER] Local document content extracted (request_id=%s, format=%s, pages=%d, sections=%d, duration_ms=%d)", request.DocumentJobID, parsed.Format, parsed.PageCount, len(parsed.Sections), time.Since(startedAt).Milliseconds())
				}
			}
			documentJobsMu.Lock()
			delete(documentJobs, request.DocumentJobID)
			documentJobsMu.Unlock()
			cancel()
			_ = writeResponse(response)
		}()
	}

	for scanner.Scan() {
		var request stdioRequest
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			if err := writeResponse(stdioResponse{Error: fmt.Sprintf("invalid request: %v", err)}); err != nil {
				wg.Wait()
				return err
			}
			continue
		}
		if request.CancelDocument != "" {
			if cancelDocument(request.CancelDocument) {
				_ = writeResponse(stdioResponse{ID: request.ID, Output: "Document processing cancellation requested."})
			} else {
				_ = writeResponse(stdioResponse{ID: request.ID, Error: "No matching document processing job is active."})
			}
			continue
		}
		if request.DocumentQuestion != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
			result, err := assistant.AnswerDocumentQuestion(ctx, request.DocumentQuestion, request.DocumentEvidence)
			cancel()
			response := stdioResponse{ID: request.ID}
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = result.Output
				response.Data = result.Data
			}
			_ = writeResponse(response)
			continue
		}
		if request.ListDocumentIndexes {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			indexes, err := assistant.ListDocumentIndexes(ctx)
			cancel()
			response := stdioResponse{ID: request.ID, Data: indexes}
			if err != nil {
				response.Error = err.Error()
			}
			_ = writeResponse(response)
			continue
		}
		if request.DocumentSearchQuery != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			hits, semantic, err := assistant.SearchDocumentIndex(ctx, request.DocumentSearchIDs, request.DocumentSearchQuery, 12)
			cancel()
			response := stdioResponse{ID: request.ID, Data: map[string]any{"hits": hits, "semantic": semantic}}
			if err != nil {
				response.Error = err.Error()
			}
			_ = writeResponse(response)
			continue
		}
		if request.RemoveDocumentIndex != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := assistant.RemoveDocumentIndex(ctx, request.RemoveDocumentIndex)
			cancel()
			response := stdioResponse{ID: request.ID}
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Local document index removed."
			}
			_ = writeResponse(response)
			continue
		}
		if request.ClearDocumentIndexes {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := assistant.ClearDocumentIndexes(ctx)
			cancel()
			response := stdioResponse{ID: request.ID}
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Output = "Local document indexes cleared."
			}
			_ = writeResponse(response)
			continue
		}
		if request.IndexDocumentPath != "" {
			startDocumentJob(request, true)
			continue
		}
		if request.ParseDocumentPath != "" {
			startDocumentJob(request, false)
			continue
		}
		if request.CancelAll {
			n := assistant.CancelAll()
			documentsCancelled := cancelDocuments()
			_ = writeResponse(stdioResponse{ID: request.ID, Output: fmt.Sprintf("Cancelled %d active task(s) and %d document processing job(s).", n, documentsCancelled)})
			continue
		}
		if request.ID != "" {
			eventsEnabled.Do(func() {
				assistant.SetTaskEventHandler(func(task engine.ScheduledTask) {
					_ = writeResponse(stdioResponse{Event: "task_update", Data: task})
				})
			})
			wg.Add(1)
			go func(req stdioRequest) {
				defer wg.Done()
				handleRequest(req)
			}(request)
		} else {
			handleRequest(request)
		}
	}
	wg.Wait()
	assistant.SetTaskEventHandler(nil)
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	return nil
}
