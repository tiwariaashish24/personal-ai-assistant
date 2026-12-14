package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var (
	ErrUnsupportedFormat  = errors.New("unsupported document format")
	ErrEmptyDocument      = errors.New("document is empty")
	ErrDocumentTooLarge   = errors.New("document exceeds the 20 MiB processing limit")
	ErrExtractedTextLimit = errors.New("document text exceeds the 8 MiB extraction limit")
	ErrTooManyPages       = errors.New("document has too many pages; the limit is 500")
	ErrCancelled          = errors.New("document processing was cancelled")
	markdownHeadingRE     = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

type OCR interface {
	Image(context.Context, string, []byte) (string, error)
	PDF(context.Context, string, []byte, int) ([]Page, error)
}

type Parser struct {
	OCR      OCR
	Progress func(string)
}

func NewParser() *Parser {
	return &Parser{OCR: platformOCR()}
}

func (p *Parser) Parse(ctx context.Context, name string, content []byte) (*Document, error) {
	p.report("validating")
	if err := ctx.Err(); err != nil {
		return nil, ErrCancelled
	}
	if len(content) == 0 {
		return nil, ErrEmptyDocument
	}
	if len(content) > MaxInputBytes {
		return nil, ErrDocumentTooLarge
	}
	name = safeName(name)
	extension := strings.ToLower(filepath.Ext(name))
	format, ok := supportedFormats[extension]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, extensionOrNone(extension))
	}
	digest := sha256.Sum256(content)
	document := newDocument(name, format, len(content), hex.EncodeToString(digest[:]))
	p.report("extracting")
	var err error
	switch extension {
	case ".pdf":
		err = p.parsePDF(ctx, document, content)
	case ".docx":
		err = parseDOCX(ctx, document, content)
	case ".xlsx":
		err = parseXLSX(ctx, document, content)
	case ".pptx":
		err = parsePPTX(ctx, document, content)
	case ".png", ".jpg", ".jpeg":
		err = p.parseImage(ctx, document, content)
	case ".csv":
		err = parseCSV(ctx, document, content)
	case ".json":
		err = parseJSON(ctx, document, content)
	case ".html":
		err = parseHTML(ctx, document, content)
	default:
		err = parsePlainText(ctx, document, content, extension == ".md")
	}
	if err != nil {
		return nil, err
	}
	if p.OCR != nil && (extension == ".docx" || extension == ".xlsx" || extension == ".pptx") {
		if err := p.ocrEmbeddedImages(ctx, document); err != nil {
			return nil, err
		}
	}
	p.report("complete")
	if document.PageCount == 0 && len(document.Pages) > 0 {
		document.PageCount = len(document.Pages)
	}
	return document, nil
}

