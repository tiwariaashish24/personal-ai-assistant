package engine

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (e *Engine) executeMemoryPhase5Intent(ctx context.Context, cleaned, lower string) (Result, bool, error) {
	if e == nil || e.memoryGraph == nil {
		return Result{}, false, nil
	}

	// Global proactive intelligence pause/resume
	switch lower {
	case "pause proactive intelligence", "disable proactive intelligence", "pause background memory":
		st := e.memoryGraph.GetProactiveSettings(ctx)
		st.GlobalEnabled = false
		if _, err := e.memoryGraph.UpdateProactiveSettings(ctx, st); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Proactive intelligence and background memory consolidation are paused.", Data: st}, true, nil
	case "resume proactive intelligence", "enable proactive intelligence", "resume background memory":
		st := e.memoryGraph.GetProactiveSettings(ctx)
		st.GlobalEnabled = true
		if _, err := e.memoryGraph.UpdateProactiveSettings(ctx, st); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Proactive intelligence is enabled.", Data: st}, true, nil
	}

	// Episodic: "What did we discuss yesterday?"
	if strings.Contains(lower, "what did we discuss yesterday") || strings.Contains(lower, "yesterday's discussion") {
		now := time.Now().UTC()
		start := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, time.UTC)
		end := start.Add(24 * time.Hour)
		eps, err := e.memoryGraph.ListEpisodes(ctx, "all", "", start, end, 20)
		if err != nil {
			return Result{}, true, err
		}
		return formatEpisodesResult("Episodes from yesterday", eps), true, nil
	}

	// Episodic: "What was I working on last week?"
	if strings.Contains(lower, "working on last week") || strings.Contains(lower, "last week's work") || strings.Contains(lower, "last week activity") {
		now := time.Now().UTC()
		eps, err := e.memoryGraph.ListEpisodes(ctx, "all", "", now.AddDate(0, 0, -7), now, 30)
		if err != nil {
			return Result{}, true, err
		}
		return formatEpisodesResult("Activity from the last 7 days", eps), true, nil
	}

	// Episodic: "Show my recent project decisions"
	if strings.Contains(lower, "recent project decisions") || strings.Contains(lower, "recent decisions") {
		eps, err := e.memoryGraph.ListEpisodes(ctx, "decision", "", time.Time{}, time.Time{}, 20)
		if err != nil {
			return Result{}, true, err
		}
		return formatEpisodesResult("Recent decisions", eps), true, nil
	}

	// Temporal origin: "When did I start working on <topic>?"
	for _, pfx := range []string{"when did i start working on ", "when did we start ", "when did i begin "} {
		if strings.HasPrefix(lower, pfx) {
			topic := strings.TrimSpace(cleaned[len(pfx):])
			if topic == "" {
				continue
			}
			ep, node, err := e.memoryGraph.FirstEpisodeForTopic(ctx, topic)
			if err != nil {
				return Result{}, true, err
			}
			if ep != nil {
				return Result{
					Output: fmt.Sprintf("Earliest recorded activity for %s: %s (%s).", topic, ep.Title, ep.OccurredAt.Local().Format("Jan 2, 2006 15:04")),
					Data:   ep,
				}, true, nil
			}
			if node != nil {
				return Result{
					Output: fmt.Sprintf("Earliest saved memory for %s: %s (%s).", topic, node.Name, node.CreatedAt.Local().Format("Jan 2, 2006 15:04")),
					Data:   node,
				}, true, nil
			}
			return Result{Output: fmt.Sprintf("No recorded start date found for %q.", topic)}, true, nil
		}
	}

	// Procedural: "Show my learned routines"
	if strings.Contains(lower, "learned routines") || strings.Contains(lower, "show my routines") || lower == "my routines" {
		routines, err := e.memoryGraph.ListRoutines(ctx, false, 1)
		if err != nil {
			return Result{}, true, err
		}
		if len(routines) == 0 {
			return Result{Output: "No recurring routines have been learned yet.", Data: routines}, true, nil
		}
		var b strings.Builder
		b.WriteString("Learned routines (never auto-executed without your confirmation):\n")
		for _, r := range routines {
			status := "unconfirmed"
			if r.Confirmed {
				status = "confirmed"
			}
			fmt.Fprintf(&b, "• %s — %d observations (%s, %s)\n", r.Name, r.ObservationCount, r.Frequency, status)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: routines}, true, nil
	}

	// Proactive: "Show proactive suggestions"
	if strings.Contains(lower, "proactive suggestions") || strings.Contains(lower, "show suggestions") || lower == "my suggestions" {
		sugs, err := e.GenerateProactiveSuggestions(ctx)
		if err != nil {
			return Result{}, true, err
		}
		if len(sugs) == 0 {
			return Result{Output: "There are no active proactive suggestions right now.", Data: sugs}, true, nil
		}
		var b strings.Builder
		b.WriteString("Proactive suggestions:\n")
		for _, s := range sugs {
			fmt.Fprintf(&b, "• [%s] %s — %s\n", s.Priority, s.Title, s.Reason)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: sugs}, true, nil
	}

	// Daily briefing
	if strings.Contains(lower, "daily briefing") || lower == "show my briefing" {
		briefing, err := e.GenerateDailyBriefing(ctx)
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: briefing.Summary, Data: briefing}, true, nil
	}

	// Manual consolidation pass
	if strings.Contains(lower, "run memory consolidation") || lower == "consolidate memories" {
		run, err := e.memoryGraph.RunConsolidation(ctx)
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: run.Summary, Data: run}, true, nil
	}

	// Explainable retrieval: "Why do you remember <query>?" / "Explain memory <query>"
	for _, pfx := range []string{"why do you remember ", "explain memory ", "why did you retrieve "} {
		if strings.HasPrefix(lower, pfx) {
			q := strings.TrimSpace(cleaned[len(pfx):])
			items, err := e.memoryGraph.SearchWithExplanation(ctx, q, 5)
			if err != nil {
				return Result{}, true, err
			}
			if len(items) == 0 {
				return Result{Output: fmt.Sprintf("No memories matched %q.", q), Data: items}, true, nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "Retrieval explanation for %q:\n", q)
			for _, it := range items {
				fmt.Fprintf(&b, "• %s (score %.2f: sem %.2f, kw %.2f, graph %.2f, rec %.2f) — %s\n",
					it.Node.Name, it.TotalScore, it.SemanticScore, it.KeywordScore, it.GraphBoost, it.RecencyScore, strings.Join(it.Reasons, ", "))
			}
			return Result{Output: strings.TrimSpace(b.String()), Data: items}, true, nil
		}
	}

	return Result{}, false, nil
}

func formatEpisodesResult(title string, eps []MemoryEpisode) Result {
	if len(eps) == 0 {
		return Result{Output: title + ": no recorded episodes found.", Data: eps}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d):\n", title, len(eps))
	for _, ep := range eps {
		fmt.Fprintf(&b, "• [%s] %s (%s)\n", ep.Kind, ep.Title, ep.OccurredAt.Local().Format("Jan 2 15:04"))
	}
	return Result{Output: strings.TrimSpace(b.String()), Data: eps}
}
