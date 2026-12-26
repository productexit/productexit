package turnstile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
)

type staticSettings map[string]string

func (s staticSettings) Get(key string) string { return s[key] }

func TestVerifySkipsWhenUnsetOutsideProduction(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	t.Cleanup(srv.Close)
	c := New(staticSettings{}, Options{SiteverifyURL: srv.URL})
	if err := c.Verify(context.Background(), "", "203.0.113.5", ActionLogin); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("siteverify was called without a secret")
	}
	if c.SiteKey() != "" {
		t.Fatalf("site key %q", c.SiteKey())
	}
}

func TestVerifyFailsClosedInProductionWhenUnset(t *testing.T) {
	c := New(nil, Options{Production: true})
	err := c.Verify(context.Background(), "token", "203.0.113.5", ActionSignup)
	assertAPI(t, err, http.StatusServiceUnavailable, "UNAVAILABLE")
	if strings.Contains(err.Error(), "token") {
		t.Fatalf("error quotes the token: %v", err)
	}
}

func TestVerifyRejectsMissingAndInvalidTokens(t *testing.T) {
	var got siteverifyRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type %s", r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read: %v", err)
			return
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("decode: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch got.Response {
		case "good":
			_ = json.NewEncoder(w).Encode(siteverifyResponse{Success: true, Action: ActionLogin})
		case "outage":
			_ = json.NewEncoder(w).Encode(siteverifyResponse{Success: false, ErrorCodes: []string{"internal-error"}})
		case "bad-secret":
			_ = json.NewEncoder(w).Encode(siteverifyResponse{Success: false, ErrorCodes: []string{"invalid-input-secret"}})
		case "wrong-action":
			_ = json.NewEncoder(w).Encode(siteverifyResponse{Success: true, Action: ActionSignup})
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(srv.Close)
	c := New(staticSettings{
		SecretKeySetting: "do-not-log-secret",
		SiteKeySetting:   "0xpublic",
	}, Options{SiteverifyURL: srv.URL})

	if c.SiteKey() != "0xpublic" {
		t.Fatalf("site key %q", c.SiteKey())
	}

	err := c.Verify(context.Background(), "  ", "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadRequest, "TURNSTILE_REQUIRED")

	err = c.Verify(context.Background(), strings.Repeat("a", maxTokenLen+1), "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadRequest, "TURNSTILE_FAILED")
	if got.Response != "" {
		t.Fatal("an overlong token was sent to siteverify")
	}

	err = c.Verify(context.Background(), "nope", "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadGateway, "BAD_GATEWAY")

	err = c.Verify(context.Background(), "outage", "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadGateway, "BAD_GATEWAY")
	err = c.Verify(context.Background(), "bad-secret", "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadGateway, "BAD_GATEWAY")
	if strings.Contains(err.Error(), "do-not-log") {
		t.Fatalf("error includes the secret: %v", err)
	}

	err = c.Verify(context.Background(), "wrong-action", "203.0.113.5", ActionLogin)
	assertAPI(t, err, http.StatusBadRequest, "TURNSTILE_FAILED")

	if err := c.Verify(context.Background(), "good", "203.0.113.5", ActionLogin); err != nil {
		t.Fatal(err)
	}
	if got.Secret != "do-not-log-secret" || got.Response != "good" || got.RemoteIP != "203.0.113.5" {
		t.Fatalf("siteverify request %+v", got)
	}

	got = siteverifyRequest{}
	if err := c.Verify(context.Background(), "good", "  ", ActionLogin); err != nil {
		t.Fatal(err)
	}
	if got.RemoteIP != "" {
		t.Fatalf("empty address was sent: %+v", got)
	}
}

func TestVerifyRejectsInvalidTokenBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	t.Cleanup(srv.Close)
	c := New(staticSettings{SecretKeySetting: "s"}, Options{SiteverifyURL: srv.URL})
	err := c.Verify(context.Background(), "tok", "", ActionNewsletter)
	assertAPI(t, err, http.StatusBadRequest, "TURNSTILE_FAILED")
}

// A refused visitor sees one generic message, so the log must say why.
func TestVerifyLogsWhyATokenWasRefused(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	reply := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	c := New(staticSettings{SecretKeySetting: "do-not-log-secret"}, Options{SiteverifyURL: srv.URL})

	for _, tc := range []struct{ name, reply, want string }{
		{"refused", `{"success":false,"error-codes":["timeout-or-duplicate"]}`, "timeout-or-duplicate"},
		{"wrong action", `{"success":true,"action":"login"}`, "action-mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs.Reset()
			reply = tc.reply
			err := c.Verify(context.Background(), "do-not-log-token", "203.0.113.5", ActionSignup)
			assertAPI(t, err, http.StatusBadRequest, "TURNSTILE_FAILED")
			got := logs.String()
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "action=signup") {
				t.Fatalf("log %q, want %q and the action", got, tc.want)
			}
			for _, private := range []string{"do-not-log", "203.0.113.5"} {
				if strings.Contains(got, private) {
					t.Fatalf("log has %q: %s", private, got)
				}
			}
		})
	}
}

func assertAPI(t *testing.T, err error, status int, code string) {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Status != status || apiErr.Code != code {
		t.Fatalf("got %v, want %d %s", err, status, code)
	}
}
