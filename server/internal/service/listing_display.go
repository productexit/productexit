package service

import (
	"context"
	"strings"

	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// resolveDisplayFilter applies the viewer's currency to a marketplace filter.
// Price bounds typed in that currency are converted into each listing currency
// with the day's rate. Bounds round in the listings' favour (a minimum up, a
// maximum down), so a listing is never excluded by rounding alone. The returned
// rates are used to convert the prices shown on the results.
func resolveDisplayFilter(ctx context.Context, db repos.DBTX, f repos.ListingFilter) (repos.ListingFilter, fx.Rates, error) {
	if f.Currency == "" {
		return f, fx.Rates{}, nil
	}
	cur, err := checkCurrency(ctx, db, f.Currency)
	if err != nil {
		return f, fx.Rates{}, err
	}
	rates, err := repos.LoadFXRates(ctx, db)
	if err != nil {
		return f, fx.Rates{}, err
	}
	f.Currency = cur
	if f.MinPriceCents == 0 && f.MaxPriceCents == 0 {
		return f, rates, nil
	}
	currencies, err := supportedCurrencies(ctx, db)
	if err != nil {
		return f, fx.Rates{}, err
	}
	ranges := map[string]repos.PriceBounds{}
	for _, c := range currencies {
		var b repos.PriceBounds
		if c == cur {
			b = bounds(f.MinPriceCents, f.MaxPriceCents)
		} else {
			if _, ok := rates.Rate(cur, c); !ok {
				// No rate, so this currency can't be compared. Its listings don't match a price filter.
				continue
			}
			b = convertedBounds(rates, f.MinPriceCents, f.MaxPriceCents, cur, c)
		}
		ranges[c] = b
	}
	f.PriceRanges = ranges
	f.MinPriceCents, f.MaxPriceCents = 0, 0
	return f, rates, nil
}

// bounds turns the 0-means-no-bound inputs into PriceBounds.
func bounds(minCents, maxCents int64) repos.PriceBounds {
	var b repos.PriceBounds
	if minCents > 0 {
		b.Min = &minCents
	}
	if maxCents > 0 {
		b.Max = &maxCents
	}
	return b
}

func convertedBounds(rates fx.Rates, minCents, maxCents int64, from, to string) repos.PriceBounds {
	var b repos.PriceBounds
	if minCents > 0 {
		v, _ := rates.ConvertCeil(minCents, from, to)
		b.Min = &v
	}
	if maxCents > 0 {
		v, _ := rates.ConvertFloor(maxCents, from, to)
		b.Max = &v
	}
	return b
}

// displaySummaries shows each result's price in the viewer's currency. It does nothing without a currency.
func displaySummaries(rates fx.Rates, currency string, listings []models.ListingSummary) {
	if currency == "" {
		return
	}
	for i := range listings {
		l := &listings[i]
		if v := displayAmount(rates, l.PriceNow(), l.Currency, currency); v != nil {
			l.DisplayPriceCents, l.DisplayCurrency = v, currency
		}
	}
}

// ApplyDisplay adds the asking price in the requested currency to a listing
// detail. An unsupported currency is a validation error. A missing rate leaves
// the detail unconverted.
func (s *ListingService) ApplyDisplay(ctx context.Context, d *models.ListingDetail, currency string) error {
	currency = strings.TrimSpace(currency)
	if currency == "" {
		return nil
	}
	cur, err := checkCurrency(ctx, s.pool, currency)
	if err != nil {
		return err
	}
	rates, err := repos.LoadFXRates(ctx, s.pool)
	if err != nil {
		return err
	}
	price := d.AskingPriceCents
	if d.Auction != nil && d.Auction.CurrentBidCents != nil {
		price = *d.Auction.CurrentBidCents
	}
	if v := displayAmount(rates, price, d.Currency, cur); v != nil {
		d.DisplayPriceCents, d.DisplayCurrency = v, cur
	}
	return nil
}
