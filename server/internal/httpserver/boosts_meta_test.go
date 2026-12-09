package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/migrations"
)

// The phase C admin routes (force sync, retry, the Meta connection) are for
// admins only: support staff and other users are refused before the handler.
func TestBoostMetaRoutesAreAdminOnly(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pool, Auth: authSvc, Signer: signer,
		Admin:  service.NewAdminService(pool),
		Boosts: service.NewBoostService(pool, nil, service.NewListingService(pool), nil, "http://localhost:5173", []byte("x")),
	})
	tokenFor := func(role string) http.Header {
		id := insertOptionalUser(t, pool, "Boost "+role)
		if role != "" {
			execOptional(t, pool, `UPDATE users SET platform_role = $2 WHERE id = $1`, id, role)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, id) })
		access, _, err := signer.Sign(id, "x@example.com")
		if err != nil {
			t.Fatal(err)
		}
		return http.Header{"Authorization": {"Bearer " + access}}
	}
	admin, support, user := tokenFor("admin"), tokenFor("support"), tokenFor("")
	missing := uuid.NewString()
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/admin/boosts/" + missing + "/sync"},
		{http.MethodPost, "/api/v1/admin/boosts/" + missing + "/retry"},
		{http.MethodGet, "/api/v1/admin/integrations/meta-ads"},
	}
	for _, rt := range routes {
		if rec := do(h, rt.method, rt.path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous = %d", rt.method, rt.path, rec.Code)
		}
		for name, hdr := range map[string]http.Header{"support": support, "user": user} {
			if rec := do(h, rt.method, rt.path, hdr); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s as %s = %d %s", rt.method, rt.path, name, rec.Code, rec.Body.String())
			}
		}
	}
	// An admin gets through to the handler: an unknown boost is 404, the
	// connection reads "not configured".
	if rec := do(h, http.MethodPost, routes[1].path, admin); rec.Code != http.StatusNotFound {
		t.Errorf("admin retry = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, http.MethodPost, routes[0].path, admin); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("admin sync without credentials = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, http.MethodGet, routes[2].path, admin); rec.Code != http.StatusOK {
		t.Errorf("admin connection = %d %s", rec.Code, rec.Body.String())
	}
}
