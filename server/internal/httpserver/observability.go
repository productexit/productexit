package httpserver

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/errtrack"
	"github.com/productexit/productexit/server/internal/metrics"
)

const webhookPrefix = "/api/v1/webhooks/"

// requestMetrics counts requests by route pattern and status. It goes outside
// the panic recoverer, so a panic is counted as the 500 the visitor got.
func requestMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		metrics.ObserveHTTP(r.Method, metricRoute(r), status, time.Since(start))
	})
}

// metricRoute is the matched route pattern. A request that matched none is
// "unmatched": its path is the visitor's choice and may hold a secret.
func metricRoute(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		if p := rctx.RoutePattern(); p != "" {
			return p
		}
	}
	return "unmatched"
}

// reportPanics sends a handler's panic to error tracking and lets it carry on
// to the recoverer, so it goes inside it.
func reportPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				// ErrAbortHandler is how a handler drops a connection on purpose.
				if err, ok := v.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
					errtrack.CaptureRequestPanic(r, v)
				}
				panic(v)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// initWebhookMetrics creates the webhook counters at zero.
func initWebhookMetrics(routes chi.Routes) {
	_ = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		// Walk keeps the mount wildcards that RoutePattern removes.
		route = strings.ReplaceAll(route, "/*/", "/")
		if strings.HasPrefix(route, webhookPrefix) {
			metrics.InitRoute(method, route, http.StatusOK, http.StatusBadRequest, http.StatusUnauthorized,
				http.StatusNotFound, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable)
		}
		return nil
	})
}

// metrics serves Prometheus metrics to a caller with the METRICS_TOKEN bearer
// token. Without a configured token the endpoint doesn't exist.
func (h *handlers) metrics(w http.ResponseWriter, r *http.Request) {
	if h.deps.MetricsToken == "" || h.deps.Metrics == nil {
		apierr.Write(w, r, apierr.NotFound("No route matches "+r.URL.Path+"."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	// Hashed first, so the comparison doesn't depend on the token's length.
	got, want := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(h.deps.MetricsToken))
	if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		apierr.Write(w, r, apierr.Unauthorized("A metrics token is required."))
		return
	}
	h.deps.Metrics.ServeHTTP(w, r)
}