func (p *Parser) ocrEmbeddedImages(ctx context.Context, document *Document) error {
	const maxOfficeImagesForOCR = 4
	count := len(document.Images)
	if count == 0 {
		return nil
	}
	limit := count
	if limit > maxOfficeImagesForOCR {
		limit = maxOfficeImagesForOCR
		document.addWarning("Local OCR was limited to the first four embedded Office images for performance.")
	}
	p.report("ocr")
	for index := 0; index < limit; index++ {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		imageData, err := base64.StdEncoding.DecodeString(document.Images[index].DataBase64)
		if err != nil {
			document.addWarning("An embedded image could not be decoded for local OCR.")
			continue
		}
		text, ocrErr := p.OCR.Image(ctx, document.Images[index].PartName, imageData)
		clear(imageData)
		if ocrErr != nil {
			if ctx.Err() != nil {
				return ErrCancelled
			}
			document.addWarning("Local OCR could not read one or more embedded Office images.")
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		imagePart := document.Images[index]
		location := firstNonEmpty(imagePart.Location, imagePart.Section, fmt.Sprintf("embedded image %d", index+1))
		if err := document.addSection("ocr_image", "Image text: "+location, text, imagePart.Page, index+1, index+1); err != nil {
			return err
		}
	}
	return nil
}

var supportedFormats = map[string]string{
	".pdf": "PDF", ".docx": "DOCX", ".txt": "TXT", ".md": "Markdown",
	".xlsx": "XLSX", ".csv": "CSV", ".pptx": "PPTX", ".png": "PNG",
	".jpg": "JPEG", ".jpeg": "JPEG", ".json": "JSON", ".html": "HTML",
	".go": "Go source", ".js": "JavaScript source", ".cjs": "JavaScript source",
	".mjs": "JavaScript source", ".ts": "TypeScript source", ".tsx": "TypeScript source",
	".jsx": "JavaScript source", ".py": "Python source", ".java": "Java source",
	".cs": "C# source", ".c": "C source", ".h": "C/C++ header",
	".cpp": "C++ source", ".rs": "Rust source", ".sh": "Shell source",
	".ps1": "PowerShell source", ".sql": "SQL source", ".css": "CSS source",
	".xml": "XML", ".yaml": "YAML", ".yml": "YAML",
}

func Parse(ctx context.Context, name string, content []byte) (*Document, error) {
	return NewParser().Parse(ctx, name, content)
}

// ParseFile accepts only the short-lived, app-managed attachment directory so
// this local parser cannot become an arbitrary filesystem read primitive.
func ParseFile(ctx context.Context, name, filePath string) (*Document, error) {
	return ParseFileWithParser(ctx, NewParser(), name, filePath)
}

func ParseFileWithParser(ctx context.Context, parser *Parser, name, filePath string) (*Document, error) {
	if parser == nil {
		parser = NewParser()
	}
	if err := ctx.Err(); err != nil {
		return nil, ErrCancelled
	}
	if !isAttachmentTempFile(filePath) {
		return nil, errors.New("document parser only accepts a selected attachment in LISA's temporary processing directory")
	}
	linkInfo, err := os.Lstat(filePath)
	if err != nil || !linkInfo.Mode().IsRegular() {
		return nil, errors.New("selected attachment is not a regular file")
	}
	resolvedPath, err := filepath.EvalSymlinks(filePath)
	if err != nil || !isAttachmentTempFile(resolvedPath) {
		return nil, errors.New("selected attachment resolves outside LISA's temporary processing directory")
	}
	file, err := os.Open(resolvedPath)
	if err != nil {
		return nil, errors.New("selected attachment is no longer available")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(linkInfo, info) {
		return nil, errors.New("selected attachment is not a regular file")
	}
	if info.Size() <= 0 {
		return nil, ErrEmptyDocument
	}
	if info.Size() > MaxInputBytes {
		return nil, ErrDocumentTooLarge
	}
	if err := ctx.Err(); err != nil {
		return nil, ErrCancelled
	}
	content, err := io.ReadAll(io.LimitReader(file, MaxInputBytes+1))
	if err != nil {
		return nil, errors.New("selected attachment could not be read")
	}
	defer clear(content)
	return parser.Parse(ctx, name, content)
}

func (p *Parser) report(stage string) {
	if p.Progress != nil {
		p.Progress(stage)
	}
}

func isAttachmentTempFile(filePath string) bool {
	absolute, err := filepath.Abs(filePath)
	if err != nil {
		return false
	}
	parent := filepath.Dir(absolute)
	root := filepath.Clean(os.TempDir())
	resolvedParent, parentErr := filepath.EvalSymlinks(parent)
	resolvedRoot, rootErr := filepath.EvalSymlinks(root)
	if parentErr != nil || rootErr != nil {
		return false
	}
	parent = filepath.Clean(resolvedParent)
	root = filepath.Clean(resolvedRoot)
	relative, err := filepath.Rel(root, parent)
	if err != nil || filepath.IsAbs(relative) || strings.Contains(relative, string(filepath.Separator)) || relative == "." {
		return false
	}
	base := filepath.Base(parent)
	if !strings.HasPrefix(base, "lisa-document-") {
		return false
	}
	return true
}

func extensionOrNone(extension string) string {
	if extension == "" {
		return "(no extension)"
	}
	return extension
}

func safeName(value string) string {
	base := filepath.Base(strings.ReplaceAll(value, `\`, "/"))
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, base)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "attachment"
	}
	if len(base) > 240 {
		base = base[:240]
	}
	return base
}

func decodeText(data []byte) (string, error) {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe {
		if len(data)%2 != 0 {
			return "", errors.New("UTF-16 document contains an incomplete code unit")
		}
		units := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i < len(data); i += 2 {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		}
		return string(utf16.Decode(units)), nil
	}
	if len(data) >= 2 && data[0] == 0xfe && data[1] == 0xff {
		if len(data)%2 != 0 {
			return "", errors.New("UTF-16 document contains an incomplete code unit")
		}
		units := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i < len(data); i += 2 {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
		return string(utf16.Decode(units)), nil
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) {
		return "", errors.New("text encoding is not valid UTF-8 or UTF-16")
	}
	return string(data), nil
}

func parsePlainText(ctx context.Context, document *Document, data []byte, markdown bool) error {
	text, err := decodeText(data)
	if err != nil {
		return err
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	document.PageCount = 1
	document.Pages = append(document.Pages, Page{Number: 1, Label: "Document", Text: strings.TrimSpace(text)})
	var paragraph []string
	flush := func(line int) error {
		value := strings.TrimSpace(strings.Join(paragraph, "\n"))
		paragraph = paragraph[:0]
		if value == "" {
			return nil
		}
		kind, heading := "paragraph", ""
		if markdown {
			if match := markdownHeadingRE.FindStringSubmatch(value); match != nil {
				kind, heading = "heading", strings.TrimSpace(match[2])
				value = ""
			}
		}
		return document.addSection(kind, heading, value, 1, line, line)
	}
	start := 1
	for index, line := range lines {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		if strings.TrimSpace(line) == "" {
			if err := flush(index + 1); err != nil {
				return err
			}
			start = index + 2
			continue
		}
		if markdown && markdownHeadingRE.MatchString(line) {
			if err := flush(start); err != nil {
				return err
			}
			paragraph = append(paragraph, line)
			if err := flush(index + 1); err != nil {
				return err
			}
			start = index + 2
			continue
		}
		paragraph = append(paragraph, line)
	}
	if err := flush(start); err != nil {
		return err
	}
	return nil
}

func parseCSV(ctx context.Context, document *Document, data []byte) error {
	text, err := decodeText(data)
	if err != nil {
		return err
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = false
	const maxRows, maxColumns, maxCells = 100_000, 1000, 1_000_000
	rows := make([][]Cell, 0)
	var textualRows []string
	cellCount := 0
	for rowIndex := 0; ; rowIndex++ {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		fields, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return fmt.Errorf("CSV parse failed near row %d: %w", rowIndex+1, readErr)
		}
		if rowIndex >= maxRows || len(fields) > maxColumns || cellCount+len(fields) > maxCells {
			return errors.New("CSV exceeds the processing limit of 100,000 rows, 1,000 columns, or 1,000,000 cells")
		}
		cellCount += len(fields)
		row := make([]Cell, len(fields))
		for column, value := range fields {
			row[column] = Cell{Reference: cellColumnName(column + 1), Value: value}
		}
		rows = append(rows, row)
		textualRows = append(textualRows, strings.Join(fields, "\t"))
	}
	if len(rows) == 0 {
		return ErrEmptyDocument
	}
	joined := strings.Join(textualRows, "\n")
	if err := document.addSection("table", document.Name, joined, 0, 1, len(rows)); err != nil {
		return err
	}
	document.Tables = append(document.Tables, Table{Index: 1, Name: document.Name, Rows: rows})
	return nil
}

func cellColumnName(column int) string {
	var result []byte
	for column > 0 {
		column--
		result = append([]byte{byte('A' + column%26)}, result...)
		column /= 26
	}
	return string(result)
}

func parseJSON(ctx context.Context, document *Document, data []byte) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("JSON parse failed: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("JSON contains more than one top-level value")
	}
	formatted, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON normalization failed: %w", err)
	}
	document.PageCount = 1
	document.Pages = append(document.Pages, Page{Number: 1, Label: "JSON", Text: string(formatted)})
	return document.addSection("structured_data", document.Name, string(formatted), 1, 1, 0)
}

func parseHTML(ctx context.Context, document *Document, data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("HTML is not valid UTF-8")
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("HTML parse failed: %w", err)
	}
	var pieces []string
	var visit func(*html.Node) error
	visit = func(node *html.Node) error {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		if node.Type == html.ElementNode {
			switch strings.ToLower(node.Data) {
			case "script", "style", "noscript", "template", "head":
				return nil
			}
		}
		if node.Type == html.TextNode {
			value := strings.Join(strings.Fields(node.Data), " ")
			if value != "" {
				pieces = append(pieces, value)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return err
	}
	text := strings.Join(pieces, " ")
	if strings.TrimSpace(text) == "" {
		return ErrEmptyDocument
	}
	document.PageCount = 1
	document.Pages = append(document.Pages, Page{Number: 1, Label: "HTML", Text: text})
	return document.addSection("html_text", document.Name, text, 1, 1, 0)
}

func readXML(ctx context.Context, data []byte, value any) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = true
	decoder.Entity = map[string]string{}
	if err := decoder.Decode(value); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return ErrCancelled
		}
		return err
	}
	return nil
}
