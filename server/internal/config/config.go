// Package config loads server configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// production is the APP_ENV value that turns on the production rules.
const production = "production"

// Config holds infrastructure settings and secrets. Product toggles live in
// the platform_settings table instead.
type Config struct {
	Env             string
	Port            string
	DatabaseURL     string
	JWTSecret       string
	PublicWebOrigin string
	RunMigrations   bool
	CookieSecure    bool
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	// SeedDemoData loads internal/devseed demo data at startup (dev only).
	SeedDemoData bool
	// SkipEmailVerification treats every email address as confirmed (dev only).
	SkipEmailVerification bool
	// DemoPassword is the password for the demo logins; empty means random.
	DemoPassword string
	// BootstrapAdminEmail is promoted to admin at startup when no admin exists.
	// Empty skips the check. The account must already exist.
	BootstrapAdminEmail string
	// AdminEmail is granted admin at startup even when another admin exists.
	// Empty skips it. The account must already exist.
	AdminEmail string
	// Checkr background checks. An empty API key disables starting a check.
	CheckrAPIKey        string
	CheckrAPIBase       string
	CheckrPackage       string
	CheckrNode          string
	CheckrWebhookSecret string
	// Stripe Identity. An empty secret key disables starting a verification.
	StripeSecretKey     string
	StripeAPIBase       string
	StripeWebhookSecret string
	// SettingsEncryptionKey encrypts credentials saved from the admin portal.
	// Empty falls back to JWT_SECRET, which then can't be rotated without
	// re-entering those credentials.
	SettingsEncryptionKey string
	// TrustedProxies lists the proxies (IPs or CIDRs, comma separated) whose
	// X-Forwarded-For header is believed. Empty trusts none.
	TrustedProxies string
	// ProxySecret is the secret a proxy sends to have its client-address header
	// believed, whatever address it connects from. Empty turns that off.
	ProxySecret string
	// WebShellURL is where the API fetches the SPA's index.html to inject page
	// meta into. Empty uses PublicWebOrigin + /index.html.
	WebShellURL string
	// AvatarDir is the local directory for photos, logos, gallery images and the
	// OG cache when STORAGE_DRIVER is local, with the data-room directory beside
	// it. Empty uses a directory under the temp dir. Production requires a
	// durable path unless STORAGE_DRIVER=s3, which does not use this directory.
	AvatarDir string
	// StorageDriver is "local" or "s3" from the environment. Empty means local.
	// The admin portal can override it after startup; this value is only what
	// startup validation sees.
	StorageDriver string
	// SentryDSN turns error tracking on. Empty leaves it off.
	SentryDSN string
	// SentryEnvironment labels error reports. Empty uses Env.
	SentryEnvironment string
	SentryRelease     string
	// MetricsToken is the bearer token for GET /metrics. Empty turns it off.
	MetricsToken string
	// Database pool. Timeouts of 0 leave the server's setting alone. They apply
	// to the API's pool only: migrations and the seed command run without them.
	DBMaxConns         int
	DBMinConns         int
	DBStatementTimeout time.Duration
	DBIdleInTxTimeout  time.Duration
	// Warnings are settings that are accepted but worth logging at startup.
	Warnings []string
}

// Database pool defaults. Sized for one API instance with its background
// loops; keep instances x DB_MAX_CONNS under Postgres max_connections.
const (
	DefaultDBMaxConns         = 20
	DefaultDBMinConns         = 2
	DefaultDBStatementTimeout = 60 * time.Second
	DefaultDBIdleInTxTimeout  = 30 * time.Second
)

// ValidationError lists everything wrong with the configuration, so one start
// shows it all. It never contains secret values.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%d configuration problem(s):\n- %s", len(e.Problems), strings.Join(e.Problems, "\n- "))
}

// Load reads configuration from the environment and validates it. Every
// problem is collected into one *ValidationError.
func Load() (Config, error) {
	cfg := Config{
		Env:                 getenv("APP_ENV", "development"),
		Port:                getenv("PORT", "8080"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		JWTSecret:           os.Getenv("JWT_SECRET"),
		PublicWebOrigin:     getenv("PUBLIC_WEB_ORIGIN", "http://localhost:5173"),
		DemoPassword:        os.Getenv("DEMO_PASSWORD"),
		BootstrapAdminEmail: os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		AdminEmail:          os.Getenv("ADMIN_EMAIL"),
		CheckrAPIKey:        os.Getenv("CHECKR_API_KEY"),
		CheckrAPIBase:       os.Getenv("CHECKR_API_BASE"),
		CheckrPackage:       os.Getenv("CHECKR_PACKAGE"),
		CheckrNode:          os.Getenv("CHECKR_NODE"),
		CheckrWebhookSecret: os.Getenv("CHECKR_WEBHOOK_SECRET"),
		StripeSecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		StripeAPIBase:       os.Getenv("STRIPE_API_BASE"),
		StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
		AvatarDir:           os.Getenv("AVATAR_DIR"),
		StorageDriver:       os.Getenv("STORAGE_DRIVER"),
		WebShellURL:         os.Getenv("WEB_SHELL_URL"),
		TrustedProxies:      os.Getenv("TRUSTED_PROXIES"),
		ProxySecret:         os.Getenv("PROXY_SHARED_SECRET"),

		SettingsEncryptionKey: os.Getenv("SETTINGS_ENCRYPTION_KEY"),

		SentryDSN:         os.Getenv("SENTRY_DSN"),
		SentryEnvironment: os.Getenv("SENTRY_ENVIRONMENT"),
		SentryRelease:     os.Getenv("SENTRY_RELEASE"),
		MetricsToken:      os.Getenv("METRICS_TOKEN"),
	}

	var problems []string
	invalid := func(err error) {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	var err error
	cfg.RunMigrations, err = getbool("RUN_MIGRATIONS", true)
	invalid(err)
	cfg.CookieSecure, err = getbool("COOKIE_SECURE", cfg.Env == production)
	invalid(err)
	cfg.SeedDemoData, err = getbool("SEED_DEMO_DATA", false)
	invalid(err)
	cfg.SkipEmailVerification, err = getbool("SKIP_EMAIL_VERIFICATION", false)
	invalid(err)
	cfg.AccessTokenTTL, err = getduration("ACCESS_TOKEN_TTL", 15*time.Minute)
	invalid(err)
	cfg.RefreshTokenTTL, err = getduration("REFRESH_TOKEN_TTL", 30*24*time.Hour)
	invalid(err)
	cfg.DBMaxConns, err = getint("DB_MAX_CONNS", DefaultDBMaxConns)
	invalid(err)
	cfg.DBMinConns, err = getint("DB_MIN_CONNS", DefaultDBMinConns)
	invalid(err)
	cfg.DBStatementTimeout, err = getduration("DB_STATEMENT_TIMEOUT", DefaultDBStatementTimeout)
	invalid(err)
	cfg.DBIdleInTxTimeout, err = getduration("DB_IDLE_IN_TX_TIMEOUT", DefaultDBIdleInTxTimeout)
	invalid(err)

	found, warnings := cfg.validate()
	if problems = append(problems, found...); len(problems) > 0 {
		return Config{}, &ValidationError{Problems: problems}
	}
	cfg.Warnings = warnings
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getbool(key string, fallback bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback, fmt.Errorf("%s: invalid boolean %q", key, v)
	}
	return b, nil
}

func getduration(key string, fallback time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback, fmt.Errorf("%s: invalid duration %q", key, v)
	}
	return d, nil
}

func getint(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback, fmt.Errorf("%s: invalid integer %q", key, v)
	}
	return n, nil
}
