package httpserver

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

// Staff need two-factor to read anything and a fresh code to change anything.
func TestStaffRoutesNeedTwoFactor(t *testing.T) {
	pool := newUnsubscribePool(t)
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: slog.New(slog.DiscardHandler), DB: pool, Auth: authSvc, Signer: signer,
		Admin: service.NewAdminService(pool), MFA: service.NewMFAService(pool, authSvc, nil),
	})
	for _, role := range []string{"support", "admin"} {
		id := insertOptionalUser(t, pool, "Staff "+role)
		execOptional(t, pool, `UPDATE users SET platform_role = $2 WHERE id = $1`, id, role)
		t.Cleanup(func() { execOptional(t, pool, `DELETE FROM user_mfa WHERE user_id = $1`, id) })
		access, _, err := signer.Sign(id, "x@example.com")
		if err != nil {
			t.Fatal(err)
		}
		header := http.Header{"Authorization": {"Bearer " + access}}
		check := func(when, method, path, want string) {
			t.Helper()
			rec := send(h, method, path, "application/json", []byte(`{}`), header)
			got := rec.Body.String()
			if want == "" && (rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized) || !strings.Contains(got, want) {
				t.Errorf("%s, %s: %s %s = %d %s, want %q", role, when, method, path, rec.Code, got, want)
			}
		}
		const note = "/api/v1/admin/disputes/00000000-0000-0000-0000-000000000001/notes"
		const review = "/api/v1/service-requests/00000000-0000-0000-0000-000000000001"
		check("no two-factor", http.MethodGet, "/api/v1/admin/queues", "MFA_REQUIRED")
		for _, path := range []string{review + "/data-room", review + "/deliverable", "/api/v1/data-room/files/" + id.String()} {
			check("no two-factor", http.MethodGet, path, "MFA_REQUIRED")
		}
		execOptional(t, pool, `INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at) VALUES ($1, 'x', now())`, id)
		check("no fresh code", http.MethodGet, "/api/v1/admin/queues", "")
		check("no fresh code", http.MethodPost, note, "MFA_STEP_UP_REQUIRED")
		check("no fresh code", http.MethodPost, review+"/deliverable", "MFA_STEP_UP_REQUIRED")
		if role == "admin" {
			for _, w := range [][2]string{
				{http.MethodPut, "/api/v1/admin/integrations"},
				{http.MethodPut, "/api/v1/admin/email-design"},
				{http.MethodPost, "/api/v1/admin/email-design/test"},
				{http.MethodPost, "/api/v1/admin/email-images"},
				{http.MethodPatch, "/api/v1/admin/users/" + id.String()},
				{http.MethodPost, "/api/v1/admin/users/" + id.String() + "/suspend"},
				{http.MethodGet, "/api/v1/admin/waitlist/export.csv"},
				{http.MethodGet, "/api/v1/admin/proof-of-funds/" + id.String() + "/document"},
				{http.MethodGet, "/api/v1/admin/referrers/" + id.String() + "/tax-form"},
			} {
				check("no fresh code", w[0], w[1], "MFA_STEP_UP_REQUIRED")
			}
			check("no fresh code", http.MethodGet, "/api/v1/admin/users", "")
			check("no fresh code", http.MethodPost, "/api/v1/admin/email-templates/account_suspended/preview", "")
			check("no fresh code", http.MethodPost, "/api/v1/admin/email-design/preview", "")
		}
		execOptional(t, pool, `UPDATE user_mfa SET step_up_at = now() WHERE user_id = $1`, id)
		check("fresh code", http.MethodPost, note, "")
	}
}
