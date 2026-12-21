package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"lisa/internal/reminders"
)

type ProactiveSettings struct {
	GlobalEnabled                bool   `json:"globalEnabled"`
	ConsolidationEnabled         bool   `json:"consolidationEnabled"`
	ConsolidationIntervalMinutes int    `json:"consolidationIntervalMinutes"`
	ProactiveEnabled             bool   `json:"proactiveEnabled"`
	BriefingEnabled              bool   `json:"briefingEnabled"`
	BriefingTime                 string `json:"briefingTime"`      // HH:MM
	BriefingFrequency            string `json:"briefingFrequency"` // daily | weekdays | weekly
	LastBriefingDate             string `json:"lastBriefingDate,omitempty"`
}

type MemorySuggestion struct {
	ID               string     `json:"id"`
	Fingerprint      string     `json:"fingerprint"`
	Kind             string     `json:"kind"`
	Title            string     `json:"title"`
	Reason           string     `json:"reason"`
	MemoryRefs       []string   `json:"memoryRefs"`
	Confidence       float64    `json:"confidence"`
	Priority         string     `json:"priority"` // low | normal | high
	SuggestedAction  string     `json:"suggestedAction"`
	RequiresApproval bool       `json:"requiresApproval"`
	Status           string     `json:"status"` // open | accepted | dismissed | snoozed | expired
	SnoozedUntil     *time.Time `json:"snoozedUntil,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	ExpiresAt        time.Time  `json:"expiresAt"`
	ResolvedAt       *time.Time `json:"resolvedAt,omitempty"`
}

type DailyBriefing struct {
	GeneratedAt       time.Time          `json:"generatedAt"`
	Summary           string             `json:"summary"`
	UpcomingReminders []reminders.Reminder `json:"upcomingReminders"`
	PendingTasks      []AgentTaskRecord  `json:"pendingTasks"`
	RecentEpisodes    []MemoryEpisode    `json:"recentEpisodes"`
	UnresolvedCount   int                `json:"unresolvedConflicts"`
	OpenSuggestions   []MemorySuggestion `json:"openSuggestions"`
	RecentUpdates     []MemoryNode       `json:"recentUpdates"`
}

func (s *MemoryGraphStore) GetProactiveSettings(ctx context.Context) ProactiveSettings {
	st := ProactiveSettings{
		GlobalEnabled:                true,
		ConsolidationEnabled:         true,
		ConsolidationIntervalMinutes: 30,
		ProactiveEnabled:             true,
		BriefingEnabled:              false, // Default OFF until explicit user consent
		BriefingTime:                 "09:00",
		BriefingFrequency:            "daily",
	}
	if s == nil || s.db == nil {
		return st
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM memory_proactive_settings`)
	if err != nil {
		return st
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		b := strings.EqualFold(v, "on") || strings.EqualFold(v, "true") || v == "1"
		switch k {
		case "global_enabled":
			st.GlobalEnabled = b
		case "consolidation_enabled":
			st.ConsolidationEnabled = b
		case "consolidation_interval_minutes":
			if n, e := strconv.Atoi(v); e == nil && n >= 5 && n <= 1440 {
				st.ConsolidationIntervalMinutes = n
			}
		case "proactive_enabled":
			st.ProactiveEnabled = b
		case "briefing_enabled":
			st.BriefingEnabled = b
		case "briefing_time":
			if len(v) == 5 && v[2] == ':' {
				st.BriefingTime = v
			}
		case "briefing_frequency":
			switch v {
			case "daily", "weekdays", "weekly":
				st.BriefingFrequency = v
			}
		case "last_briefing_date":
			st.LastBriefingDate = v
		}
	}
	return st
}

