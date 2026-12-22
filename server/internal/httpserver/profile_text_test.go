package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

// newProfileSaver returns an account with the password "a-long-password", and a
// function that sends PATCH /me as it.
func newProfileSaver(t *testing.T) (*pgxpool.Pool, uuid.UUID, func(body string) *httptest.ResponseRecorder) {
	t.Helper()
	pool := newUnsubscribePool(t)
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pool, Auth: authSvc, Signer: signer,
		Profiles:        service.NewProfileService(pool, nil, service.ProfileOptions{AvatarDir: t.TempDir()}),
		PublicWebOrigin: "http://localhost:5173",
	})
	hash, err := auth.HashPassword("a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	user := insertOptionalUser(t, pool, "Ada Lovelace")
	execOptional(t, pool, `UPDATE users SET password_hash = $2 WHERE id = $1`, user, hash)
	access, _, err := signer.Sign(user, "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return pool, user, func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
}

func accountRow(t *testing.T, pool *pgxpool.Pool, user uuid.UUID) string {
	t.Helper()
	var row string
	if err := pool.QueryRow(context.Background(), `SELECT u::text FROM users u WHERE id = $1`, user).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

// The email in a profile save is changed before the rest, so objectionable
// text has to be refused before either.
func TestRefusedProfileTextKeepsTheEmail(t *testing.T) {
	list, err := os.ReadFile("../textfilter/terms.txt")
	if err != nil {
		t.Fatal(err)
	}
	term := ""
	for line := range strings.Lines(string(list)) {
		if line = strings.TrimSpace(line); term == "" && line != "" && !strings.HasPrefix(line, "#") {
			term = line
		}
	}
	pool, user, save := newProfileSaver(t)
	before := accountRow(t, pool, user)
	rec := save(`{"firstName":"Ada","lastName":"Lovelace","email":"new-` + user.String() + `@example.com","currentPassword":"a-long-password","about":"` + term + `"}`)
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest || !strings.Contains(body, "OBJECTIONABLE_CONTENT") || strings.Contains(body, term) {
		t.Fatalf("response = %d, want 400 OBJECTIONABLE_CONTENT without the text", rec.Code)
	}
	if accountRow(t, pool, user) != before {
		t.Fatal("a refused profile save changed the account")
	}
}

// With two-factor on, only a new address needs a fresh code. Every save names
// the address, so one that keeps it must not.
func TestOnlyANewEmailNeedsAFreshCode(t *testing.T) {
	pool, user, save := newProfileSaver(t)
	execOptional(t, pool, `INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at, step_up_at)
		VALUES ($1, 'x', now() - interval '1 day', now() - interval '1 day')`, user)
	t.Cleanup(func() { execOptional(t, pool, `DELETE FROM user_mfa WHERE user_id = $1`, user) })
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, user).Scan(&email); err != nil {
		t.Fatal(err)
	}
	for i, same := range []string{email, strings.ToUpper(email)} {
		about := []string{"First", "Second"}[i]
		if rec := save(`{"firstName":"Ada","lastName":"Lovelace","email":"` + same + `","about":"` + about + `"}`); rec.Code != http.StatusOK ||
			!strings.Contains(rec.Body.String(), `"about":"`+about+`"`) {
			t.Fatalf("saving with %q = %d %s, want 200", same, rec.Code, rec.Body)
		}
	}
	before := accountRow(t, pool, user)
	// The right password and a wrong one get the same answer: the code comes first.
	for _, password := range []string{"a-long-password", "wrong-password!"} {
		rec := save(`{"firstName":"Ada","lastName":"Lovelace","email":"new-` + user.String() + `@example.com","currentPassword":"` + password + `","about":"Third"}`)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "MFA_STEP_UP_REQUIRED") {
			t.Fatalf("new address = %d %s, want 403 MFA_STEP_UP_REQUIRED", rec.Code, rec.Body)
		}
	}
	if accountRow(t, pool, user) != before {
		t.Fatal("a refused email change changed the account")
	}
}
