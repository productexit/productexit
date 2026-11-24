// Command server runs the Product Exit HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/productexit/productexit/server/api"
	"github.com/productexit/productexit/server/internal/app"
	"github.com/productexit/productexit/server/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, migrations.FS, api.OpenAPISpec); err != nil {
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}
