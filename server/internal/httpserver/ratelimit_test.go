package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/ratelimit"
)

type memLimiter struct {
	mu     sync.Mutex
	counts map[string]int
}

func (m *memLimiter) Allow(_ context.Context, key string, limit int, _ time.Duration) (bool, time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counts[key]++
	if m.counts[key] > limit {
		return false, 90 * time.Second
	}
	return true, 0
}

func TestLimitIPMiddleware(t *testing.T) {
	h := &handlers{deps: Deps{RateLimits: ratelimit.NewPolicy(&memLimiter{counts: map[string]int{}}, nil)}}
	ok := h.limitIP("login_ip")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	call := func(remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		ok.ServeHTTP(rec, req)
		return rec
	}
	limit := ratelimit.Defaults["login_ip"].Limit
	for i := 0; i < limit; i++ {
		if rec := call("203.0.113.5:1000"); rec.Code != http.StatusNoContent {
			t.Fatalf("request %d = %d", i+1, rec.Code)
		}
	}
	rec := call("203.0.113.5:1001")
	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "RATE_LIMITED" {
		t.Fatalf("over the limit = %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := strconv.Atoi(rec.Header().Get("Retry-After")); got != 90 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if rec := call("203.0.113.6:1000"); rec.Code != http.StatusNoContent {
		t.Fatalf("another address = %d", rec.Code)
	}
}

func TestNilPolicyAllows(t *testing.T) {
	h := &handlers{}
	if err := h.checkLimit(httptest.NewRequest(http.MethodGet, "/", nil), "login_ip", "x"); err != nil {
		t.Fatal(err)
	}
}

type denyLimiter struct{}

func (denyLimiter) Allow(context.Context, string, int, time.Duration) (bool, time.Duration) {
	return false, time.Minute
}

// The boost survey links are public and unauthenticated, so both methods are
// limited per address.
func TestBoostSurveyIsRateLimited(t *testing.T) {
	if _, ok := ratelimit.Defaults["boost_survey_ip"]; !ok {
		t.Fatal("boost_survey_ip needs a default rule")
	}
	h := NewHandler(Deps{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:              fakeDB{},
		Signer:          auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute),
		PublicWebOrigin: "http://localhost:5173",
		OpenAPISpec:     []byte("openapi: 3.1.0"),
		RateLimits:      ratelimit.NewPolicy(denyLimiter{}, nil),
	})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := do(h, method, "/api/v1/boosts/survey?token=x", nil)
		if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "RATE_LIMITED" {
			t.Fatalf("%s over the limit = %d %s", method, rec.Code, rec.Body.String())
		}
	}
}
