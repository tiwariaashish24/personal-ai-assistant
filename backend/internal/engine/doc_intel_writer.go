package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CreateDocRequest defines a safe document creation or copy-update request.
type CreateDocRequest struct {
	Path               string `json:"path"`
	Format             string `json:"format"` // txt, md, pdf, docx, xlsx, pptx
	Title              string `json:"title"`
	Content            string `json:"content"`
	OverwriteConfirmed bool   `json:"overwriteConfirmed,omitempty"`
}

func xmlEsc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func pdfEsc(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	clean := make([]rune, 0, len(s))
	for _, ch := range s {
		if ch >= 32 && ch <= 126 {
			clean = append(clean, ch)
		} else if ch == '\t' {
			clean = append(clean, ' ')
		} else {
			clean = append(clean, '?')
		}
	}
	return r.Replace(string(clean))
}

func buildSimplePDF(title, body string) []byte {
	lines := []string{}
	if strings.TrimSpace(title) != "" {
		lines = append(lines, strings.TrimSpace(title), "")
	}
	for _, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if len(raw) <= 88 {
			lines = append(lines, raw)
			continue
		}
		for i := 0; i < len(raw); i += 88 {
			end := i + 88
			if end > len(raw) {
				end = len(raw)
			}
			lines = append(lines, raw[i:end])
		}
	}
	if len(lines) == 0 {
		lines = []string{" "}
	}
	const perPage = 44
	pages := [][]string{}
	for i := 0; i < len(lines); i += perPage {
		end := i + perPage
		if end > len(lines) {
			end = len(lines)
		}
		pages = append(pages, lines[i:end])
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	addObj := func(obj string) int {
		offsets = append(offsets, buf.Len())
		idx := len(offsets) - 1
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", idx, obj)
		return idx
	}
	catalogID := 1
	pagesID := 2
	fontID := 3
	// Placeholder offsets for 1,2,3 written after sizing page IDs
	pageIDs := make([]int, 0, len(pages))
	contentIDs := make([]int, 0, len(pages))
	nextID := 4
	for range pages {
		pageIDs = append(pageIDs, nextID)
		contentIDs = append(contentIDs, nextID+1)
		nextID += 2
	}
	kids := make([]string, len(pageIDs))
	for i, id := range pageIDs {
		kids[i] = fmt.Sprintf("%d 0 R", id)
	}
	_ = addObj(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID))
	_ = addObj(fmt.Sprintf("<< /Type /Pages /Kids [ %s ] /Count %d >>", strings.Join(kids, " "), len(pageIDs)))
	_ = addObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i, pgLines := range pages {
		var stream strings.Builder
		stream.WriteString("BT /F1 11 Tf 48 760 Td 15 TL\n")
		for _, l := range pgLines {
			fmt.Fprintf(&stream, "(%s) Tj T*\n", pdfEsc(l))
		}
		stream.WriteString("ET\n")
		s := stream.String()
		_ = addObj(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", pagesID, fontID, contentIDs[i]))
		_ = addObj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(s), s))
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), catalogID, xrefPos)
	return buf.Bytes()
}

func buildZipDoc(files map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildSimpleDOCX(title, body string) ([]byte, error) {
	var paras strings.Builder
	if strings.TrimSpace(title) != "" {
		fmt.Fprintf(&paras, `<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>%s</w:t></w:r></w:p>`, xmlEsc(title))
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		fmt.Fprintf(&paras, `<w:p><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, xmlEsc(line))
	}
	return buildZipDoc(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>%s<w:sectPr/></w:body></w:document>`, paras.String()),
	})
}

func buildSimpleXLSX(sheetName, csvBody string) ([]byte, error) {
	if strings.TrimSpace(sheetName) == "" {
		sheetName = "Sheet1"
	}
	var rows strings.Builder
	lines := strings.Split(strings.ReplaceAll(csvBody, "\r\n", "\n"), "\n")
	for rIdx, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(&rows, `<row r="%d">`, rIdx+1)
		cells := strings.Split(line, ",")
		for cIdx, cell := range cells {
			col := string(rune('A' + (cIdx % 26)))
			val := strings.TrimSpace(cell)
			if _, ok := parseNumericCell(val); ok {
				fmt.Fprintf(&rows, `<c r="%s%d"><v>%s</v></c>`, col, rIdx+1, xmlEsc(val))
			} else {
				fmt.Fprintf(&rows, `<c r="%s%d" t="inlineStr"><is><t>%s</t></is></c>`, col, rIdx+1, xmlEsc(val))
			}
		}
		rows.WriteString(`</row>`)
	}
	return buildZipDoc(map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="%s" sheetId="1" r:id="rId1"/></sheets></workbook>`, xmlEsc(sheetName)),
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>%s</sheetData></worksheet>`, rows.String()),
	})
}

