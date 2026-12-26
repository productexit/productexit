package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/revenue"
	"github.com/productexit/productexit/server/internal/stripeconnect"
)

// plainSealer stores tokens as they are.
type plainSealer struct{}

func (plainSealer) Seal(s string) (string, error) { return s, nil }
func (plainSealer) Open(s string) (string, error) { return s, nil }

// soldWithSellerStripe completes a sale (ownership moves) of a product whose
// seller linked Stripe a day earlier and imported last month.
func soldWithSellerStripe(t *testing.T, pool *pgxpool.Pool, earnout bool) (productID, dealID, seller, buyer uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	seller, buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID = dealAwaitingFunding(t, pool, seller, buyer, 900_000, "USD")
	if err := pool.QueryRow(ctx, `SELECT l.product_id FROM deals d JOIN listings l ON l.id = d.listing_id WHERE d.id = $1`, dealID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref, access_token_enc, connected_at)
		VALUES ($1, 'stripe', $2, 'sealed-seller', now() - interval '1 day')`, productID, "acct_h_"+productID.String()[:12])
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents, paying_customers)
		VALUES ($1, (date_trunc('month', now()) - interval '1 month')::date, 'stripe', 100000, 100000, 40)`, productID)
	if earnout {
		exec(t, pool, `INSERT INTO earnouts (deal_id, kind, percent_bps, months, interval_months, status, proposed_by)
			VALUES ($1, 'revenue_share', 1000, 3, 3, 'accepted', $2)`, dealID, buyer)
		exec(t, pool, `INSERT INTO earnout_measurements (deal_id, seq, measure_on) VALUES ($1, 1, current_date + 90)`, dealID)
	}
	d, err := repos.GetDeal(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := repos.TransferProductOwnership(ctx, tx, d); err != nil {
			return err
		}
		return repos.SetListingStatus(ctx, tx, d.ListingID, models.ListingSold)
	}); err != nil {
		t.Fatal(err)
	}
	return productID, dealID, seller, buyer
}

func sourceState(t *testing.T, pool *pgxpool.Pool, productID uuid.UUID, kind string) (token *string, disconnected, retired bool) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `
		SELECT access_token_enc, disconnected_at IS NOT NULL, retired_at IS NOT NULL
		  FROM product_sources WHERE product_id = $1 AND kind = $2`, productID, kind).Scan(&token, &disconnected, &retired); err != nil {
		t.Fatal(err)
	}
	return token, disconnected, retired
}

