package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

// browser is an HTTP client that keeps cookies by the browser's rules: the
// refresh cookie goes only to paths under the one it was set for.
type browser struct {
	t      *testing.T
	client *http.Client
	base   string
	access string
}

func (b *browser) post(path, body string) int {
	b.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, b.base+path, strings.NewReader(body))
	if err != nil {
		b.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if b.access != "" {
		req.Header.Set("Authorization", "Bearer "+b.access)
	}
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var session struct {
		AccessToken string `json:"accessToken"`
	}
	if json.NewDecoder(res.Body).Decode(&session) == nil && session.AccessToken != "" {
		b.access = session.AccessToken
	}
	return res.StatusCode
}

// Changing the password signs out other browsers, not the one that did it. The
// refresh cookie says which one that is, so the website's path must receive it.
func TestAPasswordChangeKeepsTheBrowserThatMadeIt(t *testing.T) {
	pool := newUnsubscribePool(t)
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pool, Auth: authSvc, Signer: signer,
		PublicWebOrigin: "http://localhost:5173",
	}))
	t.Cleanup(srv.Close)
	id := insertOptionalUser(t, pool, "Ada")
	hash, err := auth.HashPassword("the-old-password")
	if err != nil {
		t.Fatal(err)
	}
	email := "password-" + id.String() + "@example.com"
	execOptional(t, pool, `UPDATE users SET email = $2, password_hash = $3 WHERE id = $1`, id, email, hash)
	open := func() *browser {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		b := &browser{t: t, client: &http.Client{Jar: jar}, base: srv.URL}
		if got := b.post("/api/v1/auth/login", `{"email":"`+email+`","password":"the-old-password"}`); got != http.StatusOK {
			t.Fatalf("login: %d", got)
		}
		return b
	}
	here, elsewhere := open(), open()

	if got := here.post("/api/v1/auth/password", `{"currentPassword":"the-old-password","newPassword":"a-brand-new-password"}`); got != http.StatusNoContent {
		t.Fatalf("change password: %d", got)
	}
	if got := here.post("/api/v1/auth/refresh", ""); got != http.StatusOK {
		t.Errorf("the browser that changed it was signed out: %d", got)
	}
	if got := elsewhere.post("/api/v1/auth/refresh", ""); got != http.StatusUnauthorized {
		t.Errorf("the other browser must be signed out: %d", got)
	}
	nobody := &browser{t: t, client: &http.Client{}, base: srv.URL}
	if got := nobody.post("/api/v1/auth/password", `{"currentPassword":"a-brand-new-password","newPassword":"yet-another-password"}`); got != http.StatusUnauthorized {
		t.Errorf("without a session: %d", got)
	}
}
