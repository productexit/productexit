// Package db creates the PostgreSQL connection pool.
package db

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Options tunes the pool. The zero value keeps pgx's defaults and sets no
// server-side timeouts, which is what migrations, seeding and tests use.
type Options struct {
	MaxConns int32 // 0 keeps the pgx default
	MinConns int32
	// StatementTimeout and IdleInTxTimeout are sent as connection parameters.
	// Zero leaves the server's setting alone.
	StatementTimeout time.Duration
	IdleInTxTimeout  time.Duration
}

// NewPool connects to Postgres with default settings and verifies the
// connection. Use it for work that must not be cut short (migrations, seeds).
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return NewPoolWithOptions(ctx, databaseURL, Options{})
}

// NewPoolWithOptions connects to Postgres, applies opts and verifies the
// connection.
func NewPoolWithOptions(ctx context.Context, databaseURL string, opts Options) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	applyOptions(cfg, opts)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// applyOptions sets pool sizes and runtime parameters. A value already in the
// URL (for example pool_max_conns) is kept when the matching option is zero.
func applyOptions(cfg *pgxpool.Config, opts Options) {
	if opts.MaxConns > 0 {
		cfg.MaxConns = opts.MaxConns
	}
	if opts.MinConns > 0 {
		cfg.MinConns = opts.MinConns
	}
	if cfg.MinConns > cfg.MaxConns {
		cfg.MinConns = cfg.MaxConns
	}
	params := cfg.ConnConfig.RuntimeParams
	if opts.StatementTimeout > 0 {
		params["statement_timeout"] = strconv.FormatInt(opts.StatementTimeout.Milliseconds(), 10)
	}
	if opts.IdleInTxTimeout > 0 {
		params["idle_in_transaction_session_timeout"] = strconv.FormatInt(opts.IdleInTxTimeout.Milliseconds(), 10)
	}
}
