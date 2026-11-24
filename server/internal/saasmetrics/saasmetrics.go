// Package saasmetrics derives the ratios SaaS buyers price on from monthly
// metric rows. Every listing goes through the same functions, so figures are
// comparable. All functions are pure.
//
// A metric is left out, never shown as zero, when there is not enough data:
// the time-based ones need at least MinMonths months of history.
package saasmetrics

import (
	"math"
	"time"
)

// MinMonths is the history the time-based metrics need.
const MinMonths = 3

// Sources a figure can carry.
const (
	SourceVerified     = "verified"
	SourceSelfReported = "self_reported"
	SourcePartial      = "partial"
)

// Metric keys.
const (
	KeyGrowth3      = "growth_3m"
	KeyGrowth6      = "growth_6m"
	KeyGrowth12     = "growth_12m"
	KeyGrossChurn   = "gross_churn"
	KeyNRR          = "nrr"
	KeyLogoChurn    = "logo_churn"
	KeyARPU         = "arpu"
	KeyLTV          = "ltv"
	KeyCAC          = "cac"
	KeyAnnualProfit = "annual_profit"
	KeyProfitMargin = "profit_margin"
	KeyTopCustomer  = "top_customer"
	KeyTop10        = "top10_customers"
)

// Units a Value is in.
const (
	UnitBps   = "bps"
	UnitCents = "cents"
)

// Month is one month of stored metrics after connector rows have been
// preferred over self-reported ones. Pointer fields are nil when unknown.
type Month struct {
	Period    time.Time // first of the month
	Connector bool      // from a connector, so verified

	MRRCents             int64
	RevenueCents         int64
	PayingCustomers      int
	TrailingRevenueCents *int64 // self-reported TTM, when given

	NewMRRCents          *int64
	ExpansionMRRCents    *int64
	ContractionMRRCents  *int64
	ChurnedMRRCents      *int64
	ReactivationMRRCents *int64
	CustomersStart       *int
	CustomersNew         *int
	CustomersChurned     *int
	TopCustomerShareBps  *int
	Top10ShareBps        *int
	MarketingSpendCents  *int64

	// Self-stated monthly churn and annual NRR, used when the components that
	// derive them are missing.
	ChurnBps *int
	NRRBps   *int
}

// Input is a product's history, oldest first.
type Input struct {
	Months []Month
	// MonthlyCostsCents is what the seller says it costs to run per month.
	MonthlyCostsCents *int64
}

// Value is one derived figure.
type Value struct {
	Key    string
	Unit   string
	Value  int64
	Source string
	// NA marks a metric that is defined but undefined for this product, such
	// as LTV with zero churn. Value is meaningless when NA.
	NA bool
}

// Definitions explain each metric. The web UI shows them in tooltips.
var Definitions = map[string]string{
	KeyGrowth3:      "Compounded monthly MRR growth over the last 3 months.",
	KeyGrowth6:      "Compounded monthly MRR growth over the last 6 months.",
	KeyGrowth12:     "Compounded monthly MRR growth over the last 12 months.",
	KeyGrossChurn:   "Churned plus contraction MRR divided by starting MRR. Monthly, averaged over the last 3 months.",
	KeyNRR:          "Net revenue retention: (starting MRR + expansion + reactivation - contraction - churned) / starting MRR, annualised from the last 3 months.",
	KeyLogoChurn:    "Customers lost divided by customers at the start of the month. Monthly, averaged over the last 3 months.",
	KeyARPU:         "Average revenue per user: MRR divided by paying customers.",
	KeyLTV:          "Lifetime value: ARPU times gross margin, divided by monthly logo churn. Not available when churn is zero.",
	KeyCAC:          "Customer acquisition cost: marketing spend divided by new customers over the last 3 months. Self-reported.",
	KeyAnnualProfit: "Trailing 12-month revenue minus 12 months of the stated running costs.",
	KeyProfitMargin: "Annual profit divided by trailing 12-month revenue.",
	KeyTopCustomer:  "The largest customer's share of MRR.",
	KeyTop10:        "The ten largest customers' share of MRR.",
}

