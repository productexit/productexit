package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/productexit/productexit/server/internal/repos"
)

// An admin can waive the success fee for one seller: deals opened on their
// listings afterwards record no fee (so escrow carries no broker fee) and the
// agreements say so, and restoring it brings the platform rate back.
func TestSuccessFeeWaiver(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer, admin := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Admin")
	cleanupUsers(t, pool, seller, buyer, admin)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE action = 'billing.success_fee_waiver_set' AND entity_id = $1`, seller.String())
	})
	productID, listingID := insertPricedListing(t, pool, seller, 4_000_000, false, false)
	endEarlyAccess(t, pool, listingID)

	var baseFee int
	if err := repos.GetSetting(ctx, pool, "success_fee_bps", &baseFee); err != nil {
		t.Fatal(err)
	}
	if baseFee == 0 {
		t.Skip("the platform success fee is 0, so a waiver can't be told apart")
	}

	adminSvc := NewAdminService(pool)
	if _, err := adminSvc.SetSuccessFeeWaiver(ctx, buyer, seller, true); err == nil {
		t.Fatal("a non-admin waived a fee")
	}
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)

	// By default the fee applies.
	if cur, err := repos.CurrentListing(ctx, pool, productID, false); err != nil || cur.FeeBps != baseFee {
		t.Fatalf("default listing fee = %d, %v; want %d", cur.FeeBps, err, baseFee)
	}
	detail, err := adminSvc.UserDetail(ctx, admin, seller)
	if err != nil || detail.SuccessFeeWaived || detail.SuccessFeeBps != baseFee {
		t.Fatalf("default detail = %+v, %v", detail, err)
	}

	detail, err = adminSvc.SetSuccessFeeWaiver(ctx, admin, seller, true)
	if err != nil || !detail.SuccessFeeWaived {
		t.Fatalf("waive = %+v, %v", detail, err)
	}
	// Saving the same value again is not audited twice.
	if _, err := adminSvc.SetSuccessFeeWaiver(ctx, admin, seller, true); err != nil {
		t.Fatal(err)
	}
	var audited int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'billing.success_fee_waiver_set' AND entity_id = $1`,
		seller.String()).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audited = %d, %v", audited, err)
	}
	if cur, err := repos.CurrentListing(ctx, pool, productID, false); err != nil || cur.FeeBps != 0 {
		t.Fatalf("waived listing fee = %d, %v", cur.FeeBps, err)
	}

	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 3_500_000})
	if err != nil {
		t.Fatal(err)
	}
	received, err := offers.ReceivedOffers(ctx, seller)
	if err != nil || len(received) != 1 || received[0].FeeBps != 0 {
		t.Fatalf("received = %+v, %v", received, err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}

	// Restoring the fee now does not change the deal already open.
	if _, err := adminSvc.SetSuccessFeeWaiver(ctx, admin, seller, false); err != nil {
		t.Fatal(err)
	}
	d, err := NewDealService(pool).Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if d.FeeBps != 0 || d.FeeCents != 0 {
		t.Fatalf("deal fee = %d bps, %d cents; want none", d.FeeBps, d.FeeCents)
	}
	for _, a := range d.Agreements {
		if a.Kind != "asset_purchase" {
			continue
		}
		if !strings.Contains(a.Body, "Product Exit has waived its success fee on this sale.") ||
			strings.Contains(a.Body, "The Seller pays Product Exit's success fee") {
			t.Fatalf("asset purchase agreement does not say the fee is waived")
		}
	}
	if cur, err := repos.CurrentListing(ctx, pool, productID, false); err != nil || cur.FeeBps != baseFee {
		t.Fatalf("restored listing fee = %d, %v; want %d", cur.FeeBps, err, baseFee)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		l, err := repos.LockListing(ctx, tx, listingID)
		if err == nil && l.PlanFeeBps != nil {
			t.Errorf("restored listing still carries a fee override %d", *l.PlanFeeBps)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
