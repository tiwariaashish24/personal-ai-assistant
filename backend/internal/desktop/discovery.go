package desktop

import (
	"context"
	"strings"
	"sync"
	"time"

	"lisa/internal/logx"
	"lisa/internal/permissions"
)

const discoveryCacheTTL = 10 * time.Minute

type AppEntry struct {
	Name           string `json:"name"`
	NormalizedName string `json:"normalizedName"`
	Source         string `json:"source"`
	ExecPath       string `json:"execPath,omitempty"`
	AppID          string `json:"appId,omitempty"`
	Arguments      string `json:"arguments,omitempty"`
	ProcessName    string `json:"processName,omitempty"`
}

// DiscoveryIndex discovers, caches, and fuzzy-matches Windows applications
// across Registry, Start Menu shortcuts, Microsoft Store / StartApps, and
// running processes.
type DiscoveryIndex struct {
	mu          sync.RWMutex
	apps        []AppEntry
	lastRefresh time.Time
	client      *Client
	store       *permissions.Store
}

var spokenAppAliases = map[string][]string{
	"vscode":         {"visual studio code", "code", "vs code"},
	"vs code":        {"visual studio code", "code", "vscode"},
	"code":           {"visual studio code", "vscode"},
	"visual studio":  {"visual studio code", "visual studio"},
	"word":           {"microsoft word", "word", "winword"},
	"excel":          {"microsoft excel", "excel"},
	"powerpoint":     {"microsoft powerpoint", "powerpoint", "powerpnt"},
	"outlook":        {"microsoft outlook", "outlook"},
	"chrome":         {"google chrome", "chrome"},
	"edge":           {"microsoft edge", "msedge", "edge"},
	"brave":          {"brave", "brave browser"},
	"firefox":        {"mozilla firefox", "firefox"},
	"whatsapp":       {"whatsapp", "whatsapp desktop"},
	"telegram":       {"telegram desktop", "telegram"},
	"notepad":        {"notepad"},
	"calculator":     {"calculator", "calc"},
	"explorer":       {"file explorer", "windows explorer", "explorer"},
	"file explorer":  {"file explorer", "explorer"},
	"task manager":   {"task manager", "taskmgr"},
	"taskmanager":    {"task manager", "taskmgr"},
	"terminal":       {"windows terminal", "terminal", "powershell", "wt"},
	"powershell":     {"windows powershell", "powershell", "terminal"},
	"cmd":            {"command prompt", "cmd"},
	"command prompt": {"command prompt", "cmd"},
	"settings":       {"settings", "windows settings"},
	"paint":          {"paint", "mspaint"},
	"snipping tool":  {"snipping tool", "snip & sketch"},
	"snippingtool":   {"snipping tool", "snip & sketch"},
	"spotify":        {"spotify"},
	"discord":        {"discord"},
	"vlc":            {"vlc media player", "vlc"},
	"obs":            {"obs studio", "obs64", "obs"},
	"postman":        {"postman"},
	"slack":          {"slack"},
	"zoom":           {"zoom", "zoom workplace"},
	"teams":          {"microsoft teams", "teams"},
	"onedrive":       {"onedrive", "microsoft onedrive"},
	"photos":         {"microsoft photos", "photos"},
	"camera":         {"camera"},
	"clock":          {"clock", "alarms & clock"},
	"store":          {"microsoft store"},
}

func NewDiscoveryIndex(client *Client, store *permissions.Store) *DiscoveryIndex {
	idx := &DiscoveryIndex{
		client: client,
		store:  store,
	}
	idx.loadFromStore()
	return idx
}

func (d *DiscoveryIndex) loadFromStore() {
	if d.store == nil {
		return
	}
	cached, err := d.store.LoadAppCache()
	if err != nil || len(cached) == 0 {
		return
	}
	entries := make([]AppEntry, 0, len(cached))
	var newest time.Time
	for _, c := range cached {
		entries = append(entries, AppEntry{
			Name:           c.Name,
			NormalizedName: c.NormalizedName,
			Source:         c.Source,
			ExecPath:       c.ExecPath,
			AppID:          c.AppID,
			Arguments:      c.Arguments,
			ProcessName:    c.ProcessName,
		})
		if c.UpdatedAt.After(newest) {
			newest = c.UpdatedAt
		}
	}
	d.mu.Lock()
	d.apps = entries
	if !newest.IsZero() {
		d.lastRefresh = newest
	}
	d.mu.Unlock()
}

// Seed populates the index in memory (used by tests and fallback discovery).
func (d *DiscoveryIndex) Seed(entries []AppEntry) {
	d.mu.Lock()
	defer d.mu.Unlock()
	copied := make([]AppEntry, len(entries))
	for i, e := range entries {
		if e.NormalizedName == "" {
			e.NormalizedName = strings.ToLower(strings.TrimSpace(e.Name))
		}
		copied[i] = e
	}
	d.apps = copied
	d.lastRefresh = time.Now()
}

