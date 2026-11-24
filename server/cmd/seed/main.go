// Command seed loads demo data into a development database (`make seed`).
// It applies migrations first, always re-applies the seed, and refuses to run
// when APP_ENV=production. Set DEMO_PASSWORD for a fixed demo password.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/devseed"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/migrations"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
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

	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	res, err := devseed.Apply(ctx, pool, devseed.Options{
		Env: os.Getenv("APP_ENV"), Password: os.Getenv("DEMO_PASSWORD"), Force: true,
	})
	if err != nil {
		return err
	}

	fmt.Println("seed: demo data loaded. Demo logins:")
	for _, u := range devseed.Logins() {
		fmt.Printf("  %-28s %s\n", u.Email, u.Role)
	}
	fmt.Println("  password:", res.Password)
	return nil
}
