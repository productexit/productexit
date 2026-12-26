package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// fakeBillingStripe answers the few Stripe calls billing makes.
type fakeBillingStripe struct {
	sessionStatus string // "open" or "complete"
	periodEnd     int64
	sessions      int
	invoices      map[string]string // payment intent to the invoice it settled
	cancelled     []string
}

func (f *fakeBillingStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/customers":
		_, _ = fmt.Fprint(w, `{"id":"cus_test"}`)
	case r.Method == http.MethodPost && r.URL.Path == "/products":
		_, _ = fmt.Fprint(w, `{"id":"prod_test"}`)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/products/"):
		_, _ = fmt.Fprint(w, `{}`)
	case r.Method == http.MethodPost && r.URL.Path == "/prices":
		f.sessions++
		_, _ = fmt.Fprintf(w, `{"id":"price_%d"}`, f.sessions)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/prices/"):
		_, _ = fmt.Fprint(w, `{}`)
	case r.Method == http.MethodPost && r.URL.Path == "/checkout/sessions":
		_ = r.ParseForm()
		f.sessions++
		_, _ = fmt.Fprintf(w, `{"id":"cs_test_%d","url":"https://checkout.stripe.com/c/pay/%d"}`, f.sessions, f.sessions)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/checkout/sessions/"):
		id := strings.TrimPrefix(r.URL.Path, "/checkout/sessions/")
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":%q,"payment_status":"paid","payment_intent":"pi_%s","amount_total":900,"currency":"usd","metadata":{}}`,
			id, f.sessionStatus, id)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/subscriptions/"):
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"active","items":{"data":[{"current_period_end":%d}]}}`,
			strings.TrimPrefix(r.URL.Path, "/subscriptions/"), f.periodEnd)
	case r.Method == http.MethodPost && r.URL.Path == "/billing_portal/sessions":
		_, _ = fmt.Fprint(w, `{"url":"https://billing.stripe.com/p/session/x"}`)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/subscriptions/"):
		f.cancelled = append(f.cancelled, strings.TrimPrefix(r.URL.Path, "/subscriptions/"))
		_, _ = fmt.Fprint(w, `{}`)
	case r.Method == http.MethodGet && r.URL.Path == "/invoice_payments":
		if in := f.invoices[r.URL.Query().Get("payment[payment_intent]")]; in != "" {
			_, _ = fmt.Fprintf(w, `{"data":[{"invoice":%q}]}`, in)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[]}`)
	default:
		http.NotFound(w, r)
	}
}

func billingWebhook(t *testing.T, b *BillingService, typ string, object any) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"id": "evt_" + uuid.NewString(), "type": typ, "data": map[string]any{"object": object}})
	if err := b.HandleWebhook(context.Background(), raw, ""); err != nil {
		t.Fatalf("%s: %v", typ, err)
	}
}

