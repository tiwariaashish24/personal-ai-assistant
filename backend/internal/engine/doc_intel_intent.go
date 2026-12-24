package engine

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	reNaturalFindOpen = regexp.MustCompile(`(?i)^(?:find|search|locate|look\s+for|get|open|show)\s+(?:my\s+|the\s+|a\s+)?(.+)$`)
	reNamedScopeRE    = regexp.MustCompile(`(?i)\s+(?:on|in|from|inside|under)\s+(?:my\s+)?(desktop|documents|downloads|onedrive|pictures|music|videos)\b`)
	reHinglishScopeRE = regexp.MustCompile(`(?i)\b(desktop|documents|downloads|onedrive|pictures|music|videos)\s+(?:par|pe|mein|me|se)\s+(.+)$`)
	docWordExtMap     = map[string]string{
		"pdf": ".pdf", "docx": ".docx", "doc": ".doc", "word": ".docx",
		"xlsx": ".xlsx", "xls": ".xls", "excel": ".xlsx", "csv": ".csv",
		"pptx": ".pptx", "ppt": ".pptx", "txt": ".txt", "text": ".txt",
		"md": ".md", "markdown": ".md", "png": ".png", "jpg": ".jpg", "jpeg": ".jpeg",
	}
)

// parseNaturalFileIntent parses requests such as:
//   "Find my Ashish Resume PDF on my Desktop and open it"
//   "Open my budget Excel in Downloads"
//   "Desktop par ashish resume pdf dhundo aur kholo"
func parseNaturalFileIntent(cleaned string) (UnifiedSearchRequest, bool, bool) {
	wantOpen := false
	working := strings.TrimRight(strings.TrimSpace(cleaned), ".!?")

	// Hinglish form: "<folder> par/mein <query> dhundo [aur kholo]"
	if m := reHinglishScopeRE.FindStringSubmatch(working); len(m) == 3 {
		rest := strings.TrimSpace(m[2])
		rl := strings.ToLower(rest)
		if strings.Contains(rl, "dhundo") || strings.Contains(rl, "kholo") || strings.Contains(rl, "open") {
			if strings.Contains(rl, "kholo") || strings.Contains(rl, "open") {
				wantOpen = true
			}
			for _, noise := range []string{"aur kholo", "and open it", "and open", "dhundo", "kholo", "mera", "meri", "mere", "file"} {
				rest = regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(noise)+`\b`).ReplaceAllString(rest, " ")
			}
			q, ext := extractFileQueryAndExt(rest)
			if q != "" || ext != "" {
				return UnifiedSearchRequest{Query: q, Root: strings.ToLower(m[1]), Extension: ext, Limit: 12}, wantOpen, true
			}
		}
	}

	m := reNaturalFindOpen.FindStringSubmatch(working)
	if len(m) != 2 {
		return UnifiedSearchRequest{}, false, false
	}
	verb := strings.ToLower(strings.Fields(working)[0])
	body := strings.TrimSpace(m[1])
	body = strings.Trim(body, "\"'“”‘’")
	body = strings.TrimSpace(body)
	bodyLower := strings.ToLower(body)

	// Never hijack web/app/media/memory commands
	hasExtDot := false
	for _, mapped := range docWordExtMap {
		if strings.Contains(bodyLower, mapped) {
			hasExtDot = true
			break
		}
	}
	if verb == "open" && !hasExtDot && !strings.Contains(bodyLower, "pdf") && !strings.Contains(bodyLower, "file") &&
		!strings.Contains(bodyLower, "docx") && !strings.Contains(bodyLower, "xlsx") &&
		!strings.Contains(bodyLower, "resume") && !strings.Contains(bodyLower, "datesheet") &&
		!reNamedScopeRE.MatchString(" "+body) {
		return UnifiedSearchRequest{}, false, false
	}
	if strings.Contains(bodyLower, "youtube") || strings.Contains(bodyLower, "whatsapp") ||
		strings.Contains(bodyLower, "chrome") || strings.Contains(bodyLower, "settings") ||
		strings.Contains(bodyLower, "google") || strings.Contains(bodyLower, "spotify") ||
		strings.Contains(bodyLower, "previous work") || strings.Contains(bodyLower, "chat") {
		return UnifiedSearchRequest{}, false, false
	}

	if verb == "open" {
		wantOpen = true
	}
	for _, sfx := range []string{" and open it", " and open", " then open it", " then open", " aur kholo", " aur usse kholo"} {
		if strings.HasSuffix(bodyLower, sfx) {
			wantOpen = true
			body = strings.TrimSpace(body[:len(body)-len(sfx)])
			bodyLower = strings.ToLower(body)
			break
		}
	}

	root := ""
	if sm := reNamedScopeRE.FindStringSubmatch(" " + body); len(sm) == 2 {
		root = strings.ToLower(sm[1])
		body = reNamedScopeRE.ReplaceAllString(" "+body, " ")
		body = strings.TrimSpace(body)
	}

	// Only claim generic "find/search" when it clearly targets a file, extension, or user folder.
	hasFileCue := root != "" || wantOpen || strings.Contains(bodyLower, "file") || strings.Contains(bodyLower, "resume") ||
		strings.Contains(bodyLower, "datesheet") || strings.Contains(bodyLower, "document") || strings.Contains(bodyLower, "folder")
	if !hasFileCue {
		for word := range docWordExtMap {
			if regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(word)+`\b`).MatchString(body) {
				hasFileCue = true
				break
			}
		}
	}
	if !hasFileCue {
		return UnifiedSearchRequest{}, false, false
	}
	folders := strings.Contains(strings.ToLower(body), "folder")
	q, ext := extractFileQueryAndExt(body)
	if q == "" && ext == "" && root == "" {
		return UnifiedSearchRequest{}, false, false
	}
	if folders {
		ext = ""
	}
	// Strip leading filler words from query
	q = strings.TrimSpace(regexp.MustCompile(`(?i)\b(?:files?|documents?|folders?|named|called|latest|my|the|a)\b`).ReplaceAllString(q, " "))
	q = strings.Join(strings.Fields(q), " ")
	return UnifiedSearchRequest{Query: q, Root: root, Extension: ext, Folders: folders, Limit: 12}, wantOpen, true
}

