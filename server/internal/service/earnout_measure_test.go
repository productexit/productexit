package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/repos"
)

// quietAuth sends no email: it has no mail server.
func quietAuth(t *testing.T, pool *pgxpool.Pool) *AuthService {
	t.Helper()
	svc, err := NewAuthService(pool, auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.mailWG.Wait)
	return svc
}

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// earnoutDeal is a completed deal with a 10% revenue share, measured on one date.
func earnoutDeal(t *testing.T, pool *pgxpool.Pool, measureOn string) (deal, product, buyer uuid.UUID, e repos.EarnoutRow) {
	t.Helper()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	deal = dealAwaitingFunding(t, pool, seller, buyer, 1_000_000, "USD")
	if err := pool.QueryRow(t.Context(), `SELECT l.product_id FROM deals d JOIN listings l ON l.id = d.listing_id WHERE d.id = $1`, deal).Scan(&product); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, deal)
	exec(t, pool, `INSERT INTO earnouts (deal_id, kind, percent_bps, months, interval_months, status, proposed_by)
		VALUES ($1, 'revenue_share', 1000, 3, 3, 'accepted', $2)`, deal, buyer)
	exec(t, pool, `INSERT INTO earnout_measurements (deal_id, seq, measure_on) VALUES ($1, 1, $2)`, deal, measureOn)
	e, ok, err := repos.GetEarnout(t.Context(), pool, deal)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return deal, product, buyer, e
}

func revenueFor(t *testing.T, pool *pgxpool.Pool, product uuid.UUID, month string, cents int64) {
	t.Helper()
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents) VALUES ($1, $2, 'stripe', $3, $3)`, product, month, cents)
}

// The months measured are the full ones before the date, whenever the job runs.
func TestEarnoutMeasuresTheFullMonthsBeforeItsDate(t *testing.T) {
	pool := newTestPool(t)
	_, product, _, e := earnoutDeal(t, pool, "2025-09-20")
	for month, cents := range map[string]int64{"2025-05-01": 9_000, "2025-06-01": 1_000, "2025-07-01": 2_000, "2025-08-01": 4_000, "2025-09-01": 70, "2025-10-01": 90_000} {
		revenueFor(t, pool, product, month, cents)
	}
	s := NewDealStructuresService(pool, nil)
	got, ok, err := s.measure(t.Context(), e, product, day("2025-09-20"))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got.mrr != 4_000 || got.trailing != 7_000 || got.payment != 700 || !got.achieved {
		t.Fatalf("measured %+v; want June to August", got)
	}
}

// No figures is not the same as no revenue: nobody loses a payment over it.
func TestEarnoutWaitsForMissingMonths(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	deal, product, buyer, _ := earnoutDeal(t, pool, "2025-09-20")
	revenueFor(t, pool, product, "2025-06-01", 1_000)
	revenueFor(t, pool, product, "2025-08-01", 4_000) // July is missing
	s := NewDealStructuresService(pool, quietAuth(t, pool))
	status := func() (st string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status FROM earnout_measurements WHERE deal_id = $1`, deal).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	run := func(at string) { t.Helper(); s.measureEarnouts(ctx, day(at)) }

	run("2025-09-22")
	if status() != "due" || outboxCount(t, pool, buyer, "deal_earnout_waiting") != 0 {
		t.Fatalf("after two days: status = %s; want due and nobody told yet", status())
	}
	run("2025-09-28")
	run("2025-09-29")
	if status() != "due" || outboxCount(t, pool, buyer, "deal_earnout_waiting") != 1 {
		t.Fatalf("after a week: status = %s, notices = %d; want due and one", status(), outboxCount(t, pool, buyer, "deal_earnout_waiting"))
	}
	revenueFor(t, pool, product, "2025-07-01", 2_000)
	run("2025-09-30")
	if status() != "measured" {
		t.Fatal("not measured once the figures are in")
	}
}

