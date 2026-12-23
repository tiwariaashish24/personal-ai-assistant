package engine

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func isMemoryRecallQuestion(raw, lower string) bool {
	if strings.HasSuffix(strings.TrimSpace(raw), "?") {
		return true
	}
	for _, pfx := range []string{"what ", "what's ", "where ", "which ", "who ", "when ", "show ", "tell ", "give ", "list ", "mera ", "meri ", "mere ", "kya ", "kaun ", "kis ", "agla ", "aakhiri ", "kahan "} {
		if strings.HasPrefix(lower, pfx) {
			return true
		}
	}
	// Exact bare phrases like "my education", "my background", "active task on Nebula"
	return !strings.Contains(lower, " is ") && !strings.Contains(lower, ":") && !strings.Contains(lower, "=")
}

func (e *Engine) executeMemoryPhase51Intent(ctx context.Context, cleaned, lower string) (Result, bool, error) {
	if e == nil || e.memoryOrchestrator == nil || e.memoryGraph == nil {
		return Result{}, false, nil
	}
	o := e.memoryOrchestrator

	// Temporary / non-persistent conversation mode
	switch lower {
	case "start a temporary conversation", "start temporary conversation", "temporary conversation", "do not remember this conversation", "don't remember this conversation", "go off the record":
		o.SetTemporaryMode(true)
		return Result{
			Output: "Temporary conversation started. Nothing from this session will be saved to memory, summaries, or episodes until you say \"end temporary conversation\".",
			Data:   map[string]any{"temporaryMode": true},
		}, true, nil
	case "end temporary conversation", "stop temporary conversation", "resume remembering", "normal conversation":
		o.SetTemporaryMode(false)
		return Result{
			Output: "Temporary conversation ended. Normal persistent memory rules are active again.",
			Data:   map[string]any{"temporaryMode": false},
		}, true, nil
	}

	// "Remember this permanently: <fact>"
	for _, pfx := range []string{"remember this permanently:", "remember permanently:", "permanently remember:"} {
		if strings.HasPrefix(lower, pfx) {
			fact := strings.TrimSpace(cleaned[len(pfx):])
			if fact == "" {
				return Result{}, true, fmt.Errorf("specify what to remember permanently")
			}
			if isCredentialMemory(fact) {
				return Result{}, true, fmt.Errorf("credentials and authentication secrets cannot be saved")
			}
			if sensitive, reason := detectSensitiveMemory(fact, "user_fact"); sensitive {
				n := MemoryNode{Name: truncateMemoryName(fact), Category: "user_fact", Description: fact, Confidence: 1, Importance: 0.95, Sensitive: true}
				p, err := e.memoryGraph.QueuePending(ctx, MemoryPendingItem{Kind: "sensitive", Node: &n, Reason: "Requires explicit approval: detected " + reason, Sensitivity: reason, SourceConversation: fact})
				if err != nil {
					return Result{}, true, err
				}
				return Result{Output: fmt.Sprintf("This looks sensitive (%s). Queued for your approval (ID: %s).", reason, p.ID), Data: p}, true, nil
			}
			n, err := e.memoryGraph.UpsertNode(ctx, MemoryNode{
				Name:               truncateMemoryName(fact),
				Category:           "user_fact",
				Description:        fact,
				Confidence:         1,
				Importance:         0.95,
				SourceConversation: fact,
				Properties:         map[string]any{"permanent": true, "verified": true},
			})
			if err != nil {
				return Result{}, true, err
			}
			return Result{Output: "Remembered permanently: " + n.Name, Data: n}, true, nil
		}
	}

	// "What is my name?" / "who am i" / "mera naam kya hai"
	if lower == "what is my name" || lower == "what's my name" || lower == "who am i" || lower == "tell me my name" ||
		strings.Contains(lower, "mera naam") || strings.Contains(lower, "main kaun hoon") ||
		(strings.Contains(lower, "my name") && strings.Contains(lower, "what")) {
		p, _ := o.GetProfile(ctx)
		name := p.PreferredName
		if name == "" {
			name = p.FullName
		}
		if name == "" {
			if n, err := e.memoryGraph.FindNode(ctx, "profile", "User Name"); err == nil && n.Description != "" {
				return Result{Output: n.Description, Data: n}, true, nil
			}
			return Result{Output: "You haven't told me your name yet."}, true, nil
		}
		return Result{Output: fmt.Sprintf("Your name is %s.", name), Data: p}, true, nil
	}

	// Deterministic education, background & interests recall (English / Hindi / Hinglish)
	if isMemoryRecallQuestion(cleaned, lower) {
		if strings.Contains(lower, "my education") || strings.Contains(lower, "where did i study") || strings.Contains(lower, "meri education") || strings.Contains(lower, "meri padhai") {
			p, _ := o.GetProfile(ctx)
			if p.Education == "" {
				return Result{Output: "You haven't saved your education details yet."}, true, nil
			}
			return Result{Output: "Your education: " + p.Education, Data: p}, true, nil
		}
		if strings.Contains(lower, "my background") || strings.Contains(lower, "mera background") {
			p, _ := o.GetProfile(ctx)
			if p.Background == "" {
				return Result{Output: "You haven't saved your background yet."}, true, nil
			}
			return Result{Output: "Your background: " + p.Background, Data: p}, true, nil
		}
		if strings.Contains(lower, "my interests") || strings.Contains(lower, "mere interests") {
			p, _ := o.GetProfile(ctx)
			if p.Interests == "" {
				return Result{Output: "You haven't saved your interests yet."}, true, nil
			}
			return Result{Output: "Your interests: " + p.Interests, Data: p}, true, nil
		}
	}

	// Exact deterministic project checkpoint field recall (prevents LLM confusing activeTask / lastCompletedTask / nextAction!)
	if isMemoryRecallQuestion(cleaned, lower) && (strings.Contains(lower, "active task") || strings.Contains(lower, "last completed task") || strings.Contains(lower, "next action") || strings.Contains(lower, "next step") || strings.Contains(lower, "agla step") || strings.Contains(lower, "aakhiri kaam")) {
		cps, _ := o.ListProjectCheckpoints(ctx)
		if len(cps) > 0 {
			var chosen *ProjectCheckpoint
			for i := range cps {
				if strings.Contains(lower, strings.ToLower(cps[i].ProjectName)) {
					chosen = &cps[i]
					break
				}
			}
			if chosen == nil && o.ActiveProject() != "" {
				for i := range cps {
					if strings.EqualFold(cps[i].ProjectName, o.ActiveProject()) {
						chosen = &cps[i]
						break
					}
				}
			}
			if chosen == nil {
				chosen = &cps[0]
			}
			o.SetActiveProject(chosen.ProjectName)
			switch {
			case strings.Contains(lower, "last completed") || strings.Contains(lower, "aakhiri kaam"):
				return Result{Output: fmt.Sprintf("Last completed task on %s: %s.", chosen.ProjectName, chosen.LastCompletedTask), Data: chosen}, true, nil
			case strings.Contains(lower, "next action") || strings.Contains(lower, "next step") || strings.Contains(lower, "agla step"):
				return Result{Output: fmt.Sprintf("Next action on %s: %s.", chosen.ProjectName, chosen.NextAction), Data: chosen}, true, nil
			default:
				return Result{Output: fmt.Sprintf("Active task on %s: %s.", chosen.ProjectName, chosen.ActiveTask), Data: chosen}, true, nil
			}
		}
	}

	// Personalized startup greeting
	if lower == "startup greeting" || lower == "greet me" {
		g := o.GetStartupGreeting(ctx)
		if g == "" {
			return Result{Output: "Hello! How can I help you today?"}, true, nil
		}
		return Result{Output: g}, true, nil
	}

	// "Do you remember me?" / Hindi/Hinglish equivalent
	if lower == "do you remember me" || strings.Contains(lower, "kya tum mujhe yaad") {
		p, _ := o.GetProfile(ctx)
		g, _ := e.memoryGraph.Graph(ctx, "", 5)
		cps, _ := o.ListProjectCheckpoints(ctx)
		if p.FullName == "" && p.PreferredName == "" && len(g.Nodes) == 0 && len(cps) == 0 {
			return Result{Output: "Yes, I have persistent local memory across sessions, though I don't have details saved about you yet. Tell me your name or project anytime."}, true, nil
		}
		var parts []string
		if p.PreferredName != "" {
			parts = append(parts, "your name is "+p.PreferredName)
		} else if p.FullName != "" {
			parts = append(parts, "your name is "+p.FullName)
		}
		if len(cps) > 0 {
			parts = append(parts, fmt.Sprintf("your last project was %s", cps[0].ProjectName))
		}
		if len(g.Nodes) > 0 {
			parts = append(parts, fmt.Sprintf("I have %d memories saved locally", len(g.Nodes)))
		}
		return Result{Output: "Yes, I remember you: " + strings.Join(parts, ", ") + ".", Data: p}, true, nil
	}

	// "What was my last work?" / "Where did we leave off?" / "Continue my previous work"
	if strings.Contains(lower, "last work") || strings.Contains(lower, "where did we leave off") || strings.Contains(lower, "continue my previous work") || strings.Contains(lower, "pichla kaam") || strings.Contains(lower, "kahan chhoda tha") || strings.Contains(lower, "continue previous work") {
		if cp, summary, err := o.ContinuePreviousWork(ctx, ""); err == nil {
			return Result{Output: summary, Data: cp}, true, nil
		}
		sums, _ := o.ListConversationSummaries(ctx, 1)
		if len(sums) > 0 {
			return Result{Output: fmt.Sprintf("From your last session (%s): %s", sums[0].UpdatedAt.Local().Format("Jan 2 15:04"), sums[0].Summary), Data: sums[0]}, true, nil
		}
		return Result{Output: "No previous project checkpoint or session summary is saved yet."}, true, nil
	}

	// "Show my current projects" / "mere projects"
	if lower == "show my current projects" || strings.Contains(lower, "mere projects") || lower == "current projects" {
		cps, _ := o.ListProjectCheckpoints(ctx)
		g, _ := e.memoryGraph.Graph(ctx, "", 100)
		var b strings.Builder
		b.WriteString("Your projects:\n")
		count := 0
		for _, cp := range cps {
			count++
			fmt.Fprintf(&b, "• %s (phase: %s, active: %s)\n", cp.ProjectName, cp.CurrentPhase, cp.ActiveTask)
		}
		for _, n := range g.Nodes {
			if strings.EqualFold(n.Category, "project") {
				count++
				fmt.Fprintf(&b, "• %s: %s\n", n.Name, n.Description)
			}
		}
		if count == 0 {
			return Result{Output: "No projects are saved yet."}, true, nil
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: cps}, true, nil
	}

	// "What do you remember about this project?"
	if strings.Contains(lower, "remember about this project") || strings.Contains(lower, "about this project") {
		ap := o.ActiveProject()
		cps, _ := o.ListProjectCheckpoints(ctx)
		if ap == "" && len(cps) > 0 {
			ap = cps[0].ProjectName
		}
		if ap == "" {
			return Result{Output: "No active project is selected yet."}, true, nil
		}
		if cp, err := o.GetProjectCheckpoint(ctx, ap); err == nil {
			return Result{
				Output: fmt.Sprintf("Project %s — %s. Stack: %s. Phase: %s. Active: %s. Next: %s.", cp.ProjectName, cp.Description, cp.TechStack, cp.CurrentPhase, cp.ActiveTask, cp.NextAction),
				Data:   cp,
			}, true, nil
		}
	}

	// "What am I currently learning?"
	if strings.Contains(lower, "currently learning") || strings.Contains(lower, "what am i learning") {
		g, _ := e.memoryGraph.Graph(ctx, "", 200)
		items := []string{}
		for _, n := range g.Nodes {
			if strings.EqualFold(n.Category, "learning") {
				items = append(items, "• "+n.Name+": "+n.Description)
			}
		}
		if len(items) == 0 {
			return Result{Output: "No learning topics are saved yet."}, true, nil
		}
		return Result{Output: "Currently learning:\n" + strings.Join(items, "\n")}, true, nil
	}

	// "What are my goals?"
	if strings.Contains(lower, "my goals") || lower == "what are my goals" {
		g, _ := e.memoryGraph.Graph(ctx, "", 200)
		items := []string{}
		for _, n := range g.Nodes {
			if strings.EqualFold(n.Category, "goal") {
				items = append(items, "• "+n.Name+": "+n.Description)
			}
		}
		if len(items) == 0 {
			return Result{Output: "No goals are saved yet."}, true, nil
		}
		return Result{Output: "Your goals:\n" + strings.Join(items, "\n")}, true, nil
	}

	// "What are my pending tasks?"
	if strings.Contains(lower, "pending tasks") {
		var items []string
		if cps, err := o.ListProjectCheckpoints(ctx); err == nil {
			for _, cp := range cps {
				for _, t := range cp.PendingTasks {
					items = append(items, fmt.Sprintf("• [%s] %s", cp.ProjectName, t))
				}
			}
		}
		if e.agentTasks != nil {
			if tasks, err := e.agentTasks.ListTasks(20); err == nil {
				for _, t := range tasks {
					if t.Status == TaskQueued || t.Status == TaskRunning || t.Status == TaskAwaitingApproval {
						items = append(items, fmt.Sprintf("• [agent] %s (%s)", t.Summary, t.Status))
					}
				}
			}
		}
		if len(items) == 0 {
			return Result{Output: "You have no pending tasks recorded."}, true, nil
		}
		return Result{Output: "Pending tasks:\n" + strings.Join(items, "\n")}, true, nil
	}

	// "What are my preferences?"
	if strings.Contains(lower, "my preferences") {
		p, _ := o.GetProfile(ctx)
		g, _ := e.memoryGraph.Graph(ctx, "", 200)
		var b strings.Builder
		fmt.Fprintf(&b, "Preferences: language=%s, response length=%s, expertise=%s, OS=%s, style=%s.\n",
			p.PreferredLanguage, p.ResponseLength, p.ExpertiseLevel, p.OperatingSystem, p.CommunicationStyle)
		for _, n := range g.Nodes {
			if strings.EqualFold(n.Category, "preference") {
				fmt.Fprintf(&b, "• %s: %s\n", n.Name, n.Description)
			}
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: p}, true, nil
	}

	// "What decisions did we make?"
	if strings.Contains(lower, "what decisions did we make") || lower == "our decisions" {
		g, _ := e.memoryGraph.Graph(ctx, "", 200)
		eps, _ := e.memoryGraph.ListEpisodes(ctx, "decision", "", time.Time{}, time.Time{}, 20)
		var b strings.Builder
		b.WriteString("Saved decisions:\n")
		count := 0
		for _, n := range g.Nodes {
			if strings.EqualFold(n.Category, "decision") {
				count++
				fmt.Fprintf(&b, "• %s: %s\n", n.Name, n.Description)
			}
		}
		for _, ep := range eps {
			count++
			fmt.Fprintf(&b, "• [episode %s] %s\n", ep.OccurredAt.Local().Format("Jan 2"), ep.Title)
		}
		if count == 0 {
			return Result{Output: "No decisions are saved yet."}, true, nil
		}
		return Result{Output: strings.TrimSpace(b.String())}, true, nil
	}

	// "When did I tell you that?" / "When did I tell you about <topic>?"
	if strings.HasPrefix(lower, "when did i tell you") {
		topic := strings.TrimSpace(strings.TrimPrefix(lower, "when did i tell you about"))
		if topic == lower || topic == "that" || topic == "" {
			// Most recently updated memory
			dash, _ := e.memoryGraph.DashboardSnapshot(ctx, "", 5)
			if len(dash.RecentUpdates) > 0 {
				n := dash.RecentUpdates[0]
				return Result{Output: fmt.Sprintf("Most recently saved: %s (%s) on %s.", n.Name, n.Category, n.UpdatedAt.Local().Format("Jan 2, 2006 15:04")), Data: n}, true, nil
			}
			return Result{Output: "No saved memories found."}, true, nil
		}
		g, _ := e.memoryGraph.Search(ctx, topic, 3)
		if len(g.Nodes) > 0 {
			n := g.Nodes[0]
			return Result{Output: fmt.Sprintf("You told me about %s on %s (source: %s).", n.Name, n.CreatedAt.Local().Format("Jan 2, 2006 15:04"), n.SourceConversation), Data: n}, true, nil
		}
		return Result{Output: fmt.Sprintf("I couldn't find when you mentioned %q.", topic)}, true, nil
	}

	return Result{}, false, nil
}
