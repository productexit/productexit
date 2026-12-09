package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// boostHarness is a billing service on a fake Stripe, a boost package on sale
// and boosts switched on, all undone afterwards.
type boostHarness struct {
	t       *testing.T
	pool    *pgxpool.Pool
	ctx     context.Context
	billing *BillingService
	boosts  *BoostService
	key     string
	admin   uuid.UUID
	support uuid.UUID
	seller  uuid.UUID
	buyer   uuid.UUID
}

func newBoostHarness(t *testing.T) *boostHarness {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	fake := &fakeBillingStripe{sessionStatus: "open", sessions: int(time.Now().UnixNano() % 1_000_000_000)}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	logger := slog.New(slog.DiscardHandler)
	boosts := NewBoostService(pool, logger, NewListingService(pool), storage.NewImages(t.TempDir(), nil),
		"https://productexit.test", []byte("boost-test-secret"))
	b := NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{
		Origin: "https://productexit.test", AllowUnsignedWebhooks: true,
	}).WithBoosts(boosts)
	h := &boostHarness{t: t, pool: pool, ctx: ctx, billing: b, boosts: boosts,
		key: "tst_boost_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")}
	h.seller, h.buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, h.buyer)
	cleanupUsers(t, pool, h.seller, h.buyer)
	h.admin, h.support = newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)

	var enabled []byte
	if err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'boost_enabled'`).Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		exec(t, pool, `UPDATE platform_settings SET value = $1 WHERE key = 'boost_enabled'`, enabled)
		exec(t, pool, `DELETE FROM billing_purchases WHERE product_key = $1`, h.key)
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = $1`, h.key)
		exec(t, pool, `DELETE FROM billing_products WHERE key = $1`, h.key)
	})
	// Runs first: boosts refer to listings and entitlements.
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM audit_log WHERE entity = 'boost' AND entity_id IN (
			SELECT id::text FROM boost_campaigns WHERE package_key = $1)`, h.key)
		exec(t, pool, `DELETE FROM boost_campaigns WHERE package_key = $1`, h.key)
	})
	if _, err := b.SaveProduct(ctx, h.admin, h.key, ProductInput{Name: "Boost, 7 days", Kind: "one_time", AmountCents: 29_900, Active: true,
		Metadata: map[string]any{"subject": "listing", "grants": "boost", "duration_days": float64(7),
			"media_budget_cents": float64(20_000), "min_reach": float64(8_000)}}); err != nil {
		t.Fatal(err)
	}
	h.setEnabled(true)
	return h
}

func (h *boostHarness) setEnabled(on bool) {
	exec(h.t, h.pool, `UPDATE platform_settings SET value = to_jsonb($1::bool) WHERE key = 'boost_enabled'`, on)
}

// publicListing publishes a ready product for the seller and ends early access.
func (h *boostHarness) publicListing(name string) (productID, listingID uuid.UUID) {
	h.t.Helper()
	p := readyDraft(h.t, h.pool, h.seller, name)
	p, err := NewStudioService(h.pool).Publish(h.ctx, h.seller, p.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	endEarlyAccess(h.t, h.pool, p.Listing.ID)
	return p.ID, p.Listing.ID
}

// pay goes through Checkout and the paid webhook; it returns the session id.
func (h *boostHarness) pay(productID uuid.UUID) string {
	h.t.Helper()
	res, err := h.billing.Checkout(h.ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &productID})
	if err != nil {
		h.t.Fatalf("checkout: %v", err)
	}
	h.webhookPaid(res.SessionID)
	return res.SessionID
}

func (h *boostHarness) webhookPaid(session string) {
	h.t.Helper()
	billingWebhook(h.t, h.billing, "checkout.session.completed", map[string]any{
		"id": session, "status": "complete", "payment_status": "paid", "payment_intent": "pi_" + session,
		"amount_total": 29_900, "currency": "usd",
	})
}

func (h *boostHarness) current(productID uuid.UUID) models.Boost {
	h.t.Helper()
	v, err := h.boosts.Studio(h.ctx, h.seller, productID)
	if err != nil {
		h.t.Fatal(err)
	}
	if v.Current == nil {
		h.t.Fatalf("no current boost: %+v", v)
	}
	return *v.Current
}

func (h *boostHarness) row(id uuid.UUID) repos.BoostRow {
	h.t.Helper()
	b, err := repos.GetBoost(h.ctx, h.pool, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return b
}

// cv is a boost's current creative version, which an approval names.
func (h *boostHarness) cv(id uuid.UUID) int { return h.row(id).Creative.Version }

// cvProduct is the creative version of the seller's current boost on a product.
func (h *boostHarness) cvProduct(productID uuid.UUID) int {
	return h.current(productID).Creative.Version
}

func (h *boostHarness) outbox(template string, boostID uuid.UUID) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(h.ctx, `SELECT count(*) FROM email_outbox WHERE template_key = $1 AND dedupe_key LIKE $2`,
		template, template+":"+boostID.String()+"%").Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *boostHarness) openTasks(boostID uuid.UUID, kind string) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(h.ctx, `SELECT count(*) FROM staff_tasks WHERE boost_id = $1 AND kind = $2 AND status = 'open'`,
		boostID, kind).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *boostHarness) audited(boostID uuid.UUID, action string, actor *uuid.UUID) bool {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(h.ctx, `SELECT count(*) FROM audit_log WHERE entity = 'boost' AND entity_id = $1 AND action = $2
		AND ($3::uuid IS NULL OR actor_id = $3)`, boostID.String(), action, actor).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n > 0
}

// launched pays for a boost, has both sides approve and marks it launched.
func (h *boostHarness) launched(productID uuid.UUID) models.Boost {
	h.t.Helper()
	h.pay(productID)
	b := h.current(productID)
	if _, err := h.boosts.Approve(h.ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		h.t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(h.ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		h.t.Fatal(err)
	}
	if err := h.boosts.MarkLaunched(h.ctx, h.admin, b.ID, nil, "120210000000001"); err != nil {
		h.t.Fatal(err)
	}
	return h.current(productID)
}

func boostReason(t *testing.T, err error, reason string) {
	t.Helper()
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Code != CodeBoostNotAvailable || ae.Reason != reason {
		t.Fatalf("err = %v (%+v), want %s/%s", err, ae, CodeBoostNotAvailable, reason)
	}
}

func TestBoostCheckoutGuard(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx

	// The catalog keeps a boost package sellable as one.
	for _, meta := range []map[string]any{
		{"subject": "listing", "grants": "boost", "duration_days": float64(7), "min_reach": float64(8000)},
		{"subject": "listing", "grants": "boost", "duration_days": float64(7), "media_budget_cents": float64(40_000), "min_reach": float64(1)},
		{"subject": "listing", "grants": "boost", "media_budget_cents": float64(100), "min_reach": float64(1)},
		{"subject": "user", "grants": "boost", "duration_days": float64(7), "media_budget_cents": float64(100), "min_reach": float64(1)},
		{"subject": "listing", "grants": "boost", "duration_days": float64(7), "media_budget_cents": float64(100)},
		{"subject": "listing", "grants": "boost", "duration_days": float64(7), "media_budget_cents": 1.5, "min_reach": float64(1)},
	} {
		wantCode(t, errOf(h.billing.SaveProduct(ctx, h.admin, h.key, ProductInput{Name: "x", Kind: "one_time", AmountCents: 29_900,
			Active: true, Metadata: meta})), "VALIDATION_FAILED")
	}

	draft := readyDraft(t, h.pool, h.seller, "Boostdraft")
	boostReason(t, errOf(h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), models.BoostReasonNotPublic)

	// Published but still in early access: not public yet (rule 2).
	p, err := NewStudioService(h.pool).Publish(ctx, h.seller, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, h.pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, p.Listing.ID)
	boostReason(t, errOf(h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), models.BoostReasonNotPublic)
	view, err := h.boosts.Studio(ctx, h.seller, draft.ID)
	if err != nil || view.Eligibility.Eligible || view.Eligibility.Detail != "early_access" || len(view.Packages) != 1 ||
		view.Packages[0].MinReach != 8_000 || view.Packages[0].MediaBudgetCents != 20_000 || view.Packages[0].Days != 7 {
		t.Fatalf("studio = %+v %v", view, err)
	}
	endEarlyAccess(t, h.pool, p.Listing.ID)

	// Switched off.
	h.setEnabled(false)
	boostReason(t, errOf(h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), models.BoostReasonDisabled)
	h.setEnabled(true)

	// Someone else's product, and someone else's Studio card, are not found.
	wantCode(t, errOf(h.billing.Checkout(ctx, h.buyer, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), "NOT_FOUND")
	wantCode(t, errOf(h.boosts.Studio(ctx, h.buyer, draft.ID)), "NOT_FOUND")
	wantCode(t, errOf(h.boosts.Preview(ctx, h.buyer, draft.ID, "square.png")), "NOT_FOUND")

	// A seller in a sanctioned country is screened.
	exec(t, h.pool, `UPDATE users SET residence_country = 'IR' WHERE id = $1`, h.seller)
	wantCode(t, errOf(h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), CodeSanctionsCheckFailed)
	exec(t, h.pool, `UPDATE users SET residence_country = 'US' WHERE id = $1`, h.seller)

	// Public: on sale. Once paid, the listing's slot is taken.
	h.pay(draft.ID)
	boostReason(t, errOf(h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &draft.ID})), models.BoostReasonAlreadyBoosted)
	if view, _ := h.boosts.Studio(ctx, h.seller, draft.ID); view.Eligibility.Reason != models.BoostReasonAlreadyBoosted {
		t.Fatalf("eligibility = %+v", view.Eligibility)
	}
}

func TestBoostFulfilmentAndApproval(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Boostable")
	session := h.pay(productID)

	b := h.current(productID)
	if b.Status != models.BoostPendingApproval || b.ListingID != listingID || b.PriceCents != 29_900 || b.MediaBudgetCents != 20_000 ||
		b.MinReach != 8_000 || b.DurationDays != 7 || b.Creative.Copy.Headline == "" || len(b.PreviewURLs) != 3 || !b.CanApprove || !b.CanEdit {
		t.Fatalf("boost = %+v", b)
	}
	if h.outbox("boost_review_ready", b.ID) != 1 {
		t.Fatal("boost_review_ready not queued")
	}
	// The boost right doesn't lapse like a featured placement, and isn't one.
	var ends *time.Time
	if err := h.pool.QueryRow(ctx, `SELECT ends_at FROM entitlements WHERE product_key = $1 AND subject_id = $2`, h.key, productID).Scan(&ends); err != nil || ends != nil {
		t.Fatalf("entitlement ends = %v %v", ends, err)
	}
	if p, _ := repos.GetBillingProduct(ctx, h.pool, h.key); p.IsFeatured() || !p.IsBoost() {
		t.Fatal("a boost is not a featured placement")
	}
	// A replayed payment makes no second boost.
	h.webhookPaid(session)
	var n int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FROM boost_campaigns WHERE product_id = $1`, productID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("boosts = %d %v", n, err)
	}

	// Preview images are drawn and served to the owner (and staff).
	png, err := h.boosts.Preview(ctx, h.seller, productID, "square.png")
	if err != nil || len(png) < 1000 || string(png[1:4]) != "PNG" {
		t.Fatalf("preview: %d %v", len(png), err)
	}
	if _, err := h.boosts.AdminPreview(ctx, b.ID, "vertical.png"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, errOf(h.boosts.Preview(ctx, h.seller, productID, "banner.png")), "NOT_FOUND")
	if keys := h.row(b.ID).Creative.Images; len(keys) != 3 || !strings.HasPrefix(keys["square"], "ads/"+b.ID.String()+"/square-") {
		t.Fatalf("image keys = %v", keys)
	}

	// Edits: limits and contact details are refused.
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.seller, productID, "Visit acme.io", "Fine")), "VALIDATION_FAILED")
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.seller, productID, strings.Repeat("x", 41), "Fine")), "VALIDATION_FAILED")
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.buyer, productID, "x", "y")), "NOT_FOUND")

	// Staff first, then the seller: approved.
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	wantCode(t, h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)), "CONFLICT")
	// A seller's edit sends it back to staff review.
	if _, err := h.boosts.EditCopy(ctx, h.seller, productID, "A tidy billing tool", "Bills customers for you. Finance · Asking $50,000"); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.StaffApprovedAt != nil || r.Creative.Copy.Headline != "A tidy billing tool" || r.Creative.EditedBy != "seller" {
		t.Fatalf("after the seller's edit: %+v", r)
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	// A staff edit needs the seller again.
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostApproved || r.SellerApprovedAt == nil || r.StaffApprovedAt == nil || r.StaffApprovedBy == nil {
		t.Fatalf("approved = %+v", r)
	}
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.seller, productID, "Late", "Too late")), "CONFLICT")
	if !h.audited(b.ID, "boost.approved", &h.seller) || !h.audited(b.ID, "boost.staff_approved", &h.admin) || !h.audited(b.ID, "boost.copy_edited", &h.seller) {
		t.Fatal("approvals not audited")
	}

	// Launch: running, emails boost_live, dates set. (A start a minute ago:
	// the counts below compare it with rows the database stamps, and the two
	// clocks needn't agree to the millisecond.)
	wantCode(t, h.boosts.MarkLaunched(ctx, h.admin, b.ID, nil, "not a campaign id!"), "VALIDATION_FAILED")
	startedAt := time.Now().Add(-time.Minute)
	if err := h.boosts.MarkLaunched(ctx, h.admin, b.ID, &startedAt, "120210000000001"); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostRunning || r.StartsAt == nil || r.EndsAt == nil || r.EndsAt.Sub(*r.StartsAt) != 7*24*time.Hour ||
		r.External["meta_campaign_id"] != "120210000000001" || r.External["desired_status"] != "active" || h.outbox("boost_live", b.ID) != 1 {
		t.Fatalf("launched = %+v", r)
	}
	wantCode(t, errOf(h.boosts.Cancel(ctx, h.seller, productID)), "CONFLICT") // running: too late to cancel

	// Daily stats update the totals; reach takes the lifetime figure.
	today := time.Now().UTC().Format("2006-01-02")
	wantCode(t, h.boosts.EnterStats(ctx, h.admin, b.ID, []BoostDayInput{{Day: "2020-01-01", Impressions: 1}}, nil), "VALIDATION_FAILED")
	reach := int64(4_100)
	if err := h.boosts.EnterStats(ctx, h.admin, b.ID, []BoostDayInput{{Day: today, Impressions: 9_000, Reach: 3_900, Clicks: 120, SpendCents: 4_250}}, &reach); err != nil {
		t.Fatal(err)
	}
	days, err := ParseAdsManagerCSV("Day,Impressions,Reach,Link clicks,Amount spent (USD)\n" + today + ",9500,4000,130,45.10")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.EnterStats(ctx, h.admin, b.ID, days, nil); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Impressions != 9_500 || r.Clicks != 130 || r.SpendCents != 4_510 || r.Reach != 4_100 || r.LastSyncedAt == nil {
		t.Fatalf("totals = %+v", r)
	}

	// During-the-boost counts: a paid view, a watch and a conversation in the window.
	exec(t, h.pool, `INSERT INTO listing_views (listing_id, day, visitor_hash, source, views) VALUES ($1, current_date, $2, 'paid', 3)`,
		listingID, []byte(uuid.NewString()))
	exec(t, h.pool, `INSERT INTO watchlist (user_id, listing_id) VALUES ($1, $2)`, h.buyer, listingID)
	cur := h.current(productID)
	if cur.During == nil || cur.During.PaidViews != 3 || cur.During.Watches != 1 || len(cur.Daily) != 1 || cur.DaysLeft == nil {
		t.Fatalf("studio during = %+v", cur)
	}

	// Staff read the queue; only admins can act (CanAct).
	list, err := h.boosts.AdminList(ctx, models.BoostTabRunning)
	if err != nil || !containsBoost(list, b.ID) {
		t.Fatalf("running tab: %v", err)
	}
	d, err := h.boosts.AdminDetail(ctx, h.support, b.ID)
	if err != nil || d.CanAct || d.Targeting.CampaignName != "PE-boost-"+b.ID.String()[:8] ||
		!strings.Contains(d.Targeting.LandingURL, "?src=boost&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-") ||
		len(d.Targeting.Countries) == 0 || len(d.History) == 0 {
		t.Fatalf("detail = %+v %v", d, err)
	}
	if d, _ := h.boosts.AdminDetail(ctx, h.admin, b.ID); !d.CanAct {
		t.Fatal("admins act")
	}
}

