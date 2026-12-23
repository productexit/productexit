package service

import (
	"testing"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestWithdrawALiveListing(t *testing.T) {
	n := newNegotiation(t, "Withdrawn")
	pool, ctx := n.offers.pool, t.Context()
	endEarlyAccess(t, pool, n.listing)
	if _, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 150_000}); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO listing_promotions (listing_id, created_by, end_rule) VALUES ($1, $2, 'until_sold')`, n.listing, n.seller)
	exec(t, pool, `INSERT INTO social_posts (listing_id, network, status, external_id) VALUES ($1, 'x', 'posted', 'x1')`, n.listing)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM social_posts WHERE listing_id = $1`, n.listing) })

	_, err := n.studio.WithdrawListing(ctx, n.other, n.product)
	wantCode(t, err, "NOT_FOUND")
	p, err := n.studio.WithdrawListing(ctx, n.seller, n.product)
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing == nil || p.Listing.Status != models.ListingDraft || p.Listing.ID != n.listing {
		t.Fatalf("listing = %+v; want the same one as a draft", p.Listing)
	}
	for what, sql := range map[string]string{
		"declined offers":    `SELECT count(*) FROM offers WHERE listing_id = $1 AND status = 'declined'`,
		"ended promotions":   `SELECT count(*) FROM listing_promotions WHERE listing_id = $1 AND end_reason = 'removed'`,
		"posts to take down": `SELECT count(*) FROM social_posts WHERE listing_id = $1 AND delete_requested_at IS NOT NULL`,
	} {
		if got := countRows(t, pool, sql, n.listing); got != 1 {
			t.Errorf("%s = %d; want 1", what, got)
		}
	}
	if outboxCount(t, pool, n.buyer, "offer_declined") != 1 {
		t.Error("the buyer wasn't told their offer is over")
	}
	if blockers, err := repos.DeletionBlockers(ctx, pool, n.seller); err != nil || len(blockers) != 0 {
		t.Errorf("account deletion blocked by %q, %v", blockers, err)
	}
	_, err = n.studio.WithdrawListing(ctx, n.seller, n.product)
	wantCode(t, err, "CONFLICT")
	if p, err = n.studio.Publish(ctx, n.seller, n.product); err != nil || p.Listing.Status != models.ListingPublished {
		t.Fatalf("publish again: %v", err)
	}
}

func TestWithdrawIsRefusedOnceSomeoneIsCommitted(t *testing.T) {
	n := newNegotiation(t, "Committed")
	ctx := t.Context()
	endEarlyAccess(t, n.offers.pool, n.listing)
	ref, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 150_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.offers.Accept(ctx, n.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	_, err = n.studio.WithdrawListing(ctx, n.seller, n.product)
	wantCode(t, err, "CONFLICT")
}

func TestWithdrawAnAuctionOnlyBeforeTheFirstBid(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	studio := NewStudioService(pool)
	p := publishAuction(t, pool, seller, 100_000, 150_000)
	if err := NewAuctionService(pool, nil).PlaceBid(ctx, buyer, p.Listing.ID, 200_000); err != nil {
		t.Fatal(err)
	}
	_, err := studio.WithdrawListing(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	exec(t, pool, `DELETE FROM bids WHERE listing_id = $1`, p.Listing.ID)
	exec(t, pool, `UPDATE listings SET bid_count = 0, current_bid_cents = NULL, high_bidder_id = NULL WHERE id = $1`, p.Listing.ID)
	if p, err = studio.WithdrawListing(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingDraft {
		t.Fatalf("withdraw without bids: %v", err)
	}
}
