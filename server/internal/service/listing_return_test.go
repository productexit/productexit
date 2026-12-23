package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
)

// suspensionRemoved reports a listing's status and whether reinstating the
// seller would restore it.
func suspensionRemoved(t *testing.T, f disputeFixture, listingID uuid.UUID) (status string, marked bool) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), `SELECT status, suspension_removed_at IS NOT NULL FROM listings WHERE id = $1`, listingID).
		Scan(&status, &marked); err != nil {
		t.Fatal(err)
	}
	return status, marked
}

// Cancelling a dispute must not put a suspended seller's listing back on sale.
func TestDisputeCancelKeepsSuspendedSellerOffTheMarket(t *testing.T) {
	f := openDispute(t, "Disputesuspended")
	ctx := context.Background()
	// Another buyer's offer waiting out the deal, and someone watching.
	waiting, watcher := newUser(t, f.pool, "Waiting"), newUser(t, f.pool, "Watcher")
	cleanupUsers(t, f.pool, waiting, watcher)
	var paused uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO offers (id, thread_id, listing_id, buyer_id, amount_cents, currency, paused_at, expires_at)
		SELECT x, x, $1, $2, 500000, 'USD', now(), now() + interval '3 days' FROM gen_random_uuid() x RETURNING id`,
		f.listingID, waiting).Scan(&paused); err != nil {
		t.Fatal(err)
	}
	exec(t, f.pool, `INSERT INTO watchlist (user_id, listing_id) VALUES ($1, $2)`, watcher, f.listingID)

	if _, err := f.admin.Suspend(ctx, f.adminID, f.seller, "Fraud"); err != nil {
		t.Fatal(err)
	}
	if deal, listing := f.status(t); deal != models.DealDisputed || listing != models.ListingUnderOffer {
		t.Fatalf("a suspension leaves a disputed deal alone: deal=%s listing=%s", deal, listing)
	}
	if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeCancel, "Seller suspended."); err != nil {
		t.Fatal(err)
	}
	if deal, _ := f.status(t); deal != models.DealCancelled {
		t.Fatalf("deal = %s", deal)
	}
	if status, marked := suspensionRemoved(t, f, f.listingID); status != models.ListingRemoved || !marked {
		t.Fatalf("listing = %s, removed by suspension = %v", status, marked)
	}
	if _, err := NewListingService(f.pool).Detail(ctx, f.listingID, nil); err == nil {
		t.Fatal("the listing is public again")
	}
	var offer string
	var stillPaused bool
	_ = f.pool.QueryRow(ctx, `SELECT status, paused_at IS NOT NULL FROM offers WHERE id = $1`, paused).Scan(&offer, &stillPaused)
	if offer != models.OfferDeclined || stillPaused {
		t.Fatalf("waiting offer = %s paused=%v", offer, stillPaused)
	}
	var told int
	_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM watch_events WHERE listing_id = $1 AND event_key LIKE 'published:%'`, f.listingID).Scan(&told)
	if told != 0 {
		t.Fatal("watchers were told the listing is back")
	}
	var outcome string
	_ = f.pool.QueryRow(ctx, `SELECT data->>'Outcome' FROM email_outbox WHERE user_id = $1 AND template_key = 'deal_dispute_resolved'`, f.buyer).Scan(&outcome)
	if outcome != "The deal was cancelled." {
		t.Fatalf("the parties were told %q", outcome)
	}

	// Reinstating returns it to draft, as for any listing the suspension removed.
	if _, err := f.admin.Reinstate(ctx, f.adminID, f.seller); err != nil {
		t.Fatal(err)
	}
	if status, _ := suspensionRemoved(t, f, f.listingID); status != models.ListingDraft {
		t.Fatalf("after reinstating: %s", status)
	}
}

func TestDisputeCancelRemovesDeletedSellersListing(t *testing.T) {
	f := openDispute(t, "Disputedeleted")
	ctx := context.Background()
	exec(t, f.pool, `UPDATE users SET deleted_at = now() WHERE id = $1`, f.seller)
	if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeCancel, "Account closed."); err != nil {
		t.Fatal(err)
	}
	if status, marked := suspensionRemoved(t, f, f.listingID); status != models.ListingRemoved || marked {
		t.Fatalf("listing = %s, removed by suspension = %v", status, marked)
	}
}

// A buyer can still walk away from a letter of intent that a suspension left
// open, for example because it was disputed at the time and then resumed.
func TestWalkAwayFromSuspendedSellerRemovesListing(t *testing.T) {
	f := openDispute(t, "Walkawaysuspended")
	ctx := context.Background()
	exec(t, f.pool, `UPDATE deals SET uses_loi = true, status_before_dispute = 'due_diligence' WHERE id = $1`, f.dealID)
	if _, err := f.admin.Suspend(ctx, f.adminID, f.seller, "Fraud"); err != nil {
		t.Fatal(err)
	}
	if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeResume, "Carry on."); err != nil {
		t.Fatal(err)
	}
	if _, err := f.deals.WalkAway(ctx, f.buyer, f.dealID, "Not comfortable."); err != nil {
		t.Fatal(err)
	}
	if status, marked := suspensionRemoved(t, f, f.listingID); status != models.ListingRemoved || !marked {
		t.Fatalf("listing = %s, removed by suspension = %v", status, marked)
	}
}

