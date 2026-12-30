package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// The buyer countersigns an accepted seller note before escrow opens (epic 28.2),
// and the fee on an older note, recorded before Escrow.com collected the whole
// fee, is invoiced to the seller once the deal completes.
func TestSellerNoteCountersignGatesEscrowAndBillsTheFee(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	pool := acc.pool
	ctx := t.Context()

	// A fake Stripe API that records each request path.
	var mu sync.Mutex
	var paths []string
	stripeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/customers" {
			_, _ = w.Write([]byte(`{"id":"cus_test_fee"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"in_test_fee"}`))
	}))
	t.Cleanup(stripeSrv.Close)
	recorded := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), paths...)
	}

	escrowFake := newFakeEscrowCom()
	escrowSrv := httptest.NewServer(escrowFake)
	t.Cleanup(escrowSrv.Close)

	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	if _, err := pool.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = ANY($1)`, []uuid.UUID{seller, buyer}); err != nil {
		t.Fatal(err)
	}
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 1_000_000, "USD")
	// Registered after the deal's own cleanup, so it runs first: the fee row
	// restricts deleting the deal and the seller, and the billing customer holds the seller.
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID)
		_, _ = pool.Exec(bg, `DELETE FROM billing_customers WHERE user_id = $1`, seller)
	})

	svc := NewDealStructuresService(pool, authSvc)
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, SellerNoteInput{PrincipalCents: 400_000, RateBps: 800, TermMonths: 12, Frequency: "monthly"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}

	if n := countIn(t, pool, `SELECT count(*) FROM deal_fee_receivables WHERE deal_id = $1`, dealID); n != 0 {
		t.Fatal("a new note left part of the fee to be invoiced")
	}
	exec(t, pool, `INSERT INTO deal_fee_receivables (deal_id, seller_id, amount_cents, currency) VALUES ($1, $2, 20000, 'USD')`, dealID, seller)

	// Only the buyer countersigns, once.
	if err := svc.CountersignSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err == nil {
		t.Fatal("the seller countersigned the note")
	}

	// Escrow won't open before the countersignature.
	escrow := NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", escrowSrv.URL), NewDealService(pool),
		EscrowOptions{WebBase: escrowcom.SandboxWeb, WebhookToken: "escrow-webhook-token-for-tests"})
	_, err := escrow.Start(ctx, buyer, dealID)
	wantCode(t, err, "CONFLICT")

	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err == nil {
		t.Fatal("the note was countersigned twice")
	}
	sum, err := svc.Structures(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.SellerNote.DeferredFeeCents != 20_000 {
		t.Fatalf("deferred fee = %d, want the recorded 20000", sum.SellerNote.DeferredFeeCents)
	}
	if sum.SellerNote == nil || sum.SellerNote.BuyerSignedName != "Buyer Name" || sum.SellerNote.BuyerSignedAt == "" {
		t.Fatalf("countersignature not shown: %+v", sum.SellerNote)
	}

	// The fee is not billed while the deal is open.
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM deal_fee_receivables WHERE deal_id = $1`, dealID).Scan(&status); err != nil || status != "due" {
		t.Fatalf("receivable before completion: %q, %v", status, err)
	}

	// Setting off (the default): the job sends nothing to Stripe.
	billing := NewBillingService(pool, stripebilling.New("sk_test_fee", stripeSrv.URL+"/v1"), BillingOptions{
		Origin: "https://productexit.test", AllowUnsignedWebhooks: true,
	})
	svc.WithBilling(billing)
	svc.billFeeReceivables(ctx)
	if got := recorded(); len(got) != 0 {
		t.Fatalf("Stripe called with billing off: %v", got)
	}

	// Complete the deal, then bill this receivable as the job would when the setting is on.
	if _, err := pool.Exec(ctx, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	due, err := repos.DueFeeReceivables(ctx, pool, 500)
	if err != nil {
		t.Fatal(err)
	}
	var mine *repos.FeeReceivableRow
	for i := range due {
		if due[i].DealID == dealID {
			mine = &due[i]
		}
	}
	if mine == nil {
		t.Fatal("completed deal's fee is not due for billing")
		return // for staticcheck, which can miss that Fatal ends the test
	}
	client := stripebilling.New("sk_test_fee", stripeSrv.URL+"/v1")
	if err := svc.billFee(ctx, client, *mine); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /v1/customers", "GET /v1/invoices", "POST /v1/invoices", "POST /v1/invoiceitems",
		"POST /v1/invoices/in_test_fee/finalize", "POST /v1/invoices/in_test_fee/send"}
	if got := strings.Join(recorded(), "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("Stripe calls:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM deal_fee_receivables WHERE deal_id = $1`, dealID).Scan(&status); err != nil || status != "billed" {
		t.Fatalf("receivable after billing: %q, %v", status, err)
	}

	admin, _ := newPushFixture(t).staffPhone(t, models.RoleAdmin)

	// The seller pays the invoice: the Stripe webhook marks the fee paid.
	body := `{"id":"evt_fee_` + uuid.NewString() + `","type":"invoice.paid","data":{"object":{"id":"in_test_fee","object":"invoice"}}}`
	if err := billing.HandleWebhook(ctx, []byte(body), ""); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM deal_fee_receivables WHERE deal_id = $1`, dealID).Scan(&status); err != nil || status != "paid" {
		t.Fatalf("receivable after payment: %q, %v", status, err)
	}
	if got := queued(t, pool, admin, alertRevenueLink); !slices.Contains(got, "Success fee: $200") {
		t.Fatalf("admins were told %v", got)
	}
}

// A connector keeps prompting for disconnect after a sale only once no earnout
// measurement is still due (epic 28.3).
func TestConnectorPromptWaitsForEarnout(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 1_000_000, "USD")

	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT l.product_id FROM deals d JOIN listings l ON l.id = d.listing_id WHERE d.id = $1`, dealID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'sold' WHERE id = (SELECT listing_id FROM deals WHERE id = $1)`, dealID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, 'stripe', $2)`,
		productID, "acct_test_"+uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	promptFor := func() bool {
		t.Helper()
		sources, err := repos.ProductSources(ctx, pool, productID)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sources {
			if s.Kind == "stripe" {
				return s.PromptDisconnect
			}
		}
		t.Fatal("stripe source missing")
		return false
	}

	if !promptFor() {
		t.Fatal("no earnout: the seller isn't asked to disconnect after the sale")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO earnouts (deal_id, kind, percent_bps, months, interval_months, status, proposed_by)
		VALUES ($1, 'revenue_share', 1000, 6, 3, 'accepted', $2)`, dealID, buyer); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO earnout_measurements (deal_id, seq, measure_on) VALUES ($1, 1, current_date + 90)`, dealID); err != nil {
		t.Fatal(err)
	}
	if promptFor() {
		t.Fatal("the seller is asked to disconnect while an earnout measurement is still due")
	}
	if _, err := pool.Exec(ctx, `UPDATE earnout_measurements SET status = 'measured' WHERE deal_id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	if !promptFor() {
		t.Fatal("the disconnect prompt doesn't return once the earnout is measured")
	}
}
