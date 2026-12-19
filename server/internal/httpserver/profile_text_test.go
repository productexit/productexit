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

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

// The email in a profile save is changed before the rest, so objectionable
// text has to be refused before either.
func TestRefusedProfileTextKeepsTheEmail(t *testing.T) {
	pool := newUnsubscribePool(t)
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
	const password = "a-long-password"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	user := insertOptionalUser(t, pool, "Ada Lovelace")
	execOptional(t, pool, `UPDATE users SET password_hash = $2 WHERE id = $1`, user, hash)
	var before, after string
	if err := pool.QueryRow(context.Background(), `SELECT u::text FROM users u WHERE id = $1`, user).Scan(&before); err != nil {
		t.Fatal(err)
	}
	access, _, err := signer.Sign(user, "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(
		`{"firstName":"Ada","lastName":"Lovelace","email":"new-`+user.String()+`@example.com","currentPassword":"`+password+`","about":"`+term+`"}`))
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest || !strings.Contains(body, "OBJECTIONABLE_CONTENT") || strings.Contains(body, term) {
		t.Fatalf("response = %d, want 400 OBJECTIONABLE_CONTENT without the text", rec.Code)
	}
	if err := pool.QueryRow(context.Background(), `SELECT u::text FROM users u WHERE id = $1`, user).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatal("a refused profile save changed the account")
	}
}
