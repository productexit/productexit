package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripeidentity"
)

func TestIdentityNotConfigured(t *testing.T) {
	svc := NewIdentityService(nil, nil, IdentityOptions{})
	_, _, err := svc.Start(t.Context(), uuid.Nil)
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 503 {
		t.Fatalf("got %v", err)
	}
}

func TestIdentityWebhookRejectsBadSignature(t *testing.T) {
	svc := NewIdentityService(nil, nil, IdentityOptions{WebhookSecret: "whsec_test"})
	err := svc.HandleWebhook(t.Context(), []byte(`{"type":"identity.verification_session.verified"}`), "t=1,v1=deadbeef")
	wantCode(t, err, "UNAUTHORIZED")

	unsigned := NewIdentityService(nil, nil, IdentityOptions{})
	err = unsigned.HandleWebhook(t.Context(), []byte(`{}`), "")
	wantCode(t, err, "UNAUTHORIZED")
}

func TestStripeHostedURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://verify.stripe.com/start/abc":  true,
		"http://verify.stripe.com/start/abc":   false,
		"https://verify.stripe.com.evil.io/":   false,
		"https://evil.io/?u=verify.stripe.com": false,
		"javascript:alert(1)":                  false,
	} {
		if got := stripeHostedURL(raw); got != want {
			t.Errorf("%s: got %v", raw, got)
		}
	}
}

// fakeStripe is a minimal Identity API: sessions are created, then their
// status is set by the test.
type fakeStripe struct {
	mu       sync.Mutex
	sessions map[string]*fakeSession
	creates  int
}

type fakeSession struct{ status, lastError string }

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost && r.URL.Path == "/identity/verification_sessions" {
		f.creates++
		id := fmt.Sprintf("vs_test_%s_%d", uuid.NewString()[:8], f.creates)
		f.sessions[id] = &fakeSession{status: "requires_input"}
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"requires_input","url":"https://verify.stripe.com/start/%s"}`, id, id)
		return
	}
	id := r.URL.Path[len("/identity/verification_sessions/"):]
	s, ok := f.sessions[id]
	if !ok {
		http.Error(w, `{"error":{}}`, http.StatusNotFound)
		return
	}
	link := "null"
	if s.status == "requires_input" {
		link = strconv.Quote("https://verify.stripe.com/start/" + id + "/resume")
	}
	lastErr := "null"
	if s.lastError != "" {
		lastErr = fmt.Sprintf(`{"code":%q}`, s.lastError)
	}
	_, _ = fmt.Fprintf(w, `{"id":%q,"status":%q,"url":%s,"last_error":%s}`, id, s.status, link, lastErr)
}

func (f *fakeStripe) set(id, status, lastError string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[id] = &fakeSession{status: status, lastError: lastError}
}

func signStripe(secret string, body []byte, at time.Time) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func TestIdentityVerificationFlow(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := &fakeStripe{sessions: map[string]*fakeSession{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	const secret = "whsec_test"
	svc := NewIdentityService(pool, stripeidentity.New("sk_test", srv.URL), IdentityOptions{
		ReturnURL:     "http://localhost:5173/profile",
		WebhookSecret: secret,
	})
	email := "identity-" + uuid.NewString()[:8] + "@example.com"
	user, err := repos.CreateUser(ctx, pool, email, "x", "Ada Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user.ID) })

	// Start creates a session and hands back Stripe's link.
	u, link, err := svc.Start(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.StripeIdentitySessionID == "" || link != "https://verify.stripe.com/start/"+u.StripeIdentitySessionID {
		t.Fatalf("start: %+v %q", u, link)
	}
	if u.KYCStatus != models.KYCUnverified {
		t.Fatalf("starting alone should not mark the user pending: %s", u.KYCStatus)
	}
	sessionID := u.StripeIdentitySessionID

	// Starting again resumes the same session instead of creating another.
	_, link, err = svc.Start(ctx, user.ID)
	if err != nil || link != "https://verify.stripe.com/start/"+sessionID+"/resume" || fake.creates != 1 {
		t.Fatalf("resume: %q %v creates=%d", link, err, fake.creates)
	}

	webhook := func(kind, status, lastError string) {
		t.Helper()
		errJSON := "null"
		if lastError != "" {
			errJSON = fmt.Sprintf(`{"code":%q}`, lastError)
		}
		body := fmt.Appendf(nil, `{"type":%q,"data":{"object":{"id":%q,"object":"identity.verification_session","status":%q,"last_error":%s}}}`,
			kind, sessionID, status, errJSON)
		if err := svc.HandleWebhook(ctx, body, signStripe(secret, body, time.Now())); err != nil {
			t.Fatal(err)
		}
	}
	kyc := func() models.User {
		t.Helper()
		got, err := repos.GetUserByID(ctx, pool, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// A failed check is a rejection with advice, and can be retried.
	webhook("identity.verification_session.requires_input", "requires_input", "document_expired")
	if got := kyc(); got.KYCStatus != models.KYCRejected || got.IdentityError == "" {
		t.Fatalf("rejected: %s %q", got.KYCStatus, got.IdentityError)
	}

	// The user comes back before the webhook: Refresh reads Stripe directly.
	fake.set(sessionID, "processing", "")
	u, err = svc.Refresh(ctx, user.ID)
	if err != nil || u.KYCStatus != models.KYCPending || u.IdentityError != "" {
		t.Fatalf("refresh: %s %q %v", u.KYCStatus, u.IdentityError, err)
	}
	if _, link, err = svc.Start(ctx, user.ID); err != nil || link != "" {
		t.Fatalf("processing sessions have nothing to resume: %q %v", link, err)
	}

	webhook("identity.verification_session.verified", "verified", "")
	got := kyc()
	if got.KYCStatus != models.KYCVerified || got.IdentityVerifiedAt == nil {
		t.Fatalf("verified: %+v", got)
	}
	// A late, out-of-order event leaves the result alone.
	webhook("identity.verification_session.processing", "processing", "")
	if kyc().KYCStatus != models.KYCVerified {
		t.Fatal("verified must be sticky")
	}

	profile, err := repos.GetPublicProfile(ctx, pool, user.ID)
	if err != nil || !profile.IdentityVerified {
		t.Fatalf("public profile: %+v %v", profile, err)
	}
	_, _, err = svc.Start(ctx, user.ID)
	wantCode(t, err, "CONFLICT")

	// Events for sessions we don't know are acknowledged and ignored.
	body := []byte(`{"type":"identity.verification_session.verified","data":{"object":{"id":"vs_unknown","object":"identity.verification_session","status":"verified"}}}`)
	if err := svc.HandleWebhook(ctx, body, signStripe(secret, body, time.Now())); err != nil {
		t.Fatal(err)
	}
}