// Refresh discovers installed applications from Windows Registry, Start Menu,
// MS Store, and running processes and updates both memory and SQLite caches.
func (d *DiscoveryIndex) Refresh(ctx context.Context) ([]AppEntry, error) {
	if d.client == nil || !d.client.Available() {
		d.mu.RLock()
		defer d.mu.RUnlock()
		return append([]AppEntry(nil), d.apps...), nil
	}
	entries, err := d.client.DiscoverApps(ctx)
	if err != nil {
		return nil, err
	}
	logx.Info("[APP] application discovery completed; count=%d", len(entries))
	d.Seed(entries)
	if d.store != nil && len(entries) > 0 {
		cached := make([]permissions.CachedApp, 0, len(entries))
		for _, e := range entries {
			cached = append(cached, permissions.CachedApp{
				Name:           e.Name,
				NormalizedName: e.NormalizedName,
				Source:         e.Source,
				ExecPath:       e.ExecPath,
				AppID:          e.AppID,
				Arguments:      e.Arguments,
				ProcessName:    e.ProcessName,
			})
		}
		_ = d.store.SaveAppCache(cached)
	}
	return entries, nil
}

// Apps returns cached apps, triggering a refresh if the cache is empty or stale.
func (d *DiscoveryIndex) Apps(ctx context.Context) []AppEntry {
	d.mu.RLock()
	needRefresh := len(d.apps) == 0 || time.Since(d.lastRefresh) > discoveryCacheTTL
	snapshot := append([]AppEntry(nil), d.apps...)
	d.mu.RUnlock()

	if needRefresh && d.client != nil && d.client.Available() {
		if refreshed, err := d.Refresh(ctx); err == nil && len(refreshed) > 0 {
			return refreshed
		}
	}
	return snapshot
}

// FindCachedApp matches against currently cached apps without triggering an external refresh.
func (d *DiscoveryIndex) FindCachedApp(query string) (AppEntry, bool) {
	d.mu.RLock()
	apps := append([]AppEntry(nil), d.apps...)
	d.mu.RUnlock()
	return findAppInSlice(apps, query)
}

// FindApp matches a spoken or typed application name against discovered apps.
func (d *DiscoveryIndex) FindApp(ctx context.Context, query string) (AppEntry, bool) {
	apps := d.Apps(ctx)
	return findAppInSlice(apps, query)
}

func findAppInSlice(apps []AppEntry, query string) (AppEntry, bool) {
	q := normalizeAppToken(query)
	if q == "" || len(apps) == 0 {
		return AppEntry{}, false
	}

	candidates := []string{q}
	if aliases, ok := spokenAppAliases[q]; ok {
		candidates = append(candidates, aliases...)
	}

	bestScore := 0
	var best AppEntry
	for _, app := range apps {
		norm := normalizeAppToken(app.Name)
		proc := normalizeAppToken(app.ProcessName)
		for idx, cand := range candidates {
			aliasBonus := 0
			if idx == 0 {
				aliasBonus = 5
			}
			score := scoreAppMatch(cand, norm, proc)
			if score > 0 {
				score += aliasBonus
				if app.ExecPath != "" {
					score += 4
				} else if app.AppID != "" {
					score += 2
				}
			}
			if score > bestScore {
				bestScore = score
				best = app
			}
		}
	}
	return best, bestScore >= 60
}

func normalizeAppToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".exe")
	return strings.Join(strings.Fields(s), " ")
}

func scoreAppMatch(query, appName, procName string) int {
	if query == "" {
		return 0
	}
	if appName == query || (procName != "" && procName == query) {
		return 100
	}
	if strings.HasPrefix(appName, query+" ") || strings.HasPrefix(appName, query) {
		return 90
	}
	if procName != "" && strings.HasPrefix(procName, query) {
		return 85
	}
	if strings.Contains(appName, query) {
		return 75
	}
	qTokens := strings.Fields(query)
	aTokens := strings.Fields(appName)
	if len(qTokens) > 0 && len(aTokens) > 0 {
		matches := 0
		for _, qt := range qTokens {
			for _, at := range aTokens {
				if at == qt || (len(qt) >= 3 && strings.HasPrefix(at, qt)) {
					matches++
					break
				}
			}
		}
		if matches == len(qTokens) {
			return 72
		}
	}
	if len(query) >= 4 && len(appName) >= 4 && levenshtein(query, appName) <= 2 {
		return 65
	}
	return 0
}

func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if cur[j-1]+1 < m {
				m = cur[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			cur[j] = m
		}
		prev = cur
	}
	return prev[len(rb)]
}
