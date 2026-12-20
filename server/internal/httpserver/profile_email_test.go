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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

// emailSaver is an account whose address has an s in it and whose password is
// "a-long-password", saving its profile over HTTP.
type emailSaver struct {
	pool  *pgxpool.Pool
	id    uuid.UUID
	email string
	save  func(email, password string) *httptest.ResponseRecorder
}

func newEmailSaver(t *testing.T) emailSaver {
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
	s := emailSaver{pool: pool, id: insertOptionalUser(t, pool, "Ada Lovelace")}
	s.email = "user-" + s.id.String() + "@example.com"
	execOptional(t, pool, `UPDATE users SET email = $2, password_hash = $3 WHERE id = $1`, s.id, s.email, hash)
	access, _, err := signer.Sign(s.id, s.email)
	if err != nil {
		t.Fatal(err)
	}
	s.save = func(email, password string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(
			`{"firstName":"Augusta","lastName":"King","email":"`+email+`","currentPassword":"`+password+`","about":""}`))
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	return s
}

func (s emailSaver) row(t *testing.T) (row string) {
	t.Helper()
	if err := s.pool.QueryRow(context.Background(), `SELECT u::text FROM users u WHERE id = $1`, s.id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

// strings.EqualFold takes ſ (U+017F) for an s, and the database doesn't: an
// address that differs by it is another one, with everything that needs.
func TestALookalikeEmailIsANewOne(t *testing.T) {
	for _, c := range []struct {
		name, stepUp string // when the last code was entered; empty without two-factor
		password     string
		status       int
		code         string
	}{
		{"no password", "", "", http.StatusBadRequest, "Current password is incorrect."},
		{"wrong password", "", "wrong-password!", http.StatusBadRequest, "Current password is incorrect."},
		{"old code", "1 day", "a-long-password", http.StatusForbidden, "MFA_STEP_UP_REQUIRED"},
		{"fresh code, no password", "1 minute", "", http.StatusBadRequest, "Current password is incorrect."},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newEmailSaver(t)
			if c.stepUp != "" {
				execOptional(t, s.pool, `INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at, step_up_at)
					VALUES ($1, 'x', now() - interval '2 days', now() - $2::interval)`, s.id, c.stepUp)
				t.Cleanup(func() { execOptional(t, s.pool, `DELETE FROM user_mfa WHERE user_id = $1`, s.id) })
			}
			before := s.row(t)
			rec := s.save("u\u017fer"+strings.TrimPrefix(s.email, "user"), c.password)
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
				t.Errorf("response = %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
			if s.row(t) != before {
				t.Error("a refused email change changed the account")
			}
		})
	}
}

// A save that names the address the account had when it began must not bring it
// back once another request has changed it.
func TestProfileSaveNeverPutsAnOldEmailBack(t *testing.T) {
	s := newEmailSaver(t)
	ctx := context.Background()
	moved := "moved-" + s.id.String() + "@example.com"
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var pid int
	if err := tx.QueryRow(ctx, `UPDATE users SET email = $2 WHERE id = $1 RETURNING pg_backend_pid()`, s.id, moved).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	// The save still sees the old address, finds nothing to change, and waits
	// for the row to write the rest.
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- s.save(s.email, "") }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var waiting bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the save never reached the locked row")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if rec := <-done; rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), moved) {
		t.Errorf("response = %d %s, want 200 with the new address", rec.Code, rec.Body)
	}
	var email, first string
	var verified bool
	if err := s.pool.QueryRow(ctx, `SELECT email, first_name, email_verified_at IS NOT NULL FROM users WHERE id = $1`, s.id).Scan(&email, &first, &verified); err != nil {
		t.Fatal(err)
	}
	if email != moved || first != "Augusta" || !verified {
		t.Errorf("email = %q, first name = %q, verified = %v", email, first, verified)
	}
}

func TestProfileSaveWithoutAnEmailIsRefused(t *testing.T) {
	s := newEmailSaver(t)
	before := s.row(t)
	if rec := s.save("", ""); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Enter a valid email address.") {
		t.Errorf("response = %d %s", rec.Code, rec.Body)
	}
	if s.row(t) != before {
		t.Error("a refused save changed the account")
	}
}
