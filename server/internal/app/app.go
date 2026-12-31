// Package app wires configuration, the database, migrations, services, and
// the HTTP server together.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/productexit/productexit/server/api"
	"github.com/productexit/productexit/server/content"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/checkr"
	"github.com/productexit/productexit/server/internal/config"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/devseed"
	"github.com/productexit/productexit/server/internal/errtrack"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/httpserver"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/leader"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/purposekey"
	"github.com/productexit/productexit/server/internal/ratelimit"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/siteinfo"
	"github.com/productexit/productexit/server/internal/storage"
	"github.com/productexit/productexit/server/internal/stripebilling"
	"github.com/productexit/productexit/server/internal/stripeidentity"
	"github.com/productexit/productexit/server/internal/turnstile"
)

// Run starts the API and blocks until ctx is cancelled.
func Run(ctx context.Context, migrations fs.FS, openAPISpec []byte) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	startObservability(logger, cfg)
	defer errtrack.Flush(2 * time.Second)

	// Migrations get their own pool with no statement timeout, so a slow
	// schema change is not cut off by the request-level limits.
	if cfg.RunMigrations {
		migPool, err := db.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		err = migrate.Run(ctx, migPool, migrations, logger)
		migPool.Close()
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	pool, err := db.NewPoolWithOptions(ctx, cfg.DatabaseURL, db.Options{
		MaxConns:         clampInt32(cfg.DBMaxConns),
		MinConns:         clampInt32(cfg.DBMinConns),
		StatementTimeout: cfg.DBStatementTimeout,
		IdleInTxTimeout:  cfg.DBIdleInTxTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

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
	reportStartup(ctx, logger, cfg, integrationStore)
	appMailer := mailer.New(integrationStore)
	defer func() { _ = appMailer.Close() }()
	adminSvc := service.NewAdminService(pool).
		WithIntegrations(integrationStore, dedicatedKey).
		WithMailer(appMailer)
	signer := auth.NewSigner(cfg.JWTSecret, cfg.AccessTokenTTL)
	authSvc, err := service.NewAuthService(pool, signer, cfg.RefreshTokenTTL)
	if err != nil {
		return err
	}
	authSvc.WithBreachChecker(service.NewBreachChecker())
	authSvc.WithSignupSignalKey(purposekey.Derive(cfg.JWTSecret, purposekey.SignupSignals))
	mfaSvc := service.NewMFAService(pool, authSvc, integrationStore)
	// One driver for both. Local files use two directories; S3 uses one bucket
	// and image keys keep a prefix. Switching drivers does not copy objects.
	blobs := storage.New(storage.DirBeside(cfg.AvatarDir), integrationStore)
	images := storage.NewImages(cfg.AvatarDir, integrationStore)
	adminSvc.WithEmailSite(images, cfg.PublicWebOrigin)
	accountSvc := service.NewAccountService(pool, authSvc, blobs, cfg.AvatarDir, cfg.PublicWebOrigin).WithImages(images)
	referralSvc := service.NewReferralService(pool, cfg.PublicWebOrigin)
	authSvc.WithMailer(appMailer, cfg.PublicWebOrigin)
	if cfg.SkipEmailVerification {
		authSvc.WithoutEmailVerification()
		if err := authSvc.VerifyAllEmails(ctx); err != nil {
			return fmt.Errorf("skip email verification: %w", err)
		}
		logger.Warn("SKIP_EMAIL_VERIFICATION is on: every email address counts as confirmed")
	}

	// Only a confirmed address is promoted, so this follows the dev seed and
	// SKIP_EMAIL_VERIFICATION above.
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
	}).WithSettings(integrationStore).WithImages(images)

	var stripeClient *stripeidentity.Client
	if cfg.StripeSecretKey != "" {
		stripeClient = stripeidentity.New(cfg.StripeSecretKey, cfg.StripeAPIBase)
	}
	identity := service.NewIdentityService(pool, stripeClient, service.IdentityOptions{
		ReturnURL:             strings.TrimRight(cfg.PublicWebOrigin, "/") + "/profile?identity=returned#profile-identity",
		LoginURL:              strings.TrimRight(cfg.PublicWebOrigin, "/") + "/login?identity=returned",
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
	accountSvc.WithBilling(billing)

	// Close auctions whose time is up. Runs in every instance; row locks with
	// SKIP LOCKED keep them from closing the same auction twice.
	auctions := service.NewAuctionService(pool, logger)
	closerCtx, stopCloser := context.WithCancel(ctx)
	defer stopCloser()
	// One instance leads each background loop (a session advisory lock per
	// loop on a dedicated connection); metrics.Loop.Run asks it before every
	// iteration, and the others skip. Loops stay safe if two overlap briefly.
	elector := leader.New(cfg.DatabaseURL, logger)
	defer elector.Close(context.Background())
	go elector.Watch(closerCtx, 10*time.Second)
	closerCtx = metrics.WithGate(closerCtx, elector)
	go auctions.RunCloser(closerCtx, 30*time.Second)

	// Emails wait in an outbox written by the services; this sends them with
	// retries and prunes old in-app notifications. Every instance runs it.
	notifications := service.NewNotificationService(pool, logger, appMailer, cfg.PublicWebOrigin, purposekey.Derive(cfg.JWTSecret, purposekey.Unsubscribe)).
		WithDocuments(blobs)
	go notifications.RunSender(closerCtx, 15*time.Second)

	// New notifications go to the iPhone app through APNs (APNS_* settings,
	// read live; unset means no push). Titles are fixed text per kind.
	pushSvc := service.NewPushService(pool, logger, integrationStore)
	go pushSvc.RunSender(closerCtx, 15*time.Second)

	// Executed PDFs of signed documents, made once everyone required has signed.
	executed := service.NewExecutedDocumentService(pool, logger, blobs)
	go executed.RunGenerator(closerCtx, time.Minute)

	// Reference rates for showing prices in the buyer's currency. The last good rates stay if the feed is down.
	go service.NewFXService(pool, logger).RunRefresher(closerCtx, 6*time.Hour)

	// Escrow.com funds deals. Credentials come from the admin portal or the
	// environment; the syncer catches transactions whose webhook was missed.
	// In production nothing can be signed while a document still has template blanks.
	blockPlaceholders := cfg.Env == "production"
	deals := service.NewDealService(pool).WithPlaceholderBlock(blockPlaceholders)
	soldSvc := service.NewSoldService(pool, deals)
	shippedGuides, err := guides.Load(content.Guides, "guides")
	if err != nil {
		return fmt.Errorf("load guides: %w", err)
	}
	guideSvc := service.NewGuideService(shippedGuides)
	// The Monday digest is queued here and delivered by the outbox sender.
	newsletterSvc := service.NewNewsletterService(pool, logger, appMailer, cfg.PublicWebOrigin, shippedGuides)
	go newsletterSvc.RunScheduler(closerCtx, 10*time.Minute)
	escrow := service.NewEscrowService(pool, nil, deals, service.EscrowOptions{Production: cfg.Env == "production"}).
		WithSettings(integrationStore)
	go escrow.RunSyncer(closerCtx, 5*time.Minute)
	adminSvc.WithDeals(deals).WithDocuments(blobs)

	// Rate limits live in Postgres so they hold across instances.
	trustedProxies, err := ratelimit.ParseProxies(cfg.TrustedProxies)
	if err != nil {
		return err
	}
	limiter := ratelimit.NewPostgres(pool)
	rateLimits := ratelimit.NewPolicy(limiter, pool)
	authSvc.WithAttemptLimits(rateLimits)
	go limiter.RunJanitor(closerCtx, 10*time.Minute)

	listingSvc := service.NewListingService(pool).WithShareSecret(purposekey.Derive(cfg.JWTSecret, purposekey.ShareLinks))
	categorySvc := service.NewCategoryService(pool)
	// Default category-page intros ship with the code; only untouched ones are filled.
	categoryIntros, err := service.LoadCategoryIntros(content.CategoryIntros, "categories")
	if err != nil {
		return fmt.Errorf("load category intros: %w", err)
	}
	if n, err := categorySvc.ApplyShippedIntros(ctx, categoryIntros); err != nil {
		logger.Warn("category intros not applied", "err", err)
	} else if n > 0 {
		logger.Info("category intros applied", "count", n)
	}
	shellURL := cfg.WebShellURL
	if shellURL == "" {
		shellURL = strings.TrimRight(cfg.PublicWebOrigin, "/") + "/index.html"
	}
	seoSvc := service.NewSEOService(pool, listingSvc, profiles, categorySvc, soldSvc, guideSvc, service.SEOOptions{
		Origin: cfg.PublicWebOrigin, ShellURL: shellURL, Images: images,
	})

	// Tells Bing and others when a sitemap address appears, changes or goes.
	indexNowEndpoint := ""
	if cfg.Env == "production" {
		indexNowEndpoint = service.IndexNowEndpoint
	}
	go service.NewIndexNowService(pool, logger, seoSvc, indexNowEndpoint).RunAnnouncer(closerCtx, 10*time.Minute)

	// New public listings go to Product Exit's own Facebook Page and X account
	// (platform_settings.social_autopost); removed listings' posts come down.
	socialSvc := service.NewSocialService(pool, logger, integrationStore, listingSvc, seoSvc, cfg.PublicWebOrigin)
	go socialSvc.RunPoster(closerCtx, 5*time.Minute)

	watchSvc := service.NewWatchService(pool, logger, cfg.PublicWebOrigin)
	go watchSvc.RunScheduler(closerCtx, time.Minute)

	offerSvc := service.NewOfferService(pool).WithPlaceholderBlock(blockPlaceholders)
	go offerSvc.RunExpirer(closerCtx, logger, time.Minute)
	go deals.RunExclusivityReminders(closerCtx, logger, time.Hour)

	reviews := service.NewReviewService(pool, logger)
	go reviews.RunScheduler(closerCtx, 10*time.Minute)

	// GitHub App: code stats for listings and verified repository transfers.
	githubSvc := service.NewGitHubService(pool, deals, integrationStore, service.GitHubOptions{
		Secret: purposekey.Derive(cfg.JWTSecret, purposekey.GitHubState), Origin: cfg.PublicWebOrigin, AllowUnsignedWebhooks: cfg.Env != "production",
	})
	go githubSvc.RunSyncer(closerCtx, 15*time.Minute)

	emailSuppression := service.NewEmailSuppressionService(pool, integrationStore, cfg.Env != "production")

	// Featured placements: the strip is read live; this sends "ending soon" notices.
	promotions := service.NewPromotionService(pool, logger)
	go promotions.RunScheduler(closerCtx, 10*time.Minute)

	// Paid listing boosts (epic 32 phase B): fulfilment creates the boost, staff
	// run it in Ads Manager, and this starts and ends boosts, sends results and
	// pauses one whose creative shows a section the NDA now hides.
	boosts := service.NewBoostService(pool, logger, listingSvc, images, cfg.PublicWebOrigin,
		[]byte(purposekey.Derive(cfg.JWTSecret, purposekey.BoostSurvey)))
	billing.WithBoosts(boosts)
	go boosts.RunScheduler(closerCtx, time.Minute)
	// Phase C: with the Marketing API credentials set (META_AD_ACCOUNT_ID,
	// META_SYSTEM_USER_TOKEN, META_PAGE_ID, META_APP_SECRET), approved boosts
	// are launched through it and synced every 30 minutes; without them both
	// loops do nothing and staff run boosts by hand.
	boosts.WithMeta(integrationStore)
	go boosts.RunLauncher(closerCtx, time.Minute)
	go boosts.RunSyncer(closerCtx, 30*time.Minute)

	buyers := service.NewBuyerService(pool, logger)
	go buyers.RunMaintainer(closerCtx, time.Minute)

	analytics := service.NewAnalyticsService(pool, logger, purposekey.Derive(cfg.JWTSecret, purposekey.AnalyticsSalt), cfg.PublicWebOrigin)
	go analytics.RunScheduler(closerCtx, time.Hour)

	// Digests and seller reports that an admin queued for a set time.
	weeklyEmails := service.NewWeeklyEmailService(pool, logger, newsletterSvc, analytics, notifications)
	go weeklyEmails.RunScheduler(closerCtx, time.Minute)

	// Sellers link Stripe read-only; the importer pulls their metrics daily.
	revenueSvc := service.NewRevenueService(pool, integrationStore, integrationStore, logger, service.RevenueOptions{
		StateKey:              purposekey.Derive(cfg.JWTSecret, purposekey.OAuthState),
		RedirectURI:           strings.TrimRight(cfg.PublicWebOrigin, "/") + "/api/v1/oauth/stripe/callback",
		AllowUnsignedWebhooks: cfg.Env != "production",
	})
	go revenueSvc.Run(closerCtx, time.Minute)
	// Sellers link Plausible read-only; the importer pulls monthly traffic daily.
	trafficSvc := service.NewTrafficService(pool, integrationStore, integrationStore, logger)
	go trafficSvc.RunImporter(closerCtx, time.Minute)
	go accountSvc.RunDeleter(closerCtx, time.Hour)
	go accountSvc.RunExporter(closerCtx, time.Minute)
	go referralSvc.RunApprover(closerCtx, 10*time.Minute)
	safego.Go(closerCtx, "metric summary backfill", func() { revenueSvc.Backfill(closerCtx) })
	valuationSvc := service.NewValuationService(pool, appMailer, cfg.PublicWebOrigin)
	dataRoomSvc := service.NewDataRoomService(pool, blobs)
	addOnSvc := service.NewAddOnService(pool, valuationSvc, dataRoomSvc, authSvc)
	dealStructuresSvc := service.NewDealStructuresService(pool, authSvc).WithDataRoom(dataRoomSvc).WithBilling(billing).
		WithPlaceholderBlock(blockPlaceholders)
	go dealStructuresSvc.RunSchedules(closerCtx, 15*time.Minute)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpserver.NewHandler(httpserver.Deps{
			Logger:            logger,
			DB:                pool,
			Auth:              authSvc,
			Listings:          listingSvc,
			SEO:               seoSvc,
			Categories:        categorySvc,
			Legal:             service.NewLegalService(pool),
			Watch:             watchSvc,
			Blocks:            service.NewBlockService(pool),
			Push:              pushSvc,
			Analytics:         analytics,
			MFA:               mfaSvc,
			Account:           accountSvc,
			Referrals:         referralSvc,
			AddOns:            addOnSvc,
			DealStructures:    dealStructuresSvc,
			Buyers:            buyers,
			Settings:          service.NewSettingsService(pool),
			Offers:            offerSvc,
			Messages:          service.NewMessageService(pool),
			Notifications:     notifications,
			WeeklyEmails:      weeklyEmails,
			Executed:          executed,
			NDAs:              service.NewNDAService(pool, logger).WithOrigin(cfg.PublicWebOrigin).WithPlaceholderBlock(blockPlaceholders),
			Studio:            service.NewStudioService(pool).WithImages(images).WithBlobs(blobs).WithValuation(valuationSvc).WithPlaceholderBlock(blockPlaceholders).WithSocial(socialSvc),
			Revenue:           revenueSvc,
			Traffic:           trafficSvc,
			Valuation:         valuationSvc,
			DataRoom:          dataRoomSvc,
			GitHub:            githubSvc,
			EmailSuppression:  emailSuppression,
			Reviews:           reviews,
			Newsletter:        newsletterSvc,
			Teams:             service.NewTeamService(pool, logger, appMailer, cfg.PublicWebOrigin),
			Waitlist:          service.NewWaitlistService(pool),
			Matching:          service.NewMatchingService(pool),
			PublicAPI:         service.NewPublicAPIService(pool, adminSvc, listingSvc, cfg.PublicWebOrigin),
			Autofill:          service.NewAutofillService(siteinfo.New(siteinfo.Options{}), logger),
			Deals:             deals,
			Sold:              soldSvc,
			Guides:            guideSvc,
			Escrow:            escrow,
			Auctions:          auctions,
			Profiles:          profiles,
			Identity:          identity,
			Billing:           billing,
			Entitlements:      service.NewEntitlementService(pool).WithBoosts(boosts),
			Boosts:            boosts,
			Promotions:        promotions,
			Social:            socialSvc,
			Admin:             adminSvc,
			RateLimits:        rateLimits,
			TrustedProxies:    trustedProxies,
			ProxySecret:       cfg.ProxySecret,
			Signer:            signer,
			PublicWebOrigin:   cfg.PublicWebOrigin,
			CookieSecure:      cfg.CookieSecure,
			OpenAPISpec:       openAPISpec,
			PublicOpenAPISpec: api.PublicOpenAPISpec,
			Metrics:           metricsHandler(pool),
			MetricsToken:      cfg.MetricsToken,
			Turnstile:         turnstile.New(integrationStore, turnstile.Options{Production: cfg.Env == "production"}),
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

// clampInt32 bounds n to the int32 range (and at least zero) for pool sizes.
func clampInt32(n int) int32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}
