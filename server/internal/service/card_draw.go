package service

import (
	"bytes"
	"context"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg" // decoders for stored logos
	"image/png"
	"strings"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"

	"github.com/productexit/productexit/server/internal/storage"
)

// Drawing helpers shared by the Open Graph card (og.go) and the boost ad
// creatives (ad_creative.go).

// Brand colours, shared with the default card (clients/web/scripts/brand-assets.mjs):
// the app icon's navy plate, brand-600 for the bar and brand-300 for accents on dark.
var (
	ogBg     = color.RGBA{0x0e, 0x10, 0x24, 0xff}
	ogPanel  = color.RGBA{0x1f, 0x21, 0x45, 0xff}
	ogBar    = color.RGBA{0x5b, 0x2f, 0xe0, 0xff}
	ogAccent = color.RGBA{0xb8, 0xa6, 0xfd, 0xff}
	ogText   = color.RGBA{0xff, 0xff, 0xff, 0xff}
	ogMuted  = color.RGBA{0xa9, 0xa7, 0xc6, 0xff}
)

// ogMarkPNG is the white logo mark, generated from public/brand/mark.svg by
// clients/web/scripts/brand-assets.mjs. Rerun that script when the logo changes.
//
//go:embed og_mark.png
var ogMarkPNG []byte

func ogMark() image.Image {
	m, err := png.Decode(bytes.NewReader(ogMarkPNG))
	if err != nil {
		return nil
	}
	return m
}

type ogFaces struct{ title, body, small, big, bold font.Face }

// newOGFaces is the OG card's type scale.
func newOGFaces() (*ogFaces, error) { return newCardFaces(64, 32, 26, 52, 28) }

// newCardFaces builds a type scale: bold title, regular body and small, bold
// big figures and bold labels, in points at 72 DPI (so points are pixels).
func newCardFaces(title, body, small, big, boldSize float64) (*ogFaces, error) {
	reg, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	mk := func(f *opentype.Font, size float64) (font.Face, error) {
		return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	}
	var out ogFaces
	if out.title, err = mk(bold, title); err != nil {
		return nil, err
	}
	if out.body, err = mk(reg, body); err != nil {
		return nil, err
	}
	if out.small, err = mk(reg, small); err != nil {
		return nil, err
	}
	if out.big, err = mk(bold, big); err != nil {
		return nil, err
	}
	if out.bold, err = mk(bold, boldSize); err != nil {
		return nil, err
	}
	return &out, nil
}

func drawText(img *image.RGBA, face font.Face, c color.Color, x, y int, s string) {
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

// wrap breaks s into at most maxLines lines no wider than width pixels, ending
// the last with an ellipsis when it had to cut.
func wrap(face font.Face, s string, width, maxLines int) []string {
	var lines []string
	cur := ""
	words := strings.Fields(s)
	fits := func(t string) bool { return font.MeasureString(face, t).Ceil() <= width }
	for i, w := range words {
		next := w
		if cur != "" {
			next = cur + " " + w
		}
		switch {
		case fits(next):
			cur = next
		case len(lines) == maxLines-1:
			rest := strings.Join(words[i:], " ")
			if cur != "" {
				rest = cur + " " + rest
			}
			for rest != "" && !fits(rest+"…") {
				r := []rune(rest)
				rest = string(r[:len(r)-1])
			}
			return append(lines, strings.TrimSpace(rest)+"…")
		default:
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func fillRect(img *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// drawLogoBox fills a square panel with the logo, or with the first letter of
// name in the title face when there is no logo.
func drawLogoBox(img *image.RGBA, title font.Face, box image.Rectangle, logo image.Image, name string) {
	fillRect(img, box, ogPanel)
	if logo != nil {
		xdraw.ApproxBiLinear.Scale(img, box, logo, logo.Bounds(), xdraw.Over, nil)
		return
	}
	size := box.Dx()
	initial := strings.ToUpper(string([]rune(strings.TrimSpace(name + "?"))[:1]))
	iw := font.MeasureString(title, initial).Ceil()
	drawText(img, title, ogAccent, box.Min.X+(size-iw)/2, box.Min.Y+size*7/10, initial)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// loadLogoImage reads and decodes a product's stored logo, or nil.
func loadLogoImage(ctx context.Context, images *storage.Images, productID uuid.UUID) image.Image {
	if images == nil {
		return nil
	}
	for _, ext := range []string{".png", ".jpg", ".webp"} {
		body, err := images.GetImage(ctx, storage.PrefixLogos, logoBase(productID)+ext)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(body))
		if err == nil {
			return img
		}
	}
	return nil
}