func outboxCount(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, key string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*)::int FROM email_outbox WHERE user_id = $1 AND template_key = $2`, userID, key).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func sellerRetirable(t *testing.T, pool *pgxpool.Pool, productID uuid.UUID) bool {
	t.Helper()
	due, err := repos.SellerSourcesToRetire(context.Background(), pool, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range due {
		if d.ProductID == productID {
			return true
		}
	}
	return false
}

// Without an earnout the seller's token is retired after the sale: wiped,
// history stamped, the seller told to revoke it and the buyer to connect.
func TestSellerRevenueRetiredAfterSale(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	productID, _, seller, buyer := soldWithSellerStripe(t, pool, false)
	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{})
	studio := NewStudioService(pool)

	owned, err := studio.Product(ctx, buyer, productID)
	if err != nil {
		t.Fatal(err)
	}
	if h := owned.RevenueHandover; h == nil || !h.ConnectPrompt || len(h.SellerFeedKinds) != 1 || h.EarnoutLastMeasureOn != nil {
		t.Fatalf("handover before retiring = %+v", owned.RevenueHandover)
	}
	for _, s := range owned.Sources {
		if s.Kind == "stripe" {
			t.Fatalf("buyer sees the seller's Stripe: %+v", s)
		}
	}
	if !sellerRetirable(t, pool, productID) {
		t.Fatal("the seller's link isn't due for retirement")
	}

	rev.RetireSellerSources(ctx)
	token, disconnected, retired := sourceState(t, pool, productID, "stripe")
	if token != nil || !disconnected || !retired {
		t.Fatalf("after retire token=%v disconnected=%v retired=%v", token, disconnected, retired)
	}
	var stamped bool
	if err := pool.QueryRow(ctx, `SELECT source_disconnected_at IS NOT NULL FROM product_metrics WHERE product_id = $1 AND source = 'stripe'`, productID).Scan(&stamped); err != nil || !stamped {
		t.Fatalf("history not stamped: %v %v", stamped, err)
	}
	if n := outboxCount(t, pool, seller, "revenue_source_retired"); n != 1 {
		t.Fatalf("seller emails = %d", n)
	}
	if n := outboxCount(t, pool, buyer, "revenue_connect_prompt"); n != 1 {
		t.Fatalf("buyer emails = %d", n)
	}
	rev.RetireSellerSources(ctx) // idempotent
	if n := outboxCount(t, pool, seller, "revenue_source_retired"); n != 1 {
		t.Fatalf("seller emails after replay = %d", n)
	}

	archived, err := studio.ArchiveProduct(ctx, seller, productID)
	if err != nil {
		t.Fatal(err)
	}
	var shown bool
	for _, s := range archived.Sources {
		if s.Kind == "stripe" && s.RetiredAt != nil && s.DisconnectedAt != nil {
			shown = true
		}
	}
	if !shown {
		t.Fatalf("archive sources = %+v", archived.Sources)
	}
	if archived.RevenueHandover != nil {
		t.Fatal("the archive carries the buyer's handover state")
	}
}

// An earnout keeps the seller's link importing; the buyer may connect another
// provider, whose months win for the measurement, and the seller's link is
// retired after the last measurement.
func TestSellerRevenueHeldForEarnout(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	productID, dealID, seller, buyer := soldWithSellerStripe(t, pool, true)
	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{})
	studio := NewStudioService(pool)

	if sellerRetirable(t, pool, productID) {
		t.Fatal("retirable while an earnout measurement is due")
	}
	rev.RetireSellerSources(ctx)
	if token, disconnected, _ := sourceState(t, pool, productID, "stripe"); token == nil || disconnected {
		t.Fatal("the earnout's connector was retired")
	}
	archived, err := studio.ArchiveProduct(ctx, seller, productID)
	if err != nil || len(archived.Sources) == 0 {
		t.Fatalf("archive: %v %+v", err, archived.Sources)
	}
	for _, s := range archived.Sources {
		if s.Kind == "stripe" && (!s.HeldForEarnout || s.PromptDisconnect) {
			t.Fatalf("archive stripe = %+v", s)
		}
	}
	owned, err := studio.Product(ctx, buyer, productID)
	if err != nil {
		t.Fatal(err)
	}
	if h := owned.RevenueHandover; h == nil || len(h.SellerFeedKinds) != 1 || h.SellerFeedKinds[0] != "stripe" || h.EarnoutLastMeasureOn == nil || !h.ConnectPrompt {
		t.Fatalf("handover = %+v", owned.RevenueHandover)
	}

	// The same provider waits for the seller's link to end.
	if err := rev.heldSellerRevenue(ctx, productID, "stripe"); err == nil {
		t.Fatal("buyer can replace the seller's Stripe link during the earnout")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	if err := rev.heldSellerRevenue(ctx, productID, "paddle"); err != nil {
		t.Fatalf("another provider: %v", err)
	}

	// The buyer links Paddle (as ConnectAPIKey would after validating the key).
	if err := repos.ConnectRevenueSource(ctx, pool, productID, "paddle", "pdl_fp_"+productID.String(), "sealed-buyer"); err != nil {
		t.Fatal(err)
	}
	var importFrom time.Time
	if err := pool.QueryRow(ctx, `SELECT import_from FROM product_sources WHERE product_id = $1 AND kind = 'paddle'`, productID).Scan(&importFrom); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if !importFrom.Equal(thisMonth) {
		t.Fatalf("import_from = %s, want %s", importFrom, thisMonth)
	}
	src, err := repos.RevenueSource(ctx, pool, productID, "paddle")
	if err != nil {
		t.Fatal(err)
	}
	// The buyer's account reports last month too; it must not touch the seller's month.
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := repos.SaveConnectorMetrics(ctx, tx, productID, "paddle", []revenue.MonthMetrics{
			{Period: thisMonth.AddDate(0, -1, 0), MRRCents: 1, RevenueCents: 1, PayingCustomers: 1},
			{Period: thisMonth, MRRCents: 50000, RevenueCents: 50000, PayingCustomers: 20},
		}, src.ImportFrom)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var paddleMonths int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM product_metrics WHERE product_id = $1 AND source = 'paddle'`, productID).Scan(&paddleMonths); err != nil || paddleMonths != 1 {
		t.Fatalf("paddle months = %d err=%v", paddleMonths, err)
	}
	// The seller's link still imports this month for the earnout.
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents, paying_customers)
		VALUES ($1, date_trunc('month', now())::date, 'stripe', 120000, 120000, 45)`, productID)

	e, ok, err := repos.GetEarnout(ctx, pool, dealID)
	if err != nil || !ok {
		t.Fatalf("earnout: %v %v", ok, err)
	}
	ds := &DealStructuresService{pool: pool}
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents) VALUES ($1, $2, 'stripe', 70000, 70000)`, productID, thisMonth.AddDate(0, -2, 0))
	got, ok, err := ds.measure(ctx, e, productID, thisMonth.AddDate(0, 1, 0))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	// This month from the buyer's Paddle, the two before it from the seller's Stripe.
	if got.mrr != 50000 || got.trailing != 220000 {
		t.Fatalf("measured %+v", got)
	}

	// Each side may disconnect only its own link.
	if err := rev.DisconnectAPIKey(ctx, seller, productID, "paddle"); err == nil {
		t.Fatal("seller disconnected the buyer's Paddle")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	if err := rev.DisconnectStripe(ctx, buyer, productID); err == nil {
		t.Fatal("buyer disconnected the seller's Stripe")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}

	// The last measurement is taken: the seller's link is retired, and the
	// buyer, who has their own connector, isn't prompted.
	exec(t, pool, `UPDATE earnout_measurements SET status = 'measured' WHERE deal_id = $1`, dealID)
	rev.RetireSellerSources(ctx)
	if token, disconnected, retired := sourceState(t, pool, productID, "stripe"); token != nil || !disconnected || !retired {
		t.Fatal("seller link not retired after the earnout")
	}
	if token, disconnected, _ := sourceState(t, pool, productID, "paddle"); token == nil || disconnected {
		t.Fatal("the buyer's link was retired")
	}
	if n := outboxCount(t, pool, seller, "revenue_source_retired"); n != 1 {
		t.Fatalf("seller emails = %d", n)
	}
	if n := outboxCount(t, pool, buyer, "revenue_connect_prompt"); n != 0 {
		t.Fatalf("buyer prompted despite their own connector: %d", n)
	}
	owned, err = studio.Product(ctx, buyer, productID)
	if err != nil {
		t.Fatal(err)
	}
	if h := owned.RevenueHandover; h == nil || h.ConnectPrompt || len(h.SellerFeedKinds) != 0 {
		t.Fatalf("handover after = %+v", owned.RevenueHandover)
	}
	var buyerPaddle bool
	for _, s := range owned.Sources {
		if s.Kind == "paddle" && s.DisconnectedAt == nil {
			buyerPaddle = true
		}
	}
	if !buyerPaddle {
		t.Fatalf("buyer sources = %+v", owned.Sources)
	}
	if err := rev.DisconnectAPIKey(ctx, buyer, productID, "paddle"); err != nil {
		t.Fatalf("buyer disconnects own Paddle: %v", err)
	}
}