func containsBoost(list []models.AdminBoost, id uuid.UUID) bool {
	for _, b := range list {
		if b.ID == id {
			return true
		}
	}
	return false
}

func TestBoostApprovalSellerFirstAndChanges(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, _ := h.publicListing("Sellerfirst")
	h.pay(productID)
	b := h.current(productID)

	// Staff ask for a change: both approvals reset, the seller is emailed.
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.RequestChanges(ctx, h.admin, b.ID, "Describe the product, not the income."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostChangesRequested || r.SellerApprovedAt != nil || r.ReviewNote == "" ||
		h.outbox("boost_changes_requested", b.ID) != 1 {
		t.Fatalf("changes requested = %+v", r)
	}
	wantCode(t, errOf(h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID))), "CONFLICT") // edit first
	if _, err := h.boosts.EditCopy(ctx, h.seller, productID, "Billing for small teams", "Sends invoices on time. Finance · Asking $50,000"); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPendingApproval {
		t.Fatalf("after editing: %s", r.Status)
	}
	// Staff edit: the seller must approve again.
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffEditCopy(ctx, h.admin, b.ID, "Billing for small teams", "Sends invoices on time."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.SellerApprovedAt != nil || r.Creative.EditedBy != "staff" {
		t.Fatalf("after the staff edit: %+v", r)
	}
	// Seller first, then staff: approved.
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPendingApproval {
		t.Fatal("one approval is not enough")
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostApproved {
		t.Fatalf("status = %s", r.Status)
	}

	// The seller cancels before it runs: full refund flagged, a staff task, nothing to email.
	v, err := h.boosts.Cancel(ctx, h.seller, productID)
	if err != nil || v.Current != nil || len(v.History) != 1 {
		t.Fatalf("cancel: %+v %v", v, err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCancelled || r.RefundCents != 29_900 || r.RefundFlaggedAt == nil ||
		r.RefundReason != boostCauseSellerCancelled || h.openTasks(b.ID, models.TaskBoostRefund) != 1 {
		t.Fatalf("cancelled = %+v", r)
	}
	if to, refund, _ := h.boosts.QueueCounts(ctx); to < 0 || refund < 1 {
		t.Fatalf("queue counts = %d %d", to, refund)
	}
	if list, _ := h.boosts.AdminList(ctx, models.BoostTabNeedsRefund); !containsBoost(list, b.ID) {
		t.Fatal("needs refund tab")
	}

	// A partial refund is recorded and keeps the entitlement; it closes the task.
	pi, err := repos.BoostPaymentIntent(ctx, h.pool, h.row(b.ID).EntitlementID)
	if err != nil || pi == "" {
		t.Fatalf("payment intent %q %v", pi, err)
	}
	billingWebhook(t, h.billing, "charge.refunded", map[string]any{"id": "ch_" + uuid.NewString(), "payment_intent": pi,
		"amount": 29_900, "amount_refunded": 10_000, "refunded": false})
	r := h.row(b.ID)
	var revoked *time.Time
	if err := h.pool.QueryRow(ctx, `SELECT revoked_at FROM entitlements WHERE id = $1`, r.EntitlementID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	// The rest is still owed: the task stays open with the new amount, and
	// the boost stays in the refund queue.
	var detail string
	if err := h.pool.QueryRow(ctx, `SELECT detail FROM staff_tasks WHERE boost_id = $1 AND kind = 'boost_refund' AND status = 'open'`,
		b.ID).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if r.RefundIssuedAt == nil || r.RefundIssuedCents != 10_000 || revoked != nil || h.openTasks(b.ID, models.TaskBoostRefund) != 1 ||
		!strings.Contains(detail, "USD 199 more") || boostTab(r) != models.BoostTabNeedsRefund {
		t.Fatalf("partial refund: %+v revoked=%v task=%q", r, revoked, detail)
	}
	if list, _ := h.boosts.AdminList(ctx, models.BoostTabNeedsRefund); !containsBoost(list, b.ID) {
		t.Fatal("a partial refund hid the rest from the needs refund tab")
	}
	// The full refund revokes the right through the existing handling.
	billingWebhook(t, h.billing, "charge.refunded", map[string]any{"id": "ch_" + uuid.NewString(), "payment_intent": pi,
		"amount": 29_900, "amount_refunded": 29_900, "refunded": true})
	if err := h.pool.QueryRow(ctx, `SELECT revoked_at FROM entitlements WHERE id = $1`, r.EntitlementID).Scan(&revoked); err != nil || revoked == nil {
		t.Fatalf("full refund didn't revoke: %v", err)
	}
	if r := h.row(b.ID); r.RefundIssuedCents != 29_900 || h.openTasks(b.ID, models.TaskBoostRefund) != 0 || boostTab(r) == models.BoostTabNeedsRefund {
		t.Fatalf("issued = %d, tasks = %d", r.RefundIssuedCents, h.openTasks(b.ID, models.TaskBoostRefund))
	}
}

func TestBoostNeedsRefundWhenIneligibleAtPayment(t *testing.T) {
	h := newBoostHarness(t)
	productID, listingID := h.publicListing("Lateboost")
	res, err := h.billing.Checkout(h.ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &productID})
	if err != nil {
		t.Fatal(err)
	}
	// Between checkout and payment the listing went under offer.
	exec(t, h.pool, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID)
	h.webhookPaid(res.SessionID)

	v, err := h.boosts.Studio(h.ctx, h.seller, productID)
	if err != nil || v.Current != nil || len(v.History) != 1 {
		t.Fatalf("studio = %+v %v", v, err)
	}
	b := h.row(v.History[0].ID)
	if b.Status != models.BoostNeedsRefund || b.RefundCents != 29_900 || b.RefundFlaggedAt == nil || b.PriceCents != 29_900 ||
		h.openTasks(b.ID, models.TaskBoostRefund) != 1 || h.outbox("boost_not_started", b.ID) != 1 || h.outbox("boost_review_ready", b.ID) != 0 {
		t.Fatalf("needs refund = %+v", b)
	}
	var purchase string
	if err := h.pool.QueryRow(h.ctx, `SELECT status FROM billing_purchases WHERE stripe_checkout_session_id = $1`, res.SessionID).Scan(&purchase); err != nil || purchase != "paid" {
		t.Fatalf("the payment is kept: %s %v", purchase, err)
	}
	// An admin can't comp a boost onto a listing that can't take one.
	wantCode(t, errOf(NewEntitlementService(h.pool).WithBoosts(h.boosts).Grant(h.ctx, h.admin, GrantInput{
		UserID: h.seller, ProductKey: h.key, SubjectType: models.SubjectListing, SubjectID: productID,
	})), CodeBoostNotAvailable)
}

func TestBoostPausesUnderOfferAndResumes(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	offers, deals := NewOfferService(h.pool), NewDealService(h.pool)
	productID, listingID := h.publicListing("Offerboost")
	exec(t, h.pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listingID)
	b := h.launched(productID)
	// It started three days ago.
	exec(t, h.pool, `UPDATE boost_campaigns SET starts_at = starts_at - interval '3 days', ends_at = ends_at - interval '3 days' WHERE id = $1`, b.ID)
	endsBefore := *h.row(b.ID).EndsAt

	// An accepted offer puts the listing under offer: the boost pauses.
	ref, err := offers.MakeOffer(ctx, h.buyer, listingID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, h.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseUnderOffer || r.External["desired_status"] != "paused" ||
		h.openTasks(b.ID, models.TaskBoostPause) != 1 || h.outbox("boost_paused", b.ID) != 1 {
		t.Fatalf("paused = %+v", r)
	}
	if cur := h.current(productID); cur.PauseReason != models.BoostPauseUnderOffer {
		t.Fatalf("studio pause reason = %q", cur.PauseReason)
	}
	// Two days pass under offer.
	exec(t, h.pool, `UPDATE boost_campaigns SET paused_at = paused_at - interval '2 days' WHERE id = $1`, b.ID)

	// Walking away puts the listing back: the boost resumes, its end moved out.
	if _, err := deals.WalkAway(ctx, h.buyer, dealID, "Changed my mind."); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostRunning || r.PausedAt != nil || r.PausedSeconds < 2*24*3600 ||
		r.EndsAt.Sub(endsBefore) < 2*24*time.Hour || r.External["desired_status"] != "active" ||
		h.openTasks(b.ID, models.TaskBoostResume) != 1 || h.openTasks(b.ID, models.TaskBoostPause) != 0 || h.outbox("boost_resumed", b.ID) != 1 {
		t.Fatalf("resumed = %+v (ends %v, was %v)", r, r.EndsAt, endsBefore)
	}

	// The listing sells while it runs: completed, unspent media flagged.
	exec(t, h.pool, `UPDATE boost_campaigns SET spend_cents = 5_000 WHERE id = $1`, b.ID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return boostsFollowListing(ctx, tx, listingID, models.ListingSold)
	}); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostCompleted || r.EndReason != boostCauseSold || r.RefundCents != 15_000 || r.ResultsDueAt == nil ||
		h.openTasks(b.ID, models.TaskBoostStop) != 1 || h.openTasks(b.ID, models.TaskBoostResume) != 0 {
		t.Fatalf("sold = %+v", r)
	}

	// The results go out once due, with the "boost again" links; an answer is stored.
	exec(t, h.pool, `UPDATE boost_campaigns SET results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.boosts.sendResults(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.sendResults(ctx, b.ID); err != nil { // idempotent
		t.Fatal(err)
	}
	if h.outbox("boost_ended", b.ID) != 1 {
		t.Fatal("boost_ended not queued once")
	}
	var data string
	if err := h.pool.QueryRow(ctx, `SELECT data::text FROM email_outbox WHERE dedupe_key = $1`, "boost_ended:"+b.ID.String()+":ended").Scan(&data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(data, "@") || !strings.Contains(data, "/api/v1/boosts/survey?token=") {
		t.Fatalf("boost_ended data = %s", data)
	}
	if _, err := h.boosts.AnswerSurvey(ctx, h.boosts.SurveyToken(b.ID, "yes")); err != nil {
		t.Fatal(err)
	}
	if h.row(b.ID).BoostAgain != "yes" {
		t.Fatal("answer not stored")
	}
}

func TestBoostEndsWithTheListing(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	admin := NewAdminService(h.pool)

	// Moderation removes a running boost's listing: cancelled, no refund.
	productID, listingID := h.publicListing("Removedboost")
	b := h.launched(productID)
	if err := admin.RemoveListing(ctx, h.admin, listingID, RemoveListingInput{Reason: "Spam", Force: true}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCancelled || r.EndReason != boostCauseRemoved || r.RefundCents != 0 ||
		r.RefundFlaggedAt != nil || h.openTasks(b.ID, models.TaskBoostStop) != 1 || !h.audited(b.ID, "boost.cancelled", nil) {
		t.Fatalf("removed = %+v", r)
	}

	// Suspension ends one that hadn't run: cancelled, still no refund.
	productID, listingID = h.publicListing("Suspendedboost")
	h.pay(productID)
	b2 := h.current(productID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if err != nil {
			return err
		}
		return removeListingTx(ctx, tx, h.admin, l, RemoveListingInput{Reason: suspensionRemovalReason, Force: true}, true)
	}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b2.ID); r.Status != models.BoostCancelled || r.EndReason != boostCauseSuspended || r.RefundCents != 0 {
		t.Fatalf("suspended = %+v", r)
	}

	// An auction that ends before the boost started: cancelled with a full refund.
	productID, listingID = h.publicListing("Endedboost")
	h.pay(productID)
	b3 := h.current(productID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return boostsFollowListing(ctx, tx, listingID, models.ListingEnded)
	}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b3.ID); r.Status != models.BoostCancelled || r.EndReason != boostCauseUnavailable || r.RefundCents != 29_900 ||
		h.outbox("boost_not_started", b3.ID) != 1 {
		t.Fatalf("ended before start = %+v", r)
	}

	// A boosted product can't be deleted: the boost is a payment record.
	wantCode(t, NewStudioService(h.pool).DeleteProduct(ctx, h.seller, productID), "CONFLICT")
}

func TestBoostAdminActions(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx

	// Reject: full refund, seller told.
	productID, _ := h.publicListing("Rejectboost")
	h.pay(productID)
	b := h.current(productID)
	wantCode(t, h.boosts.Reject(ctx, h.admin, b.ID, ""), "VALIDATION_FAILED")
	if err := h.boosts.Reject(ctx, h.admin, b.ID, "Makes income claims."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostRejected || r.RefundCents != 29_900 || !h.audited(b.ID, "boost.rejected", &h.admin) ||
		h.outbox("boost_not_started", b.ID) != 1 {
		t.Fatalf("rejected = %+v", r)
	}
	wantCode(t, h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)), "CONFLICT")

	// Pause, resume (end moved out), end early (unspent media refunded).
	productID, _ = h.publicListing("Pauseboost")
	b = h.launched(productID)
	wantCode(t, h.boosts.Pause(ctx, h.admin, b.ID, "holiday", "x"), "VALIDATION_FAILED")
	if err := h.boosts.Pause(ctx, h.admin, b.ID, "", "Checking the ad's comments."); err != nil {
		t.Fatal(err)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET paused_at = paused_at - interval '1 day', starts_at = starts_at - interval '2 days',
		ends_at = ends_at - interval '2 days' WHERE id = $1`, b.ID)
	ends := *h.row(b.ID).EndsAt
	if err := h.boosts.Resume(ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostRunning || r.EndsAt.Sub(ends) < 24*time.Hour || !h.audited(b.ID, "boost.paused", &h.admin) ||
		!h.audited(b.ID, "boost.running", &h.admin) {
		t.Fatalf("resumed = %+v", r)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET spend_cents = 12_000 WHERE id = $1`, b.ID)
	if err := h.boosts.EndEarly(ctx, h.admin, b.ID, "Seller asked to stop."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.RefundCents != 8_000 || r.EndReason != boostCauseStaffEnded ||
		!h.audited(b.ID, "boost.completed", &h.admin) {
		t.Fatalf("ended early = %+v", r)
	}

	// Running to the end short of reach: the scheduler completes it, and the
	// shortfall waits for the final figures (the results email).
	productID, _ = h.publicListing("Reachboost")
	b = h.launched(productID)
	exec(t, h.pool, `UPDATE boost_campaigns SET starts_at = now() - interval '8 days', ends_at = now() - interval '1 minute',
		reach = 2_000 WHERE id = $1`, b.ID)
	if err := h.boosts.endDue(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseCompleted || r.RefundCents != 0 ||
		r.RefundFlaggedAt != nil || r.ResultsDueAt == nil || h.openTasks(b.ID, models.TaskBoostRefund) != 0 {
		t.Fatalf("completed short = %+v", r)
	}
	// Late stats still short of the promise: nothing flagged before the results.
	day := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	reach := int64(3_000)
	if err := h.boosts.EnterStats(ctx, h.admin, b.ID, []BoostDayInput{{Day: day, Impressions: 9_000, Reach: 3_000, Clicks: 90, SpendCents: 19_900}}, &reach); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 0 || h.openTasks(b.ID, models.TaskBoostRefund) != 0 {
		t.Fatalf("flagged before the results = %+v", r)
	}
	// The results flag the shortfall from the final figures: 20,000 x 5,000 / 8,000.
	exec(t, h.pool, `UPDATE boost_campaigns SET results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.boosts.sendResults(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 12_500 || r.RefundFlaggedAt == nil || h.openTasks(b.ID, models.TaskBoostRefund) != 1 {
		t.Fatalf("after the results = %+v", r)
	}
	// Figures that arrive after the email never lower what the seller was told.
	reach = 9_000
	if err := h.boosts.EnterStats(ctx, h.admin, b.ID, []BoostDayInput{{Day: day, Impressions: 20_000, Reach: 9_000, Clicks: 200, SpendCents: 19_900}}, &reach); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 12_500 || h.openTasks(b.ID, models.TaskBoostRefund) != 1 {
		t.Fatalf("after late stats = %+v", r)
	}

	// Late stats that meet the promise before the results: no refund at all.
	productID, _ = h.publicListing("Reachmet")
	b = h.launched(productID)
	exec(t, h.pool, `UPDATE boost_campaigns SET starts_at = now() - interval '8 days', ends_at = now() - interval '1 minute',
		reach = 2_000 WHERE id = $1`, b.ID)
	if err := h.boosts.endDue(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.EnterStats(ctx, h.admin, b.ID, []BoostDayInput{{Day: day, Impressions: 20_000, Reach: 9_000, Clicks: 200, SpendCents: 19_900}}, &reach); err != nil {
		t.Fatal(err)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.boosts.sendResults(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 0 || r.RefundFlaggedAt != nil || h.openTasks(b.ID, models.TaskBoostRefund) != 0 {
		t.Fatalf("met the promise = %+v", r)
	}

	// The admin billing report counts them.
	report, err := NewPromotionService(h.pool, slog.New(slog.DiscardHandler)).Report(ctx, 1)
	if err != nil || report.Boosts.Sold < 3 || report.Boosts.FeeRevenueCents < 3*9_900 || report.Boosts.PeriodDays != 1 {
		t.Fatalf("report = %+v %v", report.Boosts, err)
	}
	q, err := NewAdminService(h.pool).Queues(ctx, h.support)
	if err != nil || q.BoostsNeedRefund < 1 {
		t.Fatalf("queues = %+v %v", q, err)
	}
}

func TestBoostCreativeRespectsNDAMask(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Mysteryco")
	exec(t, h.pool, `UPDATE products SET tagline = 'Quiet billing tool', description = 'Detailed secret sauce', tech_stack = '{Elixir}'
		WHERE id = $1`, productID)
	exec(t, h.pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, paying_customers, source)
		VALUES ($1, date_trunc('month', current_date)::date, 214000, 10, 'stripe') ON CONFLICT DO NOTHING`, productID)
	var name string
	if err := h.pool.QueryRow(ctx, `SELECT name FROM products WHERE id = $1`, productID).Scan(&name); err != nil {
		t.Fatal(err)
	}

	cases := [][]string{
		nil, {models.NDASectionIdentity}, {models.NDASectionFinancials}, {models.NDASectionDescription},
		{models.NDASectionTraction}, {models.NDASectionMedia}, {models.NDASectionTech}, models.NDASections,
	}
	for _, hidden := range cases {
		mode := "builtin"
		if hidden == nil {
			mode, hidden = "none", []string{}
		}
		exec(t, h.pool, `UPDATE products SET nda_mode = $2, nda_hidden = $3 WHERE id = $1`, productID, mode, hidden)
		d, err := h.boosts.listings.Detail(ctx, listingID, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := newBoostCreative(d, 1)
		hides := func(s string) bool { return mode != "none" && hasSection(hidden, s) }
		text := strings.Join([]string{c.Copy.Headline, c.Copy.PrimaryText, c.Copy.Description, c.Inputs.Name, c.Inputs.Tagline,
			c.Inputs.MRRText, c.Inputs.Path, c.Inputs.CategoryLabel, c.Inputs.PriceText}, "\n")
		if hides(models.NDASectionIdentity) {
			if strings.Contains(strings.ToLower(text), "mysteryco") || c.Inputs.ShowLogo || !strings.Contains(c.Inputs.Path, "/saas-business-") ||
				c.Copy.Headline != "A SaaS business in Developer tools" {
				t.Errorf("hidden=%v: identity leaked:\n%s", hidden, text)
			}
		} else if c.Copy.Headline != truncateRunes(name, models.BoostHeadlineMax) {
			t.Errorf("hidden=%v: headline = %q", hidden, c.Copy.Headline)
		}
		if hides(models.NDASectionFinancials) {
			if c.Inputs.VerifiedRevenue || c.Inputs.MRRText != "" || strings.Contains(text, "MRR") || strings.Contains(text, "Verified revenue") {
				t.Errorf("hidden=%v: revenue leaked:\n%s", hidden, text)
			}
		} else if !c.Inputs.VerifiedRevenue || c.Inputs.MRRText != "$2,140" {
			t.Errorf("hidden=%v: verified revenue should show: %+v", hidden, c.Inputs)
		}
		for _, never := range []string{"Detailed secret sauce", "Elixir", "@"} {
			if strings.Contains(text, never) {
				t.Errorf("hidden=%v: %q must never be in an ad", hidden, never)
			}
		}
		// The images are drawn only from these inputs (and the logo only when ShowLogo).
		if _, err := renderAdCreative(c.Inputs, nil, models.BoostFormatSquare); err != nil {
			t.Fatal(err)
		}
	}

	// A running boost whose creative showed the name pauses when the NDA hides it.
	exec(t, h.pool, `UPDATE products SET nda_mode = 'none', nda_hidden = '{}' WHERE id = $1`, productID)
	b := h.launched(productID)
	if strings.Join(h.row(b.ID).Creative.Shown, ",") != "identity,financials" {
		t.Fatalf("shown = %v", h.row(b.ID).Creative.Shown)
	}
	// A plain edit keeps the approved snapshot.
	exec(t, h.pool, `UPDATE products SET tagline = 'A new tagline', updated_at = now() + interval '1 second' WHERE id = $1`, productID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostRunning || r.Creative.Version != 1 || r.MaskCheckedAt == nil {
		t.Fatalf("plain edit = %+v", r)
	}
	exec(t, h.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}', updated_at = now() + interval '2 seconds' WHERE id = $1`, productID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseMaskChanged || r.Creative.Version != 2 ||
		strings.Contains(strings.ToLower(r.Creative.Copy.Headline), "mysteryco") || r.SellerApprovedAt != nil || r.StaffApprovedAt != nil ||
		h.openTasks(b.ID, models.TaskBoostPause) != 1 {
		t.Fatalf("mask changed = %+v", r)
	}
	if !h.current(productID).CanApprove {
		t.Fatal("the seller approves the new creative")
	}
	// Both approve the new ad: it resumes, and staff are asked to swap it.
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostRunning || h.openTasks(b.ID, models.TaskBoostResume) != 1 {
		t.Fatalf("after re-approval = %+v", r)
	}
}

func TestFeesBoostPackages(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	body := markdownBodyRE.FindAllStringSubmatch(migrationSQL(t, feesMigration), -1)[0][1]
	var others int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM billing_products WHERE active AND stripe_price_id <> ''
		AND metadata->>'grants' = 'boost'`).Scan(&others); err != nil {
		t.Fatal(err)
	}
	render := func() string {
		t.Helper()
		out, err := svc.render(ctx, body)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ReplaceAll(out, `\{\{`, ""), "{{") {
			t.Fatalf("unfilled placeholder:\n%s", out)
		}
		return out
	}
	if others == 0 && !strings.Contains(render(), noBoostsText) {
		t.Fatal("no boosts on sale should say so")
	}
	id := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	addCatalog(t, pool, "t"+id+"_boost", "Boost two weeks "+id, "one_time", "usd", "", "price_b",
		`{"subject": "listing", "grants": "boost", "duration_days": 14, "media_budget_cents": 42000, "min_reach": 18000}`, 59_900, true)
	addCatalog(t, pool, "t"+id+"_boost_unsynced", "Boost unsynced "+id, "one_time", "usd", "", "",
		`{"subject": "listing", "grants": "boost", "duration_days": 7, "media_budget_cents": 20000, "min_reach": 8000}`, 29_900, true)
	page := render()
	want := fmt.Sprintf("- **Boost two weeks %s:** USD 599 for 14 days, of which USD 420 is ad budget. Minimum reach: 18,000 people.", id)
	if !strings.Contains(page, want) || strings.Contains(page, "Boost unsynced "+id) || strings.Contains(page, noBoostsText) {
		t.Fatalf("fees page boosts:\n%s", page)
	}
	if i := strings.Index(page, "## Other items on sale"); i >= 0 && strings.Contains(page[i:], "Boost two weeks") {
		t.Fatal("a boost is listed under other items too")
	}
}
