package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"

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
	ID                  string `json:"id,omitempty"`
	Command             string `json:"command"`
	AgentDashboard      bool   `json:"agentDashboard,omitempty"`
	CancelScheduledTask string `json:"cancelScheduledTask,omitempty"`
	ClearConversation   bool   `json:"clearConversation,omitempty"`
	Confirmed           bool   `json:"confirmed,omitempty"`
	CancelConfirmation  bool   `json:"cancelConfirmation,omitempty"`
	CancelAll           bool   `json:"cancelAll,omitempty"`
	SkipDedup           bool   `json:"skipDedup,omitempty"`
	Stream              bool   `json:"stream,omitempty"`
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
		if request.AgentDashboard {
			snapshot, err := assistant.AgentDashboardSnapshot(100)
			if err != nil {
				response.Error = err.Error()
			} else {
				response.Data = snapshot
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

	for scanner.Scan() {
		var request stdioRequest
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			if err := writeResponse(stdioResponse{Error: fmt.Sprintf("invalid request: %v", err)}); err != nil {
				wg.Wait()
				return err
			}
			continue
		}
		if request.CancelAll {
			n := assistant.CancelAll()
			_ = writeResponse(stdioResponse{ID: request.ID, Output: fmt.Sprintf("Cancelled %d active task(s).", n)})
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
