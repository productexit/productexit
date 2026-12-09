package service

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/metaads/metaadstest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// Tests for the fixes from the epic 32 code review.

// scheduledPastStart puts a boost in the state the scheduler hasn't caught up
// with yet: scheduled by hand, its start an hour ago.
func (h *boostHarness) scheduledPastStart(id uuid.UUID) {
	h.t.Helper()
	exec(h.t, h.pool, `UPDATE boost_campaigns SET status = 'scheduled', starts_at = now() - interval '1 hour',
		ends_at = now() + interval '6 days', seller_approved_at = now(), staff_approved_at = now(), fulfilment = 'manual',
		external = '{"meta_campaign_id": "120210000000009", "desired_status": "active"}' WHERE id = $1`, id)
}

// openDealOn opens a deal on a listing, as an accepted offer does, without
// the hooks (the boost stays as the test left it).
func (h *boostHarness) openDealOn(listingID uuid.UUID) models.Deal {
	h.t.Helper()
	var offerID uuid.UUID
	if err := h.pool.QueryRow(h.ctx, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, 4000000, 'USD', 'accepted') RETURNING id`, listingID, h.buyer).Scan(&offerID); err != nil {
		h.t.Fatal(err)
	}
	dealID, err := repos.CreateDeal(h.ctx, h.pool, repos.NewDeal{
		ListingID: listingID, OfferID: &offerID, BuyerID: h.buyer, SellerID: h.seller,
		AmountCents: 4_000_000, AskingPriceCents: 4_000_000, Currency: "USD", FeeBps: 500, InspectionDays: 7,
	}, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	exec(h.t, h.pool, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID)
	exec(h.t, h.pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, dealID)
	d, err := repos.GetDeal(h.ctx, h.pool, dealID)
	if err != nil {
		h.t.Fatal(err)
	}
	return d
}

// A boost hook runs inside the sale, the auction close and staff's End early:
// a scheduled boost whose start passed (the scheduler hadn't flipped it yet)
// must end with them, never block them.
func TestBoostEndingHooksNeverBlockTheSale(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx

	// The sale (markReleased).
	productID, listingID := h.publicListing("Soldscheduled")
	h.pay(productID)
	b := h.current(productID)
	h.scheduledPastStart(b.ID)
	d := h.openDealOn(listingID)
	escrow := NewEscrowService(h.pool, nil, NewDealService(h.pool), EscrowOptions{})
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return escrow.markReleased(ctx, tx, d, repos.EscrowTx{})
	}); err != nil {
		t.Fatalf("the sale was blocked: %v", err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseSold || r.RefundCents != 20_000 ||
		r.ResultsDueAt == nil || h.openTasks(b.ID, models.TaskBoostStop) != 1 {
		t.Fatalf("after the sale = %+v", r)
	}

	// The auction close (closeAuction).
	p := publishAuction(t, h.pool, h.seller, 100_000, 500_000)
	h.pay(p.ID)
	b = h.current(p.ID)
	h.scheduledPastStart(b.ID)
	exec(t, h.pool, `UPDATE listings SET ends_at = now() - interval '1 minute' WHERE id = $1`, p.Listing.ID)
	if closeOwnAuction(t, h.pool, p.Listing.ID) != 1 {
		t.Fatal("auction not closed")
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseListingEnded {
		t.Fatalf("after the auction = %+v", r)
	}

	// Staff end it early.
	productID, _ = h.publicListing("Endscheduled")
	h.pay(productID)
	b = h.current(productID)
	h.scheduledPastStart(b.ID)
	if err := h.boosts.EndEarly(ctx, h.admin, b.ID, "Seller asked."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseStaffEnded {
		t.Fatalf("after End early = %+v", r)
	}
}

// A refund is never more than was paid: a 100% coupon pays 0, a discount less.
func TestBoostRefundsCappedAtWhatWasPaid(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	pay := func(productID uuid.UUID, amount int64) repos.BoostRow {
		t.Helper()
		res, err := h.billing.Checkout(ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &productID})
		if err != nil {
			t.Fatal(err)
		}
		billingWebhook(t, h.billing, "checkout.session.completed", map[string]any{
			"id": res.SessionID, "status": "complete", "payment_status": "paid", "payment_intent": "pi_" + res.SessionID,
			"amount_total": amount, "currency": "usd",
		})
		return h.row(h.current(productID).ID)
	}

	productID, _ := h.publicListing("Couponboost")
	if b := pay(productID, 0); b.PriceCents != 0 {
		t.Fatalf("a 100%% coupon recorded price %d", b.PriceCents)
	}
	b := h.current(productID)
	if _, err := h.boosts.Cancel(ctx, h.seller, productID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 0 || r.RefundFlaggedAt != nil || h.openTasks(b.ID, models.TaskBoostRefund) != 0 {
		t.Fatalf("free boost flagged a refund: %+v", r)
	}

	productID, _ = h.publicListing("Discountboost")
	if b := pay(productID, 14_950); b.PriceCents != 14_950 {
		t.Fatalf("discounted price = %d", b.PriceCents)
	}
	b = h.current(productID)
	if _, err := h.boosts.Cancel(ctx, h.seller, productID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != 14_950 || h.openTasks(b.ID, models.TaskBoostRefund) != 1 {
		t.Fatalf("discounted refund = %+v", r)
	}

	// A staff comp (price 0) that sold early refunds no unspent media.
	productID, listingID := h.publicListing("Compboost")
	ents := NewEntitlementService(h.pool).WithBoosts(h.boosts)
	if _, err := ents.Grant(ctx, h.admin, GrantInput{UserID: h.seller, ProductKey: h.key, SubjectType: models.SubjectListing, SubjectID: productID}); err != nil {
		t.Fatal(err)
	}
	b = h.current(productID)
	h.scheduledPastStart(b.ID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return boostsFollowListing(ctx, tx, listingID, models.ListingSold)
	}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.RefundCents != 0 || r.RefundFlaggedAt != nil {
		t.Fatalf("comped boost refund = %+v", r)
	}

	// A boost is granted on a listing, never on a user.
	wantCode(t, errOf(ents.Grant(ctx, h.admin, GrantInput{UserID: h.seller, ProductKey: h.key, SubjectType: models.SubjectUser})),
		"VALIDATION_FAILED")
}

// Staff reject only before a boost runs; a scheduled one has a campaign to stop.
func TestBoostRejectOnlyBeforeItRuns(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, _ := h.publicListing("Rejectrunning")
	b := h.launched(productID)
	wantCode(t, h.boosts.Reject(ctx, h.admin, b.ID, "Too late."), "CONFLICT")
	if r := h.row(b.ID); r.Status != models.BoostRunning || r.RefundFlaggedAt != nil {
		t.Fatalf("a running boost was rejected: %+v", r)
	}

	productID, _ = h.publicListing("Rejectscheduled")
	h.pay(productID)
	b = h.current(productID)
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(48 * time.Hour)
	if err := h.boosts.MarkLaunched(ctx, h.admin, b.ID, &start, "120210000000002"); err != nil {
		t.Fatal(err)
	}
	// Paused before it ever started (under offer, say): still rejectable, with a full refund.
	if err := h.boosts.Pause(ctx, h.admin, b.ID, "", "Checking."); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.Reject(ctx, h.admin, b.ID, "Not allowed."); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostRejected || r.RefundCents != 29_900 || h.openTasks(b.ID, models.TaskBoostStop) != 1 {
		t.Fatalf("rejected before start = %+v", r)
	}
}

// Account deletion keeps a draft listing (and its product) that a boost refers to.
func TestBoostDeleteDraftsKeepsBoostedListings(t *testing.T) {
	h := newBoostHarness(t)
	productID, listingID := h.publicListing("Draftboost")
	h.pay(productID)
	if _, err := h.boosts.Cancel(h.ctx, h.seller, productID); err != nil {
		t.Fatal(err)
	}
	// Removed and restored: a draft again.
	exec(t, h.pool, `UPDATE listings SET status = 'draft' WHERE id = $1`, listingID)
	if err := pgx.BeginFunc(h.ctx, h.pool, func(tx pgx.Tx) error {
		if _, err := repos.DraftImageFiles(h.ctx, tx, h.seller); err != nil {
			return err
		}
		return repos.DeleteDrafts(h.ctx, tx, h.seller)
	}); err != nil {
		t.Fatalf("DeleteDrafts: %v", err)
	}
	var listings, products int
	if err := h.pool.QueryRow(h.ctx, `SELECT (SELECT count(*) FROM listings WHERE id = $1), (SELECT count(*) FROM products WHERE id = $2)`,
		listingID, productID).Scan(&listings, &products); err != nil || listings != 1 || products != 1 {
		t.Fatalf("listings %d products %d %v", listings, products, err)
	}
}

// A boost paused under offer ends when the deal ends without relisting
// (Escrow.com refunded the buyer), or after 14 days with the listing still off sale.
func TestBoostUnderOfferDoesNotWaitForever(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Refundedboost")
	b := h.launched(productID)
	d := h.openDealOn(listingID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return boostsFollowListing(ctx, tx, listingID, models.ListingUnderOffer)
	}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPaused {
		t.Fatalf("not paused = %+v", r)
	}
	escrow := NewEscrowService(h.pool, nil, NewDealService(h.pool), EscrowOptions{})
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return escrow.markRefunded(ctx, tx, d, repos.EscrowTx{})
	}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseListingEnded || r.RefundCents != 20_000 {
		t.Fatalf("after the escrow refund = %+v", r)
	}

	// A stalled deal: 14 days paused under offer, then it ends.
	productID, listingID = h.publicListing("Stalledboost")
	b = h.launched(productID)
	exec(t, h.pool, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID)
	if err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		return boostsFollowListing(ctx, tx, listingID, models.ListingUnderOffer)
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET paused_at = now() - interval '13 days' WHERE id = $1`, b.ID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPaused {
		t.Fatalf("ended before 14 days = %+v", r)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET paused_at = now() - interval '15 days' WHERE id = $1`, b.ID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCompleted || r.EndReason != boostCauseListingEnded || h.openTasks(b.ID, models.TaskBoostStop) != 1 {
		t.Fatalf("after 14 days = %+v", r)
	}
}

// An approval names the creative version it approves.
func TestBoostApprovalBindsToCreativeVersion(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, _ := h.publicListing("Versionboost")
	h.pay(productID)
	b := h.current(productID)
	seen := b.Creative.Version
	if err := h.boosts.StaffEditCopy(ctx, h.admin, b.ID, "A billing tool", "Bills customers on time."); err != nil {
		t.Fatal(err)
	}
	if v := h.cv(b.ID); v != seen+1 {
		t.Fatalf("an edit didn't make a new version: %d", v)
	}
	// The seller approves what they saw, which is no longer the ad.
	wantCode(t, errOf(h.boosts.Approve(ctx, h.seller, productID, seen)), "CONFLICT")
	if r := h.row(b.ID); r.SellerApprovedAt != nil {
		t.Fatal("a stale approval counted")
	}
	if _, err := h.boosts.Approve(ctx, h.seller, productID, seen+1); err != nil {
		t.Fatal(err)
	}
	wantCode(t, h.boosts.StaffApprove(ctx, h.admin, b.ID, seen), "CONFLICT")
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, seen+1); err != nil {
		t.Fatal(err)
	}
	if !h.audited(b.ID, "boost.approved", &h.admin) {
		t.Fatal("not approved")
	}
}

// Seller edits can't claim revenue the listing can't, or name a hidden
// product; staff edits that do are flagged on the admin page.
func TestBoostSellerCopyClaims(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Claimco")
	exec(t, h.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity,financials}' WHERE id = $1`, productID)
	h.pay(productID)
	b := h.current(productID)
	if b.Creative.Inputs.VerifiedRevenue || len(b.Creative.Shown) != 0 {
		t.Fatalf("creative = %+v", b.Creative)
	}
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.seller, productID, "Claimco for sale", "A billing tool")), "VALIDATION_FAILED")
	wantCode(t, errOf(h.boosts.EditCopy(ctx, h.seller, productID, "A billing tool", "Makes $5k MRR")), "VALIDATION_FAILED")
	if _, err := h.boosts.EditCopy(ctx, h.seller, productID, "A billing tool", "Bills customers. "+b.Creative.Inputs.PriceText); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffEditCopy(ctx, h.admin, b.ID, "Claimco, for sale", "Profitable billing tool"); err != nil {
		t.Fatal(err)
	}
	d, err := h.boosts.AdminDetail(ctx, h.admin, b.ID)
	if err != nil || len(d.CopyWarnings) != 2 {
		t.Fatalf("warnings = %v %v", d.CopyWarnings, err)
	}
	_ = listingID
}

