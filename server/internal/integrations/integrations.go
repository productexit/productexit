// Package integrations holds third-party credentials that an admin can set at
// runtime. A stored value (encrypted at rest) overrides the environment
// variable of the same name, so existing deployments keep working.
package integrations

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
)

// Def describes one setting the portal can edit.
type Def struct {
	Key    string
	Group  string
	Label  string
	Help   string
	Secret bool
	// URL marks a base URL, which must be https in production.
	URL bool
	// Port marks a TCP port number.
	Port bool
	// Hosts are the only hosts a URL may name in production (a leading dot allows
	// subdomains). Our credentials are sent there, so any other host, such as a
	// self-hosted one, has to come from the server's environment.
	Hosts []string
	// With names the secret sent to this host. Changing the host needs it typed
	// again, so nobody can point a stored secret somewhere else.
	With string
}

// Groups in display order.
var Groups = []struct{ ID, Label, Help string }{
	{"stripe", "Stripe", "Identity checks on Stripe's hosted page, and billing (Checkout, subscriptions). One webhook at /api/v1/webhooks/stripe."},
	{"checkr", "Checkr", "Background checks through Checkr's hosted invitation."},
	{"github", "GitHub", "A GitHub App (not an OAuth app) with read-only permissions: metadata, contents and administration. Set its setup URL and callback URL to <site>/github/callback, enable \"Request user authorization during installation\", and point its webhook at /api/v1/webhooks/github with the secret below."},
	{"escrow", "Escrow.com", "Buyers fund deals through Escrow.com, with Product Exit as broker. Point an Escrow.com webhook at /api/v1/webhooks/escrowcom/<webhook token>."},
	{"email", "Email (SMTP)", "Outgoing email, such as suspension notices. Without it, emails are not sent. Hard bounces and spam complaints are handled by the Resend webhook below."},
	{"resend", "Resend", "Bounce and complaint webhooks. Mail still goes out over SMTP. Point a Resend webhook at /api/v1/webhooks/resend so a hard bounce or a spam complaint stops further mail to that address. Soft bounces are ignored. Password reset, address confirmation and suspension notices still go out."},
	{"turnstile", "Bot protection", "Cloudflare Turnstile on signup, login, the valuation calculator and the newsletter. Leave the secret empty in development to skip the check. Production refuses those requests until it is set."},
	{"plausible", "Plausible", "Verified traffic. Sellers paste a read-only Plausible Stats API key for a site on their verified domain; nothing else is needed. Set the API base only for a self-hosted Plausible instance."},
	{"meta_ads", "Meta ads (boosts)", "Paid listing boosts run from Product Exit's own Meta ad account through the Marketing API. Uses the Facebook Page ID and the Meta app secret from Social posts. With any of these unset, boosts are run by hand in Ads Manager. Set an account spending limit in Business Manager as well."},
	{"social", "Social posts", "Product Exit's own Facebook Page and X account. New public listings are posted there when platform_settings.social_autopost is enabled; a network with its credentials unset is skipped."},
	{"apns", "Apple push notifications", "Push notifications to the iPhone app through APNs, with a token-based key (.p8) from App Store Connect. With any of the first three unset, nothing is pushed. Alerts are short fixed titles; they never show names, amounts or messages."},
	{"storage", "File storage", "Due-diligence files. Local disk is the default. Set the driver to s3 to use an S3-compatible bucket. Changing the driver does not move files already stored."},
}