func TestBillingFlow(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := &fakeBillingStripe{sessionStatus: "open", periodEnd: time.Now().Add(30 * 24 * time.Hour).Unix()}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	b := NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{
		Origin: "https://productexit.test", AllowUnsignedWebhooks: true,
	})
	ents := NewEntitlementService(pool)

	admin, seller, other := newUser(t, pool, "Admin"), newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, admin, seller, other)
	listing := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&productID); err != nil {
		t.Fatal(err)
	}

	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	featured, pro := "tst_featured_"+suffix, "tst_pro_"+suffix
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = ANY($1)`, []string{featured, pro})
		exec(t, pool, `DELETE FROM billing_purchases WHERE product_key = ANY($1)`, []string{featured, pro})
		exec(t, pool, `DELETE FROM billing_products WHERE key = ANY($1)`, []string{featured, pro})
		exec(t, pool, `DELETE FROM stripe_events_processed WHERE processed_at > now() - interval '1 hour' AND event_id LIKE 'evt_%'`)
	})

	// Catalog: validation, then a synced save.
	if _, err := b.SaveProduct(ctx, admin, "Bad Key", ProductInput{}); err == nil {
		t.Fatal("bad key accepted")
	}
	wantCode(t, func() error {
		_, err := b.SaveProduct(ctx, admin, featured, ProductInput{Name: "Featured", Kind: "subscription", AmountCents: 100})
		return err
	}(), "VALIDATION_FAILED")
	p, err := b.SaveProduct(ctx, admin, featured, ProductInput{
		Name: "Featured 7 days", Kind: "one_time", AmountCents: 900, Active: true,
		Metadata: map[string]any{"subject": "listing", "duration_days": float64(7)},
	})
	if err != nil || !p.Synced || p.Currency != "usd" {
		t.Fatalf("save: %v %+v", err, p)
	}
	if _, err = b.SaveProduct(ctx, admin, pro, ProductInput{Name: "Pro", Kind: "subscription", Interval: "month", AmountCents: 2900, Active: true}); err != nil {
		t.Fatal(err)
	}
	// Changing the price makes a new Stripe price.
	if p2, err := b.SaveProduct(ctx, admin, featured, ProductInput{Name: "Featured 7 days", Kind: "one_time", AmountCents: 1000, Active: true,
		Metadata: map[string]any{"subject": "listing", "duration_days": float64(7)}}); err != nil || p2.AmountCents != 1000 {
		t.Fatalf("reprice: %v", err)
	}

	// Checkout: only the listing's owner, and nothing is granted by it.
	wantCode(t, errOf(b.Checkout(ctx, other, CheckoutInput{ProductKey: featured, ProductID: &productID})), "NOT_FOUND")
	wantCode(t, errOf(b.Checkout(ctx, seller, CheckoutInput{ProductKey: featured})), "VALIDATION_FAILED")
	wantCode(t, errOf(b.Checkout(ctx, seller, CheckoutInput{ProductKey: "nope", ProductID: &productID})), "NOT_FOUND")
	res, err := b.Checkout(ctx, seller, CheckoutInput{ProductKey: featured, ProductID: &productID, ReturnPath: "https://evil.test"})
	if err != nil || !strings.HasPrefix(res.URL, "https://checkout.stripe.com/") {
		t.Fatalf("checkout: %v %+v", err, res)
	}
	if has, _ := ents.Has(ctx, seller, featured, ListingSubject(productID)); has {
		t.Fatal("granted before payment")
	}
	st, err := b.CheckoutStatus(ctx, seller, res.SessionID)
	if err != nil || st.Status != "pending" {
		t.Fatalf("status: %v %+v", err, st)
	}
	wantCode(t, errOf(b.CheckoutStatus(ctx, other, res.SessionID)), "NOT_FOUND")

	// The return page settles it by asking Stripe once the session is complete.
	fake.sessionStatus = "complete"
	if st, err = b.CheckoutStatus(ctx, seller, res.SessionID); err != nil || st.Status != "paid" {
		t.Fatalf("settle: %v %+v", err, st)
	}
	if has, _ := ents.Has(ctx, seller, featured, ListingSubject(productID)); !has {
		t.Fatal("not granted after payment")
	}
	if has, _ := ents.Has(ctx, other, featured, ListingSubject(productID)); has {
		t.Fatal("granted to someone else")
	}
	// The webhook for the same session changes nothing.
	sess := map[string]any{"id": res.SessionID, "status": "complete", "payment_status": "paid", "payment_intent": "pi_" + res.SessionID, "amount_total": 1000, "currency": "usd"}
	billingWebhook(t, b, "checkout.session.completed", sess)
	mine, err := b.Mine(ctx, seller)
	if err != nil || len(mine.Purchases) != 1 || len(mine.Entitlements) != 1 || !mine.CanManage {
		t.Fatalf("mine: %v %+v", err, mine)
	}
	if mine.Entitlements[0].EndsAt == nil {
		t.Fatal("a 7-day product must end")
	}

	// Replaying one event id is a no-op; a full refund revokes.
	refund := map[string]any{"id": "ch_1", "payment_intent": "pi_" + res.SessionID, "amount": 1000, "amount_refunded": 400, "refunded": false}
	billingWebhook(t, b, "charge.refunded", refund)
	if has, _ := ents.Has(ctx, seller, featured, ListingSubject(productID)); !has {
		t.Fatal("a partial refund keeps access")
	}
	refund["amount_refunded"], refund["refunded"] = 1000, true
	billingWebhook(t, b, "charge.refunded", refund)
	if has, _ := ents.Has(ctx, seller, featured, ListingSubject(productID)); has {
		t.Fatal("a full refund must revoke")
	}

	// Subscription: checkout, renewal, cancellation.
	sub, err := b.Checkout(ctx, seller, CheckoutInput{ProductKey: pro})
	if err != nil {
		t.Fatal(err)
	}
	subSess := map[string]any{"id": sub.SessionID, "status": "complete", "payment_status": "paid", "subscription": "sub_" + suffix, "amount_total": 2900, "currency": "usd"}
	billingWebhook(t, b, "checkout.session.completed", subSess)
	if has, _ := ents.Has(ctx, seller, pro, UserSubject()); !has {
		t.Fatal("subscription not granted")
	}
	wantCode(t, errOf(b.Checkout(ctx, seller, CheckoutInput{ProductKey: pro})), "CONFLICT")
	newEnd := time.Now().Add(60 * 24 * time.Hour).Unix()
	billingWebhook(t, b, "invoice.paid", map[string]any{
		"id": "in_" + suffix, "billing_reason": "subscription_cycle", "amount_paid": 2900, "currency": "usd", "payment_intent": "pi_renew",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": "sub_" + suffix}},
		"lines":  map[string]any{"data": []any{map[string]any{"period": map[string]any{"end": newEnd}}}},
	})
	list, _ := ents.ForUser(ctx, seller)
	var proEnt *models.Entitlement
	for i := range list {
		if list[i].ProductKey == pro {
			proEnt = &list[i]
		}
	}
	if proEnt == nil || proEnt.EndsAt == nil || proEnt.EndsAt.Unix() != newEnd {
		t.Fatalf("renewal did not extend: %+v", proEnt)
	}
	if mine, _ = b.Mine(ctx, seller); len(mine.Purchases) != 3 {
		t.Fatalf("purchases = %d, want 3", len(mine.Purchases))
	}
	billingWebhook(t, b, "customer.subscription.deleted", map[string]any{"id": "sub_" + suffix, "status": "canceled"})
	if has, _ := ents.Has(ctx, seller, pro, UserSubject()); has {
		t.Fatal("cancelled subscription still grants")
	}

	// Admin grants and revokes, audited.
	g, err := ents.Grant(ctx, admin, GrantInput{UserID: other, ProductKey: pro, SubjectType: "user"})
	if err != nil || g.Source != "admin" {
		t.Fatalf("grant: %v %+v", err, g)
	}
	if has, _ := ents.Has(ctx, other, pro, UserSubject()); !has {
		t.Fatal("grant not active")
	}
	if _, err := ents.Revoke(ctx, admin, g.ID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, errOf(ents.Revoke(ctx, admin, g.ID)), "CONFLICT")
	if has, _ := ents.Has(ctx, other, pro, UserSubject()); has {
		t.Fatal("revoked grant still active")
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action LIKE 'billing.%'`, admin).Scan(&audits)
	if audits < 4 {
		t.Fatalf("audit rows = %d", audits)
	}

	// Unsigned webhooks are refused once a secret is configured.
	signed := NewBillingService(pool, nil, BillingOptions{WebhookSecret: "whsec_x"})
	wantCode(t, signed.HandleWebhook(ctx, []byte(`{"id":"evt_x","type":"charge.refunded"}`), "t=1,v1=00"), "UNAUTHORIZED")
}

func errOf[T any](_ T, err error) error { return err }

func TestSafeReturnPath(t *testing.T) {
	for in, want := range map[string]string{
		"/studio/listings/1": "/studio/listings/1", "//evil.test": "", "https://evil.test": "", "": "", `/\evil`: "",
	} {
		if got := safeReturnPath(in); got != want {
			t.Errorf("safeReturnPath(%q) = %q, want %q", in, got, want)
		}
	}
}
