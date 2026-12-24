package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"

	"lisa/internal/permissions"
)

// UnifiedSearchRequest configures a permission-scoped file or folder search.
type UnifiedSearchRequest struct {
	Query      string `json:"query"`
	Root       string `json:"root,omitempty"`      // Optional named folder ("downloads", "desktop", etc.) or absolute path
	Extension  string `json:"extension,omitempty"` // Optional extension filter (e.g. ".pdf" or "pdf")
	Folders             bool   `json:"folders,omitempty"`             // True to search folders instead of files
	IncludeKnownFolders bool   `json:"includeKnownFolders,omitempty"` // Include Desktop/Documents/Downloads/OneDrive when file_operations=allow
	Limit               int    `json:"limit,omitempty"`
	MaxVisited int    `json:"maxVisited,omitempty"`
}

// UnifiedSearchResult represents a ranked, permission-checked file or folder match.
type UnifiedSearchResult struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	Ext        string    `json:"ext,omitempty"`
	IsDir      bool      `json:"isDir"`
	SizeBytes  int64     `json:"sizeBytes"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Score      float64   `json:"score"`
	MatchKind  string    `json:"matchKind"` // exact, prefix, substring, tokens, fuzzy, all
	Source     string    `json:"source"`    // everything, windows_search, filesystem
}

// UnifiedSearchResponse returns ranked results plus diagnostic telemetry.
type UnifiedSearchResponse struct {
	Results   []UnifiedSearchResult `json:"results"`
	Source    string                `json:"source"`
	Roots     []string              `json:"roots"`
	Limited   bool                  `json:"limited"`
	Examined  int                   `json:"examined"`
	Skipped   int                   `json:"skipped"`
	ElapsedMs int64                 `json:"elapsedMs"`
}

type readPolicyRule struct {
	root     string
	decision string
}

// loadReadPolicySnapshot fetches all read_file rules once to avoid N+1 SQLite
// queries during directory walks.
func (e *Engine) loadReadPolicySnapshot() []readPolicyRule {
	if e == nil || e.permissions == nil {
		return nil
	}
	entries, err := e.permissions.List()
	if err != nil {
		slog.Warn("[SEARCH] failed to list permission rules", "error", err)
		return nil
	}
	rules := make([]readPolicyRule, 0, len(entries))
	for _, ent := range entries {
		if ent.Action != "read_file" {
			continue
		}
		if ent.Resource == "*" {
			rules = append(rules, readPolicyRule{root: "*", decision: ent.Decision})
			continue
		}
		clean := filepath.Clean(ent.Resource)
		if resolved, err := resolvePathThroughExistingParent(clean); err == nil {
			clean = resolved
		}
		rules = append(rules, readPolicyRule{root: clean, decision: ent.Decision})
	}
	return rules
}

// policyAllows evaluates the most-specific matching rule from a cached snapshot.
func policyAllows(rules []readPolicyRule, candidate string) bool {
	if len(rules) == 0 {
		return false
	}
	clean := filepath.Clean(candidate)
	bestLen := -1
	bestDecision := permissions.Deny
	for _, r := range rules {
		if r.root == "*" {
			if bestLen < 0 {
				bestLen = 0
				bestDecision = r.decision
			}
			continue
		}
		if withinRoot(r.root, clean) && len(r.root) > bestLen {
			bestLen = len(r.root)
			bestDecision = r.decision
		}
	}
	return bestDecision == permissions.Allow
}

// unifiedSearchRoots returns the deduplicated union of workspace root,
// permissions.read_file Allow folders, and doc_roots enabled entries.
func (e *Engine) unifiedSearchRoots(ctx context.Context, requestedRoot string, rules []readPolicyRule, includeKnownFolders bool) ([]string, error) {
	candidates := make([]string, 0, 12)
	addCandidate := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return
		}
		info, err := os.Lstat(abs)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			candidates = append(candidates, filepath.Clean(resolved))
		}
	}

	if strings.TrimSpace(requestedRoot) != "" {
		resolvedName := resolveNamedUserFolder(requestedRoot)
		allowedPath, err := e.resolveReadableSearchRoot(ctx, resolvedName, rules)
		if err != nil {
			return nil, err
		}
		return []string{allowedPath}, nil
	}

	addCandidate(e.root)
	// Include resolved Windows Known Folders (Desktop, Documents, Downloads, OneDrive, etc.)
	// when explicitly requested by the caller AND persistent file_operations permission is allowed.
	// Explicit per-folder Deny rules still win inside isPathAllowedForSearch.
	if e.permissions != nil && includeKnownFolders && os.Getenv("LISA_E2E_TEST_MODE") != "1" {
		if dec, err := e.permissions.Decision("file_operations", "*"); err == nil && dec == permissions.Allow {
			for key, p := range ResolveKnownUserFolders() {
				if key != "home" && p != "" {
					addCandidate(p)
				}
			}
		}
	}
	for _, r := range rules {
		if r.decision == permissions.Allow && r.root != "*" {
			addCandidate(r.root)
		}
	}
	if e.docIntel != nil {
		if docRoots, err := e.docIntel.ListRoots(ctx); err == nil {
			for _, dr := range docRoots {
				if dr.Enabled {
					addCandidate(dr.Path)
				}
			}
		}
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		key := strings.ToLower(filepath.Clean(c))
		if !seen[key] {
			seen[key] = true
			out = append(out, c)
		}
	}
	return out, nil
}

func (e *Engine) resolveReadableSearchRoot(ctx context.Context, raw string, rules []readPolicyRule) (string, error) {
	if resolved, err := e.resolvePermittedDesktopPath(raw); err == nil {
		info, sErr := os.Stat(resolved)
		if sErr != nil || !info.IsDir() {
			return "", fmt.Errorf("search folder %q does not exist or is not a directory", raw)
		}
		return resolved, nil
	}
	if e.docIntel != nil {
		if canon, _, err := e.docIntel.AuthorizePath(ctx, raw, false); err == nil {
			info, sErr := os.Stat(canon)
			if sErr == nil && info.IsDir() {
				return canon, nil
			}
		}
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if resolved, err := resolvePathThroughExistingParent(abs); err == nil && policyAllows(rules, resolved) {
		info, sErr := os.Stat(resolved)
		if sErr == nil && info.IsDir() {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("folder %q is outside permitted workspace, known user folders, and approved document roots", raw)
}

func (e *Engine) isPathAllowedForSearch(ctx context.Context, path string, rules []readPolicyRule, rootAllowList []string) bool {
	if isSensitiveDocPath(path) {
		return false
	}
	clean := filepath.Clean(path)
	// Explicit deny rules always win over allow roots.
	for _, r := range rules {
		if r.root != "*" && r.decision == permissions.Deny && withinRoot(r.root, clean) {
			return false
		}
	}
	for _, root := range rootAllowList {
		if withinRoot(root, clean) {
			return true
		}
	}
	if policyAllows(rules, clean) {
		return true
	}
	if e.docIntel != nil {
		if _, _, err := e.docIntel.AuthorizePath(ctx, clean, false); err == nil {
			return true
		}
	}
	if e.permissions != nil {
		if dec, err := e.permissions.Decision("file_operations", "*"); err == nil && dec == permissions.Allow {
			for key, folder := range ResolveKnownUserFolders() {
				if key != "home" && folder != "" {
					if resolved, rErr := resolvePathThroughExistingParent(folder); rErr == nil && withinRoot(resolved, clean) {
						return true
					}
				}
			}
		}
	}
	return false
}

// parseSearchQueryAndExt extracts an extension filter from either the explicit
// field or glob/suffix tokens like "*.pdf" or ".docx" inside the query.
// It also strips surrounding quotes so quoted voice/AI tool queries match reliably.
func parseSearchQueryAndExt(rawQuery, rawExt string) (query, ext string) {
	ext = strings.ToLower(strings.TrimSpace(strings.Trim(rawExt, "\"'“”‘’")))
	if ext != "" {
		ext = strings.TrimPrefix(ext, "*")
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
	}
	cleanedQuery := strings.Trim(strings.TrimSpace(rawQuery), "\"'“”‘’")
	tokens := strings.Fields(cleanedQuery)
	kept := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		tok = strings.Trim(tok, "\"'“”‘’")
		low := strings.ToLower(tok)
		if ext == "" && strings.HasPrefix(low, "*.") && len(low) > 2 && !strings.ContainsAny(low[2:], `/\:*?"<>|`) {
			ext = low[1:]
			continue
		}
		if ext == "" && strings.HasPrefix(low, ".") && len(low) >= 2 && len(low) <= 10 && isAlphaNumStr(low[1:]) {
			ext = low
			continue
		}
		if ext == "" {
			if dot := strings.LastIndex(low, "."); dot > 0 && dot < len(low)-1 {
				suffix := low[dot:]
				if isAlphaNumStr(suffix[1:]) && len(suffix) <= 10 {
					for _, known := range docWordExtMap {
						if suffix == known {
							ext = known
							tok = tok[:dot]
							break
						}
					}
				}
			}
		}
		tok = strings.TrimSuffix(tok, "'s")
		tok = strings.TrimSuffix(tok, "’s")
		if tok != "" {
			kept = append(kept, tok)
		}
	}
	return strings.TrimSpace(strings.Join(kept, " ")), ext
}

