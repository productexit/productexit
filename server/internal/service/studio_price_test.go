package service

import (
	"errors"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

func TestCheckPriceDrop(t *testing.T) {
	live := models.StudioListing{Status: models.ListingPublished, ListingType: models.ListingTypeFixed, AskingPriceCents: 100000, Currency: "USD"}
	auction := live
	auction.ListingType = models.ListingTypeAuction
	draft := live
	draft.Status = models.ListingDraft
	cases := []struct {
		name string
		l    models.StudioListing
		in   LowerPriceInput
		code string
	}{
		{"ok", live, LowerPriceInput{AskingPriceCents: 90000}, ""},
		{"ok same currency", live, LowerPriceInput{AskingPriceCents: 90000, Currency: "usd"}, ""},
		{"same price", live, LowerPriceInput{AskingPriceCents: 100000}, "PRICE_NOT_LOWER"},
		{"increase", live, LowerPriceInput{AskingPriceCents: 110000}, "PRICE_NOT_LOWER"},
		{"zero", live, LowerPriceInput{AskingPriceCents: 0}, "VALIDATION_FAILED"},
		{"currency", live, LowerPriceInput{AskingPriceCents: 90000, Currency: "EUR"}, "CURRENCY_MISMATCH"},
		{"auction", auction, LowerPriceInput{AskingPriceCents: 90000}, "PRICE_LOCKED_AUCTION"},
		{"draft", draft, LowerPriceInput{AskingPriceCents: 90000}, "LISTING_NOT_LIVE"},
	}
	for _, c := range cases {
		err := checkPriceDrop(c.l, c.in)
		if c.code == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		var ae *apierr.Error
		if !errors.As(err, &ae) || ae.Code != c.code {
			t.Errorf("%s: got %v, want %s", c.name, err, c.code)
		}
	}
}
