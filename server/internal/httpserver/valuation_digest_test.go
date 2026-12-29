package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/service"
)

// Installed apps send consentMarketing without subscribeDigest: that must never
// start a digest signup.
func TestValuationReportSignsUpForTheDigestOnlyWhenAsked(t *testing.T) {
	pool := newUnsubscribePool(t)
	ctx := context.Background()
	h := NewHandler(Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         fakeDB{},
		Valuation:  service.NewValuationService(pool, nil, "https://productexit.test"),
		Newsletter: service.NewNewsletterService(pool, nil, nil, "https://productexit.test", nil),
	})
	report := func(email, extra string) *httptest.ResponseRecorder {
		body := `{"email":"` + email + `","consentMarketing":true,` + extra + `"inputs":{"mrrCents":400000,"ttmRevenueCents":4000000,"ageMonths":24}}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/valuation/report", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	asked, app := "asked-"+uuid.NewString()+"@example.com", "app-"+uuid.NewString()+"@example.com"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE email = ANY($1)`, []string{asked, app})
		_, _ = pool.Exec(ctx, `DELETE FROM valuation_leads WHERE email = ANY($1)`, []string{asked, app})
	})
	for email, extra := range map[string]string{asked: `"subscribeDigest":true,`, app: ``} {
		if rec := report(email, extra); rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d %s", email, rec.Code, rec.Body)
		}
	}
	sub, err := repos.GetSubscriber(ctx, pool, asked)
	if err != nil || sub.Active() {
		t.Fatalf("asked: waiting for the emailed link, got %+v %v", sub, err)
	}
	if _, err := repos.GetSubscriber(ctx, pool, app); err == nil {
		t.Fatal("consentMarketing alone must not sign anyone up")
	}
}
