package service

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

func TestRotateIsFair(t *testing.T) {
	for _, total := range []int{0, 1, 6, 7, 9, 12, 20} {
		items := make([]int, total)
		for i := range items {
			items[i] = i
		}
		seen := make([]int, total)
		for slot := range int64(total) {
			got := rotate(items, slot, 6)
			if len(got) != min(total, 6) {
				t.Fatalf("total %d: showed %d", total, len(got))
			}
			for _, i := range got {
				seen[i]++
			}
		}
		for i, n := range seen {
			if n != min(total, 6) {
				t.Errorf("total %d: item %d shown %d times, want %d", total, i, n, min(total, 6))
			}
		}
	}
}

// planProducts points the paid plans at throwaway catalog entries, and returns
// them with a featured placement. The setting is restored afterwards.
func planProducts(t *testing.T, pool *pgxpool.Pool, b *BillingService, admin uuid.UUID) (plus, premium, featured string) {
	t.Helper()
	ctx := context.Background()
	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	plus, premium, featured = "tst_plus_"+suffix, "tst_premium_"+suffix, "tst_feat_"+suffix
	var before []byte
	if err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'listing_plans'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		keys := []string{plus, premium, featured}
		exec(t, pool, `UPDATE platform_settings SET value = $1 WHERE key = 'listing_plans'`, before)
		exec(t, pool, `DELETE FROM billing_purchases WHERE product_key = ANY($1)`, keys)
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = ANY($1)`, keys)
		exec(t, pool, `DELETE FROM billing_products WHERE key = ANY($1)`, keys)
	})
	exec(t, pool, `UPDATE platform_settings SET value = jsonb_build_object(
		'plus', jsonb_build_object('productKey', $1::text),
		'premium', jsonb_build_object('productKey', $2::text, 'feeBps', 300, 'homepageDays', 7)) WHERE key = 'listing_plans'`, plus, premium)
	for key, meta := range map[string]map[string]any{
		plus:     {"subject": "listing"},
		premium:  {"subject": "listing"},
		featured: {"subject": "listing", "grants": "featured", "duration_days": float64(7)},
	} {
		if _, err := b.SaveProduct(ctx, admin, key, ProductInput{Name: key, Kind: "one_time", AmountCents: 900, Active: true, Metadata: meta}); err != nil {
			t.Fatalf("save %s: %v", key, err)
		}
	}
	return plus, premium, featured
}

func paySession(t *testing.T, b *BillingService, sessionID string) {
	t.Helper()
	billingWebhook(t, b, "checkout.session.completed", map[string]any{
		"id": sessionID, "status": "complete", "payment_status": "paid", "payment_intent": "pi_" + sessionID,
		"amount_total": 900, "currency": "usd",
	})
}

func TestListingPlans(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	// Session ids must not collide with other runs.
	fake := &fakeBillingStripe{sessionStatus: "open", sessions: int(time.Now().UnixNano() % 1_000_000_000)}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	b := NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{Origin: "https://productexit.test", AllowUnsignedWebhooks: true})
	// An app clock ahead of the database must not stop a payment from publishing.
	b.now = func() time.Time { return time.Now().Add(5 * time.Second) }
	studio, offers, ents := NewStudioService(pool), NewOfferService(pool), NewEntitlementService(pool)
	promos := NewPromotionService(pool, slog.New(slog.DiscardHandler))
	admin := newStaff(t, pool, models.RoleAdmin)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it
	cleanupUsers(t, pool, seller, buyer, admin)
	plus, premium, featured := planProducts(t, pool, b, admin)

	// Catalog guards.
	wantCode(t, errOf(b.SaveProduct(ctx, admin, plus, ProductInput{Name: "x", Kind: "one_time", AmountCents: 1,
		Metadata: map[string]any{"subject": "user"}})), "VALIDATION_FAILED")
	wantCode(t, errOf(b.SaveProduct(ctx, admin, featured, ProductInput{Name: "x", Kind: "one_time", AmountCents: 1,
		Metadata: map[string]any{"subject": "listing", "grants": "featured"}})), "VALIDATION_FAILED")

	draft := readyDraft(t, pool, seller, "Planned")
	wantCode(t, errOf(studio.PublishWithPlan(ctx, seller, draft.ID, "gold")), "VALIDATION_FAILED")
	wantCode(t, errOf(studio.PublishWithPlan(ctx, seller, draft.ID, models.PlanPremium)), CodePlanPaymentRequired)
	wantCode(t, errOf(b.Checkout(ctx, seller, CheckoutInput{ProductKey: featured, ProductID: &draft.ID})), "CONFLICT")

	view, err := promos.Studio(ctx, seller, draft.ID)
	if err != nil || len(view.Plans) != 3 || view.Plans[2].FeeBps != 300 || view.Plans[2].Paid {
		t.Fatalf("studio view: %v %+v", err, view)
	}
	wantCode(t, errOf(promos.Studio(ctx, buyer, draft.ID)), "NOT_FOUND")

	// Checkout leaves it a draft; only the payment publishes it.
	res, err := b.Checkout(ctx, seller, CheckoutInput{ProductKey: premium, ProductID: &draft.ID})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := studio.Product(ctx, seller, draft.ID); p.Listing.Status != models.ListingDraft {
		t.Fatalf("published before payment: %s", p.Listing.Status)
	}
	paySession(t, b, res.SessionID)
	p, err := studio.Product(ctx, seller, draft.ID)
	if err != nil || p.Listing.Status != models.ListingPublished || p.Listing.Plan != models.PlanPremium ||
		p.Listing.PlanFeeBps == nil || *p.Listing.PlanFeeBps != 300 {
		t.Fatalf("after payment: %v %+v", err, p.Listing)
	}
	listingID := p.Listing.ID

	// Homepage placement starts when the listing turns public, and the review call is a task.
	var days float64
	if err := pool.QueryRow(ctx, `SELECT extract(epoch FROM homepage_until - public_at) / 86400 FROM listings WHERE id = $1`, listingID).Scan(&days); err != nil || days != 7 {
		t.Fatalf("homepage days = %v %v", days, err)
	}
	inStrip := func(category string) bool {
		t.Helper()
		ids, err := repos.FeaturedListingIDs(ctx, pool, category)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, listingID)
	}
	if inStrip("") {
		t.Fatal("an early-access listing must not be in the public strip")
	}
	if err := studio.ShowToEveryone(ctx, seller, draft.ID); err != nil {
		t.Fatal(err)
	}
	if !inStrip("") || inStrip(p.Category) {
		t.Fatal("premium belongs in the homepage strip only")
	}
	report, err := promos.Report(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(report.Tasks, func(x models.StaffTask) bool { return x.ListingID != nil && *x.ListingID == listingID })
	if i < 0 || report.Tasks[i].Status != "open" {
		t.Fatalf("no review call task: %+v", report.Tasks)
	}
	if !slices.ContainsFunc(report.Products, func(r models.ProductRevenue) bool { return r.ProductKey == premium && r.NetCents == 900 }) {
		t.Fatalf("revenue: %+v", report.Products)
	}
	if err := promos.CompleteTask(ctx, admin, report.Tasks[i].ID, "Called"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, promos.CompleteTask(ctx, admin, report.Tasks[i].ID, ""), "NOT_FOUND")

	// The plan's fee is fixed on the deal, even if the setting changes later.
	exec(t, pool, `UPDATE platform_settings SET value = jsonb_set(value, '{premium,feeBps}', '100') WHERE key = 'listing_plans'`)
	offer, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, offer.ID, AcceptOfferInput{Signing: esigned("Seller Person")})
	if err != nil {
		t.Fatal(err)
	}
	var fee int
	if err := pool.QueryRow(ctx, `SELECT fee_bps FROM deals WHERE id = $1`, dealID).Scan(&fee); err != nil || fee != 300 {
		t.Fatalf("deal fee = %d %v", fee, err)
	}

	// An admin promo features a live listing; a second one is added after the first.
	live := readyDraft(t, pool, seller, "Boosted")
	if _, err := studio.PublishWithPlan(ctx, seller, live.ID, models.PlanBasic); err != nil {
		t.Fatal(err)
	}
	// Bought during early access, a placement waits for the public date, and
	// moves up when the seller ends early access.
	early := readyDraft(t, pool, seller, "Earlyboost")
	if _, err := studio.Publish(ctx, seller, early.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ents.Grant(ctx, admin, GrantInput{UserID: seller, ProductKey: featured, SubjectType: "listing", SubjectID: early.ID}); err != nil {
		t.Fatal(err)
	}
	if v, err := promos.Studio(ctx, seller, early.ID); err != nil || v.FeaturedFrom == nil || v.FeaturedUntil.Sub(*v.FeaturedFrom) != 7*24*time.Hour {
		t.Fatalf("early access window: %v %+v", err, v)
	}
	if err := studio.ShowToEveryone(ctx, seller, early.ID); err != nil {
		t.Fatal(err)
	}
	if v, err := promos.Studio(ctx, seller, early.ID); err != nil || v.FeaturedFrom != nil || time.Until(*v.FeaturedUntil) > 7*24*time.Hour+time.Minute {
		t.Fatalf("after showing to everyone: %v %+v", err, v)
	}
	if err := studio.ShowToEveryone(ctx, seller, live.ID); err != nil {
		t.Fatal(err)
	}
	p, _ = studio.Product(ctx, seller, live.ID)
	listingID = p.Listing.ID
	wantCode(t, errOf(ents.Grant(ctx, admin, GrantInput{UserID: buyer, ProductKey: featured, SubjectType: "listing", SubjectID: live.ID})), "VALIDATION_FAILED")
	first, err := ents.Grant(ctx, admin, GrantInput{UserID: seller, ProductKey: featured, SubjectType: "listing", SubjectID: live.ID})
	if err != nil || first.EndsAt == nil {
		t.Fatalf("grant: %v %+v", err, first)
	}
	if !inStrip("") || !inStrip(p.Category) {
		t.Fatal("featured listing missing from the strips")
	}
	paid, err := b.Checkout(ctx, seller, CheckoutInput{ProductKey: featured, ProductID: &live.ID})
	if err != nil {
		t.Fatal(err)
	}
	paySession(t, b, paid.SessionID)
	view, err = promos.Studio(ctx, seller, live.ID)
	if err != nil || view.FeaturedFrom != nil || view.FeaturedUntil == nil || !view.FeaturedUntil.Equal(first.EndsAt.AddDate(0, 0, 7)) {
		t.Fatalf("stacked window: %v %+v (first ends %v)", err, view, first.EndsAt)
	}

	// An admin plan grant upgrades a live listing.
	if _, err := ents.Grant(ctx, admin, GrantInput{UserID: seller, ProductKey: plus, SubjectType: "listing", SubjectID: live.ID}); err != nil {
		t.Fatal(err)
	}
	if p, _ = studio.Product(ctx, seller, live.ID); p.Listing.Plan != models.PlanPlus {
		t.Fatalf("plan = %s", p.Listing.Plan)
	}
	cards, err := repos.ListingSummariesByID(ctx, pool, []uuid.UUID{listingID})
	if err != nil || len(cards) != 1 || cards[0].Plan != models.PlanPlus {
		t.Fatalf("badge: %v %+v", err, cards)
	}

	// One reminder, two days before the last placement ends.
	reminders := func() (n int) {
		t.Helper()
		if err := promos.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = 'featured_ending'`, seller).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := reminders(); n != 0 {
		t.Fatalf("reminded early: %d", n)
	}
	exec(t, pool, `UPDATE entitlements SET starts_at = now() - interval '6 days', ends_at = now() + interval '1 day' WHERE subject_id = $1 AND product_key = $2`, live.ID, featured)
	reminders()
	if n := reminders(); n != 1 {
		t.Fatalf("reminders = %d, want 1", n)
	}

	// Removal stops featuring at once. A plan staff granted has nothing to refund.
	adminSvc := NewAdminService(pool)
	if err := adminSvc.RemoveListing(ctx, admin, listingID, RemoveListingInput{Reason: "Fault", PlatformFault: true}); err != nil {
		t.Fatal(err)
	}
	if inStrip("") || inStrip(p.Category) {
		t.Fatal("a removed listing is still featured")
	}
	report, _ = promos.Report(ctx, 0)
	if slices.ContainsFunc(report.RefundsDue, func(r models.RefundDue) bool { return r.ListingID == listingID }) {
		t.Fatal("refund owed on a free plan")
	}

	// A paid plan removed for a platform fault is owed back; the refund drops it.
	third := readyDraft(t, pool, seller, "Faulted")
	res, err = b.Checkout(ctx, seller, CheckoutInput{ProductKey: plus, ProductID: &third.ID})
	if err != nil {
		t.Fatal(err)
	}
	paySession(t, b, res.SessionID)
	p, _ = studio.Product(ctx, seller, third.ID)
	if err := adminSvc.RemoveListing(ctx, admin, p.Listing.ID, RemoveListingInput{Reason: "Fault", PlatformFault: true}); err != nil {
		t.Fatal(err)
	}
	owed := func() bool {
		r, err := promos.Report(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(r.RefundsDue, func(x models.RefundDue) bool { return x.ListingID == p.Listing.ID })
	}
	if !owed() {
		t.Fatal("refund not flagged")
	}
	billingWebhook(t, b, "charge.refunded", map[string]any{"id": "ch_" + res.SessionID, "payment_intent": "pi_" + res.SessionID, "amount": 900, "amount_refunded": 900, "refunded": true})
	if p, _ = studio.Product(ctx, seller, third.ID); owed() || p.Listing.Plan != models.PlanBasic {
		t.Fatalf("after refund: %+v", p.Listing)
	}
}

