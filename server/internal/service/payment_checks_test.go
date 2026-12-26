package service

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

func countIn(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The whole success fee is collected at closing, also with a seller note, and
// a referrer earns a share of that fee.
func TestSellerNoteKeepsTheWholeFeeAtClosing(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer, referrer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Referrer")
	cleanupUsers(t, pool, seller, buyer, referrer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 1_000_000, "USD") // fee: $500
	svc := NewDealStructuresService(pool, quietAuth(t, pool))

	// Almost all of the price on the note used to leave no fee to collect.
	wantCode(t, svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(999_900)), "VALIDATION_FAILED")
	wantCode(t, svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(900_001)), "VALIDATION_FAILED")
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(900_000)); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	fake, escrow := fakeEscrow(t, pool)
	d, err := escrow.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	fee := fake.tx(d.Escrow.TransactionID)["items"].([]any)[1].(map[string]any)["schedule"].([]any)[0].(map[string]any)
	if fee["amount"] != "500.00" {
		t.Fatalf("broker fee = %v, want the fee on the whole price", fee["amount"])
	}

	// The seller had the fee taken off on Escrow.com: the sale still completes,
	// staff hear about it, and nobody earns a share of a fee we never got.
	setSetting(t, pool, "referral_reward_bps", "2000")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, seller)
	exec(t, pool, `INSERT INTO referrals (referrer_id, referred_user_id, status) VALUES ($1, $2, 'active')`, referrer, seller)
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM referral_rewards WHERE deal_id = $1`, dealID)
		exec(t, pool, `DELETE FROM referrals WHERE referrer_id = $1`, referrer)
	})
	fake.mu.Lock()
	fee["amount"] = "100.00"
	fake.mu.Unlock()
	fake.setAsset(d.Escrow.TransactionID, map[string]any{"secured": true, "disbursed_to_beneficiary": true})
	if d, err = escrow.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealCompleted {
		t.Fatalf("after release: %v %s", err, d.Status)
	}
	if n := countIn(t, pool, `SELECT count(*) FROM staff_tasks WHERE kind = 'escrow_mismatch' AND user_id = $1`, seller); n != 1 {
		t.Fatalf("staff tasks = %d, want 1", n)
	}
	var reward int64
	if err := pool.QueryRow(ctx, `SELECT amount_cents FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&reward); err != nil || reward != 2_000 {
		t.Fatalf("reward = %d, %v; want 20%% of the $100 collected", reward, err)
	}
	queue, err := repos.RewardsByStatus(ctx, pool, "pending", 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range queue {
		if r.ReferrerID == referrer && (r.SalePriceCents != 1_000_000 || r.SellerNoteCents != 900_000 || r.CollectedFeeCents != 10_000) {
			t.Fatalf("payout row = %+v", r)
		}
	}
}

func TestEscrowRefusesWrongCurrencyAndForeignTransactions(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)

	// The same number in a weaker currency never funds the deal.
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 100_000, "GBP")
	fake, svc := fakeEscrow(t, pool)
	d, err := svc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	fake.set(d.Escrow.TransactionID, "currency", "usd")
	fake.setAsset(d.Escrow.TransactionID, map[string]any{"secured": true})
	for range 2 {
		if d, err = svc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealAwaitingFunding {
			t.Fatalf("a USD payment funded a GBP deal: %v %s", err, d.Status)
		}
	}
	if n := countIn(t, pool, `SELECT count(*) FROM staff_tasks WHERE kind = 'escrow_mismatch' AND user_id = $1 AND detail LIKE '%not in GBP%'`, seller); n != 1 {
		t.Fatalf("staff tasks = %d, want one for both syncs", n)
	}

	// A transaction somebody else opened under the deal's reference, without the fee.
	other := dealAwaitingFunding(t, pool, seller, buyer, 100_000, "USD")
	od, err := svc.deals.Get(ctx, buyer, other)
	if err != nil {
		t.Fatal(err)
	}
	buyerEmail, sellerEmail, _ := repos.DealPartyEmails(ctx, pool, other)
	if _, err := svc.client.Create(ctx, escrowcom.NewTransaction{
		Reference: od.Reference, Currency: "USD", BuyerEmail: buyerEmail, SellerEmail: sellerEmail, ItemTitle: "x", AmountCents: 100_000,
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		_, err = svc.Start(ctx, buyer, other)
		wantCode(t, err, "BAD_GATEWAY")
	}
	if n := countIn(t, pool, `SELECT count(*) FROM staff_tasks WHERE kind = 'escrow_mismatch' AND detail LIKE '%' || $1 || ' can''t open%'`, od.Reference); n != 1 {
		t.Fatalf("staff tasks = %d, want one: the deal can't go on without staff", n)
	}
}