// On the first days of a month the last one may not have been imported in full.
func TestEarnoutWaitsForTheMonthToBeImported(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	deal, product, _, _ := earnoutDeal(t, pool, "2025-09-01")
	for _, m := range []string{"2025-06-01", "2025-07-01", "2025-08-01"} {
		revenueFor(t, pool, product, m, 1_000)
	}
	s := NewDealStructuresService(pool, quietAuth(t, pool))
	s.measureEarnouts(ctx, day("2025-09-01"))
	if countRows(t, pool, `SELECT count(*) FROM earnout_measurements WHERE deal_id = $1 AND status = 'due'`, deal) != 1 {
		t.Fatal("measured on the first of the month")
	}
	s.measureEarnouts(ctx, day("2025-09-03"))
	if countRows(t, pool, `SELECT count(*) FROM earnout_measurements WHERE deal_id = $1 AND status = 'measured'`, deal) != 1 {
		t.Fatal("not measured on the third")
	}
}

func TestInstallmentsNeverSkipAShortMonth(t *testing.T) {
	rows, err := amortize(400_000, 0, 4, "monthly", day("2026-01-31"))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31"} {
		if got := rows[i].DueOn.Format("2006-01-02"); got != want {
			t.Errorf("payment %d is due %s; want %s", i+1, got, want)
		}
	}
}

// The invoice marked paid is for what Escrow.com collected. The fee on a seller
// note has an invoice of its own, and a fee under a cent has none.
func TestBrokerFeeInvoiceIsWhatEscrowCollected(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	deal, _, _, _ := earnoutDeal(t, pool, "2025-09-20")
	since := time.Now().Add(-time.Hour)
	fee := func() (cents int64, due bool) {
		t.Helper()
		rows, err := repos.DueBrokerFees(ctx, pool, since, 500)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.DealID == deal {
				return r.FeeCents, true
			}
		}
		return 0, false
	}
	exec(t, pool, `UPDATE deals SET fee_bps = 500 WHERE id = $1`, deal)
	if got, due := fee(); !due || got != 50_000 {
		t.Errorf("fee = %d, %v; want 50000", got, due)
	}
	exec(t, pool, `UPDATE deals SET upfront_cents = 600000 WHERE id = $1`, deal)
	if got, due := fee(); !due || got != 30_000 {
		t.Errorf("fee with a seller note = %d, %v; want 30000", got, due)
	}
	exec(t, pool, `INSERT INTO escrow_transactions (deal_id, provider, provider_ref, reference, status, amount_cents, fee_cents, currency, created_by)
		SELECT id, 'escrow_com', 'fee-' || id, 'fee-ref', 'released', 600000, 50000, currency, buyer_id FROM deals WHERE id = $1`, deal)
	if got, due := fee(); !due || got != 50_000 {
		t.Errorf("fee on the transaction = %d, %v; want 50000", got, due)
	}
	exec(t, pool, `DELETE FROM escrow_transactions WHERE deal_id = $1`, deal)
	exec(t, pool, `UPDATE deals SET upfront_cents = NULL, amount_cents = 100, fee_bps = 1 WHERE id = $1`, deal)
	if got, due := fee(); due {
		t.Errorf("a fee of %d cents is due for an invoice", got)
	}
}

func TestAVoidedBidIsNotABid(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	p := publishAuction(t, pool, seller, 100_000, 150_000)
	if err := NewAuctionService(pool, nil).PlaceBid(ctx, buyer, p.Listing.ID, 200_000); err != nil {
		t.Fatal(err)
	}
	if ok, err := repos.HasBidFrom(ctx, pool, p.Listing.ID, buyer); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := repos.VoidListingBids(ctx, pool, p.Listing.ID, repos.BidVoidListingRemoved); err != nil {
		t.Fatal(err)
	}
	if ok, err := repos.HasBidFrom(ctx, pool, p.Listing.ID, buyer); err != nil || ok {
		t.Errorf("a voided bid still counts: %v, %v", ok, err)
	}
}
