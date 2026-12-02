package printer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const defaultRenderDPI = 300

var (
	pdfPoolMu sync.Mutex
	pdfPool   pdfium.Pool
)

func getPDFPool() (pdfium.Pool, error) {
	pdfPoolMu.Lock()
	defer pdfPoolMu.Unlock()
	if pdfPool != nil {
		return pdfPool, nil
	}
	p, err := webassembly.Init(webassembly.Config{
		MinIdle:  0,
		MaxIdle:  1,
		MaxTotal: 2,
		Stdout:   io.Discard,
		Stderr:   io.Discard,
		FSConfig: wazero.NewFSConfig(),
	})
	if err != nil {
		return nil, fmt.Errorf("init pdfium wasm pool: %w", err)
	}
	pdfPool = p
	return pdfPool, nil
}

// CloseRenderer shuts down the embedded PDFium WebAssembly pool if initialized.
func CloseRenderer() {
	pdfPoolMu.Lock()
	defer pdfPoolMu.Unlock()
	if pdfPool != nil {
		_ = pdfPool.Close()
		pdfPool = nil
	}
}

// DetectFormat determines MIME type from explicit hint and content sniffing.
func DetectFormat(hint string, data []byte) string {
	clean := strings.ToLower(strings.TrimSpace(strings.Split(hint, ";")[0]))
	if clean != "" && clean != "application/octet-stream" {
		return clean
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf"
	}
	sniff := http.DetectContentType(data)
	sniff = strings.ToLower(strings.TrimSpace(strings.Split(sniff, ";")[0]))
	if sniff == "text/plain" || sniff == "image/png" || sniff == "image/jpeg" || sniff == "image/gif" || sniff == "image/bmp" {
		return sniff
	}
	if clean != "" {
		return clean
	}
	return sniff
}

// DecodeDocumentToImages converts a PDF, image, or plain text document into
// printable page images without relying on external tools or DLLs.
func DecodeDocumentToImages(ctx context.Context, data []byte, mimeType string, dpi int) ([]image.Image, error) {
	if len(data) == 0 {
		return nil, errors.New("empty document payload")
	}
	if dpi <= 0 {
		dpi = defaultRenderDPI
	}

	format := DetectFormat(mimeType, data)
	switch format {
	case "application/pdf":
		return RenderPDFToImages(ctx, data, dpi)
	case "image/png", "image/jpeg", "image/gif", "image/bmp":
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode %s image: %w", format, err)
		}
		return []image.Image{img}, nil
	case "text/plain":
		return renderTextPages(string(data), dpi), nil
	default:
		// Fallback: attempt image decode, then PDF header check.
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			return []image.Image{img}, nil
		}
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			return RenderPDFToImages(ctx, data, dpi)
		}
		return nil, fmt.Errorf("unsupported document format %q", format)
	}
}

// RenderPDFToImages renders all pages of a PDF byte slice into standalone Go RGBA images.
func RenderPDFToImages(_ context.Context, pdfData []byte, dpi int) ([]image.Image, error) {
	if dpi <= 0 {
		dpi = defaultRenderDPI
	}
	if dpi > 600 {
		dpi = 600
	}

	pool, err := getPDFPool()
	if err != nil {
		return nil, err
	}
	inst, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		return nil, fmt.Errorf("acquire pdfium worker: %w", err)
	}
	defer inst.Close()

	docResp, err := inst.OpenDocument(&requests.OpenDocument{
		File: &pdfData,
	})
	if err != nil {
		return nil, fmt.Errorf("open pdf document: %w", err)
	}
	defer func() {
		_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{
			Document: docResp.Document,
		})
	}()

	pageCountResp, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{
		Document: docResp.Document,
	})
	if err != nil {
		return nil, fmt.Errorf("get pdf page count: %w", err)
	}
	if pageCountResp.PageCount <= 0 {
		return nil, errors.New("pdf contains 0 pages")
	}

	pages := make([]image.Image, 0, pageCountResp.PageCount)
	for i := 0; i < pageCountResp.PageCount; i++ {
		rendered, err := inst.RenderPageInDPI(&requests.RenderPageInDPI{
			DPI: dpi,
			Page: requests.Page{
				ByIndex: &requests.PageByIndex{
					Document: docResp.Document,
					Index:    i,
				},
			},
		})
		if err != nil {
			return nil, fmt.Errorf("render pdf page %d: %w", i+1, err)
		}

		// Copy pixel buffer out of Wasm memory before Cleanup releases it.
		src := rendered.Result.RenderedImage
		if src == nil && rendered.Result.Image != nil {
			src = rendered.Result.Image
		}
		cloned := cloneToRGBA(src)
		rendered.Cleanup()
		pages = append(pages, cloned)
	}
	return pages, nil
}

func cloneToRGBA(src image.Image) *image.RGBA {
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Over)
	return dst
}

func renderTextPages(text string, dpi int) []image.Image {
	// Scale to ~150 DPI A4 canvas so basicfont 7x13 remains crisp and readable.
	if dpi < 150 {
		dpi = 150
	}
	width := int(float64(8.27) * float64(dpi))
	height := int(float64(11.69) * float64(dpi))
	marginX := dpi / 2
	marginY := dpi / 2
	lineHeight := 18
	maxCols := (width - 2*marginX) / 7
	if maxCols < 40 {
		maxCols = 40
	}

	rawLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var wrapped []string
	for _, line := range rawLines {
		if len(line) == 0 {
			wrapped = append(wrapped, "")
			continue
		}
		runes := []rune(line)
		for len(runes) > maxCols {
			wrapped = append(wrapped, string(runes[:maxCols]))
			runes = runes[maxCols:]
		}
		wrapped = append(wrapped, string(runes))
	}
	if len(wrapped) == 0 {
		wrapped = []string{""}
	}

	linesPerPage := (height - 2*marginY) / lineHeight
	if linesPerPage < 1 {
		linesPerPage = 1
	}

	var pages []image.Image
	for start := 0; start < len(wrapped); start += linesPerPage {
		end := start + linesPerPage
		if end > len(wrapped) {
			end = len(wrapped)
		}
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.Black),
			Face: basicfont.Face7x13,
		}
		y := marginY + 13
		for _, line := range wrapped[start:end] {
			d.Dot = fixed.P(marginX, y)
			d.DrawString(line)
			y += lineHeight
		}
		pages = append(pages, img)
	}
	return pages
}
