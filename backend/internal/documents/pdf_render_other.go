//go:build !windows

package documents

import (
	"context"
	"errors"
)

type RenderedPDFPage struct {
	Page       int    `json:"page"`
	PageCount  int    `json:"pageCount"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	MediaType  string `json:"mediaType"`
	DataBase64 string `json:"dataBase64"`
}

func RenderPDFPagePNG(_ context.Context, _ string, _, _ int) (RenderedPDFPage, error) {
	return RenderedPDFPage{}, errors.New("local PDF page rendering requires Windows")
}

func OCRImageBytes(_ context.Context, _ string, _ []byte) (string, error) {
	return "", errors.New("local OCR requires Windows")
}
