package revenue

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Options configure Compute.
type Options struct {
	// Currency is the listing currency every figure is converted to.
	Currency string
	FX       FX
	// Now is the clock; the current month is measured as of Now.
	Now time.Time
	// Months is how many past months to report besides the current one (24).
	Months int
}

// Result is the computed history plus anything skipped.
type Result struct {
	Months   []MonthMetrics
	Warnings []string
}

// MonthlyEquivalent converts one item to cents per month: annual plans are
// divided by 12, weekly ones multiplied by 52/12.
func MonthlyEquivalent(it Item) float64 {
	count := float64(it.IntervalCount)
	if count < 1 {
		count = 1
	}
	per := float64(it.UnitAmount) * float64(it.Quantity) / count
	switch it.Interval {
	case IntervalYear:
		return per / 12
	case IntervalMonth:
		return per
	case IntervalWeek:
		return per * 52 / 12
	case IntervalDay:
		return per * 365 / 12
	default:
		return 0
	}
}

func firstOfMonth(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func isTrialing(s Subscription, at time.Time) bool {
	return s.TrialStart != nil && s.TrialEnd != nil && !at.Before(*s.TrialStart) && at.Before(*s.TrialEnd)
}

// periodMonths is the subscription's billing period in months, used to turn a
// per-invoice amount discount into a monthly one.
func periodMonths(items []Item) float64 {
	if len(items) == 0 {
		return 1
	}
	it := items[0]
	c := float64(it.IntervalCount)
	if c < 1 {
		c = 1
	}
	switch it.Interval {
	case IntervalYear:
		return 12 * c
	case IntervalWeek:
		return c * 12 / 52
	case IntervalDay:
		return c * 12 / 365
	default:
		return c
	}
}

// subscriptionMRR is the subscription's recurring monthly cents at `at` in
// its own currency: 0 when it isn't running, is in a trial or is 100% off.
func subscriptionMRR(s Subscription, at time.Time) float64 {
	if s.Incomplete || at.Before(s.Start) || (s.End != nil && !at.Before(*s.End)) || isTrialing(s, at) {
		return 0
	}
	var total float64
	for _, it := range s.Items {
		total += MonthlyEquivalent(it)
	}
	if d := s.Discount; d != nil && !d.Once && !at.Before(d.Start) && (d.End == nil || at.Before(*d.End)) {
		if d.PercentOff > 0 {
			total *= 1 - math.Min(d.PercentOff, 100)/100
		}
		if d.AmountOff > 0 {
			total -= float64(d.AmountOff) / periodMonths(s.Items)
		}
	}
	if total < 0 {
		return 0
	}
	return total
}

type fxFailures map[string]bool

func convert(fx FX, cents float64, from, to string, at time.Time, bad fxFailures) float64 {
	from, to = strings.ToUpper(from), strings.ToUpper(to)
	if from == to || from == "" {
		return cents
	}
	if fx != nil {
		if r, ok := fx.Rate(from, to, at); ok {
			return cents * r
		}
	}
	bad[from] = true
	return 0
}

// customerMRR is cents per customer at one instant, in the listing currency,
// plus the billed currency with the most MRR.
type snapshotAt struct {
	byCustomer map[string]float64
	byCurrency map[string]float64 // MRR in the listing currency, by billed currency
	original   map[string]float64 // MRR in the billed currency itself
}

func mrrAt(subs []Subscription, at time.Time, o Options, bad fxFailures) snapshotAt {
	out := snapshotAt{byCustomer: map[string]float64{}, byCurrency: map[string]float64{}, original: map[string]float64{}}
	for _, s := range subs {
		raw := subscriptionMRR(s, at)
		if raw <= 0 {
			continue
		}
		cur := strings.ToUpper(s.Currency)
		v := convert(o.FX, raw, cur, o.Currency, at, bad)
		if v <= 0 {
			continue
		}
		out.byCustomer[s.CustomerID] += v
		out.byCurrency[cur] += v
		out.original[cur] += raw
	}
	return out
}

func roundCents(f float64) int64 { return int64(math.Round(f)) }

// Compute builds the monthly history, oldest first, for the past o.Months
// months and the current one. The current month is measured as of o.Now;
// earlier months at their last instant. MRR is rebuilt from the subscriptions
// as they are now, so a plan change is reflected for the whole subscription,
// not at the date it happened.
func Compute(in Snapshot, o Options) Result {
	if o.Months <= 0 {
		o.Months = 24
	}
	if o.Currency == "" {
		o.Currency = "USD"
	}
	bad := fxFailures{}
	current := firstOfMonth(o.Now)
	first := current.AddDate(0, -o.Months, 0)

	// Month-end instants: index 0 is the end of the month before the first
	// reported one, which gives the first month its starting customers.
	ends := make([]time.Time, 0, o.Months+2)
	for p := first.AddDate(0, -1, 0); !p.After(current); p = p.AddDate(0, 1, 0) {
		end := p.AddDate(0, 1, 0).Add(-time.Nanosecond)
		if p.Equal(current) {
			end = o.Now
		}
		ends = append(ends, end)
	}
	snaps := make([]snapshotAt, len(ends))
	for i, at := range ends {
		snaps[i] = mrrAt(in.Subscriptions, at, o, bad)
	}

	// Customers that ever had MRR before month i: separates new from reactivated.
	everBefore := make([]map[string]bool, len(snaps))
	seen := map[string]bool{}
	for i := range snaps {
		cp := make(map[string]bool, len(seen))
		for k := range seen {
			cp[k] = true
		}
		everBefore[i] = cp
		for c := range snaps[i].byCustomer {
			seen[c] = true
		}
	}

	revenue := map[time.Time]float64{}
	for _, p := range in.Payments {
		m := firstOfMonth(p.When)
		if m.Before(first) || m.After(current) {
			continue
		}
		v := convert(o.FX, float64(p.Cents), p.Currency, o.Currency, p.When, bad)
		if p.Refund {
			v = -v
		}
		revenue[m] += v
	}

	var out []MonthMetrics
	for i := 1; i < len(snaps); i++ {
		period := first.AddDate(0, i-1, 0)
		prev, cur := snaps[i-1], snaps[i]
		m := MonthMetrics{Period: period}
		for _, v := range cur.byCustomer {
			m.MRRCents += roundCents(v)
		}
		m.PayingCustomers = len(cur.byCustomer)
		m.CustomersStart = len(prev.byCustomer)
		if r := revenue[period]; r > 0 {
			m.RevenueCents = roundCents(r)
		}

		for c, now := range cur.byCustomer {
			before, had := prev.byCustomer[c]
			switch {
			case !had && everBefore[i][c]:
				m.ReactivationMRRCents += roundCents(now)
			case !had:
				m.NewMRRCents += roundCents(now)
				m.CustomersNew++
			case now > before:
				m.ExpansionMRRCents += roundCents(now - before)
			case now < before:
				m.ContractionMRRCents += roundCents(before - now)
			}
			if !had && everBefore[i][c] {
				m.CustomersNew++ // a returning customer counts as a new paying one
			}
		}
		for c, before := range prev.byCustomer {
			if _, still := cur.byCustomer[c]; !still {
				m.ChurnedMRRCents += roundCents(before)
				m.CustomersChurned++
			}
		}
		m.TopCustomerShareBps, m.Top10CustomerShareBps = concentration(cur.byCustomer)

		// Report the original currency when most of the MRR isn't in the listing currency.
		var bestCur string
		var best float64
		for c, v := range cur.byCurrency {
			if v > best {
				best, bestCur = v, c
			}
		}
		if bestCur != "" && bestCur != strings.ToUpper(o.Currency) {
			m.OriginalCurrency = bestCur
			m.OriginalMRRCents = roundCents(cur.original[bestCur])
		}
		out = append(out, m)
	}

	res := Result{Months: out}
	if len(bad) > 0 {
		codes := make([]string, 0, len(bad))
		for c := range bad {
			codes = append(codes, c)
		}
		sort.Strings(codes)
		res.Warnings = append(res.Warnings, fmt.Sprintf("Skipped amounts in %s: no exchange rate to %s.", strings.Join(codes, ", "), strings.ToUpper(o.Currency)))
	}
	return res
}

// concentration returns the top customer's and the top ten's share of MRR in
// basis points.
func concentration(byCustomer map[string]float64) (top, top10 int) {
	vals := make([]float64, 0, len(byCustomer))
	var total float64
	for _, v := range byCustomer {
		vals = append(vals, v)
		total += v
	}
	if total <= 0 {
		return 0, 0
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(vals)))
	var ten float64
	for i, v := range vals {
		if i >= 10 {
			break
		}
		ten += v
	}
	return int(math.Round(vals[0] / total * 10000)), int(math.Round(ten / total * 10000))
}
