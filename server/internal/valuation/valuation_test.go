package valuation

import (
	"math"
	"testing"
)

func base() Inputs {
	return Inputs{MRRCents: 1_000_000, TTMRevenueCents: 12_000_000, GrowthBps: 0, MonthlyChurnBps: 300,
		ProfitMarginBps: 2500, AgeMonths: 24, OwnerHours: 20, TopCustomerBps: 1500, Category: "other"}
}

func factor(r Result, label string) (float64, bool) {
	for _, f := range r.Factors {
		if f.Label == label {
			return f.Delta, true
		}
	}
	return 0, false
}

func TestModelV1Baseline(t *testing.T) {
	c := DefaultCoefficients()
	r := ModelV1(c, base())
	if r.Version != "v1" {
		t.Fatalf("version = %s", r.Version)
	}
	// No factor applies, so the multiple is the category base: 2.8 x $120k.
	if r.MultipleRevenue != 2.8 || r.MidCents != 33_600_000 {
		t.Fatalf("mid = %d multiple = %v", r.MidCents, r.MultipleRevenue)
	}
	if r.LowCents >= r.MidCents || r.HighCents <= r.MidCents {
		t.Fatalf("range = %d %d %d", r.LowCents, r.MidCents, r.HighCents)
	}
	if r.MultipleProfit == nil || *r.MultipleProfit != round2(33_600_000/(12_000_000*0.25)) {
		t.Fatalf("profit multiple = %v", r.MultipleProfit)
	}
	if len(r.Factors) != 0 || r.Factors == nil {
		t.Fatalf("factors = %v", r.Factors)
	}
}

func TestModelV1Factors(t *testing.T) {
	c := DefaultCoefficients()
	cases := []struct {
		name   string
		mutate func(*Inputs)
		label  string
		delta  float64
	}{
		{"low churn", func(in *Inputs) { in.MonthlyChurnBps = 100 }, "Low churn", 0.4},
		{"high churn", func(in *Inputs) { in.MonthlyChurnBps = 900 }, "High churn", -0.9},
		{"elevated churn", func(in *Inputs) { in.MonthlyChurnBps = 600 }, "Elevated churn", -0.4},
		{"growth", func(in *Inputs) { in.GrowthBps = 5000 }, "Strong growth", 0.3},
		{"growth capped", func(in *Inputs) { in.GrowthBps = 100000 }, "Strong growth", 1.2},
		{"shrinking", func(in *Inputs) { in.GrowthBps = -5000 }, "Shrinking revenue", -0.3},
		{"margin", func(in *Inputs) { in.ProfitMarginBps = 5000 }, "High profit margin", 0.4},
		{"thin margin", func(in *Inputs) { in.ProfitMarginBps = -500 }, "Thin or negative margin", -0.4},
		{"old", func(in *Inputs) { in.AgeMonths = 60 }, "Established business", 0.3},
		{"young", func(in *Inputs) { in.AgeMonths = 6 }, "Young business", -0.3},
		{"hands off", func(in *Inputs) { in.OwnerHours = 5 }, "Little owner time needed", 0.3},
		{"workload", func(in *Inputs) { in.OwnerHours = 60 }, "Heavy owner workload", -0.4},
		{"concentrated", func(in *Inputs) { in.TopCustomerBps = 5000 }, "One customer is a large share of revenue", -0.6},
		{"some concentration", func(in *Inputs) { in.TopCustomerBps = 2500 }, "Some customer concentration", -0.25},
		{"spread", func(in *Inputs) { in.TopCustomerBps = 500 }, "Spread-out customers", 0.1},
		{"verified", func(in *Inputs) { in.RevenueVerified = true }, "Revenue verified at the source", 0.2},
	}
	baseline := ModelV1(c, base()).MultipleRevenue
	for _, tc := range cases {
		in := base()
		tc.mutate(&in)
		r := ModelV1(c, in)
		d, ok := factor(r, tc.label)
		if !ok || d != tc.delta {
			t.Errorf("%s: factor %q = %v (found %v), want %v", tc.name, tc.label, d, ok, tc.delta)
		}
		if got := round2(r.MultipleRevenue - baseline); got != tc.delta {
			t.Errorf("%s: multiple moved %v, want %v", tc.name, got, tc.delta)
		}
	}
}

func TestFactorsAreTheLargestFive(t *testing.T) {
	in := base()
	in.MonthlyChurnBps, in.GrowthBps, in.ProfitMarginBps, in.AgeMonths = 900, 100000, 5000, 60
	in.OwnerHours, in.TopCustomerBps, in.RevenueVerified = 60, 5000, true
	r := ModelV1(DefaultCoefficients(), in)
	if len(r.Factors) != 5 {
		t.Fatalf("factors = %d", len(r.Factors))
	}
	for i := 1; i < len(r.Factors); i++ {
		if math.Abs(r.Factors[i].Delta) > math.Abs(r.Factors[i-1].Delta) {
			t.Fatalf("not sorted: %v", r.Factors)
		}
	}
	if r.Factors[0].Label != "Strong growth" {
		t.Fatalf("first = %v", r.Factors[0])
	}
}

func TestMultipleFloorAndTTMFallback(t *testing.T) {
	in := base()
	in.MRRCents, in.TTMRevenueCents = 0, 6_000_000
	in.MonthlyChurnBps, in.GrowthBps, in.ProfitMarginBps, in.TopCustomerBps, in.OwnerHours, in.AgeMonths = 5000, -9000, -9000, 9000, 100, 1
	r := ModelV1(DefaultCoefficients(), in)
	if r.MultipleRevenue != 0.5 {
		t.Fatalf("multiple = %v, want the 0.5 floor", r.MultipleRevenue)
	}
	if r.MidCents != 3_000_000 {
		t.Fatalf("mid = %d (annual revenue falls back to TTM)", r.MidCents)
	}
	if r.MultipleProfit != nil {
		t.Fatal("no profit multiple for a loss-making business")
	}
}

func TestParseCoefficients(t *testing.T) {
	c, err := ParseCoefficients([]byte(`{}`))
	if err != nil || c.BaseMultiple != 3 {
		t.Fatalf("empty override: %v %v", c.BaseMultiple, err)
	}
	c, err = ParseCoefficients([]byte(`{"baseMultiple": 4, "verifiedBonus": 0.5}`))
	if err != nil || c.BaseMultiple != 4 || c.VerifiedBonus != 0.5 || c.SpreadHigh != 1.25 {
		t.Fatalf("override = %+v %v", c, err)
	}
	if _, err := ParseCoefficients([]byte(`{"spreadLow": 2, "spreadHigh": 1}`)); err == nil {
		t.Fatal("inverted spread accepted")
	}
	if _, err := ParseCoefficients([]byte(`not json`)); err == nil {
		t.Fatal("bad json accepted")
	}
}

func TestValidate(t *testing.T) {
	if err := base().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []func(*Inputs){
		func(in *Inputs) { in.MRRCents, in.TTMRevenueCents = 0, 0 },
		func(in *Inputs) { in.MonthlyChurnBps = 10001 },
		func(in *Inputs) { in.ProfitMarginBps = 10001 },
		func(in *Inputs) { in.OwnerHours = 200 },
		func(in *Inputs) { in.TopCustomerBps = -1 },
		func(in *Inputs) { in.MRRCents = -1 },
	}
	for i, m := range bad {
		in := base()
		m(&in)
		if in.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}
