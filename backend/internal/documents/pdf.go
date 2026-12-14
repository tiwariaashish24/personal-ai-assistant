package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"strings"

	pdfreader "github.com/ledongthuc/pdf"
)

func (parser *Parser) parsePDF(ctx context.Context, document *Document, content []byte) error {
	reader, err := pdfreader.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		if bytes.Contains(content, []byte("/Encrypt")) {
			return errors.New("PDF is password-protected or encrypted. Remove its password in a trusted PDF reader and attach it again.")
		}
		return errors.New("PDF is corrupted or uses an unsupported compression or font encoding.")
	}
	pageCount := reader.NumPage()
	if pageCount <= 0 {
		return ErrEmptyDocument
	}
	if pageCount > MaxPages {
		return ErrTooManyPages
	}
	document.PageCount = pageCount
	if info := reader.Trailer().Key("Info"); !info.IsNull() {
		document.Title = strings.TrimSpace(info.Key("Title").Text())
		document.Author = strings.TrimSpace(info.Key("Author").Text())
	}
	pages := make([]Page, 0, pageCount)
	emptyPages := 0
	for pageNumber := 1; pageNumber <= pageCount; pageNumber++ {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		page := reader.Page(pageNumber)
		if page.V.IsNull() {
			return fmt.Errorf("PDF page %d could not be read", pageNumber)
		}
		text, textErr := page.GetPlainText(nil)
		if textErr != nil {
			return fmt.Errorf("PDF page %d text could not be extracted: %w", pageNumber, textErr)
		}
		if strings.TrimSpace(text) == "" {
			emptyPages++
		}
		pages = append(pages, Page{Number: pageNumber, Label: fmt.Sprintf("Page %d", pageNumber), Text: strings.TrimSpace(text)})
	}
	if emptyPages > 0 && parser.OCR != nil {
		parser.report("ocr")
		oCRPages, ocrErr := parser.OCR.PDF(ctx, document.Name, content, pageCount)
		if ocrErr != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return ErrCancelled
			}
			document.addWarning("Some PDF pages appear to be scans; local Windows OCR could not process them.")
		} else {
			for index := range pages {
				if strings.TrimSpace(pages[index].Text) == "" && index < len(oCRPages) {
					pages[index].Text = strings.TrimSpace(oCRPages[index].Text)
					pages[index].OCRApplied = pages[index].Text != ""
				}
			}
		}
	} else if emptyPages > 0 {
		document.addWarning("Some PDF pages contain no extractable text. Local OCR is unavailable on this platform.")
	}
	for _, page := range pages {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		document.Pages = append(document.Pages, page)
		if page.Text != "" {
			kind := "page"
			if page.OCRApplied {
				kind = "ocr_page"
			}
			if err := document.addSection(kind, page.Label, page.Text, page.Number, 1, 0); err != nil {
				return err
			}
		}
	}
	if document.ExtractedText == "" && len(document.Warnings) == 0 {
		document.addWarning("The PDF contains no extractable text. It may contain only vector outlines or unsupported image content.")
	}
	return nil
}

func (parser *Parser) parseImage(ctx context.Context, document *Document, content []byte) error {
	config, imageFormat, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return errors.New("image is corrupted or uses an unsupported encoding")
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 30_000 || config.Height > 30_000 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return errors.New("image dimensions exceed the 40-megapixel processing limit")
	}
	if !strings.EqualFold(imageFormat, "png") && !strings.EqualFold(imageFormat, "jpeg") {
		return errors.New("image file signature does not match its supported PNG or JPEG extension")
	}
	document.PageCount = 1
	ocrText := ""
	if parser.OCR != nil {
		parser.report("ocr")
		text, ocrErr := parser.OCR.Image(ctx, document.Name, content)
		if ocrErr != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return ErrCancelled
			}
			document.addWarning("Local OCR could not process this image.")
		} else {
			ocrText = strings.TrimSpace(text)
		}
	} else {
		document.addWarning("Local OCR is unavailable on this platform; the image remains attached for visual analysis after explicit authorization.")
	}
	document.Pages = append(document.Pages, Page{Number: 1, Label: "Image", Text: ocrText, OCRApplied: ocrText != ""})
	mediaType := "image/png"
	if imageFormat == "jpeg" {
		mediaType = "image/jpeg"
	}
	if err := addImage(document, document.Name, mediaType, content, 1, "Image", "attached image"); err != nil {
		return err
	}
	if ocrText != "" {
		return document.addSection("ocr_page", "Image text", ocrText, 1, 1, 0)
	}
	return nil
}

func addImage(document *Document, name, mediaType string, content []byte, page int, section, location string) error {
	if len(content) == 0 || len(content) > MaxExtractedImageBytes {
		document.addWarning("Image pixels were not retained because they exceed the local in-memory limit.")
		return nil
	}
	used := 0
	for _, existing := range document.Images {
		used += existing.SizeBytes
	}
	if used+len(content) > MaxExtractedImageBytes {
		document.addWarning("Some document images were omitted because the aggregate in-memory image limit was reached.")
		return nil
	}
	digest := sha256.Sum256(content)
	document.Images = append(document.Images, Image{
		ID: hex.EncodeToString(digest[:8]), PartName: safeName(name), MediaType: mediaType,
		SizeBytes: len(content), SHA256: hex.EncodeToString(digest[:]), Page: page,
		Section: section, Location: location, DataBase64: base64.StdEncoding.EncodeToString(content),
	})
	return nil
}
