package integrations

import (
	"context"
	"log/slog"
	"strings"

	"github.com/productexit/productexit/server/internal/apns"
)

// States of an integration in the startup report.
const (
	StateConfigured    = "configured"
	StateIncomplete    = "incomplete"
	StateNotConfigured = "not configured"
)

// Status is one integration in the startup report. It names settings and never
// holds their values.
type Status struct {
	Name  string
	State string
	// Level is how loudly to log it. Outside production it is always Info.
	Level slog.Level
	// Missing lists the settings that are not set.
	Missing []string
	// Detail says what doesn't work, or what to watch out for.
	Detail string
}

type check struct {
	name     string
	required []string
	// webhook verifies incoming webhooks, which production refuses without it.
	webhook string
	// triggers are the settings that show someone began setting it up. Empty
	// means any of required or webhook.
	triggers []string
	// absent is the level when it isn't set up at all in production.
	absent slog.Level
	impact string
}

var checks = []check{
	{name: "email", required: []string{"SMTP_HOST", "EMAIL_FROM"}, absent: slog.LevelError,
		impact: "NO EMAIL IS SENT: address confirmation (which admin promotion needs), password reset and notifications won't arrive"},
	{name: "stripe", required: []string{"STRIPE_SECRET_KEY"}, webhook: "STRIPE_WEBHOOK_SECRET", absent: slog.LevelError,
		impact: "identity verification and payments are unavailable"},
	{name: "stripe_connect", required: []string{"STRIPE_CONNECT_CLIENT_ID", "STRIPE_SECRET_KEY"}, webhook: "STRIPE_CONNECT_WEBHOOK_SECRET",
		triggers: []string{"STRIPE_CONNECT_CLIENT_ID", "STRIPE_CONNECT_WEBHOOK_SECRET"}, absent: slog.LevelWarn,
		impact: "sellers can't connect Stripe revenue"},
	{name: "escrow", required: []string{"ESCROW_API_EMAIL", "ESCROW_API_KEY"}, webhook: "ESCROW_WEBHOOK_TOKEN", absent: slog.LevelError,
		impact: "buyers can't fund deals"},
	{name: "checkr", required: []string{"CHECKR_API_KEY"}, webhook: "CHECKR_WEBHOOK_SECRET", absent: slog.LevelWarn,
		impact: "background checks are unavailable"},
	{name: "github", required: []string{"GITHUB_APP_ID", "GITHUB_APP_SLUG", "GITHUB_APP_PRIVATE_KEY", "GITHUB_CLIENT_ID", "GITHUB_CLIENT_SECRET"},
		webhook: "GITHUB_WEBHOOK_SECRET", absent: slog.LevelWarn,
		impact: "code stats and repository transfer checks are unavailable"},
	{name: "turnstile", required: []string{"TURNSTILE_SITE_KEY", "TURNSTILE_SECRET_KEY"}, absent: slog.LevelError,
		impact: "signup, login, valuation and the newsletter return 503 until bot protection is configured"},
	{name: "facebook_page", required: []string{"META_PAGE_ID", "META_PAGE_ACCESS_TOKEN"}, absent: slog.LevelWarn,
		impact: "new listings are not posted to Product Exit's Facebook Page"},
	{name: "meta_ads", required: []string{"META_AD_ACCOUNT_ID", "META_SYSTEM_USER_TOKEN", "META_PAGE_ID", "META_APP_SECRET"},
		triggers: []string{"META_AD_ACCOUNT_ID", "META_SYSTEM_USER_TOKEN"}, absent: slog.LevelWarn,
		impact: "boosts are not run through the Meta Marketing API; staff run them by hand in Ads Manager"},
	{name: "x", required: []string{"X_API_KEY", "X_API_SECRET", "X_ACCESS_TOKEN", "X_ACCESS_SECRET"}, absent: slog.LevelWarn,
		impact: "new listings are not posted to Product Exit's X account"},
	{name: "apns", required: []string{"APNS_KEY_ID", "APNS_TEAM_ID", "APNS_PRIVATE_KEY"}, absent: slog.LevelWarn,
		impact: "the iPhone app gets no push notifications"},
	{name: "resend", webhook: "RESEND_WEBHOOK_SECRET", absent: slog.LevelWarn,
		impact: "hard bounces and spam complaints are not recorded, so those addresses keep being mailed"},
}