func (s *MemoryGraphStore) UpdateProactiveSettings(ctx context.Context, next ProactiveSettings) (ProactiveSettings, error) {
	if s == nil || s.db == nil {
		return ProactiveSettings{}, errors.New("memory graph is unavailable")
	}
	if next.ConsolidationIntervalMinutes < 5 {
		next.ConsolidationIntervalMinutes = 5
	}
	if next.ConsolidationIntervalMinutes > 1440 {
		next.ConsolidationIntervalMinutes = 1440
	}
	if len(next.BriefingTime) != 5 || next.BriefingTime[2] != ':' {
		next.BriefingTime = "09:00"
	}
	switch next.BriefingFrequency {
	case "daily", "weekdays", "weekly":
	default:
		next.BriefingFrequency = "daily"
	}
	boolStr := func(v bool) string {
		if v {
			return "on"
		}
		return "off"
	}
	pairs := [][2]string{
		{"global_enabled", boolStr(next.GlobalEnabled)},
		{"consolidation_enabled", boolStr(next.ConsolidationEnabled)},
		{"consolidation_interval_minutes", strconv.Itoa(next.ConsolidationIntervalMinutes)},
		{"proactive_enabled", boolStr(next.ProactiveEnabled)},
		{"briefing_enabled", boolStr(next.BriefingEnabled)},
		{"briefing_time", next.BriefingTime},
		{"briefing_frequency", next.BriefingFrequency},
	}
	for _, p := range pairs {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO memory_proactive_settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, p[0], p[1]); err != nil {
			return ProactiveSettings{}, err
		}
	}
	return s.GetProactiveSettings(ctx), nil
}

