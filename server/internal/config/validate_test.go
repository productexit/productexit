package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testJWT         = "kT9vQ2mZr7XcB4nLpW8sYd1HgF6jA3eU5oIqR0tVxMz="
	testEncryption  = "Jr4pN8wQz2LmY6bT0cVx9sHd3fGk7aUeI1oRtXy5PnE="
	testDBPassword  = "s3cr3t-Db-Pa55word"
	testProxySecret = "Qw7eR2tY9uI4oP1aS6dF3gH8jK5lZ0xC"
)

// goodProduction is a complete, acceptable production environment.
func goodProduction() map[string]string {
	return map[string]string{
		"APP_ENV":                 "production",
		"DATABASE_URL":            "postgres://app:" + testDBPassword + "@db.internal:5432/productexit?sslmode=require",
		"JWT_SECRET":              testJWT,
		"SETTINGS_ENCRYPTION_KEY": testEncryption,
		"PUBLIC_WEB_ORIGIN":       "https://www.productexit.test",
		"TRUSTED_PROXIES":         "10.0.0.0/8, 192.0.2.7",
		"AVATAR_DIR":              "/var/lib/productexit/avatars",
	}
}

// setEnv sets every variable Load reads, so the caller's shell can't leak in.
func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{
		"APP_ENV", "DATABASE_URL", "JWT_SECRET", "SETTINGS_ENCRYPTION_KEY", "PUBLIC_WEB_ORIGIN", "TRUSTED_PROXIES", "PROXY_SHARED_SECRET",
		"AVATAR_DIR", "STORAGE_DRIVER", "METRICS_TOKEN", "COOKIE_SECURE", "RUN_MIGRATIONS", "SEED_DEMO_DATA", "SKIP_EMAIL_VERIFICATION",
		"ACCESS_TOKEN_TTL", "REFRESH_TOKEN_TTL", "PGPASSWORD", "PGSSLMODE", "PGHOST", "PGSERVICE",
	} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

func problemsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var v *ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("not a ValidationError: %v", err)
	}
	return v.Problems
}