// A payment for a draft that can no longer publish is kept, and the seller told.
func TestPlanPaidButNotPublishable(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := &fakeBillingStripe{sessionStatus: "open", sessions: int(time.Now().UnixNano() % 1_000_000_000)}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	b := NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{Origin: "https://productexit.test", AllowUnsignedWebhooks: true})
	studio := NewStudioService(pool)
	admin, seller := newStaff(t, pool, models.RoleAdmin), newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller, admin)
	plus, _, _ := planProducts(t, pool, b, admin)

	draft := readyDraft(t, pool, seller, "Changed")
	res, err := b.Checkout(ctx, seller, CheckoutInput{ProductKey: plus, ProductID: &draft.ID})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET price_confirmed_at = NULL WHERE product_id = $1`, draft.ID)
	paySession(t, b, res.SessionID)

	var told bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM email_outbox WHERE user_id = $1 AND template_key = 'plan_not_published')`, seller).Scan(&told); err != nil || !told {
		t.Fatalf("seller not told: %v", err)
	}
	p, _ := studio.Product(ctx, seller, draft.ID)
	if p.Listing.Status != models.ListingDraft || p.Listing.Plan != models.PlanBasic {
		t.Fatalf("listing = %+v", p.Listing)
	}
	wantCode(t, errOf(b.Checkout(ctx, seller, CheckoutInput{ProductKey: plus, ProductID: &draft.ID})), "CONFLICT") // not ready, and already paid
	// Fixed, it publishes with the plan already paid for.
	exec(t, pool, `UPDATE listings SET price_confirmed_at = now() WHERE product_id = $1`, draft.ID)
	if p, err = studio.Publish(ctx, seller, draft.ID); err != nil || p.Listing.Plan != models.PlanPlus {
		t.Fatalf("publish: %v %+v", err, p.Listing)
	}
}
