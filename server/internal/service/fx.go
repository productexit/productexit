package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// FXService keeps the reference rates current. Prices are stored in the
// listing's currency and converted only for display and price filters.
type FXService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	client *http.Client
	url    string
}

// NewFXService creates an FXService that reads the ECB daily feed.
func NewFXService(pool *pgxpool.Pool, logger *slog.Logger) *FXService {
	return &FXService{pool: pool, logger: logger, client: &http.Client{Timeout: 20 * time.Second}, url: fx.ECBDailyURL}
}

// WithFeedURL points the refresher at another feed. Tests use it.
func (s *FXService) WithFeedURL(url string) *FXService {
	s.url = url
	return s
}

// Refresh downloads the feed and stores its rates. Repeating it is harmless.
// A failed download leaves the last good rates in place.
func (s *FXService) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch rates: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch rates: status %d", resp.StatusCode)
	}
	feed, err := fx.ParseECB(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return repos.ReplaceFXRates(ctx, tx, feed)
	})
}

// RunRefresher refreshes now and then every interval until ctx ends. Failures
// are logged and retried on the next tick.
func (s *FXService) RunRefresher(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	loop := metrics.NewLoop("fx_refresher", every)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "fx refresher", func() {
				if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.WarnContext(ctx, "fx rates refresh failed; keeping the last good rates", "err", err)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
