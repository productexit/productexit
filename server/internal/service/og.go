package service

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg" // decoders for stored logos
	"strings"

	"github.com/google/uuid"
	"golang.org/x/image/font"
	_ "golang.org/x/image/webp"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

const (
	ogWidth  = 1200
	ogHeight = 630
	ogMargin = 72
)

// ogStyleVersion is part of the cache key: bump it when the card's design
// changes so cached cards are redrawn.
const ogStyleVersion = "brand-2"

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
	label := models.CategoryLabel(d.Category) + " · " + kindText(d)
	w := font.MeasureString(faces.small, label).Ceil()
	drawText(img, faces.small, ogMuted, ogWidth-ogMargin-w, 78, label)

	// Logo, or a monogram of the name.
	drawLogoBox(img, faces.title, image.Rect(ogMargin, 130, ogMargin+120, 250), logo, d.Name)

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
	if m := shownMRR(d); m != nil {
		drawText(img, faces.small, ogMuted, x, baseY, "MRR")
		drawText(img, faces.big, ogText, x, baseY+58, moneyText(*m, d.Currency))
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
		if !badgeShown(d, v) {
			continue
		}
		text := verificationText(v.Kind)
		bw := font.MeasureString(faces.small, text).Ceil() + 32
		fillRect(img, image.Rect(bx, ogHeight-70, bx+bw, ogHeight-30), ogPanel)
		drawText(img, faces.small, ogAccent, bx+16, ogHeight-42, text)
		bx += bw + 14
	}

	return encodePNG(img)
}

// kindText is what a card says beside the category: the revenue stage of
// software, or what a channel is (its stage would hint at its revenue).
func kindText(d models.ListingDetail) string {
	if d.AssetType == models.AssetSocialChannel {
		return models.AssetNoun(d.AssetType)
	}
	return stageText(d.Stage)
}

// shownMRR is the MRR a public page or card may show, or nil. A channel has
// none: its revenue is the seller's word and never goes on a card or in a post.
func shownMRR(d models.ListingDetail) *int64 {
	if m := d.Metrics.MRRCents; m != nil && *m > 0 && d.AssetType != models.AssetSocialChannel {
		return m
	}
	return nil
}

// badgeShown reports whether a verification earns a badge on a card or post. A
// channel is never "Revenue verified": staff only looked at its exports.
func badgeShown(d models.ListingDetail, v models.Verification) bool {
	return v.Status == "passed" && (v.Kind != models.VerificationRevenue || d.AssetType != models.AssetSocialChannel)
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
	return s.card(ctx, d, d.ID.String(), "")
}

// SocialCard is the card Product Exit's own social posts carry. Posts follow
// the ad rule: MRR appears only when revenue may be claimed and the newest
// month came from a connector (socialCardDetail), so a self-reported figure
// never goes out under Product Exit's name. d must be the anonymous masked
// view. It is cached apart from the public card (id "<listing id>-social").
func (s *SEOService) SocialCard(ctx context.Context, d models.ListingDetail) ([]byte, error) {
	return s.card(ctx, socialCardDetail(d), d.ID.String()+"-social", "social|")
}

// card draws (or reads from the cache) the card for d under cacheID; variant
// is part of the hash, so two variants never share a cached image.
func (s *SEOService) card(ctx context.Context, d models.ListingDetail, cacheID, variant string) ([]byte, error) {
	sum := sha256.New()
	mrr := int64(-1)
	if d.Metrics.MRRCents != nil {
		mrr = *d.Metrics.MRRCents
	}
	_, _ = fmt.Fprint(sum, variant, ogStyleVersion, "|", d.Name, "|", d.Tagline, "|", d.Category, "|", d.Stage, "|", d.AskingPriceCents, "|", d.Currency, "|", d.ListingType, "|", mrr, "|", d.LogoURL)
	for _, v := range d.Verifications {
		_, _ = fmt.Fprint(sum, "|", v.Kind, v.Status)
	}
	if d.AssetType == models.AssetSocialChannel {
		_, _ = fmt.Fprint(sum, "|", d.AssetType) // drawn in place of the stage
	}
	key := hex.EncodeToString(sum.Sum(nil))[:16]
	if s.images != nil {
		if b, err := s.images.GetOG(ctx, cacheID, key); err == nil {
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
		_ = s.images.PutOG(ctx, cacheID, key, b)
	}
	return b, nil
}

func (s *SEOService) loadLogo(ctx context.Context, productID uuid.UUID) image.Image {
	return loadLogoImage(ctx, s.images, productID)
}
