package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/config"
	"github.com/productexit/productexit/server/internal/errtrack"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
)

// startObservability turns Sentry on when SENTRY_DSN is set and says what
// monitoring is off. A bad DSN is logged, never fatal: error tracking must not
// keep the API down.
func startObservability(logger *slog.Logger, cfg config.Config) {
	if cfg.MetricsToken == "" {
		logger.Info("METRICS_TOKEN is not set: /metrics is off")
	}
	environment := cfg.SentryEnvironment
	if environment == "" {
		environment = cfg.Env
	}
	err := errtrack.Init(errtrack.Options{DSN: cfg.SentryDSN, Environment: environment, Release: cfg.SentryRelease})
	switch {
	case err != nil:
		logger.Error("error tracking is off", "err", err)
	case errtrack.Enabled():
		logger.Info("error tracking is on", "environment", environment)
	case cfg.Env == "production":
		logger.Warn("SENTRY_DSN is not set: errors are only logged")
	}
}

// metricsHandler serves the process metrics and the email outbox gauges.
func metricsHandler(pool *pgxpool.Pool) http.Handler {
	return metrics.Handler(metrics.NewOutboxCollector(func(ctx context.Context) (metrics.OutboxStats, error) {
		c, err := repos.EmailOutboxCounts(ctx, pool)
		return metrics.OutboxStats{Pending: c.Pending, Due: c.Due, Failed: c.Failed, OldestDueAge: c.OldestDueAge}, err
	}))
}
