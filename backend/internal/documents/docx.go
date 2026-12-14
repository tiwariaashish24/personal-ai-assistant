package documents

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"strings"
)

type docxParagraph struct {
	Style    string
	Text     string
	ImageIDs []string
}

func (paragraph *docxParagraph) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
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
			switch value.Name.Local {
			case "pStyle":
				paragraph.Style = attribute(value.Attr, "val")
			case "t":
				inText = true
			case "tab":
				paragraph.Text += "\t"
			case "br", "cr":
				paragraph.Text += "\n"
			case "blip":
				if embed := attribute(value.Attr, "embed"); embed != "" {
					paragraph.ImageIDs = append(paragraph.ImageIDs, embed)
				}
			}
		case xml.CharData:
			if inText {
				paragraph.Text += string(value)
			}
		case xml.EndElement:
			if value.Name.Local == "t" {
				inText = false
			}
			depth--
		}
	}
	return nil
}

type docxTableXML struct {
	Rows []struct {
		Cells []struct {
			Paragraphs []docxParagraph `xml:"p"`
		} `xml:"tc"`
	} `xml:"tr"`
}

type docxBody struct {
	Parts []docxBodyPart
}

type docxBodyPart struct {
	Paragraph *docxParagraph
	Table     *docxTableXML
}

func (body *docxBody) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "p":
				var paragraph docxParagraph
				if err := decoder.DecodeElement(&paragraph, &value); err != nil {
					return err
				}
				body.Parts = append(body.Parts, docxBodyPart{Paragraph: &paragraph})
			case "tbl":
				var table docxTableXML
				if err := decoder.DecodeElement(&table, &value); err != nil {
					return err
				}
				body.Parts = append(body.Parts, docxBodyPart{Table: &table})
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if value.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

func parseDOCX(ctx context.Context, document *Document, content []byte) error {
	archive, err := openArchive(content)
	if err != nil {
		return err
	}
	xmlBytes, err := archive.read("word/document.xml", 24<<20)
	if err != nil {
		return err
	}
	var root struct {
		Body docxBody `xml:"body"`
	}
	if err := readXML(ctx, xmlBytes, &root); err != nil {
		return fmt.Errorf("DOCX content is malformed: %w", err)
	}
	if len(root.Body.Parts) == 0 {
		return ErrEmptyDocument
	}
	archive.coreProperties(ctx, document)
	relations, err := readRelationships(archive, "word/_rels/document.xml.rels")
	if err != nil {
		return err
	}
	imageLocations := make(map[string]imageLocation)
	currentHeading := ""
	for index, part := range root.Body.Parts {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		if part.Paragraph != nil {
			paragraph := *part.Paragraph
			text := strings.TrimSpace(paragraph.Text)
			if text != "" {
				kind := "paragraph"
				heading := ""
				style := strings.ToLower(paragraph.Style)
				if strings.Contains(style, "heading") || style == "title" || style == "subtitle" {
					kind, heading, currentHeading = "heading", text, text
					text = ""
				}
				if err := document.addSection(kind, heading, text, 0, index+1, index+1); err != nil {
					return err
				}
			}
			for _, relationID := range paragraph.ImageIDs {
				if target := relations[relationID]; target != "" {
					imageLocations[target] = imageLocation{section: currentHeading, description: fmt.Sprintf("paragraph %d", index+1)}
				}
			}
			continue
		}
		if part.Table == nil {
			continue
		}
		rows := make([][]Cell, 0, len(part.Table.Rows))
		var lines []string
		for rowIndex, row := range part.Table.Rows {
			values := make([]Cell, 0, len(row.Cells))
			var line []string
			for column, cell := range row.Cells {
				var paragraphText []string
				for _, paragraph := range cell.Paragraphs {
					paragraphText = append(paragraphText, strings.TrimSpace(paragraph.Text))
					for _, relationID := range paragraph.ImageIDs {
						if target := relations[relationID]; target != "" {
							imageLocations[target] = imageLocation{section: currentHeading, description: fmt.Sprintf("table %d row %d cell %d", len(document.Tables)+1, rowIndex+1, column+1)}
						}
					}
				}
				value := strings.TrimSpace(strings.Join(paragraphText, " "))
				values = append(values, Cell{Reference: fmt.Sprintf("R%dC%d", rowIndex+1, column+1), Value: value})
				line = append(line, value)
			}
			rows = append(rows, values)
			lines = append(lines, strings.Join(line, "\t"))
		}
		if len(rows) == 0 {
			continue
		}
		tableIndex := len(document.Tables) + 1
		if err := document.addSection("table", fmt.Sprintf("Table %d", tableIndex), strings.Join(lines, "\n"), 0, index+1, index+1); err != nil {
			return err
		}
		document.Tables = append(document.Tables, Table{Index: tableIndex, Page: 0, Section: currentHeading, Rows: rows})
	}
	if len(document.Sections) == 0 {
		return ErrEmptyDocument
	}
	archive.extractImages(ctx, document, "word/media/", "", imageLocations)
	if len(document.Images) == 0 && hasArchivePrefix(archive, "word/media/") {
		document.addWarning("Embedded DOCX images were present but were not in a supported raster format or exceeded extraction limits.")
	}
	return nil
}

func readRelationships(archive *archiveParts, part string) (map[string]string, error) {
	if archive.byName[part] == nil {
		return map[string]string{}, nil
	}
	data, err := archive.read(part, 2<<20)
	if err != nil {
		return nil, err
	}
	var root struct {
		Relations []struct {
			ID         string `xml:"Id,attr"`
			Target     string `xml:"Target,attr"`
			TargetMode string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err := readXML(context.Background(), data, &root); err != nil {
		return nil, errors.New("Office relationship metadata is malformed")
	}
	result := make(map[string]string, len(root.Relations))
	base := path.Dir(path.Dir(part))
	for _, relation := range root.Relations {
		if relation.ID == "" || relation.Target == "" || strings.EqualFold(relation.TargetMode, "External") {
			continue
		}
		joined := path.Clean(path.Join(base, relation.Target))
		if strings.HasPrefix(joined, "../") || joined == ".." || strings.HasPrefix(joined, "/") {
			continue
		}
		result[relation.ID] = joined
	}
	return result, nil
}

func attribute(attrs []xml.Attr, name string) string {
	for _, attr := range attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func hasArchivePrefix(archive *archiveParts, prefix string) bool {
	for _, file := range archive.files {
		if strings.HasPrefix(file.Name, prefix) {
			return true
		}
	}
	return false
}
