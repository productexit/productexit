package paddle

import "testing"

func TestMapSubscriptionAndPayments(t *testing.T) {
	s, ok := MapSubscription([]byte(`{"id":"sub_1","status":"canceled","customer_id":"ctm_1","currency_code":"eur",
	  "started_at":"2025-01-05T00:00:00Z","canceled_at":"2025-06-05T00:00:00Z",
	  "items":[{"status":"active","quantity":2,"price":{"unit_price":{"amount":"1200"},"billing_cycle":{"interval":"year","frequency":1}}},
	           {"status":"active","quantity":1,"price":{"unit_price":{"amount":"500"},"billing_cycle":null}}]}`))
	if !ok || s.Currency != "EUR" || s.End == nil || len(s.Items) != 1 || s.Items[0].UnitAmount != 1200 || s.Items[0].Quantity != 2 || s.Items[0].Interval != "year" {
		t.Fatalf("sub = %+v ok=%v", s, ok)
	}
	if _, ok := MapSubscription([]byte(`{"id":""}`)); ok {
		t.Fatal("empty id mapped")
	}
	p, ok := MapTransaction([]byte(`{"status":"completed","currency_code":"USD","billed_at":"2025-02-01T00:00:00Z","details":{"totals":{"total":"1200","tax":"200"}}}`))
	if !ok || p.Cents != 1000 || p.Refund {
		t.Fatalf("payment = %+v", p)
	}
	if _, ok := MapTransaction([]byte(`{"status":"billed","details":{"totals":{"total":"1200","tax":"0"}}}`)); ok {
		t.Fatal("unpaid transaction counted")
	}
	r, ok := MapRefund([]byte(`{"action":"refund","status":"approved","currency_code":"USD","created_at":"2025-03-01T00:00:00Z","totals":{"total":"600","tax":"100"}}`))
	if !ok || !r.Refund || r.Cents != 500 {
		t.Fatalf("refund = %+v", r)
	}
	if _, ok := MapRefund([]byte(`{"action":"refund","status":"pending_approval","totals":{"total":"600"}}`)); ok {
		t.Fatal("pending refund counted")
	}
}
