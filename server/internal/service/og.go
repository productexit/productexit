package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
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

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	ogWidth  = 1200
	ogHeight = 630
	ogMargin = 72
)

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

// ogStyleVersion is part of the cache key: bump it when the card's design
// changes so cached cards are redrawn.
const ogStyleVersion = "brand-2"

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

func newOGFaces() (*ogFaces, error) {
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
	if out.title, err = mk(bold, 64); err != nil {
		return nil, err
	}
	if out.body, err = mk(reg, 32); err != nil {
		return nil, err
	}
	if out.small, err = mk(reg, 26); err != nil {
		return nil, err
	}
	if out.big, err = mk(bold, 52); err != nil {
		return nil, err
	}
	if out.bold, err = mk(bold, 28); err != nil {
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

// renderOG draws the 1200x630 card from the fields a visitor without an NDA
// may see. logo may be nil.
func renderOG(d models.ListingDetail, logo image.Image) ([]byte, error) {
	faces, err := newOGFaces()
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, ogWidth, ogHeight))
	fillRect(img, img.Bounds(), ogBg)
	fillRect(img, image.Rect(0, 0, ogWidth, 10), ogBar)

	wordX := ogMargin
	if mark := ogMark(); mark != nil {
		mb := mark.Bounds()
		at := image.Rect(ogMargin, 50, ogMargin+mb.Dx(), 50+mb.Dy())
		draw.Draw(img, at, mark, mb.Min, draw.Over)
		wordX = at.Max.X + 16
	}
	drawText(img, faces.bold, ogText, wordX, 78, "Product Exit")
	label := models.CategoryLabel(d.Category) + " · " + stageText(d.Stage)
	w := font.MeasureString(faces.small, label).Ceil()
	drawText(img, faces.small, ogMuted, ogWidth-ogMargin-w, 78, label)

	// Logo, or a monogram of the name.
	box := image.Rect(ogMargin, 130, ogMargin+120, 250)
	fillRect(img, box, ogPanel)
	if logo != nil {
		xdraw.ApproxBiLinear.Scale(img, box, logo, logo.Bounds(), xdraw.Over, nil)
	} else {
		initial := strings.ToUpper(string([]rune(strings.TrimSpace(d.Name + "?"))[:1]))
		iw := font.MeasureString(faces.title, initial).Ceil()
		drawText(img, faces.title, ogAccent, box.Min.X+(120-iw)/2, box.Min.Y+84, initial)
	}

	textX := ogMargin + 120 + 36
	y := 190
	for _, line := range wrap(faces.title, d.Name, ogWidth-textX-ogMargin, 2) {
		drawText(img, faces.title, ogText, textX, y, line)
		y += 72
	}
	y = max(y, 290)
	if d.Tagline != "" {
		for _, line := range wrap(faces.body, d.Tagline, ogWidth-2*ogMargin, 2) {
			drawText(img, faces.body, ogMuted, ogMargin, y, line)
			y += 44
		}
	}

	// Figures.
	baseY := ogHeight - 150
	fillRect(img, image.Rect(ogMargin, baseY-52, ogWidth-ogMargin, baseY-50), ogPanel)
	x := ogMargin
	if d.Metrics.MRRCents != nil && *d.Metrics.MRRCents > 0 {
		drawText(img, faces.small, ogMuted, x, baseY, "MRR")
		drawText(img, faces.big, ogText, x, baseY+58, moneyText(*d.Metrics.MRRCents, d.Currency))
		x += 340
	}
	askLabel := "Asking price"
	if d.ListingType == models.ListingTypeAuction {
		askLabel = "Starting bid"
	}
	drawText(img, faces.small, ogMuted, x, baseY, askLabel)
	drawText(img, faces.big, ogAccent, x, baseY+58, moneyText(d.AskingPriceCents, d.Currency))

	// Verification badges.
	bx := ogMargin
	for _, v := range d.Verifications {
		if v.Status != "passed" {
			continue
		}
		text := verificationText(v.Kind)
		bw := font.MeasureString(faces.small, text).Ceil() + 32
		fillRect(img, image.Rect(bx, ogHeight-70, bx+bw, ogHeight-30), ogPanel)
		drawText(img, faces.small, ogAccent, bx+16, ogHeight-42, text)
		bx += bw + 14
	}

	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func stageText(stage string) string {
	if stage == models.StagePreRevenue {
		return "Pre-revenue"
	}
	return "Post-revenue"
}

func verificationText(kind string) string {
	switch kind {
	case models.VerificationRevenue:
		return "Revenue verified"
	case models.VerificationCodeScan:
		return "Code scan passed"
	case models.VerificationDomain:
		return "Domain verified"
	}
	return kind
}

// OGImage returns the PNG card for a listing. file is "<listing id>.png".
// The hash covers everything drawn, so an edit or an NDA change replaces the
// cached object. A failed write still returns the PNG.
func (s *SEOService) OGImage(ctx context.Context, file string) ([]byte, error) {
	ref := strings.TrimSuffix(file, ".png")
	if ref == file {
		return nil, apierr.NotFound("Image not found.")
	}
	id, err := s.listings.Resolve(ctx, ref)
	if err != nil {
		return nil, apierr.NotFound("Image not found.")
	}
	d, err := s.listings.Detail(ctx, id, nil)
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	mrr := int64(-1)
	if d.Metrics.MRRCents != nil {
		mrr = *d.Metrics.MRRCents
	}
	_, _ = fmt.Fprint(sum, ogStyleVersion, "|", d.Name, "|", d.Tagline, "|", d.Category, "|", d.Stage, "|", d.AskingPriceCents, "|", d.Currency, "|", d.ListingType, "|", mrr, "|", d.LogoURL)
	for _, v := range d.Verifications {
		_, _ = fmt.Fprint(sum, "|", v.Kind, v.Status)
	}
	key := hex.EncodeToString(sum.Sum(nil))[:16]
	if s.images != nil {
		if b, err := s.images.GetOG(ctx, d.ID.String(), key); err == nil {
			return b, nil
		}
	}
	var logo image.Image
	if d.LogoURL != "" {
		logo = s.loadLogo(ctx, d.ProductID)
	}
	b, err := renderOG(d, logo)
	if err != nil {
		return nil, err
	}
	if s.images != nil {
		_ = s.images.PutOG(ctx, d.ID.String(), key, b)
	}
	return b, nil
}

func (s *SEOService) loadLogo(ctx context.Context, productID uuid.UUID) image.Image {
	if s.images == nil {
		return nil
	}
	for _, ext := range []string{".png", ".jpg", ".webp"} {
		body, err := s.images.GetImage(ctx, storage.PrefixLogos, logoBase(productID)+ext)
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
