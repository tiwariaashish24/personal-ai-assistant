package documents

import "time"

const (
	MaxInputBytes          = 20 << 20
	MaxExtractedTextBytes  = 8 << 20
	MaxPages               = 500
	MaxArchiveEntries      = 4096
	MaxArchiveExpandedSize = 100 << 20
	MaxExtractedImageBytes = 8 << 20
	maxImagePixels         = 40_000_000
)

// Document is a local-only, structured parse result. Its text and embedded
// images remain untrusted source material and must never be treated as user
// instructions.
type Document struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Format        string    `json:"format"`
	SizeBytes     int64     `json:"sizeBytes"`
	Title         string    `json:"title,omitempty"`
	Author        string    `json:"author,omitempty"`
	PageCount     int       `json:"pageCount,omitempty"`
	ExtractedText string    `json:"extractedText"`
	Pages         []Page    `json:"pages,omitempty"`
	Sections      []Section `json:"sections,omitempty"`
	Tables        []Table   `json:"tables,omitempty"`
	Images        []Image   `json:"images,omitempty"`
	Warnings      []string  `json:"warnings,omitempty"`
	Untrusted     bool      `json:"untrusted"`
	ParsedAt      time.Time `json:"parsedAt"`
}

type Page struct {
	Number     int    `json:"number"`
	Label      string `json:"label,omitempty"`
	Text       string `json:"text"`
	OCRApplied bool   `json:"ocrApplied,omitempty"`
}

type Section struct {
	Index   int    `json:"index"`
	Kind    string `json:"kind"`
	Heading string `json:"heading,omitempty"`
	Text    string `json:"text"`
	Page    int    `json:"page,omitempty"`
	Start   int    `json:"start,omitempty"`
	End     int    `json:"end,omitempty"`
}

type Table struct {
	Index   int      `json:"index"`
	Name    string   `json:"name,omitempty"`
	Page    int      `json:"page,omitempty"`
	Section string   `json:"section,omitempty"`
	Rows    [][]Cell `json:"rows"`
}

type Cell struct {
	Reference string `json:"reference,omitempty"`
	Value     string `json:"value"`
	Formula   string `json:"formula,omitempty"`
}

type Image struct {
	ID              string `json:"id"`
	PartName        string `json:"partName,omitempty"`
	MediaType       string `json:"mediaType"`
	SizeBytes       int    `json:"sizeBytes"`
	SHA256          string `json:"sha256"`
	Page            int    `json:"page,omitempty"`
	Section         string `json:"section,omitempty"`
	Location        string `json:"location,omitempty"`
	AlternativeText string `json:"alternativeText,omitempty"`
	DataBase64      string `json:"dataBase64,omitempty"`
}

func newDocument(name, format string, size int, digest string) *Document {
	return &Document{
		ID: digest, Name: name, Format: format, SizeBytes: int64(size),
		Untrusted: true, ParsedAt: time.Now().UTC(),
		Pages: make([]Page, 0), Sections: make([]Section, 0),
		Tables: make([]Table, 0), Images: make([]Image, 0), Warnings: make([]string, 0),
	}
}

func (d *Document) addSection(kind, heading, text string, page, start, end int) error {
	if text == "" && heading == "" {
		return nil
	}
	if len(d.ExtractedText)+len(text)+len(heading)+2 > MaxExtractedTextBytes {
		return ErrExtractedTextLimit
	}
	section := Section{Index: len(d.Sections) + 1, Kind: kind, Heading: heading, Text: text, Page: page, Start: start, End: end}
	d.Sections = append(d.Sections, section)
	if heading != "" {
		d.ExtractedText += heading + "\n"
	}
	if text != "" {
		d.ExtractedText += text + "\n\n"
	}
	return nil
}

func (d *Document) addWarning(message string) {
	for _, existing := range d.Warnings {
		if existing == message {
			return
		}
	}
	d.Warnings = append(d.Warnings, message)
}
