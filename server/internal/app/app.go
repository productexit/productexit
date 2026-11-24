// Package app wires configuration, the database, migrations, services, and
// the HTTP server together.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sellbility/sellbility/server/internal/auth"
	"github.com/sellbility/sellbility/server/internal/checkr"
	"github.com/sellbility/sellbility/server/internal/config"
	"github.com/sellbility/sellbility/server/internal/db"
	"github.com/sellbility/sellbility/server/internal/devseed"
	"github.com/sellbility/sellbility/server/internal/httpserver"
	"github.com/sellbility/sellbility/server/internal/integrations"
	"github.com/sellbility/sellbility/server/internal/mailer"
	"github.com/sellbility/sellbility/server/internal/migrate"
	"github.com/sellbility/sellbility/server/internal/service"
	"github.com/sellbility/sellbility/server/internal/siteinfo"
	"github.com/sellbility/sellbility/server/internal/stripeidentity"
)

// Run starts the API and blocks until ctx is cancelled.
func Run(ctx context.Context, migrations fs.FS, openAPISpec []byte) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.RunMigrations {
		if err := migrate.Run(ctx, pool, migrations, logger); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	if cfg.SeedDemoData {
		res, err := devseed.Apply(ctx, pool, devseed.Options{Env: cfg.Env, Password: cfg.DemoPassword})
		if err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
		emails := []string{}
		for _, u := range devseed.Logins() {
			emails = append(emails, u.Email)
		}
		attrs := []any{"applied", res.Applied, "logins", emails}
		if cfg.DemoPassword == "" {
			attrs = append(attrs, "password", res.Password) // random, so log it or nobody can sign in
		} else {
			attrs = append(attrs, "password", "from DEMO_PASSWORD")
		}
		logger.Info("demo data ready", attrs...)
	}

	// Credentials an admin saves in the portal override these env vars.
	encKey, dedicatedKey := cfg.SettingsEncryptionKey, true
	if encKey == "" {
		encKey, dedicatedKey = cfg.JWTSecret, false
	}
	integrationStore, err := integrations.NewStore(pool, encKey, cfg.Env == "production")
	if err != nil {
		return fmt.Errorf("integration settings: %w", err)
	}
	if !dedicatedKey {
		logger.Warn("SETTINGS_ENCRYPTION_KEY is not set: portal-saved credentials are encrypted with JWT_SECRET")
	}
	appMailer := mailer.New(integrationStore)
	adminSvc := service.NewAdminService(pool).
		WithIntegrations(integrationStore, dedicatedKey).
		WithMailer(appMailer)
	if promoted, err := adminSvc.EnsureFirstAdmin(ctx, cfg.BootstrapAdminEmail); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	} else if cfg.BootstrapAdminEmail != "" {
		logger.Info("bootstrap admin", "email", cfg.BootstrapAdminEmail, "promoted", promoted)
	}
	if result, err := adminSvc.GrantAdmin(ctx, cfg.AdminEmail); err != nil {
		return fmt.Errorf("grant admin: %w", err)
	} else if cfg.AdminEmail != "" {
		logger.Info("grant admin", "email", cfg.AdminEmail, "result", result)
	}

	signer := auth.NewSigner(cfg.JWTSecret, cfg.AccessTokenTTL)
	authSvc, err := service.NewAuthService(pool, signer, cfg.RefreshTokenTTL)
	if err != nil {
		return err
	}
	var checkrClient *checkr.Client
	if cfg.CheckrAPIKey != "" {
		checkrClient = checkr.New(cfg.CheckrAPIKey, cfg.CheckrAPIBase)
	}
	profiles := service.NewProfileService(pool, checkrClient, service.ProfileOptions{
		AvatarDir:             cfg.AvatarDir,
		Package:               cfg.CheckrPackage,
		Node:                  cfg.CheckrNode,
		WebhookSecret:         cfg.CheckrWebhookSecret,
		AllowUnsignedWebhooks: cfg.Env != "production",
	}).WithSettings(integrationStore)

	var stripeClient *stripeidentity.Client
	if cfg.StripeSecretKey != "" {
		stripeClient = stripeidentity.New(cfg.StripeSecretKey, cfg.StripeAPIBase)
	}
	identity := service.NewIdentityService(pool, stripeClient, service.IdentityOptions{
		ReturnURL:             strings.TrimRight(cfg.PublicWebOrigin, "/") + "/profile?identity=returned#profile-identity",
		WebhookSecret:         cfg.StripeWebhookSecret,
		AllowUnsignedWebhooks: cfg.Env != "production",
	}).WithSettings(integrationStore)

	// Close auctions whose time is up. Runs in every instance; row locks with
	// SKIP LOCKED keep them from closing the same auction twice.
	auctions := service.NewAuctionService(pool, logger).WithMailer(appMailer, cfg.PublicWebOrigin)
	closerCtx, stopCloser := context.WithCancel(ctx)
	defer stopCloser()
	go auctions.RunCloser(closerCtx, 30*time.Second)

	// Escrow.com funds deals. Credentials come from the admin portal or the
	// environment; the syncer catches transactions whose webhook was missed.
	deals := service.NewDealService(pool)
	escrow := service.NewEscrowService(pool, nil, deals, service.EscrowOptions{Production: cfg.Env == "production"}).
		WithSettings(integrationStore)
	go escrow.RunSyncer(closerCtx, 5*time.Minute)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpserver.NewHandler(httpserver.Deps{
			Logger:          logger,
			DB:              pool,
			Auth:            authSvc,
			Listings:        service.NewListingService(pool),
			Settings:        service.NewSettingsService(pool),
			Offers:          service.NewOfferService(pool),
			Messages:        service.NewMessageService(pool),
			NDAs:            service.NewNDAService(pool, logger).WithMailer(appMailer, cfg.PublicWebOrigin),
			Studio:          service.NewStudioService(pool).WithLogoDir(cfg.AvatarDir),
			Autofill:        service.NewAutofillService(siteinfo.New(siteinfo.Options{}), logger),
			Deals:           deals,
			Escrow:          escrow,
			Auctions:        auctions,
			Profiles:        profiles,
			Identity:        identity,
			Admin:           adminSvc,
			Signer:          signer,
			PublicWebOrigin: cfg.PublicWebOrigin,
			CookieSecure:    cfg.CookieSecure,
			OpenAPISpec:     openAPISpec,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
