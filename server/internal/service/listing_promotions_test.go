package service

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// An admin's promotion puts one listing on the featured strip and waives its
// success fee while it is active; ending it, or letting a dated one run out,
// restores both, and a deal keeps the fee it opened with.
func TestListingPromotionFeaturesAndWaivesFee(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, buyer, admin)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it
	productID, listingID := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	endEarlyAccess(t, pool, listingID)
	earlyProduct, earlyListing := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	_, soldListing := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE entity_id = ANY($1) AND action LIKE 'listing.promotion_%'`,
			[]string{listingID.String(), earlyListing.String(), soldListing.String()})
	})

	var baseFee int
	if err := repos.GetSetting(ctx, pool, "success_fee_bps", &baseFee); err != nil {
		t.Fatal(err)
	}
	if baseFee == 0 {
		t.Skip("the platform success fee is 0, so a waiver can't be told apart")
	}

	adminSvc := NewAdminService(pool)
	if err := adminSvc.SetListingPromotion(ctx, buyer, listingID, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err == nil {
		t.Fatal("a non-admin promoted a listing")
	}
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)

	inStrip := func(id uuid.UUID) bool {
		t.Helper()
		ids, err := repos.FeaturedListingIDs(ctx, pool, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	feeOf := func(product uuid.UUID) int {
		t.Helper()
		cur, err := repos.CurrentListing(ctx, pool, product, false)
		if err != nil {
			t.Fatal(err)
		}
		return cur.FeeBps
	}
	audited := func(action string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1 AND entity_id = $2`,
			action, listingID.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if inStrip(listingID) || feeOf(productID) != baseFee {
		t.Fatalf("before: in strip %v, fee %d; want out, %d", inStrip(listingID), feeOf(productID), baseFee)
	}

	if err := adminSvc.SetListingPromotion(ctx, admin, listingID, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	if !inStrip(listingID) || feeOf(productID) != 0 || audited("listing.promotion_set") != 1 {
		t.Fatalf("until sold: in strip %v, fee %d, audited %d", inStrip(listingID), feeOf(productID), audited("listing.promotion_set"))
	}

	today := time.Now().UTC()
	for _, in := range []SetListingPromotionInput{
		{EndRule: models.PromotionDays, Days: 0},
		{EndRule: models.PromotionDays, Days: 3651},
		{EndRule: models.PromotionDate, EndsOn: today.Format("2006-01-02")},
		{EndRule: models.PromotionDate, EndsOn: "soon"},
		{EndRule: "bogus"},
	} {
		if err := adminSvc.SetListingPromotion(ctx, admin, listingID, in); err == nil {
			t.Fatalf("%+v was accepted", in)
		}
	}

	three := today.AddDate(0, 0, 3)
	if err := adminSvc.SetListingPromotion(ctx, admin, listingID, SetListingPromotionInput{
		EndRule: models.PromotionDate, EndsOn: three.Format("2006-01-02"), Note: "partner",
	}); err != nil {
		t.Fatal(err)
	}
	promo, err := repos.GetListingPromotion(ctx, pool, listingID)
	if err != nil || promo == nil {
		t.Fatalf("promotion = %+v, %v", promo, err)
	}
	want := time.Date(three.Year(), three.Month(), three.Day()+1, 0, 0, 0, 0, time.UTC)
	if promo.EndsAt == nil || !promo.EndsAt.Equal(want) || !promo.Active || promo.Note != "partner" {
		t.Fatalf("promotion = %+v; want ends %v", promo, want)
	}

	// A dated promotion lapses on its own.
	exec(t, pool, `UPDATE listing_promotions SET ends_at = now() - interval '1 minute' WHERE listing_id = $1`, listingID)
	if inStrip(listingID) || feeOf(productID) != baseFee {
		t.Fatalf("expired: in strip %v, fee %d; want out, %d", inStrip(listingID), feeOf(productID), baseFee)
	}

	// Ending one that already ran out is harmless, and setting it again revives it.
	if err := adminSvc.EndListingPromotion(ctx, admin, listingID); err != nil {
		t.Fatal(err)
	}
	if err := adminSvc.SetListingPromotion(ctx, admin, listingID, SetListingPromotionInput{EndRule: models.PromotionUntilRemoved}); err != nil {
		t.Fatal(err)
	}
	if !inStrip(listingID) || feeOf(productID) != 0 {
		t.Fatalf("set again: in strip %v, fee %d", inStrip(listingID), feeOf(productID))
	}

	// A deal opened while it runs keeps fee 0 after the promotion ends.
	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 3_500_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}
	if err := adminSvc.EndListingPromotion(ctx, admin, listingID); err != nil {
		t.Fatal(err)
	}
	if inStrip(listingID) || audited("listing.promotion_ended") != 1 {
		t.Fatalf("ended: in strip %v, audited %d", inStrip(listingID), audited("listing.promotion_ended"))
	}
	if promo, err = repos.GetListingPromotion(ctx, pool, listingID); err != nil || promo.EndReason != "admin" || promo.Active {
		t.Fatalf("ended promotion = %+v, %v", promo, err)
	}
	d, err := NewDealService(pool).Get(ctx, buyer, dealID)
	if err != nil || d.FeeBps != 0 {
		t.Fatalf("deal fee = %v, %v; want 0", d.FeeBps, err)
	}

	// Still in early access: fee already 0, but not on the strip yet.
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, earlyListing)
	if err := adminSvc.SetListingPromotion(ctx, admin, earlyListing, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	if inStrip(earlyListing) || feeOf(earlyProduct) != 0 {
		t.Fatalf("early access: in strip %v, fee %d", inStrip(earlyListing), feeOf(earlyProduct))
	}

	// A sold listing can't be promoted.
	exec(t, pool, `UPDATE listings SET status = 'sold' WHERE id = $1`, soldListing)
	if err := adminSvc.SetListingPromotion(ctx, admin, soldListing, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err == nil {
		t.Fatal("a sold listing was promoted")
	} else if ae := (*apierr.Error)(nil); !errors.As(err, &ae) || ae.Status != 409 {
		t.Fatalf("sold promotion error = %v; want 409", err)
	}
}

// A promotion ends for good when its listing is removed or sold: restoring and
// republishing the listing does not bring the feature or the fee waiver back.
func TestListingPromotionEndsOnRemovalAndSale(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, buyer, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	productID, listingID := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	endEarlyAccess(t, pool, listingID)
	_, soldListing := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	endEarlyAccess(t, pool, soldListing)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE entity_id = ANY($1)`,
			[]string{listingID.String(), soldListing.String()})
	})

	var baseFee int
	if err := repos.GetSetting(ctx, pool, "success_fee_bps", &baseFee); err != nil {
		t.Fatal(err)
	}
	if baseFee == 0 {
		t.Skip("the platform success fee is 0, so a waiver can't be told apart")
	}
	adminSvc := NewAdminService(pool)
	inStrip := func(id uuid.UUID) bool {
		t.Helper()
		ids, err := repos.FeaturedListingIDs(ctx, pool, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}

	// Removal.
	if err := adminSvc.SetListingPromotion(ctx, admin, listingID, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	if err := adminSvc.RemoveListing(ctx, admin, listingID, RemoveListingInput{Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	promo, err := repos.GetListingPromotion(ctx, pool, listingID)
	if err != nil || promo == nil || promo.EndReason != "removed" || promo.EndedAt == nil || promo.Active {
		t.Fatalf("after removal = %+v, %v", promo, err)
	}
	if err := adminSvc.RestoreListing(ctx, admin, listingID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET status = 'published' WHERE id = $1`, listingID)
	endEarlyAccess(t, pool, listingID)
	cur, err := repos.CurrentListing(ctx, pool, productID, false)
	if err != nil {
		t.Fatal(err)
	}
	if inStrip(listingID) || cur.FeeBps != baseFee {
		t.Fatalf("after restore: in strip %v, fee %d; want out, %d", inStrip(listingID), cur.FeeBps, baseFee)
	}

	// Sale.
	if err := adminSvc.SetListingPromotion(ctx, admin, soldListing, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it
	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, buyer, soldListing, MakeOfferInput{AmountCents: 3_500_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}
	var feeBps int
	if err := pool.QueryRow(ctx, `SELECT fee_bps FROM deals WHERE id = $1`, dealID).Scan(&feeBps); err != nil || feeBps != 0 {
		t.Fatalf("deal fee = %d, %v; want 0 from the active promotion", feeBps, err)
	}
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, dealID)
	d, err := repos.GetDeal(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	escrow := NewEscrowService(pool, nil, NewDealService(pool), EscrowOptions{})
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return escrow.markReleased(ctx, tx, d, repos.EscrowTx{})
	}); err != nil {
		t.Fatal(err)
	}
	promo, err = repos.GetListingPromotion(ctx, pool, soldListing)
	if err != nil || promo == nil || promo.EndReason != "sold" || promo.EndedAt == nil || promo.Active {
		t.Fatalf("after sale = %+v, %v", promo, err)
	}
}