func (s *MemoryGraphStore) CreateSuggestion(ctx context.Context, sug MemorySuggestion) (MemorySuggestion, error) {
	if s == nil || s.db == nil {
		return MemorySuggestion{}, errors.New("memory graph is unavailable")
	}
	sug.Title = safeMemoryText(sug.Title, 200)
	sug.Reason = safeMemoryText(sug.Reason, 600)
	sug.SuggestedAction = safeMemoryText(sug.SuggestedAction, 400)
	if sug.Title == "" || sug.Reason == "" {
		return MemorySuggestion{}, errors.New("suggestion title and reason are required")
	}
	if isCredentialMemory(sug.Title + "\n" + sug.Reason + "\n" + sug.SuggestedAction) {
		return MemorySuggestion{}, errors.New("credentials cannot be stored in suggestions")
	}
	if sug.Fingerprint == "" {
		sug.Fingerprint = suggestionFingerprint(sug.Kind, sug.Title)
	}
	var existingID string
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM memory_suggestions WHERE fingerprint=?`, sug.Fingerprint).Scan(&existingID); err == nil && existingID != "" {
		// Prevent duplicate suggestion spam!
		sug.ID = existingID
		return sug, nil
	}
	if sug.ID == "" {
		sug.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if sug.CreatedAt.IsZero() {
		sug.CreatedAt = now
	}
	if sug.ExpiresAt.IsZero() {
		sug.ExpiresAt = now.Add(7 * 24 * time.Hour)
	}
	if sug.Priority == "" {
		sug.Priority = "normal"
	}
	if sug.Status == "" {
		sug.Status = "open"
	}
	if sug.MemoryRefs == nil {
		sug.MemoryRefs = []string{}
	}
	refsJSON, _ := json.Marshal(sug.MemoryRefs)
	reqApproval := 0
	if sug.RequiresApproval {
		reqApproval = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO memory_suggestions(id,fingerprint,kind,title,reason,memory_refs_json,confidence,priority,suggested_action,requires_approval,status,snoozed_until,created_at,expires_at,resolved_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sug.ID, sug.Fingerprint, sug.Kind, sug.Title, sug.Reason, string(refsJSON), sug.Confidence, sug.Priority, sug.SuggestedAction, reqApproval, sug.Status, "", sug.CreatedAt.Format(time.RFC3339Nano), sug.ExpiresAt.Format(time.RFC3339Nano), "")
	return sug, err
}

func (s *MemoryGraphStore) ExpireSuggestions(ctx context.Context) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `UPDATE memory_suggestions SET status='expired', resolved_at=? WHERE status IN ('open','snoozed') AND expires_at<=?`, now, now)
	if err != nil {
		return 0, err
	}
	// Wake up elapsed snoozed suggestions
	_, _ = s.db.ExecContext(ctx, `UPDATE memory_suggestions SET status='open', snoozed_until='' WHERE status='snoozed' AND snoozed_until<>'' AND snoozed_until<=?`, now)
	return res.RowsAffected()
}

func (s *MemoryGraphStore) ListSuggestions(ctx context.Context, activeOnly bool) ([]MemorySuggestion, error) {
	if s == nil || s.db == nil {
		return []MemorySuggestion{}, nil
	}
	_, _ = s.ExpireSuggestions(ctx)
	q := `SELECT id,fingerprint,kind,title,reason,memory_refs_json,confidence,priority,suggested_action,requires_approval,status,snoozed_until,created_at,expires_at,resolved_at FROM memory_suggestions ORDER BY created_at DESC LIMIT 50`
	if activeOnly {
		q = `SELECT id,fingerprint,kind,title,reason,memory_refs_json,confidence,priority,suggested_action,requires_approval,status,snoozed_until,created_at,expires_at,resolved_at FROM memory_suggestions WHERE status='open' ORDER BY CASE priority WHEN 'high' THEN 0 WHEN 'normal' THEN 1 ELSE 2 END, created_at DESC LIMIT 20`
	}
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return []MemorySuggestion{}, err
	}
	defer rows.Close()
	out := []MemorySuggestion{}
	for rows.Next() {
		var sg MemorySuggestion
		var refsJSON, snoozed, cr, exp, res string
		var reqInt int
		if rows.Scan(&sg.ID, &sg.Fingerprint, &sg.Kind, &sg.Title, &sg.Reason, &refsJSON, &sg.Confidence, &sg.Priority, &sg.SuggestedAction, &reqInt, &sg.Status, &snoozed, &cr, &exp, &res) != nil {
			continue
		}
		_ = json.Unmarshal([]byte(refsJSON), &sg.MemoryRefs)
		sg.RequiresApproval = reqInt != 0
		sg.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		sg.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		if snoozed != "" {
			if t, e := time.Parse(time.RFC3339Nano, snoozed); e == nil {
				sg.SnoozedUntil = &t
			}
		}
		if res != "" {
			if t, e := time.Parse(time.RFC3339Nano, res); e == nil {
				sg.ResolvedAt = &t
			}
		}
		out = append(out, sg)
	}
	return out, rows.Err()
}

func (s *MemoryGraphStore) ResolveSuggestion(ctx context.Context, id, action string, snoozeMinutes int) (MemorySuggestion, error) {
	if s == nil || s.db == nil {
		return MemorySuggestion{}, errors.New("memory graph is unavailable")
	}
	id = strings.TrimSpace(id)
	action = strings.ToLower(strings.TrimSpace(action))
	now := time.Now().UTC()
	var err error
	switch action {
	case "accept":
		_, err = s.db.ExecContext(ctx, `UPDATE memory_suggestions SET status='accepted', resolved_at=? WHERE id=?`, now.Format(time.RFC3339Nano), id)
	case "dismiss":
		_, err = s.db.ExecContext(ctx, `UPDATE memory_suggestions SET status='dismissed', resolved_at=? WHERE id=?`, now.Format(time.RFC3339Nano), id)
	case "snooze":
		if snoozeMinutes < 5 {
			snoozeMinutes = 60
		}
		if snoozeMinutes > 10080 {
			snoozeMinutes = 10080
		}
		until := now.Add(time.Duration(snoozeMinutes) * time.Minute).Format(time.RFC3339Nano)
		_, err = s.db.ExecContext(ctx, `UPDATE memory_suggestions SET status='snoozed', snoozed_until=? WHERE id=?`, until, id)
	default:
		return MemorySuggestion{}, errors.New("action must be accept, dismiss, or snooze")
	}
	if err != nil {
		return MemorySuggestion{}, err
	}
	all, _ := s.ListSuggestions(ctx, false)
	for _, sg := range all {
		if sg.ID == id {
			return sg, nil
		}
	}
	return MemorySuggestion{}, errors.New("suggestion not found")
}

// GenerateProactiveSuggestions produces bounded, deduplicated context-aware suggestions
// without executing any external action or calling any LLM.
func (e *Engine) GenerateProactiveSuggestions(ctx context.Context) ([]MemorySuggestion, error) {
	if e == nil || e.memoryGraph == nil {
		return []MemorySuggestion{}, nil
	}
	settings := e.memoryGraph.GetProactiveSettings(ctx)
	if !settings.GlobalEnabled || !settings.ProactiveEnabled {
		return []MemorySuggestion{}, nil
	}
	_, _ = e.memoryGraph.ExpireSuggestions(ctx)
	now := time.Now().UTC()

	// 1. Open conflicts / unresolved decisions
	conflicts, _ := e.memoryGraph.ListConflicts(ctx, true)
	for _, c := range conflicts {
		_, _ = e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
			Fingerprint:      suggestionFingerprint("conflict", c.ID),
			Kind:             "unresolved_conflict",
			Title:            "Resolve conflicting memory",
			Reason:           c.Reason,
			MemoryRefs:       []string{c.NodeID},
			Confidence:       0.9,
			Priority:         "high",
			SuggestedAction:  "Open Approvals tab to keep existing, replace, or merge.",
			RequiresApproval: true,
			ExpiresAt:        now.Add(7 * 24 * time.Hour),
		})
	}

	// 2. Upcoming reminders within 24 hours
	if e.reminders != nil {
		if pending, err := e.reminders.Pending(); err == nil {
			for _, rem := range pending {
				if time.Until(rem.DueAt) <= 24*time.Hour && time.Until(rem.DueAt) > -time.Hour {
					_, _ = e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
						Fingerprint:      suggestionFingerprint("reminder", rem.ID),
						Kind:             "upcoming_reminder",
						Title:            "Upcoming reminder: " + truncateMemoryName(rem.Message),
						Reason:           "Scheduled reminder is due at " + rem.DueAt.Local().Format("15:04 Jan 2"),
						MemoryRefs:       []string{},
						Confidence:       1.0,
						Priority:         "high",
						SuggestedAction:  "Review reminder before " + rem.DueAt.Local().Format("15:04"),
						RequiresApproval: false,
						ExpiresAt:        rem.DueAt.Add(time.Hour),
					})
				}
			}
		}
	}

	// 3. Pending approvals / tasks
	if pendingMem, _ := e.memoryGraph.ListPending(ctx); len(pendingMem) > 0 {
		_, _ = e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
			Fingerprint:      suggestionFingerprint("pending_mem_batch", strconv.Itoa(len(pendingMem))),
			Kind:             "pending_approval",
			Title:            fmt.Sprintf("%d sensitive memories waiting for review", len(pendingMem)),
			Reason:           "Sensitive facts are never saved automatically without your approval.",
			MemoryRefs:       []string{},
			Confidence:       1.0,
			Priority:         "normal",
			SuggestedAction:  "Open Approvals tab to approve or reject.",
			RequiresApproval: true,
			ExpiresAt:        now.Add(7 * 24 * time.Hour),
		})
	}

	// 4. Recurring unconfirmed routines (suggestion to confirm, NEVER auto-run)
	if routines, _ := e.memoryGraph.ListRoutines(ctx, false, 3); len(routines) > 0 {
		for _, r := range routines {
			if r.Confirmed || !r.Enabled {
				continue
			}
			_, _ = e.memoryGraph.CreateSuggestion(ctx, MemorySuggestion{
				Fingerprint:      suggestionFingerprint("routine", r.ID),
				Kind:             "routine_suggestion",
				Title:            "Confirm recurring routine: " + truncateMemoryName(r.Name),
				Reason:           fmt.Sprintf("Observed %d times (%s pattern). Confirm if you want LISA to surface it in briefings.", r.ObservationCount, r.Frequency),
				MemoryRefs:       []string{},
				Confidence:       r.Confidence,
				Priority:         "low",
				SuggestedAction:  "Confirm routine in the Routines tab (never auto-executes).",
				RequiresApproval: true,
				ExpiresAt:        now.Add(14 * 24 * time.Hour),
			})
		}
	}

	return e.memoryGraph.ListSuggestions(ctx, true)
}

func (e *Engine) GenerateDailyBriefing(ctx context.Context) (DailyBriefing, error) {
	now := time.Now().UTC()
	b := DailyBriefing{
		GeneratedAt:       now,
		UpcomingReminders: []reminders.Reminder{},
		PendingTasks:      []AgentTaskRecord{},
		RecentEpisodes:    []MemoryEpisode{},
		OpenSuggestions:   []MemorySuggestion{},
		RecentUpdates:     []MemoryNode{},
	}
	if e == nil || e.memoryGraph == nil {
		return b, errors.New("memory graph is unavailable")
	}
	if e.reminders != nil {
		if pending, err := e.reminders.Pending(); err == nil {
			for _, rem := range pending {
				if time.Until(rem.DueAt) <= 48*time.Hour {
					b.UpcomingReminders = append(b.UpcomingReminders, rem)
				}
			}
		}
	}
	if e.agentTasks != nil {
		if tasks, err := e.agentTasks.ListTasks(20); err == nil {
			for _, t := range tasks {
				if t.Status == TaskQueued || t.Status == TaskRunning || t.Status == TaskAwaitingApproval {
					b.PendingTasks = append(b.PendingTasks, t)
				}
			}
		}
	}
	b.RecentEpisodes, _ = e.memoryGraph.ListEpisodes(ctx, "all", "", now.AddDate(0, 0, -7), time.Time{}, 10)
	if conflicts, err := e.memoryGraph.ListConflicts(ctx, true); err == nil {
		b.UnresolvedCount = len(conflicts)
	}
	b.OpenSuggestions, _ = e.memoryGraph.ListSuggestions(ctx, true)
	if dash, err := e.memoryGraph.DashboardSnapshot(ctx, "", 50); err == nil {
		if len(dash.RecentUpdates) > 5 {
			b.RecentUpdates = dash.RecentUpdates[:5]
		} else {
			b.RecentUpdates = dash.RecentUpdates
		}
	}
	b.Summary = fmt.Sprintf(
		"Daily briefing: %d upcoming reminders, %d pending tasks, %d recent episodes, %d unresolved conflicts, %d suggestions.",
		len(b.UpcomingReminders), len(b.PendingTasks), len(b.RecentEpisodes), b.UnresolvedCount, len(b.OpenSuggestions),
	)
	return b, nil
}

// StartProactiveWorker starts a single cancellable, resource-aware background goroutine.
// It never loads Ollama models or makes LLM calls.
func (e *Engine) StartProactiveWorker(ctx context.Context) {
	if e == nil || e.memoryGraph == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		var lastConsolidation time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				st := e.memoryGraph.GetProactiveSettings(ctx)
				if !st.GlobalEnabled {
					continue
				}
				interval := time.Duration(st.ConsolidationIntervalMinutes) * time.Minute
				if interval < 5*time.Minute {
					interval = 30 * time.Minute
				}
				if st.ConsolidationEnabled && time.Since(lastConsolidation) >= interval {
					runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
					if _, err := e.memoryGraph.RunConsolidation(runCtx); err != nil {
						slog.Debug("memory consolidation skipped", "error", err)
					}
					cancel()
					lastConsolidation = time.Now()
				}
				if st.ProactiveEnabled {
					sugCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
					_, _ = e.GenerateProactiveSuggestions(sugCtx)
					cancel()
				}
			}
		}
	}()
}
