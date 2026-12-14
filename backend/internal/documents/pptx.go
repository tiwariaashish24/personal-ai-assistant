package documents

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
)

const drawingMLNamespace = "http://schemas.openxmlformats.org/drawingml/2006/main"

type pptxParagraph struct{ Text string }

func (paragraph *pptxParagraph) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	depth := 1
	inText := false
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if value.Name.Local == "t" && value.Name.Space == drawingMLNamespace {
				inText = true
			}
			if (value.Name.Local == "br" || value.Name.Local == "spcAft") && value.Name.Space == drawingMLNamespace {
				paragraph.Text += "\n"
			}
		case xml.CharData:
			if inText {
				paragraph.Text += string(value)
			}
		case xml.EndElement:
			if value.Name.Local == "t" && value.Name.Space == drawingMLNamespace {
				inText = false
			}
			depth--
		}
	}
	return nil
}

type pptxTableXML struct {
	Rows []struct {
		Cells []struct {
			Paragraphs []pptxParagraph `xml:"txBody>p"`
		} `xml:"tc"`
	} `xml:"tr"`
}

type pptxSlideContent struct {
	Paragraphs []pptxParagraph
	Tables     []pptxTableXML
	ImageIDs   []string
}

func (content *pptxSlideContent) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			if value.Name.Local == "p" && value.Name.Space == drawingMLNamespace {
				var paragraph pptxParagraph
				if err := decoder.DecodeElement(&paragraph, &value); err != nil {
					return err
				}
				content.Paragraphs = append(content.Paragraphs, paragraph)
				continue
			}
			if value.Name.Local == "tbl" && value.Name.Space == drawingMLNamespace {
				var table pptxTableXML
				if err := decoder.DecodeElement(&table, &value); err != nil {
					return err
				}
				content.Tables = append(content.Tables, table)
				continue
			}
			if value.Name.Local == "blip" {
				if embed := attribute(value.Attr, "embed"); embed != "" {
					content.ImageIDs = append(content.ImageIDs, embed)
				}
			}
		case xml.EndElement:
			if value.Name.Local == start.Name.Local && value.Name.Space == start.Name.Space {
				return nil
			}
		}
	}
}

func parsePPTX(ctx context.Context, document *Document, content []byte) error {
	archive, err := openArchive(content)
	if err != nil {
		return err
	}
	presentationData, err := archive.read("ppt/presentation.xml", 4<<20)
	if err != nil {
		return err
	}
	var presentation struct {
		Slides []struct {
			RelID string `xml:"id,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := readXML(ctx, presentationData, &presentation); err != nil {
		return fmt.Errorf("PPTX presentation metadata is malformed: %w", err)
	}
	if len(presentation.Slides) == 0 || len(presentation.Slides) > MaxPages {
		return ErrTooManyPages
	}
	relations, err := readRelationships(archive, "ppt/_rels/presentation.xml.rels")
	if err != nil {
		return err
	}
	archive.coreProperties(ctx, document)
	imageLocations := make(map[string]imageLocation)
	for pageIndex, slide := range presentation.Slides {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		part := relations[slide.RelID]
		if part == "" {
			return fmt.Errorf("PPTX slide %d has no safe relationship target", pageIndex+1)
		}
		slideData, readErr := archive.read(part, 16<<20)
		if readErr != nil {
			return fmt.Errorf("could not read PPTX slide %d: %w", pageIndex+1, readErr)
		}
		var content pptxSlideContent
		if err := readXML(ctx, slideData, &content); err != nil {
			return fmt.Errorf("PPTX slide %d is malformed: %w", pageIndex+1, err)
		}
		var paragraphTexts []string
		for _, paragraph := range content.Paragraphs {
			text := strings.TrimSpace(strings.ReplaceAll(paragraph.Text, "\u000b", "\n"))
			if text != "" {
				paragraphTexts = append(paragraphTexts, text)
			}
		}
		pageText := strings.Join(paragraphTexts, "\n")
		page := Page{Number: pageIndex + 1, Label: fmt.Sprintf("Slide %d", pageIndex+1), Text: pageText}
		document.Pages = append(document.Pages, page)
		if pageText != "" {
			if err := document.addSection("slide", page.Label, pageText, page.Number, 1, len(content.Paragraphs)); err != nil {
				return err
			}
		}
		for tableIndex, pptTable := range content.Tables {
			rows := make([][]Cell, 0, len(pptTable.Rows))
			var tableText []string
			for rowIndex, row := range pptTable.Rows {
				cells := make([]Cell, 0, len(row.Cells))
				var values []string
				for columnIndex, cell := range row.Cells {
					var paragraphs []string
					for _, paragraph := range cell.Paragraphs {
						paragraphs = append(paragraphs, strings.TrimSpace(paragraph.Text))
					}
					value := strings.TrimSpace(strings.Join(paragraphs, " "))
					cells = append(cells, Cell{Reference: fmt.Sprintf("R%dC%d", rowIndex+1, columnIndex+1), Value: value})
					values = append(values, value)
				}
				rows = append(rows, cells)
				tableText = append(tableText, strings.Join(values, "\t"))
			}
			if len(rows) > 0 {
				name := fmt.Sprintf("Slide %d table %d", pageIndex+1, tableIndex+1)
				if err := document.addSection("table", name, strings.Join(tableText, "\n"), pageIndex+1, 1, len(rows)); err != nil {
					return err
				}
				document.Tables = append(document.Tables, Table{Index: len(document.Tables) + 1, Name: name, Page: pageIndex + 1, Rows: rows})
			}
		}
		slideRelationsPart := strings.TrimSuffix(part, ".xml")
		slideRelationsPart = strings.TrimSuffix(slideRelationsPart, "/")
		if slash := strings.LastIndex(slideRelationsPart, "/"); slash >= 0 {
			slideRelationsPart = slideRelationsPart[:slash] + "/_rels/" + slideRelationsPart[slash+1:] + ".xml.rels"
		}
		slideRelations, _ := readRelationships(archive, slideRelationsPart)
		for _, relationID := range content.ImageIDs {
			if target := slideRelations[relationID]; target != "" {
				imageLocations[target] = imageLocation{page: pageIndex + 1, section: page.Label, description: "slide visual"}
			}
		}
	}
	document.PageCount = len(document.Pages)
	if len(document.Sections) == 0 && len(document.Tables) == 0 {
		return ErrEmptyDocument
	}
	archive.extractImages(ctx, document, "ppt/media/", "", imageLocations)
	if len(document.Images) == 0 && hasArchivePrefix(archive, "ppt/media/") {
		document.addWarning("Some embedded slide images were omitted because they were unsupported or exceeded extraction limits.")
	}
	return nil
}
