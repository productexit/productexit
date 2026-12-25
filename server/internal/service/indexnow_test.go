package service

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/models"
)

func TestIndexNowKeyFile(t *testing.T) {
	if got := strings.TrimSpace(readWeb(t, "public/"+indexNowKey+".txt")); got != indexNowKey {
		t.Errorf("the key file holds %q", got)
	}
}

func TestIndexNowAnnouncesChanges(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	exec(t, pool, `DELETE FROM indexnow_urls`)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM indexnow_urls`) })
	status := http.StatusOK
	var requests [][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Host, Key, KeyLocation string
			URLList                []string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Host != "productexit.test" || body.Key != indexNowKey || body.KeyLocation != "https://productexit.test/"+indexNowKey+".txt" {
			t.Errorf("sent %+v", body)
		}
		requests = append(requests, body.URLList)
		w.WriteHeader(status)
	}))
	defer server.Close()
	svc := NewIndexNowService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), newSEO(t, pool), server.URL)
	now := time.Now()
	id, name := seoListing(t, pool, "Indexco", "published")
	url := "https://productexit.test" + models.ListingPath(id, name, false)

	// round runs one tick and says whether the listing's address was sent.
	round := func(at time.Time) bool {
		t.Helper()
		requests = nil
		if err := svc.tick(ctx, at); err != nil {
			t.Fatal(err)
		}
		return len(requests) == 1 && slices.Contains(requests[0], url)
	}
	if !round(now) {
		t.Fatal("a new listing was not announced")
	}
	if round(now.Add(time.Minute)); len(requests) != 0 {
		t.Error("nothing changed, but something was announced")
	}
	exec(t, pool, `UPDATE products SET tagline = 'New words', updated_at = now() + interval '1 second' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	if round(now.Add(time.Minute)) {
		t.Error("announced twice within the hour")
	}
	if !round(now.Add(2 * time.Hour)) {
		t.Error("a change was not announced")
	}

	// Early access and removal take it out of the sitemap: one last announcement.
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, id)
	if !round(now.Add(2 * time.Hour)) {
		t.Error("a listing that went away was not announced")
	}
	if round(now.Add(4 * time.Hour)) {
		t.Error("a listing in early access was announced")
	}

	// A refusal saves nothing and waits an hour.
	exec(t, pool, `UPDATE listings SET public_at = now() - interval '1 day' WHERE id = $1`, id)
	status = http.StatusTooManyRequests
	if err := svc.tick(ctx, now.Add(5*time.Hour)); err == nil {
		t.Error("a refusal was not reported")
	}
	status = http.StatusOK
	if round(now.Add(5*time.Hour + time.Minute)); len(requests) != 0 {
		t.Error("asked again right after a refusal")
	}
	if !round(now.Add(6*time.Hour + time.Minute)) {
		t.Error("not announced after the wait")
	}

	svc.endpoint = ""
	exec(t, pool, `DELETE FROM indexnow_urls`)
	if round(now.Add(9 * time.Hour)); len(requests) != 0 {
		t.Error("announced with no endpoint")
	}
}
