//go:build windows

package documents

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// RenderedPDFPage contains a single PDF page rendered locally to PNG via Windows.Data.Pdf.
type RenderedPDFPage struct {
	Page       int    `json:"page"`
	PageCount  int    `json:"pageCount"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	MediaType  string `json:"mediaType"`
	DataBase64 string `json:"dataBase64"`
}

// RenderPDFPagePNG renders a 1-indexed PDF page into a bounded PNG image using WinRT Windows.Data.Pdf.
func RenderPDFPagePNG(ctx context.Context, pdfPath string, pageNumber, maxWidth int) (RenderedPDFPage, error) {
	if pageNumber < 1 {
		pageNumber = 1
	}
	if maxWidth < 320 || maxWidth > 1800 {
		maxWidth = 1024
	}
	if err := ctx.Err(); err != nil {
		return RenderedPDFPage{}, ErrCancelled
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsPDFRenderScript)
	cmd.Env = append(os.Environ(),
		"LISA_PDF_RENDER_PATH="+pdfPath,
		fmt.Sprintf("LISA_PDF_RENDER_PAGE=%d", pageNumber),
		fmt.Sprintf("LISA_PDF_RENDER_MAX_WIDTH=%d", maxWidth),
	)
	var stdout cappedBuffer
	stdout.limit = 12 << 20
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return RenderedPDFPage{}, ErrCancelled
		}
		return RenderedPDFPage{}, fmt.Errorf("Windows PDF page render failed: %s", stderr.String())
	}
	var payload struct {
		Page      int    `json:"page"`
		PageCount int    `json:"pageCount"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		PNG       string `json:"png"`
	}
	if err := json.Unmarshal(stdout.buffer.Bytes(), &payload); err != nil {
		return RenderedPDFPage{}, errors.New("Windows PDF renderer returned invalid output")
	}
	if _, err := base64.StdEncoding.DecodeString(payload.PNG); err != nil {
		return RenderedPDFPage{}, errors.New("Windows PDF renderer returned corrupt PNG data")
	}
	return RenderedPDFPage{
		Page:       payload.Page,
		PageCount:  payload.PageCount,
		Width:      payload.Width,
		Height:     payload.Height,
		MediaType:  "image/png",
		DataBase64: payload.PNG,
	}, nil
}

// OCRImageBytes exposes local Windows OCR for a single image buffer.
func OCRImageBytes(ctx context.Context, name string, data []byte) (string, error) {
	return windowsOCR{}.Image(ctx, name, data)
}

// Unused import guard when changing stderr handling.
var _ = io.Discard

const windowsPDFRenderScript = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -like 'IAsyncOperation*'
})[0]
$asTaskAction = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction'
})[0]
function Await-WinRTAction($operation) {
  $task = $asTaskAction.Invoke($null, @($operation))
  if (-not $task.Wait(60000)) { throw 'PDF render action timed out' }
}
function Await-WinRT($operation, $resultType) {
  $task = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($operation))
  if (-not $task.Wait(60000)) { throw 'PDF render timed out' }
  return $task.Result
}
[void][Windows.Storage.Streams.InMemoryRandomAccessStream, Windows.Storage.Streams, ContentType=WindowsRuntime]
[void][Windows.Data.Pdf.PdfDocument, Windows.Data.Pdf, ContentType=WindowsRuntime]
[void][Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$inputPath = [System.IO.Path]::GetFullPath($env:LISA_PDF_RENDER_PATH)
if (-not [System.IO.File]::Exists($inputPath)) { throw 'PDF file not found' }
$pageIndex = [int]$env:LISA_PDF_RENDER_PAGE - 1
$maxW = [double]$env:LISA_PDF_RENDER_MAX_WIDTH
$file = Await-WinRT ([Windows.Storage.StorageFile]::GetFileFromPathAsync($inputPath)) ([Windows.Storage.StorageFile])
$pdf = Await-WinRT ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])
if ($pageIndex -lt 0 -or $pageIndex -ge [int]$pdf.PageCount) {
  throw "Page number out of range (1..$($pdf.PageCount))"
}
$page = $pdf.GetPage([uint32]$pageIndex)
$w = [double]$page.Size.Width; $h = [double]$page.Size.Height
if ($w -le 0 -or $h -le 0) { $page.Dispose(); throw 'Invalid PDF page dimensions' }
$scale = [Math]::Min(1.5, $maxW / $w)
$destW = [uint32][Math]::Max(1, [Math]::Floor($w * $scale))
$destH = [uint32][Math]::Max(1, [Math]::Floor($h * $scale))
$options = New-Object Windows.Data.Pdf.PdfPageRenderOptions
$options.DestinationWidth = $destW
$options.DestinationHeight = $destH
$stream = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
try {
  Await-WinRTAction ($page.RenderToStreamAsync($stream, $options))
  $size = [uint32]$stream.Size
  $stream.Seek(0)
  $reader = New-Object Windows.Storage.Streams.DataReader($stream)
  [void](Await-WinRT ($reader.LoadAsync($size)) ([uint32]))
  $bytes = New-Object byte[] $size
  $reader.ReadBytes($bytes)
  $reader.Dispose()
  $b64 = [Convert]::ToBase64String($bytes)
  @{ page = ($pageIndex + 1); pageCount = [int]$pdf.PageCount; width = [int]$destW; height = [int]$destH; png = $b64 } | ConvertTo-Json -Compress
} finally {
  $stream.Dispose()
  $page.Dispose()
}
`
