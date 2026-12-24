package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

func stringProp(description string) map[string]any {
	return map[string]any{
		"type":        "string",
		"description": description,
	}
}

func (e *Engine) registerDocumentIntelMCPTools() {
	if e == nil || e.mcpHub == nil || e.docIntel == nil {
		return
	}
	reg := func(name, desc string, params map[string]any, fn func(context.Context, json.RawMessage) (any, error)) {
		e.mcpHub.RegisterTool(name, desc, params, func(ctx context.Context, raw json.RawMessage) (string, error) {
			out, err := fn(ctx, raw)
			if err != nil {
				return "", err
			}
			b, err := json.Marshal(out)
			if err != nil {
				return "", err
			}
			return string(b), nil
		})
	}

	reg("file_search", "Search authorized local documents using filename, FTS5 full-text, and semantic similarity.",
		objectSchema(map[string]any{
			"query":     stringProp("Search query"),
			"ext":       stringProp("Optional file extension filter, e.g. .pdf"),
			"file_type": stringProp("Optional type filter (pdf, spreadsheet, code, document, text)"),
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Query    string `json:"query"`
				Ext      string `json:"ext"`
				FileType string `json:"file_type"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.Search(ctx, DocSearchFilter{Query: args.Query, Ext: args.Ext, FileType: args.FileType, Limit: 15})
		})

	reg("file_metadata", "Inspect metadata for a file inside an approved directory.",
		objectSchema(map[string]any{"path": stringProp("Absolute file path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			canon, _, err := e.docIntel.AuthorizePath(ctx, args.Path, false)
			if err != nil {
				return nil, err
			}
			info, err := os.Stat(canon)
			if err != nil {
				return nil, err
			}
			return map[string]any{"path": canon, "name": info.Name(), "sizeBytes": info.Size(), "modifiedAt": info.ModTime().UTC(), "isDir": info.IsDir()}, nil
		})

	reg("directory_list", "List non-sensitive files inside an approved directory.",
		objectSchema(map[string]any{"path": stringProp("Approved directory path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			canon, _, err := e.docIntel.AuthorizePath(ctx, args.Path, false)
			if err != nil {
				return nil, err
			}
			entries, err := os.ReadDir(canon)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, min(len(entries), 100))
			for _, ent := range entries {
				if isSensitiveDocPath(ent.Name()) {
					continue
				}
				info, err := ent.Info()
				if err != nil {
					continue
				}
				items = append(items, map[string]any{"name": ent.Name(), "isDir": ent.IsDir(), "sizeBytes": info.Size(), "modifiedAt": info.ModTime().UTC()})
				if len(items) >= 100 {
					break
				}
			}
			return items, nil
		})

	reg("document_read", "Parse and return bounded extracted text and metadata for an approved document.",
		objectSchema(map[string]any{"path": stringProp("Approved document path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			doc, err := e.docIntel.ReadFilePreview(ctx, args.Path)
			if err != nil {
				return nil, err
			}
			return map[string]any{"name": doc.Name, "format": doc.Format, "pageCount": doc.PageCount, "tables": len(doc.Tables), "warnings": doc.Warnings, "untrusted": true, "excerpt": safeMemoryText(doc.ExtractedText, 4000)}, nil
		})

	reg("document_search", "Hybrid full-text and semantic search across indexed documents.",
		objectSchema(map[string]any{"query": stringProp("Search query")}, "query"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.Search(ctx, DocSearchFilter{Query: args.Query, Limit: 10})
		})

	reg("document_question_answer", "Answer a question grounded in indexed document chunks with citations.",
		objectSchema(map[string]any{"question": stringProp("Question about indexed documents")}, "question"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Question string `json:"question"`
			}
			_ = json.Unmarshal(raw, &args)
			ans, hits, err := e.docIntel.AnswerQuestion(ctx, e.ai, args.Question, nil)
			if err != nil {
				return nil, err
			}
			return map[string]any{"answer": ans, "citations": hits, "untrustedSources": true}, nil
		})

	reg("spreadsheet_analyze", "Deterministically analyze XLSX/CSV sheets (sum, avg, min, max, duplicates, missing values, formulas).",
		objectSchema(map[string]any{"path": stringProp("Approved spreadsheet path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.AnalyzeSpreadsheet(ctx, args.Path)
		})

	reg("repository_inspect", "Inspect an approved software repository (structure, symbols, configs, read-only git status/log).",
		objectSchema(map[string]any{"path": stringProp("Approved repository directory"), "symbol": stringProp("Optional symbol filter")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path   string `json:"path"`
				Symbol string `json:"symbol"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.InspectRepository(ctx, args.Path, args.Symbol)
		})

	reg("duplicate_file_search", "Detect duplicate indexed files by SHA-256 content hash without deleting anything.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (any, error) {
			return e.docIntel.FindDuplicates(ctx)
		})

	reg("storage_analyze", "Analyze storage usage and largest files inside an approved directory.",
		objectSchema(map[string]any{"path": stringProp("Approved directory path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.AnalyzeStorage(ctx, args.Path)
		})

	reg("document_index_status", "Return counts and status of the local document intelligence index.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (any, error) {
			return e.docIntel.Status(ctx), nil
		})

	reg("document_recent_activity", "Return recently accessed or modified indexed documents.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (any, error) {
			return e.docIntel.RecentDocuments(ctx, 10)
		})

	reg("document_summarize", "Return a bounded summary of a document's indexed content or preview.",
		objectSchema(map[string]any{"path": stringProp("Approved document path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			doc, err := e.docIntel.ReadFilePreview(ctx, args.Path)
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(doc.ExtractedText) == "" {
				return nil, errors.New("no extractable text found in document")
			}
			return map[string]any{"filename": doc.Name, "format": doc.Format, "pages": doc.PageCount, "summary": safeMemoryText(doc.ExtractedText, 1200)}, nil
		})

	reg("document_extract_tables", "Extract structured tables from a PDF, DOCX, XLSX, CSV, or PPTX file.",
		objectSchema(map[string]any{"path": stringProp("Approved document path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			doc, err := e.docIntel.ReadFilePreview(ctx, args.Path)
			if err != nil {
				return nil, err
			}
			return map[string]any{"filename": doc.Name, "tableCount": len(doc.Tables), "tables": doc.Tables}, nil
		})

	reg("document_compare", "Compare metadata and top matching excerpts between two indexed documents.",
		objectSchema(map[string]any{"first_path": stringProp("First document path"), "second_path": stringProp("Second document path")}, "first_path", "second_path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				First  string `json:"first_path"`
				Second string `json:"second_path"`
			}
			_ = json.Unmarshal(raw, &args)
			d1, err := e.docIntel.ReadFilePreview(ctx, args.First)
			if err != nil {
				return nil, err
			}
			d2, err := e.docIntel.ReadFilePreview(ctx, args.Second)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"first":  map[string]any{"name": d1.Name, "format": d1.Format, "pages": d1.PageCount, "size": d1.SizeBytes, "tables": len(d1.Tables)},
				"second": map[string]any{"name": d2.Name, "format": d2.Format, "pages": d2.PageCount, "size": d2.SizeBytes, "tables": len(d2.Tables)},
				"summary": fmt.Sprintf("Compared %s (%d pages, %d bytes) vs %s (%d pages, %d bytes).", d1.Name, d1.PageCount, d1.SizeBytes, d2.Name, d2.PageCount, d2.SizeBytes),
			}, nil
		})

	reg("file_copy", "Copy a file inside approved roots without overwriting unless confirmed.",
		objectSchema(map[string]any{"source": stringProp("Source file path"), "destination": stringProp("Destination path")}, "source", "destination"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Source      string `json:"source"`
				Destination string `json:"destination"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.CopyFile(ctx, args.Source, args.Destination, false)
		})

	reg("file_move", "Move a file inside approved writable roots (requires explicit confirmation).",
		objectSchema(map[string]any{"source": stringProp("Source file path"), "destination": stringProp("Destination path")}, "source", "destination"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Source      string `json:"source"`
				Destination string `json:"destination"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.MoveFile(ctx, args.Source, args.Destination, false)
		})

	reg("folder_create", "Create a folder inside an approved writable root.",
		objectSchema(map[string]any{"path": stringProp("Folder path to create")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.CreateFolder(ctx, args.Path)
		})

	reg("document_create", "Create a txt, md, pdf, docx, xlsx, or pptx document inside an approved writable root (preserves originals).",
		objectSchema(map[string]any{
			"path":    stringProp("Target file path"),
			"format":  stringProp("Document format (txt, md, pdf, docx, xlsx, pptx)"),
			"title":   stringProp("Document title or sheet name"),
			"content": stringProp("Document body or CSV content"),
		}, "path", "content"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args CreateDocRequest
			_ = json.Unmarshal(raw, &args)
			args.OverwriteConfirmed = false
			return e.docIntel.CreateDocument(ctx, args)
		})

	reg("document_render_page", "Render a PDF page to PNG locally via Windows.Data.Pdf.",
		objectSchema(map[string]any{"path": stringProp("Approved PDF path")}, "path"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(raw, &args)
			return e.docIntel.RenderPDFPage(ctx, args.Path, 1, 960)
		})

	reg("document_revisions", "List recent document creation, copy, move, and edit revisions.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (any, error) {
			return e.docIntel.ListRevisions(ctx, 25)
		})

	reg("document_favorites", "List documents marked as favorites with reading progress.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (any, error) {
			return e.docIntel.ListFavorites(ctx)
		})
}