// Defs is every editable setting. Only these keys can be stored.
var Defs = []Def{
	{Key: "STRIPE_SECRET_KEY", Group: "stripe", Label: "Secret key", Help: "sk_live_… or sk_test_…", Secret: true},
	{Key: "STRIPE_WEBHOOK_SECRET", Group: "stripe", Label: "Webhook signing secret", Help: "whsec_… for /api/v1/webhooks/stripe", Secret: true},
	{Key: "STRIPE_API_BASE", Group: "stripe", Label: "API base URL", Help: "Leave empty for https://api.stripe.com/v1", URL: true, Hosts: []string{"api.stripe.com"}, With: "STRIPE_SECRET_KEY"},
	{Key: "STRIPE_CONNECT_CLIENT_ID", Group: "stripe", Label: "Connect client ID", Help: "Leave empty unless Stripe support has allowed read-only OAuth for this account: Stripe refuses it to platforms by default, and sellers then paste a read-only key instead. ca_… from Stripe Connect settings; the OAuth redirect URI is <site>/api/v1/oauth/stripe/callback"},
	{Key: "STRIPE_CONNECT_WEBHOOK_SECRET", Group: "stripe", Label: "Connect webhook signing secret", Help: "whsec_… for the Connect endpoint /api/v1/webhooks/stripe/connect (event account.application.deauthorized)", Secret: true},

	{Key: "CHECKR_API_KEY", Group: "checkr", Label: "API key", Secret: true},
	{Key: "CHECKR_WEBHOOK_SECRET", Group: "checkr", Label: "Webhook secret", Help: "Partner app client secret, used to verify X-Checkr-Signature", Secret: true},
	{Key: "CHECKR_PACKAGE", Group: "checkr", Label: "Package slug", Help: "From the Checkr dashboard. Defaults to tasker_standard"},
	{Key: "CHECKR_NODE", Group: "checkr", Label: "Node", Help: "Optional Checkr node for the invitation"},
	{Key: "CHECKR_API_BASE", Group: "checkr", Label: "API base URL", Help: "Leave empty for https://api.checkr.com/v1", URL: true, Hosts: []string{"api.checkr.com", "api.checkr-staging.com"}, With: "CHECKR_API_KEY"},

	{Key: "GITHUB_APP_ID", Group: "github", Label: "App ID"},
	{Key: "GITHUB_APP_SLUG", Group: "github", Label: "App slug", Help: "The name in github.com/apps/<slug>"},
	{Key: "GITHUB_APP_PRIVATE_KEY", Group: "github", Label: "Private key", Help: "The PEM file, pasted on one line with \\n for line breaks (or base64 of the file)", Secret: true},
	{Key: "GITHUB_CLIENT_ID", Group: "github", Label: "Client ID", Help: "Proves which GitHub account a user owns"},
	{Key: "GITHUB_CLIENT_SECRET", Group: "github", Label: "Client secret", Secret: true},
	{Key: "GITHUB_WEBHOOK_SECRET", Group: "github", Label: "Webhook secret", Help: "Verifies X-Hub-Signature-256 on /api/v1/webhooks/github", Secret: true},
	{Key: "GITHUB_API_BASE", Group: "github", Label: "API base URL", Help: "Leave empty for https://api.github.com", URL: true, Hosts: []string{"api.github.com"}, With: "GITHUB_APP_PRIVATE_KEY"},
	{Key: "GITHUB_WEB_BASE", Group: "github", Label: "Web base URL", Help: "Leave empty for https://github.com", URL: true, Hosts: []string{"github.com"}, With: "GITHUB_CLIENT_SECRET"},

	{Key: "ESCROW_API_EMAIL", Group: "escrow", Label: "Account email", Help: "The email of your Escrow.com API account"},
	{Key: "ESCROW_API_KEY", Group: "escrow", Label: "API key", Secret: true},
	{Key: "ESCROW_API_BASE", Group: "escrow", Label: "API base URL", Help: "Leave empty for the sandbox (https://api.escrow-sandbox.com/2017-09-01), or production in production", URL: true, Hosts: []string{"api.escrow.com", "api.escrow-sandbox.com"}, With: "ESCROW_API_KEY"},
	{Key: "ESCROW_WEBHOOK_TOKEN", Group: "escrow", Label: "Webhook token", Help: "A long random string; the last part of the webhook URL. Required in production", Secret: true},
	{Key: "ESCROW_WEBHOOK_TOKEN_PREVIOUS", Group: "escrow", Label: "Previous webhook token", Help: "Only while rotating: the old token, still accepted until Escrow.com calls the new URL. Clear it afterwards", Secret: true},

	{Key: "SMTP_HOST", Group: "email", Label: "SMTP host", With: "SMTP_PASSWORD"},
	{Key: "SMTP_PORT", Group: "email", Label: "SMTP port", Help: "587 (STARTTLS) or 465 (TLS). Defaults to 587", Port: true},
	{Key: "SMTP_REQUIRE_TLS", Group: "email", Label: "Require TLS", Help: "true or false. When true, mail is refused unless the server offers STARTTLS (or port 465). Defaults to true when APP_ENV=production"},
	{Key: "SMTP_USERNAME", Group: "email", Label: "Username"},
	{Key: "SMTP_PASSWORD", Group: "email", Label: "Password", Secret: true},
	{Key: "EMAIL_FROM", Group: "email", Label: "From address", Help: "e.g. Product Exit <no-reply@example.com>"},

	{Key: "RESEND_WEBHOOK_SECRET", Group: "resend", Label: "Webhook signing secret", Help: "whsec_… from the Resend webhook (Svix). Verifies svix-id, svix-timestamp and svix-signature on POST /api/v1/webhooks/resend. Required in production; unsigned deliveries are accepted only outside production.", Secret: true},

	{Key: "TURNSTILE_SITE_KEY", Group: "turnstile", Label: "Site key", Help: "Public site key (0x…). The web app reads it from GET /api/v1/settings. The secret is never sent to the browser."},
	{Key: "TURNSTILE_SECRET_KEY", Group: "turnstile", Label: "Secret key", Help: "Secret key (0x…). Verifies tokens with Cloudflare. Required in production.", Secret: true},

	{Key: "META_PAGE_ID", Group: "social", Label: "Facebook Page ID", Help: "The numeric id of Product Exit's Facebook Page"},
	{Key: "META_PAGE_ACCESS_TOKEN", Group: "social", Label: "Facebook Page access token", Help: "A long-lived Page token from a system user with pages_manage_posts on the Page", Secret: true},
	{Key: "META_APP_SECRET", Group: "social", Label: "Meta app secret", Help: "Optional. When set, every Graph API call carries appsecret_proof", Secret: true},
	{Key: "META_AD_ACCOUNT_ID", Group: "meta_ads", Label: "Ad account ID", Help: "act_… or the digits, from Business Manager. Its currency must be the boosts' currency (USD)"},
	{Key: "META_SYSTEM_USER_TOKEN", Group: "meta_ads", Label: "System user token", Help: "A long-lived token of a system user in Product Exit's Business Manager with ads_management on this ad account only", Secret: true},
	{Key: "META_INSTAGRAM_ACTOR_ID", Group: "meta_ads", Label: "Instagram account ID", Help: "Optional. The Instagram account the ads run as; without it they run as the Facebook Page"},
	{Key: "X_API_KEY", Group: "social", Label: "X API key", Help: "The app's consumer key (needs a paid X API tier with write access)", Secret: true},
	{Key: "X_API_SECRET", Group: "social", Label: "X API key secret", Secret: true},
	{Key: "X_ACCESS_TOKEN", Group: "social", Label: "X access token", Help: "Product Exit's account token, with read and write permission", Secret: true},
	{Key: "X_ACCESS_SECRET", Group: "social", Label: "X access token secret", Secret: true},

	{Key: "APNS_KEY_ID", Group: "apns", Label: "Key ID", Help: "The 10-character ID of the APNs key in App Store Connect (Keys)"},
	{Key: "APNS_TEAM_ID", Group: "apns", Label: "Team ID", Help: "The 10-character Apple Developer team ID"},
	{Key: "APNS_PRIVATE_KEY", Group: "apns", Label: "Private key", Help: "The .p8 file, pasted on one line with \\n for line breaks (or base64 of the file)", Secret: true},
	{Key: "APNS_TOPIC", Group: "apns", Label: "Topic", Help: "The app's bundle ID. Defaults to com.productexit.app"},
	{Key: "APNS_ADMIN_TOPIC", Group: "apns", Label: "Admin app topic", Help: "The admin app's bundle ID. Defaults to com.productexit.admin"},

	{Key: "STORAGE_DRIVER", Group: "storage", Label: "Driver", Help: "local or s3. Defaults to local. s3 stores images, data-room files and exports in one bucket (avatars/, logos/, product-images/, og/). Switching does not copy objects"},
	{Key: "PLAUSIBLE_API_BASE", Group: "plausible", Label: "API base URL", Help: "Defaults to https://plausible.io. Set it for a self-hosted Plausible instance; the Stats API v2 query endpoint is <base>/api/v2/query", URL: true, Hosts: []string{"plausible.io"}},
	{Key: "S3_ENDPOINT", Group: "storage", Label: "S3 endpoint", Help: "Leave empty for AWS. Set a full URL for MinIO or another S3-compatible service", URL: true, Hosts: []string{".digitaloceanspaces.com", ".amazonaws.com", ".r2.cloudflarestorage.com", ".backblazeb2.com"}, With: "S3_SECRET_ACCESS_KEY"},
	{Key: "S3_REGION", Group: "storage", Label: "Region", Help: "Defaults to us-east-1"},
	{Key: "S3_BUCKET", Group: "storage", Label: "Bucket"},
	{Key: "S3_ACCESS_KEY_ID", Group: "storage", Label: "Access key", Secret: true},
	{Key: "S3_SECRET_ACCESS_KEY", Group: "storage", Label: "Secret key", Secret: true},
	{Key: "S3_PATH_STYLE", Group: "storage", Label: "Path-style URLs", Help: "true or false. Use true for MinIO. Defaults to true when an endpoint is set"},
}

