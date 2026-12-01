// Command migrate applies the embedded database migrations and exits. A deploy
// runs it once, before the new API starts, with RUN_MIGRATIONS=false on the API.
// It needs only DATABASE_URL, which must reach Postgres directly or through a
// session-mode pooler: the migration lock belongs to the session.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		stop()
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := migrate.Run(ctx, pool, migrations.FS, logger); err != nil {
		return err
	}
	logger.Info("database schema is up to date")
	return nil
}
