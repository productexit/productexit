package httpserver

import (
	"context"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/migrations"
)

func unsubscribeHandler(notes *service.NotificationService) http.Handler {
	return NewHandler(Deps{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:              fakeDB{},
		Signer:          auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute),
		Notifications:   notes,
		PublicWebOrigin: "https://productexit.test",
	})
}

func unsubscribeURI(t *testing.T, notes *service.NotificationService, id uuid.UUID, category string) (path, token string) {
	t.Helper()
	u, err := url.Parse(notes.UnsubscribeURL(id, category))
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI(), u.Query().Get("token")
}

func postUnsubscribe(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertUnsubscribeHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Cache-Control":           "no-store",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'",
	}
	for k, v := range want {
		if rec.Header().Get(k) != v {
			t.Errorf("%s = %q, want %q", k, rec.Header().Get(k), v)
		}
	}
}

// TestUnsubscribeGetDoesNotApply is the prefetch case: a valid link, a forged
// link, and a newsletter link only render a page. The service has no database,
// so a write would fail the request.
func TestUnsubscribeGetDoesNotApply(t *testing.T) {
	notes := service.NewNotificationService(nil, nil, nil, "https://productexit.test", "test-secret")
	h := unsubscribeHandler(notes)
	path, token := unsubscribeURI(t, notes, uuid.New(), emailtpl.CategoryOffers)

	rec := do(h, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<form method="post" action="` + html.EscapeString(path) + `">`,
		`<input type="hidden" name="token" value="` + token + `">`,
		`<button type="submit">Unsubscribe</button>`,
		"Nothing has changed yet",
		"Unsubscribe from offer emails?",
		"https://productexit.test/studio/settings",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET page lacks %q\n%s", want, body)
		}
	}
	if strings.Contains(body, html.EscapeString("You're unsubscribed")) {
		t.Fatalf("GET applied the unsubscribe:\n%s", body)
	}
	assertUnsubscribeHeaders(t, rec)

	again := do(h, http.MethodGet, path, nil)
	if again.Code != http.StatusOK || strings.Contains(again.Body.String(), html.EscapeString("You're unsubscribed")) {
		t.Fatalf("second GET = %d %s", again.Code, again.Body)
	}

	newsPath, _ := unsubscribeURI(t, notes, uuid.New(), emailtpl.CategoryNewsletter)
	news := do(h, http.MethodGet, newsPath, nil)
	if news.Code != http.StatusOK || !strings.Contains(news.Body.String(), "weekly digest") || !strings.Contains(news.Body.String(), "<form") {
		t.Fatalf("newsletter GET = %d %s", news.Code, news.Body)
	}

	bad := do(h, http.MethodGet, "/api/v1/email/unsubscribe?token="+url.QueryEscape(`"><script>alert(1)</script>`), nil)
	if bad.Code != http.StatusBadRequest || strings.Contains(bad.Body.String(), "<script>") || strings.Contains(bad.Body.String(), "<form") {
		t.Fatalf("invalid GET = %d %s", bad.Code, bad.Body)
	}
	if !strings.Contains(bad.Body.String(), "damaged or incomplete") {
		t.Fatalf("invalid GET copy: %s", bad.Body)
	}
	assertUnsubscribeHeaders(t, bad)

	empty := do(h, http.MethodGet, "/api/v1/email/unsubscribe", nil)
	if empty.Code != http.StatusBadRequest {
		t.Fatalf("missing token = %d", empty.Code)
	}

	oneClick := postUnsubscribe(h, "/api/v1/email/unsubscribe?token=not-a-token", "List-Unsubscribe=One-Click")
	if oneClick.Code != http.StatusBadRequest || strings.Contains(oneClick.Body.String(), html.EscapeString("You're unsubscribed")) {
		t.Fatalf("bad one-click = %d %s", oneClick.Code, oneClick.Body)
	}
	noToken := postUnsubscribe(h, "/api/v1/email/unsubscribe", "List-Unsubscribe=One-Click")
	if noToken.Code != http.StatusBadRequest {
		t.Fatalf("one-click without a token = %d %s", noToken.Code, noToken.Body)
	}
}

func TestUnsubscribePageEscapes(t *testing.T) {
	rec := httptest.NewRecorder()
	writeUnsubscribePage(rec, `a<b`, `c"d`, `https://x/?q=1&y=2`, `/p?token=a"b`, `tok"en<>`)
	body := rec.Body.String()
	if strings.Contains(body, "<b>") || strings.Contains(body, `tok"en`) || strings.Contains(body, `a"b`) || strings.Contains(body, `q=1&y`) {
		t.Fatalf("unescaped: %s", body)
	}
	for _, want := range []string{`tok&#34;en&lt;&gt;`, `a&#34;b`, `q=1&amp;y=2`, `<button type="submit">Unsubscribe</button>`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q\n%s", want, body)
		}
	}
}

