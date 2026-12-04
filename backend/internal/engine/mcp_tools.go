package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"jarvis/internal/desktop"
	"os"
	"strings"
	"time"
)

func (e *Engine) registerBuiltinMCPTools() {
	if e.mcpHub == nil {
		return
	}
	for _, t := range aiTools {
		toolName := t.Function.Name
		e.mcpHub.RegisterTool(toolName, t.Function.Description, t.Function.Parameters, func(ctx context.Context, args json.RawMessage) (string, error) {
			return e.runAITool("mcp", toolName, args)
		})
	}
}

func (e *Engine) discoverMCPTools(ctx context.Context, input string) []chatTool {
	if e.mcpHub == nil {
		return aiTools
	}
	lower := strings.ToLower(input)
	needsPlaywright := os.Getenv("JARVIS_DISABLE_DESKTOP_WATCHER") == "" && (strings.Contains(lower, "website ") ||
		strings.Contains(lower, "webpage") ||
		strings.Contains(lower, "on this page") ||
		strings.Contains(lower, "fill form") ||
		strings.Contains(lower, "click link") ||
		strings.Contains(lower, "scrape ") ||
		strings.Contains(lower, "http://") ||
		strings.Contains(lower, "https://"))

	defs, err := e.mcpHub.ListTools(ctx, needsPlaywright)
	if err != nil || len(defs) == 0 {
		return aiTools
	}

	out := make([]chatTool, 0, len(defs)+len(aiTools))
	seen := make(map[string]struct{}, len(defs)+len(aiTools))
	for _, d := range defs {
		if d.Name == "" {
			continue
		}
		if _, exists := seen[d.Name]; exists {
			continue
		}
		seen[d.Name] = struct{}{}
		params := d.Parameters
		if params == nil {
			params = objectSchema(map[string]any{})
		}
		out = append(out, chatTool{
			Type: "function",
			Function: chatToolFunction{
				Name:        d.Name,
				Description: d.Description,
				Parameters:  params,
			},
		})
	}
	for _, t := range aiTools {
		if _, exists := seen[t.Function.Name]; !exists {
			seen[t.Function.Name] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func mediaTimeout(action string) time.Duration {
	if action == "play_song" {
		return 35 * time.Second
	}
	return 10 * time.Second
}

func (e *Engine) runMediaAITool(arguments json.RawMessage) (string, error) {
	var args struct {
		Action            string `json:"action"`
		Query             string `json:"query"`
		Platform          string `json:"platform"`
		AllowSimultaneous bool   `json:"allow_simultaneous"`
	}
	if err := decodeToolArguments(arguments, &args); err != nil {
		return "", err
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	ctx, cancel := context.WithTimeout(context.Background(), mediaTimeout(action))
	defer cancel()

	switch action {
	case "play_song":
		return e.playMediaRequest(ctx, args.Query, args.Platform, args.AllowSimultaneous)
	case "play", "pause", "resume", "toggle", "stop", "next", "previous":
		return e.controlMediaPlayback(ctx, action, args.Platform)
	case "status", "volume_get":
		st, err := e.currentMediaStatus(ctx)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(st)
		return string(raw), nil
	case "volume_duck":
		if e.mediaCtrl == nil {
			return "", errors.New("media controller unavailable")
		}
		prev, ducked, changed, err := e.mediaCtrl.DuckVolume(ctx)
		if err != nil {
			return "", err
		}
		if !changed {
			return fmt.Sprintf("Volume unchanged at %d%%.", prev), nil
		}
		return fmt.Sprintf("Ducked volume from %d%% to %d%%.", prev, ducked), nil
	case "volume_restore":
		if e.mediaCtrl == nil {
			return "", errors.New("media controller unavailable")
		}
		restored, changed, err := e.mediaCtrl.RestoreVolume(ctx)
		if err != nil {
			return "", err
		}
		if !changed {
			return "No ducked volume to restore.", nil
		}
		return fmt.Sprintf("Restored volume to %d%%.", restored), nil
	default:
		return "", fmt.Errorf("unsupported media_control action %q", args.Action)
	}
}

func (e *Engine) mediaCommand(ctx context.Context, args []string) (Result, error) {
	if len(args) == 0 {
		args = []string{"status"}
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := strings.TrimSpace(strings.Join(args[1:], " "))
	cctx, cancel := context.WithTimeout(ctx, mediaTimeout(sub))
	defer cancel()

	switch sub {
	case "status":
		st, err := e.currentMediaStatus(cctx)
		if err != nil {
			st = desktop.AudioState{Known: false, Error: err.Error()}
			return Result{Output: "Media status unknown: " + err.Error(), Data: map[string]any{"route": "fast", "audio": st}}, nil
		}
		summary := "Media status available"
		if st.VolumeKnown {
			summary = fmt.Sprintf("Volume %d%%", st.Volume)
		}
		if st.Muted {
			summary += " (muted)"
		}
		playing := make([]string, 0, len(st.Sessions))
		for _, s := range st.Sessions {
			if strings.EqualFold(s.Status, "Playing") {
				label := s.Title
				if label == "" {
					label = s.AppID
				}
				playing = append(playing, label)
			}
		}
		if len(playing) > 0 {
			summary += "; playing: " + strings.Join(playing, ", ")
		}
		if !st.Known {
			return Result{Output: "Media status unknown: " + st.Error, Data: map[string]any{"route": "fast", "audio": st}}, nil
		}
		return Result{
			Output: summary + ".",
			Data:   map[string]any{"route": "fast", "audio": st},
		}, nil
	case "duck":
		if e.mediaCtrl == nil {
			return Result{}, errors.New("media controller unavailable")
		}
		prev, ducked, changed, err := e.mediaCtrl.DuckVolume(cctx)
		if err != nil {
			return Result{}, err
		}
		return Result{
			Output: fmt.Sprintf("Volume %d%% -> %d%%.", prev, ducked),
			Data:   map[string]any{"route": "fast", "changed": changed, "previous": prev, "volume": ducked},
		}, nil
	case "restore":
		if e.mediaCtrl == nil {
			return Result{}, errors.New("media controller unavailable")
		}
		restored, changed, err := e.mediaCtrl.RestoreVolume(cctx)
		if err != nil {
			return Result{}, err
		}
		return Result{
			Output: fmt.Sprintf("Volume restored to %d%%.", restored),
			Data:   map[string]any{"route": "fast", "changed": changed, "volume": restored},
		}, nil
	case "play":
		if rest != "" {
			out, err := e.playMediaRequest(cctx, rest, "", false)
			if err != nil {
				return Result{}, err
			}
			return Result{Output: out, Data: map[string]any{"route": "fast"}}, nil
		}
		fallthrough
	case "pause", "resume", "toggle", "stop", "next", "previous":
		out, err := e.controlMediaPlayback(cctx, sub, rest)
		if err != nil {
			return Result{}, err
		}
		return Result{Output: out, Data: map[string]any{"route": "fast"}}, nil
	default:
		out, err := e.playMediaRequest(cctx, strings.Join(args, " "), "", false)
		if err != nil {
			return Result{}, err
		}
		return Result{Output: out, Data: map[string]any{"route": "fast"}}, nil
	}
}
