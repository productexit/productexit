package service

import (
	"context"
	"crypto/sha1" //nolint:gosec
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeHIBP serves the range API. If pwned is non-empty its hash is listed.
func fakeHIBP(t *testing.T, pwned string, status int, calls *atomic.Int32, gotPath *atomic.Value) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if gotPath != nil {
			gotPath.Store(r.URL.Path + "|" + r.Header.Get("Add-Padding"))
		}
		if status != http.StatusOK {
			http.Error(w, "boom", status)
			return
		}
		_, _ = w.Write([]byte("0018A45C4D1DEF81644B54AB7F969B88D65:0\r\n00D4F6E8FA6EECAD2A3AA415EEC418D38EC:2\r\n"))
		if pwned != "" {
			sum := sha1.Sum([]byte(pwned)) //nolint:gosec
			h := strings.ToUpper(hex.EncodeToString(sum[:]))
			_, _ = w.Write([]byte(h[5:] + ":42\r\n"))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBreachCheckerBreached(t *testing.T) {
	var calls atomic.Int32
	var path atomic.Value
	srv := fakeHIBP(t, "hunter2hunter2hunter2", 200, &calls, &path)
	got, err := NewBreachCheckerAt(srv.URL).Pwned(context.Background(), "hunter2hunter2hunter2")
	if err != nil || !got {
		t.Fatalf("got %v, %v; want breached", got, err)
	}
	sum := sha1.Sum([]byte("hunter2hunter2hunter2")) //nolint:gosec
	want := "/range/" + strings.ToUpper(hex.EncodeToString(sum[:]))[:5] + "|true"
	if path.Load() != want {
		t.Fatalf("request = %v, want %v (only the 5-char prefix, with padding)", path.Load(), want)
	}
}

func TestBreachCheckerNotBreachedAndPaddingIgnored(t *testing.T) {
	var calls atomic.Int32
	srv := fakeHIBP(t, "", 200, &calls, nil)
	got, err := NewBreachCheckerAt(srv.URL).Pwned(context.Background(), "a-unique-passphrase-123")
	if err != nil || got {
		t.Fatalf("got %v, %v; want not breached", got, err)
	}
}

func TestBreachCheckerErrorIsReturned(t *testing.T) {
	var calls atomic.Int32
	srv := fakeHIBP(t, "", http.StatusInternalServerError, &calls, nil)
	if _, err := NewBreachCheckerAt(srv.URL).Pwned(context.Background(), "whatever-password-1"); err == nil {
		t.Fatal("want an error on HTTP 500")
	}
}

func TestCheckPasswordBreachFailsOpenAndToggle(t *testing.T) {
	svc := newTestAuthService(t) // needs the database for the platform setting
	ctx := context.Background()
	reset := func() {
		_, _ = svc.pool.Exec(ctx, `DELETE FROM platform_settings WHERE key = 'password_breach_check'`)
	}
	reset()
	t.Cleanup(reset)

	var calls atomic.Int32
	breached := fakeHIBP(t, "pwned-password-xyz", 200, &calls, nil)
	svc.WithBreachChecker(NewBreachCheckerAt(breached.URL))
	wantCode(t, svc.checkPasswordBreach(ctx, "pwned-password-xyz"), "PASSWORD_BREACHED")
	if err := svc.checkPasswordBreach(ctx, "fine-password-abc-987"); err != nil {
		t.Fatalf("clean password refused: %v", err)
	}

	// Toggle off: no call is made and the breached password passes.
	if _, err := svc.pool.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ('password_breach_check', 'false') ON CONFLICT (key) DO UPDATE SET value = 'false'`); err != nil {
		t.Fatal(err)
	}
	before := calls.Load()
	if err := svc.checkPasswordBreach(ctx, "pwned-password-xyz"); err != nil {
		t.Fatalf("toggle off still refused: %v", err)
	}
	if calls.Load() != before {
		t.Fatal("HIBP was called with the toggle off")
	}
	reset()

	// HIBP down: fail open.
	down := fakeHIBP(t, "pwned-password-xyz", http.StatusServiceUnavailable, &calls, nil)
	svc.WithBreachChecker(NewBreachCheckerAt(down.URL))
	if err := svc.checkPasswordBreach(ctx, "pwned-password-xyz"); err != nil {
		t.Fatalf("outage blocked the password: %v", err)
	}
}
