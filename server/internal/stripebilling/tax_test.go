package stripebilling

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// With automatic tax on, Checkout must ask for a billing address and a VAT ID,
// because Stripe Tax can't work out the tax without them. With it off, neither is sent.
func TestCheckoutCollectsTaxDetailsOnlyWhenAutomaticTaxIsOn(t *testing.T) {
	c, calls := fakeCheckout(t)
	ctx := context.Background()
	if _, err := c.CreateCheckoutSession(ctx, CheckoutParams{CustomerID: "cus_1", PriceID: "price_1", AutomaticTax: true}); err != nil {
		t.Fatal(err)
	}
	form := (*calls)[len(*calls)-1].form
	for key, want := range map[string]string{
		"automatic_tax[enabled]":     "true",
		"billing_address_collection": "required",
		"tax_id_collection[enabled]": "true",
		"customer_update[address]":   "auto",
	} {
		if got := form.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}

	if _, err := c.CreateCheckoutSession(ctx, CheckoutParams{CustomerID: "cus_1", PriceID: "price_1"}); err != nil {
		t.Fatal(err)
	}
	form = (*calls)[len(*calls)-1].form
	for _, key := range []string{"automatic_tax[enabled]", "billing_address_collection", "tax_id_collection[enabled]"} {
		if form.Has(key) {
			t.Errorf("%s must not be sent when automatic tax is off", key)
		}
	}
}

func TestPayInvoiceOutOfBandMarksPaidWithoutCharging(t *testing.T) {
	c, calls := fakeStripe(t)
	if err := c.PayInvoiceOutOfBand(context.Background(), "in_9", "key-1"); err != nil {
		t.Fatal(err)
	}
	got := (*calls)[len(*calls)-1]
	if got.path != "/v1/invoices/in_9/pay" || got.form.Get("paid_out_of_band") != "true" || got.idem != "key-1" {
		t.Errorf("call = %+v", got)
	}
}

// fakeCheckout answers with a checkout session, which needs an id and a URL.
func fakeCheckout(t *testing.T) (*Client, *[]recorded) {
	t.Helper()
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		calls = append(calls, recorded{r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"), form})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_1","url":"https://checkout.stripe.com/c/pay/cs_1"}`))
	}))
	t.Cleanup(srv.Close)
	return New("sk_test", srv.URL+"/v1"), &calls
}
