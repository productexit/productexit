package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/saasmetrics"
	"github.com/productexit/productexit/server/internal/valuation"
)

func calcInputs() valuation.Inputs {
	return valuation.Inputs{MRRCents: 500000, TTMRevenueCents: 6000000, GrowthBps: 3000, MonthlyChurnBps: 150,
		ProfitMarginBps: 4500, AgeMonths: 30, OwnerHours: 8, TopCustomerBps: 800, Category: "developer_tools"}
}

func TestValuationCalculateAndLeads(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewValuationService(pool, nil, "https://example.test")

	res, err := svc.Calculate(ctx, calcInputs())
	if err != nil {
		t.Fatal(err)
	}
	if res.LowCents >= res.MidCents || res.MidCents >= res.HighCents || len(res.Factors) == 0 {
		t.Fatalf("result = %+v", res)
	}
	// Nothing is stored by calculating.
	var before int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM valuation_leads`).Scan(&before)

	bad := calcInputs()
	bad.MonthlyChurnBps = 20000
	if _, err := svc.Calculate(ctx, bad); err == nil {
		t.Fatal("churn over 100% accepted")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}
	bad = calcInputs()
	bad.Category = "not-a-category"
	if _, err := svc.Calculate(ctx, bad); err == nil {
		t.Fatal("unknown category accepted")
	}

	email := "Lead-" + strings.ToLower(time.Now().Format("150405.000000")) + "@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM valuation_leads WHERE lower(email) = lower($1)`, email) })
	if _, err := svc.CaptureLead(ctx, "nope", calcInputs(), true); err == nil {
		t.Fatal("bad email accepted")
	}
	if _, err := svc.CaptureLead(ctx, email, calcInputs(), true); err != nil {
		t.Fatal(err)
	}
	var after int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM valuation_leads`).Scan(&after)
	if after != before+1 {
		t.Fatalf("leads %d -> %d", before, after)
	}
	leads, total, err := svc.Leads(ctx, 5, 0)
	if err != nil || total < 1 || len(leads) == 0 || !strings.EqualFold(leads[0].Email, email) || !leads[0].ConsentMarketing || leads[0].ConvertedUserID != nil {
		t.Fatalf("leads = %+v total = %d err = %v", leads, total, err)
	}

	// Signing up with the lead's email marks it converted.
	auth := newTestAuthService(t)
	sess, err := auth.Signup(ctx, email, "correct-horse-battery", "New Seller")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, sess.User.ID) })
	leads, _, _ = svc.Leads(ctx, 5, 0)
	if leads[0].ConvertedUserID == nil || *leads[0].ConvertedUserID != sess.User.ID {
		t.Fatalf("lead not converted: %+v", leads[0])
	}
}

func TestValuationModelIsTunableFromSettings(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	var old []byte
	_ = pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'valuation_model'`).Scan(&old)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE platform_settings SET value = $1::jsonb WHERE key = 'valuation_model'`, string(old))
	})
	exec(t, pool, `UPDATE platform_settings SET value = '{}' WHERE key = 'valuation_model'`)
	base, err := NewValuationService(pool, nil, "").Calculate(ctx, calcInputs())
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE platform_settings SET value = '{"verifiedBonus": 0.2, "categoryBase": {"developer_tools": 6}}' WHERE key = 'valuation_model'`)
	tuned, err := NewValuationService(pool, nil, "").Calculate(ctx, calcInputs())
	if err != nil {
		t.Fatal(err)
	}
	if tuned.MidCents <= base.MidCents || tuned.BaseMultiple != 6 {
		t.Fatalf("tuned %+v vs base %+v", tuned, base)
	}
	// A broken setting falls back to the defaults rather than failing the page.
	exec(t, pool, `UPDATE platform_settings SET value = '{"spreadLow": 5, "spreadHigh": 1}' WHERE key = 'valuation_model'`)
	if r, err := NewValuationService(pool, nil, "").Calculate(ctx, calcInputs()); err != nil || r.MidCents != base.MidCents {
		t.Fatalf("fallback = %+v %v", r, err)
	}
}

func TestInputsFromMetrics(t *testing.T) {
	end := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	var months []saasmetrics.Month
	for i := 12; i >= 0; i-- {
		months = append(months, saasmetrics.Month{Period: end.AddDate(0, -i, 0), Connector: true,
			MRRCents: 100000, RevenueCents: 100000, PayingCustomers: 40})
	}
	in, ok := InputsFromMetrics(saasmetrics.Input{Months: months}, "finance", 30)
	if !ok || !in.RevenueVerified || in.MRRCents != 100000 || in.TTMRevenueCents != 1200000 || in.GrowthBps != 0 {
		t.Fatalf("inputs = %+v ok=%v", in, ok)
	}
	// Unknown churn/margin/concentration stay in the no-adjustment band.
	if in.MonthlyChurnBps != 300 || in.ProfitMarginBps != 2500 || in.TopCustomerBps != 1500 {
		t.Fatalf("neutral defaults = %+v", in)
	}
	if _, ok := InputsFromMetrics(saasmetrics.Input{}, "finance", 30); ok {
		t.Fatal("no metrics must give no suggestion")
	}
	if _, ok := InputsFromMetrics(saasmetrics.Input{Months: months[:1:1]}, "finance", 30); !ok {
		t.Fatal("a single month of MRR is enough to suggest a range")
	}
}

func TestReportEmailData(t *testing.T) {
	in := calcInputs()
	res := valuation.ModelV1(valuation.DefaultCoefficients(), in)
	data := ReportData(in, res, "https://x/valuation")
	for _, k := range []string{"Inputs", "Low", "Mid", "High", "Multiple", "ProfitMultiple", "Factors", "URL"} {
		if data[k] == "" {
			t.Errorf("missing %s", k)
		}
	}
	if !strings.Contains(data["Inputs"], "Developer Tools") && !strings.Contains(data["Inputs"], "Category") {
		t.Errorf("inputs = %q", data["Inputs"])
	}
}
