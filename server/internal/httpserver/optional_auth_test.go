package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/migrations"
)

func TestOptionalAuthOmitsInactiveClaims(t *testing.T) {
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute)
	userID := uuid.New()
	token, _, err := signer.Sign(userID, "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	bearer := "Bearer " + token

	serve := func(t *testing.T, header string, active func(context.Context, uuid.UUID) error) (bool, *uuid.UUID, *httptest.ResponseRecorder) {
		t.Helper()
		var claims bool
		var user *uuid.UUID
		h := OptionalAuth(signer, active)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, claims = auth.ClaimsFrom(r.Context())
			user = optionalUser(r)
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/listings", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return claims, user, rec
	}

	t.Run("active account", func(t *testing.T) {
		var seen uuid.UUID
		ok, user, rec := serve(t, bearer, func(_ context.Context, id uuid.UUID) error {
			seen = id
			return nil
		})
		if rec.Code != http.StatusOK || !ok || user == nil || *user != userID || seen != userID {
			t.Fatalf("code %d claims %v user %v seen %s", rec.Code, ok, user, seen)
		}
	})

	inactive := []struct {
		name string
		err  error
	}{
		{"suspended", apierr.New(http.StatusForbidden, "ACCOUNT_SUSPENDED", "Your account has been suspended.")},
		{"deleted", apierr.Unauthorized("Your session has expired. Please log in again.")},
		{"lookup failed", errors.New("db down")},
	}
	for _, tc := range inactive {
		t.Run(tc.name, func(t *testing.T) {
			ok, user, rec := serve(t, bearer, func(context.Context, uuid.UUID) error { return tc.err })
			if rec.Code != http.StatusOK || ok || user != nil {
				t.Fatalf("code %d claims %v user %v body %s", rec.Code, ok, user, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "ACCOUNT_SUSPENDED") {
				t.Fatalf("optional auth rejected the request: %s", rec.Body.String())
			}
		})
	}

	t.Run("no token", func(t *testing.T) {
		ok, user, rec := serve(t, "", func(context.Context, uuid.UUID) error {
			t.Fatal("account check ran without a token")
			return nil
		})
		if rec.Code != http.StatusOK || ok || user != nil {
			t.Fatalf("code %d claims %v user %v", rec.Code, ok, user)
		}
	})

	t.Run("invalid token", func(t *testing.T) {
		ok, user, rec := serve(t, "Bearer garbage", func(context.Context, uuid.UUID) error {
			t.Fatal("account check ran for an invalid token")
			return nil
		})
		if rec.Code != http.StatusOK || ok || user != nil {
			t.Fatalf("code %d claims %v user %v", rec.Code, ok, user)
		}
	})
}

// TestSuspendedMemberLosesEarlyAccess proves a still-valid access token for a
// suspended or deleted Pro buyer is treated as anonymous on the public listing
// routes: the early-access listing stays hidden, and the response is not 403.
func TestSuspendedMemberLosesEarlyAccess(t *testing.T) {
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

	seller, member := insertOptionalUser(t, pool, "Seller"), insertOptionalUser(t, pool, "Member")
	tokenName := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	listingID := insertEarlyListing(t, pool, seller, "Early "+tokenName)
	grantBuyerPro(t, pool, member)

	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:              pool,
		Auth:            authSvc,
		Listings:        service.NewListingService(pool),
		Signer:          signer,
		PublicWebOrigin: "http://localhost:5173",
	})
	access, _, err := signer.Sign(member, "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	authz := http.Header{"Authorization": {"Bearer " + access}}
	searchPath := "/api/v1/listings?q=" + url.QueryEscape(tokenName)

	if !seesListing(t, h, searchPath, authz, listingID) {
		t.Fatal("active member should see the early-access listing")
	}
	if code, apiCode := listingHTTPStatus(t, h, listingID, authz); code != http.StatusOK {
		t.Fatalf("active detail = %d %s", code, apiCode)
	}
	if seesListing(t, h, searchPath, nil, listingID) {
		t.Fatal("anonymous search includes an early-access listing")
	}
	if code, apiCode := listingHTTPStatus(t, h, listingID, nil); code != http.StatusNotFound || apiCode != "NOT_FOUND" {
		t.Fatalf("anonymous detail = %d %s", code, apiCode)
	}

	execOptional(t, pool, `UPDATE users SET suspended_at = now(), suspension_reason = 'test suspension' WHERE id = $1`, member)
	if seesListing(t, h, searchPath, authz, listingID) {
		t.Fatal("suspended member kept early access")
	}
	if code, apiCode := listingHTTPStatus(t, h, listingID, authz); code != http.StatusNotFound || apiCode != "NOT_FOUND" {
		t.Fatalf("suspended detail = %d %s, want 404 NOT_FOUND", code, apiCode)
	}
	facets := do(h, http.MethodGet, "/api/v1/listings/facets", authz)
	if facets.Code != http.StatusOK || strings.Contains(facets.Body.String(), "ACCOUNT_SUSPENDED") {
		t.Fatalf("suspended facets = %d %s", facets.Code, facets.Body.String())
	}

	execOptional(t, pool, `UPDATE users SET suspended_at = NULL, suspension_reason = '' WHERE id = $1`, member)
	if !seesListing(t, h, searchPath, authz, listingID) {
		t.Fatal("reinstated member should see the early-access listing again")
	}

	execOptional(t, pool, `UPDATE users SET deleted_at = now() WHERE id = $1`, member)
	if seesListing(t, h, searchPath, authz, listingID) {
		t.Fatal("deleted member kept early access")
	}
	if code, apiCode := listingHTTPStatus(t, h, listingID, authz); code != http.StatusNotFound || apiCode != "NOT_FOUND" {
		t.Fatalf("deleted detail = %d %s, want 404 NOT_FOUND", code, apiCode)
	}
}

