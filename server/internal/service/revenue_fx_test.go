package service

import (
	"math/big"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/fx"
)

func TestHistoricRatesPickMonthEnd(t *testing.T) {
	d := func(m time.Month, day int) time.Time { return time.Date(2025, m, day, 0, 0, 0, 0, time.UTC) }
	jan, _ := fx.New(d(1, 31), map[string]string{"USD": "1.10"})
	feb, _ := fx.New(d(2, 28), map[string]string{"USD": "1.25"})
	h := historicRates{jan, feb}

	rate := func(at time.Time) *big.Rat {
		r, ok := h.Rate("EUR", "USD", at)
		if !ok {
			t.Fatalf("no rate at %s", at)
		}
		return r
	}
	if got := rate(time.Date(2025, 2, 10, 23, 59, 59, 0, time.UTC)); got.Cmp(big.NewRat(11, 10)) != 0 {
		t.Fatalf("mid-February uses January's rate, got %s", got)
	}
	if got := rate(time.Date(2025, 2, 28, 23, 59, 59, 999, time.UTC)); got.Cmp(big.NewRat(5, 4)) != 0 {
		t.Fatalf("month end uses that day's rate, got %s", got)
	}
	if got := rate(d(1, 2)); got.Cmp(big.NewRat(11, 10)) != 0 {
		t.Fatalf("before the first day uses the earliest, got %s", got)
	}
	if _, ok := h.Rate("EUR", "XXX", d(2, 28)); ok {
		t.Fatal("unknown currency must have no rate")
	}
	if _, ok := (historicRates{}).Rate("EUR", "USD", d(2, 28)); ok {
		t.Fatal("no history must have no rate")
	}
}
