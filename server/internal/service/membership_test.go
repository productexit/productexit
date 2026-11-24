package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// endEarlyAccess makes a just-published listing public.
func endEarlyAccess(t *testing.T, pool *pgxpool.Pool, listing uuid.UUID) {
	t.Helper()
	exec(t, pool, `UPDATE listings SET public_at = now() - interval '1 second' WHERE id = $1`, listing)
}

// makeMember gives a user a buyer_pro plan and returns the entitlement id.
func makeMember(t *testing.T, pool *pgxpool.Pool, user uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	key := "pro_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	exec(t, pool, `INSERT INTO billing_products (key, name, kind, amount_cents, interval, metadata)
		VALUES ($1, 'Pro buyer (test)', 'subscription', 4900, 'month', '{"subject":"user","grants":"buyer_pro"}')`, key)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM billing_purchases WHERE product_key = $1`, key)
		_, _ = pool.Exec(ctx, `DELETE FROM entitlements WHERE product_key = $1`, key)
		_, _ = pool.Exec(ctx, `DELETE FROM billing_products WHERE key = $1`, key)
	})
	id, err := repos.InsertEntitlement(ctx, pool, models.Entitlement{
		UserID: user, ProductKey: key, SubjectType: models.SubjectUser, SubjectID: user,
		StartsAt: time.Now().Add(-time.Minute), Source: models.EntitlementAdmin,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEarlyAccess(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	studio := NewStudioService(pool)
	listings := NewListingService(pool).WithShareSecret("test-secret")
	seller, member, visitor := newUser(t, pool, "Seller"), newUser(t, pool, "Member"), newUser(t, pool, "Visitor")
	admin := newStaff(t, pool, models.RoleAdmin)
	cleanupUsers(t, pool, seller, member, visitor)
	makeMember(t, pool, member)
	for _, u := range []uuid.UUID{member, visitor} {
		if _, err := w.SaveSearch(ctx, u, SaveSearchInput{Name: "All", AlertFrequency: "daily", Query: json.RawMessage(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}

	p, err := studio.Publish(ctx, seller, readyDraft(t, pool, seller, "Earlybird").ID)
	if err != nil {
		t.Fatal(err)
	}
	id := p.Listing.ID
	if p.Listing.PublicAt == nil || time.Until(*p.Listing.PublicAt) < 47*time.Hour {
		t.Fatalf("public_at should be 48 hours out: %v", p.Listing.PublicAt)
	}
	hits := func(u uuid.UUID) (n int) {
		_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM saved_search_hits WHERE user_id = $1 AND listing_id = $2`, u, id).Scan(&n)
		return n
	}
	if hits(member) != 1 || hits(visitor) != 0 {
		t.Fatalf("only members hear about it early: member %d, visitor %d", hits(member), hits(visitor))
	}

	searched := func(viewer *uuid.UUID) bool {
		page, err := listings.Search(ctx, repos.ListingFilter{IDs: []uuid.UUID{id}, EarlyAccess: false}, viewer)
		if err != nil {
			t.Fatal(err)
		}
		return page.Total == 1
	}
	if !searched(&member) || searched(&visitor) || searched(nil) || searched(&seller) {
		t.Fatal("search shows early listings to members only")
	}
	for name, viewer := range map[string]*uuid.UUID{"member": &member, "seller": &seller, "admin": &admin} {
		d, err := listings.Detail(ctx, id, viewer)
		if err != nil || d.EarlyAccessUntil == nil {
			t.Fatalf("%s should see it: %v", name, err)
		}
	}
	_, err = listings.Detail(ctx, id, &visitor)
	wantCode(t, err, "NOT_FOUND")
	_, err = listings.Detail(ctx, id, nil)
	wantCode(t, err, "NOT_FOUND")

	inSitemap := func() bool {
		all, err := repos.SitemapListings(ctx, pool, 50_000)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range all {
			if l.ID == id {
				return true
			}
		}
		return false
	}
	if inSitemap() {
		t.Fatal("the sitemap waits for public_at")
	}

	// The seller's share link opens it; a wrong token or another seller's request doesn't.
	_, err = listings.ShareLinkFor(ctx, visitor, p.ID)
	wantCode(t, err, "NOT_FOUND")
	link, err := listings.ShareLinkFor(ctx, seller, p.ID)
	if err != nil || !strings.Contains(link.Path, "?share="+link.Token) {
		t.Fatalf("share link: %v %+v", err, link)
	}
	if _, err := listings.SharedDetail(ctx, id, nil, link.Token); err != nil {
		t.Fatalf("shared link: %v", err)
	}
	_, err = listings.SharedDetail(ctx, id, nil, link.Token+"x")
	wantCode(t, err, "NOT_FOUND")

	// Show to everyone now: public, and the free search hears about it.
	wantCode(t, studio.ShowToEveryone(ctx, visitor, p.ID), "NOT_FOUND")
	if err := studio.ShowToEveryone(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := listings.Detail(ctx, id, nil); err != nil || !searched(nil) || !inSitemap() {
		t.Fatalf("public after opting out: %v", err)
	}
	if hits(visitor) != 1 || hits(member) != 1 {
		t.Fatalf("everyone hears once: member %d, visitor %d", hits(member), hits(visitor))
	}
}

func TestEarlyAccessEndsOnSchedule(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller, free := newUser(t, pool, "Seller"), newUser(t, pool, "Free")
	cleanupUsers(t, pool, seller, free)
	if _, err := w.SaveSearch(ctx, free, SaveSearchInput{Name: "All", AlertFrequency: "daily", Query: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	p, err := NewStudioService(pool).Publish(ctx, seller, readyDraft(t, pool, seller, "Scheduled").ID)
	if err != nil {
		t.Fatal(err)
	}
	endEarlyAccess(t, pool, p.Listing.ID)
	if err := w.matchNewlyPublic(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM saved_search_hits WHERE user_id = $1 AND listing_id = $2`, free, p.Listing.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("matched once it is public, got %d", n)
	}
}

func TestFreeLimitsAndPausedSearches(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, context.Background()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)

	search := func(name, freq string) (SavedSearch, error) {
		return w.SaveSearch(ctx, buyer, SaveSearchInput{Name: name, AlertFrequency: freq, Query: json.RawMessage(`{}`)})
	}
	_, err := search("instant", "instant")
	wantCode(t, err, "MEMBERSHIP_REQUIRED")
	for i := range 3 {
		if _, err := search(fmt.Sprint(i), "daily"); err != nil {
			t.Fatal(err)
		}
	}
	_, err = search("fourth", "daily")
	wantCode(t, err, "MEMBERSHIP_REQUIRED")

	// Free watchlist: 25. Watching one again is still fine.
	var watched []uuid.UUID
	for range 25 {
		id := publishedListing(t, pool, seller, "published")
		watched = append(watched, id)
		if err := w.Watch(ctx, buyer, id); err != nil {
			t.Fatal(err)
		}
	}
	extra := publishedListing(t, pool, seller, "published")
	wantCode(t, w.Watch(ctx, buyer, extra), "MEMBERSHIP_REQUIRED")
	if err := w.Watch(ctx, buyer, watched[0]); err != nil {
		t.Fatal(err)
	}

	ent := makeMember(t, pool, buyer)
	if err := w.Watch(ctx, buyer, extra); err != nil {
		t.Fatal(err)
	}
	fourth, err := search("fourth", "instant")
	if err != nil {
		t.Fatal(err)
	}

	// Lapsed: the newest beyond three pauses, nothing is deleted.
	exec(t, pool, `UPDATE entitlements SET revoked_at = now() WHERE id = $1`, ent)
	all, err := w.SavedSearches(ctx, buyer)
	if err != nil || len(all) != 4 {
		t.Fatalf("searches = %d %v", len(all), err)
	}
	for _, s := range all {
		if s.Paused != (s.ID == fourth.ID) {
			t.Fatalf("paused = %v for %s", s.Paused, s.Name)
		}
	}
	running, err := repos.AlertingSearches(ctx, pool, 3, models.BuyerPro)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range running {
		if r.ID == fourth.ID {
			t.Fatal("a paused search must not alert")
		}
	}
}

func TestProBadgeAndMetricsExport(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, member, free := newUser(t, pool, "Seller"), newUser(t, pool, "Member"), newUser(t, pool, "Free")
	cleanupUsers(t, pool, seller, member, free)
	makeMember(t, pool, member)
	cards, err := repos.BuyerSummaries(ctx, pool, []uuid.UUID{member, free})
	if err != nil || !cards[member].ProBuyer || cards[free].ProBuyer {
		t.Fatalf("badge: %v %+v", err, cards)
	}

	listings := NewListingService(pool)
	id := publishedListing(t, pool, seller, "published")
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, source)
		SELECT l.product_id, (date_trunc('month', now()) - make_interval(months => g))::date, 1000 + g, 'self_reported'
		FROM listings l, generate_series(0, 14) g WHERE l.id = $1`, id)
	d, err := listings.Detail(ctx, id, &free)
	if err != nil || len(d.MRRHistory) != 12 || d.ProViewer {
		t.Fatalf("free history: %v %d", err, len(d.MRRHistory))
	}
	if d, err = listings.Detail(ctx, id, &member); err != nil || len(d.MRRHistory) != 15 || !d.ProViewer {
		t.Fatalf("pro history: %v %d", err, len(d.MRRHistory))
	}

	var buf bytes.Buffer
	wantCode(t, listings.ExportMetrics(ctx, free, id, &buf), "MEMBERSHIP_REQUIRED")
	if err := listings.ExportMetrics(ctx, member, id, &buf); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(buf.String(), "\n"); lines != 16 {
		t.Fatalf("csv lines = %d: %s", lines, buf.String())
	}
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['financials'] WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	wantCode(t, listings.ExportMetrics(ctx, member, id, &buf), "NDA_REQUIRED")
}

func TestFailedPaymentGrace(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	user := newUser(t, pool, "Member")
	cleanupUsers(t, pool, user)
	ent := makeMember(t, pool, user)
	subID := "sub_" + uuid.NewString()
	exec(t, pool, `UPDATE entitlements SET source = 'subscription', stripe_ref = $2, ends_at = now() + interval '1 minute' WHERE id = $1`, ent, subID)
	billing := NewBillingService(pool, nil, BillingOptions{AllowUnsignedWebhooks: true})
	entitlements := NewEntitlementService(pool)
	has := func() bool {
		ok, err := entitlements.Has(ctx, user, models.BuyerPro, UserSubject())
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	send := func(typ, status string) {
		t.Helper()
		body := fmt.Sprintf(`{"id":"evt_%s","type":%q,"data":{"object":{"id":%q,"status":%q,"current_period_end":%d}}}`,
			uuid.NewString(), typ, subID, status, time.Now().AddDate(0, 1, 0).Unix())
		if err := billing.HandleWebhook(ctx, []byte(body), ""); err != nil {
			t.Fatal(err)
		}
	}
	graceLeft := func() (d float64) {
		_ = pool.QueryRow(ctx, `SELECT COALESCE(extract(epoch FROM grace_until - now()) / 86400, 0)::float8 FROM entitlements WHERE id = $1`, ent).Scan(&d)
		return d
	}

	send("customer.subscription.updated", "past_due")
	first := graceLeft()
	if !has() || first < 6.9 || first > 7.1 {
		t.Fatalf("grace: has=%v days=%v", has(), first)
	}
	send("customer.subscription.updated", "past_due") // repeats don't extend it
	if graceLeft() > first {
		t.Fatal("grace moved")
	}
	send("customer.subscription.updated", "unpaid") // Stripe giving up doesn't cut it short
	if !has() {
		t.Fatal("still in grace")
	}
	send("customer.subscription.updated", "active") // a successful retry
	if !has() || graceLeft() != 0 {
		t.Fatal("recovered")
	}
	send("customer.subscription.updated", "past_due")
	exec(t, pool, `UPDATE entitlements SET grace_until = now() - interval '1 second' WHERE id = $1`, ent)
	if has() {
		t.Fatal("lapsed after the grace period")
	}
}
