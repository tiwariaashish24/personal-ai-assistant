//go:build windows

package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

type windowsOCR struct{}

func platformOCR() OCR { return windowsOCR{} }

func (windowsOCR) Image(ctx context.Context, name string, content []byte) (string, error) {
	result, err := runWindowsOCR(ctx, name, ".png", content, "image", 1)
	if err != nil {
		return "", err
	}
	if len(result.Pages) == 0 {
		return "", errors.New("Windows OCR returned no image page")
	}
	return result.Pages[0].Text, nil
}

func (windowsOCR) PDF(ctx context.Context, name string, content []byte, pageCount int) ([]Page, error) {
	result, err := runWindowsOCR(ctx, name, ".pdf", content, "pdf", pageCount)
	if err != nil {
		return nil, err
	}
	pages := make([]Page, len(result.Pages))
	for index, page := range result.Pages {
		pages[index] = Page{Number: page.Number, Label: fmt.Sprintf("Page %d", page.Number), Text: page.Text, OCRApplied: page.Text != ""}
	}
	return pages, nil
}

type windowsOCRResult struct {
	Pages []struct {
		Number int    `json:"number"`
		Text   string `json:"text"`
	} `json:"pages"`
}

type cappedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (buffer *cappedBuffer) Write(value []byte) (int, error) {
	if len(value)+buffer.buffer.Len() > buffer.limit {
		return 0, errors.New("local OCR output exceeded its size limit")
	}
	return buffer.buffer.Write(value)
}

func runWindowsOCR(ctx context.Context, name, extension string, content []byte, mode string, pageCount int) (windowsOCRResult, error) {
	var result windowsOCRResult
	if err := ctx.Err(); err != nil {
		return result, ErrCancelled
	}
	file, err := os.CreateTemp("", "lisa-document-ocr-*"+extension)
	if err != nil {
		return result, errors.New("could not create a temporary local OCR input")
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return result, errors.New("could not write a temporary local OCR input")
	}
	if err := file.Close(); err != nil {
		return result, errors.New("could not close a temporary local OCR input")
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsOCRScript)
	cmd.Env = append(os.Environ(), "LISA_DOCUMENT_OCR_PATH="+path, "LISA_DOCUMENT_OCR_MODE="+mode, fmt.Sprintf("LISA_DOCUMENT_OCR_MAX_PAGES=%d", pageCount))
	var stdout cappedBuffer
	stdout.limit = 8 << 20
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return result, ErrCancelled
		}
		return result, errors.New("Windows OCR failed to process the selected document")
	}
	if err := json.Unmarshal(stdout.buffer.Bytes(), &result); err != nil {
		return result, errors.New("Windows OCR returned invalid structured output")
	}
	if len(result.Pages) == 0 || len(result.Pages) > MaxPages {
		return result, errors.New("Windows OCR returned an invalid page count")
	}
	for index, page := range result.Pages {
		if page.Number != index+1 {
			return windowsOCRResult{}, errors.New("Windows OCR returned out-of-order page references")
		}
	}
	_ = name
	return result, nil
}

const windowsOCRScript = `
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
  if (-not $task.Wait(120000)) { throw 'Windows OCR action timed out' }
}
function Await-WinRT($operation, $resultType) {
  $task = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($operation))
  if (-not $task.Wait(120000)) { throw 'Windows OCR operation timed out' }
  return $task.Result
}
[void][Windows.Storage.Streams.InMemoryRandomAccessStream, Windows.Storage.Streams, ContentType=WindowsRuntime]
[void][Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
[void][Windows.Media.Ocr.OcrEngine, Windows.Media.Ocr, ContentType=WindowsRuntime]
$ocr = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if (-not $ocr) { throw 'No supported Windows OCR language is configured' }
function Get-TextFromStream($stream) {
  $stream.Seek(0)
  $decoder = Await-WinRT ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
  $bitmap = Await-WinRT ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
  try {
    $recognized = Await-WinRT ($ocr.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
    return [string]$recognized.Text
  } finally { $bitmap.Dispose() }
}
$inputPath = [System.IO.Path]::GetFullPath($env:LISA_DOCUMENT_OCR_PATH)
if (-not [System.IO.File]::Exists($inputPath)) { throw 'OCR input is unavailable' }
$pages = New-Object System.Collections.ArrayList
if ($env:LISA_DOCUMENT_OCR_MODE -eq 'image') {
  $raw = [System.IO.File]::ReadAllBytes($inputPath)
  $stream = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
  $writer = New-Object Windows.Storage.Streams.DataWriter($stream)
  $writer.WriteBytes($raw)
  [void](Await-WinRT ($writer.StoreAsync()) ([uint32]))
  [void](Await-WinRT ($writer.FlushAsync()) ([bool]))
  $text = Get-TextFromStream $stream
  [void]$pages.Add(@{ number = 1; text = $text })
  $writer.Dispose(); $stream.Dispose()
} elseif ($env:LISA_DOCUMENT_OCR_MODE -eq 'pdf') {
  [void][Windows.Data.Pdf.PdfDocument, Windows.Data.Pdf, ContentType=WindowsRuntime]
  [void][Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
  $file = Await-WinRT ([Windows.Storage.StorageFile]::GetFileFromPathAsync($inputPath)) ([Windows.Storage.StorageFile])
  $pdf = Await-WinRT ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])
  $limit = [int]$env:LISA_DOCUMENT_OCR_MAX_PAGES
  if ($pdf.PageCount -lt 1 -or $pdf.PageCount -gt $limit -or $pdf.PageCount -gt 500) { throw 'PDF page count exceeds the OCR limit' }
  for ($i = 0; $i -lt $pdf.PageCount; $i++) {
    $page = $pdf.GetPage([uint32]$i)
    $width = [double]$page.Size.Width; $height = [double]$page.Size.Height
    if ($width -le 0 -or $height -le 0) { $page.Dispose(); throw 'PDF page dimensions are invalid' }
    $scale = [Math]::Min(1.0, [Math]::Min(1800.0 / $width, 2200.0 / $height))
    $options = New-Object Windows.Data.Pdf.PdfPageRenderOptions
    $options.DestinationWidth = [uint32][Math]::Max(1, [Math]::Floor($width * $scale))
    $options.DestinationHeight = [uint32][Math]::Max(1, [Math]::Floor($height * $scale))
    $stream = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
    try {
      Await-WinRTAction ($page.RenderToStreamAsync($stream, $options))
      $text = Get-TextFromStream $stream
      [void]$pages.Add(@{ number = $i + 1; text = $text })
    } finally { $stream.Dispose(); $page.Dispose() }
  }
} else { throw 'Unsupported OCR mode' }
@{ pages = @($pages.ToArray()) } | ConvertTo-Json -Compress -Depth 4
`
