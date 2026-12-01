package httpserver

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/turnstile"
)

type staticSettings map[string]string

func (s staticSettings) Get(key string) string { return s[key] }

func TestTurnstileGatesPublicPosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Secret   string `json:"secret"`
			Response string `json:"response"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode siteverify: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Secret != "test-secret" {
			t.Errorf("siteverify secret = %q", body.Secret)
		}
		w.Header().Set("Content-Type", "application/json")
		if action, ok := strings.CutPrefix(body.Response, "good:"); ok {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "action": action})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error-codes": []string{"invalid-input-response"}})
	}))
	t.Cleanup(srv.Close)

	configured := turnstile.New(staticSettings{
		turnstile.SecretKeySetting: "test-secret",
		turnstile.SiteKeySetting:   "0xpublic",
	}, turnstile.Options{SiteverifyURL: srv.URL})
	prodUnset := turnstile.New(staticSettings{}, turnstile.Options{Production: true})
	devUnset := turnstile.New(staticSettings{}, turnstile.Options{Production: false, SiteverifyURL: srv.URL})

	const (
		bot        = "Bot protection is not configured."
		missing    = "Complete the bot check"
		rejected   = "The bot check failed"
		newsletter = "The newsletter is not configured."
	)
	tests := []struct {
		name    string
		path    string
		body    string
		client  *turnstile.Client
		status  int
		code    string
		message string
	}{
		{"signup production unset", "/api/v1/auth/signup", `{}`, prodUnset, http.StatusServiceUnavailable, "UNAVAILABLE", bot},
		{"signup missing token", "/api/v1/auth/signup", `{}`, configured, http.StatusBadRequest, "TURNSTILE_REQUIRED", missing},
		{"signup rejected token", "/api/v1/auth/signup", `{"turnstileToken":"nope"}`, configured, http.StatusBadRequest, "TURNSTILE_FAILED", rejected},
		{"login production unset", "/api/v1/auth/login", `{"email":"a@example.com","password":"x"}`, prodUnset, http.StatusServiceUnavailable, "UNAVAILABLE", bot},
		{"login missing token", "/api/v1/auth/login", `{"email":"a@example.com","password":"x"}`, configured, http.StatusBadRequest, "TURNSTILE_REQUIRED", missing},
		{"login rejected token", "/api/v1/auth/login", `{"email":"a@example.com","password":"x","turnstileToken":"nope"}`, configured, http.StatusBadRequest, "TURNSTILE_FAILED", rejected},
		{"valuation production unset", "/api/v1/valuation", `{}`, prodUnset, http.StatusServiceUnavailable, "UNAVAILABLE", bot},
		{"valuation missing token", "/api/v1/valuation", `{}`, configured, http.StatusBadRequest, "TURNSTILE_REQUIRED", missing},
		{"valuation rejected token", "/api/v1/valuation", `{"turnstileToken":"nope"}`, configured, http.StatusBadRequest, "TURNSTILE_FAILED", rejected},
		{"report production unset", "/api/v1/valuation/report", `{}`, prodUnset, http.StatusServiceUnavailable, "UNAVAILABLE", bot},
		{"report missing token", "/api/v1/valuation/report", `{}`, configured, http.StatusBadRequest, "TURNSTILE_REQUIRED", missing},
		{"report wrong action", "/api/v1/valuation/report", `{"turnstileToken":"good:signup"}`, configured, http.StatusBadRequest, "TURNSTILE_FAILED", rejected},
		{"newsletter production unset", "/api/v1/newsletter", `{"email":"a@example.com"}`, prodUnset, http.StatusServiceUnavailable, "UNAVAILABLE", bot},
		{"newsletter missing token", "/api/v1/newsletter", `{"email":"a@example.com"}`, configured, http.StatusBadRequest, "TURNSTILE_REQUIRED", missing},
		{"newsletter rejected token", "/api/v1/newsletter", `{"email":"a@example.com","turnstileToken":"nope"}`, configured, http.StatusBadRequest, "TURNSTILE_FAILED", rejected},
		{"newsletter skipped when unset", "/api/v1/newsletter", `{"email":"a@example.com"}`, devUnset, http.StatusServiceUnavailable, "UNAVAILABLE", newsletter},
		{"newsletter accepts a valid token", "/api/v1/newsletter", `{"email":"a@example.com","turnstileToken":"good:newsletter"}`, configured, http.StatusServiceUnavailable, "UNAVAILABLE", newsletter},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(Deps{
				Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
				DB:        fakeDB{},
				Turnstile: tc.client,
			})
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code || !strings.Contains(rec.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want %d %s %q", rec.Code, rec.Body.String(), tc.status, tc.code, tc.message)
			}
		})
	}
}