// An admin can open a listing in early access to everyone, alone or together
// with a promotion, and only while it is published and still waiting.
func TestAdminEndsEarlyAccess(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, buyer, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	_, early := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	_, early2 := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	_, draft := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	for _, id := range []uuid.UUID{early, early2, draft} {
		exec(t, pool, `UPDATE listings SET public_at = now() + interval '2 days' WHERE id = $1`, id)
	}
	exec(t, pool, `UPDATE listings SET status = 'draft' WHERE id = $1`, draft)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE entity_id = ANY($1) AND action LIKE 'listing.%'`,
			[]string{early.String(), early2.String(), draft.String()})
	})

	svc := NewAdminService(pool)
	d, err := svc.ListingDetail(ctx, admin, early)
	if err != nil {
		t.Fatal(err)
	}
	if d.PublicAt == nil || !d.PublicAt.After(time.Now()) {
		t.Fatalf("publicAt = %v, want a future time", d.PublicAt)
	}
	if err := svc.ShowListingToEveryone(ctx, buyer, early); err == nil {
		t.Fatal("a non-admin ended early access")
	}
	if err := svc.ShowListingToEveryone(ctx, admin, early); err != nil {
		t.Fatal(err)
	}
	var open bool
	if err := pool.QueryRow(ctx, `SELECT public_at <= now() FROM listings WHERE id = $1`, early).Scan(&open); err != nil || !open {
		t.Fatalf("public_at not reached: %v %v", open, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'listing.early_access_ended' AND entity_id = $1`,
		early.String()).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
	for _, id := range []uuid.UUID{early, draft} {
		var ae *apierr.Error
		if err := svc.ShowListingToEveryone(ctx, admin, id); !errors.As(err, &ae) || ae.Status != 409 {
			t.Fatalf("second/draft call: %v, want 409", err)
		}
	}

	if err := svc.SetListingPromotion(ctx, admin, early2, SetListingPromotionInput{EndRule: models.PromotionUntilSold, EndEarlyAccess: true}); err != nil {
		t.Fatal(err)
	}
	ids, err := repos.FeaturedListingIDs(ctx, pool, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range ids {
		found = found || x == early2
	}
	if !found {
		t.Fatal("promoted listing is not in the strip")
	}
	if d, err = svc.ListingDetail(ctx, admin, early2); err != nil || d.Promotion == nil || !d.Promotion.Active {
		t.Fatalf("promotion = %+v, %v", d.Promotion, err)
	}
}

