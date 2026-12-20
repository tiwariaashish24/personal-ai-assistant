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
	MemoryGraph          bool                       `json:"memoryGraph,omitempty"`
	MemorySearch         string                     `json:"memorySearch,omitempty"`
	MemoryNode           *engine.MemoryNode         `json:"memoryNode,omitempty"`
	MemoryEdge           *engine.MemoryEdge         `json:"memoryEdge,omitempty"`
	MemoryDeleteNode     string                     `json:"memoryDeleteNode,omitempty"`
	MemoryDeleteEdge     string                     `json:"memoryDeleteEdge,omitempty"`
	MemoryRelated        string                     `json:"memoryRelated,omitempty"`
	CancelScheduledTask  string                     `json:"cancelScheduledTask,omitempty"`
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
		} else if request.MemoryGraph || request.MemorySearch != "" {
			graph, err := assistant.MemoryGraph(context.Background(), request.MemorySearch, 200)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = graph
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
