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

	"github.com/productexit/productexit/server/content"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/checkr"
	"github.com/productexit/productexit/server/internal/config"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/devseed"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/httpserver"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/ratelimit"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/siteinfo"
	"github.com/productexit/productexit/server/internal/storage"
	"github.com/productexit/productexit/server/internal/stripebilling"
	"github.com/productexit/productexit/server/internal/stripeidentity"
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
	mfaSvc := service.NewMFAService(pool, authSvc, integrationStore)
	blobs := storage.New(storage.DirBeside(cfg.AvatarDir), integrationStore)
	accountSvc := service.NewAccountService(pool, authSvc, blobs, cfg.AvatarDir, cfg.PublicWebOrigin)
	referralSvc := service.NewReferralService(pool, cfg.PublicWebOrigin)
	authSvc.WithMailer(appMailer, cfg.PublicWebOrigin)
	if cfg.SkipEmailVerification {
		authSvc.WithoutEmailVerification()
		if err := authSvc.VerifyAllEmails(ctx); err != nil {
			return fmt.Errorf("skip email verification: %w", err)
		}
		logger.Warn("SKIP_EMAIL_VERIFICATION is on: every email address counts as confirmed")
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
	}).WithSettings(integrationStore).WithMFAReset(mfaSvc)

	// Platform billing (Stripe Checkout, subscriptions) and the entitlements it grants.
	var billingClient *stripebilling.Client
	if cfg.StripeSecretKey != "" {
		billingClient = stripebilling.New(cfg.StripeSecretKey, cfg.StripeAPIBase)
	}
	billing := service.NewBillingService(pool, billingClient, service.BillingOptions{
		Origin:                cfg.PublicWebOrigin,
		WebhookSecret:         cfg.StripeWebhookSecret,
		AllowUnsignedWebhooks: cfg.Env != "production",
	}).WithSettings(integrationStore)

	// Close auctions whose time is up. Runs in every instance; row locks with
	// SKIP LOCKED keep them from closing the same auction twice.
	auctions := service.NewAuctionService(pool, logger)
	closerCtx, stopCloser := context.WithCancel(ctx)
	defer stopCloser()
	go auctions.RunCloser(closerCtx, 30*time.Second)

	// Emails wait in an outbox written by the services; this sends them with
	// retries and prunes old in-app notifications. Every instance runs it.
	notifications := service.NewNotificationService(pool, logger, appMailer, cfg.PublicWebOrigin, cfg.JWTSecret)
	go notifications.RunSender(closerCtx, 15*time.Second)

	// Escrow.com funds deals. Credentials come from the admin portal or the
	// environment; the syncer catches transactions whose webhook was missed.
	deals := service.NewDealService(pool)
	soldSvc := service.NewSoldService(pool, deals)
	shippedGuides, err := guides.Load(content.Guides, "guides")
	if err != nil {
		return fmt.Errorf("load guides: %w", err)
	}
	guideSvc := service.NewGuideService(shippedGuides)
	escrow := service.NewEscrowService(pool, nil, deals, service.EscrowOptions{Production: cfg.Env == "production"}).
		WithSettings(integrationStore)
	go escrow.RunSyncer(closerCtx, 5*time.Minute)
	adminSvc.WithDeals(deals)

	// Rate limits live in Postgres so they hold across instances.
	trustedProxies, err := ratelimit.ParseProxies(cfg.TrustedProxies)
	if err != nil {
		return err
	}
	limiter := ratelimit.NewPostgres(pool)
	go limiter.RunJanitor(closerCtx, 10*time.Minute)

	listingSvc := service.NewListingService(pool).WithShareSecret(cfg.JWTSecret)
	categorySvc := service.NewCategoryService(pool)
	shellURL := cfg.WebShellURL
	if shellURL == "" {
		shellURL = strings.TrimRight(cfg.PublicWebOrigin, "/") + "/index.html"
	}
	seoSvc := service.NewSEOService(pool, listingSvc, profiles, categorySvc, soldSvc, guideSvc, service.SEOOptions{
		Origin: cfg.PublicWebOrigin, ShellURL: shellURL, MediaDir: cfg.AvatarDir,
	})

	watchSvc := service.NewWatchService(pool, logger, cfg.PublicWebOrigin)
	go watchSvc.RunScheduler(closerCtx, time.Minute)

	offerSvc := service.NewOfferService(pool)
	go offerSvc.RunExpirer(closerCtx, logger, time.Minute)
	go deals.RunExclusivityReminders(closerCtx, logger, time.Hour)

	reviews := service.NewReviewService(pool, logger)
	go reviews.RunScheduler(closerCtx, 10*time.Minute)

	// GitHub App: code stats for listings and verified repository transfers.
	githubSvc := service.NewGitHubService(pool, deals, integrationStore, service.GitHubOptions{
		Secret: cfg.JWTSecret, Origin: cfg.PublicWebOrigin, AllowUnsignedWebhooks: cfg.Env != "production",
	})
	go githubSvc.RunSyncer(closerCtx, 15*time.Minute)

	// Featured placements: the strip is read live; this sends "ending soon" notices.
	promotions := service.NewPromotionService(pool, logger)
	go promotions.RunScheduler(closerCtx, 10*time.Minute)

	buyers := service.NewBuyerService(pool, logger)
	go buyers.RunMaintainer(closerCtx, time.Minute)

	analytics := service.NewAnalyticsService(pool, logger, cfg.JWTSecret, cfg.PublicWebOrigin)
	go analytics.RunScheduler(closerCtx, time.Hour)

	// Sellers link Stripe read-only; the importer pulls their metrics daily.
	revenueSvc := service.NewRevenueService(pool, integrationStore, integrationStore, logger, service.RevenueOptions{
		StateKey:              cfg.JWTSecret,
		RedirectURI:           strings.TrimRight(cfg.PublicWebOrigin, "/") + "/api/v1/oauth/stripe/callback",
		AllowUnsignedWebhooks: cfg.Env != "production",
	})
	go revenueSvc.Run(closerCtx, time.Minute)
	go accountSvc.RunDeleter(closerCtx, time.Hour)
	go accountSvc.RunExporter(closerCtx, time.Minute)
	go referralSvc.RunApprover(closerCtx, 10*time.Minute)
	go revenueSvc.Backfill(closerCtx)
	valuationSvc := service.NewValuationService(pool, appMailer, cfg.PublicWebOrigin)
	dataRoomSvc := service.NewDataRoomService(pool, blobs)
	addOnSvc := service.NewAddOnService(pool, valuationSvc, dataRoomSvc, authSvc)
	dealStructuresSvc := service.NewDealStructuresService(pool, authSvc).WithDataRoom(dataRoomSvc).WithBilling(billing)
	go dealStructuresSvc.RunSchedules(closerCtx, 15*time.Minute)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpserver.NewHandler(httpserver.Deps{
			Logger:          logger,
			DB:              pool,
			Auth:            authSvc,
			Listings:        listingSvc,
			SEO:             seoSvc,
			Categories:      categorySvc,
			Legal:           service.NewLegalService(pool),
			Watch:           watchSvc,
			Analytics:       analytics,
			MFA:             mfaSvc,
			Account:         accountSvc,
			Referrals:       referralSvc,
			AddOns:          addOnSvc,
			DealStructures:  dealStructuresSvc,
			Buyers:          buyers,
			Settings:        service.NewSettingsService(pool),
			Offers:          offerSvc,
			Messages:        service.NewMessageService(pool),
			Notifications:   notifications,
			NDAs:            service.NewNDAService(pool, logger).WithOrigin(cfg.PublicWebOrigin),
			Studio:          service.NewStudioService(pool).WithLogoDir(cfg.AvatarDir).WithBlobs(blobs).WithValuation(valuationSvc),
			Revenue:         revenueSvc,
			Valuation:       valuationSvc,
			DataRoom:        dataRoomSvc,
			GitHub:          githubSvc,
			Reviews:         reviews,
			Autofill:        service.NewAutofillService(siteinfo.New(siteinfo.Options{}), logger),
			Deals:           deals,
			Sold:            soldSvc,
			Guides:          guideSvc,
			Escrow:          escrow,
			Auctions:        auctions,
			Profiles:        profiles,
			Identity:        identity,
			Billing:         billing,
			Entitlements:    service.NewEntitlementService(pool),
			Promotions:      promotions,
			Admin:           adminSvc,
			RateLimits:      ratelimit.NewPolicy(limiter, pool),
			TrustedProxies:  trustedProxies,
			Signer:          signer,
			PublicWebOrigin: cfg.PublicWebOrigin,
			CookieSecure:    cfg.CookieSecure,
			OpenAPISpec:     openAPISpec,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      120 * time.Second,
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
