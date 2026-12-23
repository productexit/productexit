package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// PublicSettings are the platform settings anyone may read.
type PublicSettings struct {
	// SuccessFeeBps is the fee on closed deals in basis points (500 = 5%).
	SuccessFeeBps int `json:"successFeeBps"`
	// MinInspectionDays is platform_settings.min_inspection_days: the shortest
	// inspection a counter-offer can ask for. A social channel's is longer.
	MinInspectionDays int `json:"minInspectionDays"`
	// AuctionDurationsDays are the durations a seller can pick for an auction.
	AuctionDurationsDays []int `json:"auctionDurationsDays"`
	// LOIThresholdCents is the offer size at which a letter of intent is required.
	LOIThresholdCents int64 `json:"loiThresholdCents"`
	// LOIThresholds is the same limit in each listing currency at today's rates:
	// an offer of that many cents or more opens a letter of intent. It is 0
	// (every offer does) for a currency with no exchange rate.
	LOIThresholds map[string]int64 `json:"loiThresholds"`
	// EarlyAccessHours is how long new listings are shown to Pro buyers only.
	EarlyAccessHours int `json:"earlyAccessHours"`
	// The free plan's limits.
	FreeSavedSearchLimit int `json:"freeSavedSearchLimit"`
	FreeWatchlistLimit   int `json:"freeWatchlistLimit"`
	// SupportedCurrencies are the currencies a listing can be priced in.
	SupportedCurrencies []string `json:"supportedCurrencies"`
	// FXRatesAsOf is the date of the reference rates behind converted prices, "" until the first refresh.
	FXRatesAsOf string `json:"fxRatesAsOf"`
	// WaitlistMode shows the join-the-waitlist panel in place of the public marketplace.
	WaitlistMode bool `json:"waitlistMode"`
	// EscrowFeePayer is who pays Escrow.com's own fee: buyer, seller or split.
	// It is already published on the fees page.
	EscrowFeePayer string `json:"escrowFeePayer"`
	// PublishRequiresKYC is platform_settings.publish_requires_kyc: a verified
	// identity is needed before a listing can be published.
	PublishRequiresKYC bool `json:"publishRequiresKyc"`
	// ChannelListingsEnabled is platform_settings.channel_listings_enabled:
	// social channels can be listed.
	ChannelListingsEnabled bool `json:"channelListingsEnabled"`
	// ListingReviewMode is platform_settings.listing_review_mode (off,
	// first_listing or all): whether publishing waits for staff review.
	ListingReviewMode string `json:"listingReviewMode"`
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
	var err error
	if out.MinInspectionDays, err = intSetting(ctx, s.pool, "min_inspection_days", 7, 1, 30); err != nil {
		return out, err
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
	if err := repos.GetSetting(ctx, s.pool, "waitlist_mode", &out.WaitlistMode); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, fmt.Errorf("read waitlist_mode: %w", err)
	}
	out.EscrowFeePayer = "buyer"
	if err := repos.GetSetting(ctx, s.pool, "escrow_fee_payer", &out.EscrowFeePayer); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, fmt.Errorf("read escrow_fee_payer: %w", err)
	}
	switch out.EscrowFeePayer {
	case "buyer", "seller", "split":
	default:
		out.EscrowFeePayer = "buyer" // same fallback the escrow flow uses for an unknown value
	}
	if out.ChannelListingsEnabled, err = channelListingsEnabled(ctx, s.pool); err != nil {
		return out, err
	}
	if err := repos.GetSetting(ctx, s.pool, "publish_requires_kyc", &out.PublishRequiresKYC); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, fmt.Errorf("read publish_requires_kyc: %w", err)
	}
	out.ListingReviewMode = models.ReviewOff
	if err := repos.GetSetting(ctx, s.pool, "listing_review_mode", &out.ListingReviewMode); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, fmt.Errorf("read listing_review_mode: %w", err)
	}
	switch out.ListingReviewMode {
	case models.ReviewOff, models.ReviewFirstListing, models.ReviewAll:
	default:
		out.ListingReviewMode = models.ReviewOff // reviewRequired treats an unknown value as off
	}
	rates, err := repos.LoadFXRates(ctx, s.pool)
	if err != nil {
		return out, err
	}
	out.LOIThresholds = limitByCurrency(rates, out.LOIThresholdCents)
	if !rates.AsOf.IsZero() {
		out.FXRatesAsOf = rates.AsOf.Format("2006-01-02")
	}
	return out, nil
}