func buildSimplePPTX(title, body string) ([]byte, error) {
	text := strings.TrimSpace(title + "\n" + body)
	var paras strings.Builder
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		fmt.Fprintf(&paras, `<a:p><a:r><a:t>%s</a:t></a:r></a:p>`, xmlEsc(l))
	}
	return buildZipDoc(map[string]string{
		"[Content_Types].xml":          `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/><Override PartName="/ppt/slides/slide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/></Types>`,
		"_rels/.rels":                  `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml":         `<?xml version="1.0" encoding="UTF-8"?><p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":        fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:bodyPr/>%s</p:txBody></p:sp></p:spTree></p:cSld></p:sld>`, paras.String()),
	})
}

func safeCopyPath(target string) string {
	ext := filepath.Ext(target)
	base := strings.TrimSuffix(target, ext)
	for i := 2; i < 100; i++ {
		cand := fmt.Sprintf("%s_v%d%s", base, i, ext)
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
	return base + "_copy" + ext
}

// CreateDocument creates a new txt, md, pdf, docx, xlsx, or pptx inside an approved writable root.
// If the target already exists and OverwriteConfirmed is false, it saves a versioned copy to preserve the original.
func (s *DocIntelStore) CreateDocument(ctx context.Context, req CreateDocRequest) (FileOpResult, error) {
	format := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(req.Format), "."))
	if format == "" {
		format = strings.ToLower(strings.TrimPrefix(filepath.Ext(req.Path), "."))
	}
	targetRaw := strings.TrimSpace(req.Path)
	if filepath.Ext(targetRaw) == "" && format != "" {
		targetRaw += "." + format
	}
	canon, _, err := s.AuthorizePath(ctx, targetRaw, true)
	if err != nil {
		return FileOpResult{}, err
	}
	var data []byte
	switch format {
	case "txt", "md", "markdown":
		if strings.TrimSpace(req.Title) != "" && format != "txt" {
			data = []byte("# " + req.Title + "\n\n" + req.Content)
		} else {
			data = []byte(req.Content)
		}
	case "pdf":
		data = buildSimplePDF(req.Title, req.Content)
	case "docx":
		data, err = buildSimpleDOCX(req.Title, req.Content)
	case "xlsx":
		data, err = buildSimpleXLSX(req.Title, req.Content)
	case "pptx":
		data, err = buildSimplePPTX(req.Title, req.Content)
	default:
		return FileOpResult{}, fmt.Errorf("unsupported document format: %s", format)
	}
	if err != nil {
		return FileOpResult{}, err
	}
	outputPath := canon
	preservedOriginal := false
	if _, statErr := os.Stat(canon); statErr == nil && !req.OverwriteConfirmed {
		outputPath = safeCopyPath(canon)
		preservedOriginal = true
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return FileOpResult{}, err
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return FileOpResult{}, err
	}
	action := "create"
	summary := fmt.Sprintf("Created %s (%d bytes)", filepath.Base(outputPath), len(data))
	if preservedOriginal {
		action = "copy_update"
		summary = fmt.Sprintf("Saved updated copy %s (original %s preserved)", filepath.Base(outputPath), filepath.Base(canon))
	}
	_, _ = s.RecordRevision(ctx, canon, outputPath, action, summary)
	return FileOpResult{Action: action, Source: canon, Destination: outputPath, Applied: 1, Message: summary}, nil
}

// PreviewDocumentEdit returns a bounded line diff preview without touching disk.
func (s *DocIntelStore) PreviewDocumentEdit(ctx context.Context, rawPath, proposedContent string) (DocCompareResult, error) {
	canon, _, err := s.AuthorizePath(ctx, rawPath, false)
	if err != nil {
		return DocCompareResult{}, err
	}
	oldBytes, err := os.ReadFile(canon)
	if err != nil {
		return DocCompareResult{}, err
	}
	oldLines := splitNonEmptyLines(string(oldBytes))
	newLines := splitNonEmptyLines(proposedContent)
	oldSet := map[string]bool{}
	newSet := map[string]bool{}
	for _, l := range oldLines {
		oldSet[l] = true
	}
	for _, l := range newLines {
		newSet[l] = true
	}
	added := []string{}
	removed := []string{}
	for _, l := range newLines {
		if !oldSet[l] && len(added) < 40 {
			added = append(added, l)
		}
	}
	for _, l := range oldLines {
		if !newSet[l] && len(removed) < 40 {
			removed = append(removed, l)
		}
	}
	return DocCompareResult{
		FirstPath:    canon,
		SecondPath:   canon + " (proposed)",
		FirstName:    filepath.Base(canon),
		SecondName:   filepath.Base(canon) + " (proposed)",
		AddedLines:   added,
		RemovedLines: removed,
		Summary:      fmt.Sprintf("Preview for %s: +%d added, -%d removed lines (not yet saved).", filepath.Base(canon), len(added), len(removed)),
	}, nil
}
