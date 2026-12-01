package httpserver

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestAccessLogPath(t *testing.T) {
	const token = "super-secret-webhook-token"
	cases := []struct {
		name     string
		target   string
		patterns []string
		want     string
	}{
		{
			name:     "matched webhook uses the route pattern",
			target:   "/api/v1/webhooks/escrowcom/" + token + "?ignored=1",
			patterns: []string{"/api/v1/*", "/webhooks/escrowcom/{token}"},
			want:     "/api/v1/webhooks/escrowcom/{token}",
		},
		{
			name:   "unmatched webhook redacts the token",
			target: "/api/v1/webhooks/escrowcom/" + token,
			want:   "/api/v1/webhooks/escrowcom/{token}",
		},
		{
			name:   "extra path after the token stays",
			target: "/webhooks/escrowcom/" + token + "/extra",
			want:   "/webhooks/escrowcom/{token}/extra",
		},
		{
			name:   "placeholder is already safe",
			target: "/api/v1/webhooks/escrowcom/{token}",
			want:   "/api/v1/webhooks/escrowcom/{token}",
		},
		{
			name:   "prefix alone has no secret",
			target: "/api/v1/webhooks/escrowcom/",
			want:   "/api/v1/webhooks/escrowcom/",
		},
		{
			name:     "other routes keep their pattern and drop the query",
			target:   "/api/v1/listings/abc?token=" + token,
			patterns: []string{"/api/v1/*", "/listings/{listingId}"},
			want:     "/api/v1/listings/{listingId}",
		},
		{
			name:   "ordinary paths are unchanged",
			target: "/health",
			want:   "/health",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.target, nil)
			if len(tc.patterns) > 0 {
				rctx := chi.NewRouteContext()
				rctx.RoutePatterns = append(rctx.RoutePatterns, tc.patterns...)
				req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
			}
			got := accessLogPath(req)
			if got != tc.want {
				t.Fatalf("accessLogPath() = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, token) {
				t.Fatalf("access log path contains the webhook token: %q", got)
			}
		})
	}
}

func TestRedactSecretPathStripsQuery(t *testing.T) {
	got := redactSecretPath("/api/v1/webhooks/escrowcom/s3cret?token=s3cret")
	if got != "/api/v1/webhooks/escrowcom/{token}" {
		t.Fatalf("redactSecretPath() = %q", got)
	}
}

func TestAccessLogOmitsEscrowWebhookToken(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	r := chi.NewRouter()
	r.Use(accessLog(logger))
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/webhooks/escrowcom/{token}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})

	const token = "super-secret-webhook-token"
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/escrowcom/"+token+"?ignored=1", nil))
	posted := buf.String()
	if strings.Contains(posted, token) || strings.Contains(posted, "ignored") {
		t.Fatalf("access log contains the webhook secret or query: %s", posted)
	}
	if !strings.Contains(posted, "/api/v1/webhooks/escrowcom/{token}") {
		t.Fatalf("access log missing route pattern: %s", posted)
	}

	buf.Reset()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/webhooks/escrowcom/"+token, nil))
	if strings.Contains(buf.String(), token) {
		t.Fatalf("method-not-allowed log contains the webhook token: %s", buf.String())
	}

	buf.Reset()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/webhooks/escrowcom/"+token, nil))
	miss := buf.String()
	if strings.Contains(miss, token) || !strings.Contains(miss, "/webhooks/escrowcom/{token}") {
		t.Fatalf("unmatched path was not redacted: %s", miss)
	}

	buf.Reset()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health?token="+token, nil))
	health := buf.String()
	if !strings.Contains(health, `"/health"`) || strings.Contains(health, token) {
		t.Fatalf("health access log = %s", health)
	}
}
