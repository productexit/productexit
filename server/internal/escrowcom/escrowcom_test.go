package escrowcom

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAmountAndParseCents(t *testing.T) {
	for cents, want := range map[int64]string{0: "0.00", 5: "0.05", 100: "1.00", 4_500_000: "45000.00", 123_456_789: "1234567.89"} {
		if got := Amount(cents); got != want {
			t.Errorf("Amount(%d) = %s, want %s", cents, got, want)
		}
		back, err := ParseCents(want)
		if err != nil || back != cents {
			t.Errorf("ParseCents(%s) = %d, %v", want, back, err)
		}
	}
	for in, want := range map[string]int64{"1000": 100_000, "1000.5": 100_050, "0.1": 10} {
		if got, err := ParseCents(in); err != nil || got != want {
			t.Errorf("ParseCents(%s) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "1.234", "-1.00", "abc", ".5", "1.-1"} {
		if _, err := ParseCents(bad); err == nil {
			t.Errorf("ParseCents(%q) should fail", bad)
		}
	}
	var c struct{ A, B Cents }
	if err := json.Unmarshal([]byte(`{"A":"1000.00","B":12.5}`), &c); err != nil || c.A != 100_000 || c.B != 1250 {
		t.Fatalf("Cents = %+v, %v", c, err)
	}
}

func TestBody(t *testing.T) {
	tx := NewTransaction{
		Reference: "SLB-2041", Description: "SLB-2041: sale", Currency: "USD",
		BuyerEmail: "b@example.com", SellerEmail: "s@example.com",
		ItemTitle: "Flowtest", ItemDescription: "All of it", AmountCents: 4_500_000, BrokerFeeCents: 225_000,
		InspectionDays: 45, EscrowFeePayer: FeePayerSplit,
	}
	body, err := tx.Body()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(body)
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["currency"] != "usd" || got["reference"] != "SLB-2041" {
		t.Fatalf("body = %s", raw)
	}
	parties := got["parties"].([]any)
	if len(parties) != 3 || parties[0].(map[string]any)["role"] != "broker" || parties[0].(map[string]any)["customer"] != "me" {
		t.Fatalf("parties = %v", parties)
	}
	items := got["items"].([]any)
	asset, fee := items[0].(map[string]any), items[1].(map[string]any)
	if asset["type"] != "general_merchandise" || asset["inspection_period"] != float64(30*86400) || asset["shipping_type"] != "no_shipping" {
		t.Fatalf("asset = %v", asset)
	}
	sched := asset["schedule"].([]any)[0].(map[string]any)
	if sched["amount"] != "45000.00" || sched["payer_customer"] != "b@example.com" || sched["beneficiary_customer"] != "s@example.com" {
		t.Fatalf("asset schedule = %v", sched)
	}
	if fee["type"] != "broker_fee" || fee["parent_reference"] != "asset" {
		t.Fatalf("fee = %v", fee)
	}
	feeSched := fee["schedule"].([]any)[0].(map[string]any)
	if feeSched["amount"] != "2250.00" || feeSched["payer_customer"] != "s@example.com" || feeSched["beneficiary_customer"] != "me" {
		t.Fatalf("fee schedule = %v", feeSched)
	}
	if !strings.Contains(string(raw), `"split":0.5`) {
		t.Fatalf("split fees missing: %s", raw)
	}

	// The buyer paying the whole escrow fee sends no fee schedule.
	tx.EscrowFeePayer = FeePayerBuyer
	raw, _ = json.Marshal(must(tx.Body()))
	if strings.Contains(string(raw), `"fees"`) {
		t.Fatalf("buyer-pays should send no fees: %s", raw)
	}

	for _, bad := range []NewTransaction{
		{Reference: "SLB-1", Currency: "JPY", AmountCents: 100},
		{Reference: "SLB-1", Currency: "USD", AmountCents: 100, BrokerFeeCents: 100},
		{Reference: strings.Repeat("x", 25), Currency: "USD", AmountCents: 100},
		{Reference: "SLB-1", Currency: "USD", AmountCents: 100, EscrowFeePayer: "nobody"},
	} {
		if _, err := bad.Body(); err == nil {
			t.Errorf("Body(%+v) should fail", bad)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestState(t *testing.T) {
	raw := `{"id":190202,"parties":[
		{"customer":"me@platform.com","role":"broker","agreed":true},
		{"customer":"B@Example.com","role":"buyer","agreed":true},
		{"customer":"s@example.com","role":"seller","agreed":false}],
	  "items":[
		{"id":1,"type":"general_merchandise","status":{"shipped":true},
		 "schedule":[{"amount":"45000.00","payer_customer":"b@example.com","beneficiary_customer":"s@example.com","status":{"secured":true}}]},
		{"id":2,"type":"broker_fee",
		 "schedule":[{"amount":"2250.00","payer_customer":"s@example.com","beneficiary_customer":"me","status":{"secured":false}}]}]}`
	var tx Transaction
	if err := json.Unmarshal([]byte(raw), &tx); err != nil {
		t.Fatal(err)
	}
	st := tx.State("b@example.com", "s@example.com")
	if !st.PartiesMatch || !st.BuyerAgreed || st.SellerAgreed || !st.Funded || st.Released || st.Refunded ||
		!st.Shipped || st.Received || st.AmountCents != 4_500_000 {
		t.Fatalf("state = %+v", st)
	}
	if st.BrokerFeeCents != 225_000 || !st.BrokerFeeFromSeller || st.CurrencyIs("USD") {
		t.Fatalf("fee or currency = %+v", st)
	}
	for from, check := range map[string]func(State) bool{
		`"payer_customer":"s@example.com","beneficiary_customer":"me"`:            func(s State) bool { return s.BrokerFeeCents == 225_000 && s.BrokerFeeFromSeller },
		`"payer_customer":"b@example.com","beneficiary_customer":"me"`:            func(s State) bool { return s.BrokerFeeCents == 225_000 && !s.BrokerFeeFromSeller },
		`"payer_customer":"s@example.com","beneficiary_customer":"B@example.com"`: func(s State) bool { return s.BrokerFeeCents == 0 },
	} {
		var other Transaction
		body := strings.Replace(raw, `"payer_customer":"s@example.com","beneficiary_customer":"me"`, from, 1)
		if err := json.Unmarshal([]byte(strings.Replace(body, `"id":190202`, `"id":1,"currency":"USD"`, 1)), &other); err != nil {
			t.Fatal(err)
		}
		if s := other.State("b@example.com", "s@example.com"); !check(s) || !s.CurrencyIs("USD") || s.CurrencyIs("EUR") {
			t.Fatalf("%s: %+v", from, s)
		}
	}
	if tx.State("other@example.com", "s@example.com").PartiesMatch {
		t.Fatal("a different buyer must not match")
	}
	// ſ folds to s, and is another mailbox.
	if tx.State("b@example.com", "\u017f@example.com").PartiesMatch {
		t.Fatal("a lookalike seller must not match")
	}

	var released Transaction
	_ = json.Unmarshal([]byte(strings.ReplaceAll(raw, `"status":{"secured":true}`, `"status":{"disbursed_to_beneficiary":true}`)), &released)
	if st := released.State("b@example.com", "s@example.com"); !st.Released || !st.Funded {
		t.Fatalf("released = %+v", st)
	}
	var refunded Transaction
	_ = json.Unmarshal([]byte(strings.ReplaceAll(raw, `"status":{"secured":true}`, `"status":{"secured":true,"disbursed_to_payer":true}`)), &refunded)
	if st := refunded.State("b@example.com", "s@example.com"); !st.Refunded || st.Released {
		t.Fatalf("refunded = %+v", st)
	}
	if (Transaction{}).State("", "").Funded {
		t.Fatal("no schedules is not funded")
	}
}

func TestWebhookTransactionID(t *testing.T) {
	for body, want := range map[string]string{
		`{"event":"payment_received","transaction_id":190202}`:   "190202",
		`{"event_type":"transaction","transaction":{"id":"55"}}`: "55",
		`{"data":{"event":"complete","transaction_id":"77"}}`:    "77",
		`{"event":"complete","transaction":{"id":1.5}}`:          "",
		`not json`:                            "",
		`{"event":"complete"}`:                "",
		`{"transaction_id":"12; DROP TABLE"}`: "",
	} {
		got, ok := WebhookTransactionID([]byte(body))
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q %v", body, got, ok)
		}
	}
}

func TestClientAuthAndErrors(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		switch r.URL.Path {
		case "/transaction/reference/SLB-1":
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		case "/transaction":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"errors":["bad"]}`))
		default:
			_, _ = w.Write([]byte(`{"id":42,"is_cancelled":true}`))
		}
	}))
	defer srv.Close()
	c := New("api@example.com", "113;key", srv.URL)

	tx, err := c.Get(t.Context(), "42")
	if err != nil || tx.ID != 42 || !tx.IsCancelled || gotPath != "/transaction/42" {
		t.Fatalf("Get = %+v, %v, %s", tx, err, gotPath)
	}
	req, _ := http.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("api@example.com", "113;key")
	if gotAuth != req.Header.Get("Authorization") {
		t.Fatalf("auth header = %q", gotAuth)
	}
	if _, err := c.GetByReference(t.Context(), "SLB-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByReference err = %v", err)
	}
	_, err = c.Create(t.Context(), NewTransaction{Reference: "SLB-1", Currency: "USD", AmountCents: 100,
		BuyerEmail: "b@example.com", SellerEmail: "s@example.com"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("Create err = %v", err)
	}
}

func TestWebBase(t *testing.T) {
	if WebBaseFor(SandboxAPI) != SandboxWeb || WebBaseFor(ProductionAPI) != ProductionWeb {
		t.Fatal("web base")
	}
	if got := TransactionURL(SandboxWeb+"/", "190202"); got != "https://my.escrow-sandbox.com/transaction.asp?TID=190202" {
		t.Fatalf("url = %s", got)
	}
}
