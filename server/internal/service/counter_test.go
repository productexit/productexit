package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

type negotiation struct {
	studio           *StudioService
	offers           *OfferService
	deals            *DealService
	seller           uuid.UUID
	buyer            uuid.UUID
	other            uuid.UUID
	listing, product uuid.UUID
}

func newNegotiation(t *testing.T, name string) negotiation {
	t.Helper()
	pool := newTestPool(t)
	n := negotiation{studio: NewStudioService(pool), offers: NewOfferService(pool), deals: NewDealService(pool)}
	n.seller, n.buyer, n.other = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = ANY($1)`, []uuid.UUID{n.buyer, n.other}) // offers of $10,000+ need it
	cleanupUsers(t, pool, n.seller, n.buyer, n.other)
	t.Cleanup(func() {
		for _, u := range []uuid.UUID{n.seller, n.buyer, n.other} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM email_outbox WHERE user_id = $1`, u)
			_, _ = pool.Exec(context.Background(), `DELETE FROM notifications WHERE user_id = $1`, u)
		}
	})
	p := readyDraft(t, pool, n.seller, name)
	p, err := n.studio.Publish(context.Background(), n.seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	n.listing, n.product = p.Listing.ID, p.ID
	return n
}

func ip(n int) *int { return &n }

func TestCounterOfferNegotiation(t *testing.T) {
	n := newNegotiation(t, "Haggle")
	pool, ctx := n.offers.pool, context.Background()

	first, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000, Message: "Opening offer"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Awaiting != "seller" || first.ExpiresAt == nil || time.Until(*first.ExpiresAt) < 6*24*time.Hour {
		t.Fatalf("a new offer waits on the seller for about a week: %+v", first)
	}

	// Only the party who didn't make the pending offer can answer it.
	_, err = n.offers.Counter(ctx, n.buyer, first.ID, CounterInput{AmountCents: 3_900_000})
	wantCode(t, err, "CONFLICT")
	_, err = n.offers.Counter(ctx, n.other, first.ID, CounterInput{AmountCents: 3_900_000})
	wantCode(t, err, "NOT_FOUND")
	for name, in := range map[string]CounterInput{
		"zero amount":      {AmountCents: 0},
		"inspection short": {AmountCents: 4_500_000, InspectionDays: ip(3)},
		"inspection long":  {AmountCents: 4_500_000, InspectionDays: ip(31)},
		"support too long": {AmountCents: 4_500_000, SupportDays: ip(400)},
		"expiry too short": {AmountCents: 4_500_000, ExpiresInDays: ip(0)},
		"expiry too long":  {AmountCents: 4_500_000, ExpiresInDays: ip(31)},
		"message too long": {AmountCents: 4_500_000, Message: strings.Repeat("x", 2001)},
	} {
		if _, err := n.offers.Counter(ctx, n.seller, first.ID, in); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}

	// Seller counters: the old offer is "countered", a new one is pending, and the buyer is told.
	c1, err := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{
		AmountCents: 4_600_000, InspectionDays: ip(14), SupportDays: ip(60), Message: "Meet me here", ExpiresInDays: ip(3),
	})
	if err != nil || c1.ProposedBy != "seller" || c1.Awaiting != "buyer" || c1.Round != 2 {
		t.Fatalf("counter: %v %+v", err, c1)
	}
	var status, parent string
	_ = pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, first.ID).Scan(&status)
	_ = pool.QueryRow(ctx, `SELECT parent_offer_id::text FROM offers WHERE id = $1`, c1.ID).Scan(&parent)
	if status != models.OfferCountered || parent != first.ID.String() {
		t.Fatalf("thread links: status=%s parent=%s", status, parent)
	}
	if rows := outboxRows(t, pool, n.buyer, "offer_countered"); len(rows) != 1 {
		t.Fatalf("buyer emails = %v", rows)
	}
	_, err = n.offers.Counter(ctx, n.seller, c1.ID, CounterInput{AmountCents: 4_700_000})
	wantCode(t, err, "CONFLICT") // still the buyer's turn
	_, err = n.offers.Accept(ctx, n.seller, c1.ID, AcceptOfferInput{Signing: esigned("Seller")})
	wantCode(t, err, "CONFLICT")

	// Threads, not rows: one entry with the latest amount, whose turn it is, and the history.
	mine, err := n.offers.MyOffers(ctx, n.buyer)
	if err != nil || len(mine) != 1 {
		t.Fatalf("buyer's offers: %v %d", err, len(mine))
	}
	if o := mine[0]; o.ID != c1.ID || o.AmountCents != 4_600_000 || o.Awaiting != "buyer" || o.Round != 2 || len(o.History) != 2 ||
		o.History[0].AmountCents != 4_000_000 || o.History[1].ProposedBy != "seller" || o.History[1].SupportDays == nil || *o.History[1].SupportDays != 60 {
		t.Fatalf("thread = %+v", o)
	}
	if got, _ := n.offers.ReceivedOffers(ctx, n.seller); len(got) != 1 || got[0].Awaiting != "buyer" || got[0].Round != 2 {
		t.Fatalf("seller's offers = %+v", got)
	}
	d, err := NewListingService(pool).Detail(ctx, n.listing, &n.buyer)
	if err != nil || d.Viewer.PendingOffer == nil || d.Viewer.PendingOffer.Awaiting != "buyer" || d.Viewer.PendingOffer.Message != "Meet me here" {
		t.Fatalf("viewer's pending offer: %v %+v", err, d.Viewer.PendingOffer)
	}

	// The buyer counters back, then the seller accepts on those terms.
	c2, err := n.offers.Counter(ctx, n.buyer, c1.ID, CounterInput{AmountCents: 4_300_000, InspectionDays: ip(10), SupportDays: ip(30), Message: "Almost"})
	if err != nil || c2.ProposedBy != "buyer" || c2.Round != 3 {
		t.Fatalf("counter back: %v %+v", err, c2)
	}
	if rows := outboxRows(t, pool, n.seller, "offer_countered"); len(rows) != 1 {
		t.Fatalf("seller emails = %v", rows)
	}
	rival, err := n.offers.MakeOffer(ctx, n.other, n.listing, MakeOfferInput{AmountCents: 3_000_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := n.offers.Accept(ctx, n.seller, c2.ID, AcceptOfferInput{Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}
	var amount int64
	var inspection, support int
	_ = pool.QueryRow(ctx, `SELECT amount_cents, inspection_days, support_days FROM deals WHERE id = $1`, dealID).Scan(&amount, &inspection, &support)
	if amount != 4_300_000 || inspection != 10 || support != 30 {
		t.Fatalf("the deal takes the negotiated terms: %d / %d days / %d days support", amount, inspection, support)
	}
	var rivalStatus string
	_ = pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, rival.ID).Scan(&rivalStatus)
	if rivalStatus != models.OfferDeclined {
		t.Fatalf("other threads are declined: %s", rivalStatus)
	}
	if _, err := n.offers.Counter(ctx, n.seller, c2.ID, CounterInput{AmountCents: 1}); err == nil {
		t.Fatal("a decided offer can't be countered")
	}
}

func TestBuyerAcceptsCounterWithoutSellerSignature(t *testing.T) {
	n := newNegotiation(t, "Counteraccept")
	pool, ctx := n.offers.pool, context.Background()
	first, _ := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000})
	c, err := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{AmountCents: 4_800_000, InspectionDays: ip(21), SupportDays: ip(90)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = n.offers.Accept(ctx, n.other, c.ID, AcceptOfferInput{})
	wantCode(t, err, "NOT_FOUND")
	dealID, err := n.offers.Accept(ctx, n.buyer, c.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	room, err := n.deals.Get(ctx, n.seller, dealID)
	if err != nil || room.AmountCents != 4_800_000 || room.InspectionDays != 21 || room.SupportDays != 90 {
		t.Fatalf("deal: %v %+v", err, room)
	}
	for _, a := range room.Agreements {
		if a.Kind == models.AgreementNonCompeteSupport && (a.SellerSignedAt != nil || a.BuyerSignedAt != nil) {
			t.Fatalf("the seller signs the handover contract in the deal room: %+v", a)
		}
	}
	if rows := outboxRows(t, pool, n.seller, "counter_accepted"); len(rows) != 1 {
		t.Fatalf("seller emails = %v", rows)
	}
	var listingStatus string
	_ = pool.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1`, n.listing).Scan(&listingStatus)
	if listingStatus != models.ListingUnderOffer {
		t.Fatalf("listing = %s", listingStatus)
	}
}

func TestBuyerDeclinesAndWithdraws(t *testing.T) {
	n := newNegotiation(t, "Declinecounter")
	pool, ctx := n.offers.pool, context.Background()
	first, _ := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000})
	c, _ := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{AmountCents: 4_800_000})
	wantCode(t, n.offers.Decline(ctx, n.seller, c.ID), "CONFLICT") // the seller can't decline their own counter
	if err := n.offers.Decline(ctx, n.buyer, c.ID); err != nil {
		t.Fatal(err)
	}
	if rows := outboxRows(t, pool, n.seller, "counter_declined"); len(rows) != 1 {
		t.Fatalf("seller emails = %v", rows)
	}
	// The negotiation is over; the buyer can start a new one.
	again, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_100_000})
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := n.offers.Counter(ctx, n.seller, again.ID, CounterInput{AmountCents: 4_700_000})
	// The buyer can withdraw the whole thread while the seller's counter is pending.
	if err := n.offers.Withdraw(ctx, n.buyer, c2.ID); err != nil {
		t.Fatal(err)
	}
	if mine, _ := n.offers.MyOffers(ctx, n.buyer); len(mine) != 2 || mine[0].Status != models.OfferWithdrawn {
		t.Fatalf("threads = %+v", mine)
	}
}

func TestCounterRoundLimitAndExpiry(t *testing.T) {
	n := newNegotiation(t, "Roundlimit")
	pool, ctx := n.offers.pool, context.Background()
	setSetting(t, pool, "offer_max_rounds", "3")
	setSetting(t, pool, "offer_default_expiry_days", "2")

	first, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if first.ExpiresAt == nil || time.Until(*first.ExpiresAt) > 49*time.Hour {
		t.Fatalf("default expiry setting: %+v", first.ExpiresAt)
	}
	c1, _ := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{AmountCents: 4_900_000})
	c2, err := n.offers.Counter(ctx, n.buyer, c1.ID, CounterInput{AmountCents: 4_200_000})
	if err != nil {
		t.Fatal(err)
	}
	_, err = n.offers.Counter(ctx, n.seller, c2.ID, CounterInput{AmountCents: 4_800_000})
	wantCode(t, err, "CONFLICT") // third proposal already made: that's the limit of 3 rounds

	// An overdue offer can't be answered and is expired by the worker, telling both sides.
	exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 minute' WHERE id = $1`, c2.ID)
	_, err = n.offers.Accept(ctx, n.seller, c2.ID, AcceptOfferInput{Signing: esigned("Seller")})
	wantCode(t, err, "CONFLICT")
	count, err := n.offers.ExpireDue(ctx)
	if err != nil || count < 1 {
		t.Fatalf("expire: %v %d", err, count)
	}
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, c2.ID).Scan(&status)
	if status != models.OfferExpired {
		t.Fatalf("status = %s", status)
	}
	for _, u := range []uuid.UUID{n.buyer, n.seller} {
		if rows := outboxRows(t, pool, u, "offer_expired"); len(rows) != 1 {
			t.Fatalf("expiry emails for %s = %v", u, rows)
		}
	}
	if again, _ := n.offers.ExpireDue(ctx); again != 0 {
		t.Fatalf("expiring is idempotent, got %d", again)
	}
	// The thread is closed, so the buyer can open a new one.
	if _, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000}); err != nil {
		t.Fatalf("new offer after expiry: %v", err)
	}
}

