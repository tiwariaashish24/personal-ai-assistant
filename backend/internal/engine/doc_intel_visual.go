package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"lisa/internal/documents"
)

type OCRVisualReport struct {
	Filename        string       `json:"filename"`
	PageCount       int          `json:"pageCount"`
	ScannedPages    []int        `json:"scannedPages"`
	OCRApplied      bool         `json:"ocrApplied"`
	VisualModelUsed bool         `json:"visualModelUsed"`
	Pages           []OCRPageOut `json:"pages"`
	DetectedTables  [][]string   `json:"detectedTables,omitempty"`
	Notice          string       `json:"notice"`
}

type OCRPageOut struct {
	Number     int    `json:"number"`
	Text       string `json:"text"`
	OCRApplied bool   `json:"ocrApplied"`
	Scanned    bool   `json:"scanned"`
}

var ocrTableSplitRE = regexp.MustCompile(`\s{2,}|\t+`)

// ExtractTablesFromOCRText heuristically detects multi-column table rows from OCR text.
func ExtractTablesFromOCRText(text string) [][]string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	rows := [][]string{}
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		parts := ocrTableSplitRE.Split(t, -1)
		if len(parts) >= 2 && len(parts) <= 12 {
			clean := make([]string, 0, len(parts))
			for _, p := range parts {
				clean = append(clean, strings.TrimSpace(p))
			}
			rows = append(rows, clean)
		}
		if len(rows) >= 100 {
			break
		}
	}
	if len(rows) < 2 {
		return nil
	}
	return rows
}

func (s *DocIntelStore) RenderPDFPage(ctx context.Context, rawPath string, pageNumber, maxWidth int) (documents.RenderedPDFPage, error) {
	canon, _, err := s.AuthorizePath(ctx, rawPath, false)
	if err != nil {
		return documents.RenderedPDFPage{}, err
	}
	if strings.ToLower(filepath.Ext(canon)) != ".pdf" {
		return documents.RenderedPDFPage{}, errors.New("only PDF files support page rendering")
	}
	return documents.RenderPDFPagePNG(ctx, canon, pageNumber, maxWidth)
}

func (s *DocIntelStore) ExtractOCRReport(ctx context.Context, rawPath string) (OCRVisualReport, error) {
	canon, _, err := s.AuthorizePath(ctx, rawPath, false)
	if err != nil {
		return OCRVisualReport{}, err
	}
	data, err := os.ReadFile(canon)
	if err != nil {
		return OCRVisualReport{}, err
	}
	if len(data) > docMaxFileBytes {
		return OCRVisualReport{}, errors.New("file exceeds 20 MiB OCR processing limit")
	}
	doc, err := s.parser.Parse(ctx, filepath.Base(canon), data)
	if err != nil {
		return OCRVisualReport{}, err
	}
	report := OCRVisualReport{
		Filename:        filepath.Base(canon),
		PageCount:       doc.PageCount,
		ScannedPages:    []int{},
		VisualModelUsed: false,
		Pages:           make([]OCRPageOut, 0, len(doc.Pages)),
		Notice:          "Text extracted via local parsing/Windows OCR only. No cloud vision model was called.",
	}
	var ocrAll strings.Builder
	for _, p := range doc.Pages {
		scanned := p.OCRApplied || strings.TrimSpace(p.Text) == ""
		if scanned {
			report.ScannedPages = append(report.ScannedPages, p.Number)
		}
		if p.OCRApplied {
			report.OCRApplied = true
			ocrAll.WriteString(p.Text)
			ocrAll.WriteByte('\n')
		}
		report.Pages = append(report.Pages, OCRPageOut{
			Number:     p.Number,
			Text:       safeMemoryText(p.Text, 8000),
			OCRApplied: p.OCRApplied,
			Scanned:    scanned,
		})
	}
	if report.OCRApplied {
		report.DetectedTables = ExtractTablesFromOCRText(ocrAll.String())
	}
	return report, nil
}

type LocalVisionCapability struct {
	Available    bool     `json:"available"`
	Models       []string `json:"models"`
	VRAMBudgetMB int      `json:"vramBudgetMb"`
	Notice       string   `json:"notice"`
}

// DetectLocalVisionCapability inspects the local Ollama server for installed vision-capable models
// without loading any model into VRAM.
func DetectLocalVisionCapability(ctx context.Context, ollamaBaseURL string) LocalVisionCapability {
	base := strings.TrimRight(strings.TrimSpace(ollamaBaseURL), "/")
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	cap := LocalVisionCapability{
		Models:       []string{},
		VRAMBudgetMB: 4096,
		Notice:       "No local vision model detected; Windows OCR remains active for scanned PDFs and images.",
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/api/tags", nil)
	if err != nil {
		return cap
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cap.Notice = "Ollama is offline; local Windows OCR remains available."
		return cap
	}
	defer resp.Body.Close()
	var payload struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return cap
	}
	visionHints := []string{"vl", "vision", "llava", "moondream", "minicpm-v"}
	for _, m := range payload.Models {
		low := strings.ToLower(m.Name)
		for _, hint := range visionHints {
			if strings.Contains(low, hint) {
				cap.Models = append(cap.Models, m.Name)
				break
			}
		}
	}
	if len(cap.Models) > 0 {
		cap.Available = true
		cap.Notice = "Local vision model available; explicit user consent required before invoking."
	}
	return cap
}
