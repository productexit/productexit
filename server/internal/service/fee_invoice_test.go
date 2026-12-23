package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// forgetfulStripe keeps invoices but no idempotency keys, as Stripe does once
// they expire (after a day at the earliest).
type forgetfulStripe struct {
	mu       sync.Mutex
	invoices []*stripeInvoice
	failOn   string // a path suffix that answers 500
	sent     int
}

type stripeInvoice struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Metadata map[string]string `json:"metadata"`
	Lines    struct {
		Data []map[string]any `json:"data"`
	} `json:"lines"`
}

func (f *forgetfulStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = r.ParseForm()
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	if f.failOn != "" && r.Method == http.MethodPost && strings.HasSuffix(path, f.failOn) {
		http.Error(w, `{"error":{"message":"down"}}`, http.StatusInternalServerError)
		return
	}
	find := func(id string) *stripeInvoice {
		i := slices.IndexFunc(f.invoices, func(in *stripeInvoice) bool { return in.ID == id })
		return f.invoices[i]
	}
	var out any = map[string]any{"id": "x"}
	switch {
	case path == "/customers":
		out = map[string]any{"id": "cus_" + uuid.NewString()}
	case path == "/invoices" && r.Method == http.MethodGet:
		// One per page, newest first, to check that paging works.
		list := slices.Clone(f.invoices)
		slices.Reverse(list)
		if after := r.Form.Get("starting_after"); after != "" {
			list = list[slices.IndexFunc(list, func(in *stripeInvoice) bool { return in.ID == after })+1:]
		}
		out = map[string]any{"data": list[:min(1, len(list))], "has_more": len(list) > 1}
	case path == "/invoices":
		in := &stripeInvoice{ID: fmt.Sprintf("in_%s_%d", uuid.NewString()[:8], len(f.invoices)), Status: "draft", Metadata: metadataOf(r.Form)}
		in.Lines.Data = []map[string]any{}
		f.invoices = append(f.invoices, in)
		out = in
	case path == "/invoiceitems":
		in := find(r.Form.Get("invoice"))
		in.Lines.Data = append(in.Lines.Data, map[string]any{"amount": r.Form.Get("amount")})
	case strings.HasSuffix(path, "/finalize"):
		find(strings.Split(path, "/")[2]).Status = "open"
	case strings.HasSuffix(path, "/send"):
		f.sent++
	case strings.HasSuffix(path, "/pay"):
		find(strings.Split(path, "/")[2]).Status = "paid"
	}
	_ = json.NewEncoder(w).Encode(out)
}

func metadataOf(form url.Values) map[string]string {
	out := map[string]string{}
	for k, v := range form {
		if name, ok := strings.CutPrefix(k, "metadata["); ok {
			out[strings.TrimSuffix(name, "]")] = v[0]
		}
	}
	return out
}

// However far an earlier attempt got, trying again finishes the same invoice
// with the fee on it once.
func TestFeeInvoiceRetryNeverMakesASecondInvoice(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	for _, step := range []string{"/invoices", "/invoiceitems", "/finalize", "/send", "/pay"} {
		for _, kind := range []string{"broker_fee", "seller_note_fee"} {
			if (kind == "broker_fee" && step == "/send") || (kind == "seller_note_fee" && step == "/pay") {
				continue
			}
			t.Run(kind+step, func(t *testing.T) {
				deal, _, user, _ := earnoutDeal(t, pool, "2025-09-20")
				t.Cleanup(func() {
					exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, deal)
					exec(t, pool, `DELETE FROM billing_customers WHERE user_id = $1`, user)
				})
				exec(t, pool, `INSERT INTO deal_fee_receivables (deal_id, seller_id, amount_cents, currency) VALUES ($1, $2, 5000, 'USD')`, deal, user)
				// Another invoice of theirs, which isn't this fee.
				fake := &forgetfulStripe{failOn: step, invoices: []*stripeInvoice{{ID: "in_other", Status: "paid", Metadata: map[string]string{"deal_id": uuid.NewString(), "kind": kind}}}}
				srv := httptest.NewServer(fake)
				defer srv.Close()
				client := stripebilling.New("sk_test_fee", srv.URL+"/v1")
				svc := NewDealStructuresService(pool, quietAuth(t, pool)).WithBilling(NewBillingService(pool, client, BillingOptions{}))
				bill := func() error {
					if kind == "broker_fee" {
						return svc.issueBrokerFee(ctx, client, repos.BrokerFeeRow{DealID: deal, SellerID: user, AmountCents: 100_000, Currency: "USD", FeeBps: 500})
					}
					return svc.billFee(ctx, client, repos.FeeReceivableRow{DealID: deal, SellerID: user, AmountCents: 5_000, Currency: "USD"})
				}
				if err := bill(); err == nil {
					t.Fatal("the first attempt should fail")
				}
				fake.failOn = ""
				if err := bill(); err != nil {
					t.Fatal(err)
				}
				if len(fake.invoices) != 2 {
					t.Fatalf("invoices for this fee = %d; want 1", len(fake.invoices)-1)
				}
				in := fake.invoices[1]
				if len(in.Lines.Data) != 1 || in.Lines.Data[0]["amount"] != "5000" {
					t.Errorf("lines = %v; want the fee once", in.Lines.Data)
				}
				want := "open"
				if kind == "broker_fee" {
					want = "paid"
				} else if fake.sent != 1 {
					t.Errorf("sent %d times; want once", fake.sent)
				}
				if in.Status != want {
					t.Errorf("status = %s; want %s", in.Status, want)
				}
			})
		}
	}
}