func monthKey(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

func latest(in Input) (Month, bool) {
	if len(in.Months) == 0 {
		return Month{}, false
	}
	return in.Months[len(in.Months)-1], true
}

func byOffset(in Input, n int) (Month, bool) {
	last, ok := latest(in)
	if !ok {
		return Month{}, false
	}
	want := monthKey(last.Period) - n
	for _, m := range in.Months {
		if monthKey(m.Period) == want {
			return m, true
		}
	}
	return Month{}, false
}

// sourceOf labels a figure by the months it was computed from.
func sourceOf(ms ...Month) string {
	verified, own := 0, 0
	for _, m := range ms {
		if m.Connector {
			verified++
		} else {
			own++
		}
	}
	switch {
	case verified > 0 && own == 0:
		return SourceVerified
	case verified > 0:
		return SourcePartial
	default:
		return SourceSelfReported
	}
}

func hasHistory(in Input) bool {
	if len(in.Months) < MinMonths {
		return false
	}
	last, _ := latest(in)
	first := in.Months[0]
	return monthKey(last.Period)-monthKey(first.Period) >= MinMonths-1
}

// Growth is compounded monthly MRR growth over n months, in basis points:
// (now/then)^(1/n) - 1. ok is false without a month n months back with MRR.
func Growth(in Input, n int) (bps int64, src string, ok bool) {
	if !hasHistory(in) || n < 1 {
		return 0, "", false
	}
	now, _ := latest(in)
	then, found := byOffset(in, n)
	if !found || then.MRRCents <= 0 || now.MRRCents <= 0 {
		return 0, "", false
	}
	g := math.Pow(float64(now.MRRCents)/float64(then.MRRCents), 1/float64(n)) - 1
	return int64(math.Round(g * 10000)), sourceOf(now, then), true
}

// movement is one month's MRR components and the MRR the month started from.
type movement struct {
	start, churned, contraction, expansion, reactivation int64
	m, prev                                              Month
}

func trailingMovements(in Input) []movement {
	var out []movement
	for i := 0; i < 3; i++ {
		m, found := byOffset(in, i)
		if !found {
			continue
		}
		prev, found := byOffset(in, i+1)
		if !found || prev.MRRCents <= 0 || m.ChurnedMRRCents == nil {
			continue
		}
		mv := movement{start: prev.MRRCents, churned: *m.ChurnedMRRCents, m: m, prev: prev}
		if m.ContractionMRRCents != nil {
			mv.contraction = *m.ContractionMRRCents
		}
		if m.ExpansionMRRCents != nil {
			mv.expansion = *m.ExpansionMRRCents
		}
		if m.ReactivationMRRCents != nil {
			mv.reactivation = *m.ReactivationMRRCents
		}
		out = append(out, mv)
	}
	return out
}

// GrossChurn is (churned + contraction) / starting MRR per month, averaged
// over the last 3 months, in basis points. It falls back to the seller's own
// monthly churn figure.
func GrossChurn(in Input) (bps int64, src string, ok bool) {
	if hasHistory(in) {
		if mvs := trailingMovements(in); len(mvs) > 0 {
			var sum float64
			var ms []Month
			for _, mv := range mvs {
				sum += float64(mv.churned+mv.contraction) / float64(mv.start)
				ms = append(ms, mv.m, mv.prev)
			}
			return int64(math.Round(sum / float64(len(mvs)) * 10000)), sourceOf(ms...), true
		}
	}
	if last, found := latest(in); found && last.ChurnBps != nil {
		return int64(*last.ChurnBps), SourceSelfReported, true
	}
	return 0, "", false
}

// NRR is net revenue retention, annualised: the average monthly retention of
// the last 3 months raised to the 12th power, in basis points.
func NRR(in Input) (bps int64, src string, ok bool) {
	if hasHistory(in) {
		if mvs := trailingMovements(in); len(mvs) > 0 {
			var sum float64
			var ms []Month
			for _, mv := range mvs {
				net := mv.start + mv.expansion + mv.reactivation - mv.contraction - mv.churned
				sum += float64(net) / float64(mv.start)
				ms = append(ms, mv.m, mv.prev)
			}
			monthly := sum / float64(len(mvs))
			return int64(math.Round(math.Pow(math.Max(monthly, 0), 12) * 10000)), sourceOf(ms...), true
		}
	}
	if last, found := latest(in); found && last.NRRBps != nil {
		return int64(*last.NRRBps), SourceSelfReported, true
	}
	return 0, "", false
}

// LogoChurn is customers churned / customers at the start of the month,
// averaged over the last 3 months, in basis points.
func LogoChurn(in Input) (bps int64, src string, ok bool) {
	if !hasHistory(in) {
		return 0, "", false
	}
	var sum float64
	var n int
	var ms []Month
	for i := 0; i < 3; i++ {
		m, found := byOffset(in, i)
		if !found || m.CustomersStart == nil || m.CustomersChurned == nil || *m.CustomersStart <= 0 {
			continue
		}
		sum += float64(*m.CustomersChurned) / float64(*m.CustomersStart)
		ms = append(ms, m)
		n++
	}
	if n == 0 {
		return 0, "", false
	}
	return int64(math.Round(sum / float64(n) * 10000)), sourceOf(ms...), true
}

// ARPU is MRR / paying customers, in cents.
func ARPU(in Input) (cents int64, src string, ok bool) {
	last, found := latest(in)
	if !found || last.PayingCustomers <= 0 || last.MRRCents <= 0 {
		return 0, "", false
	}
	return int64(math.Round(float64(last.MRRCents) / float64(last.PayingCustomers))), sourceOf(last), true
}

// GrossMarginBps is (MRR - monthly costs) / MRR clamped to 0..10000. ok is
// false without stated costs.
func GrossMarginBps(in Input) (int64, bool) {
	last, found := latest(in)
	if !found || in.MonthlyCostsCents == nil || last.MRRCents <= 0 {
		return 0, false
	}
	m := float64(last.MRRCents-*in.MonthlyCostsCents) / float64(last.MRRCents)
	return int64(math.Round(math.Min(math.Max(m, 0), 1) * 10000)), true
}

// LTV is ARPU x gross margin / monthly logo churn, in cents. na is true when
// the inputs exist but churn is zero.
func LTV(in Input) (cents int64, src string, na, ok bool) {
	arpu, aSrc, found := ARPU(in)
	if !found {
		return 0, "", false, false
	}
	margin, found := GrossMarginBps(in)
	if !found {
		return 0, "", false, false
	}
	churn, cSrc, found := LogoChurn(in)
	if !found {
		return 0, "", false, false
	}
	src = SourceSelfReported
	if aSrc == SourceVerified && cSrc == SourceVerified {
		src = SourcePartial // costs are always the seller's own
	}
	if churn == 0 {
		return 0, src, true, true
	}
	ltv := float64(arpu) * (float64(margin) / 10000) / (float64(churn) / 10000)
	return int64(math.Round(ltv)), src, false, true
}

// CAC is marketing spend / new customers over the last 3 months, in cents.
// It is always labelled self-reported.
func CAC(in Input) (cents int64, ok bool) {
	if !hasHistory(in) {
		return 0, false
	}
	var spend int64
	var newCust int
	for i := 0; i < 3; i++ {
		m, found := byOffset(in, i)
		if !found || m.MarketingSpendCents == nil || m.CustomersNew == nil {
			continue
		}
		spend += *m.MarketingSpendCents
		newCust += *m.CustomersNew
	}
	if newCust <= 0 {
		return 0, false
	}
	return int64(math.Round(float64(spend) / float64(newCust))), true
}

// TTMRevenue is the seller's stated trailing 12-month revenue, else the sum of
// the last 12 monthly rows (only when there are 12 months of them).
func TTMRevenue(in Input) (cents int64, src string, ok bool) {
	last, found := latest(in)
	if !found {
		return 0, "", false
	}
	if last.TrailingRevenueCents != nil {
		return *last.TrailingRevenueCents, SourceSelfReported, true
	}
	var sum int64
	var ms []Month
	for i := 0; i < 12; i++ {
		m, found := byOffset(in, i)
		if !found {
			return 0, "", false
		}
		sum += m.RevenueCents
		ms = append(ms, m)
	}
	return sum, sourceOf(ms...), true
}

// AnnualProfit is TTM revenue minus 12 months of costs, plus the margin on that
// revenue in basis points (ok2 false when revenue is zero).
func AnnualProfit(in Input) (profit int64, marginBps int64, src string, ok, okMargin bool) {
	rev, rSrc, found := TTMRevenue(in)
	if !found || in.MonthlyCostsCents == nil {
		return 0, 0, "", false, false
	}
	profit = rev - 12**in.MonthlyCostsCents
	src = SourceSelfReported
	if rSrc == SourceVerified || rSrc == SourcePartial {
		src = SourcePartial // costs are the seller's own
	}
	if rev <= 0 {
		return profit, 0, src, true, false
	}
	return profit, int64(math.Round(float64(profit) / float64(rev) * 10000)), src, true, true
}

// Concentration returns the top customer's and the top ten's share of MRR.
func Concentration(in Input) (top, top10 int64, src string, ok bool) {
	last, found := latest(in)
	if !found || last.TopCustomerShareBps == nil || last.MRRCents <= 0 {
		return 0, 0, "", false
	}
	top = int64(*last.TopCustomerShareBps)
	top10 = top
	if last.Top10ShareBps != nil {
		top10 = int64(*last.Top10ShareBps)
	}
	return top, top10, sourceOf(last), true
}

// Derive computes every metric that has enough data, in display order.
func Derive(in Input) []Value {
	out := []Value{}
	add := func(key, unit string, v int64, src string) {
		out = append(out, Value{Key: key, Unit: unit, Value: v, Source: src})
	}
	for _, g := range []struct {
		key string
		n   int
	}{{KeyGrowth3, 3}, {KeyGrowth6, 6}, {KeyGrowth12, 12}} {
		if v, src, ok := Growth(in, g.n); ok {
			add(g.key, UnitBps, v, src)
		}
	}
	if v, src, ok := GrossChurn(in); ok {
		add(KeyGrossChurn, UnitBps, v, src)
	}
	if v, src, ok := NRR(in); ok {
		add(KeyNRR, UnitBps, v, src)
	}
	if v, src, ok := LogoChurn(in); ok {
		add(KeyLogoChurn, UnitBps, v, src)
	}
	if v, src, ok := ARPU(in); ok {
		add(KeyARPU, UnitCents, v, src)
	}
	if v, src, na, ok := LTV(in); ok {
		out = append(out, Value{Key: KeyLTV, Unit: UnitCents, Value: v, Source: src, NA: na})
	}
	if v, ok := CAC(in); ok {
		add(KeyCAC, UnitCents, v, SourceSelfReported)
	}
	if p, margin, src, ok, okM := AnnualProfit(in); ok {
		add(KeyAnnualProfit, UnitCents, p, src)
		if okM {
			add(KeyProfitMargin, UnitBps, margin, src)
		}
	}
	if top, top10, src, ok := Concentration(in); ok {
		add(KeyTopCustomer, UnitBps, top, src)
		add(KeyTop10, UnitBps, top10, src)
	}
	return out
}

// Get returns the metric with key from vs.
func Get(vs []Value, key string) (Value, bool) {
	for _, v := range vs {
		if v.Key == key {
			return v, true
		}
	}
	return Value{}, false
}

// Summary is what marketplace filters and sorts use. Nil means hidden.
type Summary struct {
	GrossChurnBps     *int
	NRRBps            *int
	GrowthBps         *int // the longest of the 12, 6 and 3 month figures that exists
	MarginBps         *int
	AnnualProfitCents *int64
	Verified          bool // revenue comes from a connector
}

// Summarize reduces Derive's output to the marketplace's columns.
func Summarize(in Input) Summary {
	vs := Derive(in)
	var s Summary
	toInt := func(key string) *int {
		if v, ok := Get(vs, key); ok && !v.NA {
			n := int(v.Value)
			return &n
		}
		return nil
	}
	s.GrossChurnBps = toInt(KeyGrossChurn)
	s.NRRBps = toInt(KeyNRR)
	s.MarginBps = toInt(KeyProfitMargin)
	for _, k := range []string{KeyGrowth12, KeyGrowth6, KeyGrowth3} {
		if g := toInt(k); g != nil {
			s.GrowthBps = g
			break
		}
	}
	if v, ok := Get(vs, KeyAnnualProfit); ok {
		p := v.Value
		s.AnnualProfitCents = &p
	}
	if last, ok := latest(in); ok {
		s.Verified = last.Connector
	}
	return s
}
