package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/errtrack"
	"github.com/productexit/productexit/server/internal/metrics"
)

const testMetricsToken = "kT9vQ2mZr7XcB4nLpW8sYd1HgF6jA3eU"

func metricsServer(token string) http.Handler {
	return NewHandler(Deps{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Metrics:      metrics.Handler(),
		MetricsToken: token,
	})
}

func request(h http.Handler, method, path, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMetricsIsOffWithoutAToken(t *testing.T) {
	h := metricsServer("")
	for _, authorization := range []string{"", "Bearer ", "Bearer " + testMetricsToken} {
		rec := request(h, http.MethodGet, "/metrics", authorization)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "productexit_") {
			t.Errorf("%q: status = %d, body = %s", authorization, rec.Code, rec.Body)
		}
	}
}

func TestMetricsNeedsTheToken(t *testing.T) {
	h := metricsServer(testMetricsToken)
	for _, authorization := range []string{"", "Bearer ", "Bearer wrong", "Bearer " + testMetricsToken + "x",
		"bearer " + testMetricsToken, testMetricsToken, "Basic " + testMetricsToken} {
		rec := request(h, http.MethodGet, "/metrics", authorization)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "productexit_") {
			t.Errorf("%q: status = %d, body = %s", authorization, rec.Code, rec.Body)
		}
	}
	// A token in the query string is not accepted.
	if rec := request(h, http.MethodGet, "/metrics?token="+testMetricsToken, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("query token: status = %d", rec.Code)
	}
	rec := request(h, http.MethodGet, "/metrics", "Bearer "+testMetricsToken)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "productexit_http_requests_total") {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	if rec := request(h, http.MethodPost, "/metrics", "Bearer "+testMetricsToken); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d", rec.Code)
	}
}

func TestRequestMetricsUseRoutePatterns(t *testing.T) {
	h := metricsServer(testMetricsToken)
	// Webhook series exist before the first delivery.
	scrape := func() string { return request(h, http.MethodGet, "/metrics", "Bearer "+testMetricsToken).Body.String() }
	for _, series := range []string{
		`productexit_http_requests_total{method="POST",route="/api/v1/webhooks/escrowcom/{token}",status="500"}`,
		`productexit_http_requests_total{method="POST",route="/api/v1/webhooks/stripe",status="400"}`,
		`productexit_http_requests_total{method="POST",route="/api/v1/webhooks/stripe/connect",status="401"}`,
	} {
		if !strings.Contains(scrape(), series) {
			t.Errorf("missing %s", series)
		}
	}

	// No escrow service is wired, so this answers 503.
	request(h, http.MethodPost, "/api/v1/webhooks/escrowcom/SECRETHOOK", "")
	request(h, http.MethodGet, "/nothing/SECRETPATH?token=SECRETQUERY", "")
	request(h, http.MethodGet, "/health", "")
	request(h, http.MethodGet, "/sitemaps/SECRETNAME/extra", "")
	body := scrape()
	for _, banned := range []string{"SECRET", "token=S"} {
		if strings.Contains(body, banned) {
			t.Errorf("metrics hold a raw path or query: %q", banned)
		}
	}
	for _, want := range []string{
		`route="/api/v1/webhooks/escrowcom/{token}",status="503"} 1`,
		`route="/health",status="200"}`,
		`route="unmatched",status="404"}`,
		`productexit_http_request_duration_seconds_count{method="GET",route="/health"}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestPanicsAndUnexpectedErrorsAreReported(t *testing.T) {
	transport := &sentry.MockTransport{}
	if err := errtrack.Init(errtrack.Options{DSN: "https://public@o1.ingest.sentry.io/2", Transport: transport}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = errtrack.Init(errtrack.Options{}) })

	r := chi.NewRouter()
	r.Use(requestMetrics, middleware.Recoverer, reportPanics)
	r.Get("/boom/{id}", func(http.ResponseWriter, *http.Request) { panic("kaboom") })
	r.Get("/fail", func(w http.ResponseWriter, req *http.Request) { apierr.Write(w, req, io.ErrUnexpectedEOF) })
	r.Get("/expected", func(w http.ResponseWriter, req *http.Request) { apierr.Write(w, req, apierr.Conflict("no")) })
	r.Get("/abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })

	if rec := request(r, http.MethodGet, "/boom/SECRETID", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic: status = %d", rec.Code)
	}
	if rec := request(r, http.MethodGet, "/fail", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("error: status = %d", rec.Code)
	}
	request(r, http.MethodGet, "/expected", "")
	func() {
		defer func() { _ = recover() }()
		request(r, http.MethodGet, "/abort", "")
	}()

	events := transport.Events()
	if len(events) != 2 {
		t.Fatalf("events = %d, want the panic and the 500", len(events))
	}
	if events[0].Tags["route"] != "/boom/{id}" || events[1].Tags["route"] != "/fail" {
		t.Errorf("routes = %q, %q", events[0].Tags["route"], events[1].Tags["route"])
	}
}