// Newer Stripe versions leave the payment out of invoice events, so a dispute
// on a subscription finds its purchase through the invoice.
func TestDisputedSubscription(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := &fakeBillingStripe{invoices: map[string]string{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	b := NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{Origin: "https://productexit.test", AllowUnsignedWebhooks: true})
	ents := NewEntitlementService(pool)
	member, admin := newUser(t, pool, "Member"), newStaff(t, pool, models.RoleAdmin)
	cleanupUsers(t, pool, member, admin)
	id := uuid.NewString()[:8]
	key, sub, invoice, pi, dispute := "tst_sub_"+id, "sub_"+id, "in_"+id, "pi_"+id, "dp_"+id
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM billing_purchases WHERE product_key = $1`, key)
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = $1`, key)
		exec(t, pool, `DELETE FROM billing_products WHERE key = $1`, key)
		exec(t, pool, `DELETE FROM staff_tasks WHERE detail LIKE '%dp_%' AND kind = 'payment_dispute' AND (user_id = $1 OR detail LIKE '%unmatched' || $2 || '%')`, member, id)
	})
	if _, err := b.SaveProduct(ctx, admin, key, ProductInput{Name: "Pro", Kind: "subscription", Interval: "month", AmountCents: 2900, Active: true}); err != nil {
		t.Fatal(err)
	}
	var entID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source, stripe_ref)
		VALUES ($1, $2, 'user', $1, now(), now() + interval '20 days', 'subscription', $3) RETURNING id`, member, key, sub).Scan(&entID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO billing_purchases (user_id, product_key, subject_type, subject_id, status, amount_cents, currency, stripe_invoice_id, entitlement_id, paid_at)
		VALUES ($1, $2, 'user', $1, 'paid', 2900, 'usd', $3, $4, now())`, member, key, invoice, entID)
	fake.invoices[pi] = invoice
	send := func(id, pi, status string) {
		t.Helper()
		billingWebhook(t, b, "charge.dispute.updated", map[string]any{"id": id, "payment_intent": pi, "status": status, "amount": 2900})
	}
	acc := &AccountService{pool: pool, billing: b}

	send(dispute, pi, "needs_response")
	if has, err := ents.Has(ctx, member, key, UserSubject()); err != nil || has {
		t.Fatalf("a disputed subscription still works: %v", err)
	}
	wantCode(t, errOf(b.Checkout(ctx, member, CheckoutInput{ProductKey: key})), "CONFLICT")
	acc.cancelDeadSubscriptions(ctx)
	if slices.Contains(fake.cancelled, sub) {
		t.Fatal("cancelled before the bank decided")
	}
	send(dispute, pi, "lost")
	acc.cancelDeadSubscriptions(ctx)
	acc.cancelDeadSubscriptions(ctx)
	if n := len(slices.DeleteFunc(slices.Clone(fake.cancelled), func(s string) bool { return s != sub })); n != 1 {
		t.Fatalf("cancelled %d times, want once: the member would go on paying for nothing", n)
	}

	// One that matches nothing still reaches staff, where they can see it.
	unmatched := "dp_unmatched" + id
	send(unmatched, "pi_unknown"+id, "needs_response")
	send(unmatched, "pi_unknown"+id, "under_review")
	tasks, err := repos.StaffTasks(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, task := range tasks {
		if strings.Contains(task.Detail, unmatched) && task.Status == "open" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("staff see %d tasks, want 1", seen)
	}
}

// Winning gives back the time a one-time purchase lost.
func TestWonDisputeGivesTimeBack(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	user := newUser(t, pool, "Winner")
	cleanupUsers(t, pool, user)
	dispute := "dp_" + uuid.NewString()
	var key string
	if err := pool.QueryRow(ctx, `INSERT INTO billing_products (key, name, kind, amount_cents, currency) VALUES ('tst_' || left(md5($1), 8), 'Week', 'one_time', 900, 'usd') RETURNING key`, dispute).Scan(&key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = $1`, key)
		exec(t, pool, `DELETE FROM billing_products WHERE key = $1`, key)
	})
	exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source, revoked_at, dispute_id)
		VALUES ($1, $2, 'user', $1, now() - interval '32 days', now() - interval '25 days', 'checkout', now() - interval '30 days', $3)`, user, key, dispute)
	if err := repos.RestoreAfterDispute(ctx, pool, dispute); err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, pool, `SELECT count(*) FROM entitlements WHERE product_key = $1 AND revoked_at IS NULL
		AND ends_at BETWEEN now() + interval '4 days 23 hours' AND now() + interval '5 days 1 hour'`, key); n != 1 {
		t.Fatal("five of seven days were left, and should be again")
	}
}

