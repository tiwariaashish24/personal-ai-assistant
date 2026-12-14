//go:build !windows

package documents

import "context"

type unavailableOCR struct{}

func platformOCR() OCR { return nil }

func (unavailableOCR) Image(context.Context, string, []byte) (string, error) {
	return "", nil
}

func (unavailableOCR) PDF(context.Context, string, []byte, int) ([]Page, error) {
	return nil, nil
}