func isAlphaNumStr(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

func normalizeMatchTokens(value string) string {
	lower := strings.ToLower(value)
	lower = strings.ReplaceAll(lower, "'s", " ")
	lower = strings.ReplaceAll(lower, "’s", " ")
	var b strings.Builder
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func damerauLevenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := d[i-1][j] + 1
			if d[i][j-1]+1 < m {
				m = d[i][j-1] + 1
			}
			if d[i-1][j-1]+cost < m {
				m = d[i-1][j-1] + cost
			}
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				if d[i-2][j-2]+1 < m {
					m = d[i-2][j-2] + 1
				}
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}

func scoreNameMatch(name, query, extFilter string, modTime time.Time, isDir bool) (score float64, kind string, ok bool) {
	ext := strings.ToLower(filepath.Ext(name))
	if !isDir && extFilter != "" && ext != extFilter {
		return 0, "", false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || q == "*" {
		recency := math.Exp(-math.Max(0, time.Since(modTime).Hours()/24) / 30.0)
		return 0.35 + 0.1*recency, "all", true
	}
	lowName := strings.ToLower(name)
	stem := strings.TrimSuffix(lowName, ext)
	switch {
	case lowName == q || stem == q:
		score, kind, ok = 1.0, "exact", true
	case strings.HasPrefix(lowName, q) || strings.HasPrefix(stem, q):
		score, kind, ok = 0.88, "prefix", true
	case strings.Contains(lowName, q):
		score, kind, ok = 0.78, "substring", true
	default:
		normName := normalizeMatchTokens(stem)
		nameToks := strings.Fields(normName)
		qToks := strings.Fields(normalizeMatchTokens(q))
		if len(qToks) == 0 {
			return 0, "", false
		}
		allSub := true
		fuzzySum := 0.0
		fuzzyHits := 0
		for _, qt := range qToks {
			if strings.Contains(normName, qt) {
				fuzzySum += 1.0
				fuzzyHits++
				continue
			}
			allSub = false
			qLen := len([]rune(qt))
			maxDist := 0
			if qLen >= 5 && qLen <= 6 {
				maxDist = 1
			} else if qLen >= 7 {
				maxDist = 2
			}
			best := 99
			if maxDist > 0 {
				for _, nt := range nameToks {
					nLen := len([]rune(nt))
					if nLen-qLen > maxDist || qLen-nLen > maxDist {
						continue
					}
					if d := damerauLevenshtein(qt, nt); d < best {
						best = d
					}
				}
			}
			if maxDist > 0 && best <= maxDist {
				fuzzySum += 0.65 - 0.12*float64(best)
				fuzzyHits++
			}
		}
		if allSub {
			score, kind, ok = 0.72, "tokens", true
		} else if fuzzyHits == len(qToks) {
			score, kind, ok = 0.58*(fuzzySum/float64(len(qToks))), "fuzzy", true
		}
	}
	if !ok {
		return 0, "", false
	}
	recency := math.Exp(-math.Max(0, time.Since(modTime).Hours()/24) / 30.0)
	score += 0.08 * recency
	return math.Round(score*1000) / 1000, kind, true
}

// discoverViaEverythingCLI queries Everything's `es.exe` CLI when installed,
// returning (paths, true) if available or (nil, false) otherwise.
func discoverViaEverythingCLI(ctx context.Context, rootPath, query, extFilter string, foldersOnly bool, maxItems int) ([]string, bool) {
	if runtime.GOOS != "windows" || maxItems <= 0 {
		return nil, false
	}
	esPath, err := exec.LookPath("es.exe")
	if err != nil {
		return nil, false
	}
	qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	args := []string{"-n", fmt.Sprintf("%d", maxItems), "-path", rootPath}
	if foldersOnly {
		args = append(args, "/ad")
	} else {
		args = append(args, "/a-d")
	}
	searchTerm := strings.TrimSpace(query)
	if extFilter != "" && !foldersOnly {
		args = append(args, "ext:"+strings.TrimPrefix(extFilter, "."))
	}
	if searchTerm != "" {
		args = append(args, searchTerm)
	}
	out, err := exec.CommandContext(qCtx, esPath, args...).Output()
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	paths := make([]string, 0, len(lines))
	for _, l := range lines {
		p := strings.TrimSpace(l)
		if p != "" && !isSensitiveDocPath(p) {
			paths = append(paths, filepath.Clean(p))
		}
	}
	return paths, true
}

// discoverViaWindowsSearchUnified queries Windows Search Index scoped to a single root.
func discoverViaWindowsSearchUnified(ctx context.Context, rootPath, query, extFilter string, foldersOnly bool, maxItems int) ([]string, bool) {
	if runtime.GOOS != "windows" || maxItems <= 0 {
		return nil, false
	}
	cleanRoot := filepath.Clean(rootPath)
	if !strings.HasSuffix(cleanRoot, `\`) {
		cleanRoot += `\`
	}
	scopeURL := "file:" + strings.ReplaceAll(cleanRoot, `\`, `/`)
	safeScope := strings.ReplaceAll(scopeURL, "'", "''")
	where := fmt.Sprintf("SCOPE='%s'", safeScope)
	if foldersOnly {
		where += " AND System.ItemType='Directory'"
	} else {
		where += " AND System.ItemType<>'Directory'"
	}
	if extFilter != "" && !foldersOnly {
		safeExt := strings.ReplaceAll(extFilter, "'", "''")
		where += fmt.Sprintf(" AND System.FileExtension='%s'", safeExt)
	}
	if q := strings.TrimSpace(query); q != "" && q != "*" {
		safeQ := strings.ReplaceAll(strings.ReplaceAll(q, "'", "''"), `"`, "")
		where += fmt.Sprintf(" AND CONTAINS(System.ItemName, '\"*%s*\"')", safeQ)
	}
	sqlText := fmt.Sprintf("SELECT TOP %d System.ItemPathDisplay FROM SYSTEMINDEX WHERE %s", maxItems, where)
	psScript := fmt.Sprintf(`$ErrorActionPreference='Stop';$c=New-Object -ComObject ADODB.Connection;$c.Open('Provider=Search.CollatorDSO;Extended Properties="Application=Windows";');$rs=$c.Execute(%q);$o=@();while(-not $rs.EOF){$p=$rs.Fields.Item(0).Value;if($p){$o+=[string]$p};$rs.MoveNext()};$rs.Close();$c.Close();$o|ConvertTo-Json -Compress`, sqlText)

	qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(qCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript).Output()
	if err != nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []string{}, true
	}
	var paths []string
	if err := json.Unmarshal(raw, &paths); err != nil {
		var single string
		if json.Unmarshal(raw, &single) == nil && single != "" {
			paths = []string{single}
		} else {
			return nil, false
		}
	}
	filtered := make([]string, 0, len(paths))
	for _, p := range paths {
		if !isSensitiveDocPath(p) {
			filtered = append(filtered, filepath.Clean(p))
		}
	}
	return filtered, true
}

// UnifiedFileSearch searches approved roots using:
// 1) Everything CLI (`es.exe`) if installed,
// 2) Windows Search API (`SYSTEMINDEX`) if available,
// 3) Bounded filesystem traversal fallback (`filepath.WalkDir`).
// It enforces permissions via a single cached policy snapshot, excludes sensitive files,
// applies fuzzy/partial/extension matching, ranks results, and logs diagnostics.
func (e *Engine) UnifiedFileSearch(ctx context.Context, req UnifiedSearchRequest) (UnifiedSearchResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	start := time.Now()
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	maxVisited := req.MaxVisited
	if maxVisited <= 0 || maxVisited > 100_000 {
		maxVisited = 20_000
	}
	query, extFilter := parseSearchQueryAndExt(req.Query, req.Extension)
	rules := e.loadReadPolicySnapshot()
	roots, err := e.unifiedSearchRoots(ctx, req.Root, rules, req.IncludeKnownFolders)
	if err != nil {
		slog.Warn("[SEARCH] root authorization failed", "root", req.Root, "error", err)
		return UnifiedSearchResponse{}, err
	}
	if len(roots) == 0 {
		return UnifiedSearchResponse{Results: []UnifiedSearchResult{}, Source: "none", Roots: roots}, nil
	}

	seen := map[string]bool{}
	results := make([]UnifiedSearchResult, 0, min(limit, 32))
	examined := 0
	skipped := 0
	limited := false
	usedSource := "filesystem"

	addVerifiedPath := func(p, src string) {
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			return
		}
		if !e.isPathAllowedForSearch(ctx, p, rules, roots) {
			skipped++
			return
		}
		info, sErr := os.Lstat(p)
		if sErr != nil || info.Mode()&os.ModeSymlink != 0 {
			skipped++
			return
		}
		if req.Folders != info.IsDir() {
			return
		}
		examined++
		score, kind, ok := scoreNameMatch(info.Name(), query, extFilter, info.ModTime().UTC(), info.IsDir())
		if !ok {
			return
		}
		seen[key] = true
		results = append(results, UnifiedSearchResult{
			Path:       filepath.Clean(p),
			Name:       info.Name(),
			Ext:        strings.ToLower(filepath.Ext(info.Name())),
			IsDir:      info.IsDir(),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC(),
			Score:      score,
			MatchKind:  kind,
			Source:     src,
		})
	}

	// Fast indexed path: Everything CLI -> Windows Search API (only when query or ext is specific).
	for _, root := range roots {
		if ctx.Err() != nil {
			return UnifiedSearchResponse{}, ctx.Err()
		}
		if paths, ok := discoverViaEverythingCLI(ctx, root, query, extFilter, req.Folders, limit*3); ok && len(paths) > 0 {
			usedSource = "everything"
			for _, p := range paths {
				addVerifiedPath(p, "everything")
			}
			continue
		}
		if (query != "" && query != "*") || extFilter != "" {
			if paths, ok := discoverViaWindowsSearchUnified(ctx, root, query, extFilter, req.Folders, limit*3); ok && len(paths) > 0 {
				if usedSource == "filesystem" {
					usedSource = "windows_search"
				}
				for _, p := range paths {
					addVerifiedPath(p, "windows_search")
				}
			}
		}
	}

	// Filesystem fallback guarantees fuzzy matches, unindexed folders, and exact coverage.
	if len(results) < limit {
		for _, root := range roots {
			walkErr := filepath.WalkDir(root, func(p string, d os.DirEntry, wErr error) error {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				if wErr != nil {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					if d.IsDir() {
						return filepath.SkipDir
					}
					skipped++
					return nil
				}
				if d.IsDir() {
					base := strings.ToLower(d.Name())
					if docExcludedDirs[base] || base == "$recycle.bin" || base == "system volume information" || base == trashDirectory {
						return filepath.SkipDir
					}
					if filepath.Clean(p) == filepath.Clean(root) {
						return nil
					}
					if !e.isPathAllowedForSearch(ctx, p, rules, roots) {
						skipped++
						return filepath.SkipDir
					}
					if req.Folders {
						examined++
						if examined > maxVisited {
							limited = true
							return filepath.SkipAll
						}
						if info, iErr := d.Info(); iErr == nil {
							if score, kind, ok := scoreNameMatch(d.Name(), query, extFilter, info.ModTime().UTC(), true); ok {
								key := strings.ToLower(filepath.Clean(p))
								if !seen[key] {
									seen[key] = true
									results = append(results, UnifiedSearchResult{
										Path: filepath.Clean(p), Name: d.Name(), IsDir: true,
										ModifiedAt: info.ModTime().UTC(), Score: score, MatchKind: kind, Source: "filesystem",
									})
								}
							}
						}
					}
					return nil
				}
				if req.Folders {
					return nil
				}
				examined++
				if examined > maxVisited {
					limited = true
					return filepath.SkipAll
				}
				if isSensitiveDocPath(p) {
					skipped++
					return nil
				}
				if !e.isPathAllowedForSearch(ctx, p, rules, roots) {
					skipped++
					return nil
				}
				if info, iErr := d.Info(); iErr == nil {
					if score, kind, ok := scoreNameMatch(d.Name(), query, extFilter, info.ModTime().UTC(), false); ok {
						key := strings.ToLower(filepath.Clean(p))
						if !seen[key] {
							seen[key] = true
							results = append(results, UnifiedSearchResult{
								Path: filepath.Clean(p), Name: d.Name(), Ext: strings.ToLower(filepath.Ext(d.Name())),
								IsDir: false, SizeBytes: info.Size(), ModifiedAt: info.ModTime().UTC(),
								Score: score, MatchKind: kind, Source: "filesystem",
							})
						}
					}
				}
				return nil
			})
			if walkErr != nil && !errors.Is(walkErr, context.Canceled) && !errors.Is(walkErr, context.DeadlineExceeded) {
				slog.Warn("[SEARCH] directory walk error", "root", root, "error", walkErr)
			}
			if ctx.Err() != nil {
				return UnifiedSearchResponse{}, ctx.Err()
			}
			if limited {
				break
			}
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if len(results[i].Name) != len(results[j].Name) {
			return len(results[i].Name) < len(results[j].Name)
		}
		return results[i].ModifiedAt.After(results[j].ModifiedAt)
	})
	if len(results) > limit {
		limited = true
		results = results[:limit]
	}

	elapsed := time.Since(start).Milliseconds()
	slog.Info("[SEARCH] completed",
		"source", usedSource,
		"query", query,
		"ext", extFilter,
		"folders", req.Folders,
		"roots", len(roots),
		"examined", examined,
		"skipped", skipped,
		"hits", len(results),
		"limited", limited,
		"duration_ms", elapsed,
	)

	return UnifiedSearchResponse{
		Results:   results,
		Source:    usedSource,
		Roots:     roots,
		Limited:   limited,
		Examined:  examined,
		Skipped:   skipped,
		ElapsedMs: elapsed,
	}, nil
}