func TestUnsubscribePostChangesPreference(t *testing.T) {
	pool := newUnsubscribePool(t)
	ctx := context.Background()
	var user uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name, email_verified_at)
		VALUES ($1, 'x', 'Unsub', now()) RETURNING id`,
		"unsub-"+uuid.NewString()+"@example.com").Scan(&user); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user); err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})
	var sub uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO newsletter_subscribers (email, confirmed_at)
		VALUES ($1, now()) RETURNING id`,
		"news-"+uuid.NewString()+"@example.com").Scan(&sub); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM newsletter_subscribers WHERE id = $1`, sub); err != nil {
			t.Errorf("cleanup subscriber: %v", err)
		}
	})

	notes := service.NewNotificationService(pool, slog.New(slog.DiscardHandler), nil, "https://productexit.test", "test-secret")
	h := unsubscribeHandler(notes)
	offersOn, bidsOn, messagesOn := true, true, true
	check := func(offers, bids, messages, news bool) {
		t.Helper()
		var gotOffers, gotBids, gotMessages, newsOff bool
		if err := pool.QueryRow(ctx, `SELECT notify_offers, notify_bids, notify_messages FROM users WHERE id = $1`, user).
			Scan(&gotOffers, &gotBids, &gotMessages); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT unsubscribed_at IS NOT NULL FROM newsletter_subscribers WHERE id = $1`, sub).Scan(&newsOff); err != nil {
			t.Fatal(err)
		}
		if gotOffers != offers || gotBids != bids || gotMessages != messages || newsOff != news {
			t.Fatalf("offers=%v bids=%v messages=%v newsletter unsubscribed=%v, want %v %v %v %v",
				gotOffers, gotBids, gotMessages, newsOff, offers, bids, messages, news)
		}
	}
	check(offersOn, bidsOn, messagesOn, false)

	msgPath, _ := unsubscribeURI(t, notes, user, emailtpl.CategoryMessages)
	page := do(h, http.MethodGet, msgPath, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", page.Code, page.Body)
	}
	check(offersOn, bidsOn, messagesOn, false)
	action, token := confirmForm(t, page.Body.String())
	clicked := postUnsubscribe(h, action, url.Values{"token": {token}}.Encode())
	if clicked.Code != http.StatusOK || !strings.Contains(clicked.Body.String(), html.EscapeString("You're unsubscribed")) || strings.Contains(clicked.Body.String(), "<form") {
		t.Fatalf("confirm POST = %d %s", clicked.Code, clicked.Body)
	}
	assertUnsubscribeHeaders(t, clicked)
	check(offersOn, bidsOn, false, false)

	// Prefetching again still does not write, including a damaged link.
	if again := do(h, http.MethodGet, msgPath, nil); again.Code != http.StatusOK || strings.Contains(again.Body.String(), html.EscapeString("You're unsubscribed")) {
		t.Fatalf("second GET = %d %s", again.Code, again.Body)
	}
	if bad := do(h, http.MethodGet, "/api/v1/email/unsubscribe?token=damaged", nil); bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid GET = %d", bad.Code)
	}
	check(offersOn, bidsOn, false, false)

	// The hidden field alone is enough when the query is dropped.
	_, offersToken := unsubscribeURI(t, notes, user, emailtpl.CategoryOffers)
	formOnly := postUnsubscribe(h, "/api/v1/email/unsubscribe", url.Values{"token": {offersToken}}.Encode())
	if formOnly.Code != http.StatusOK {
		t.Fatalf("form POST = %d %s", formOnly.Code, formOnly.Body)
	}
	check(false, bidsOn, false, false)

	// RFC 8058: mail clients POST List-Unsubscribe=One-Click to the link.
	bidsPath, _ := unsubscribeURI(t, notes, user, emailtpl.CategoryBids)
	oneClick := postUnsubscribe(h, bidsPath, "List-Unsubscribe=One-Click")
	if oneClick.Code != http.StatusOK || !strings.Contains(oneClick.Body.String(), "bid") {
		t.Fatalf("one-click = %d %s", oneClick.Code, oneClick.Body)
	}
	check(false, false, false, false)

	newsPath, _ := unsubscribeURI(t, notes, sub, emailtpl.CategoryNewsletter)
	if news := do(h, http.MethodGet, newsPath, nil); news.Code != http.StatusOK || !strings.Contains(news.Body.String(), "weekly digest") {
		t.Fatalf("newsletter GET = %d %s", news.Code, news.Body)
	}
	check(false, false, false, false)
	newsPost := postUnsubscribe(h, newsPath, "List-Unsubscribe=One-Click")
	if newsPost.Code != http.StatusOK {
		t.Fatalf("newsletter POST = %d %s", newsPost.Code, newsPost.Body)
	}
	check(false, false, false, true)

	// Repeating the one-click is harmless.
	if again := postUnsubscribe(h, newsPath, "List-Unsubscribe=One-Click"); again.Code != http.StatusOK {
		t.Fatalf("repeat POST = %d %s", again.Code, again.Body)
	}
	check(false, false, false, true)
}

var (
	confirmAction = regexp.MustCompile(`<form method="post" action="([^"]+)">`)
	confirmToken  = regexp.MustCompile(`name="token" value="([^"]+)"`)
)

func confirmForm(t *testing.T, body string) (action, token string) {
	t.Helper()
	am, tm := confirmAction.FindStringSubmatch(body), confirmToken.FindStringSubmatch(body)
	if am == nil || tm == nil {
		t.Fatalf("no confirm form:\n%s", body)
	}
	return html.UnescapeString(am[1]), html.UnescapeString(tm[1])
}

func newUnsubscribePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	return pool
}
