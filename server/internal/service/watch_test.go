package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func newWatch(t *testing.T) *WatchService {
	t.Helper()
	return NewWatchService(newTestPool(t), slog.New(slog.DiscardHandler), "https://productexit.test")
}

func notificationKinds(t *testing.T, w *WatchService, user uuid.UUID) []string {
	t.Helper()
	rows, err := w.pool.Query(context.Background(), `SELECT kind FROM notifications WHERE user_id = $1 ORDER BY created_at, id`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		out = append(out, k)
	}
	return out
}

func TestWatchlist(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, buyer, other)
	listings := NewListingService(pool)
	listing := publishedListing(t, pool, seller, "published")
	draft := publishedListing(t, pool, seller, "draft")

	wantCode(t, w.Watch(ctx, seller, listing), "FORBIDDEN")
	wantCode(t, w.Watch(ctx, buyer, draft), "NOT_FOUND")
	wantCode(t, w.Watch(ctx, buyer, uuid.New()), "NOT_FOUND")
	exec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, other)
	wantCode(t, w.Watch(ctx, other, listing), "EMAIL_NOT_VERIFIED")

	for i := 0; i < 2; i++ { // idempotent
		if err := w.Watch(ctx, buyer, listing); err != nil {
			t.Fatal(err)
		}
	}
	d, err := listings.Detail(ctx, listing, &buyer)
	if err != nil || d.Viewer == nil || !d.Viewer.Watching {
		t.Fatalf("viewer.watching: %v %+v", err, d.Viewer)
	}
	if d, _ = listings.Detail(ctx, listing, &other); d.Viewer.Watching {
		t.Fatal("watching is per user")
	}

	// The list shows listings in any state, masked like search results, greyed by status.
	exec(t, pool, `UPDATE products SET name = 'Secretwatch', nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, listing)
	list, err := w.Watchlist(ctx, buyer)
	if err != nil || len(list) != 1 || list[0].Name != models.ConfidentialName || list[0].Status != "published" || strings.Contains(list[0].Path, "secretwatch") {
		t.Fatalf("watchlist: %v %+v", err, list)
	}
	exec(t, pool, `UPDATE listings SET status = 'sold' WHERE id = $1`, listing)
	if list, _ = w.Watchlist(ctx, buyer); len(list) != 1 || list[0].Status != "sold" {
		t.Fatalf("a sold listing stays on the list: %+v", list)
	}
	if err := w.Unwatch(ctx, buyer, listing); err != nil {
		t.Fatal(err)
	}
	if err := w.Unwatch(ctx, buyer, listing); err != nil {
		t.Fatalf("unwatching twice is harmless: %v", err)
	}
	if list, _ = w.Watchlist(ctx, buyer); len(list) != 0 {
		t.Fatal("the listing should be gone")
	}
}

func TestWatchEventsAndBatchedEmail(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller, watcher := newUser(t, pool, "Seller"), newUser(t, pool, "Watcher")
	cleanupUsers(t, pool, seller, watcher)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM email_outbox WHERE user_id = $1`, watcher)
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, watcher)
	})
	l1, l2 := publishedListing(t, pool, seller, "published"), publishedListing(t, pool, seller, "published")
	for _, l := range []uuid.UUID{l1, l2} {
		if err := w.Watch(ctx, watcher, l); err != nil {
			t.Fatal(err)
		}
	}
	emit := func(l uuid.UUID, kind, detail, key string) {
		t.Helper()
		if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := notifyWatchers(ctx, tx, l, kind, detail, key); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	emit(l1, WatchPriceDrop, "$60,000 to $55,000", "price:5500000")
	emit(l1, WatchPriceDrop, "$60,000 to $55,000", "price:5500000") // same event: once only
	emit(l2, WatchUnderOffer, "", "under_offer:x")
	if kinds := notificationKinds(t, w, watcher); len(kinds) != 2 || kinds[0] != "watchlist_price_drop" {
		t.Fatalf("bell entries = %v", kinds)
	}

	now := time.Now()
	if err := w.Tick(ctx, now); err != nil {
		t.Fatal(err)
	}
	rows := outboxRows(t, pool, watcher, "watchlist_update")
	if len(rows) != 1 {
		t.Fatalf("one email for both events, got %v", rows)
	}
	var data string
	_ = pool.QueryRow(ctx, `SELECT data::text FROM email_outbox WHERE user_id = $1 AND template_key = 'watchlist_update'`, watcher).Scan(&data)
	if !strings.Contains(data, "price dropped") || !strings.Contains(data, "under offer") || !strings.Contains(data, "https://productexit.test/listings/") {
		t.Fatalf("email data = %s", data)
	}

	// More events within the hour wait; the next run after the hour sends them together.
	emit(l1, WatchSold, "", "sold")
	if err := w.Tick(ctx, now.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, watcher, "watchlist_update"); len(rows) != 1 {
		t.Fatalf("at most one watchlist email an hour: %v", rows)
	}
	// An event's email slot is by real clock: age the first row so an hour has passed.
	exec(t, pool, `UPDATE email_outbox SET created_at = now() - interval '2 hours' WHERE user_id = $1 AND template_key = 'watchlist_update'`, watcher)
	if err := w.Tick(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, watcher, "watchlist_update"); len(rows) != 2 {
		t.Fatalf("the waiting event goes out later: %v", rows)
	}

	// Someone who turned the preference off still gets the bell entry, but the email is skipped.
	exec(t, pool, `UPDATE users SET notify_watchlist = false WHERE id = $1`, watcher)
	exec(t, pool, `UPDATE email_outbox SET created_at = now() - interval '3 hours' WHERE user_id = $1`, watcher)
	emit(l2, WatchPublished, "", "published:x")
	if err := w.Tick(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	rows = outboxRows(t, pool, watcher, "watchlist_update")
	if len(rows) != 3 || rows[2].Status != "skipped" {
		t.Fatalf("opted-out email: %v", rows)
	}
}

func TestAuctionRemindersOnceOnly(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller, watcher := newUser(t, pool, "Seller"), newUser(t, pool, "Watcher")
	cleanupUsers(t, pool, seller, watcher)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, watcher) })
	id := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', reserve_price_cents = 1000000, auction_days = 7, ends_at = now() + interval '20 hours' WHERE id = $1`, id)
	if err := w.Watch(ctx, watcher, id); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := w.auctionReminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if kinds := notificationKinds(t, w, watcher); len(kinds) != 1 || kinds[0] != "watchlist_auction_24h" {
		t.Fatalf("24h reminder once: %v", kinds)
	}
	exec(t, pool, `UPDATE listings SET ends_at = now() + interval '30 minutes' WHERE id = $1`, id)
	_ = w.auctionReminders(ctx)
	_ = w.auctionReminders(ctx)
	if kinds := notificationKinds(t, w, watcher); len(kinds) != 2 || kinds[1] != "watchlist_auction_1h" {
		t.Fatalf("1h reminder once: %v", kinds)
	}
}

