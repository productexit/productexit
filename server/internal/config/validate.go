package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/productexit/productexit/server/internal/ratelimit"
)

const (
	minSecretLength = 32
	// minSecretVariety rejects keys such as "aaaa…". Random base64 or hex of
	// the minimum length has far more distinct characters than this.
	minSecretVariety = 8
	// shippedDatabasePassword is the password in docker-compose.yml, the
	// Makefile and .env.example.
	shippedDatabasePassword = "productexit"
)

// publicSecrets are values anyone can read in this repository.
var publicSecrets = []string{
	"dev-only-secret-change-me-0123456789abcdef", // docker-compose.yml, .env.example
	"0123456789abcdef0123456789abcdef",           // tests
}

// placeholderMarkers show a secret was copied from an example and not replaced.
var placeholderMarkers = []string{
	"dev-only", "change-me", "change_me", "changeme", "replace-me", "replace_me", "replaceme",
	"placeholder", "your-secret", "your_secret", "example",
}

// validate returns everything that stops the server from starting, plus
// warnings. The production rules apply only when APP_ENV is exactly
// "production". Messages name variables and never quote secret values.
//
// Integration credentials (SMTP, webhook secrets, S3) are deliberately not
// checked here: an admin can set them in the portal after the server is up, so
// startup reports them instead (integrations.Report).
func (c Config) validate() (problems, warnings []string) {
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if c.DatabaseURL == "" {
		add("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < minSecretLength {
		add("JWT_SECRET must be at least %d characters", minSecretLength)
	}
	if c.SettingsEncryptionKey != "" && len(c.SettingsEncryptionKey) < minSecretLength {
		add("SETTINGS_ENCRYPTION_KEY must be at least %d characters", minSecretLength)
	}
	if c.DBMaxConns < 1 || c.DBMaxConns > 1000 {
		add("DB_MAX_CONNS must be between 1 and 1000")
	}
	if c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		add("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS")
	}
	if c.DBStatementTimeout < 0 {
		add("DB_STATEMENT_TIMEOUT must not be negative (0 turns it off)")
	}
	if c.DBIdleInTxTimeout < 0 {
		add("DB_IDLE_IN_TX_TIMEOUT must not be negative (0 turns it off)")
	}
	proxyEntries, proxyProblems := checkProxies(c.TrustedProxies)
	problems = append(problems, proxyProblems...)
	if c.ProxySecret != "" && len(c.ProxySecret) < minSecretLength {
		add("PROXY_SHARED_SECRET must be at least %d characters", minSecretLength)
	}

	if c.Env != production {
		// A near miss would silently run with the development rules.
		if v := strings.TrimSpace(c.Env); strings.EqualFold(v, production) || strings.EqualFold(v, "prod") {
			add("APP_ENV must be spelled exactly %q to run in production", production)
		}
		return problems, warnings
	}

	if c.SeedDemoData {
		add("SEED_DEMO_DATA must not be enabled when APP_ENV=production")
	}
	if c.SkipEmailVerification {
		add("SKIP_EMAIL_VERIFICATION must not be enabled when APP_ENV=production")
	}

	if p := weakSecret(c.JWTSecret); p != "" {
		add("JWT_SECRET %s; generate one with: openssl rand -base64 48", p)
	}
	switch c.SettingsEncryptionKey {
	case "":
		add("SETTINGS_ENCRYPTION_KEY is required: generate one with openssl rand -base64 48 " +
			"(anything saved while it was empty was encrypted with JWT_SECRET: portal credentials must be entered again, " +
			"revenue sources reconnected and two-factor re-enrolled)")
	case c.JWTSecret:
		add("SETTINGS_ENCRYPTION_KEY must differ from JWT_SECRET")
	default:
		if p := weakSecret(c.SettingsEncryptionKey); p != "" {
			add("SETTINGS_ENCRYPTION_KEY %s; generate one with: openssl rand -base64 48", p)
		}
	}

	if !isHTTPSOrigin(c.PublicWebOrigin) {
		add("PUBLIC_WEB_ORIGIN must be an https origin such as https://www.yourdomain.com, with no path or trailing slash")
	}
	if !c.CookieSecure {
		add("COOKIE_SECURE must not be false when APP_ENV=production")
	}
	if proxyEntries == 0 && c.ProxySecret == "" {
		add("TRUSTED_PROXIES is required: list the IPs or CIDRs of the reverse proxy and load balancer, " +
			"or set PROXY_SHARED_SECRET if the proxy authenticates itself, " +
			"or every visitor shares one address for rate limits")
	}
	if p := weakSecret(c.ProxySecret); p != "" {
		add("PROXY_SHARED_SECRET %s; generate one with: openssl rand -base64 48", p)
	}
	switch {
	case c.MetricsToken == "":
	case len(c.MetricsToken) < minSecretLength:
		add("METRICS_TOKEN must be at least %d characters (or empty to turn /metrics off)", minSecretLength)
	case c.MetricsToken == c.JWTSecret || c.MetricsToken == c.SettingsEncryptionKey:
		add("METRICS_TOKEN must differ from JWT_SECRET and SETTINGS_ENCRYPTION_KEY")
	default:
		if p := weakSecret(c.MetricsToken); p != "" {
			add("METRICS_TOKEN %s; generate one with: openssl rand -base64 48", p)
		}
	}
	// S3 stores images, data-room files and exports, so a local upload directory
	// is not required. The portal can still switch the driver later; startup
	// only sees the environment.
	if !strings.EqualFold(strings.TrimSpace(c.StorageDriver), "s3") {
		if p := checkUploadDir(c.AvatarDir); p != "" {
			add("AVATAR_DIR %s", p)
		}
	}
	if c.DatabaseURL != "" {
		p, w := checkDatabase(c.DatabaseURL)
		problems = append(problems, p...)
		warnings = append(warnings, w...)
	}
	return problems, warnings
}

