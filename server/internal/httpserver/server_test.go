package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func newTestHandler(db Pinger) (http.Handler, *auth.Signer) {
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute)
	return NewHandler(Deps{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:              db,
		Signer:          signer,
		PublicWebOrigin: "http://localhost:5173",
		OpenAPISpec:     []byte("openapi: 3.1.0"),
	}), signer
}

func do(h http.Handler, method, path string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return body.Error.Code
}

func TestHealth(t *testing.T) {
	h, _ := newTestHandler(fakeDB{})
	if rec := do(h, http.MethodGet, "/health", nil); rec.Code != http.StatusOK {
		t.Fatalf("health = %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/health/ready", nil); rec.Code != http.StatusOK {
		t.Fatalf("ready = %d", rec.Code)
	}
}

func TestHeadFollowsGet(t *testing.T) {
	h, _ := newTestHandler(fakeDB{})
	if rec := do(h, http.MethodHead, "/health", nil); rec.Code != http.StatusOK {
		t.Fatalf("HEAD /health = %d, want 200", rec.Code)
	}
	if rec := do(h, http.MethodHead, "/health/ready", nil); rec.Code != http.StatusOK {
		t.Fatalf("HEAD /health/ready = %d, want 200", rec.Code)
	}
}

func TestReadyFailsWhenDBDown(t *testing.T) {
	h, _ := newTestHandler(fakeDB{err: errors.New("down")})
	rec := do(h, http.MethodGet, "/health/ready", nil)
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "NOT_READY" {
		t.Fatalf("ready = %d %s", rec.Code, rec.Body.String())
	}
}

func TestNotFoundEnvelope(t *testing.T) {
	h, _ := newTestHandler(fakeDB{})
	rec := do(h, http.MethodGet, "/api/v1/nope", nil)
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "NOT_FOUND" {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMeRequiresAuth(t *testing.T) {
	h, signer := newTestHandler(fakeDB{})

	rec := do(h, http.MethodGet, "/api/v1/me", nil)
	if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "UNAUTHORIZED" {
		t.Fatalf("no token: %d", rec.Code)
	}

	rec = do(h, http.MethodGet, "/api/v1/me", http.Header{"Authorization": {"Bearer garbage"}})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", rec.Code)
	}

	// A valid token passes the middleware; verify via a direct middleware call
	// so this test does not need a database.
	token, _, _ := signer.Sign(uuid.New(), "a@example.com")
	var reached bool
	mw := RequireAuth(signer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, reached = auth.ClaimsFrom(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if !reached {
		t.Fatal("valid token should reach handler with claims")
	}
}
