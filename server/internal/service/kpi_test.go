package service

import (
	"testing"

	"github.com/productexit/productexit/server/internal/repos"
)

func TestSuccessFeeTotalsRoundsPerDeal(t *testing.T) {
	got := successFeeTotals([]repos.KPIFeeGroup{
		{Currency: "USD", AmountCents: 10_050, FeeBps: 500, Count: 3}, // 502.5 -> 503 each
		{Currency: "EUR", AmountCents: 1_000_000, FeeBps: 300, Count: 1},
		{Currency: "USD", AmountCents: 99, FeeBps: 100, Count: 2}, // 0.99 -> 1 each
	})
	if len(got) != 2 || got[0].Currency != "EUR" || got[0].AmountCents != 30_000 {
		t.Fatalf("unexpected: %+v", got)
	}
	if got[1].Currency != "USD" || got[1].AmountCents != 3*503+2 || got[1].Count != 5 {
		t.Fatalf("unexpected usd: %+v", got[1])
	}
}

func TestParseKPIWindow(t *testing.T) {
	if n, _, err := ParseKPIWindow(""); err != nil || n != "30d" {
		t.Fatalf("default: %q %v", n, err)
	}
	if _, d, err := ParseKPIWindow("7d"); err != nil || d.Hours() != 168 {
		t.Fatalf("7d: %v %v", d, err)
	}
	if _, _, err := ParseKPIWindow("1y"); err == nil {
		t.Fatal("expected error")
	}
}
