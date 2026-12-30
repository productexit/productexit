package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/ratelimit"
	"github.com/productexit/productexit/server/internal/service"
)

type noSettings struct{}

func (noSettings) Get(string) string { return "" }

func TestPushDeviceEndpoints(t *testing.T) {
	pool := newUnsubscribePool(t)
	ctx := context.Background()
	me, other := insertOptionalUser(t, pool, "Me"), insertOptionalUser(t, pool, "Other")
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(Deps{
		Logger: logger, DB: pool, Auth: authSvc, Signer: signer,
		Push: service.NewPushService(pool, logger, noSettings{}), PublicWebOrigin: "http://localhost:5173",
	})
	bearer := func(id uuid.UUID) http.Header {
		access, _, err := signer.Sign(id, "x@example.com")
		if err != nil {
			t.Fatal(err)
		}
		return http.Header{"Authorization": {"Bearer " + access}, "Content-Type": {"application/json"}}
	}
	send := func(method, path, body string, header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		for k, v := range header {
			req.Header[k] = v
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	owner := func(token string) uuid.UUID {
		var id uuid.UUID
		_ = pool.QueryRow(ctx, `SELECT user_id FROM push_devices WHERE token = $1`, token).Scan(&id)
		return id
	}
	token := strings.Repeat("ab", 32)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM push_devices WHERE token = $1`, token) })
	body := `{"token":"` + token + `","environment":"sandbox"}`

	for _, c := range []struct {
		method, path, body string
		header             http.Header
		want               int
	}{
		{http.MethodPut, "/api/v1/me/push-devices", body, nil, http.StatusUnauthorized},
		{http.MethodDelete, "/api/v1/me/push-devices/" + token, "", nil, http.StatusUnauthorized},
		{http.MethodPut, "/api/v1/me/push-devices", `{"token":"nope","environment":"sandbox"}`, bearer(me), http.StatusBadRequest},
		{http.MethodPut, "/api/v1/me/push-devices", `{"token":"` + token + `","environment":"dev"}`, bearer(me), http.StatusBadRequest},
		{http.MethodPut, "/api/v1/me/push-devices", `{"token":"` + token + `","environment":"sandbox","userId":"x"}`, bearer(me), http.StatusBadRequest},
		{http.MethodPut, "/api/v1/me/push-devices", body, bearer(me), http.StatusNoContent},
		{http.MethodPut, "/api/v1/me/push-devices", body, bearer(me), http.StatusNoContent},
	} {
		if rec := send(c.method, c.path, c.body, c.header); rec.Code != c.want {
			t.Fatalf("%s %s %s = %d, want %d: %s", c.method, c.path, c.body, rec.Code, c.want, rec.Body)
		}
	}
	if owner(token) != me {
		t.Fatal("not registered")
	}
	// Someone else's delete changes nothing; an unknown token is 204 too.
	for _, path := range []string{"/api/v1/me/push-devices/" + token, "/api/v1/me/push-devices/" + strings.Repeat("cd", 32)} {
		if rec := send(http.MethodDelete, path, "", bearer(other)); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d %s", rec.Code, rec.Body)
		}
	}
	if owner(token) != me {
		t.Fatal("another account removed the device")
	}
	// The same phone signed in to the other account moves the token there.
	if rec := send(http.MethodPut, "/api/v1/me/push-devices", body, bearer(other)); rec.Code != http.StatusNoContent || owner(token) != other {
		t.Fatalf("move = %d, owner %s", rec.Code, owner(token))
	}
	if rec := send(http.MethodDelete, "/api/v1/me/push-devices/"+token, "", bearer(other)); rec.Code != http.StatusNoContent || owner(token) != uuid.Nil {
		t.Fatalf("own delete = %d, owner %s", rec.Code, owner(token))
	}
}

func TestStaffAlertEndpoints(t *testing.T) {
	pool := newUnsubscribePool(t)
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(Deps{
		Logger: logger, DB: pool, Auth: authSvc, Signer: signer, PublicWebOrigin: "http://localhost:5173",
		Push: service.NewPushService(pool, logger, noSettings{}), MFA: service.NewMFAService(pool, authSvc, nil),
	})
	member, noCode, admin := insertOptionalUser(t, pool, "Member"), insertOptionalUser(t, pool, "New admin"), insertOptionalUser(t, pool, "Admin")
	execOptional(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = ANY($1)`, []uuid.UUID{noCode, admin})
	// No recent code: neither registering nor a switch asks for one.
	execOptional(t, pool, `INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at) VALUES ($1, 'x', now())`, admin)
	t.Cleanup(func() { execOptional(t, pool, `DELETE FROM user_mfa WHERE user_id = $1`, admin) })
	const alerts, devices = "/api/v1/me/staff-alerts", "/api/v1/me/push-devices"
	device := func(app string) string {
		return `{"token":"` + strings.Repeat("e1", 32) + `","environment":"sandbox"` + app + `}`
	}
	t.Cleanup(func() { execOptional(t, pool, `DELETE FROM push_devices WHERE token = $1`, strings.Repeat("e1", 32)) })
	for _, c := range []struct {
		who                uuid.UUID
		method, path, body string
		want               int
		answer             string
	}{
		{member, http.MethodGet, alerts, "", http.StatusForbidden, "FORBIDDEN"},
		{member, http.MethodPut, alerts, `{"signups":false}`, http.StatusForbidden, "FORBIDDEN"},
		{member, http.MethodPut, devices, device(`,"app":"admin"`), http.StatusForbidden, "FORBIDDEN"},
		{noCode, http.MethodGet, alerts, "", http.StatusForbidden, "MFA_REQUIRED"},
		{noCode, http.MethodPut, devices, device(`,"app":"admin"`), http.StatusForbidden, "MFA_REQUIRED"},
		{noCode, http.MethodPut, devices, device(""), http.StatusNoContent, ""}, // the marketplace app, as before
		{admin, http.MethodPut, devices, device(`,"app":"admin"`), http.StatusNoContent, ""},
		{admin, http.MethodGet, alerts, "", http.StatusOK, `{"signups":true,"listings":true,"flags":true,"revenue":true}`},
		{admin, http.MethodPut, alerts, `{"signups":false}`, http.StatusOK, `{"signups":false,"listings":true,"flags":true,"revenue":true}`},
		{admin, http.MethodPut, alerts, `{"revenue":false}`, http.StatusOK, `{"signups":false,"listings":true,"flags":true,"revenue":false}`},
	} {
		access, _, err := signer.Sign(c.who, "x@example.com")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header = http.Header{"Authorization": {"Bearer " + access}, "Content-Type": {"application/json"}}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s %s = %d %s, want %d %s", c.method, c.path, c.body, rec.Code, rec.Body, c.want, c.answer)
		}
	}
}

