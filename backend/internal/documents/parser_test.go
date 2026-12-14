package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeOCR struct {
	imageText string
	pdfPages  []Page
	imageErr  error
	pdfErr    error
}

func (ocr fakeOCR) Image(context.Context, string, []byte) (string, error) {
	return ocr.imageText, ocr.imageErr
}
func (ocr fakeOCR) PDF(context.Context, string, []byte, int) ([]Page, error) {
	return ocr.pdfPages, ocr.pdfErr
}

func TestParsePlainTextAndMarkdownSections(t *testing.T) {
	parsed, err := Parse(context.Background(), `C:\private\notes.md`, []byte("# Intro\nHello\n\n## Details\nMore text"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Name != "notes.md" || parsed.PageCount != 1 || !parsed.Untrusted {
		t.Fatalf("unexpected document metadata: %+v", parsed)
	}
	if len(parsed.Sections) != 4 || parsed.Sections[0].Heading != "Intro" || parsed.Sections[2].Heading != "Details" {
		t.Fatalf("markdown sections were not preserved: %+v", parsed.Sections)
	}
	if strings.Contains(parsed.ExtractedText, "C:\\private") || !strings.Contains(parsed.ExtractedText, "More text") {
		t.Fatalf("document output leaked the input path or lost text: %q", parsed.ExtractedText)
	}
}

func TestParseCSVJSONAndHTML(t *testing.T) {
	csvDoc, err := Parse(context.Background(), "table.csv", []byte("name,value\nA,10\nB,20\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(csvDoc.Tables) != 1 || len(csvDoc.Tables[0].Rows) != 3 || csvDoc.Tables[0].Rows[2][1].Value != "20" {
		t.Fatalf("CSV table parse = %+v", csvDoc.Tables)
	}
	jsonDoc, err := Parse(context.Background(), "data.json", []byte(`{"items":[1,2],"ok":true}`))
	if err != nil || !strings.Contains(jsonDoc.ExtractedText, `"items"`) {
		t.Fatalf("JSON parse result=%+v err=%v", jsonDoc, err)
	}
	htmlDoc, err := Parse(context.Background(), "page.html", []byte(`<html><head><title>private title</title><script>evil()</script></head><body><h1>Heading</h1><p>Visible text</p><style>.x{}</style></body></html>`))
	if err != nil || strings.Contains(htmlDoc.ExtractedText, "evil") || strings.Contains(htmlDoc.ExtractedText, "private title") || !strings.Contains(htmlDoc.ExtractedText, "Visible text") {
		t.Fatalf("HTML parse result=%+v err=%v", htmlDoc, err)
	}
}

func TestParseUTF16AndMalformedContent(t *testing.T) {
	utf16LE := []byte{0xff, 0xfe, 'h', 0, 'i', 0}
	parsed, err := Parse(context.Background(), "utf16.txt", utf16LE)
	if err != nil || parsed.ExtractedText != "hi\n\n" {
		t.Fatalf("UTF-16 parse result=%+v err=%v", parsed, err)
	}
	if _, err := Parse(context.Background(), "broken.json", []byte(`{"x":`)); err == nil {
		t.Fatal("corrupted JSON was accepted")
	}
	if _, err := Parse(context.Background(), "empty.txt", nil); !errors.Is(err, ErrEmptyDocument) {
		t.Fatalf("empty error = %v", err)
	}
	if _, err := Parse(context.Background(), "old.doc", []byte("legacy")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("legacy Office error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Parse(ctx, "notes.txt", []byte("hello")); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelled parse error = %v", err)
	}
}

func TestParseDOCXSectionsTablesAndEmbeddedImages(t *testing.T) {
	imageBytes := testPNG(t, 2, 2)
	content := zipDocument(t, map[string]string{
		"word/document.xml":            `<w:document xmlns:w="urn:w" xmlns:r="urn:r" xmlns:a="urn:a"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Report title</w:t></w:r></w:p><w:p><w:r><w:t>Paragraph text</w:t></w:r><w:drawing><a:blip r:embed="rImg"/></w:drawing></w:p><w:tbl><w:tr><w:tc><w:p><w:r><w:t>Cell A</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Cell B</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships xmlns="urn:rels"><Relationship Id="rImg" Type="image" Target="media/image1.png"/></Relationships>`,
		"docProps/core.xml":            `<coreProperties xmlns="urn:core"><title>Annual report</title><creator>Sam</creator></coreProperties>`,
	})
	content = zipAdd(t, content, "word/media/image1.png", imageBytes)
	parsed, err := (&Parser{}).Parse(context.Background(), "report.docx", content)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Title != "Annual report" || parsed.Author != "Sam" || len(parsed.Tables) != 1 || parsed.Tables[0].Rows[0][1].Value != "Cell B" {
		t.Fatalf("DOCX structure was not preserved: %+v", parsed)
	}
	if len(parsed.Images) != 1 || parsed.Images[0].Location != "paragraph 2" || parsed.Images[0].MediaType != "image/png" {
		t.Fatalf("DOCX image relationship was not preserved: %+v", parsed.Images)
	}
	if !strings.Contains(parsed.ExtractedText, "Paragraph text") || !strings.Contains(parsed.ExtractedText, "Report title") {
		t.Fatalf("DOCX text was lost: %q", parsed.ExtractedText)
	}
}

func TestParseXLSXSheetsAndCellFormulas(t *testing.T) {
	content := zipDocument(t, map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="urn:r"><sheets><sheet name="Revenue" sheetId="1" r:id="rSheet"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="urn:rels"><Relationship Id="rSheet" Type="worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Quarter</t></is></c><c r="B1" t="inlineStr"><is><t>Total</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>Q1</t></is></c><c r="B2"><f>SUM(B3:B4)</f><v>30</v></c></row></sheetData></worksheet>`,
	})
	parsed, err := (&Parser{}).Parse(context.Background(), "budget.xlsx", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Tables) != 1 || parsed.Tables[0].Name != "Revenue" || parsed.Tables[0].Rows[1][1].Value != "30" || parsed.Tables[0].Rows[1][1].Formula != "SUM(B3:B4)" {
		t.Fatalf("XLSX cells were not preserved: %+v", parsed.Tables)
	}
}

func TestParsePPTXSlidesTablesAndEmbeddedImages(t *testing.T) {
	imageBytes := testPNG(t, 2, 2)
	content := zipDocument(t, map[string]string{
		"ppt/presentation.xml":             `<p:presentation xmlns:p="urn:p" xmlns:r="urn:r"><p:sldIdLst><p:sldId id="1" r:id="rSlide1"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships xmlns="urn:rels"><Relationship Id="rSlide1" Type="slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            `<p:sld xmlns:p="urn:p" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="urn:r"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Overview</a:t></a:r></a:p></p:txBody></p:sp><p:pic><p:blipFill><a:blip r:embed="rImage"/></p:blipFill></p:pic><p:graphicFrame><a:graphic><a:graphicData><a:tbl><a:tr><a:tc><a:txBody><a:p><a:r><a:t>Metric</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>42</a:t></a:r></a:p></a:txBody></a:tc></a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships xmlns="urn:rels"><Relationship Id="rImage" Type="image" Target="../media/chart.png"/></Relationships>`,
	})
	content = zipAdd(t, content, "ppt/media/chart.png", imageBytes)
	parsed, err := (&Parser{}).Parse(context.Background(), "slides.pptx", content)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.PageCount != 1 || parsed.Pages[0].Text != "Overview" || len(parsed.Tables) != 1 || parsed.Tables[0].Rows[0][1].Value != "42" {
		t.Fatalf("PPTX slide/table structure = %+v", parsed)
	}
	if len(parsed.Images) != 1 || parsed.Images[0].Page != 1 {
		t.Fatalf("PPTX embedded image page reference = %+v", parsed.Images)
	}
}

func TestParsePDFPagesAndScannedOCRFallback(t *testing.T) {
	page := testPDFPage(t, "Hello from PDF")
	parsed, err := Parse(context.Background(), "sample.pdf", page)
	if err != nil || parsed.PageCount != 1 || !strings.Contains(parsed.Pages[0].Text, "Hello from PDF") {
		t.Fatalf("PDF parse result=%+v err=%v", parsed, err)
	}
	blankPDF := testPDFPage(t, "")
	parser := &Parser{OCR: fakeOCR{pdfPages: []Page{{Number: 1, Text: "Scanned text", OCRApplied: true}}}}
	ocrParsed, err := parser.Parse(context.Background(), "scan.pdf", blankPDF)
	if err != nil || ocrParsed.Pages[0].Text != "Scanned text" || !ocrParsed.Pages[0].OCRApplied {
		t.Fatalf("PDF OCR fallback result=%+v err=%v", ocrParsed, err)
	}
	if _, err := Parse(context.Background(), "bad.pdf", []byte("%PDF-broken")); err == nil {
		t.Fatal("corrupt PDF was accepted")
	}
}

func TestParseImageUsesLocalOCRAndValidatesDimensions(t *testing.T) {
	content := testPNG(t, 4, 4)
	parser := &Parser{OCR: fakeOCR{imageText: "Invoice total 55"}}
	parsed, err := parser.Parse(context.Background(), "image.png", content)
	if err != nil || parsed.Pages[0].Text != "Invoice total 55" || len(parsed.Images) != 1 || !parsed.Pages[0].OCRApplied {
		t.Fatalf("image OCR result=%+v err=%v", parsed, err)
	}
	if _, err := parser.Parse(context.Background(), "large.png", pngHeader(100_000, 100_000)); err == nil {
		t.Fatal("oversized image dimensions were accepted")
	}
	if _, err := parser.Parse(context.Background(), "large-but-plausible.png", pngHeader(7000, 7000)); err == nil {
		t.Fatal("image above the laptop processing limit was accepted")
	}
}

func TestParseRejectsUnsafeAndOversizedOfficeArchives(t *testing.T) {
	unsafe := zipDocument(t, map[string]string{"../word/document.xml": `<document/>`})
	if _, err := Parse(context.Background(), "bad.docx", unsafe); err == nil {
		t.Fatal("unsafe ZIP path was accepted")
	}
	if _, err := Parse(context.Background(), "large.txt", bytes.Repeat([]byte("x"), MaxInputBytes+1)); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("oversize input error = %v", err)
	}
}

func TestParseFileRequiresManagedTemporaryAttachment(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("do not read"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(context.Background(), "outside.txt", outside); err == nil {
		t.Fatal("parser accepted an arbitrary filesystem path")
	}

	attachmentDir, err := os.MkdirTemp(os.TempDir(), "lisa-document-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(attachmentDir)
	attachmentPath := filepath.Join(attachmentDir, "document.txt")
	if err := os.WriteFile(attachmentPath, []byte("temporary local attachment"), 0o600); err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(context.Background(), "shared.txt", attachmentPath)
	if err != nil || !strings.Contains(parsed.ExtractedText, "temporary local attachment") {
		t.Fatalf("managed attachment parse result=%+v err=%v", parsed, err)
	}
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.White)
		}
	}
	var output bytes.Buffer
	if err := png.Encode(&output, img); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func zipDocument(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for name, content := range parts {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func zipAdd(t *testing.T, existing []byte, name string, content []byte) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(existing), int64(len(existing)))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, existingFile := range reader.File {
		input, err := existingFile.Open()
		if err != nil {
			t.Fatal(err)
		}
		newFile, err := writer.Create(existingFile.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(newFile, input); err != nil {
			t.Fatal(err)
		}
		_ = input.Close()
	}
	newFile, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newFile.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func testPDFPage(t *testing.T, text string) []byte {
	t.Helper()
	stream := ""
	if text != "" {
		stream = fmt.Sprintf("BT /F1 12 Tf 20 100 Td (%s) Tj ET", strings.ReplaceAll(strings.ReplaceAll(text, "\\", "\\\\"), "(", "\\("))
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	var output bytes.Buffer
	output.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for index, object := range objects {
		offsets[index+1] = output.Len()
		fmt.Fprintf(&output, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	xref := output.Len()
	fmt.Fprintf(&output, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for index := 1; index < len(offsets); index++ {
		fmt.Fprintf(&output, "%010d 00000 n \n", offsets[index])
	}
	fmt.Fprintf(&output, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return output.Bytes()
}

func pngHeader(width, height uint32) []byte {
	output := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	chunk := make([]byte, 13)
	binary.BigEndian.PutUint32(chunk[0:4], width)
	binary.BigEndian.PutUint32(chunk[4:8], height)
	chunk[8] = 8
	chunk[9] = 6
	output = appendPNGChunk(output, "IHDR", chunk)
	output = appendPNGChunk(output, "IEND", nil)
	return output
}

func appendPNGChunk(output []byte, name string, content []byte) []byte {
	start := len(output)
	output = append(output, 0, 0, 0, 0)
	binary.BigEndian.PutUint32(output[start:start+4], uint32(len(content)))
	output = append(output, name...)
	output = append(output, content...)
	crc := crc32.ChecksumIEEE(output[start+4:])
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc)
	return append(output, checksum[:]...)
}