func TestCounterTheHighBidderAfterAnAuction(t *testing.T) {
	n := newNegotiation(t, "Auctionend")
	pool, ctx := n.offers.pool, context.Background()
	// An auction that ended below its minimum price, with one bid.
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', reserve_price_cents = 6000000, auction_days = 7,
		ends_at = now() - interval '1 hour', status = 'ended', current_bid_cents = 5200000, bid_count = 1, high_bidder_id = $2 WHERE id = $1`, n.listing, n.buyer)
	exec(t, pool, `INSERT INTO bids (listing_id, bidder_id, amount_cents) VALUES ($1, $2, 5200000)`, n.listing, n.buyer)

	_, err := n.offers.CounterHighBid(ctx, n.other, n.product, CounterInput{AmountCents: 5_500_000})
	wantCode(t, err, "NOT_FOUND")
	_, err = n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 0})
	wantCode(t, err, "VALIDATION_FAILED")
	c, err := n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 5_500_000, Message: "Close to my reserve"})
	if err != nil || c.Awaiting != "buyer" || c.Round != 1 {
		t.Fatalf("counter the high bid: %v %+v", err, c)
	}
	_, err = n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 5_400_000})
	wantCode(t, err, "CONFLICT")
	if rows := outboxRows(t, pool, n.buyer, "offer_countered"); len(rows) != 1 {
		t.Fatalf("high bidder emails = %v", rows)
	}
	// The bidder can answer; accepting opens a deal on the counter's terms.
	if _, err := n.offers.Counter(ctx, n.seller, c.ID, CounterInput{AmountCents: 1}); err == nil {
		t.Fatal("the seller can't counter their own counter")
	}
	dealID, err := n.offers.Accept(ctx, n.buyer, c.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	room, err := n.deals.Get(ctx, n.buyer, dealID)
	if err != nil || room.AmountCents != 5_500_000 {
		t.Fatalf("deal: %v %+v", err, room)
	}
}
