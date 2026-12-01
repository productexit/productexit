package errtrack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
)

const (
	jwt        = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	resetToken = "q3Zt9fK2mX7pLw8cRv1nHy6bGd4sJa0eTu5oIiQrVkA"
	hookToken  = "s3cretHookToken"
	recordID   = "0b6f1c1e-1111-4222-8333-444455556666"
)

func TestScrub(t *testing.T) {
	tests := []struct {
		in     string
		banned []string
		kept   []string
	}{
		{in: "550 5.1.1 <jane.doe+x@example.co.uk>: no such user", banned: []string{"jane", "example.co.uk"}, kept: []string{"550", "[email]"}},
		{in: "unknown buyer jane%40example.com", banned: []string{"jane"}},
		{in: `Get "https://user:hunter2pass@api.escrow.com/2017-09-01/customer/me?email=a@b.com": timeout`,
			banned: []string{"hunter2pass", "a@b.com", "email="}, kept: []string{"api.escrow.com", "timeout"}},
		{in: "POST /api/v1/webhooks/escrowcom/" + hookToken + " failed", banned: []string{hookToken}, kept: []string{"/webhooks/escrowcom/{token}"}},
		{in: "GET https://shop.test/api/v1/webhooks/escrowcom/" + hookToken, banned: []string{hookToken}},
		{in: "redirect to /reset-password?token=" + resetToken, banned: []string{resetToken, "token="}, kept: []string{"/reset-password"}},
		{in: "bad link /verify-email#" + resetToken, banned: []string{resetToken}},
		{in: "unsubscribe ?token=abc.def123", banned: []string{"abc.def123"}},
		{in: "share=9f2c1ab0 rejected", banned: []string{"9f2c1ab0"}},
		{in: "token " + resetToken + " expired", banned: []string{resetToken}},
		{in: "hash 2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae mismatch", banned: []string{"2c26b46b"}},
		{in: "Authorization: Bearer abc123def456", banned: []string{"abc123def456"}},
		{in: "sent bearer abc123def456", banned: []string{"abc123def456"}},
		{in: "Cookie: pe_refresh=abc; ref=XyZ12345", banned: []string{"abc;", "XyZ12345"}},
		{in: "jwt " + jwt, banned: []string{"eyJ"}},
		{in: "key sk_live_51H8abcdEFGH rejected, whsec_abcdefgh12345678", banned: []string{"51H8abcd", "abcdefgh1234"}},
		{in: `password="correct horse"`, banned: []string{"correct"}},
		{in: "referral /r/AbCd1234 failed", banned: []string{"AbCd1234"}, kept: []string{"/r/{code}"}},
		{in: `duplicate key: Key (display_name)=(Jane Doe) already exists`, banned: []string{"Jane"}},
		{in: `invalid input syntax for type uuid: "Jane Doe, 42 High Street"`, banned: []string{"Jane", "High Street"}},
		{in: "dial tcp 203.0.113.9:5432: refused; 2001:db8:85a3:0:0:8a2e:370:7334 too", banned: []string{"203.0.113.9", "8a2e"}},
		// What an engineer needs stays.
		{in: `close auction ` + recordID + `: ERROR: relation "listings" does not exist (SQLSTATE 42P01)`,
			kept: []string{recordID, `"listings"`, "SQLSTATE 42P01", "close auction"}},
		{in: "violates unique constraint idx_offers_one_pending_per_buyer_and_listing", kept: []string{"idx_offers_one_pending_per_buyer_and_listing"}},
		{in: "panic: runtime error: index out of range [0] with length 0", kept: []string{"index out of range [0] with length 0"}},
	}
	for _, tt := range tests {
		got := Scrub(tt.in)
		for _, b := range tt.banned {
			if strings.Contains(got, b) {
				t.Errorf("Scrub(%q) = %q, still holds %q", tt.in, got, b)
			}
		}
		for _, k := range tt.kept {
			if !strings.Contains(got, k) {
				t.Errorf("Scrub(%q) = %q, lost %q", tt.in, got, k)
			}
		}
	}
	if got := Scrub(strings.Repeat("word ", 100000)); len(got) > maxMessageLen+4 {
		t.Errorf("length = %d", len(got))
	}
}

func enable(t *testing.T) *sentry.MockTransport {
	t.Helper()
	transport := &sentry.MockTransport{}
	if err := Init(Options{DSN: "https://public@o1.ingest.sentry.io/2", Environment: "test", Release: "r1", Transport: transport}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Init(Options{}) })
	return transport
}

func payload(t *testing.T, e *sentry.Event) string {
	t.Helper()
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOffWithoutADSN(t *testing.T) {
	t.Setenv("SENTRY_DSN", "https://public@o1.ingest.sentry.io/2") // only Options count
	if err := Init(Options{}); err != nil || Enabled() {
		t.Fatalf("err = %v, enabled = %v", err, Enabled())
	}
	Capture(context.Background(), errors.New("x"), nil)
	CapturePanic(context.Background(), "x", nil)
	CaptureRequest(httptest.NewRequest(http.MethodGet, "/", nil), errors.New("x"))
	Flush(time.Millisecond)
}

func TestBadDSNIsRefusedWithoutBeingRepeated(t *testing.T) {
	err := Init(Options{DSN: "not-a-dsn-hunter2"})
	if err == nil || Enabled() || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("err = %v, enabled = %v", err, Enabled())
	}
}

