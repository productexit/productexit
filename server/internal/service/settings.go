package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/repos"
)

// PublicSettings are the platform settings anyone may read.
type PublicSettings struct {
	// SuccessFeeBps is the fee on closed deals in basis points (500 = 5%).
	SuccessFeeBps int `json:"successFeeBps"`
	// AuctionDurationsDays are the durations a seller can pick for an auction.
	AuctionDurationsDays []int `json:"auctionDurationsDays"`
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
	return out, nil
}