func extractFileQueryAndExt(raw string) (query, ext string) {
	cleaned := strings.Trim(strings.TrimSpace(raw), "\"'“”‘’")
	q, explicitExt := parseSearchQueryAndExt(cleaned, "")
	ext = explicitExt
	words := strings.Fields(q)
	kept := make([]string, 0, len(words))
	for _, w := range words {
		cleanW := strings.Trim(w, ".,!?\"'“”‘’")
		cleanW = strings.TrimSuffix(cleanW, "'s")
		cleanW = strings.TrimSuffix(cleanW, "’s")
		if cleanW == "" {
			continue
		}
		low := strings.ToLower(cleanW)
		if ext == "" {
			if mapped, ok := docWordExtMap[low]; ok {
				ext = mapped
				continue
			}
			// Handle trailing ".ext" attached directly to a filename (e.g. "report.pdf").
			if dot := strings.LastIndex(low, "."); dot > 0 && dot < len(low)-1 {
				suffix := low[dot:]
				for _, known := range docWordExtMap {
					if suffix == known {
						ext = known
						cleanW = cleanW[:dot]
						break
					}
				}
			}
		}
		if cleanW != "" {
			kept = append(kept, cleanW)
		}
	}
	return strings.TrimSpace(strings.Join(kept, " ")), ext
}

