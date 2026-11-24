// Package config loads server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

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
	// WebShellURL is where the API fetches the SPA's index.html to inject page
	// meta into. Empty uses PublicWebOrigin + /index.html.
	WebShellURL string
	// AvatarDir stores profile photos. Empty uses a directory under the temp dir.
	AvatarDir string
}

// Load reads configuration from the environment and validates it.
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
		WebShellURL:         os.Getenv("WEB_SHELL_URL"),
		TrustedProxies:      os.Getenv("TRUSTED_PROXIES"),

		SettingsEncryptionKey: os.Getenv("SETTINGS_ENCRYPTION_KEY"),
	}

	var err error
	if cfg.RunMigrations, err = getbool("RUN_MIGRATIONS", true); err != nil {
		return Config{}, err
	}
	if cfg.CookieSecure, err = getbool("COOKIE_SECURE", cfg.Env == "production"); err != nil {
		return Config{}, err
	}
	if cfg.SeedDemoData, err = getbool("SEED_DEMO_DATA", false); err != nil {
		return Config{}, err
	}
	if cfg.SkipEmailVerification, err = getbool("SKIP_EMAIL_VERIFICATION", false); err != nil {
		return Config{}, err
	}
	if cfg.AccessTokenTTL, err = getduration("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.RefreshTokenTTL, err = getduration("REFRESH_TOKEN_TTL", 30*24*time.Hour); err != nil {
		return Config{}, err
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.SeedDemoData && cfg.Env == "production" {
		return Config{}, errors.New("SEED_DEMO_DATA must not be enabled when APP_ENV=production")
	}
	if cfg.SkipEmailVerification && cfg.Env == "production" {
		return Config{}, errors.New("SKIP_EMAIL_VERIFICATION must not be enabled when APP_ENV=production")
	}
	if cfg.SettingsEncryptionKey != "" && len(cfg.SettingsEncryptionKey) < 32 {
		return Config{}, errors.New("SETTINGS_ENCRYPTION_KEY must be at least 32 characters")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must be at least 32 characters")
	}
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
		return false, fmt.Errorf("%s: invalid boolean %q", key, v)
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
		return 0, fmt.Errorf("%s: invalid duration %q", key, v)
	}
	return d, nil
}
