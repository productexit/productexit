package stripebilling

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type recorded struct {
	method, path, idem string
	form               url.Values
}

func fakeStripe(t *testing.T) (*Client, *[]recorded) {
	t.Helper()
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		calls = append(calls, recorded{r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"), form})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"in_123"}`))
	}))
	t.Cleanup(srv.Close)
	return New("sk_test", srv.URL+"/v1"), &calls
}

func TestInvoiceCallsSendTheRightFormAndKeys(t *testing.T) {
	c, calls := fakeStripe(t)
	ctx := context.Background()

	id, err := c.CreateInvoice(ctx, "cus_1", "usd", 14, false, map[string]string{"deal_id": "d1"}, "fee-invoice-d1")
	if err != nil || id != "in_123" {
		t.Fatalf("CreateInvoice = %q, %v", id, err)
	}
	if err := c.CreateInvoiceItem(ctx, "cus_1", id, 4500, "usd", "fee", "fee-item-d1"); err != nil {
		t.Fatal(err)
	}
	if err := c.FinalizeInvoice(ctx, id, "fee-finalize-d1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SendInvoice(ctx, id, "fee-send-d1"); err != nil {
		t.Fatal(err)
	}

	got := *calls
	if len(got) != 4 {
		t.Fatalf("got %d requests, want 4", len(got))
	}
	inv := got[0]
	if inv.path != "/v1/invoices" || inv.idem != "fee-invoice-d1" {
		t.Errorf("create invoice: path %q key %q", inv.path, inv.idem)
	}
	for k, want := range map[string]string{"customer": "cus_1", "collection_method": "send_invoice",
		"days_until_due": "14", "auto_advance": "false", "currency": "usd", "metadata[deal_id]": "d1"} {
		if inv.form.Get(k) != want {
			t.Errorf("invoice %s = %q, want %q", k, inv.form.Get(k), want)
		}
	}
	item := got[1]
	if item.path != "/v1/invoiceitems" || item.form.Get("invoice") != "in_123" || item.form.Get("amount") != "4500" {
		t.Errorf("invoice item: path %q form %v", item.path, item.form)
	}
	if got[2].path != "/v1/invoices/in_123/finalize" || got[3].path != "/v1/invoices/in_123/send" {
		t.Errorf("finalize and send paths: %q, %q", got[2].path, got[3].path)
	}
}
