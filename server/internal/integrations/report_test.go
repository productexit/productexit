package integrations

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func statusOf(t *testing.T, report []Status, name string) Status {
	t.Helper()
	i := slices.IndexFunc(report, func(s Status) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("no %s in the report", name)
	}
	return report[i]
}

// testP8 is a throwaway P-256 key in App Store Connect's .p8 form.
var testP8 = func() string {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}()

func TestReport(t *testing.T) {
	smtp := map[string]string{"SMTP_HOST": "smtp.test", "EMAIL_FROM": "a@b.test"}
	tests := []struct {
		name        string
		values      map[string]string
		integration string
		state       string
		level       slog.Level
		missing     []string
	}{
		{"email missing", nil, "email", StateNotConfigured, slog.LevelError, []string{"SMTP_HOST", "EMAIL_FROM"}},
		{"email set", smtp, "email", StateConfigured, slog.LevelInfo, nil},
		{"email without From", map[string]string{"SMTP_HOST": "smtp.test"}, "email", StateIncomplete, slog.LevelError, []string{"EMAIL_FROM"}},
		{"email half authenticated", map[string]string{"SMTP_HOST": "h", "EMAIL_FROM": "f", "SMTP_USERNAME": "u"}, "email", StateIncomplete, slog.LevelError, nil},
		{"blank counts as missing", map[string]string{"SMTP_HOST": "  ", "EMAIL_FROM": " "}, "email", StateNotConfigured, slog.LevelError, []string{"SMTP_HOST", "EMAIL_FROM"}},
		{"stripe without webhook secret", map[string]string{"STRIPE_SECRET_KEY": "sk_live_x"}, "stripe", StateIncomplete, slog.LevelError, []string{"STRIPE_WEBHOOK_SECRET"}},
		{"stripe live", map[string]string{"STRIPE_SECRET_KEY": "sk_live_x", "STRIPE_WEBHOOK_SECRET": "whsec_x"}, "stripe", StateConfigured, slog.LevelInfo, nil},
		{"stripe test key", map[string]string{"STRIPE_SECRET_KEY": "sk_test_x", "STRIPE_WEBHOOK_SECRET": "whsec_x"}, "stripe", StateConfigured, slog.LevelWarn, nil},
		{"connect unused despite stripe key", map[string]string{"STRIPE_SECRET_KEY": "sk_live_x"}, "stripe_connect", StateNotConfigured, slog.LevelWarn,
			[]string{"STRIPE_CONNECT_CLIENT_ID", "STRIPE_CONNECT_WEBHOOK_SECRET"}},
		{"connect without webhook secret", map[string]string{"STRIPE_SECRET_KEY": "k", "STRIPE_CONNECT_CLIENT_ID": "ca_x"}, "stripe_connect", StateIncomplete, slog.LevelError,
			[]string{"STRIPE_CONNECT_WEBHOOK_SECRET"}},
		{"escrow missing", nil, "escrow", StateNotConfigured, slog.LevelError,
			[]string{"ESCROW_API_EMAIL", "ESCROW_API_KEY", "ESCROW_WEBHOOK_TOKEN"}},
		{"escrow sandbox", map[string]string{"ESCROW_API_EMAIL": "e", "ESCROW_API_KEY": "k", "ESCROW_WEBHOOK_TOKEN": "t", "ESCROW_API_BASE": "https://api.escrow-sandbox.com/x"},
			"escrow", StateConfigured, slog.LevelWarn, nil},
		{"escrow rotating token", map[string]string{"ESCROW_API_EMAIL": "e", "ESCROW_API_KEY": "k", "ESCROW_WEBHOOK_TOKEN": "t", "ESCROW_WEBHOOK_TOKEN_PREVIOUS": "o"},
			"escrow", StateConfigured, slog.LevelWarn, nil},
		{"checkr optional", nil, "checkr", StateNotConfigured, slog.LevelWarn, []string{"CHECKR_API_KEY", "CHECKR_WEBHOOK_SECRET"}},
		{"checkr webhook secret only", map[string]string{"CHECKR_WEBHOOK_SECRET": "s"}, "checkr", StateIncomplete, slog.LevelError, []string{"CHECKR_API_KEY"}},
		{"github optional", nil, "github", StateNotConfigured, slog.LevelWarn,
			[]string{"GITHUB_APP_ID", "GITHUB_APP_SLUG", "GITHUB_APP_PRIVATE_KEY", "GITHUB_CLIENT_ID", "GITHUB_CLIENT_SECRET", "GITHUB_WEBHOOK_SECRET"}},
		{"turnstile missing", nil, "turnstile", StateNotConfigured, slog.LevelError, []string{"TURNSTILE_SITE_KEY", "TURNSTILE_SECRET_KEY"}},
		{"turnstile site key only", map[string]string{"TURNSTILE_SITE_KEY": "0xpub"}, "turnstile", StateIncomplete, slog.LevelError, []string{"TURNSTILE_SECRET_KEY"}},
		{"turnstile set", map[string]string{"TURNSTILE_SITE_KEY": "0xpub", "TURNSTILE_SECRET_KEY": "0xsecret"}, "turnstile", StateConfigured, slog.LevelInfo, nil},
		{"resend optional", nil, "resend", StateNotConfigured, slog.LevelWarn, []string{"RESEND_WEBHOOK_SECRET"}},
		{"resend set", map[string]string{"RESEND_WEBHOOK_SECRET": "whsec_x"}, "resend", StateConfigured, slog.LevelInfo, nil},
		{"facebook optional", nil, "facebook_page", StateNotConfigured, slog.LevelWarn, []string{"META_PAGE_ID", "META_PAGE_ACCESS_TOKEN"}},
		{"facebook without token", map[string]string{"META_PAGE_ID": "1"}, "facebook_page", StateIncomplete, slog.LevelError, []string{"META_PAGE_ACCESS_TOKEN"}},
		{"meta ads optional", map[string]string{"META_PAGE_ID": "1", "META_APP_SECRET": "s"}, "meta_ads", StateNotConfigured, slog.LevelWarn,
			[]string{"META_AD_ACCOUNT_ID", "META_SYSTEM_USER_TOKEN"}},
		{"meta ads without the page", map[string]string{"META_AD_ACCOUNT_ID": "act_1", "META_SYSTEM_USER_TOKEN": "t"}, "meta_ads",
			StateIncomplete, slog.LevelError, []string{"META_PAGE_ID", "META_APP_SECRET"}},
		{"meta ads set", map[string]string{"META_AD_ACCOUNT_ID": "act_1", "META_SYSTEM_USER_TOKEN": "t", "META_PAGE_ID": "1", "META_APP_SECRET": "s"},
			"meta_ads", StateConfigured, slog.LevelInfo, nil},
		{"x optional", nil, "x", StateNotConfigured, slog.LevelWarn, []string{"X_API_KEY", "X_API_SECRET", "X_ACCESS_TOKEN", "X_ACCESS_SECRET"}},
		{"x set", map[string]string{"X_API_KEY": "a", "X_API_SECRET": "b", "X_ACCESS_TOKEN": "c", "X_ACCESS_SECRET": "d"}, "x", StateConfigured, slog.LevelInfo, nil},
		{"apns optional", nil, "apns", StateNotConfigured, slog.LevelWarn, []string{"APNS_KEY_ID", "APNS_TEAM_ID", "APNS_PRIVATE_KEY"}},
		{"apns without the key", map[string]string{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T"}, "apns", StateIncomplete, slog.LevelError, []string{"APNS_PRIVATE_KEY"}},
		{"apns set", map[string]string{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T", "APNS_PRIVATE_KEY": testP8}, "apns", StateConfigured, slog.LevelInfo, nil},
		{"apns unreadable key", map[string]string{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T", "APNS_PRIVATE_KEY": "p8"}, "apns", StateIncomplete, slog.LevelError, nil},
		{"local storage", nil, "file_storage", StateConfigured, slog.LevelWarn, nil},
		{"s3 complete", map[string]string{"STORAGE_DRIVER": "S3", "S3_BUCKET": "b", "S3_ACCESS_KEY_ID": "a", "S3_SECRET_ACCESS_KEY": "s"},
			"file_storage", StateConfigured, slog.LevelInfo, nil},
		{"s3 incomplete", map[string]string{"STORAGE_DRIVER": "s3", "S3_BUCKET": "b"}, "file_storage", StateIncomplete, slog.LevelError,
			[]string{"S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"}},
		{"unknown driver", map[string]string{"STORAGE_DRIVER": "gcs"}, "file_storage", StateIncomplete, slog.LevelError, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			get := func(k string) string { return tc.values[k] }
			got := statusOf(t, Report(get, true), tc.integration)
			if got.State != tc.state || got.Level != tc.level || !slices.Equal(got.Missing, tc.missing) {
				t.Errorf("got %s %v %q, want %s %v %q", got.State, got.Level, got.Missing, tc.state, tc.level, tc.missing)
			}
			for _, s := range Report(get, false) {
				if s.Level != slog.LevelInfo {
					t.Errorf("development: %s logs at %v", s.Name, s.Level)
				}
			}
		})
	}
}

func TestStorageReportCoversImages(t *testing.T) {
	local := statusOf(t, Report(func(string) string { return "" }, true), "file_storage")
	if !strings.Contains(local.Detail, "avatars") || !strings.Contains(local.Detail, "does not copy") {
		t.Fatalf("local: %s", local.Detail)
	}
	get := func(k string) string {
		switch k {
		case "STORAGE_DRIVER":
			return "s3"
		case "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY":
			return "x"
		default:
			return ""
		}
	}
	s3 := statusOf(t, Report(get, true), "file_storage")
	if s3.State != StateConfigured || !strings.Contains(s3.Detail, "one S3 bucket") || strings.Contains(s3.Detail, "stay under") {
		t.Fatalf("s3: %+v", s3)
	}
}

func TestReportNeverHoldsValues(t *testing.T) {
	const value = "sk_test_do-not-print-sandbox"
	get := func(string) string { return value }
	if out := fmt.Sprintf("%+v", Report(get, true)); strings.Contains(out, "do-not-print") {
		t.Fatalf("report holds a value: %s", out)
	}
}

// Every setting the report names must be one the portal can save.
func TestReportKeysAreEditable(t *testing.T) {
	for _, s := range Report(func(string) string { return "" }, true) {
		for _, k := range s.Missing {
			if _, ok := Lookup(k); !ok {
				t.Errorf("%s: %s is not in Defs", s.Name, k)
			}
		}
	}
}