// Lookup returns the definition for key.
func Lookup(key string) (Def, bool) {
	for _, d := range Defs {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// Source says where a value comes from.
const (
	SourceDatabase    = "database"
	SourceEnvironment = "environment"
	SourceUnset       = "unset"
)

// Entry is one setting as the portal shows it. Secret values never appear:
// Hint is the last four characters at most.
type Entry struct {
	Def
	Source string
	Set    bool
	Value  string // empty for secrets
	Hint   string // masked tail of a secret
}

const refreshAfter = 10 * time.Second

// Store reads and writes settings. Safe for concurrent use.
type Store struct {
	pool       *pgxpool.Pool
	aead       cipher.AEAD
	production bool
	env        func(string) string

	mu       sync.Mutex
	cache    map[string]string
	loadedAt time.Time
}

// NewStore creates a Store. secret derives the encryption key; use a dedicated
// value so rotating the JWT secret does not orphan stored credentials.
func NewStore(pool *pgxpool.Pool, secret string, production bool) (*Store, error) {
	if secret == "" {
		return nil, errors.New("integrations: encryption secret is empty")
	}
	sum := sha256.Sum256([]byte("productexit/integration-settings/v1:" + secret))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool, aead: aead, production: production, env: os.Getenv}, nil
}

// stored reads key from the cache, reloading it when stale. The unlock is
// deferred: callers recover panics, so the lock must not outlive one.
func (s *Store) stored(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil || time.Since(s.loadedAt) > refreshAfter {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.loadLocked(ctx); err != nil && s.cache == nil {
			s.cache = map[string]string{} // fall back to the environment until the next try
			s.loadedAt = time.Now().Add(-refreshAfter + time.Second)
		}
	}
	v, ok := s.cache[key]
	return v, ok
}

// Get returns the stored value for key, else the environment variable, else "".
// Stored values are re-read every few seconds, so a change made on one API
// instance reaches the others without a restart.
func (s *Store) Get(key string) string {
	if s == nil {
		return ""
	}
	v, ok := s.stored(key)
	if ok {
		return v
	}
	return strings.TrimSpace(s.env(key))
}

func (s *Store) loadLocked(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT key, value_enc FROM integration_settings`)
	if err != nil {
		return err
	}
	defer rows.Close()
	next := map[string]string{}
	for rows.Next() {
		var key string
		var enc []byte
		if err := rows.Scan(&key, &enc); err != nil {
			return err
		}
		plain, err := s.decrypt(enc)
		if err != nil {
			continue // wrong key or damaged row: ignore it and use the environment
		}
		next[key] = plain
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.cache = next
	s.loadedAt = time.Now()
	return nil
}

func (s *Store) encrypt(plain string) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, []byte(plain), nil), nil
}

func (s *Store) decrypt(enc []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(enc) < n {
		return "", errors.New("short ciphertext")
	}
	plain, err := s.aead.Open(nil, enc[:n], enc[n:], nil)
	return string(plain), err
}

// Seal encrypts a value for storage in another table (a seller's access token,
// say). The result is base64 and can be passed to Open.
func (s *Store) Seal(plain string) (string, error) {
	enc, err := s.encrypt(plain)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// Open reverses Seal.
func (s *Store) Open(sealed string) (string, error) {
	enc, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", err
	}
	return s.decrypt(enc)
}

// Entries lists every setting with its source. Secrets are masked.
func (s *Store) Entries(ctx context.Context) ([]Entry, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value_enc FROM integration_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stored := map[string]string{}
	for rows.Next() {
		var key string
		var enc []byte
		if err := rows.Scan(&key, &enc); err != nil {
			return nil, err
		}
		if plain, err := s.decrypt(enc); err == nil {
			stored[key] = plain
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(Defs))
	for _, d := range Defs {
		e := Entry{Def: d, Source: SourceUnset}
		value, fromDB := stored[d.Key]
		switch {
		case fromDB:
			e.Source = SourceDatabase
		default:
			if v := strings.TrimSpace(s.env(d.Key)); v != "" {
				value, e.Source = v, SourceEnvironment
			}
		}
		if value != "" {
			e.Set = true
			if d.Secret {
				e.Hint = mask(value)
			} else {
				e.Value = value
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func mask(v string) string {
	if len(v) <= 8 {
		return "••••"
	}
	return "••••" + v[len(v)-4:]
}

// Validate checks one new value. Empty is always valid: it clears the override.
func (s *Store) Validate(key, value string) error {
	d, ok := Lookup(key)
	if !ok {
		return apierr.Validation(fmt.Sprintf("%s is not an editable setting.", key))
	}
	if value == "" {
		return nil
	}
	if len(value) > 2000 {
		return apierr.Validation(fmt.Sprintf("%s is too long.", d.Label))
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return apierr.Validation(fmt.Sprintf("%s can't contain line breaks or control characters.", d.Label))
		}
	}
	if d.Port {
		if n, err := strconv.Atoi(value); err != nil || n < 1 || n > 65535 {
			return apierr.Validation(fmt.Sprintf("%s must be a port number.", d.Label))
		}
	}
	if d.URL {
		u, err := url.Parse(value)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return apierr.Validation(fmt.Sprintf("%s must be a full URL such as https://api.example.com/v1.", d.Label))
		}
		if s.production && u.Scheme != "https" {
			return apierr.Validation(fmt.Sprintf("%s must use https in production.", d.Label))
		}
		if u.User != nil {
			return apierr.Validation(fmt.Sprintf("%s can't contain credentials.", d.Label))
		}
		if s.production && !d.allowsHost(u) {
			return apierr.Validation(fmt.Sprintf("%s must point at %s. To use another server, set %s in the server's environment.",
				d.Label, strings.Join(d.Hosts, " or "), d.Key))
		}
	}
	return nil
}

func (d Def) allowsHost(u *url.URL) bool {
	if len(d.Hosts) == 0 {
		return true
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range d.Hosts {
		if host == h || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// Check validates a set of edits without saving them. A value that is already
// in force passes, and a new host needs its secret in the same save.
func (s *Store) Check(updates map[string]string) error {
	for k, v := range updates {
		v = strings.TrimSpace(v)
		d, known := Lookup(k)
		if known && v != "" && !d.Secret && v == s.Get(k) {
			continue
		}
		if err := s.Validate(k, v); err != nil {
			return err
		}
		if known && d.Secret && v == "" {
			if err := s.checkClear(d, updates); err != nil {
				return err
			}
		}
		if d.With == "" || v == "" || s.Get(d.With) == "" || strings.TrimSpace(updates[d.With]) != "" {
			continue
		}
		secret, _ := Lookup(d.With)
		return apierr.Validation(fmt.Sprintf("Enter the %s again to change %s.", strings.ToLower(secret.Label), d.Label))
	}
	return nil
}

// checkClear refuses to go back to the environment's secret while the host it is
// sent to was changed here: that would hand it to whoever chose the host.
func (s *Store) checkClear(secret Def, updates map[string]string) error {
	if strings.TrimSpace(s.env(secret.Key)) == "" {
		return nil
	}
	for _, d := range Defs {
		if d.With != secret.Key {
			continue
		}
		next, changed := updates[d.Key]
		if _, overridden := s.stored(d.Key); overridden && (!changed || strings.TrimSpace(next) != "") {
			return apierr.Validation(fmt.Sprintf("Clear %s as well, so the server's own %s only goes to the server's own host.",
				d.Label, strings.ToLower(secret.Label)))
		}
	}
	return nil
}

// Change is one applied edit, for the audit log. Values are never included.
type Change struct {
	Key     string
	Cleared bool
}

// Apply stores new values in one transaction. An empty value removes the
// override so the environment variable applies again. It returns what changed.
func (s *Store) Apply(ctx context.Context, actor uuid.UUID, updates map[string]string) ([]Change, error) {
	if err := s.Check(updates); err != nil {
		return nil, err
	}
	var changes []Change
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for k, v := range updates {
			v = strings.TrimSpace(v)
			if v == "" {
				tag, err := tx.Exec(ctx, `DELETE FROM integration_settings WHERE key = $1`, k)
				if err != nil {
					return err
				}
				if tag.RowsAffected() > 0 {
					changes = append(changes, Change{Key: k, Cleared: true})
				}
				continue
			}
			enc, err := s.encrypt(v)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO integration_settings (key, value_enc, updated_by, updated_at)
				VALUES ($1, $2, $3, now())
				ON CONFLICT (key) DO UPDATE SET value_enc = $2, updated_by = $3, updated_at = now()`,
				k, enc, actor); err != nil {
				return err
			}
			changes = append(changes, Change{Key: k})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache = nil // re-read on the next Get
	s.mu.Unlock()
	return changes, nil
}
