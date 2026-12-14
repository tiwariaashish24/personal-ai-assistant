package documents

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type xlsxCellXML struct {
	Reference string `xml:"r,attr"`
	Type      string `xml:"t,attr"`
	Formula   string `xml:"f"`
	Value     string `xml:"v"`
	Inline    struct {
		Text []string `xml:"t"`
	} `xml:"is"`
}

type xlsxRowXML struct {
	Number int           `xml:"r,attr"`
	Cells  []xlsxCellXML `xml:"c"`
}

func parseXLSX(ctx context.Context, document *Document, content []byte) error {
	archive, err := openArchive(content)
	if err != nil {
		return err
	}
	workbookData, err := archive.read("xl/workbook.xml", 4<<20)
	if err != nil {
		return err
	}
	var workbook struct {
		Sheets []struct {
			Name  string `xml:"name,attr"`
			RelID string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := readXML(ctx, workbookData, &workbook); err != nil {
		return fmt.Errorf("XLSX workbook metadata is malformed: %w", err)
	}
	if len(workbook.Sheets) == 0 || len(workbook.Sheets) > 1024 {
		return errors.New("XLSX workbook contains no sheets or exceeds the 1,024-sheet limit")
	}
	relations, err := readRelationships(archive, "xl/_rels/workbook.xml.rels")
	if err != nil {
		return err
	}
	sharedStrings, err := readSharedStrings(ctx, archive)
	if err != nil {
		return err
	}
	archive.coreProperties(ctx, document)
	totalCells := 0
	for sheetIndex, sheet := range workbook.Sheets {
		if err := ctx.Err(); err != nil {
			return ErrCancelled
		}
		part := relations[sheet.RelID]
		if part == "" {
			return fmt.Errorf("XLSX sheet %q has no safe relationship target", sheet.Name)
		}
		sheetData, readErr := archive.read(part, 32<<20)
		if readErr != nil {
			return fmt.Errorf("could not read XLSX sheet %q: %w", safeName(sheet.Name), readErr)
		}
		var parsed struct {
			Rows []xlsxRowXML `xml:"sheetData>row"`
		}
		if err := readXML(ctx, sheetData, &parsed); err != nil {
			return fmt.Errorf("XLSX sheet %q is malformed: %w", safeName(sheet.Name), err)
		}
		if len(parsed.Rows) > 100_000 {
			return fmt.Errorf("XLSX sheet %q exceeds the 100,000-row limit", safeName(sheet.Name))
		}
		rows := make([][]Cell, 0, len(parsed.Rows))
		textRows := make([]string, 0, len(parsed.Rows))
		for _, row := range parsed.Rows {
			if err := ctx.Err(); err != nil {
				return ErrCancelled
			}
			totalCells += len(row.Cells)
			if totalCells > 1_000_000 || len(row.Cells) > 1000 {
				return errors.New("XLSX workbook exceeds the 1,000,000-cell or 1,000-column processing limit")
			}
			cells := make([]Cell, 0, len(row.Cells))
			values := make([]string, 0, len(row.Cells))
			for _, cell := range row.Cells {
				value := cell.Value
				switch cell.Type {
				case "s":
					index, parseErr := strconv.Atoi(strings.TrimSpace(cell.Value))
					if parseErr != nil || index < 0 || index >= len(sharedStrings) {
						return fmt.Errorf("XLSX sheet %q contains an invalid shared-string reference", safeName(sheet.Name))
					}
					value = sharedStrings[index]
				case "inlineStr":
					value = strings.Join(cell.Inline.Text, "")
				case "b":
					if value == "1" {
						value = "TRUE"
					} else if value == "0" {
						value = "FALSE"
					}
				case "e":
					value = "[Excel error: " + value + "]"
				}
				cells = append(cells, Cell{Reference: cell.Reference, Value: value, Formula: cell.Formula})
				values = append(values, value)
			}
			rows = append(rows, cells)
			textRows = append(textRows, strings.Join(values, "\t"))
		}
		if len(rows) == 0 {
			document.addWarning(fmt.Sprintf("XLSX sheet %q has no populated rows.", safeName(sheet.Name)))
			continue
		}
		name := safeName(sheet.Name)
		if err := document.addSection("spreadsheet", name, strings.Join(textRows, "\n"), 0, 1, len(rows)); err != nil {
			return err
		}
		document.Tables = append(document.Tables, Table{Index: sheetIndex + 1, Name: name, Section: name, Rows: rows})
	}
	if len(document.Tables) == 0 {
		return ErrEmptyDocument
	}
	archive.extractImages(ctx, document, "xl/media/", "", nil)
	return nil
}

func readSharedStrings(ctx context.Context, archive *archiveParts) ([]string, error) {
	if archive.byName["xl/sharedStrings.xml"] == nil {
		return nil, nil
	}
	data, err := archive.read("xl/sharedStrings.xml", 24<<20)
	if err != nil {
		return nil, err
	}
	var root struct {
		Items []struct {
			Text []string `xml:"t"`
			Runs []struct {
				Text string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := readXML(ctx, data, &root); err != nil {
		return nil, errors.New("XLSX shared strings are malformed")
	}
	if len(root.Items) > 1_000_000 {
		return nil, errors.New("XLSX shared strings exceed the processing limit")
	}
	stringsOut := make([]string, len(root.Items))
	for index, item := range root.Items {
		if err := ctx.Err(); err != nil {
			return nil, ErrCancelled
		}
		if len(item.Runs) > 0 {
			for _, run := range item.Runs {
				stringsOut[index] += run.Text
			}
		} else {
			stringsOut[index] = strings.Join(item.Text, "")
		}
	}
	return stringsOut, nil
}