// Once the seller's link is retired, the buyer may connect the same provider
// account; months before the sale keep the seller's figures.
func TestBuyerReconnectsSameAccountAfterRetire(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	productID, _, seller, buyer := soldWithSellerStripe(t, pool, false)
	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{})
	studio := NewStudioService(pool)
	var account string
	if err := pool.QueryRow(ctx, `SELECT external_ref FROM product_sources WHERE product_id = $1 AND kind = 'stripe'`, productID).Scan(&account); err != nil {
		t.Fatal(err)
	}
	rev.RetireSellerSources(ctx)
	if err := rev.heldSellerRevenue(ctx, productID, "stripe"); err != nil {
		t.Fatalf("buyer still blocked after retire: %v", err)
	}
	if err := repos.ConnectRevenueSource(ctx, pool, productID, "stripe", account, "sealed-buyer"); err != nil {
		t.Fatalf("same account: %v", err)
	}
	var stamped bool
	if err := pool.QueryRow(ctx, `SELECT source_disconnected_at IS NOT NULL FROM product_metrics WHERE product_id = $1 AND source = 'stripe'`, productID).Scan(&stamped); err != nil || !stamped {
		t.Fatalf("the seller's month lost its stamp: %v %v", stamped, err)
	}
	src, err := repos.RevenueSource(ctx, pool, productID, "stripe")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := repos.SaveConnectorMetrics(ctx, tx, productID, "stripe", []revenue.MonthMetrics{
			{Period: thisMonth.AddDate(0, -1, 0), MRRCents: 7, RevenueCents: 7, PayingCustomers: 1},
			{Period: thisMonth, MRRCents: 110000, RevenueCents: 110000, PayingCustomers: 41},
		}, src.ImportFrom)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var prior int64
	if err := pool.QueryRow(ctx, `SELECT mrr_cents FROM product_metrics WHERE product_id = $1 AND source = 'stripe' AND period < $2`, productID, thisMonth).Scan(&prior); err != nil || prior != 100000 {
		t.Fatalf("seller month = %d err=%v", prior, err)
	}

	// The reused row is the buyer's now: off the archive, on the buyer's Studio.
	archived, err := studio.ArchiveProduct(ctx, seller, productID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range archived.Sources {
		if s.Kind == "stripe" {
			t.Fatalf("seller sees the buyer's Stripe link: %+v", s)
		}
	}
	owned, err := studio.Product(ctx, buyer, productID)
	if err != nil {
		t.Fatal(err)
	}
	var live bool
	for _, s := range owned.Sources {
		if s.Kind == "stripe" && s.DisconnectedAt == nil && !s.PromptDisconnect {
			live = true
		}
	}
	if !live || owned.RevenueHandover == nil || owned.RevenueHandover.ConnectPrompt {
		t.Fatalf("buyer sources = %+v handover = %+v", owned.Sources, owned.RevenueHandover)
	}
	if sellerRetirable(t, pool, productID) {
		t.Fatal("the buyer's own link is treated as the seller's")
	}
}