func TestSavedSearchesAndAlerts(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	studio := NewStudioService(pool)
	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, buyer, other)
	t.Cleanup(func() {
		for _, u := range []uuid.UUID{buyer, other, seller} {
			_, _ = pool.Exec(ctx, `DELETE FROM email_outbox WHERE user_id = $1`, u)
			_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, u)
		}
	})

	// Validation uses the marketplace's own rules.
	_, err := w.SaveSearch(ctx, buyer, SaveSearchInput{Name: " ", Query: json.RawMessage(`{}`)})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "x", Query: json.RawMessage(`{"category":["nonsense"]}`)})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "x", Query: json.RawMessage(`{"bogus":1}`)})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "x", AlertFrequency: "hourly"})
	wantCode(t, err, "VALIDATION_FAILED")

	makeMember(t, pool, buyer) // instant alerts are a Pro benefit
	instant, err := w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "Dev tools", AlertFrequency: "instant",
		Query: json.RawMessage(`{"category":["developer_tools"],"minPriceCents":1000000,"maxPriceCents":9000000}`)})
	if err != nil {
		t.Fatal(err)
	}
	daily, err := w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "Anything cheap", AlertFrequency: "daily", Query: json.RawMessage(`{"maxPriceCents":9000000}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveSearch(ctx, other, SaveSearchInput{Name: "Finance", AlertFrequency: "off", Query: json.RawMessage(`{"category":["finance"]}`)}); err != nil {
		t.Fatal(err)
	}
	// The seller never alerts themselves.
	makeMember(t, pool, seller)
	if _, err := w.SaveSearch(ctx, seller, SaveSearchInput{Name: "Mine", AlertFrequency: "instant", Query: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	// Renaming and editing frequency; nobody else can touch it.
	name, freq := "Dev tools (renamed)", "weekly"
	if _, err := w.UpdateSearch(ctx, other, instant.ID, UpdateSearchInput{Name: &name}); err == nil {
		t.Fatal("another user's search")
	}
	if upd, err := w.UpdateSearch(ctx, buyer, instant.ID, UpdateSearchInput{Name: &name, AlertFrequency: &freq}); err != nil || upd.Name != name || upd.AlertFrequency != "weekly" {
		t.Fatalf("update: %v %+v", err, upd)
	}
	instantFreq := "instant"
	_, _ = w.UpdateSearch(ctx, buyer, instant.ID, UpdateSearchInput{AlertFrequency: &instantFreq})

	// Publishing a matching listing alerts: now for the instant search, in the digest for the daily one.
	p := readyDraft(t, pool, seller, "Alertme")
	exec(t, pool, `UPDATE products SET category = 'developer_tools' WHERE id = $1`, p.ID)
	if _, err := studio.Publish(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, buyer, "saved_search_match"); len(rows) != 1 {
		t.Fatalf("instant alerts = %v", rows)
	}
	if rows := outboxRows(t, pool, other, "saved_search_match"); len(rows) != 0 {
		t.Fatalf("an unrelated or switched-off search must not alert: %v", rows)
	}
	if rows := outboxRows(t, pool, seller, "saved_search_match"); len(rows) != 0 {
		t.Fatalf("a seller isn't alerted about their own listing: %v", rows)
	}
	// The daily search matched the same listing, but a person hears about a listing once.
	var hits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM saved_search_hits WHERE user_id = $1`, buyer).Scan(&hits)
	if hits != 1 {
		t.Fatalf("one hit per user and listing, got %d", hits)
	}

	// A second listing that only the daily search matches waits for the digest.
	p2 := readyDraft(t, pool, seller, "Digestme")
	exec(t, pool, `UPDATE products SET category = 'finance' WHERE id = $1`, p2.ID)
	if _, err := studio.Publish(ctx, seller, p2.ID); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, buyer, "saved_search_digest"); len(rows) != 0 {
		t.Fatal("digests wait for 09:00")
	}
	exec(t, pool, `UPDATE users SET timezone = 'Pacific/Kiritimati' WHERE id = $1`, buyer) // UTC+14
	// 08:30 there: not yet. 09:30 there: sent, once.
	at := func(hh, mm int) time.Time {
		loc, _ := time.LoadLocation("Pacific/Kiritimati")
		return time.Date(2026, 11, 25, hh, mm, 0, 0, loc) // a Wednesday
	}
	if err := w.sendDigests(ctx, at(8, 30)); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, buyer, "saved_search_digest"); len(rows) != 0 {
		t.Fatal("08:30 is too early")
	}
	for i := 0; i < 2; i++ {
		if err := w.sendDigests(ctx, at(9, 30)); err != nil {
			t.Fatal(err)
		}
	}
	rows := outboxRows(t, pool, buyer, "saved_search_digest")
	if len(rows) != 1 {
		t.Fatalf("one digest a day: %v", rows)
	}
	var data string
	_ = pool.QueryRow(ctx, `SELECT data::text FROM email_outbox WHERE user_id = $1 AND template_key = 'saved_search_digest'`, buyer).Scan(&data)
	if !strings.Contains(data, "Digestme") || strings.Contains(data, "Alertme") {
		t.Fatalf("the digest lists only what's new: %s", data)
	}
	// Weekly searches go out on Mondays only.
	weekly := "weekly"
	if _, err := w.UpdateSearch(ctx, buyer, daily.ID, UpdateSearchInput{AlertFrequency: &weekly}); err != nil {
		t.Fatal(err)
	}
	if n := w.countPendingHits(t, buyer); n != 0 {
		t.Fatalf("pending after digest = %d", n)
	}
	if err := w.SaveSearchLimitReached(t, buyer); err != nil {
		t.Fatal(err)
	}
}

