package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "8080" || !cfg.RunMigrations || cfg.AccessTokenTTL != 15*time.Minute {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadRejectsShortSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", "short")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for short JWT_SECRET")
	}
}

func TestLoadRejectsDemoSeedInProduction(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("SEED_DEMO_DATA", "true")

	if cfg, err := Load(); err != nil || !cfg.SeedDemoData {
		t.Fatalf("development: %v %+v", err, cfg)
	}
	t.Setenv("APP_ENV", "production")
	if _, err := Load(); err == nil {
		t.Fatal("expected SEED_DEMO_DATA to be rejected in production")
	}
}

func TestDatabasePoolDefaultsAndOverrides(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBMaxConns != DefaultDBMaxConns || cfg.DBMinConns != DefaultDBMinConns ||
		cfg.DBStatementTimeout != DefaultDBStatementTimeout || cfg.DBIdleInTxTimeout != DefaultDBIdleInTxTimeout {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	t.Setenv("DB_MAX_CONNS", "40")
	t.Setenv("DB_MIN_CONNS", "5")
	t.Setenv("DB_STATEMENT_TIMEOUT", "0")
	t.Setenv("DB_IDLE_IN_TX_TIMEOUT", "5s")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBMaxConns != 40 || cfg.DBMinConns != 5 || cfg.DBStatementTimeout != 0 || cfg.DBIdleInTxTimeout != 5*time.Second {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
}

func TestDatabasePoolRejectsNonsense(t *testing.T) {
	for _, c := range [][2]string{
		{"DB_MAX_CONNS", "0"}, {"DB_MAX_CONNS", "abc"}, {"DB_MIN_CONNS", "-1"},
		{"DB_STATEMENT_TIMEOUT", "-5s"}, {"DB_IDLE_IN_TX_TIMEOUT", "-1s"},
	} {
		setValidEnv(t)
		t.Setenv(c[0], c[1])
		if _, err := Load(); err == nil {
			t.Errorf("%s=%s should be rejected", c[0], c[1])
		}
	}
	setValidEnv(t)
	t.Setenv("DB_MAX_CONNS", "5")
	t.Setenv("DB_MIN_CONNS", "6")
	if _, err := Load(); err == nil {
		t.Error("min above max should be rejected")
	}
}

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
}