func (e *Engine) executeDocumentIntelIntent(ctx context.Context, input string) (Result, bool, error) {
	if e == nil || e.docIntel == nil {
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

	// Recent / continuity document commands
	if strings.Contains(lower, "continue reading my previous document") ||
		strings.Contains(lower, "open the document i was reading") ||
		strings.Contains(lower, "kal wali pdf") ||
		strings.Contains(lower, "documents related to my current project") {
		docs, err := e.docIntel.RecentDocuments(ctx, 5)
		if err != nil {
			return Result{}, true, err
		}
		if len(docs) == 0 {
			return Result{Output: "No indexed documents are available yet. Add an approved folder in the Documents dashboard first."}, true, nil
		}
		if strings.Contains(lower, "kal wali pdf") {
			for _, d := range docs {
				if strings.EqualFold(d.Ext, ".pdf") {
					return Result{Output: fmt.Sprintf("Most recent PDF: %s (%s).", d.Filename, d.CanonicalPath), Data: d}, true, nil
				}
			}
		}
		var b strings.Builder
		b.WriteString("Recent indexed documents:\n")
		for _, d := range docs {
			fmt.Fprintf(&b, "• %s (%s, %d bytes) — %s\n", d.Filename, d.FileType, d.SizeBytes, d.CanonicalPath)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: docs}, true, nil
	}

	// Favorites & reading progress shortcuts
	if strings.Contains(lower, "favorite documents") || strings.Contains(lower, "favourite documents") || strings.Contains(lower, "favorite dikhao") {
		favs, err := e.docIntel.ListFavorites(ctx)
		if err != nil {
			return Result{}, true, err
		}
		if len(favs) == 0 {
			return Result{Output: "No favorite documents saved yet.", Data: favs}, true, nil
		}
		var b strings.Builder
		b.WriteString("Favorite documents:\n")
		for _, f := range favs {
			fmt.Fprintf(&b, "• %s (page %d, %d%%) — %s\n", f.Filename, f.LastPage, f.LastScrollPct, f.CanonicalPath)
		}
		return Result{Output: strings.TrimSpace(b.String()), Data: favs}, true, nil
	}

	// Modified yesterday
	if strings.Contains(lower, "modified yesterday") {
		now := time.Now().UTC()
		start := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
		hits, err := e.docIntel.Search(ctx, DocSearchFilter{ModifiedAfter: start, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		return formatDocHitsResult("Documents modified recently", hits), true, nil
	}

	// English + Hinglish search patterns (specific indexed queries evaluated BEFORE generic NL file search)
	var query, ext, fileType string
	switch {
	case strings.Contains(lower, "mera resume dhundo") || strings.Contains(lower, "find my latest resume"):
		query = "resume"
	case strings.HasPrefix(lower, "find the pdf containing "):
		query = strings.TrimSpace(cleaned[len("find the pdf containing "):])
		ext = ".pdf"
	case strings.HasPrefix(lower, "find the excel file containing "):
		query = strings.TrimSpace(cleaned[len("find the excel file containing "):])
		fileType = "spreadsheet"
	case strings.HasPrefix(lower, "find the go file responsible for "):
		query = strings.TrimSpace(cleaned[len("find the go file responsible for "):])
		ext = ".go"
	case strings.Contains(lower, "downloads mein latest pdf"):
		ext = ".pdf"
		query = ""
	case strings.Contains(lower, "memory-related code") || strings.Contains(lower, "memory related code"):
		query = "memory"
		ext = ".go"
	case (strings.HasPrefix(lower, "find file ") || strings.HasPrefix(lower, "search file ") || strings.HasPrefix(lower, "find my file ")) && !reNamedScopeRE.MatchString(" "+lower):
		var q string
		switch {
		case strings.HasPrefix(lower, "find my file "):
			q = strings.TrimSpace(cleaned[len("find my file "):])
		case strings.HasPrefix(lower, "search file "):
			q = strings.TrimSpace(cleaned[len("search file "):])
		default:
			q = strings.TrimSpace(cleaned[len("find file "):])
		}
		resp, err := e.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: q, IncludeKnownFolders: true, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		if len(resp.Results) == 0 {
			return Result{Output: "No matching files found in permitted folders."}, true, nil
		}
		return Result{Output: formatClarificationList("file", resp.Results), Data: resp}, true, nil
	case (strings.HasPrefix(lower, "find folder ") || strings.HasPrefix(lower, "search folder ")) && !reNamedScopeRE.MatchString(" "+lower):
		pfx := "find folder "
		if strings.HasPrefix(lower, "search folder ") {
			pfx = "search folder "
		}
		q := strings.TrimSpace(cleaned[len(pfx):])
		resp, err := e.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: q, Folders: true, IncludeKnownFolders: true, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		if len(resp.Results) == 0 {
			return Result{Output: "No matching folders found in permitted folders."}, true, nil
		}
		return Result{Output: formatClarificationList("folder", resp.Results), Data: resp}, true, nil
	case strings.HasPrefix(lower, "open file ") && !reNamedScopeRE.MatchString(" "+lower):
		q := strings.TrimSpace(cleaned[len("open file "):])
		resp, err := e.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: q, IncludeKnownFolders: true, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		if len(resp.Results) == 0 {
			return Result{Output: "No matching file found to open in permitted folders."}, true, nil
		}
		if len(resp.Results) > 1 {
			return Result{Output: formatClarificationList("file", resp.Results), Data: resp}, true, nil
		}
		opened, err := e.openApprovedFile(ctx, input, resp.Results[0].Path)
		return opened, true, err
	case strings.HasSuffix(lower, " file dhundo"):
		q := strings.TrimSpace(cleaned[:len(cleaned)-len(" file dhundo")])
		resp, err := e.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: q, IncludeKnownFolders: true, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		if len(resp.Results) == 0 {
			return Result{Output: "Koi matching file nahi mili permitted folders mein."}, true, nil
		}
		return Result{Output: formatClarificationList("file", resp.Results), Data: resp}, true, nil
	case strings.HasSuffix(lower, " folder dhundo"):
		q := strings.TrimSpace(cleaned[:len(cleaned)-len(" folder dhundo")])
		resp, err := e.UnifiedFileSearch(ctx, UnifiedSearchRequest{Query: q, Folders: true, IncludeKnownFolders: true, Limit: 10})
		if err != nil {
			return Result{}, true, err
		}
		if len(resp.Results) == 0 {
			return Result{Output: "Koi matching folder nahi mila permitted folders mein."}, true, nil
		}
		return Result{Output: formatClarificationList("folder", resp.Results), Data: resp}, true, nil
	default:
		// General natural-language English & Hinglish file/folder find+open fallback
		if req, wantOpen, matched := parseNaturalFileIntent(cleaned); matched {
			req.IncludeKnownFolders = true
			resp, err := e.UnifiedFileSearch(ctx, req)
			if err != nil {
				return Result{}, true, err
			}
			if len(resp.Results) == 0 {
				scope := "permitted folders"
				if req.Root != "" {
					scope = req.Root
				}
				return Result{Output: fmt.Sprintf("No matching %s found in %s.", map[bool]string{true: "folders", false: "files"}[req.Folders], scope), Data: resp}, true, nil
			}
			if wantOpen {
				if len(resp.Results) == 1 {
					if req.Folders {
						opened, err := e.openApprovedFolder(ctx, input, resp.Results[0].Path)
						return opened, true, err
					}
					opened, err := e.openApprovedFile(ctx, input, resp.Results[0].Path)
					return opened, true, err
				}
				kind := "file"
				if req.Folders {
					kind = "folder"
				}
				return Result{Output: formatClarificationList(kind, resp.Results), Data: resp}, true, nil
			}
			kind := "file"
			if req.Folders {
				kind = "folder"
			}
			return Result{Output: formatClarificationList(kind, resp.Results), Data: resp}, true, nil
		}
		if strings.HasPrefix(lower, "find my ") && strings.Contains(lower, "datesheet") {
			query = "datesheet"
		} else if strings.HasPrefix(lower, "find my ") && strings.Contains(lower, "resume") {
			query = "resume"
		} else {
			return Result{}, false, nil
		}
	}

	hits, err := e.docIntel.Search(ctx, DocSearchFilter{Query: query, Ext: ext, FileType: fileType, Limit: 8})
	if err != nil {
		return Result{}, true, err
	}
	return formatDocHitsResult("Document search results", hits), true, nil
}

func formatDocHitsResult(title string, hits []DocSearchHit) Result {
	if len(hits) == 0 {
		return Result{Output: title + ": no matching indexed documents found. Add an approved folder and run indexing in Documents.", Data: hits}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d):\n", title, len(hits))
	for _, h := range hits {
		loc := h.Filename
		if h.Page > 0 {
			loc += fmt.Sprintf(" p.%d", h.Page)
		} else if h.Sheet != "" {
			loc += " sheet:" + h.Sheet
		}
		fmt.Fprintf(&b, "• %s (score %.2f) — %s\n", loc, h.Score, h.CanonicalPath)
	}
	return Result{Output: strings.TrimSpace(b.String()), Data: hits}
}
