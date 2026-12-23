package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// After an auction misses its reserve, the seller can accept what the high
// bidder counters, not only the other way round.
func TestSellerAcceptsTheHighBiddersCounter(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer)
	cleanupUsers(t, pool, seller, buyer)
	p := publishAuction(t, pool, seller, 100_000, 900_000)
	if err := NewAuctionService(pool, nil).PlaceBid(ctx, buyer, p.Listing.ID, 200_000); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET ends_at = now() - interval '1 minute' WHERE id = $1`, p.Listing.ID)
	closeOwnAuction(t, pool, p.Listing.ID)
	offers := NewOfferService(pool)
	ref, err := offers.CounterHighBid(ctx, seller, p.ID, CounterInput{AmountCents: 800_000})
	if err != nil {
		t.Fatal(err)
	}
	if ref, err = offers.Counter(ctx, buyer, ref.ID, CounterInput{AmountCents: 600_000}); err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if d, err := repos.GetDeal(ctx, pool, dealID); err != nil || d.AmountCents != 600_000 {
		t.Fatalf("deal = %d, %v", d.AmountCents, err)
	}
}

// Escrow.com cancelling an unpaid transaction ends what it was referred for,
// so the deal goes back to where the parties can fund it again.
func TestReferredDealReopensWhenEscrowCancelsUnpaid(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	admin := newStaff(t, pool, models.RoleAdmin)
	fake, esc := fakeEscrow(t, pool)
	deals := NewDealService(pool)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	d, err := esc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deals.RaiseIssue(ctx, buyer, dealID, "Not sure."); err != nil {
		t.Fatal(err)
	}
	var dispute uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM disputes WHERE deal_id = $1`, dealID).Scan(&dispute); err != nil {
		t.Fatal(err)
	}
	if err := deals.ResolveDispute(ctx, admin, dispute, models.OutcomeReferToEscrow, "Escrow.com decides."); err != nil {
		t.Fatal(err)
	}
	fake.set(d.Escrow.TransactionID, "is_cancelled", true)
	if d, err = esc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealAwaitingFunding {
		t.Fatalf("deal = %s, %v; want awaiting_funding", d.Status, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM notifications WHERE user_id = ANY($1) AND kind = 'deal_dispute_resolved' AND title LIKE '%open again'`, []uuid.UUID{seller, buyer}); n != 2 {
		t.Errorf("people told = %d; want both", n)
	}
	if _, err := esc.Start(ctx, buyer, dealID); err != nil {
		t.Fatalf("start escrow again: %v", err)
	}
}

// A dispute staff haven't decided stays theirs to decide.
func TestOpenDisputeStaysOpenWhenEscrowCancelsUnpaid(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	fake, esc := fakeEscrow(t, pool)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	d, err := esc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewDealService(pool).RaiseIssue(ctx, buyer, dealID, "Not sure."); err != nil {
		t.Fatal(err)
	}
	fake.set(d.Escrow.TransactionID, "is_cancelled", true)
	if d, err = esc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealDisputed {
		t.Fatalf("deal = %s, %v; want disputed", d.Status, err)
	}
}

// A refund leaves the seller with a draft they can edit, publish or leave
// behind, never with a listing stuck under an offer that is over.
func TestRefundReturnsTheListingToDraft(t *testing.T) {
	f := newFundedEscrow(t)
	ctx := t.Context()
	f.escrow(t, map[string]any{"secured": true, "disbursed_to_payer": true})
	if deal, listing := f.status(t); deal != models.DealRefunded || listing != models.ListingDraft {
		t.Fatalf("deal = %s, listing = %s; want refunded, draft", deal, listing)
	}
	var product uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, f.listingID).Scan(&product); err != nil {
		t.Fatal(err)
	}
	name := "Renamed after the refund"
	if _, err := NewStudioService(f.pool).UpdateProduct(ctx, f.seller, product, UpdateProductInput{Name: &name}); err != nil {
		t.Errorf("edit: %v", err)
	}
	if blockers, err := repos.DeletionBlockers(ctx, f.pool, f.seller); err != nil || len(blockers) != 0 {
		t.Errorf("account deletion blocked by %q, %v", blockers, err)
	}
}

func TestInstallmentRemindersOnlyForCompletedDeals(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	exec(t, pool, `INSERT INTO deal_installments (deal_id, seq, due_on, principal_cents, interest_cents) VALUES ($1, 1, current_date, 100, 1)`, dealID)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_installments WHERE deal_id = $1`, dealID) })
	for status, want := range map[string]int{"awaiting_funding": 0, "cancelled": 0, "refunded": 0, "completed": 1} {
		exec(t, pool, `UPDATE deals SET status = $2 WHERE id = $1`, dealID, status)
		due, err := repos.DueInstallmentReminders(ctx, pool, time.Now().AddDate(0, 0, 3))
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, d := range due {
			if d.DealID == dealID {
				got++
			}
		}
		if got != want {
			t.Errorf("%s deal: %d reminders; want %d", status, got, want)
		}
	}
}

// Cancelling a review nobody has started gives the purchase back. One that has
// started stays used.
func TestCancelledReviewReturnsAnUnusedPurchase(t *testing.T) {
	svc, acc, _ := newTestAddOns(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer, staff := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newStaff(t, pool, models.RoleAdmin)
	dealID, cleanup := insertTestDeal(t, acc, seller, buyer, 100_000, 1000)
	t.Cleanup(cleanup)
	exec(t, pool, `UPDATE deals SET status = 'due_diligence' WHERE id = $1`, dealID)
	exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source) VALUES ($1, 'dd_review', 'user', $1, 'admin')`, buyer)
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM service_requests WHERE deal_id = $1`, dealID)
		exec(t, pool, `DELETE FROM entitlements WHERE user_id = $1`, buyer)
	})
	request := func() uuid.UUID {
		t.Helper()
		r, err := svc.RequestDDReview(ctx, buyer, dealID, "")
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		return uuid.MustParse(r.ID)
	}
	if err := svc.CancelDDReview(ctx, buyer, request(), false); err != nil {
		t.Fatal(err)
	}
	second := request() // the same purchase again
	if err := svc.AssignDDReview(ctx, staff, second, staff); err != nil {
		t.Fatal(err)
	}
	if err := svc.CancelDDReview(ctx, buyer, second, false); err != nil {
		t.Fatal(err)
	}
	_, err := svc.RequestDDReview(ctx, buyer, dealID, "")
	wantCode(t, err, CodePurchaseRequired)
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
