package service

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/repos"
)

// defaultCurrencies is used until platform_settings.supported_currencies is set.
// It matches what Escrow.com settles.
var defaultCurrencies = []string{"USD", "EUR", "GBP", "AUD", "CAD"}

// supportedCurrencies lists the currencies a listing can be priced in: the
// platform setting, limited to what Escrow.com can settle, since a listing that
// Escrow.com cannot settle would strand the deal.
func supportedCurrencies(ctx context.Context, db repos.DBTX) ([]string, error) {
	var list []string
	if err := repos.GetSetting(ctx, db, "supported_currencies", &list); err != nil {
		if !errors.Is(err, repos.ErrNotFound) {
			return nil, err
		}
		list = defaultCurrencies
	}
	out := []string{}
	for _, c := range list {
		c = strings.ToUpper(strings.TrimSpace(c))
		if _, ok := escrowcom.Currency(c); ok && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// limitByCurrency restates a platform limit in US cents in every currency a
// listing can have, for pages that show or pre-check it. 0 means the currency
// has no exchange rate, where the server treats every amount as over the limit.
func limitByCurrency(rates fx.Rates, limitCents int64) map[string]int64 {
	out := make(map[string]int64, len(defaultCurrencies))
	for _, c := range defaultCurrencies {
		out[c] = rates.FromUSDLimit(limitCents, c)
	}
	return out
}

// checkCurrency normalises a currency code and checks that listings may use it.
func checkCurrency(ctx context.Context, db repos.DBTX, raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	list, err := supportedCurrencies(ctx, db)
	if err != nil {
		return "", err
	}
	if slices.Contains(list, code) {
		return code, nil
	}
	return "", apierr.Validation("Choose a currency listings can be priced in: " + strings.Join(list, ", ") + ".")
}

// checkOfferCurrency rejects an offer or bid that names a currency other than the
// listing's. Offers and bids are always in the listing currency, so a mismatch
// is a client error, not something to convert silently. An empty value is
// accepted and means the listing currency.
func checkOfferCurrency(listingCurrency, requested string) error {
	requested = strings.TrimSpace(requested)
	if requested == "" || strings.EqualFold(requested, listingCurrency) {
		return nil
	}
	return apierr.New(http.StatusUnprocessableEntity, "CURRENCY_MISMATCH",
		"Offers and bids are in the listing's currency, "+listingCurrency+".")
}

// displayAmount converts a price for display. It returns nil when no rate is
// known, so the caller shows the original price only.
func displayAmount(rates fx.Rates, cents int64, from, to string) *int64 {
	if from == to {
		return nil
	}
	v, ok := rates.Convert(cents, from, to)
	if !ok {
		return nil
	}
	return &v
}