func insertOptionalUser(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', $2, now()) RETURNING id`,
		"opt-"+uuid.NewString()+"@example.com", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id); err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})
	return id
}

func insertEarlyListing(t *testing.T, pool *pgxpool.Pool, owner uuid.UUID, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var productID, listingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (owner_id, name, tagline, description, category, billing_model, stage, tech_stack, started_on)
		VALUES ($1, $2, 'A product.', '', 'developer_tools', 'subscription', 'pre_revenue', $3, current_date - interval '14 months')
		RETURNING id`,
		owner, name, []string{"Go"}).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if listingID != uuid.Nil {
			if _, err := pool.Exec(ctx, `DELETE FROM listings WHERE id = $1`, listingID); err != nil {
				t.Errorf("cleanup listing: %v", err)
			}
		}
		if _, err := pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID); err != nil {
			t.Errorf("cleanup product: %v", err)
		}
	})
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, published_at, public_at)
		VALUES ($1, 'published', 100000, now(), now() + interval '2 days')
		RETURNING id`, productID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	return listingID
}

func grantBuyerPro(t *testing.T, pool *pgxpool.Pool, user uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	key := "pro_b14_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM entitlements WHERE product_key = $1`, key); err != nil {
			t.Errorf("cleanup entitlement: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM billing_products WHERE key = $1`, key); err != nil {
			t.Errorf("cleanup plan: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, `INSERT INTO billing_products (key, name, kind, amount_cents, interval, metadata)
		VALUES ($1, 'Pro buyer (test)', 'subscription', 4900, 'month', '{"subject":"user","grants":"buyer_pro"}')`, key); err != nil {
		t.Fatal(err)
	}
	if _, err := repos.InsertEntitlement(ctx, pool, models.Entitlement{
		UserID: user, ProductKey: key, SubjectType: models.SubjectUser, SubjectID: user,
		StartsAt: time.Now().Add(-time.Minute), Source: models.EntitlementAdmin,
	}, ""); err != nil {
		t.Fatal(err)
	}
}

func execOptional(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func seesListing(t *testing.T, h http.Handler, path string, header http.Header, listingID uuid.UUID) bool {
	t.Helper()
	rec := do(h, http.MethodGet, path, header)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "ACCOUNT_SUSPENDED") {
		t.Fatalf("public listing route rejected the token: %s", rec.Body.String())
	}
	var body struct {
		Listings []struct {
			ID uuid.UUID `json:"id"`
		} `json:"listings"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, l := range body.Listings {
		if l.ID == listingID {
			return true
		}
	}
	if body.Total != len(body.Listings) && body.Total > 0 {
		t.Fatalf("total %d disagrees with %d cards", body.Total, len(body.Listings))
	}
	return false
}

func listingHTTPStatus(t *testing.T, h http.Handler, listingID uuid.UUID, header http.Header) (int, string) {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/v1/listings/"+listingID.String(), header)
	if rec.Code == http.StatusOK {
		return rec.Code, ""
	}
	return rec.Code, errorCode(t, rec)
}
