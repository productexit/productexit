package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// fakeEscrowCom is a minimal Escrow.com API. Created transactions echo the
// request; the test then moves their state.
type fakeEscrowCom struct {
	mu      sync.Mutex
	nextID  int64
	txs     map[int64]map[string]any
	byRef   map[string]int64
	creates int
}

func newFakeEscrowCom() *fakeEscrowCom {
	return &fakeEscrowCom{nextID: 9000, txs: map[int64]map[string]any{}, byRef: map[string]int64{}}
}

func (f *fakeEscrowCom) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if user, _, ok := r.BasicAuth(); !ok || user != "api@productexit.test" {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/transaction":
		raw, _ := io.ReadAll(r.Body)
		var tx map[string]any
		if err := json.Unmarshal(raw, &tx); err != nil {
			http.Error(w, `{}`, http.StatusBadRequest)
			return
		}
		f.creates++
		f.nextID++
		tx["id"] = f.nextID
		tx["is_cancelled"] = false
		for _, p := range tx["parties"].([]any) {
			p := p.(map[string]any)
			p["agreed"] = p["role"] == "broker" // the initiator agrees by creating
			if p["customer"] == "me" {
				p["customer"] = "api@productexit.test"
			}
		}
		for _, it := range tx["items"].([]any) {
			for _, sc := range it.(map[string]any)["schedule"].([]any) {
				sc.(map[string]any)["status"] = map[string]any{}
			}
		}
		f.txs[f.nextID] = tx
		f.byRef[tx["reference"].(string)] = f.nextID
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(tx)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/reference/"):
		id, ok := f.byRef[strings.TrimPrefix(r.URL.Path, "/transaction/reference/")]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(f.txs[id])
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/"):
		var id int64
		_, _ = fmt.Sscan(strings.TrimPrefix(r.URL.Path, "/transaction/"), &id)
		tx, ok := f.txs[id]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(tx)
	default:
		http.Error(w, `{}`, http.StatusNotFound)
	}
}

func (f *fakeEscrowCom) tx(id string) map[string]any {
	var n int64
	_, _ = fmt.Sscan(id, &n)
	return f.txs[n]
}

// agree marks the buyer and seller as agreed.
func (f *fakeEscrowCom) agree(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.tx(id)["parties"].([]any) {
		p.(map[string]any)["agreed"] = true
	}
}

// setAsset sets the status flags on the asset item's schedule.
func (f *fakeEscrowCom) setAsset(id string, status map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, it := range f.tx(id)["items"].([]any) {
		it := it.(map[string]any)
		if it["type"] == "broker_fee" {
			continue
		}
		for _, sc := range it["schedule"].([]any) {
			sc.(map[string]any)["status"] = status
		}
	}
}

func (f *fakeEscrowCom) set(id, key string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tx(id)[key] = value
}

// dealAwaitingFunding opens a deal between seller and buyer with every
// agreement signed.
func dealAwaitingFunding(t *testing.T, pool *pgxpool.Pool, seller, buyer uuid.UUID, amountCents int64, currency string) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	listingID := publishedListing(t, pool, seller, models.ListingUnderOffer)
	var offerID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, $3, $4, 'accepted') RETURNING id`, listingID, buyer, amountCents, currency).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	dealID, err := repos.CreateDeal(ctx, pool, repos.NewDeal{
		ListingID: listingID, OfferID: &offerID, BuyerID: buyer, SellerID: seller,
		AmountCents: amountCents, AskingPriceCents: amountCents, Currency: currency,
		FeeBps: 500, InspectionDays: 7,
	}, []repos.NewHandoverItem{{Kind: "github_repo", Code: "GH", Title: "GitHub repository"}})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE deal_agreements SET body = 'Agreement text', buyer_signed_at = now(), seller_signed_at = now()
		WHERE deal_id = $1`, dealID)
	exec(t, pool, `UPDATE deals SET status = 'awaiting_funding', agreements_signed_at = now() WHERE id = $1`, dealID)
	return dealID
}

func TestEscrowNotConfigured(t *testing.T) {
	deals := NewDealService(nil)
	svc := NewEscrowService(nil, nil, deals, EscrowOptions{})
	_, err := svc.Start(t.Context(), uuid.Nil, uuid.Nil)
	wantCode(t, err, "UNAVAILABLE")
	if ok, _ := deals.escrow(); ok {
		t.Fatal("escrow should be unavailable without a client")
	}

	prod := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{Production: true})
	wantCode(t, prod.HandleWebhook(t.Context(), "", []byte(`{}`)), "UNAUTHORIZED")
	withToken := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{WebhookToken: "right-token-right-token-1"})
	wantCode(t, withToken.HandleWebhook(t.Context(), "wrong", []byte(`{}`)), "UNAUTHORIZED")
}