// A chargeback suspends what the payment bought until the bank decides.
func TestDisputedPayment(t *testing.T) {
	h := newBoostHarness(t)
	ents := NewEntitlementService(h.pool)
	pay := func(label string) (product, entitlement uuid.UUID, pi string) {
		productID, _ := h.publicListing(label)
		b := h.launched(productID)
		entID := h.row(b.ID).EntitlementID
		if err := h.pool.QueryRow(h.ctx, `SELECT stripe_payment_intent FROM billing_purchases WHERE entitlement_id = $1`, entID).Scan(&pi); err != nil || pi == "" {
			t.Fatalf("payment = %q, %v", pi, err)
		}
		return productID, entID, pi
	}
	send := func(typ, id, pi, status string) {
		t.Helper()
		billingWebhook(t, h.billing, typ, map[string]any{"id": id, "payment_intent": pi, "status": status, "amount": 29_900, "reason": "fraudulent"})
	}
	active := func(product uuid.UUID) bool {
		t.Helper()
		ok, err := ents.Has(h.ctx, h.seller, h.key, ListingSubject(product))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	openTasks := func(id string) int {
		return countIn(t, h.pool, `SELECT count(*) FROM staff_tasks WHERE kind = 'payment_dispute' AND status = 'open' AND detail LIKE '%' || $1 || '%'`, id)
	}

	// An inquiry only tells staff; when it becomes a dispute, access stops.
	product, entID, pi := pay("Disputedone")
	d1 := "dp_" + uuid.NewString()
	send("charge.dispute.created", d1, pi, "warning_needs_response")
	if !active(product) || openTasks(d1) != 1 {
		t.Fatal("an inquiry must leave access alone and tell staff")
	}
	send("charge.dispute.updated", d1, pi, "needs_response")
	send("charge.dispute.funds_withdrawn", d1, pi, "needs_response")
	if active(product) || openTasks(d1) != 2 {
		t.Fatalf("after the dispute: active %v, tasks %d", active(product), openTasks(d1))
	}
	var status string
	if err := h.pool.QueryRow(h.ctx, `SELECT status FROM boost_campaigns WHERE entitlement_id = $1`, entID).Scan(&status); err != nil || status != models.BoostCancelled {
		t.Fatalf("boost = %s, %v", status, err)
	}
	send("charge.dispute.closed", d1, pi, "won")
	send("charge.dispute.created", d1, pi, "needs_response") // late
	if !active(product) || openTasks(d1) != 0 {
		t.Fatalf("after winning: active %v, tasks %d", active(product), openTasks(d1))
	}

	// Staff revoked it meanwhile: winning doesn't bring it back.
	product, entID, pi = pay("Disputedtwo")
	d2 := "dp_" + uuid.NewString()
	send("charge.dispute.created", d2, pi, "needs_response")
	if _, err := ents.WithBoosts(h.boosts).Revoke(h.ctx, h.admin, entID); err != nil {
		t.Fatal(err)
	}
	send("charge.dispute.closed", d2, pi, "won")
	if active(product) {
		t.Fatal("winning a dispute undid an admin's revocation")
	}

	// Lost: the purchase counts as refunded, and no refund is owed as well.
	product, entID, pi = pay("Disputedthree")
	d3 := "dp_" + uuid.NewString()
	send("charge.dispute.created", d3, pi, "needs_response")
	send("charge.dispute.closed", d3, pi, "lost")
	if active(product) || openTasks(d3) != 0 ||
		countIn(t, h.pool, `SELECT count(*) FROM billing_purchases WHERE entitlement_id = $1 AND status = 'refunded'`, entID) != 1 ||
		countIn(t, h.pool, `SELECT count(*) FROM boost_campaigns WHERE entitlement_id = $1 AND refund_cents > refund_issued_cents`, entID) != 0 {
		t.Fatal("a lost dispute must count as a full refund")
	}
}

// A deal under way when the whole fee moved to closing keeps the split its
// seller note was signed with, and still completes. A transaction that shows no
// fee at all leaves the recorded one alone: staff check it.
func TestOlderSellerNoteDealStillCompletes(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 1_000_000, "USD") // fee: $500
	svc := NewDealStructuresService(pool, quietAuth(t, pool))
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(400_000)); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	// What accepting a note recorded before: the fee on the note, due later.
	exec(t, pool, `INSERT INTO deal_fee_receivables (deal_id, seller_id, amount_cents, currency) VALUES ($1, $2, 20000, 'USD')`, dealID, seller)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID) })
	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	fake, escrow := fakeEscrow(t, pool)
	d, err := escrow.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	tx := fake.tx(d.Escrow.TransactionID)
	items := tx["items"].([]any)
	if fee := items[1].(map[string]any)["schedule"].([]any)[0].(map[string]any)["amount"]; fee != "300.00" {
		t.Fatalf("broker fee = %v, want only the part on the $6,000 paid at closing", fee)
	}
	fake.set(d.Escrow.TransactionID, "items", items[:1])
	fake.setAsset(d.Escrow.TransactionID, map[string]any{"secured": true, "disbursed_to_beneficiary": true})
	if d, err = escrow.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealCompleted {
		t.Fatalf("after release: %v %s", err, d.Status)
	}
	if n := countIn(t, pool, `SELECT count(*) FROM escrow_transactions WHERE deal_id = $1 AND fee_cents = 30000`, dealID); n != 1 {
		t.Fatal("the recorded fee was lost")
	}
	if n := countIn(t, pool, `SELECT count(*) FROM staff_tasks WHERE kind = 'escrow_mismatch' AND user_id = $1`, seller); n != 1 {
		t.Fatalf("staff tasks = %d, want 1", n)
	}
}