// weakSecret says why a signing or encryption key is unfit, or "" if it is fine.
// Length is checked separately.
func weakSecret(v string) string {
	if v == "" {
		return ""
	}
	lower := strings.ToLower(v)
	if slices.Contains(publicSecrets, v) ||
		slices.ContainsFunc(placeholderMarkers, func(m string) bool { return strings.Contains(lower, m) }) {
		return "is a development default or placeholder"
	}
	seen := map[rune]bool{}
	for _, r := range v {
		seen[r] = true
	}
	if len(seen) < minSecretVariety {
		return "repeats too few characters to be random"
	}
	return ""
}

func isHTTPSOrigin(v string) bool {
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		u.Path == "" && u.RawQuery == "" && !u.ForceQuery && !strings.Contains(v, "#")
}

// checkProxies parses TRUSTED_PROXIES one entry at a time so every bad entry is
// reported. It returns how many entries were listed.
func checkProxies(list string) (entries int, problems []string) {
	for _, part := range strings.Split(list, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		entries++
		parsed, err := ratelimit.ParseProxies(part)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if slices.ContainsFunc(parsed, func(p netip.Prefix) bool { return p.Bits() == 0 }) {
			problems = append(problems, fmt.Sprintf(
				"TRUSTED_PROXIES: %q trusts every address, so any client could forge its IP", part))
		}
	}
	return entries, problems
}

// checkUploadDir requires an upload directory that can be durable. It cannot
// tell whether a volume is mounted there; that is up to the deployment.
func checkUploadDir(dir string) string {
	const advice = "set it to a directory on a persistent volume, such as /data/avatars"
	if dir == "" {
		return "is required (the default is the temp directory, which is lost on restart): " + advice
	}
	if !filepath.IsAbs(dir) {
		return "must be an absolute path: " + advice
	}
	clean := filepath.Clean(dir)
	for _, tmp := range []string{os.TempDir(), "/tmp", "/var/tmp", "/dev/shm"} {
		if within(clean, tmp) || within(resolve(clean), resolve(tmp)) {
			return "must not be under a temporary directory: " + advice
		}
	}
	// Data-room files and exports go to ../dataroom (storage.DirBeside), so
	// the parent has to be inside the volume too.
	if root := string(filepath.Separator); clean == root || filepath.Dir(clean) == root {
		return "must be at least two levels deep, because data-room files are stored beside it: " + advice
	}
	return ""
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve follows symlinks in the part of path that exists.
func resolve(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Join(path, rest)
		}
		path, rest = parent, filepath.Join(filepath.Base(path), rest)
	}
}

// checkDatabase refuses the password this repository ships. A connection that
// may go unencrypted is only a warning: private networks and local database
// proxies are legitimately run that way, and the server can't tell them apart
// from a public route. Parse errors are not echoed, since the URL holds the
// password.
func checkDatabase(databaseURL string) (problems, warnings []string) {
	cfg, err := pgconn.ParseConfig(databaseURL)
	if err != nil {
		return []string{"DATABASE_URL (or a PG* variable it relies on) could not be parsed"}, nil
	}
	if cfg.Password == shippedDatabasePassword {
		problems = append(problems, "DATABASE_URL uses the development database password shipped in this repository")
	}
	plaintext := cfg.TLSConfig == nil && !isLocalHost(cfg.Host)
	for _, f := range cfg.Fallbacks {
		plaintext = plaintext || (f.TLSConfig == nil && !isLocalHost(f.Host))
	}
	if plaintext {
		warnings = append(warnings, "DATABASE_URL allows an unencrypted connection to a remote database: "+
			"use sslmode=require or verify-full unless the network between them is private")
	}
	return problems, warnings
}

func isLocalHost(host string) bool {
	if host == "localhost" || strings.HasPrefix(host, "/") || strings.HasPrefix(host, "@") {
		return true // loopback name or Unix socket
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
