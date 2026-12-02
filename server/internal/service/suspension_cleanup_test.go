package service

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

type auctionState struct {
	status     string
	bidCount   int
	current    *int64
	highBidder *uuid.UUID
	voided     int
}

func readAuction(t *testing.T, pool *pgxpool.Pool, listingID uuid.UUID) auctionState {
	t.Helper()
	var a auctionState
	if err := pool.QueryRow(context.Background(), `
		SELECT status, bid_count, current_bid_cents, high_bidder_id,
		       (SELECT count(*)::int FROM bids WHERE listing_id = $1 AND voided_at IS NOT NULL)
		FROM listings WHERE id = $1`, listingID).Scan(&a.status, &a.bidCount, &a.current, &a.highBidder, &a.voided); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRemoveLiveAuctionVoidsBids(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	auctions, admin := NewAuctionService(pool, slog.New(slog.DiscardHandler)), NewAdminService(pool)
	seller, alice, bob := newUser(t, pool, "Seller"), newUser(t, pool, "Alice"), newUser(t, pool, "Bob")
	cleanupUsers(t, pool, seller, alice, bob)
	adminID := newStaff(t, pool, models.RoleAdmin)

	p := publishAuction(t, pool, seller, 100_000, 500_000)
	listingID := p.Listing.ID
	for _, b := range []struct {
		who   uuid.UUID
		cents int64
	}{{alice, 100_000}, {bob, 110_000}, {alice, 120_000}} {
		if err := auctions.PlaceBid(ctx, b.who, listingID, b.cents); err != nil {
			t.Fatal(err)
		}
	}

	if err := admin.RemoveListing(ctx, adminID, listingID, RemoveListingInput{Reason: "Fraudulent listing"}); err != nil {
		t.Fatal(err)
	}
	a := readAuction(t, pool, listingID)
	if a.status != models.ListingRemoved || a.bidCount != 0 || a.current != nil || a.highBidder != nil || a.voided != 3 {
		t.Fatalf("after removal: %+v", a)
	}
	// Each bidder is told once, with their own highest bid.
	for _, who := range []uuid.UUID{alice, bob} {
		if rows := outboxRows(t, pool, who, "auction_cancelled"); len(rows) != 1 {
			t.Fatalf("auction_cancelled emails for %s = %v", who, rows)
		}
	}
	var yourBid string
	_ = pool.QueryRow(ctx, `SELECT data->>'YourBid' FROM email_outbox WHERE user_id = $1 AND template_key = 'auction_cancelled'`, alice).Scan(&yourBid)
	if yourBid != "$1,200" {
		t.Fatalf("alice's bid in the email = %q", yourBid)
	}
	if top, err := repos.TopBid(ctx, pool, listingID); err == nil {
		t.Fatalf("a voided bid still counts: %+v", top)
	}
	var voidedFor int
	_ = pool.QueryRow(ctx, `SELECT (data->>'voidedBidders')::int FROM audit_log WHERE action = 'listing.removed' AND entity_id = $1`,
		listingID.String()).Scan(&voidedFor)
	if voidedFor != 2 {
		t.Fatalf("audit voidedBidders = %d", voidedFor)
	}

	// Restored, it is a draft with a clean slate: no stale bids carry over.
	if err := admin.RestoreListing(ctx, adminID, listingID); err != nil {
		t.Fatal(err)
	}
	if bids, err := repos.ListingBids(ctx, pool, listingID, 20); err != nil || len(bids) != 0 {
		t.Fatalf("bids after restore = %v %v", bids, err)
	}
}

func TestSuspendTakesAccountOutOfTheMarket(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, offers, admin := NewStudioService(pool), NewOfferService(pool), NewAdminService(pool)
	auctions := NewAuctionService(pool, slog.New(slog.DiscardHandler))

	suspect, buyer, other, carol := newUser(t, pool, "Suspect"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other Seller"), newUser(t, pool, "Carol")
	cleanupUsers(t, pool, suspect, buyer, other, carol)
	adminID := newStaff(t, pool, models.RoleAdmin)
	// Offers of $10,000 or more need a verified identity.
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = ANY($1)`, []uuid.UUID{suspect, buyer})

	// The suspect's live listing with a pending offer.
	live, err := studio.Publish(ctx, suspect, readyDraft(t, pool, suspect, "Suspect Live").ID)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := offers.MakeOffer(ctx, buyer, live.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	// The suspect's listing whose deal is past signing: money may be at Escrow.com.
	funded, err := studio.Publish(ctx, suspect, readyDraft(t, pool, suspect, "Suspect Funded").ID)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := offers.MakeOffer(ctx, buyer, funded.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	fundedDeal, err := offers.Accept(ctx, suspect, ref.ID, AcceptOfferInput{Signing: esigned("Suspect")})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE deals SET status = 'awaiting_funding' WHERE id = $1`, fundedDeal)
	// The suspect's listing whose deal is still being signed.
	early, err := studio.Publish(ctx, suspect, readyDraft(t, pool, suspect, "Suspect Early").ID)
	if err != nil {
		t.Fatal(err)
	}
	ref, err = offers.MakeOffer(ctx, buyer, early.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	earlyDeal, err := offers.Accept(ctx, suspect, ref.ID, AcceptOfferInput{Signing: esigned("Suspect")})
	if err != nil {
		t.Fatal(err)
	}
	// As a buyer: an offer on someone else's listing, and the lead on an auction.
	theirs, err := studio.Publish(ctx, other, readyDraft(t, pool, other, "Other Listing").ID)
	if err != nil {
		t.Fatal(err)
	}
	asBuyer, err := offers.MakeOffer(ctx, suspect, theirs.Listing.ID, MakeOfferInput{AmountCents: 3_000_000})
	if err != nil {
		t.Fatal(err)
	}
	auction := publishAuction(t, pool, other, 100_000, 500_000)
	for _, b := range []struct {
		who   uuid.UUID
		cents int64
	}{{suspect, 100_000}, {carol, 110_000}, {suspect, 120_000}} {
		if err := auctions.PlaceBid(ctx, b.who, auction.Listing.ID, b.cents); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := admin.Suspend(ctx, adminID, suspect, "Fraud."); err != nil {
		t.Fatal(err)
	}

	status := func(table string, id uuid.UUID) string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status FROM `+table+` WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := status("listings", live.Listing.ID); s != models.ListingRemoved {
		t.Fatalf("live listing = %s", s)
	}
	if s := status("offers", pending.ID); s != models.OfferDeclined {
		t.Fatalf("offer on the suspect's listing = %s", s)
	}
	if rows := outboxRows(t, pool, buyer, "offer_declined"); len(rows) != 1 {
		t.Fatalf("offer_declined = %v", rows)
	}
	if s := status("listings", early.Listing.ID); s != models.ListingRemoved {
		t.Fatalf("early-deal listing = %s", s)
	}
	if s := status("deals", earlyDeal); s != models.DealCancelled {
		t.Fatalf("early deal = %s", s)
	}
	// Past signing: untouched, flagged for staff.
	if s := status("listings", funded.Listing.ID); s != models.ListingUnderOffer {
		t.Fatalf("funded listing = %s", s)
	}
	if s := status("deals", fundedDeal); s != models.DealAwaitingFunding {
		t.Fatalf("funded deal = %s", s)
	}
	var flags int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM listing_flags WHERE listing_id = $1 AND reason = 'party_suspended' AND status = 'open'`,
		funded.Listing.ID).Scan(&flags)
	if flags != 1 {
		t.Fatalf("party_suspended flags = %d", flags)
	}
	// As a buyer: offer withdrawn (seller told), bids voided and the auction rebuilt around Carol.
	if s := status("offers", asBuyer.ID); s != models.OfferWithdrawn {
		t.Fatalf("suspect's own offer = %s", s)
	}
	if rows := outboxRows(t, pool, other, "offer_withdrawn"); len(rows) != 1 {
		t.Fatalf("offer_withdrawn = %v", rows)
	}
	a := readAuction(t, pool, auction.Listing.ID)
	if a.status != models.ListingPublished || a.bidCount != 1 || a.current == nil || *a.current != 110_000 ||
		a.highBidder == nil || *a.highBidder != carol || a.voided != 2 {
		t.Fatalf("auction after suspension: %+v", a)
	}
	if rows := outboxRows(t, pool, other, "bids_voided"); len(rows) != 1 {
		t.Fatalf("bids_voided = %v", rows)
	}
	var data map[string]any
	_ = pool.QueryRow(ctx, `SELECT data FROM audit_log WHERE action = 'user.suspended' AND entity_id = $1`, suspect.String()).Scan(&data)
	if data["removedListings"] != float64(2) || data["cancelledDeals"] != float64(1) || data["withdrawnOffers"] != float64(1) ||
		data["voidedAuctions"] != float64(1) || data["flaggedDeals"] != float64(1) {
		t.Fatalf("suspension audit = %v", data)
	}

	// A listing staff removed for another reason is not restored by reinstatement.
	exec(t, pool, `UPDATE listings SET suspension_removed_at = NULL WHERE id = $1`, early.Listing.ID)
	if _, err := admin.Reinstate(ctx, adminID, suspect); err != nil {
		t.Fatal(err)
	}
	if s := status("listings", live.Listing.ID); s != models.ListingDraft {
		t.Fatalf("reinstated live listing = %s, want draft", s)
	}
	if s := status("listings", early.Listing.ID); s != models.ListingRemoved {
		t.Fatalf("separately removed listing = %s", s)
	}
	if s := status("listings", funded.Listing.ID); s != models.ListingUnderOffer {
		t.Fatalf("funded listing after reinstatement = %s", s)
	}
	if s := status("offers", asBuyer.ID); s != models.OfferWithdrawn {
		t.Fatalf("withdrawn offer came back: %s", s)
	}
}