func TestEscrowWebhookTokenRotation(t *testing.T) {
	const cur, prev = "new-token-new-token-new-token-1", "old-token-old-token-old-token-1"
	// No client, so an accepted token returns nil without touching the database.
	rotating := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{Production: true}).
		WithSettings(mapSettings{"ESCROW_WEBHOOK_TOKEN": cur, "ESCROW_WEBHOOK_TOKEN_PREVIOUS": prev})
	for _, tok := range []string{cur, prev} {
		if err := rotating.HandleWebhook(t.Context(), tok, []byte(`{}`)); err != nil {
			t.Fatalf("token accepted during rotation: %v", err)
		}
	}
	wantCode(t, rotating.HandleWebhook(t.Context(), "wrong", []byte(`{}`)), "UNAUTHORIZED")
	wantCode(t, rotating.HandleWebhook(t.Context(), "", []byte(`{}`)), "UNAUTHORIZED")

	done := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{Production: true}).
		WithSettings(mapSettings{"ESCROW_WEBHOOK_TOKEN": cur})
	wantCode(t, done.HandleWebhook(t.Context(), prev, []byte(`{}`)), "UNAUTHORIZED")
	if err := done.HandleWebhook(t.Context(), cur, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	// A previous token alone never opens the endpoint.
	onlyPrev := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{Production: true}).
		WithSettings(mapSettings{"ESCROW_WEBHOOK_TOKEN_PREVIOUS": prev})
	wantCode(t, onlyPrev.HandleWebhook(t.Context(), prev, []byte(`{}`)), "UNAUTHORIZED")
	if webhookTokenMatches("", cur, "") {
		t.Fatal("an empty token must not match an empty previous token")
	}
}

func TestEscrowSettingsPickSandbox(t *testing.T) {
	settings := mapSettings{"ESCROW_API_EMAIL": "api@productexit.test", "ESCROW_API_KEY": "113;k"}
	dev := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{}).WithSettings(settings)
	if c, web, _ := dev.config(); c == nil || web != escrowcom.SandboxWeb {
		t.Fatalf("dev config = %v %s", c, web)
	}
	prod := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{Production: true}).WithSettings(settings)
	if c, web, _ := prod.config(); c == nil || web != escrowcom.ProductionWeb {
		t.Fatalf("prod config = %v %s", c, web)
	}
	none := NewEscrowService(nil, nil, NewDealService(nil), EscrowOptions{}).WithSettings(mapSettings{"ESCROW_API_KEY": "k"})
	if c, _, _ := none.config(); c != nil {
		t.Fatal("a key without an email must not enable escrow")
	}
}

type mapSettings map[string]string

func (m mapSettings) Get(key string) string { return m[key] }

func TestEscrowFundingFlow(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, buyer, other)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")

	const token = "escrow-webhook-token-for-tests"
	deals := NewDealService(pool)
	svc := NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), deals, EscrowOptions{
		WebBase: escrowcom.SandboxWeb, WebhookToken: token,
	})

	// Only the buyer opens escrow, and strangers can't learn the deal exists.
	_, err := svc.Start(ctx, seller, dealID)
	wantCode(t, err, "FORBIDDEN")
	_, err = svc.Start(ctx, other, dealID)
	wantCode(t, err, "NOT_FOUND")
	_, err = svc.Refresh(ctx, other, dealID)
	wantCode(t, err, "NOT_FOUND")

	d, err := svc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if !d.EscrowAvailable || d.Escrow == nil || d.Escrow.Status != models.EscrowPending || d.Status != models.DealAwaitingFunding ||
		d.Escrow.Reference != d.Reference || !strings.HasPrefix(d.Escrow.URL, escrowcom.SandboxWeb+"/") {
		t.Fatalf("after start: %+v %+v", d.Status, d.Escrow)
	}
	txID := d.Escrow.TransactionID
	sent := fake.tx(txID)
	items := sent["items"].([]any)
	if len(items) != 2 || items[1].(map[string]any)["type"] != "broker_fee" {
		t.Fatalf("items = %v", items)
	}
	fee := items[1].(map[string]any)["schedule"].([]any)[0].(map[string]any)
	if fee["amount"] != "2250.00" {
		t.Fatalf("broker fee = %v", fee)
	}
	if _, err := svc.Start(ctx, buyer, dealID); err == nil {
		t.Fatal("a second transaction must not open")
	}

	// Agreement and funding arrive by webhook; the body only names the transaction.
	fake.agree(txID)
	wantCode(t, svc.HandleWebhook(ctx, "nope", []byte(`{"transaction_id":`+txID+`}`)), "UNAUTHORIZED")
	if err := svc.HandleWebhook(ctx, token, []byte(`{"event":"agree","transaction_id":`+txID+`}`)); err != nil {
		t.Fatal(err)
	}
	d, _ = deals.Get(ctx, buyer, dealID)
	if !d.Escrow.BuyerAgreed || !d.Escrow.SellerAgreed || d.Status != models.DealAwaitingFunding {
		t.Fatalf("after agree: %s %+v", d.Status, d.Escrow)
	}

	fake.setAsset(txID, map[string]any{"secured": true})
	if d, err = svc.Refresh(ctx, seller, dealID); err != nil {
		t.Fatal(err)
	}
	if d.Status != models.DealHandover || d.FundedAt == nil || d.Escrow.Status != models.EscrowFunded || d.EscrowHeldCents != 4_500_000 {
		t.Fatalf("after funding: %s %+v", d.Status, d.Escrow)
	}
	// Syncing again changes nothing.
	if d, err = svc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealHandover {
		t.Fatalf("resync: %v %s", err, d.Status)
	}
	funded := 0
	for _, a := range d.Activity {
		if a.Kind == models.EventFunded {
			funded++
		}
	}
	if funded != 1 {
		t.Fatalf("funded events = %d", funded)
	}

	// Release completes the deal and sells the listing.
	fake.setAsset(txID, map[string]any{"secured": true, "disbursed_to_beneficiary": true})
	svc.SyncOpen(ctx, d.CreatedAt.AddDate(1, 0, 0))
	if d, _ = deals.Get(ctx, seller, dealID); d.Status != models.DealCompleted || d.CompletedAt == nil ||
		d.Escrow.Status != models.EscrowReleased || d.EscrowHeldCents != 0 {
		t.Fatalf("after release: %s %+v", d.Status, d.Escrow)
	}
	var listingStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1`, d.ListingID).Scan(&listingStatus); err != nil ||
		listingStatus != models.ListingSold {
		t.Fatalf("listing status = %s, %v", listingStatus, err)
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE entity = 'deal' AND entity_id = $1 AND action LIKE 'deal.escrow_%'`,
		dealID.String()).Scan(&audits)
	if audits != 3 {
		t.Fatalf("escrow audit entries = %d, want started, funded, released", audits)
	}
}

