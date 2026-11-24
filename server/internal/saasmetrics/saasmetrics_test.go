package saasmetrics

import (
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }
func ip(v int) *int      { return &v }

// series builds n months ending 2025-06, MRR growing 10% a month from 10000.
func series(n int, connector bool) []Month {
	var out []Month
	mrr := 10000.0
	end := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	for i := n - 1; i >= 0; i-- {
		p := end.AddDate(0, -i, 0)
		out = append(out, Month{Period: p, Connector: connector, MRRCents: int64(mrr), RevenueCents: int64(mrr), PayingCustomers: 50})
		mrr *= 1.1
	}
	return out
}

func approx(t *testing.T, name string, got, want, tol int64) {
	t.Helper()
	if d := got - want; d > tol || d < -tol {
		t.Errorf("%s = %d, want %d (+/-%d)", name, got, want, tol)
	}
}

func TestGrowth(t *testing.T) {
	in := Input{Months: series(13, true)}
	for _, n := range []int{3, 6, 12} {
		v, src, ok := Growth(in, n)
		if !ok || src != SourceVerified {
			t.Fatalf("growth %d: ok=%v src=%s", n, ok, src)
		}
		approx(t, "growth", v, 1000, 3)
	}
	if _, _, ok := Growth(Input{Months: series(2, true)}, 1); ok {
		t.Error("growth with 2 months must be hidden")
	}
	if _, _, ok := Growth(Input{Months: series(5, true)}, 6); ok {
		t.Error("growth over a window longer than the history must be hidden")
	}
	mixed := series(4, true)
	mixed[0].Connector = false
	if _, src, _ := Growth(Input{Months: mixed}, 3); src != SourcePartial {
		t.Errorf("mixed source = %s", src)
	}
	flat := series(4, false)
	flat[0].MRRCents = 0
	if _, _, ok := Growth(Input{Months: flat}, 3); ok {
		t.Error("growth from zero MRR must be hidden")
	}
}

func withMovements(ms []Month) []Month {
	for i := range ms {
		ms[i].ChurnedMRRCents, ms[i].ContractionMRRCents = i64(200), i64(100)
		ms[i].ExpansionMRRCents, ms[i].ReactivationMRRCents = i64(500), i64(0)
		ms[i].CustomersStart, ms[i].CustomersChurned, ms[i].CustomersNew = ip(50), ip(1), ip(3)
		ms[i].MarketingSpendCents = i64(30000)
	}
	return ms
}

func TestChurnAndRetention(t *testing.T) {
	ms := withMovements(series(6, true))
	// Fix MRR so start MRR is exactly 10000 for each month.
	for i := range ms {
		ms[i].MRRCents = 10000
	}
	in := Input{Months: ms}
	v, src, ok := GrossChurn(in)
	if !ok || v != 300 || src != SourceVerified { // (200+100)/10000
		t.Errorf("gross churn = %d %s %v", v, src, ok)
	}
	nrr, _, ok := NRR(in)
	// monthly (10000+500-100-200)/10000 = 1.02, ^12 = 1.2682
	if !ok {
		t.Fatal("nrr hidden")
	}
	approx(t, "nrr", nrr, 12682, 5)
	logo, _, ok := LogoChurn(in)
	if !ok || logo != 200 { // 1/50
		t.Errorf("logo churn = %d", logo)
	}
}

func TestChurnFallsBackToSelfReported(t *testing.T) {
	ms := series(1, false)
	ms[0].ChurnBps, ms[0].NRRBps = ip(450), ip(11000)
	in := Input{Months: ms}
	if v, src, ok := GrossChurn(in); !ok || v != 450 || src != SourceSelfReported {
		t.Errorf("churn = %d %s %v", v, src, ok)
	}
	if v, _, ok := NRR(in); !ok || v != 11000 {
		t.Errorf("nrr = %d", v)
	}
	if _, _, ok := GrossChurn(Input{Months: series(1, false)}); ok {
		t.Error("churn with no data must be hidden")
	}
}

