package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func (e *Engine) executeMemoryIntent(ctx context.Context, input string) (Result, bool, error) {
	if e == nil || e.memoryGraph == nil {
		return Result{}, false, nil
	}
	trimmed := strings.TrimSpace(input)
	for _, wake := range []string{"hey lisa,", "hey lisa ", "ok lisa,", "ok lisa ", "lisa,", "lisa "} {
		if strings.HasPrefix(strings.ToLower(trimmed), wake) {
			trimmed = strings.TrimSpace(trimmed[len(wake):])
			break
		}
	}
	cleaned := strings.TrimRight(trimmed, ".!?")
	lower := strings.ToLower(cleaned)

	if res, handled, err := e.executeMemoryPhase51Intent(ctx, cleaned, lower); handled {
		return res, true, err
	}

	if res, handled, err := e.executeMemoryPhase5Intent(ctx, cleaned, lower); handled {
		return res, true, err
	}

	// 1. Automatic memory privacy toggles
	switch lower {
	case "pause automatic memory", "turn off automatic memory", "disable automatic memory", "stop learning memories":
		st, err := e.memoryGraph.GetSettings(ctx)
		if err != nil {
			return Result{}, true, err
		}
		st.Automatic = false
		if _, err := e.memoryGraph.UpdateSettings(ctx, st); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Automatic memory learning is paused. Existing memories remain saved.", Data: st}, true, nil
	case "resume automatic memory", "turn on automatic memory", "enable automatic memory", "start learning memories":
		st, err := e.memoryGraph.GetSettings(ctx)
		if err != nil {
			return Result{}, true, err
		}
		st.Automatic = true
		if _, err := e.memoryGraph.UpdateSettings(ctx, st); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Automatic memory learning is enabled.", Data: st}, true, nil
	}

	// 2. Pending approval queue inspection & resolution
	if strings.Contains(lower, "pending memory") || strings.Contains(lower, "pending approvals") && strings.Contains(lower, "memory") || lower == "show memory approvals" {
		items, err := e.memoryGraph.ListPending(ctx)
		if err != nil {
			return Result{}, true, err
		}
		if len(items) == 0 {
			return Result{Output: "There are no pending memory approvals.", Data: items}, true, nil
		}
		var b strings.Builder
		b.WriteString("Pending memory approvals:\n")
		for _, item := range items {
			name := "Untitled"
			if item.Node != nil {
				name = item.Node.Name
			}
			fmt.Fprintf(&b, "• [%s] %s (%s) — %s\n", item.ID, name, item.Kind, item.Reason)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: items}, true, nil
	}
	if strings.HasPrefix(lower, "approve memory ") {
		id := strings.TrimSpace(cleaned[len("approve memory "):])
		if id == "" {
			return Result{}, true, errors.New("specify a pending memory id")
		}
		saved, err := e.memoryGraph.ApprovePending(ctx, id)
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Approved and saved memory: " + saved.Name, Data: saved}, true, nil
	}
	if strings.HasPrefix(lower, "reject memory ") {
		id := strings.TrimSpace(cleaned[len("reject memory "):])
		if id == "" {
			return Result{}, true, errors.New("specify a pending memory id")
		}
		if err := e.memoryGraph.RejectPending(ctx, id); err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Rejected pending memory.", Data: map[string]string{"rejected": id}}, true, nil
	}

	// 3. Explicit "Remember this: ..." / "Remember that ..."
	if strings.HasPrefix(lower, "remember this:") || strings.HasPrefix(lower, "remember that ") {
		var text string
		if strings.HasPrefix(lower, "remember this:") {
			text = strings.TrimSpace(trimmed[strings.Index(trimmed, ":")+1:])
		} else {
			text = strings.TrimSpace(trimmed[len("remember that "):])
		}
		if text == "" {
			return Result{}, true, errors.New("say what to remember")
		}
		if isCredentialMemory(text) {
			return Result{}, true, errors.New("credentials and authentication secrets cannot be saved")
		}
		category := inferMemoryCategory(text)
		node := MemoryNode{
			Name:               truncateMemoryName(text),
			Description:        text,
			Category:           category,
			Confidence:         1,
			Importance:         0.7,
			SourceConversation: truncateMemoryName(trimmed),
			Properties:         map[string]any{"source": "explicit_user_request"},
		}
		// Never silently store sensitive memories — queue for explicit approval!
		if sensitive, reason := detectSensitiveMemory(text, category); sensitive {
			node.Sensitive = true
			pending, err := e.memoryGraph.QueuePending(ctx, MemoryPendingItem{
				Kind:               "sensitive",
				Node:               &node,
				Reason:             "Detected " + reason + "; requires explicit approval before saving.",
				Sensitivity:        reason,
				SourceConversation: truncateMemoryName(trimmed),
			})
			if err != nil {
				return Result{}, true, err
			}
			return Result{
				Output: fmt.Sprintf("This looks sensitive (%s). I queued it for your approval before saving (ID: %s).", reason, pending.ID),
				Data:   pending,
			}, true, nil
		}
		// Check for conflict with an existing memory of the same name/category
		if existing, err := e.memoryGraph.FindNode(ctx, category, node.Name); err == nil && existing.ID != "" {
			if reason, conflicts := memoryConflictReason(existing.Description, node.Description); conflicts {
				conflict, _ := e.memoryGraph.recordConflict(ctx, existing, node, reason)
				pending, pErr := e.memoryGraph.QueuePending(ctx, MemoryPendingItem{
					Kind:               "conflict",
					Node:               &node,
					ExistingNodeID:     existing.ID,
					Reason:             reason,
					SourceConversation: truncateMemoryName(trimmed),
					ConflictID:         conflict.ID,
				})
				if pErr != nil {
					return Result{}, true, pErr
				}
				return Result{
					Output: fmt.Sprintf("That conflicts with an existing memory (%s). I queued it for your review instead of overwriting (ID: %s).", existing.Name, pending.ID),
					Data:   pending,
				}, true, nil
			}
		}
		n, err := e.memoryGraph.UpsertNode(ctx, node)
		if err != nil {
			return Result{}, true, err
		}
		srcID := e.memoryGraph.recordSource(ctx, "explicit_command", "user_prompt", truncateMemoryName(trimmed))
		e.memoryGraph.recordObservation(ctx, n.ID, n.Description, 1, srcID)
		return Result{Output: "Remembered: " + n.Name, Data: n}, true, nil
	}

	// 4. "Update my information: <target> to <new>" / "Correct this memory: <target> to <new>"
	for _, pfx := range []string{"update my information:", "update memory:", "correct this memory:", "correct memory:", "update my information to ", "correct this memory to "} {
		if strings.HasPrefix(lower, pfx) {
			body := strings.TrimSpace(cleaned[len(pfx):])
			return e.handleMemoryCorrection(ctx, body, trimmed)
		}
	}
	if strings.HasPrefix(lower, "update my ") && strings.Contains(lower, " to ") {
		body := strings.TrimSpace(cleaned[len("update my "):])
		return e.handleMemoryCorrection(ctx, body, trimmed)
	}

	// 5. "Show everything connected to [my project] <name>"
	for _, pfx := range []string{
		"show everything connected to my project ",
		"show everything connected to project ",
		"show everything connected to ",
		"what is connected to my project ",
		"what is connected to ",
		"show connections for ",
	} {
		if strings.HasPrefix(lower, pfx) {
			target := strings.TrimSpace(cleaned[len(pfx):])
			return e.handleConnectedMemories(ctx, target)
		}
	}

	// 6. Forget / Delete memory
	for _, pfx := range []string{"forget this information:", "forget this:", "forget memory:", "delete memory:", "forget "} {
		if strings.HasPrefix(lower, pfx) {
			if lower == "forget that" || lower == "forget it" {
				return Result{Output: "Please specify which memory you want me to forget, or open the Memory Dashboard."}, true, nil
			}
			query := strings.TrimSpace(cleaned[len(pfx):])
			if query == "" {
				return Result{}, true, errors.New("specify which memory to forget")
			}
			graph, err := e.memoryGraph.Search(ctx, query, 20)
			if err != nil {
				return Result{}, true, err
			}
			if len(graph.Nodes) == 0 {
				return Result{Output: "No matching saved memory was found for \"" + query + "\".", Data: graph}, true, nil
			}
			// Prefer a unique case-insensitive exact name match so 1-hop graph neighbors
			// returned by hybrid Search do not block forgetting a specifically named memory.
			exact := []MemoryNode{}
			for _, n := range graph.Nodes {
				if strings.EqualFold(strings.TrimSpace(n.Name), query) {
					exact = append(exact, n)
				}
			}
			if len(exact) == 1 {
				if err := e.memoryGraph.DeleteNode(ctx, exact[0].ID); err != nil {
					return Result{}, true, err
				}
				return Result{Output: "The selected memory was removed: " + exact[0].Name, Data: exact[0]}, true, nil
			}
			if len(graph.Nodes) > 1 {
				var b strings.Builder
				fmt.Fprintf(&b, "I found %d matching memories. Specify the exact one or use the memory dashboard:\n", len(graph.Nodes))
				for _, n := range graph.Nodes {
					fmt.Fprintf(&b, "• %s (%s)\n", n.Name, n.Category)
				}
				return Result{Output: strings.TrimSpace(b.String()), Data: graph}, true, nil
			}
			if err := e.memoryGraph.DeleteNode(ctx, graph.Nodes[0].ID); err != nil {
				return Result{}, true, err
			}
			return Result{Output: "The selected memory was removed: " + graph.Nodes[0].Name, Data: graph.Nodes[0]}, true, nil
		}
	}

	// 7. Recall / list queries
	var query, categoryFilter, label string
	switch {
	case strings.Contains(lower, "what do you know about me"):
		query = ""
		label = "Saved knowledge about you"
	case strings.Contains(lower, "show my profile") || lower == "my profile":
		categoryFilter = "profile"
		query = "profile"
		label = "Profile memories"
	case strings.Contains(lower, "show my skills") || lower == "my skills":
		categoryFilter = "skill"
		query = "skill"
		label = "Skills"
	case strings.Contains(lower, "show my projects") || lower == "my projects":
		categoryFilter = "project"
		query = "project"
		label = "Projects"
	case strings.Contains(lower, "previous decisions") || strings.Contains(lower, "show my decisions"):
		categoryFilter = "decision"
		query = "decision"
		label = "Previous decisions"
	case strings.Contains(lower, "what did we discuss previously"):
		query = ""
		label = "Saved conversation knowledge"
	case strings.HasPrefix(lower, "what did we discuss about my project"):
		rest := strings.TrimSpace(cleaned[len("what did we discuss about my project"):])
		if rest == "" {
			query = "project"
		} else {
			query = rest
		}
		label = "Related project memories"
	case strings.HasPrefix(lower, "what did we discuss about "):
		query = strings.TrimSpace(cleaned[len("what did we discuss about "):])
		label = "Related project memories"
	default:
		return Result{}, false, nil
	}

	graph, err := e.memoryGraph.Search(ctx, query, 20)
	if err != nil {
		return Result{}, true, err
	}
	if categoryFilter != "" {
		filtered := make([]MemoryNode, 0, len(graph.Nodes))
		for _, n := range graph.Nodes {
			if strings.EqualFold(n.Category, categoryFilter) {
				filtered = append(filtered, n)
			}
		}
		if len(filtered) > 0 {
			graph.Nodes = filtered
		}
	}
	if len(graph.Nodes) == 0 {
		return Result{Output: "No matching saved memories were found."}, true, nil
	}
	var b strings.Builder
	b.WriteString(label + ":\n")
	for _, n := range graph.Nodes {
		suffix := ""
		if n.Outdated {
			suffix = " [outdated]"
		}
		fmt.Fprintf(&b, "• %s (%s)%s: %s\n", n.Name, n.Category, suffix, n.Description)
	}
	return Result{Output: strings.TrimSpace(b.String()), Data: graph}, true, nil
}

