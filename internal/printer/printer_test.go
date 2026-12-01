package printer

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strings"
	"testing"
)

func TestEnumOSPrintersOnHost(t *testing.T) {
	printers, err := EnumOSPrinters()
	if err != nil {
		t.Fatalf("EnumOSPrinters: %v", err)
	}
	t.Logf("Detected %d OS printers on %s", len(printers), runtime.GOOS)
	for _, p := range printers {
		t.Logf("  - %s (%s) status=%s default=%v", p.Name, p.Kind, p.Status, p.IsDefault)
	}
}

func TestDecodePNGAndText(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	pages, err := DecodeDocumentToImages(context.Background(), buf.Bytes(), "image/png", 150)
	if err != nil {
		t.Fatalf("DecodeDocumentToImages png: %v", err)
	}
	if len(pages) != 1 || pages[0].Bounds().Dx() != 32 {
		t.Fatalf("unexpected decoded PNG pages: %d", len(pages))
	}

	txtPages, err := DecodeDocumentToImages(context.Background(), []byte("Hello Printailcat!"), "text/plain", 150)
	if err != nil {
		t.Fatalf("DecodeDocumentToImages text: %v", err)
	}
	if len(txtPages) != 1 {
		t.Fatalf("expected 1 text page, got %d", len(txtPages))
	}
}

func TestRenderMinimalPDFWithWazeroPDFium(t *testing.T) {
	t.Cleanup(CloseRenderer)

	pdfBytes := buildMinimalPDF("Printailcat Wasm PDF Test")
	pages, err := DecodeDocumentToImages(context.Background(), pdfBytes, "application/pdf", 150)
	if err != nil {
		t.Fatalf("DecodeDocumentToImages PDF: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 rendered PDF page, got %d", len(pages))
	}
	b := pages[0].Bounds()
	if b.Dx() < 100 || b.Dy() < 100 {
		t.Fatalf("unexpected rendered PDF dimensions: %v", b)
	}
	t.Logf("Rendered minimal PDF cleanly in pure Go Wasm: %dx%d", b.Dx(), b.Dy())
}

// buildMinimalPDF constructs a valid single-page PDF 1.4 document with exact xref offsets.
func buildMinimalPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 24 Tf 72 700 Td (%s) Tj ET\n", strings.ReplaceAll(text, ")", `\)`))
	objs := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>\nendobj\n",
		"4 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
		fmt.Sprintf("5 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream),
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, obj := range objs {
		offsets[i+1] = out.Len()
		out.WriteString(obj)
	}
	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefOffset)
	return out.Bytes()
}
