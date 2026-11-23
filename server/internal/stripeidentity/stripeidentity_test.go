package stripeidentity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestValidSignature(t *testing.T) {
	body := []byte(`{"type":"identity.verification_session.verified"}`)
	secret := "whsec_test"
	now := time.Unix(1_800_000_000, 0)
	header := Sign(secret, body, now)
	if !ValidSignature(secret, header, body, now.Add(time.Minute)) {
		t.Fatal("expected a matching signature")
	}
	if !ValidSignature(secret, "v1=00,"+header, body, now) {
		t.Fatal("any matching v1 signature should pass (secret rotation)")
	}
	if ValidSignature(secret, header, append(body, ' '), now) {
		t.Fatal("expected a changed body to fail")
	}
	if ValidSignature(secret, header, body, now.Add(10*time.Minute)) {
		t.Fatal("expected a stale timestamp to fail")
	}
	if ValidSignature("whsec_other", header, body, now) {
		t.Fatal("expected the wrong secret to fail")
	}
	if ValidSignature("", header, body, now) || ValidSignature(secret, "", body, now) ||
		ValidSignature(secret, "t=abc,v1=00", body, now) || ValidSignature(secret, "v1=00", body, now) {
		t.Fatal("expected empty or malformed headers to fail")
	}
}

func TestParseEvent(t *testing.T) {
	ev, err := ParseEvent([]byte(`{
		"type": "identity.verification_session.requires_input",
		"data": {"object": {
			"id": "vs_1", "object": "identity.verification_session", "status": "requires_input",
			"last_error": {"code": "document_expired", "reason": "The document is expired."},
			"verified_outputs": {"id_number": "should-be-ignored"}
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if ev.SessionID != "vs_1" || ev.Status != "requires_input" || ev.LastError != "document_expired" {
		t.Fatalf("event: %+v", ev)
	}
	other, err := ParseEvent([]byte(`{"type":"charge.succeeded","data":{"object":{"id":"ch_1","object":"charge"}}}`))
	if err != nil || other.SessionID != "" {
		t.Fatalf("non-identity events should carry no session: %+v %v", other, err)
	}
}

func TestNextKYC(t *testing.T) {
	cases := []struct {
		current, event, want string
		changed              bool
	}{
		{"unverified", "identity.verification_session.processing", "pending", true},
		{"pending", "identity.verification_session.verified", "verified", true},
		{"pending", "identity.verification_session.requires_input", "rejected", true},
		{"rejected", "identity.verification_session.processing", "pending", true},
		{"rejected", "identity.verification_session.canceled", "unverified", true},
		{"pending", "identity.verification_session.processing", "pending", false},
		{"unverified", "identity.verification_session.created", "unverified", false},
		// A late event must not undo a verified result.
		{"verified", "identity.verification_session.processing", "verified", false},
		{"verified", "identity.verification_session.requires_input", "verified", false},
		{"verified", "identity.verification_session.canceled", "verified", false},
	}
	for _, c := range cases {
		got, changed := NextKYC(c.current, Event{Type: c.event})
		if got != c.want || changed != c.changed {
			t.Errorf("%s + %s = %s %v, want %s %v", c.current, c.event, got, changed, c.want, c.changed)
		}
	}
	if next, changed := KYCForSession("unverified", Session{Status: StatusRequiresInput}); changed || next != "unverified" {
		t.Fatal("a fresh session that needs input is not a rejection")
	}
	if next, changed := KYCForSession("pending", Session{Status: StatusRequiresInput, LastError: "selfie_face_mismatch"}); !changed || next != "rejected" {
		t.Fatal("a failed check is a rejection")
	}
}

func TestCreateSession(t *testing.T) {
	var gotAuth, gotPath, gotKey string
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotKey = r.Header.Get("Idempotency-Key")
		raw, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(raw))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"vs_1","status":"requires_input","url":"https://verify.stripe.com/start/abc"}`)
	}))
	defer srv.Close()

	sess, err := New("sk_test_1", srv.URL).CreateSession(context.Background(), "user-1", "https://app.example/profile", "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if sess.ID != "vs_1" || sess.URL != "https://verify.stripe.com/start/abc" || sess.Status != StatusRequiresInput {
		t.Fatalf("session: %+v", sess)
	}
	if gotAuth != "Bearer sk_test_1" || gotPath != "/identity/verification_sessions" || gotKey != "key-1" {
		t.Fatalf("request: %s %s %s", gotAuth, gotPath, gotKey)
	}
	if got.Get("type") != "document" || got.Get("client_reference_id") != "user-1" ||
		got.Get("metadata[user_id]") != "user-1" || got.Get("options[document][require_matching_selfie]") != "true" ||
		got.Get("return_url") != "https://app.example/profile" {
		t.Fatalf("form: %v", got)
	}
}

func TestGetSessionAndAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/identity/verification_sessions/vs_1" {
			http.Error(w, `{"error":{"code":"resource_missing"}}`, http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"id":"vs_1","status":"requires_input","url":null,"last_error":{"code":"selfie_face_mismatch"}}`)
	}))
	defer srv.Close()
	c := New("k", srv.URL)
	sess, err := c.GetSession(context.Background(), "vs_1")
	if err != nil || sess.LastError != "selfie_face_mismatch" || sess.URL != "" {
		t.Fatalf("session: %+v %v", sess, err)
	}
	_, err = c.GetSession(context.Background(), "vs_missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		t.Fatalf("got %v", err)
	}
}

// Sign builds a Stripe-Signature header, for tests.
func Sign(secret string, body []byte, at time.Time) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}