func TestProductionRules(t *testing.T) {
	tmpLink := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("/tmp", tmpLink); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		env  map[string]string // overrides goodProduction; "" unsets
		want []string          // one substring per expected problem, in order
	}{
		{name: "good"},
		{name: "good with COOKIE_SECURE true", env: map[string]string{"COOKIE_SECURE": "true"}},
		{name: "good with a port in the origin", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://shop.test:8443"}},

		{name: "good with a metrics token", env: map[string]string{"METRICS_TOKEN": testProxySecret}},
		{name: "short metrics token", env: map[string]string{"METRICS_TOKEN": "abc"}, want: []string{"METRICS_TOKEN must be at least 32"}},
		{name: "metrics token reuses the JWT secret", env: map[string]string{"METRICS_TOKEN": testJWT}, want: []string{"METRICS_TOKEN must differ"}},
		{name: "placeholder metrics token", env: map[string]string{"METRICS_TOKEN": "change-me-change-me-change-me-0123456789"},
			want: []string{"METRICS_TOKEN is a development default"}},

		{name: "no database", env: map[string]string{"DATABASE_URL": ""}, want: []string{"DATABASE_URL is required"}},
		{name: "no JWT secret", env: map[string]string{"JWT_SECRET": ""}, want: []string{"JWT_SECRET must be at least 32"}},
		{name: "short JWT secret", env: map[string]string{"JWT_SECRET": "Ab3dEf6hIj9"}, want: []string{"JWT_SECRET must be at least 32"}},
		{name: "shipped JWT secret", env: map[string]string{"JWT_SECRET": "dev-only-secret-change-me-0123456789abcdef"},
			want: []string{"JWT_SECRET is a development default"}},
		{name: "test JWT secret", env: map[string]string{"JWT_SECRET": "0123456789abcdef0123456789abcdef"},
			want: []string{"JWT_SECRET is a development default"}},
		{name: "placeholder JWT secret", env: map[string]string{"JWT_SECRET": "CHANGEME-CHANGEME-CHANGEME-CHANGEME"},
			want: []string{"JWT_SECRET is a development default"}},
		{name: "repetitive JWT secret", env: map[string]string{"JWT_SECRET": strings.Repeat("ab", 20)},
			want: []string{"JWT_SECRET repeats too few"}},

		{name: "no encryption key", env: map[string]string{"SETTINGS_ENCRYPTION_KEY": ""},
			want: []string{"SETTINGS_ENCRYPTION_KEY is required"}},
		{name: "short encryption key", env: map[string]string{"SETTINGS_ENCRYPTION_KEY": "Ab3dEf6hIj9"},
			want: []string{"SETTINGS_ENCRYPTION_KEY must be at least 32"}},
		{name: "encryption key equals JWT secret", env: map[string]string{"SETTINGS_ENCRYPTION_KEY": testJWT},
			want: []string{"SETTINGS_ENCRYPTION_KEY must differ"}},
		{name: "placeholder encryption key", env: map[string]string{"SETTINGS_ENCRYPTION_KEY": "replace-me-with-a-long-random-value-1234"},
			want: []string{"SETTINGS_ENCRYPTION_KEY is a development default"}},

		{name: "default origin", env: map[string]string{"PUBLIC_WEB_ORIGIN": ""}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "http origin", env: map[string]string{"PUBLIC_WEB_ORIGIN": "http://www.productexit.test"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin without scheme", env: map[string]string{"PUBLIC_WEB_ORIGIN": "www.productexit.test"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin without host", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://:443"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin with trailing slash", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://x.test/"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin with path", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://x.test/app"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin with query", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://x.test?a=1"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin with fragment", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://x.test#a"}, want: []string{"PUBLIC_WEB_ORIGIN"}},
		{name: "origin with credentials", env: map[string]string{"PUBLIC_WEB_ORIGIN": "https://u:p@x.test"}, want: []string{"PUBLIC_WEB_ORIGIN"}},

		{name: "insecure cookie", env: map[string]string{"COOKIE_SECURE": "false"}, want: []string{"COOKIE_SECURE"}},
		{name: "unreadable cookie flag", env: map[string]string{"COOKIE_SECURE": "nope"}, want: []string{"COOKIE_SECURE: invalid boolean"}},

		{name: "no proxies", env: map[string]string{"TRUSTED_PROXIES": ""}, want: []string{"TRUSTED_PROXIES is required"}},
		{name: "only separators", env: map[string]string{"TRUSTED_PROXIES": " , ,"}, want: []string{"TRUSTED_PROXIES is required"}},
		{name: "bad proxy entries", env: map[string]string{"TRUSTED_PROXIES": "10.0.0.0/8,nginx,10.0.0.0/99"},
			want: []string{`"nginx" is not an IP or CIDR`, `"10.0.0.0/99" is not an IP or CIDR`}},
		{name: "trust all IPv4", env: map[string]string{"TRUSTED_PROXIES": "0.0.0.0/0"}, want: []string{"trusts every address"}},
		{name: "trust all IPv6", env: map[string]string{"TRUSTED_PROXIES": "10.0.0.1,::/0"}, want: []string{"trusts every address"}},
		{name: "proxy secret instead of proxies", env: map[string]string{"TRUSTED_PROXIES": "", "PROXY_SHARED_SECRET": testProxySecret}},
		{name: "short proxy secret", env: map[string]string{"TRUSTED_PROXIES": "", "PROXY_SHARED_SECRET": "x7Qm2aBc9Z"},
			want: []string{"PROXY_SHARED_SECRET must be at least"}},
		{name: "placeholder proxy secret", env: map[string]string{"PROXY_SHARED_SECRET": "change-me-change-me-change-me-0123456789"},
			want: []string{"PROXY_SHARED_SECRET is a development default or placeholder"}},

		{name: "no upload dir", env: map[string]string{"AVATAR_DIR": ""}, want: []string{"AVATAR_DIR is required"}},
		{name: "s3 needs no upload dir", env: map[string]string{"STORAGE_DRIVER": "s3", "AVATAR_DIR": ""}, want: nil},
		{name: "relative upload dir", env: map[string]string{"AVATAR_DIR": "data/avatars"}, want: []string{"AVATAR_DIR must be an absolute"}},
		{name: "upload dir in temp dir", env: map[string]string{"AVATAR_DIR": filepath.Join(os.TempDir(), "productexit", "avatars")},
			want: []string{"AVATAR_DIR must not be under a temporary"}},
		{name: "upload dir in /tmp", env: map[string]string{"AVATAR_DIR": "/tmp/pe/avatars"}, want: []string{"AVATAR_DIR must not be under a temporary"}},
		{name: "upload dir in /var/tmp", env: map[string]string{"AVATAR_DIR": "/var/tmp/pe/avatars"}, want: []string{"AVATAR_DIR must not be under a temporary"}},
		{name: "upload dir escapes into /tmp", env: map[string]string{"AVATAR_DIR": "/data/../tmp/avatars"}, want: []string{"AVATAR_DIR must not be under a temporary"}},
		{name: "upload dir links into /tmp", env: map[string]string{"AVATAR_DIR": tmpLink + "/avatars"}, want: []string{"AVATAR_DIR must not be under a temporary"}},
		{name: "upload dir at the root", env: map[string]string{"AVATAR_DIR": "/"}, want: []string{"AVATAR_DIR must be at least two levels"}},
		{name: "upload dir one level deep", env: map[string]string{"AVATAR_DIR": "/data/"}, want: []string{"AVATAR_DIR must be at least two levels"}},

		{name: "shipped database password", env: map[string]string{"DATABASE_URL": "postgres://productexit:productexit@postgres:5432/productexit?sslmode=require"},
			want: []string{"development database password"}},
		{name: "shipped password, keyword form", env: map[string]string{"DATABASE_URL": "host=db user=app password=productexit sslmode=require"},
			want: []string{"development database password"}},
		{name: "unparseable database URL", env: map[string]string{"DATABASE_URL": "postgres://u:" + testDBPassword + "@[bad"},
			want: []string{"could not be parsed"}},

		{name: "demo data", env: map[string]string{"SEED_DEMO_DATA": "true"}, want: []string{"SEED_DEMO_DATA"}},
		{name: "skipped verification", env: map[string]string{"SKIP_EMAIL_VERIFICATION": "true"}, want: []string{"SKIP_EMAIL_VERIFICATION"}},

		{name: "everything wrong at once", env: map[string]string{
			"DATABASE_URL":            "postgres://productexit:productexit@postgres:5432/productexit?sslmode=disable",
			"JWT_SECRET":              "dev-only-secret-change-me-0123456789abcdef",
			"SETTINGS_ENCRYPTION_KEY": "",
			"PUBLIC_WEB_ORIGIN":       "",
			"COOKIE_SECURE":           "false",
			"TRUSTED_PROXIES":         "",
			"AVATAR_DIR":              "",
			"SEED_DEMO_DATA":          "true",
			"SKIP_EMAIL_VERIFICATION": "true",
			"ACCESS_TOKEN_TTL":        "soon",
		}, want: []string{
			"ACCESS_TOKEN_TTL", "SEED_DEMO_DATA", "SKIP_EMAIL_VERIFICATION", "JWT_SECRET", "SETTINGS_ENCRYPTION_KEY",
			"PUBLIC_WEB_ORIGIN", "COOKIE_SECURE", "TRUSTED_PROXIES", "AVATAR_DIR", "development database password",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := goodProduction()
			for k, v := range tc.env {
				if v == "" {
					delete(env, k)
				} else {
					env[k] = v
				}
			}
			setEnv(t, env)

			cfg, err := Load()
			got := problemsOf(t, err)
			if len(got) != len(tc.want) {
				t.Fatalf("problems = %q, want %d matching %q", got, len(tc.want), tc.want)
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %d = %q, want it to contain %q", i, got[i], want)
				}
			}
			if len(tc.want) == 0 {
				if !cfg.CookieSecure || len(cfg.Warnings) != 0 {
					t.Errorf("CookieSecure = %v, Warnings = %q", cfg.CookieSecure, cfg.Warnings)
				}
				return
			}
			for _, secret := range []string{env["JWT_SECRET"], env["SETTINGS_ENCRYPTION_KEY"], testDBPassword, "u:p@"} {
				if secret != "" && strings.Contains(err.Error(), secret) {
					t.Errorf("error prints a secret: %v", err)
				}
			}
		})
	}
}

func TestDevelopmentKeepsItsDefaults(t *testing.T) {
	// What docker-compose.dev.yml and .env.example run with.
	dev := map[string]string{
		"DATABASE_URL": "postgres://productexit:productexit@postgres:5432/productexit?sslmode=disable",
		"JWT_SECRET":   "dev-only-secret-change-me-0123456789abcdef",
	}
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{name: "unset APP_ENV"},
		{name: "development", env: map[string]string{"APP_ENV": "development", "COOKIE_SECURE": "false", "SEED_DEMO_DATA": "true", "SKIP_EMAIL_VERIFICATION": "true", "AVATAR_DIR": "data/avatars"}},
		{name: "staging is not production", env: map[string]string{"APP_ENV": "staging"}},
		{name: "bad proxy still fails", env: map[string]string{"TRUSTED_PROXIES": "nginx"}, want: []string{"not an IP or CIDR"}},
		{name: "capitalised production", env: map[string]string{"APP_ENV": "Production"}, want: []string{"APP_ENV must be spelled"}},
		{name: "prod", env: map[string]string{"APP_ENV": "prod"}, want: []string{"APP_ENV must be spelled"}},
		{name: "padded production", env: map[string]string{"APP_ENV": "production "}, want: []string{"APP_ENV must be spelled"}},
		{name: "several at once", env: map[string]string{"JWT_SECRET": "short", "SETTINGS_ENCRYPTION_KEY": "short", "RUN_MIGRATIONS": "x"},
			want: []string{"RUN_MIGRATIONS", "JWT_SECRET", "SETTINGS_ENCRYPTION_KEY"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{}
			for k, v := range dev {
				env[k] = v
			}
			for k, v := range tc.env {
				env[k] = v
			}
			setEnv(t, env)
			cfg, err := Load()
			got := problemsOf(t, err)
			if len(got) != len(tc.want) {
				t.Fatalf("problems = %q, want %q", got, tc.want)
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %d = %q, want it to contain %q", i, got[i], want)
				}
			}
			if len(cfg.Warnings) != 0 {
				t.Errorf("development warnings: %q", cfg.Warnings)
			}
		})
	}
}