func TestPushDeviceRoutesAreRateLimited(t *testing.T) {
	if _, ok := ratelimit.Defaults["push_device_user"]; !ok {
		t.Fatal("no push_device_user rule")
	}
	pool := newUnsubscribePool(t)
	me := insertOptionalUser(t, pool, "Me")
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(Deps{
		Logger: logger, DB: pool, Auth: authSvc, Signer: signer, PublicWebOrigin: "http://localhost:5173",
		Push: service.NewPushService(pool, logger, noSettings{}), RateLimits: ratelimit.NewPolicy(denyLimiter{}, nil),
	})
	access, _, err := signer.Sign(me, "x@example.com")
	if err != nil {
		t.Fatal(err)
	}
	authz := http.Header{"Authorization": {"Bearer " + access}}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		path := "/api/v1/me/push-devices"
		if method == http.MethodDelete {
			path += "/" + strings.Repeat("ab", 32)
		}
		if rec := do(h, method, path, authz); rec.Code != http.StatusTooManyRequests {
			t.Errorf("%s = %d, want 429", method, rec.Code)
		}
	}
}

// rulesLimiter refuses only the named rules.
type rulesLimiter map[string]bool

func (l rulesLimiter) Allow(_ context.Context, key string, _ int, _ time.Duration) (bool, time.Duration) {
	name, _, _ := strings.Cut(key, ":")
	return !l[name], time.Minute
}

// Signing out removes the device under a looser rule of its own, so a limit on
// registering never refuses it.
func TestPushDeviceRemovalHasItsOwnLimit(t *testing.T) {
	if r, ok := ratelimit.Defaults["push_device_remove_user"]; !ok || r.Limit < 120 {
		t.Fatalf("push_device_remove_user = %+v", r)
	}
	pool := newUnsubscribePool(t)
	me := insertOptionalUser(t, pool, "Me")
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(Deps{
		Logger: logger, DB: pool, Auth: authSvc, Signer: signer, PublicWebOrigin: "http://localhost:5173",
		Push: service.NewPushService(pool, logger, noSettings{}), RateLimits: ratelimit.NewPolicy(rulesLimiter{"push_device_user": true}, nil),
	})
	access, _, err := signer.Sign(me, "x@example.com")
	if err != nil {
		t.Fatal(err)
	}
	authz := http.Header{"Authorization": {"Bearer " + access}}
	if rec := do(h, http.MethodPut, "/api/v1/me/push-devices", authz); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("PUT = %d, want 429", rec.Code)
	}
	if rec := do(h, http.MethodDelete, "/api/v1/me/push-devices/"+strings.Repeat("ab", 32), authz); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d, want 204 under its own rule", rec.Code)
	}
}
