package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

func TestBlockEndpoints(t *testing.T) {
	pool := newUnsubscribePool(t)
	me, other := insertOptionalUser(t, pool, "Me"), insertOptionalUser(t, pool, "Other Person")
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pool, Auth: authSvc, Signer: signer,
		Blocks: service.NewBlockService(pool), PublicWebOrigin: "http://localhost:5173",
	})
	access, _, err := signer.Sign(me, "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	authz := http.Header{"Authorization": {"Bearer " + access}}
	path := "/api/v1/me/blocks/" + other.String()

	for _, c := range []struct {
		method, path string
		header       http.Header
		want         int
	}{
		{http.MethodGet, "/api/v1/me/blocks", nil, http.StatusUnauthorized},
		{http.MethodPut, path, nil, http.StatusUnauthorized},
		{http.MethodPut, "/api/v1/me/blocks/" + me.String(), authz, http.StatusBadRequest},
		{http.MethodPut, "/api/v1/me/blocks/" + uuid.NewString(), authz, http.StatusNotFound},
		{http.MethodPut, path, authz, http.StatusNoContent},
		{http.MethodPut, path, authz, http.StatusNoContent},
	} {
		if rec := do(h, c.method, c.path, c.header); rec.Code != c.want {
			t.Fatalf("%s %s = %d, want %d: %s", c.method, c.path, rec.Code, c.want, rec.Body)
		}
	}
	rec := do(h, http.MethodGet, "/api/v1/me/blocks", authz)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"userId":"`+other.String()+`"`) ||
		!strings.Contains(body, `"displayName":"Other Person"`) || !strings.Contains(body, `"avatarUrl":""`) || !strings.Contains(body, `"createdAt":"`) {
		t.Fatalf("list = %d %s", rec.Code, body)
	}
	for range 2 {
		if rec := do(h, http.MethodDelete, path, authz); rec.Code != http.StatusNoContent {
			t.Fatalf("unblock = %d %s", rec.Code, rec.Body)
		}
	}
	if rec := do(h, http.MethodGet, "/api/v1/me/blocks", authz); strings.TrimSpace(rec.Body.String()) != `{"blocks":[]}` {
		t.Fatalf("empty list = %s", rec.Body)
	}
}