func (e *Engine) handleMemoryCorrection(ctx context.Context, body, rawInput string) (Result, bool, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return Result{Output: "Tell me which memory to update and the new value, e.g. \"Update my information: LISA to Go desktop assistant\"."}, true, nil
	}
	if isCredentialMemory(body) {
		return Result{}, true, errors.New("credentials and authentication secrets cannot be saved")
	}
	var target, replacement string
	lowerBody := strings.ToLower(body)
	if idx := strings.Index(lowerBody, " to "); idx > 0 {
		target = strings.TrimSpace(body[:idx])
		replacement = strings.TrimSpace(body[idx+len(" to "):])
	} else if idx := strings.Index(body, "->"); idx > 0 {
		target = strings.TrimSpace(body[:idx])
		replacement = strings.TrimSpace(body[idx+2:])
	} else {
		replacement = body
	}
	if replacement == "" {
		return Result{}, true, errors.New("specify the corrected memory value")
	}
	if sensitive, reason := detectSensitiveMemory(replacement, ""); sensitive {
		pendingNode := MemoryNode{
			Name:               truncateMemoryName(firstNonEmpty(target, replacement)),
			Description:        replacement,
			Category:           inferMemoryCategory(replacement),
			Confidence:         1,
			Importance:         0.75,
			Sensitive:          true,
			SourceConversation: truncateMemoryName(rawInput),
		}
		pending, err := e.memoryGraph.QueuePending(ctx, MemoryPendingItem{
			Kind:               "sensitive",
			Node:               &pendingNode,
			Reason:             "Updated value contains " + reason + "; approval required.",
			Sensitivity:        reason,
			SourceConversation: truncateMemoryName(rawInput),
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: fmt.Sprintf("This update contains sensitive data (%s). Queued for your approval (ID: %s).", reason, pending.ID), Data: pending}, true, nil
	}
	if target == "" {
		saved, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{
			Name:               truncateMemoryName(replacement),
			Description:        replacement,
			Category:           inferMemoryCategory(replacement),
			Confidence:         1,
			Importance:         0.75,
			SourceConversation: truncateMemoryName(rawInput),
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Updated memory: " + saved.Name, Data: saved}, true, nil
	}
	graph, err := e.memoryGraph.Search(ctx, target, 10)
	if err != nil {
		return Result{}, true, err
	}
	if len(graph.Nodes) == 0 {
		saved, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{
			Name:               truncateMemoryName(target),
			Description:        replacement,
			Category:           inferMemoryCategory(target + " " + replacement),
			Confidence:         1,
			Importance:         0.75,
			SourceConversation: truncateMemoryName(rawInput),
		})
		if err != nil {
			return Result{}, true, err
		}
		return Result{Output: "Created memory for update: " + saved.Name, Data: saved}, true, nil
	}
	existing := graph.Nodes[0]
	if len(graph.Nodes) > 1 && !strings.EqualFold(existing.Name, target) {
		var b strings.Builder
		b.WriteString("Multiple memories matched. Please specify the exact name or edit it in the Memory Dashboard:\n")
		for _, n := range graph.Nodes {
			fmt.Fprintf(&b, "• %s (%s)\n", n.Name, n.Category)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: graph}, true, nil
	}
	updated := existing
	updated.Description = replacement
	updated.Confidence = 1
	updated.SourceConversation = truncateMemoryName(rawInput)
	if updated.Properties == nil {
		updated.Properties = map[string]any{}
	}
	updated.Properties["corrected_from"] = existing.Description
	saved, err := e.memoryGraph.UpsertNode(ctx, updated)
	if err != nil {
		return Result{}, true, err
	}
	srcID := e.memoryGraph.recordSource(ctx, "explicit_correction", "user_prompt", truncateMemoryName(rawInput))
	e.memoryGraph.recordObservation(ctx, saved.ID, replacement, 1, srcID)
	return Result{Output: fmt.Sprintf("Updated %s (v%d). Previous version is saved in history.", saved.Name, saved.Version), Data: saved}, true, nil
}