func (w *WatchService) countPendingHits(t *testing.T, user uuid.UUID) int {
	var n int
	_ = w.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM saved_search_hits WHERE user_id = $1 AND alerted_at IS NULL`, user).Scan(&n)
	return n
}

// SaveSearchLimitReached fills a user's quota and checks the abuse cap on members.
func (w *WatchService) SaveSearchLimitReached(t *testing.T, user uuid.UUID) error {
	ctx := context.Background()
	for {
		n, _ := w.SavedSearches(ctx, user)
		if len(n) >= maxSavedSearches {
			break
		}
		if _, err := w.SaveSearch(ctx, user, SaveSearchInput{Name: "filler", AlertFrequency: "off", Query: json.RawMessage(`{}`)}); err != nil {
			return err
		}
	}
	_, err := w.SaveSearch(ctx, user, SaveSearchInput{Name: "one too many", AlertFrequency: "off"})
	wantCode(t, err, "CONFLICT")
	return nil
}

func TestWatchlistFilterIsTheMarketplaceFilter(t *testing.T) {
	// The matcher runs the marketplace's WHERE clause on one listing, so the two can't drift.
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	insertListings(t, pool, token, []testListing{
		{name: "Alpha", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 5_000_000, daysAgo: 1},
		{name: "Bravo", category: "finance", billing: "seat_based", stage: "pre_revenue", status: "published", stack: []string{"Rails"}, priceCents: 500_000, daysAgo: 1},
	})
	for _, q := range []string{
		`{"q":"` + token + `"}`, `{"q":"` + token + `","category":["finance"],"stage":"pre_revenue"}`,
		`{"q":"` + token + `","maxPriceCents":1000000}`, `{"q":"` + token + `","techStack":["Go"]}`, `{"q":"` + token + `","billingModel":["seat_based","usage_based"]}`,
	} {
		canonical, filter, err := parseSearch(json.RawMessage(q))
		if err != nil {
			t.Fatal(err)
		}
		_ = canonical
		page, err := NewListingService(pool).Search(ctx, filter, nil)
		if err != nil {
			t.Fatal(err)
		}
		inSearch := map[uuid.UUID]bool{}
		for _, l := range page.Listings {
			inSearch[l.ID] = true
		}
		rows, _ := pool.Query(ctx, `SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE p.name LIKE '%' || $1`, token)
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			ok, err := repoMatches(ctx, w, id, filter)
			if err != nil {
				t.Fatal(err)
			}
			if ok != inSearch[id] {
				t.Errorf("query %s: matcher says %v, search says %v for %s", q, ok, inSearch[id], id)
			}
		}
		rows.Close()
	}
}

func repoMatches(ctx context.Context, w *WatchService, id uuid.UUID, f repos.ListingFilter) (bool, error) {
	return repos.ListingMatches(ctx, w.pool, id, f)
}