func TestEscrowCancelRestartAndMismatch(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 100_000, "USD")
	deals := NewDealService(pool)
	svc := NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), deals, EscrowOptions{})

	d, err := svc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	first := d.Escrow.TransactionID

	// Cancelled before anyone paid: the deal waits for a new transaction.
	fake.set(first, "is_cancelled", true)
	if d, err = svc.Refresh(ctx, buyer, dealID); err != nil || d.Escrow.Status != models.EscrowCancelled ||
		d.Status != models.DealAwaitingFunding {
		t.Fatalf("after cancel: %v %s %+v", err, d.Status, d.Escrow)
	}
	d, err = svc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	second := d.Escrow.TransactionID
	if second == first || d.Escrow.Reference != d.Reference+"-2" {
		t.Fatalf("restart: %+v", d.Escrow)
	}

	// A transaction whose price was changed on Escrow.com never funds the deal.
	fake.mu.Lock()
	asset := fake.tx(second)["items"].([]any)[0].(map[string]any)
	asset["schedule"].([]any)[0].(map[string]any)["amount"] = "1.00"
	fake.mu.Unlock()
	fake.setAsset(second, map[string]any{"secured": true})
	if d, err = svc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealAwaitingFunding || d.Escrow.Status != models.EscrowPending {
		t.Fatalf("mismatched amount funded the deal: %v %s %+v", err, d.Status, d.Escrow)
	}

	// A refund closes the deal whatever the amount.
	fake.setAsset(second, map[string]any{"secured": true, "disbursed_to_payer": true})
	if d, err = svc.Refresh(ctx, buyer, dealID); err != nil || d.Status != models.DealRefunded || d.Escrow.Status != models.EscrowRefunded {
		t.Fatalf("after refund: %v %s %+v", err, d.Status, d.Escrow)
	}
	if fake.creates != 2 {
		t.Fatalf("creates = %d", fake.creates)
	}
}

func TestEscrowAdoptsTransactionFromFailedCommit(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 250_000, "EUR")
	client := escrowcom.New("api@productexit.test", "113;key", srv.URL)
	svc := NewEscrowService(pool, client, NewDealService(pool), EscrowOptions{})

	// The transaction exists on Escrow.com but was never recorded here.
	d, err := svc.deals.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	buyerEmail, sellerEmail, _ := repos.DealPartyEmails(ctx, pool, dealID)
	if _, err := client.Create(ctx, escrowcom.NewTransaction{
		Reference: d.Reference, Currency: "EUR", BuyerEmail: buyerEmail, SellerEmail: sellerEmail,
		ItemTitle: "x", AmountCents: 250_000, BrokerFeeCents: 12_500,
	}); err != nil {
		t.Fatal(err)
	}
	if d, err = svc.Start(ctx, buyer, dealID); err != nil || d.Escrow == nil {
		t.Fatalf("adopt: %v", err)
	}
	if fake.creates != 1 {
		t.Fatalf("Start created a duplicate transaction (creates = %d)", fake.creates)
	}
	if got := fake.tx(d.Escrow.TransactionID)["currency"]; got != "euro" {
		t.Fatalf("currency = %v", got)
	}
}
