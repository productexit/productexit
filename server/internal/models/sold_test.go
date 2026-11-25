package models

import "testing"

func TestPriceAndMRRBands(t *testing.T) {
	ptr := func(v int64) *int64 { return &v }
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"price under 50k", PriceBand(4_999_900), "Under $50k"},
		{"price 50k", PriceBand(5_000_000), "$50k–$100k"},
		{"price 999k", PriceBand(99_999_900), "$500k–$1M"},
		{"price 2M", PriceBand(200_000_000), "$1M+"},
		{"mrr nil", MRRBand(nil), "Pre-revenue"},
		{"mrr zero", MRRBand(ptr(0)), "Pre-revenue"},
		{"mrr 800", MRRBand(ptr(80_000)), "Under $1k/month"},
		{"mrr 1k", MRRBand(ptr(100_000)), "$1k–$5k/month"},
		{"mrr 60k", MRRBand(ptr(6_000_000)), "$50k+/month"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestMultipleX100(t *testing.T) {
	mrr := int64(1_000_000) // $10k MRR, $120k annual
	if got := MultipleX100(360_000_00, &mrr); got == nil || *got != 300 {
		t.Fatalf("3.00x expected, got %v", got)
	}
	if got := MultipleX100(1, nil); got != nil {
		t.Fatalf("no revenue should give nil, got %d", *got)
	}
	zero := int64(0)
	if got := MultipleX100(1, &zero); got != nil {
		t.Fatalf("zero revenue should give nil, got %d", *got)
	}
}