// fundedEscrow is a deal whose money Escrow.com holds.
type fundedEscrow struct {
	disputeFixture
	fake *fakeEscrowCom
	esc  *EscrowService
	txID string
}

func newFundedEscrow(t *testing.T) fundedEscrow {
	t.Helper()
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, context.Background()
	f := fundedEscrow{fake: newFakeEscrowCom()}
	f.pool, f.deals = pool, NewDealService(pool)
	f.admin = NewAdminService(pool).WithDeals(f.deals)
	f.adminID = newStaff(t, pool, models.RoleAdmin)
	f.fake.nextID = time.Now().UnixNano() % 1_000_000_000
	srv := httptest.NewServer(f.fake)
	t.Cleanup(srv.Close)
	f.seller, f.buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	f.dealID = dealAwaitingFunding(t, pool, f.seller, f.buyer, 4_500_000, "USD")
	if err := pool.QueryRow(ctx, `SELECT listing_id FROM deals WHERE id = $1`, f.dealID).Scan(&f.listingID); err != nil {
		t.Fatal(err)
	}
	f.esc = NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), f.deals, EscrowOptions{WebBase: escrowcom.SandboxWeb})
	d, err := f.esc.Start(ctx, f.buyer, f.dealID)
	if err != nil {
		t.Fatal(err)
	}
	f.txID = d.Escrow.TransactionID
	f.fake.agree(f.txID)
	f.escrow(t, map[string]any{"secured": true})
	return f
}

// escrow changes the transaction at Escrow.com and syncs it.
func (f fundedEscrow) escrow(t *testing.T, status map[string]any) {
	t.Helper()
	f.fake.setAsset(f.txID, status)
	if _, err := f.esc.Refresh(context.Background(), f.buyer, f.dealID); err != nil {
		t.Fatal(err)
	}
}

func (f *fundedEscrow) dispute(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.deals.RaiseIssue(ctx, f.buyer, f.dealID, "Something is missing."); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT id FROM disputes WHERE deal_id = $1`, f.dealID).Scan(&f.disputeID); err != nil {
		t.Fatal(err)
	}
}

// A refund ends the deal a suspension had to leave open, so the listing goes
// the way the suspension would have sent it.
func TestRefundRemovesSuspendedSellersListing(t *testing.T) {
	for _, suspend := range []bool{true, false} {
		f := newFundedEscrow(t)
		want := models.ListingDraft // for the seller to edit and publish again
		if suspend {
			if _, err := f.admin.Suspend(context.Background(), f.adminID, f.seller, "Fraud"); err != nil {
				t.Fatal(err)
			}
			want = models.ListingRemoved
		}
		f.escrow(t, map[string]any{"secured": true, "disbursed_to_payer": true})
		deal, _ := f.status(t)
		status, marked := suspensionRemoved(t, f.disputeFixture, f.listingID)
		if deal != models.DealRefunded || status != want || marked != suspend {
			t.Fatalf("suspended=%v: deal=%s listing=%s marked=%v", suspend, deal, status, marked)
		}
	}
}

// A plan paid for before the suspension must not publish the draft from the webhook.
func TestSuspendedSellerCannotPublish(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	p := readyDraft(t, pool, seller, "Suspendeddraft")
	exec(t, pool, `UPDATE users SET suspended_at = now() WHERE id = $1`, seller)
	_, err := NewStudioService(pool).Publish(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1`, p.Listing.ID).Scan(&status)
	if status != models.ListingDraft {
		t.Fatalf("listing = %s", status)
	}
}

// Whichever of a suspension and the end of the deal goes first, the listing
// ends up removed, and the two never deadlock (deal, then listing, then account).
func TestSuspensionRacesTheEndOfTheDeal(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, f disputeFixture)
		end   func(f disputeFixture) error
	}{
		{"cancelled dispute", func(*testing.T, disputeFixture) {}, func(f disputeFixture) error {
			return f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeCancel, "Cancelled.")
		}},
		{"walk away", func(t *testing.T, f disputeFixture) {
			exec(t, f.pool, `UPDATE deals SET uses_loi = true, status = 'due_diligence' WHERE id = $1`, f.dealID)
		}, func(f disputeFixture) error {
			_, err := f.deals.WalkAway(ctx, f.buyer, f.dealID, "Changed my mind.")
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for round := range 8 {
				f := openDispute(t, "Suspendrace")
				c.setup(t, f)
				var wg sync.WaitGroup
				var suspendErr, endErr error
				wg.Add(2)
				go func() {
					defer wg.Done()
					time.Sleep(time.Duration(round%4) * time.Millisecond)
					_, suspendErr = f.admin.Suspend(ctx, f.adminID, f.seller, "Fraud")
				}()
				go func() { defer wg.Done(); endErr = c.end(f) }()
				wg.Wait()
				var refused *apierr.Error
				if suspendErr != nil || (endErr != nil && !errors.As(endErr, &refused)) {
					t.Fatalf("round %d: suspend: %v; end: %v", round, suspendErr, endErr)
				}
				deal, _ := f.status(t)
				if status, marked := suspensionRemoved(t, f, f.listingID); status != models.ListingRemoved || !marked || deal != models.DealCancelled {
					t.Fatalf("round %d: listing=%s marked=%v deal=%s", round, status, marked, deal)
				}
			}
		})
	}
}
