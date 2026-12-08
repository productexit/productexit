package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/auth"
)

func newReferralTestHandler(secure bool) http.Handler {
	return NewHandler(Deps{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:           fakeDB{},
		Signer:       auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute),
		CookieSecure: secure,
	})
}

// L-7: the referral link carries the code in the URL and sets no cookie, so
// the "essential cookies only" Cookie Policy stays true.
func TestReferralLandingRedirectsWithoutACookie(t *testing.T) {
	h := newReferralTestHandler(true)
	rec := do(h, http.MethodGet, "/r/AbCd1234", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/signup?referral=AbCd1234" {
		t.Fatalf("Location = %q", got)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("Set-Cookie = %q, want none", got)
	}
}

func TestReferralLandingExpiresTheLegacyCookie(t *testing.T) {
	h := newReferralTestHandler(true)
	rec := do(h, http.MethodGet, "/r/AbCd1234", http.Header{"Cookie": {"ref=Old12345"}})
	if got := rec.Header().Get("Location"); got != "/signup?referral=AbCd1234" {
		t.Fatalf("Location = %q", got)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v, want one expiry", cookies)
	}
	c := cookies[0]
	if c.Name != "ref" || c.Value != "" || c.MaxAge >= 0 || c.Path != "/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expiry cookie = %+v", c)
	}
}

func TestSignupReferralCode(t *testing.T) {
	for in, want := range map[string]string{
		"AbCd1234":      "AbCd1234",
		" AbCd1234\n":   "AbCd1234",
		"":              "",
		"short":         "",
		"AbCd12345":     "",
		"AbCd-234":      "",
		"<script>x</s>": "",
	} {
		if got := signupReferralCode(in); got != want {
			t.Errorf("signupReferralCode(%q) = %q, want %q", in, got, want)
		}
	}
}