func (e *Engine) handleConnectedMemories(ctx context.Context, target string) (Result, bool, error) {
	if target == "" {
		return Result{}, true, errors.New("specify a project or memory name")
	}
	found, err := e.memoryGraph.Search(ctx, target, 5)
	if err != nil {
		return Result{}, true, err
	}
	if len(found.Nodes) == 0 {
		return Result{Output: "No saved memory matched \"" + target + "\"."}, true, nil
	}
	root := found.Nodes[0]
	rel, err := e.memoryGraph.Related(ctx, root.ID, 2, 100)
	if err != nil {
		return Result{}, true, err
	}
	names := map[string]string{}
	var b strings.Builder
	fmt.Fprintf(&b, "Everything connected to %s (%d nodes, %d relationships):\n", root.Name, len(rel.Nodes), len(rel.Edges))
	for _, n := range rel.Nodes {
		names[n.ID] = n.Name
		fmt.Fprintf(&b, "• %s (%s): %s\n", n.Name, n.Category, n.Description)
	}
	for _, edge := range rel.Edges {
		fmt.Fprintf(&b, "  %s —%s→ %s\n", firstNonEmpty(names[edge.Source], edge.Source), edge.Relationship, firstNonEmpty(names[edge.Target], edge.Target))
	}
	return Result{Output: strings.TrimSpace(b.String()), Data: rel}, true, nil
}

func inferMemoryCategory(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "project") || strings.Contains(lower, "building") || strings.Contains(lower, "app"):
		return "project"
	case strings.Contains(lower, "skill") || strings.Contains(lower, "proficient") || strings.Contains(lower, "know "):
		return "skill"
	case strings.Contains(lower, "prefer") || strings.Contains(lower, "favorite") || strings.Contains(lower, "like "):
		return "preference"
	case strings.Contains(lower, "decided") || strings.Contains(lower, "decision"):
		return "decision"
	case strings.Contains(lower, "goal") || strings.Contains(lower, "plan to") || strings.Contains(lower, "want to"):
		return "goal"
	case strings.Contains(lower, "my name") || strings.Contains(lower, "i am a") || strings.Contains(lower, "i live in") || strings.Contains(lower, "i work"):
		return "profile"
	case strings.Contains(lower, "go") || strings.Contains(lower, "react") || strings.Contains(lower, "python") || strings.Contains(lower, "typescript"):
		return "technology"
	default:
		return "user_fact"
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
