package lemonsqueezy

import (
	"encoding/json"
	"testing"
)

func res(id, attrs string) resource { return resource{ID: id, Attributes: json.RawMessage(attrs)} }

func TestMapSubscription(t *testing.T) {
	variants := map[string]variant{"9": {Price: 2900, IsSubscription: true, Interval: "month", IntervalCount: 1}}
	stores := map[string]string{"7": "usd"}
	s, ok := MapSubscription(res("1", `{"store_id":7,"customer_id":5,"variant_id":9,"status":"cancelled","created_at":"2025-01-05T00:00:00.000000Z",
	  "ends_at":"2025-06-05T00:00:00.000000Z","first_subscription_item":{"quantity":3}}`), variants, stores)
	if !ok || s.Items[0].UnitAmount != 2900 || s.Items[0].Quantity != 3 || s.End == nil || s.End.Month() != 6 || s.Currency != "usd" {
		t.Fatalf("sub = %+v ok=%v", s, ok)
	}
	if _, ok := MapSubscription(res("2", `{"store_id":7,"variant_id":9,"status":"active","test_mode":true,"created_at":"2025-01-05T00:00:00.000000Z"}`), variants, stores); ok {
		t.Fatal("test mode subscription mapped")
	}
	if _, ok := MapSubscription(res("3", `{"store_id":7,"variant_id":99,"status":"active","created_at":"2025-01-05T00:00:00.000000Z"}`), variants, stores); ok {
		t.Fatal("unknown variant mapped")
	}
}

func TestMapOrderAndInvoice(t *testing.T) {
	ps := MapOrder(res("1", `{"currency":"usd","status":"partial_refund","total":1200,"tax":200,"refunded_amount":300,"created_at":"2025-02-01T00:00:00.000000Z"}`))
	if len(ps) != 2 || ps[0].Cents != 1000 || ps[0].Refund || ps[1].Cents != 300 || !ps[1].Refund {
		t.Fatalf("order payments = %+v", ps)
	}
	if got := MapOrder(res("2", `{"currency":"usd","status":"pending","total":1200,"created_at":"2025-02-01T00:00:00.000000Z"}`)); len(got) != 0 {
		t.Fatalf("pending order = %+v", got)
	}
	if got := MapInvoice(res("3", `{"billing_reason":"initial","currency":"usd","status":"paid","total":1200,"created_at":"2025-02-01T00:00:00.000000Z"}`)); len(got) != 0 {
		t.Fatalf("initial invoice counted twice: %+v", got)
	}
	if got := MapInvoice(res("4", `{"billing_reason":"renewal","currency":"usd","status":"paid","total":1200,"tax":0,"created_at":"2025-02-01T00:00:00.000000Z"}`)); len(got) != 1 {
		t.Fatalf("renewal = %+v", got)
	}
	if got := MapOrder(res("5", `{"currency":"usd","status":"paid","total":1200,"test_mode":true,"created_at":"2025-02-01T00:00:00.000000Z"}`)); len(got) != 0 {
		t.Fatal("test order counted")
	}
}