func TestARPUAndLTV(t *testing.T) {
	ms := withMovements(series(4, true))
	for i := range ms {
		ms[i].MRRCents = 10000
		ms[i].PayingCustomers = 50
	}
	in := Input{Months: ms, MonthlyCostsCents: i64(2000)}
	if v, _, ok := ARPU(in); !ok || v != 200 {
		t.Errorf("arpu = %d", v)
	}
	// ARPU 200 x 80% margin / 2% churn = 8000
	v, src, na, ok := LTV(in)
	if !ok || na || v != 8000 || src != SourcePartial {
		t.Errorf("ltv = %d %s na=%v ok=%v", v, src, na, ok)
	}
	// Zero churn: defined but n/a.
	for i := range ms {
		ms[i].CustomersChurned = ip(0)
	}
	if _, _, na, ok := LTV(in); !ok || !na {
		t.Errorf("zero churn should be n/a, got na=%v ok=%v", na, ok)
	}
	// No costs: hidden.
	if _, _, _, ok := LTV(Input{Months: ms}); ok {
		t.Error("ltv without costs must be hidden")
	}
}

func TestCAC(t *testing.T) {
	in := Input{Months: withMovements(series(4, true))}
	if v, ok := CAC(in); !ok || v != 10000 { // 3 x 30000 / (3 x 3)
		t.Errorf("cac = %d ok=%v", v, ok)
	}
	ms := withMovements(series(4, true))
	for i := range ms {
		ms[i].CustomersNew = ip(0)
	}
	if _, ok := CAC(Input{Months: ms}); ok {
		t.Error("cac with no new customers must be hidden")
	}
	if _, ok := CAC(Input{Months: withMovements(series(2, true))}); ok {
		t.Error("cac with 2 months must be hidden")
	}
}

func TestAnnualProfit(t *testing.T) {
	ms := series(12, true)
	for i := range ms {
		ms[i].RevenueCents = 10000
	}
	in := Input{Months: ms, MonthlyCostsCents: i64(3000)}
	p, margin, src, ok, okM := AnnualProfit(in)
	if !ok || !okM || p != 120000-36000 || margin != 7000 || src != SourcePartial {
		t.Errorf("profit = %d %d %s", p, margin, src)
	}
	// Self-reported TTM wins and is labelled self-reported.
	last := &ms[len(ms)-1]
	last.TrailingRevenueCents = i64(200000)
	last.Connector = false
	if p, _, src, _, _ := AnnualProfit(in); p != 200000-36000 || src != SourceSelfReported {
		t.Errorf("self-reported profit = %d %s", p, src)
	}
	if _, _, _, ok, _ := AnnualProfit(Input{Months: ms}); ok {
		t.Error("profit without costs must be hidden")
	}
	if _, _, _, ok, _ := AnnualProfit(Input{Months: series(6, true), MonthlyCostsCents: i64(1)}); ok {
		t.Error("profit without 12 months or a TTM figure must be hidden")
	}
}

func TestConcentrationAndSummary(t *testing.T) {
	ms := withMovements(series(13, true))
	ms[len(ms)-1].TopCustomerShareBps, ms[len(ms)-1].Top10ShareBps = ip(1800), ip(6100)
	in := Input{Months: ms, MonthlyCostsCents: i64(1000)}
	top, top10, _, ok := Concentration(in)
	if !ok || top != 1800 || top10 != 6100 {
		t.Errorf("concentration = %d %d", top, top10)
	}
	s := Summarize(in)
	if s.GrowthBps == nil || *s.GrowthBps < 900 || !s.Verified || s.GrossChurnBps == nil || s.AnnualProfitCents == nil {
		t.Errorf("summary = %+v", s)
	}
	if empty := Summarize(Input{}); empty.GrowthBps != nil || empty.GrossChurnBps != nil || empty.Verified {
		t.Errorf("empty summary = %+v", empty)
	}
	if len(Derive(Input{})) != 0 {
		t.Error("no data must derive nothing")
	}
}

func TestEveryKeyHasADefinition(t *testing.T) {
	in := Input{Months: withMovements(series(13, true)), MonthlyCostsCents: i64(1000)}
	in.Months[12].TopCustomerShareBps = ip(100)
	for _, v := range Derive(in) {
		if Definitions[v.Key] == "" {
			t.Errorf("no definition for %s", v.Key)
		}
	}
}