// A pasted Stripe key is wiped after the sale without calling Stripe, and the
// seller is told to delete it there, since only they can.
func TestSellerStripeKeyRetiredAfterSale(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	productID, _, seller, _ := soldWithSellerStripe(t, pool, false)
	exec(t, pool, `UPDATE product_sources SET access_token_enc = 'rk_live_seller' WHERE product_id = $1 AND kind = 'stripe'`, productID)
	stripe := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("called Stripe: %s", r.URL.Path) }))
	defer stripe.Close()
	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{}).WithClient(stripeconnect.New(func() stripeconnect.Config {
		return stripeconnect.Config{ClientID: "ca_test", SecretKey: "sk_test", APIBase: stripe.URL, ConnectBase: stripe.URL}
	}))

	rev.RetireSellerSources(ctx)
	if token, disconnected, retired := sourceState(t, pool, productID, "stripe"); token != nil || !disconnected || !retired {
		t.Fatalf("after retire token=%v disconnected=%v retired=%v", token != nil, disconnected, retired)
	}
	var hint string
	if err := pool.QueryRow(ctx, `SELECT data->>'RevokeHint' FROM email_outbox WHERE user_id = $1 AND template_key = 'revenue_source_retired'`, seller).Scan(&hint); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hint, "delete the key") {
		t.Fatalf("hint = %q", hint)
	}
}
