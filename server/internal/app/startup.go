package app

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/productexit/productexit/server/internal/config"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/storage"
)

// reportStartup logs the accepted-but-risky settings and which integrations are
// set up. Nothing here stops the server: an operator needs it running to fix
// them in the admin portal.
func reportStartup(ctx context.Context, logger *slog.Logger, cfg config.Config, store *integrations.Store) {
	for _, w := range cfg.Warnings {
		logger.Warn(w)
	}
	isProduction := cfg.Env == "production"

	if keys, err := store.Unreadable(ctx); err != nil {
		logger.Error("could not read saved integration settings", "err", err)
	} else if len(keys) > 0 {
		logger.Error("saved integration settings can't be decrypted with the current key: enter them again in Admin, Integrations",
			"settings", keys)
	}

	counts := map[string]int{}
	for _, s := range integrations.Report(store.Get, isProduction) {
		counts[s.State]++
		attrs := []any{"integration", s.Name, "status", s.State}
		if len(s.Missing) > 0 {
			attrs = append(attrs, "missing", s.Missing)
		}
		if s.Detail != "" {
			attrs = append(attrs, "detail", s.Detail)
		}
		logger.Log(ctx, s.Level, "integration status", attrs...)
	}
	logger.Info("integration summary",
		"configured", counts[integrations.StateConfigured],
		"incomplete", counts[integrations.StateIncomplete],
		"notConfigured", counts[integrations.StateNotConfigured])

	if isProduction {
		driver := strings.ToLower(strings.TrimSpace(store.Get(storage.KeyDriver)))
		if driver == "" || driver == "local" {
			if cfg.AvatarDir == "" {
				logger.Error("STORAGE_DRIVER is local but AVATAR_DIR is empty: image and data-room files will land in a temporary directory")
			} else {
				for _, dir := range []string{cfg.AvatarDir, storage.DirBeside(cfg.AvatarDir)} {
					if err := checkWritable(dir); err != nil {
						logger.Error("upload directory is not writable: uploads will fail", "dir", dir, "err", err)
					}
				}
			}
		}
	}
}

// checkWritable creates dir if needed and writes a throwaway file in it.
func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(f.Name())
}
