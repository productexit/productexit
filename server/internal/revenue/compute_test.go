package revenue

import (
	"math/big"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }
func tp(t time.Time) *time.Time                { return &t }

type fixedFX map[string]float64

func (f fixedFX) Rate(from, to string, _ time.Time) (*big.Rat, bool) {
	if from == "EUR" && to == "USD" {
		r, ok := f["EUR"]
		if !ok {
			return nil, false
		}
		return new(big.Rat).SetFloat64(r), true
	}
	return nil, false
}

func monthly(amount int64) []Item {
	return []Item{{UnitAmount: amount, Quantity: 1, Interval: IntervalMonth, IntervalCount: 1}}
}

func find(t *testing.T, ms []MonthMetrics, period time.Time) MonthMetrics {
	t.Helper()
	for _, m := range ms {
		if m.Period.Equal(period) {
			return m
		}
	}
	t.Fatalf("no month %s", period.Format("2006-01"))
	return MonthMetrics{}
}

func TestMonthlyEquivalent(t *testing.T) {
	cases := []struct {
		name string
		item Item
		want *big.Rat
	}{
		{"monthly", Item{1000, 1, IntervalMonth, 1}, big.NewRat(1000, 1)},
		{"annual", Item{12000, 1, IntervalYear, 1}, big.NewRat(1000, 1)},
		{"quarterly", Item{3000, 1, IntervalMonth, 3}, big.NewRat(1000, 1)},
		{"seats", Item{500, 4, IntervalMonth, 1}, big.NewRat(2000, 1)},
		{"weekly", Item{1200, 1, IntervalWeek, 1}, big.NewRat(1200*52, 12)},
		{"annual, 1/12 of a cent kept exact", Item{1000, 1, IntervalYear, 1}, big.NewRat(1000, 12)},
		{"three months, 1/3 stays exact", Item{1000, 1, IntervalMonth, 3}, big.NewRat(1000, 3)},
		{"unknown interval", Item{1000, 1, "fortnight", 1}, big.NewRat(0, 1)},
	}
	for _, c := range cases {
		if got := MonthlyEquivalent(c.item); got.Cmp(c.want) != 0 {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSubscriptionMRR(t *testing.T) {
	at := day(2025, 6, 15)
	cases := []struct {
		name string
		s    Subscription
		want int64
	}{
		{"active", Subscription{Start: day(2025, 1, 1), Items: monthly(2000)}, 2000},
		{"annual plan", Subscription{Start: day(2025, 1, 1), Items: []Item{{UnitAmount: 120000, Quantity: 1, Interval: IntervalYear, IntervalCount: 1}}}, 10000},
		{"not started", Subscription{Start: day(2025, 7, 1), Items: monthly(2000)}, 0},
		{"cancelled earlier", Subscription{Start: day(2025, 1, 1), End: tp(day(2025, 5, 1)), Items: monthly(2000)}, 0},
		{"cancel at period end, still running", Subscription{Start: day(2025, 1, 1), End: tp(day(2025, 7, 1)), Items: monthly(2000)}, 2000},
		{"in trial", Subscription{Start: day(2025, 6, 1), TrialStart: tp(day(2025, 6, 1)), TrialEnd: tp(day(2025, 6, 30)), Items: monthly(2000)}, 0},
		{"trial over", Subscription{Start: day(2025, 5, 1), TrialStart: tp(day(2025, 5, 1)), TrialEnd: tp(day(2025, 5, 15)), Items: monthly(2000)}, 2000},
		{"incomplete", Subscription{Incomplete: true, Start: day(2025, 1, 1), Items: monthly(2000)}, 0},
		{"20% forever", Subscription{Start: day(2025, 1, 1), Items: monthly(2000), Discount: &Discount{PercentOff: 20, Start: day(2025, 1, 1)}}, 1600},
		{"100% off", Subscription{Start: day(2025, 1, 1), Items: monthly(2000), Discount: &Discount{PercentOff: 100, Start: day(2025, 1, 1)}}, 0},
		{"one-off coupon ignored", Subscription{Start: day(2025, 1, 1), Items: monthly(2000), Discount: &Discount{PercentOff: 50, Once: true, Start: day(2025, 1, 1)}}, 2000},
		{"repeating coupon expired", Subscription{Start: day(2025, 1, 1), Items: monthly(2000), Discount: &Discount{PercentOff: 50, Start: day(2025, 1, 1), End: tp(day(2025, 4, 1))}}, 2000},
		{"repeating coupon running", Subscription{Start: day(2025, 1, 1), Items: monthly(2000), Discount: &Discount{PercentOff: 50, Start: day(2025, 1, 1), End: tp(day(2025, 8, 1))}}, 1000},
		{"amount off on annual", Subscription{Start: day(2025, 1, 1), Items: []Item{{UnitAmount: 120000, Quantity: 1, Interval: IntervalYear, IntervalCount: 1}}, Discount: &Discount{AmountOff: 12000, Start: day(2025, 1, 1)}}, 9000},
		{"amount off cannot go negative", Subscription{Start: day(2025, 1, 1), Items: monthly(500), Discount: &Discount{AmountOff: 9000, Start: day(2025, 1, 1)}}, 0},
	}
	for _, c := range cases {
		if got := roundCents(subscriptionMRR(c.s, at)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSubscriptionMRRIsExactRational(t *testing.T) {
	at := day(2025, 6, 15)
	// $10.00 every 3 months is exactly 1000/3 cents a month; a float would
	// carry 333.33333333333331.
	s := Subscription{Start: day(2025, 1, 1), Items: []Item{{UnitAmount: 1000, Quantity: 1, Interval: IntervalMonth, IntervalCount: 3}}}
	if got := subscriptionMRR(s, at); got.Cmp(big.NewRat(1000, 3)) != 0 {
		t.Fatalf("got %v, want 1000/3", got)
	}
	// Three such subscriptions add up to exactly 1000 cents, with no drift.
	total := new(big.Rat)
	for i := 0; i < 3; i++ {
		total.Add(total, subscriptionMRR(s, at))
	}
	if total.Cmp(big.NewRat(1000, 1)) != 0 || roundCents(total) != 1000 {
		t.Fatalf("sum = %v, want exactly 1000", total)
	}
	// 33.33% off 1000 is exactly 667/1 * ... = 666.7 cents, rounded once.
	d := Subscription{Start: day(2025, 1, 1), Items: monthly(1000), Discount: &Discount{PercentOff: 33.33, Start: day(2025, 1, 1)}}
	if got := subscriptionMRR(d, at); got.Cmp(big.NewRat(6667, 10)) != 0 {
		t.Fatalf("33.33%% off = %v, want 6667/10", got)
	}
	if got := roundCents(subscriptionMRR(d, at)); got != 667 {
		t.Fatalf("rounded = %d, want 667", got)
	}
}

func TestRoundCentsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		in   *big.Rat
		want int64
	}{
		{big.NewRat(0, 1), 0},
		{big.NewRat(1, 3), 0},
		{big.NewRat(1, 2), 1},
		{big.NewRat(3, 2), 2},
		{big.NewRat(5, 2), 3},
		{big.NewRat(999, 1000), 1},
		{big.NewRat(499, 1000), 0},
		{big.NewRat(2000, 3), 667},
		{big.NewRat(-1, 3), 0},
		{big.NewRat(-1, 2), -1},
		{big.NewRat(-5, 2), -3},
		{big.NewRat(-2000, 3), -667},
	}
	for _, c := range cases {
		if got := roundCents(c.in); got != c.want {
			t.Errorf("roundCents(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestComputeRoundsOncePerCustomer(t *testing.T) {
	// Two customers at 1000/3 cents each: each rounds to 333, MRR is 666.
	subs := []Subscription{
		{ID: "a", CustomerID: "a", Currency: "usd", Start: day(2025, 1, 1), Items: []Item{{UnitAmount: 1000, Quantity: 1, Interval: IntervalMonth, IntervalCount: 3}}},
		{ID: "b", CustomerID: "b", Currency: "usd", Start: day(2025, 1, 1), Items: []Item{{UnitAmount: 1000, Quantity: 1, Interval: IntervalMonth, IntervalCount: 3}}},
	}
	res := Compute(Snapshot{Subscriptions: subs}, opts())
	jun := find(t, res.Months, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
	if jun.MRRCents != 666 {
		t.Errorf("MRR = %d, want 666", jun.MRRCents)
	}
}

func opts() Options {
	return Options{Currency: "USD", Now: day(2025, 6, 20), Months: 6, FX: fixedFX{"EUR": 2}}
}

func TestComputeMovements(t *testing.T) {
	subs := []Subscription{
		// a: runs throughout, upgraded is not visible (state only)
		{ID: "a", CustomerID: "ca", Currency: "usd", Start: day(2025, 1, 5), Items: monthly(10000)},
		// b: joins in April
		{ID: "b", CustomerID: "cb", Currency: "usd", Start: day(2025, 4, 10), Items: monthly(5000)},
		// c: cancels mid May
		{ID: "c", CustomerID: "cc", Currency: "usd", Start: day(2025, 1, 5), End: tp(day(2025, 5, 15)), Items: monthly(3000)},
		// c2: same customer returns in June
		{ID: "c2", CustomerID: "cc", Currency: "usd", Start: day(2025, 6, 2), Items: monthly(3000)},
	}
	res := Compute(Snapshot{Subscriptions: subs}, opts())
	if len(res.Months) != 7 {
		t.Fatalf("months = %d, want 7 (6 past + current)", len(res.Months))
	}
	apr := find(t, res.Months, time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))
	if apr.MRRCents != 18000 || apr.NewMRRCents != 5000 || apr.CustomersNew != 1 || apr.CustomersStart != 2 || apr.PayingCustomers != 3 {
		t.Errorf("april = %+v", apr)
	}
	may := find(t, res.Months, time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC))
	if may.MRRCents != 15000 || may.ChurnedMRRCents != 3000 || may.CustomersChurned != 1 {
		t.Errorf("may = %+v", may)
	}
	jun := find(t, res.Months, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
	if jun.ReactivationMRRCents != 3000 || jun.NewMRRCents != 0 || jun.MRRCents != 18000 || jun.CustomersNew != 1 {
		t.Errorf("june = %+v", jun)
	}
	// 10000 of 18000 is the biggest customer.
	if jun.TopCustomerShareBps != 5556 || jun.Top10CustomerShareBps != 10000 {
		t.Errorf("concentration = %d / %d", jun.TopCustomerShareBps, jun.Top10CustomerShareBps)
	}
}

func TestComputeExpansionAndContraction(t *testing.T) {
	// One customer with two subscriptions: the second starts in March (expansion)
	// and ends in May (contraction).
	subs := []Subscription{
		{ID: "a", CustomerID: "c", Currency: "usd", Start: day(2025, 1, 1), Items: monthly(10000)},
		{ID: "b", CustomerID: "c", Currency: "usd", Start: day(2025, 3, 10), End: tp(day(2025, 5, 10)), Items: monthly(4000)},
	}
	res := Compute(Snapshot{Subscriptions: subs}, opts())
	mar := find(t, res.Months, time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC))
	if mar.ExpansionMRRCents != 4000 || mar.NewMRRCents != 0 {
		t.Errorf("march = %+v", mar)
	}
	may := find(t, res.Months, time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC))
	if may.ContractionMRRCents != 4000 || may.ChurnedMRRCents != 0 || may.CustomersChurned != 0 {
		t.Errorf("may = %+v", may)
	}
}

func TestComputeRevenueRefundsAndProration(t *testing.T) {
	pay := []Payment{
		{When: day(2025, 5, 3), Currency: "usd", Cents: 10000},
		{When: day(2025, 5, 20), Currency: "usd", Cents: 2345}, // proration invoice
		{When: day(2025, 5, 22), Currency: "usd", Cents: 5000, Refund: true},
		{When: day(2025, 6, 1), Currency: "usd", Cents: 1000, Refund: true}, // refund larger than revenue
		{When: day(2020, 1, 1), Currency: "usd", Cents: 999999},             // outside the window
	}
	res := Compute(Snapshot{Payments: pay}, opts())
	if got := find(t, res.Months, time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)).RevenueCents; got != 7345 {
		t.Errorf("may revenue = %d", got)
	}
	if got := find(t, res.Months, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)).RevenueCents; got != 0 {
		t.Errorf("june revenue = %d, want 0 (never negative)", got)
	}
}

func TestComputeMultiCurrency(t *testing.T) {
	subs := []Subscription{
		{ID: "a", CustomerID: "a", Currency: "eur", Start: day(2025, 1, 1), Items: monthly(1000)},
		{ID: "b", CustomerID: "b", Currency: "usd", Start: day(2025, 1, 1), Items: monthly(500)},
		{ID: "c", CustomerID: "c", Currency: "sek", Start: day(2025, 1, 1), Items: monthly(9000)}, // no rate
	}
	res := Compute(Snapshot{Subscriptions: subs}, opts())
	jun := find(t, res.Months, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
	if jun.MRRCents != 2500 || jun.PayingCustomers != 2 {
		t.Errorf("june = %+v", jun)
	}
	if jun.OriginalCurrency != "EUR" || jun.OriginalMRRCents != 1000 {
		t.Errorf("original = %s %d", jun.OriginalCurrency, jun.OriginalMRRCents)
	}
	if len(res.Warnings) != 1 {
		t.Errorf("warnings = %v", res.Warnings)
	}
}

func TestComputeEmpty(t *testing.T) {
	res := Compute(Snapshot{}, opts())
	if len(res.Months) != 7 {
		t.Fatalf("months = %d", len(res.Months))
	}
	for _, m := range res.Months {
		if m.MRRCents != 0 || m.PayingCustomers != 0 || m.TopCustomerShareBps != 0 {
			t.Fatalf("expected zeros: %+v", m)
		}
	}
}

func TestConvertIsExact(t *testing.T) {
	bad := fxFailures{}
	// 0.1 USD per EUR cent-for-cent: float64 0.1*3 drifts, the rational does not.
	got := convert(ratFX{"EUR": big.NewRat(1, 10)}, big.NewRat(30, 1), "EUR", "USD", day(2025, 1, 1), bad)
	if got.Cmp(big.NewRat(3, 1)) != 0 {
		t.Fatalf("got %v, want exactly 3", got)
	}
	// A prorated (fractional) amount converts without float error too.
	frac := convert(ratFX{"EUR": big.NewRat(1, 10)}, big.NewRat(1000, 3), "EUR", "USD", day(2025, 1, 1), bad)
	if frac.Cmp(big.NewRat(100, 3)) != 0 {
		t.Fatalf("got %v, want exactly 100/3", frac)
	}
	if v := convert(ratFX{}, big.NewRat(30, 1), "GBP", "USD", day(2025, 1, 1), bad); v.Sign() != 0 || !bad["GBP"] {
		t.Fatalf("missing rate must skip and record, got %v %v", v, bad)
	}
}

type ratFX map[string]*big.Rat

func (f ratFX) Rate(from, to string, _ time.Time) (*big.Rat, bool) {
	r, ok := f[from]
	return r, ok
}
