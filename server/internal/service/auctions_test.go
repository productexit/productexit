package service

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

func TestAuctionRules(t *testing.T) {
	r := defaultAuctionRules
	if got := r.MinIncrement(100_000); got != 10_000 { // $1,000: flat $100 minimum wins
		t.Errorf("small increment = %d", got)
	}
	if got := r.MinIncrement(6_400_000); got != 128_000 { // $64,000 × 2% = $1,280
		t.Errorf("percentage increment = %d", got)
	}
	if got := r.MinIncrement(1_234_567); got != 24_700 { // 2% = $246.91, rounded up to $247
		t.Errorf("rounded increment = %d", got)
	}
	current := int64(500_000)
	if got := r.MinNextBid(400_000, nil, 0); got != 400_000 {
		t.Errorf("first bid = %d", got)
	}
	if got := r.MinNextBid(400_000, &current, 3); got != 510_000 {
		t.Errorf("next bid = %d", got)
	}

	now := time.Now()
	if got := r.extendedEnd(now.Add(time.Hour), now); !got.Equal(now.Add(time.Hour)) {
		t.Error("bids well before the end must not extend it")
	}
	if got := r.extendedEnd(now.Add(2*time.Minute), now); !got.Equal(now.Add(10 * time.Minute)) {
		t.Error("late bids extend the end by the window")
	}
}

func TestFormatUSD(t *testing.T) {
	for cents, want := range map[int64]string{100: "$1", 1_250_000: "$12,500", 123_456_789: "$1,234,567.89", 99_900: "$999"} {
		if got := formatUSD(cents); got != want {
			t.Errorf("formatUSD(%d) = %q, want %q", cents, got, want)
		}
	}
}

func wantAPICode(t *testing.T, err error, code string) {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// publishAuction creates a fully ready product and lists it as an auction.
func publishAuction(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID, startCents, reserveCents int64) models.StudioProduct {
	t.Helper()
	ctx := context.Background()
	studio := NewStudioService(pool)
	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Auctiontest", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Integrations aren't built yet: connect sources and verifications directly.
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, 'github', 'a/app'), ($1, 'domain', 'a.dev')`, p.ID)
	exec(t, pool, `INSERT INTO product_verifications (product_id, kind, status) VALUES
		($1, 'code_scan', 'passed'), ($1, 'revenue', 'passed'), ($1, 'domain', 'passed')`, p.ID)
	desc, runbook := "What it does.", "Deploy."
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc, Runbook: &runbook}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.ReplaceServices(ctx, seller, p.ID, []models.ProductService{{Layer: "App", Service: "Fly.io"}}, false); err != nil {
		t.Fatal(err)
	}
	kind, days, reason, support, nonCompete := models.ListingTypeAuction, 7, "Moving on.", 30, 12
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ListingType: &kind, AskingPriceCents: &startCents,
		AuctionDays: &days, SaleReason: &reason, SupportDays: &support, NonCompeteMonths: &nonCompete, Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.ConfirmPrice(ctx, seller, p.ID); err == nil {
		t.Fatal("an auction without a minimum price can't be confirmed")
	}
	low := startCents - 100
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ReservePriceCents: &low}); err == nil {
		t.Fatal("minimum price below the starting bid should be rejected")
	}
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ReservePriceCents: &reserveCents}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.ConfirmPrice(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	p, err = studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing.ListingType != models.ListingTypeAuction || p.Listing.EndsAt == nil ||
		time.Until(*p.Listing.EndsAt) < 6*24*time.Hour {
		t.Fatalf("published auction = %+v", p.Listing)
	}
	endEarlyAccess(t, pool, p.Listing.ID)
	return p
}

// closeOwnAuction closes one due auction through the same closeAuction path as
// CloseDue, but never touches other listings. CloseDue closes every due auction
// in the database, which would end seeded demo auctions on a shared dev database.
func closeOwnAuction(t *testing.T, pool *pgxpool.Pool, listingID uuid.UUID) int {
	t.Helper()
	ctx := context.Background()
	terms, err := loadDealTerms(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	closed := 0
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM listings
			WHERE id = $1 AND listing_type = 'auction' AND status = 'published' AND ends_at <= now()
			FOR UPDATE SKIP LOCKED`, listingID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		closed = 1
		return closeAuction(ctx, tx, terms, id, pool)
	})
	if err != nil {
		t.Fatal(err)
	}
	return closed
}