// A disconnected revenue source doesn't touch the product's updated_at; the
// mask check still finds a creative that claims verified revenue.
func TestBoostMaskRecheckAfterRevenueDisconnect(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Disconnectco")
	exec(t, h.pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, paying_customers, source)
		VALUES ($1, date_trunc('month', current_date)::date, 214000, 10, 'stripe') ON CONFLICT DO NOTHING`, productID)
	b := h.launched(productID)
	r := h.row(b.ID)
	if !r.Creative.Inputs.VerifiedRevenue || r.Creative.Inputs.MRRText == "" {
		t.Fatalf("creative = %+v", r.Creative.Inputs)
	}
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	if h.row(b.ID).Status != models.BoostRunning {
		t.Fatal("paused with nothing changed")
	}
	// The connector is disconnected: the verification is withdrawn, and the
	// product row is not touched.
	exec(t, h.pool, `UPDATE product_verifications SET status = 'failed' WHERE product_id = $1 AND kind = 'revenue'`, productID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseMaskChanged || r.Creative.Inputs.MRRText != "" ||
		h.openTasks(b.ID, models.TaskBoostReview) != 1 {
		t.Fatalf("after the disconnect = %+v", r)
	}
	// Staff see it in the review tab and the queue count.
	if list, _ := h.boosts.AdminList(ctx, models.BoostTabToReview); !containsBoost(list, b.ID) {
		t.Fatal("not in the review tab")
	}
	if list, _ := h.boosts.AdminList(ctx, models.BoostTabRunning); containsBoost(list, b.ID) {
		t.Fatal("still in the running tab")
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	if h.openTasks(b.ID, models.TaskBoostReview) != 0 {
		t.Fatal("review task not closed by staff's approval")
	}
}

// A mask change while staff paused a boost keeps the staff pause: both
// approve the new ad, and staff still Resume.
func TestBoostStaffPauseSurvivesMaskChange(t *testing.T) {
	h := newBoostHarness(t)
	ctx := h.ctx
	productID, listingID := h.publicListing("Staffpaused")
	b := h.launched(productID)
	if err := h.boosts.Pause(ctx, h.admin, b.ID, "", "Comments to check."); err != nil {
		t.Fatal(err)
	}
	exec(t, h.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}', updated_at = now() + interval '1 second' WHERE id = $1`, productID)
	if err := h.boosts.tick(ctx, []uuid.UUID{listingID}); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseStaff || r.Creative.Version != 2 || r.SellerApprovedAt != nil {
		t.Fatalf("after the mask change = %+v", r)
	}
	if !h.current(productID).CanApprove {
		t.Fatal("the seller approves the new ad")
	}
	if _, err := h.boosts.Approve(ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseStaff {
		t.Fatalf("approval resumed a staff pause: %+v", r)
	}
	if err := h.boosts.Resume(ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostRunning {
		t.Fatalf("after Resume = %+v", r)
	}
}

// Revoking a boost's entitlement cancels the boost.
func TestBoostEntitlementRevokeCancels(t *testing.T) {
	h := newBoostHarness(t)
	productID, _ := h.publicListing("Revokeboost")
	b := h.launched(productID)
	if _, err := NewEntitlementService(h.pool).WithBoosts(h.boosts).Revoke(h.ctx, h.admin, h.row(b.ID).EntitlementID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostCancelled || r.EndReason != boostCauseRevoked || extString(r, extDesired) != "stopped" ||
		h.openTasks(b.ID, models.TaskBoostStop) != 1 || r.RefundFlaggedAt != nil {
		t.Fatalf("after revoke = %+v", r)
	}
}

// A boost paid for a product deleted after checkout gets a refund task about the seller.
func TestBoostPaidForDeletedProduct(t *testing.T) {
	h := newBoostHarness(t)
	productID, _ := h.publicListing("Deletedboost")
	res, err := h.billing.Checkout(h.ctx, h.seller, CheckoutInput{ProductKey: h.key, ProductID: &productID})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewStudioService(h.pool).DeleteProduct(h.ctx, h.seller, productID); err != nil {
		t.Fatal(err)
	}
	h.webhookPaid(res.SessionID)
	tasks, err := repos.StaffTasks(h.ctx, h.pool)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, task := range tasks {
		if task.Kind == models.TaskBoostRefund && task.ListingID == nil && task.SellerID == h.seller &&
			strings.Contains(task.Detail, "deleted") && strings.Contains(task.Detail, "pi_"+res.SessionID) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no refund task for the orphaned payment: %+v", tasks)
	}
}

// The ad draws the logo as it was when the snapshot was taken.
func TestBoostLogoIsSnapshotted(t *testing.T) {
	h := newBoostHarness(t)
	productID, _ := h.publicListing("Logoboost")
	putLogo := func(c color.Color) {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for x := range 64 {
			for y := range 64 {
				img.Set(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := h.boosts.images.PutImage(h.ctx, storage.PrefixLogos, logoBase(productID)+".png", buf.Bytes(), "image/png"); err != nil {
			t.Fatal(err)
		}
		exec(t, h.pool, `UPDATE products SET logo_file = $2 WHERE id = $1`, productID, logoBase(productID)+".png")
	}
	putLogo(color.RGBA{R: 255, A: 255})
	h.pay(productID)
	b := h.row(h.current(productID).ID)
	if !b.Creative.Inputs.ShowLogo || !strings.HasPrefix(b.Creative.LogoKey, "ads/"+b.ID.String()+"/logo-") {
		t.Fatalf("logo not snapshotted: %+v", b.Creative)
	}
	before, err := h.boosts.drawCreative(h.ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	putLogo(color.RGBA{B: 255, A: 255}) // the seller changes the logo after approval
	after, err := h.boosts.drawCreative(h.ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before[models.BoostFormatSquare], after[models.BoostFormatSquare]) {
		t.Fatal("a new logo reached the approved ad")
	}
}

// Meta disapproving an ad that already delivered ends it like an early end:
// unspent media back and the results email, not "didn't start".
func TestBoostMetaRejectionAfterItRan(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Metaranreject")
	f := h.fake
	ad, campaign := extString(b, extAd), extString(b, extCampaign)
	day := time.Now().UTC().Format("2006-01-02")
	f.SetEffective(ad, "ACTIVE")
	f.SetDaily(campaign, []metaadstest.Insight{{Day: day, Impressions: "4000", Reach: "3000", Clicks: "40", Spend: "50.00"}},
		metaadstest.Insight{Impressions: "4000", Reach: "3000", Clicks: "40", Spend: "50.00"})
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if h.row(b.ID).Status != models.BoostRunning {
		t.Fatal("not running")
	}
	f.SetEffective(ad, "DISAPPROVED")
	f.Feedback[ad] = map[string]any{"global": map[string]string{"Financial claims": "Ads can't make income claims."}}
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostRejected || r.EndReason != boostCausePlatformRejected || r.RefundCents != 15_000 ||
		r.ResultsDueAt == nil || h.outbox("boost_not_started", b.ID) != 0 || h.openTasks(b.ID, models.TaskBoostMetaRejected) != 0 ||
		h.openTasks(b.ID, models.TaskBoostRefund) != 1 || metaRetryable(r) {
		t.Fatalf("rejected after it ran = %+v", r)
	}
	// The results go out once the figures are final, with the refund line.
	exec(t, h.pool, `UPDATE boost_campaigns SET stats_frozen_at = now(), results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.boosts.sendResults(h.ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	var data string
	if err := h.pool.QueryRow(h.ctx, `SELECT data::text FROM email_outbox WHERE dedupe_key = $1`, "boost_ended:"+b.ID.String()+":ended").Scan(&data); err != nil ||
		!strings.Contains(data, "unspent ad budget") {
		t.Fatalf("results email = %s %v", data, err)
	}
}

// A seller cancelling a launched boost before Meta reported any delivery gets
// the unspent media at once, and the rest once the final figures show the ad
// spent nothing.
func TestBoostCancelBeforeFirstSyncUsesFinalSpend(t *testing.T) {
	h := newMetaHarness(t)
	productID, _, b := h.launched("Metaearlycancel")
	if _, err := h.boosts.Cancel(h.ctx, h.seller, productID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostCancelled || r.RefundCents != r.MediaBudgetCents || r.ResultsDueAt == nil {
		t.Fatalf("cancelled = %+v", r)
	}
	// The reconcile stops it, the syncer keeps reading it until the freeze.
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil || h.fake.Get(extString(r, extCampaign)).Status != "PAUSED" {
		t.Fatalf("stop: %v", err)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET ended_at = now() - interval '73 hours' WHERE id = $1`, b.ID)
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if h.row(b.ID).StatsFrozenAt == nil {
		t.Fatal("not frozen")
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.boosts.sendResults(h.ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	var detail string
	if err := h.pool.QueryRow(h.ctx, `SELECT detail FROM staff_tasks WHERE boost_id = $1 AND kind = 'boost_refund' AND status = 'open'`,
		b.ID).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.RefundCents != r.PriceCents || !strings.Contains(detail, "USD 299") || h.outbox("boost_ended", b.ID) != 0 {
		t.Fatalf("after the final figures = %+v (%q)", r, detail)
	}
}

// The listing going under offer while a launch talks to Meta: the boost
// pauses (under offer) instead of being scheduled, and Meta is paused.
func TestBoostLaunchFindsListingUnderOffer(t *testing.T) {
	h := newMetaHarness(t)
	_, listingID, id := h.approvedBoost("Metaraceoffer")
	once := false
	h.fake.Before = func(op string) {
		if op == "update" && !once {
			once = true
			if _, err := h.pool.Exec(h.ctx, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID); err != nil {
				t.Error(err)
			}
		}
	}
	if err := h.launch(id); err != nil {
		t.Fatal(err)
	}
	h.fake.Before = nil
	r := h.row(id)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseUnderOffer || extString(r, extDesired) != "paused" {
		t.Fatalf("after the launch = %+v", r)
	}
	if err := h.boosts.launchTick(h.ctx, &id); err != nil {
		t.Fatal(err)
	}
	if c := h.fake.Get(extString(h.row(id), extCampaign)); c.Status != "PAUSED" {
		t.Fatalf("campaign = %s", c.Status)
	}
}

// A mask change while a launch is in flight sends the boost back to review;
// the campaign Meta now has active is paused, never left unmanaged.
func TestBoostMaskChangeDuringLaunch(t *testing.T) {
	h := newMetaHarness(t)
	productID, listingID, id := h.approvedBoost("Metaracemask")
	once := false
	h.fake.Before = func(op string) {
		if op == "update" && !once {
			once = true
			if _, err := h.pool.Exec(h.ctx, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}',
				updated_at = now() + interval '1 second' WHERE id = $1`, productID); err != nil {
				t.Error(err)
			}
			// The scheduler's mask check runs while the launcher talks to Meta.
			if err := h.boosts.checkMask(h.ctx, id); err != nil {
				t.Error(err)
			}
		}
	}
	// The launch tick ends with the reconcile, which pauses what Meta has active.
	if err := h.launch(id); err != nil {
		t.Fatal(err)
	}
	h.fake.Before = nil
	r := h.row(id)
	if r.Status != models.BoostPendingApproval || r.Creative.Version != 2 || extString(r, extApplied) != "paused" ||
		extString(r, extDesired) != "paused" {
		t.Fatalf("after the launch = %s %v", r.Status, r.External)
	}
	if c := h.fake.Get(extString(r, extCampaign)); c.Status != "PAUSED" {
		t.Fatalf("campaign = %s", c.Status)
	}
	_ = listingID
}

// The spend guard counts a budget another launcher reserved, and a worker
// whose lease was taken over stops saving.
func TestBoostSpendGuardReservationAndLease(t *testing.T) {
	h := newMetaHarness(t)
	_, _, first := h.approvedBoost("Metareserve one")
	_, _, second := h.approvedBoost("Metareserve two")
	setSetting(t, h.pool, "boost_max_open_budget_cents", `30000`) // room for one 200.00 budget
	// Another instance is launching the first boost: it holds the lease and the reservation.
	exec(t, h.pool, `UPDATE boost_campaigns SET fulfilment = 'meta_api', meta_lease_until = now() + interval '5 minutes',
		external = external || '{"meta_budget_reserved": true}' WHERE id = $1`, first)
	if err := h.launch(second); err != nil {
		t.Fatal(err)
	}
	if r := h.row(second); r.Status != models.BoostApproved || !strings.Contains(r.MetaError, "spend guard") {
		t.Fatalf("second = %s %q", r.Status, r.MetaError)
	}
	// Its lease lapses: the reservation stops counting.
	exec(t, h.pool, `UPDATE boost_campaigns SET meta_lease_until = now() - interval '1 second' WHERE id = $1`, first)
	exec(t, h.pool, `UPDATE boost_campaigns SET meta_lease_until = now() + interval '5 minutes', status = 'cancelled' WHERE id = $1`, first)
	if err := h.launch(second); err != nil {
		t.Fatal(err)
	}
	if r := h.row(second); r.Status != models.BoostScheduled {
		t.Fatalf("second after = %s %q", r.Status, r.MetaError)
	}

	// A worker whose lease another took over can't save.
	b := h.row(second)
	stale := time.Now().Add(-time.Hour)
	b.MetaLeaseUntil = &stale
	if err := h.boosts.saveExternal(h.ctx, &b, map[string]any{"x": 1}); !errors.Is(err, repos.ErrLeaseLost) {
		t.Fatalf("save with a lost lease: %v", err)
	}
}
