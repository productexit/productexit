// Package ratelimit limits how often a key may do something. The default
// implementation keeps fixed-window counters in Postgres, so the limit holds
// across every API instance. Callers depend on Limiter, so Redis can replace it.
package ratelimit

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/safego"
)

// Limiter counts hits per key.
type Limiter interface {
	// Allow records one hit for key and reports whether it is within limit hits
	// per window. When it is not, retryAfter is the time until the window ends.
	Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration)
}

// Reserver is a Limiter whose hits can be taken back. Count an attempt before
// making it and refund it when it wasn't a failure, and only failures use up
// the limit, with no gap between the check and the count.
type Reserver interface {
	Limiter
	// Reserve is Allow plus refund, which takes this one hit back.
	Reserve(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, refund func())
}

// Postgres is a Limiter backed by the rate_limits table.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres creates a Postgres limiter.
func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

// Allow implements Limiter. It fails open: if the database is unreachable the
// request is let through, since every other query would fail anyway and a
// limiter outage must not take the site down.
func (p *Postgres) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration) {
	ok, retryAfter, _ := p.Reserve(ctx, key, limit, window)
	return ok, retryAfter
}

// Reserve implements Reserver. The hit is committed before it returns, so
// concurrent callers can't all slip under the limit. It fails open like Allow.
func (p *Postgres) Reserve(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, func()) {
	secs := window.Seconds()
	if secs < 1 {
		secs = 1
	}
	var count int
	var start time.Time
	var now time.Time
	err := p.pool.QueryRow(ctx, `
		INSERT INTO rate_limits (key, window_start, expires_at, count)
		VALUES ($1,
		        to_timestamp(floor(extract(epoch FROM now()) / $2) * $2),
		        to_timestamp(floor(extract(epoch FROM now()) / $2) * $2) + make_interval(secs => $2),
		        1)
		ON CONFLICT (key, window_start) DO UPDATE SET count = rate_limits.count + 1
		RETURNING count, window_start, now()`, key, secs).Scan(&count, &start, &now)
	if err != nil {
		slog.ErrorContext(ctx, "rate limiter unavailable", "err", err)
		return true, 0, func() {}
	}
	if count <= limit {
		return true, 0, func() { p.refund(ctx, key, start) }
	}
	retry := start.Add(time.Duration(secs * float64(time.Second))).Sub(now)
	if retry < time.Second {
		retry = time.Second
	}
	return false, retry, func() {}
}

// refund takes one hit back from the window it was counted in, even when the
// caller's request has ended or the next window has begun.
func (p *Postgres) refund(ctx context.Context, key string, windowStart time.Time) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := p.pool.Exec(ctx, `UPDATE rate_limits SET count = count - 1 WHERE key = $1 AND window_start = $2 AND count > 0`,
		key, windowStart); err != nil {
		slog.ErrorContext(ctx, "rate limit refund failed", "err", err)
	}
}

// DeleteExpired removes windows that have ended.
func (p *Postgres) DeleteExpired(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM rate_limits WHERE expires_at < now()`)
	return err
}

// RunJanitor deletes expired windows every interval until ctx is cancelled.
func (p *Postgres) RunJanitor(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("rate_limit_janitor", interval)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "rate limit janitor", func() {
					if err := p.DeleteExpired(ctx); err != nil {
						metrics.Fail(ctx, err)
						slog.ErrorContext(ctx, "rate limit janitor failed", "err", err)
					}
				})
			})
		}
	}
}