// The seller's Studio card shows an active admin promotion and its end.
func TestStudioShowsAdminFeature(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	productID, listingID := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE entity_id = $1 AND action LIKE 'listing.promotion_%'`, listingID.String())
	})
	promos := NewPromotionService(pool, slog.New(slog.DiscardHandler))
	adminSvc := NewAdminService(pool)

	studio := func() models.StudioPromotion {
		t.Helper()
		out, err := promos.Studio(ctx, seller, productID)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if studio().AdminFeature != nil {
		t.Fatal("adminFeature set before any promotion")
	}
	if err := adminSvc.SetListingPromotion(ctx, admin, listingID, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	if f := studio().AdminFeature; f == nil || f.EndsAt != nil {
		t.Fatalf("until sold: adminFeature = %+v; want set with no end", f)
	}
	if err := adminSvc.EndListingPromotion(ctx, admin, listingID); err != nil {
		t.Fatal(err)
	}
	if studio().AdminFeature != nil {
		t.Fatal("adminFeature still set after the promotion ended")
	}
}

// Relisting an unsold auction ends its promotion: it is not carried over to the
// new listing, which the admin promotes afresh.
func TestRelistEndsThePromotion(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	productID, oldListing := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	endEarlyAccess(t, pool, oldListing)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE entity_id = $1 AND action LIKE 'listing.promotion_%'`, oldListing.String())
	})
	adminSvc := NewAdminService(pool)
	if err := adminSvc.SetListingPromotion(ctx, admin, oldListing, SetListingPromotionInput{EndRule: models.PromotionUntilSold}); err != nil {
		t.Fatal(err)
	}
	// An auction that ended below its minimum price.
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', reserve_price_cents = 6000000, auction_days = 7,
		ends_at = now() - interval '1 hour', status = 'ended' WHERE id = $1`, oldListing)

	studio := NewStudioService(pool)
	if _, err := studio.Relist(ctx, seller, productID); err != nil {
		t.Fatal(err)
	}
	promo, err := repos.GetListingPromotion(ctx, pool, oldListing)
	if err != nil || promo == nil {
		t.Fatalf("promotion = %+v, %v", promo, err)
	}
	if promo.EndReason != "relisted" || promo.Active {
		t.Fatalf("promotion = %+v; want ended as relisted", promo)
	}
	cur, err := repos.CurrentListing(ctx, pool, productID, false)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := repos.FeaturedListingIDs(ctx, pool, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if id == cur.ID || id == oldListing {
			t.Fatalf("listing %v is in the strip after a relist", id)
		}
	}
}
