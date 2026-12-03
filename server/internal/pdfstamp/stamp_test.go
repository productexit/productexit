package pdfstamp

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestConfidentialStampsAPDF(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	conf := model.NewStatelessConfiguration()
	var pdf bytes.Buffer
	if err := api.ImportImages(t.Context(), nil, &pdf, []io.Reader{bytes.NewReader(pngBuf.Bytes())}, pdfcpu.DefaultImportConfig(), conf); err != nil {
		t.Fatal(err)
	}
	in := append([]byte(nil), pdf.Bytes()...)
	out, err := Confidential(t.Context(), in, "Confidential · Priya Shah · 24 Nov 2026")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF")) {
		t.Fatalf("output is not a PDF: %q", out[:min(12, len(out))])
	}
	if bytes.Equal(out, in) {
		t.Fatal("watermark did not change the PDF")
	}
	if _, err := api.ReadAndValidate(t.Context(), bytes.NewReader(out), conf); err != nil {
		t.Fatal(err)
	}
}

func TestOneLineKeepsWinAnsi(t *testing.T) {
	if got := oneLine("Confidential · 名前\nnext"); got != "Confidential · ?? next" {
		t.Fatalf("line = %q", got)
	}
	if oneLine("   ") != "Confidential" {
		t.Fatal("empty line should fall back")
	}
}
