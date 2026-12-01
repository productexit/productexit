package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/repos"
)

// PublicSettings are the platform settings anyone may read.
type PublicSettings struct {
	// SuccessFeeBps is the fee on closed deals in basis points (500 = 5%).
	SuccessFeeBps int `json:"successFeeBps"`
	// AuctionDurationsDays are the durations a seller can pick for an auction.
	AuctionDurationsDays []int `json:"auctionDurationsDays"`
	// LOIThresholdCents is the offer size at which a letter of intent is required.
	LOIThresholdCents int64 `json:"loiThresholdCents"`
	// EarlyAccessHours is how long new listings are shown to Pro buyers only.
	EarlyAccessHours int `json:"earlyAccessHours"`
	// The free plan's limits.
	FreeSavedSearchLimit int `json:"freeSavedSearchLimit"`
	FreeWatchlistLimit   int `json:"freeWatchlistLimit"`
	// SupportedCurrencies are the currencies a listing can be priced in.
	SupportedCurrencies []string `json:"supportedCurrencies"`
	// FXRatesAsOf is the date of the reference rates behind converted prices, "" until the first refresh.
	FXRatesAsOf string `json:"fxRatesAsOf"`
}

// SettingsService reads runtime platform settings.
type SettingsService struct {
	pool *pgxpool.Pool
}

// NewSettingsService creates a SettingsService.
func NewSettingsService(pool *pgxpool.Pool) *SettingsService {
	return &SettingsService{pool: pool}
}

// Public returns the settings exposed to unauthenticated clients.
func (s *SettingsService) Public(ctx context.Context) (PublicSettings, error) {
	var out PublicSettings
	if err := repos.GetSetting(ctx, s.pool, "success_fee_bps", &out.SuccessFeeBps); err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			return out, errors.New("platform setting success_fee_bps is missing")
		}
		return out, fmt.Errorf("read success_fee_bps: %w", err)
	}
	rules, err := loadAuctionRules(ctx, s.pool)
	if err != nil {
		return out, err
	}
	out.AuctionDurationsDays = rules.DurationsDays
	if err := repos.GetSetting(ctx, s.pool, "loi_threshold_cents", &out.LOIThresholdCents); err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			return out, errors.New("platform setting loi_threshold_cents is missing")
		}
		return out, fmt.Errorf("read loi_threshold_cents: %w", err)
	}
	for _, v := range []struct {
		key      string
		fallback int
		dst      *int
	}{
		{"early_access_hours", 48, &out.EarlyAccessHours},
		{"free_saved_search_limit", 3, &out.FreeSavedSearchLimit},
		{"free_watchlist_limit", 25, &out.FreeWatchlistLimit},
	} {
		if *v.dst, err = freeLimit(ctx, s.pool, v.key, v.fallback); err != nil {
			return out, fmt.Errorf("read %s: %w", v.key, err)
		}
	}
	if out.SupportedCurrencies, err = supportedCurrencies(ctx, s.pool); err != nil {
		return out, err
	}
	rates, err := repos.LoadFXRates(ctx, s.pool)
	if err != nil {
		return out, err
	}
	if !rates.AsOf.IsZero() {
		out.FXRatesAsOf = rates.AsOf.Format("2006-01-02")
	}
	return out, nil
}