// formatClarificationList formats multiple ranked matches clearly for disambiguation.
func formatClarificationList(kind string, hits []UnifiedSearchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Found %d matching %s(s). Which one would you like to open?\n", len(hits), kind)
	for i, h := range hits {
		if i >= 10 {
			fmt.Fprintf(&b, "...and %d more match(es).", len(hits)-10)
			break
		}
		fmt.Fprintf(&b, "%d. %s (%s) — %s\n", i+1, h.Name, h.MatchKind, h.Path)
	}
	return strings.TrimSpace(b.String())
}

// verifyPathExistsForOpen confirms the target exists, is not a symlink, matches
// file vs directory expectations, and passes read-permission checks.
func (e *Engine) verifyPathExistsForOpen(ctx context.Context, rawPath string, expectDir bool) (string, error) {
	clean := strings.TrimSpace(rawPath)
	if clean == "" {
		return "", errors.New("path is required")
	}
	if !filepath.IsAbs(clean) {
		clean = filepath.Join(e.root, clean)
	}
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("target no longer exists: %s", clean)
		}
		return "", fmt.Errorf("inspect target: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("symbolic links cannot be opened directly")
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("resolve target: %w", err)
	}
	resolved = filepath.Clean(resolved)
	if expectDir && !info.IsDir() {
		return "", errors.New("target path is not a folder")
	}
	if !expectDir && !info.Mode().IsRegular() {
		return "", errors.New("target path is not a regular file")
	}
	rules := e.loadReadPolicySnapshot()
	roots, _ := e.unifiedSearchRoots(ctx, "", rules, true)
	if !e.isPathAllowedForSearch(ctx, resolved, rules, roots) {
		return "", errors.New("opening this path requires read permission for its containing folder")
	}
	return resolved, nil
}