func TestDatabaseTransportWarning(t *testing.T) {
	const creds = "postgres://app:" + testDBPassword + "@"
	tests := []struct {
		name, url string
		warn      bool
	}{
		{"require", creds + "db.internal/pe?sslmode=require", false},
		{"verify-full", creds + "db.internal/pe?sslmode=verify-full", false},
		{"disable remote", creds + "db.internal/pe?sslmode=disable", true},
		{"prefer is the default", creds + "db.internal/pe", true},
		{"allow", creds + "db.internal/pe?sslmode=allow", true},
		{"disable localhost", creds + "localhost/pe?sslmode=disable", false},
		{"disable loopback IP", creds + "127.0.0.1/pe?sslmode=disable", false},
		{"unix socket", "postgres://app:" + testDBPassword + "@/pe?host=/var/run/postgresql", false},
		{"remote second host", creds + "localhost,db.internal/pe?sslmode=disable", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := goodProduction()
			env["DATABASE_URL"] = tc.url
			setEnv(t, env)
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if got := len(cfg.Warnings) > 0; got != tc.warn {
				t.Fatalf("warnings = %q, want warning %v", cfg.Warnings, tc.warn)
			}
			if strings.Contains(strings.Join(cfg.Warnings, " "), testDBPassword) {
				t.Fatal("warning prints the password")
			}
		})
	}
}

// Every secret shipped in the repository must be refused in production.
func TestShippedSecretsAreRefused(t *testing.T) {
	for _, file := range []string{"../../../docker-compose.yml", "../../../docker-compose.dev.yml", "../../../docker-compose.prod.yml", "../../.env.example"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Skipf("repository files are not available: %v", err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			for _, key := range []string{"JWT_SECRET", "SETTINGS_ENCRYPTION_KEY"} {
				_, v, ok := strings.Cut(line, key+"=")
				if _, def, found := strings.Cut(line, "${"+key+":-"); found {
					v, ok = strings.TrimSuffix(strings.TrimSpace(def), "}"), true
				}
				if v = strings.TrimSpace(v); ok && v != "" && weakSecret(v) == "" {
					t.Errorf("%s ships a %s that production would accept", file, key)
				}
			}
		}
	}
}
