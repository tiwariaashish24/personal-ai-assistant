package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MemoryRoutine struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	TriggerPattern   string    `json:"triggerPattern"`
	Actions          []string  `json:"actions"`
	Frequency        string    `json:"frequency"`
	Confidence       float64   `json:"confidence"`
	ObservationCount int       `json:"observationCount"`
	Confirmed        bool      `json:"confirmed"`
	Enabled          bool      `json:"enabled"`
	LastSeenAt       time.Time `json:"lastSeenAt"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

var routineSkipPrefix = regexp.MustCompile(`(?i)^(help|exit|quit|clear|status|what do you know|show my |remember |forget |update my |correct this |approve |reject |pending memory)`)
var routineSpaceRe = regexp.MustCompile(`\s+`)

func normalizeRoutinePattern(command string) string {
	trimmed := strings.TrimSpace(command)
	if len(trimmed) < 4 || len(trimmed) > 160 {
		return ""
	}
	if isCredentialMemory(trimmed) {
		return ""
	}
	if sensitive, _ := detectSensitiveMemory(trimmed, ""); sensitive {
		return ""
	}
	if routineSkipPrefix.MatchString(trimmed) {
		return ""
	}
	return strings.ToLower(routineSpaceRe.ReplaceAllString(trimmed, " "))
}

func routineFrequency(count int) string {
	switch {
	case count >= 15:
		return "daily"
	case count >= 5:
		return "frequent"
	case count >= 3:
		return "recurring"
	default:
		return "occasional"
	}
}

func routineConfidence(count int) float64 {
	return math.Round((1.0-1.0/(1.0+float64(count)*0.35))*1000) / 1000
}

// ObserveCommand records recurring non-sensitive desktop commands as candidate
// procedural routines. It NEVER executes routines automatically.
func (s *MemoryGraphStore) ObserveCommand(ctx context.Context, command string) error {
	if s == nil || s.db == nil {
		return nil
	}
	pattern := normalizeRoutinePattern(command)
	if pattern == "" {
		return nil
	}
	now := time.Now().UTC()
	var id string
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT id, observation_count FROM memory_routines WHERE trigger_pattern=?`, pattern).Scan(&id, &count)
	if errors.Is(err, sql.ErrNoRows) {
		actionsJSON, _ := json.Marshal([]string{strings.TrimSpace(command)})
		_, err = s.db.ExecContext(ctx, `INSERT INTO memory_routines(id,name,trigger_pattern,actions_json,frequency,confidence,observation_count,confirmed,enabled,last_seen_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			uuid.NewString(), truncateMemoryName(strings.TrimSpace(command)), pattern, string(actionsJSON), "occasional", routineConfidence(1), 1, 0, 1, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		return err
	}
	if err != nil {
		return err
	}
	next := count + 1
	_, err = s.db.ExecContext(ctx, `UPDATE memory_routines SET observation_count=?,frequency=?,confidence=?,last_seen_at=?,updated_at=? WHERE id=?`,
		next, routineFrequency(next), routineConfidence(next), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), id)
	return err
}

func (s *MemoryGraphStore) ListRoutines(ctx context.Context, confirmedOnly bool, minObservations int) ([]MemoryRoutine, error) {
	if s == nil || s.db == nil {
		return []MemoryRoutine{}, errors.New("memory graph is unavailable")
	}
	if minObservations < 1 {
		minObservations = 1
	}
	q := `SELECT id,name,trigger_pattern,actions_json,frequency,confidence,observation_count,confirmed,enabled,last_seen_at,created_at,updated_at FROM memory_routines WHERE observation_count>=? ORDER BY confirmed DESC, observation_count DESC, last_seen_at DESC LIMIT 100`
	if confirmedOnly {
		q = `SELECT id,name,trigger_pattern,actions_json,frequency,confidence,observation_count,confirmed,enabled,last_seen_at,created_at,updated_at FROM memory_routines WHERE confirmed=1 AND observation_count>=? ORDER BY observation_count DESC, last_seen_at DESC LIMIT 100`
	}
	rows, err := s.db.QueryContext(ctx, q, minObservations)
	if err != nil {
		return []MemoryRoutine{}, err
	}
	defer rows.Close()
	out := []MemoryRoutine{}
	for rows.Next() {
		var r MemoryRoutine
		var actionsJSON, lastSeen, cr, up string
		var confInt, enInt int
		if rows.Scan(&r.ID, &r.Name, &r.TriggerPattern, &actionsJSON, &r.Frequency, &r.Confidence, &r.ObservationCount, &confInt, &enInt, &lastSeen, &cr, &up) != nil {
			continue
		}
		_ = json.Unmarshal([]byte(actionsJSON), &r.Actions)
		r.Confirmed = confInt != 0
		r.Enabled = enInt != 0
		r.LastSeenAt, _ = time.Parse(time.RFC3339Nano, lastSeen)
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		r.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MemoryGraphStore) SetRoutineState(ctx context.Context, id string, confirmed, enabled bool) (MemoryRoutine, error) {
	if s == nil || s.db == nil {
		return MemoryRoutine{}, errors.New("memory graph is unavailable")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return MemoryRoutine{}, errors.New("routine id is required")
	}
	cVal, eVal := 0, 0
	if confirmed {
		cVal = 1
	}
	if enabled {
		eVal = 1
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE memory_routines SET confirmed=?,enabled=?,updated_at=? WHERE id=?`, cVal, eVal, now.Format(time.RFC3339Nano), id)
	if err != nil {
		return MemoryRoutine{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return MemoryRoutine{}, errors.New("routine not found")
	}
	all, err := s.ListRoutines(ctx, false, 1)
	if err != nil {
		return MemoryRoutine{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return MemoryRoutine{}, errors.New("routine not found")
}

func (s *MemoryGraphStore) DeleteRoutine(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return errors.New("memory graph is unavailable")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM memory_routines WHERE id=?`, strings.TrimSpace(id))
	return err
}
