package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"path/filepath"
	"strings"
)

type archiveParts struct {
	byName map[string]*zip.File
	files  []*zip.File
}

func openArchive(data []byte) (*archiveParts, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("Office document is corrupt or is not a supported Office Open XML package: %w", err)
	}
	if len(reader.File) == 0 || len(reader.File) > MaxArchiveEntries {
		return nil, errors.New("Office document exceeds the archive entry limit or contains no parts")
	}
	parts := &archiveParts{byName: make(map[string]*zip.File, len(reader.File)), files: reader.File}
	var expanded uint64
	for _, file := range reader.File {
		clean := path.Clean(file.Name)
		if strings.HasPrefix(clean, "../") || clean == ".." || strings.HasPrefix(file.Name, "/") || strings.Contains(file.Name, "\\") {
			return nil, errors.New("Office document contains an unsafe archive path")
		}
		if _, exists := parts.byName[file.Name]; exists {
			return nil, errors.New("Office document contains duplicate archive part names")
		}
		if file.UncompressedSize64 > MaxArchiveExpandedSize {
			return nil, errors.New("Office document contains an oversized compressed part")
		}
		expanded += file.UncompressedSize64
		if expanded > MaxArchiveExpandedSize {
			return nil, errors.New("Office document exceeds the 100 MiB expanded content limit")
		}
		parts.byName[file.Name] = file
	}
	return parts, nil
}

func (parts *archiveParts) read(name string, limit int64) ([]byte, error) {
	file := parts.byName[name]
	if file == nil {
		return nil, fmt.Errorf("required Office document part is missing: %s", path.Base(name))
	}
	if file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("Office document part exceeds the %d-byte limit", limit)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, errors.New("could not open an Office document part")
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, errors.New("could not read an Office document part")
	}
	if int64(len(content)) > limit || uint64(len(content)) != file.UncompressedSize64 {
		return nil, errors.New("Office document part has invalid or oversized content")
	}
	return content, nil
}

func (parts *archiveParts) coreProperties(ctx context.Context, document *Document) {
	data, err := parts.read("docProps/core.xml", 512<<10)
	if err != nil {
		return
	}
	var core struct {
		Title   string `xml:"title"`
		Creator string `xml:"creator"`
	}
	if readXML(ctx, data, &core) == nil {
		document.Title = strings.TrimSpace(core.Title)
		document.Author = strings.TrimSpace(core.Creator)
	}
}

func (parts *archiveParts) extractImages(ctx context.Context, document *Document, imagePrefix, section string, locations map[string]imageLocation) {
	used := 0
	for _, file := range parts.files {
		if err := ctx.Err(); err != nil {
			document.addWarning("Image extraction was cancelled; some embedded images may be missing.")
			return
		}
		if !strings.HasPrefix(file.Name, imagePrefix) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(file.Name))
		mediaType := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}[ext]
		if mediaType == "" {
			continue
		}
		if file.UncompressedSize64 > 4<<20 || used+int(file.UncompressedSize64) > MaxExtractedImageBytes {
			document.addWarning("Some embedded images were omitted because the in-memory image extraction limit was reached.")
			continue
		}
		data, err := parts.read(file.Name, 4<<20)
		if err != nil {
			document.addWarning("An embedded image could not be read safely.")
			continue
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 30_000 || config.Height > 30_000 || int64(config.Width)*int64(config.Height) > maxImagePixels {
			clear(data)
			document.addWarning("An embedded image had an invalid or excessive pixel size and was omitted.")
			continue
		}
		digest := sha256.Sum256(data)
		location := locations[file.Name]
		imageID := hex.EncodeToString(digest[:8])
		document.Images = append(document.Images, Image{
			ID: imageID, PartName: file.Name, MediaType: mediaType, SizeBytes: len(data),
			SHA256: hex.EncodeToString(digest[:]), Page: location.page,
			Section: firstNonEmpty(location.section, section), Location: location.description,
			DataBase64: base64.StdEncoding.EncodeToString(data),
		})
		used += len(data)
		clear(data)
	}
}

type imageLocation struct {
	page        int
	section     string
	description string
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