// Report says which integrations are set up. get is Store.Get, so values saved
// in the admin portal count alongside the environment.
func Report(get func(key string) string, production bool) []Status {
	set := func(key string) bool { return strings.TrimSpace(get(key)) != "" }
	out := make([]Status, 0, len(checks)+1)
	for _, c := range checks {
		st := Status{Name: c.name, State: StateConfigured, Level: slog.LevelInfo}
		keys := c.required
		if c.webhook != "" {
			keys = append(keys[:len(keys):len(keys)], c.webhook)
		}
		for _, k := range keys {
			if !set(k) {
				st.Missing = append(st.Missing, k)
			}
		}
		triggers := c.triggers
		if len(triggers) == 0 {
			triggers = keys
		}
		started := false
		for _, k := range triggers {
			started = started || set(k)
		}
		incomplete := false
		for _, k := range c.required {
			incomplete = incomplete || !set(k)
		}
		switch {
		case !started:
			st.State, st.Level, st.Detail = StateNotConfigured, c.absent, c.impact
		case incomplete:
			st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError, c.impact
		case len(st.Missing) > 0: // only the webhook secret
			st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError, "its webhooks are rejected without "+c.webhook
		}
		switch c.name {
		case "email":
			if set("SMTP_USERNAME") != set("SMTP_PASSWORD") {
				st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError, "set both SMTP_USERNAME and SMTP_PASSWORD, or neither"
			}
		case "apns":
			if st.State == StateConfigured {
				if _, err := apns.ParseKey(get("APNS_PRIVATE_KEY")); err != nil {
					st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError,
						"APNS_PRIVATE_KEY is set but unreadable: nothing is pushed"
				}
			}
		case "stripe":
			if st.State == StateConfigured && strings.HasPrefix(get("STRIPE_SECRET_KEY"), "sk_test_") {
				st.Level, st.Detail = slog.LevelWarn, "STRIPE_SECRET_KEY is a test-mode key"
			}
		case "escrow":
			if st.State == StateConfigured && strings.Contains(get("ESCROW_API_BASE"), "sandbox") {
				st.Level, st.Detail = slog.LevelWarn, "ESCROW_API_BASE points at the sandbox"
			}
			// The previous token is only for a rotation in progress
			// (docs/runbooks/webhook-secret-rotation.md); left set, the old URL keeps working.
			if set("ESCROW_WEBHOOK_TOKEN_PREVIOUS") && st.State == StateConfigured {
				st.Level = slog.LevelWarn
				st.Detail = strings.TrimPrefix(st.Detail+"; ", "; ") +
					"ESCROW_WEBHOOK_TOKEN_PREVIOUS is set, so the old webhook URL is still accepted: clear it once Escrow.com calls the new one"
			}
		}
		out = append(out, st)
	}
	out = append(out, storageStatus(get, set))
	if !production {
		for i := range out {
			out[i].Level = slog.LevelInfo
		}
	}
	return out
}

// storageStatus reports whether the chosen data-room storage driver can work.
// It never stops startup: the portal is where an operator fixes it.
func storageStatus(get func(string) string, set func(string) bool) Status {
	st := Status{Name: "file_storage", State: StateConfigured, Level: slog.LevelInfo}
	switch strings.ToLower(strings.TrimSpace(get("STORAGE_DRIVER"))) {
	case "", "local":
		st.Level = slog.LevelWarn
		st.Detail = "avatars, logos, gallery images, the OG cache, data-room files and exports are on local disk " +
			"under AVATAR_DIR: back it up, and set STORAGE_DRIVER=s3 before running more than one instance. " +
			"Switching drivers does not copy objects"
	case "s3":
		for _, k := range []string{"S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"} {
			if !set(k) {
				st.Missing = append(st.Missing, k)
			}
		}
		st.Detail = "avatars, logos, gallery images, the OG cache, data-room files and exports share one S3 bucket " +
			"(prefixes avatars/, logos/, product-images/, og/). AVATAR_DIR is not used. Switching drivers does not copy objects"
		if len(st.Missing) > 0 {
			st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError,
				"image, data-room and export uploads fail until the bucket and keys are set"
		}
	default:
		st.State, st.Level, st.Detail = StateIncomplete, slog.LevelError,
			"STORAGE_DRIVER must be local or s3: image, data-room and export uploads fail"
	}
	return st
}

// Unreadable lists saved settings that can't be decrypted with the current key.
// Get ignores them, so the environment value applies instead.
func (s *Store) Unreadable(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value_enc FROM integration_settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var key string
		var enc []byte
		if err := rows.Scan(&key, &enc); err != nil {
			return nil, err
		}
		if _, err := s.decrypt(enc); err != nil {
			out = append(out, key)
		}
	}
	return out, rows.Err()
}
