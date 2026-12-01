package service

import (
	"errors"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
)

func TestCheckOfferCurrency(t *testing.T) {
	for _, ok := range []string{"", "EUR", "eur", " EUR "} {
		if err := checkOfferCurrency("EUR", ok); err != nil {
			t.Errorf("checkOfferCurrency(EUR, %q) = %v, want nil", ok, err)
		}
	}
	err := checkOfferCurrency("EUR", "USD")
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Code != "CURRENCY_MISMATCH" || ae.Status != 422 {
		t.Fatalf("checkOfferCurrency(EUR, USD) = %v, want 422 CURRENCY_MISMATCH", err)
	}
}

func TestDisplayAmount(t *testing.T) {
	rates, err := fx.New(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), map[string]string{"USD": "1.08"})
	if err != nil {
		t.Fatal(err)
	}
	if v := displayAmount(rates, 10_000, "EUR", "USD"); v == nil || *v != 10_800 {
		t.Errorf("EUR→USD = %v, want 10800", v)
	}
	if v := displayAmount(rates, 10_000, "USD", "USD"); v != nil {
		t.Errorf("same currency should not be converted, got %v", *v)
	}
	if v := displayAmount(rates, 10_000, "EUR", "GBP"); v != nil {
		t.Errorf("a missing rate should leave the price unconverted, got %v", *v)
	}
}

func TestConvertedBoundsRoundInTheListingsFavour(t *testing.T) {
	rates, _ := fx.New(time.Time{}, map[string]string{"USD": "1.08"})
	// 100 USD is 92.5925… EUR: the minimum rounds up and the maximum rounds down.
	b := convertedBounds(rates, 10_000, 10_000, "USD", "EUR")
	if b.Min == nil || *b.Min != 9_260 || b.Max == nil || *b.Max != 9_259 {
		t.Errorf("bounds = min %v max %v", b.Min, b.Max)
	}
	open := bounds(0, 0)
	if open.Min != nil || open.Max != nil {
		t.Error("zero means no bound")
	}
}

func TestPriceNowMatchesMarketplacePrice(t *testing.T) {
	fixed := models.ListingSummary{AskingPriceCents: 500_00}
	if fixed.PriceNow() != 500_00 {
		t.Errorf("fixed price = %d", fixed.PriceNow())
	}
	bid := int64(650_00)
	auction := models.ListingSummary{AskingPriceCents: 400_00, Auction: &models.AuctionSummary{CurrentBidCents: &bid}}
	if auction.PriceNow() != 650_00 {
		t.Errorf("auction with a bid = %d, want the current bid", auction.PriceNow())
	}
	noBids := models.ListingSummary{AskingPriceCents: 400_00, Auction: &models.AuctionSummary{}}
	if noBids.PriceNow() != 400_00 {
		t.Errorf("auction without bids = %d, want the starting bid", noBids.PriceNow())
	}
}
