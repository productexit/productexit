package service

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/productexit/productexit/server/internal/models"
)

// TestRenderOGBrand renders a card without a database. Set OG_PREVIEW=<file.png>
// to keep it for a visual check.
func TestRenderOGBrand(t *testing.T) {
	if ogMark() == nil {
		t.Fatal("embedded og_mark.png does not decode; rerun clients/web/scripts/brand-assets.mjs")
	}
	mrr := int64(1_250_000)
	d := models.ListingDetail{
		Name:             "Invoicely",
		Tagline:          "Invoicing and reminders for freelance developers, with Stripe and bank sync.",
		Category:         models.CategoryDeveloperTools,
		Stage:            models.StagePostRevenue,
		ListingType:      models.ListingTypeFixed,
		AskingPriceCents: 42_000_000,
		Currency:         "USD",
		Metrics:          models.ListingMetrics{MRRCents: &mrr},
		Verifications: []models.Verification{
			{Kind: models.VerificationRevenue, Status: "passed"},
			{Kind: models.VerificationDomain, Status: "passed"},
		},
	}
	b, err := renderOG(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, ogWidth, ogHeight) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if p := os.Getenv("OG_PREVIEW"); p != "" {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