func TestRequestEventsCarryNothingFromTheRequest(t *testing.T) {
	transport := enable(t)
	r := chi.NewRouter()
	r.Post("/api/v1/webhooks/escrowcom/{token}", func(_ http.ResponseWriter, req *http.Request) {
		CaptureRequest(req, fmt.Errorf("store event for jane@example.com: %w", errors.New("boom "+resetToken)))
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/escrowcom/"+hookToken+"?share=abc123", strings.NewReader(`{"ssn":"BODYSECRET"}`))
	req.Header.Set("Authorization", "Bearer HEADERSECRET")
	req.Header.Set("Cookie", "pe_refresh=COOKIESECRET")
	req.Header.Set("User-Agent", "AGENTSECRET")
	r.ServeHTTP(httptest.NewRecorder(), req)

	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	body := payload(t, events[0])
	for _, banned := range []string{hookToken, resetToken, "jane@", "abc123", "BODYSECRET", "HEADERSECRET", "COOKIESECRET", "AGENTSECRET", "192.0.2.1", "server_name", "/Users/"} {
		if strings.Contains(body, banned) {
			t.Errorf("event holds %q: %s", banned, body)
		}
	}
	e := events[0]
	if e.Transaction != "POST /api/v1/webhooks/escrowcom/{token}" || e.Tags["route"] != "/api/v1/webhooks/escrowcom/{token}" {
		t.Errorf("transaction = %q, tags = %v", e.Transaction, e.Tags)
	}
	if e.Request != nil || !e.User.IsEmpty() || len(e.Breadcrumbs) > 0 || len(e.Contexts) > 0 || len(e.Modules) > 0 || e.ServerName != "" {
		t.Errorf("unexpected context: %s", body)
	}
	if e.Release != "r1" || e.Environment != "test" || len(e.Exception) == 0 {
		t.Errorf("event = %s", body)
	}
}

func TestSanitizeDropsEverythingNotAllowed(t *testing.T) {
	out := sanitize(&sentry.Event{
		Message:     "mail jane@example.com",
		ServerName:  "host-1",
		User:        sentry.User{Email: "jane@example.com", IPAddress: "203.0.113.9"},
		Request:     &sentry.Request{URL: "https://x.test/?token=1", Cookies: "c=1"},
		Breadcrumbs: []*sentry.Breadcrumb{{Message: "crumb"}},
		Contexts:    map[string]sentry.Context{"extra": {"k": "v"}},
		Tags:        map[string]string{"task": "send for jane@example.com", "email": "jane@example.com"},
		Exception: []sentry.Exception{{Type: "T", Value: "v", Stacktrace: &sentry.Stacktrace{Frames: []sentry.Frame{{
			Function: "f", Filename: "/Users/jane/src/server/internal/x/y.go", AbsPath: "/Users/jane/src/server/internal/x/y.go",
			Vars: map[string]any{"password": "p"}, ContextLine: "secret := 1", Lineno: 7,
		}}}}},
	}, nil)
	body := payload(t, out)
	for _, banned := range []string{"jane", "203.0.113.9", "host-1", "token=1", "crumb", "secret :=", "password", "extra"} {
		if strings.Contains(body, banned) {
			t.Errorf("event holds %q: %s", banned, body)
		}
	}
	if f := out.Exception[0].Stacktrace.Frames[0]; f.Filename != "x/y.go" || f.Lineno != 7 {
		t.Errorf("frame = %+v", f)
	}
}

func explode() { panic("nil buyer jane@example.com") }

func TestPanicsKeepTheirStack(t *testing.T) {
	transport := enable(t)
	func() {
		defer func() { CapturePanic(context.Background(), recover(), Tags{"task": "unit"}) }()
		explode()
	}()
	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	body := payload(t, events[0])
	if !strings.Contains(body, `"function":"explode"`) || strings.Contains(body, "jane") {
		t.Errorf("event = %s", body)
	}
}

func TestRepeatsAreThrottled(t *testing.T) {
	transport := enable(t)
	now := time.Now()
	current.Load().now = func() time.Time { return now }
	for range 5 {
		Capture(context.Background(), errors.New("same"), Tags{"loop": "a"})
	}
	Capture(context.Background(), errors.New("other"), Tags{"loop": "a"})
	Capture(context.Background(), errors.New("same"), Tags{"loop": "b"})
	if n := len(transport.Events()); n != 3 {
		t.Fatalf("events = %d, want 3", n)
	}
	now = now.Add(taskRepeat + time.Second)
	Capture(context.Background(), errors.New("same"), Tags{"loop": "a"})
	if n := len(transport.Events()); n != 4 {
		t.Fatalf("events = %d, want 4", n)
	}
}

func TestCancelledRequestsAreNotReported(t *testing.T) {
	transport := enable(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	CaptureRequest(httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx), fmt.Errorf("query: %w", context.Canceled))
	if n := len(transport.Events()); n != 0 {
		t.Fatalf("events = %d", n)
	}
}