func TestAuctionReserveNotMet(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	auctions := NewAuctionService(pool, slog.New(slog.DiscardHandler))
	seller, alice, bob := newUser(t, pool, "Seller"), newUser(t, pool, "Alice"), newUser(t, pool, "Bob")
	cleanupUsers(t, pool, seller, alice, bob)

	p := publishAuction(t, pool, seller, 100_000, 500_000) // start $1,000, minimum $5,000
	listingID := p.Listing.ID

	wantAPICode(t, auctions.PlaceBid(ctx, alice, listingID, 99_900), "BID_TOO_LOW")
	wantAPICode(t, auctions.PlaceBid(ctx, seller, listingID, 200_000), "FORBIDDEN")
	if err := auctions.PlaceBid(ctx, alice, listingID, 100_000); err != nil {
		t.Fatal(err)
	}
	wantAPICode(t, auctions.PlaceBid(ctx, bob, listingID, 105_000), "BID_TOO_LOW") // needs $1,100
	if err := auctions.PlaceBid(ctx, bob, listingID, 110_000); err != nil {
		t.Fatal(err)
	}
	if _, err := NewOfferService(pool).MakeOffer(ctx, alice, listingID, MakeOfferInput{AmountCents: 400_000}); err == nil {
		t.Fatal("auctions don't take offers")
	}

	if got := len(outboxRows(t, pool, seller, "bid_received")); got != 2 {
		t.Fatalf("seller got %d bid emails, want 2", got)
	}
	if got := len(outboxRows(t, pool, alice, "outbid")); got != 1 {
		t.Fatalf("alice got %d outbid emails, want 1", got)
	}
	if got := len(outboxRows(t, pool, bob, "outbid")); got != 0 {
		t.Fatalf("the leader was told they were outbid (%d)", got)
	}

	d, err := NewListingService(pool).Detail(ctx, listingID, &alice)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Auction
	if !a.Open || a.BidCount != 2 || *a.CurrentBidCents != 110_000 || a.ReserveMet || a.MinNextBidCents != 120_000 ||
		a.ViewerStatus != models.BidderOutbid || a.Bids[0].Alias != "Bidder 2" || !a.Bids[1].IsViewer {
		t.Fatalf("auction = %+v", a)
	}

	// Time's up: the reserve wasn't met, so the listing ends without a deal.
	exec(t, pool, `UPDATE listings SET ends_at = now() - interval '1 second' WHERE id = $1`, listingID)
	if n := closeOwnAuction(t, pool, listingID); n != 1 {
		t.Fatalf("closed %d auctions, want 1", n)
	}
	wantAPICode(t, auctions.PlaceBid(ctx, alice, listingID, 500_000), "CONFLICT")
	if got := len(outboxRows(t, pool, seller, "auction_reserve_not_met")); got != 1 {
		t.Fatalf("seller got %d reserve-not-met emails, want 1", got)
	}
	studio := NewStudioService(pool)
	if p, err = studio.Product(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingEnded {
		t.Fatalf("after close: %v %+v", err, p.Listing)
	}

	// The seller takes the high bid anyway.
	dealID, err := studio.AcceptHighBid(ctx, seller, p.ID, esigned("Seller Name"))
	if err != nil {
		t.Fatal(err)
	}
	deal, err := NewDealService(pool).Get(ctx, bob, dealID)
	if err != nil || deal.Source != models.DealFromAuction || deal.AmountCents != 110_000 || deal.ViewerRole != "buyer" {
		t.Fatalf("deal = %v %+v", err, deal)
	}
}

func TestAuctionReserveMetOpensDeal(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	auctions := NewAuctionService(pool, slog.New(slog.DiscardHandler))
	seller, alice := newUser(t, pool, "Seller"), newUser(t, pool, "Alice")
	cleanupUsers(t, pool, seller, alice)

	p := publishAuction(t, pool, seller, 100_000, 150_000)
	listingID := p.Listing.ID

	// A bid in the last minutes extends the auction (anti-sniping).
	exec(t, pool, `UPDATE listings SET ends_at = now() + interval '2 minutes' WHERE id = $1`, listingID)
	if err := auctions.PlaceBid(ctx, alice, listingID, 200_000); err != nil {
		t.Fatal(err)
	}
	d, err := NewListingService(pool).Detail(ctx, listingID, &alice)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Auction.ReserveMet || d.Auction.ViewerStatus != models.BidderLeading || time.Until(*d.Auction.EndsAt) < 9*time.Minute {
		t.Fatalf("auction = %+v", d.Auction)
	}

	exec(t, pool, `UPDATE listings SET ends_at = now() - interval '1 second' WHERE id = $1`, listingID)
	if n := closeOwnAuction(t, pool, listingID); n != 1 {
		t.Fatalf("closed %d auctions, want 1", n)
	}
	if len(outboxRows(t, pool, alice, "auction_won")) != 1 || len(outboxRows(t, pool, seller, "auction_ended_seller")) != 1 {
		t.Fatal("the winner and the seller should each get one email when the auction closes")
	}
	deals, err := NewDealService(pool).List(ctx, alice)
	if err != nil || len(deals) != 1 || deals[0].AmountCents != 200_000 || deals[0].Role != "buyer" {
		t.Fatalf("deals = %v %+v", err, deals)
	}
	if p, err = NewStudioService(pool).Product(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingUnderOffer {
		t.Fatalf("listing after win: %v %+v", err, p.Listing)
	}
}

func TestSwitchingToFixedPriceClearsAuction(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	studio := NewStudioService(pool)

	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{Name: "Switch", Category: "finance", BillingModel: "subscription", Stage: "pre_revenue"})
	if err != nil {
		t.Fatal(err)
	}
	auction, start, reserve, days := models.ListingTypeAuction, int64(500_000), int64(900_000), 7
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ListingType: &auction, AskingPriceCents: &start, ReservePriceCents: &reserve, AuctionDays: &days}); err != nil {
		t.Fatal(err)
	}
	// Back to fixed price, and cheaper than the old reserve: must not trip the reserve check.
	fixed, price := models.ListingTypeFixed, int64(300_000)
	p, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ListingType: &fixed, AskingPriceCents: &price})
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing.ListingType != models.ListingTypeFixed || p.Listing.ReservePriceCents != nil || p.Listing.AuctionDays != nil {
		t.Fatalf("listing = %+v", p.Listing)
	}
}
