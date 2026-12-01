package revenue

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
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

// MonthlyEquivalent converts one item to cents per month, exactly: annual plans
// are divided by 12, weekly ones multiplied by 52/12. The result is a rational
// and is only rounded to whole cents once, by roundCents, at the end.
func MonthlyEquivalent(it Item) *big.Rat {
	count := int64(it.IntervalCount)
	if count < 1 {
		count = 1
	}
	per := new(big.Rat).SetFrac(
		new(big.Int).Mul(big.NewInt(it.UnitAmount), big.NewInt(int64(it.Quantity))),
		big.NewInt(count),
	)
	switch it.Interval {
	case IntervalYear:
		return per.Quo(per, big.NewRat(12, 1))
	case IntervalMonth:
		return per
	case IntervalWeek:
		return per.Mul(per, big.NewRat(52, 12))
	case IntervalDay:
		return per.Mul(per, big.NewRat(365, 12))
	default:
		return new(big.Rat)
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
func periodMonths(items []Item) *big.Rat {
	if len(items) == 0 {
		return big.NewRat(1, 1)
	}
	it := items[0]
	c := int64(it.IntervalCount)
	if c < 1 {
		c = 1
	}
	switch it.Interval {
	case IntervalYear:
		return big.NewRat(12*c, 1)
	case IntervalWeek:
		return big.NewRat(c*12, 52)
	case IntervalDay:
		return big.NewRat(c*12, 365)
	default:
		return big.NewRat(c, 1)
	}
}

// percentRat reads a percentage as the decimal it was written as (33.33 is
// 3333/100), not as its nearest binary float.
func percentRat(p float64) *big.Rat {
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(p, 'f', -1, 64))
	if !ok {
		return new(big.Rat)
	}
	return r
}

// subscriptionMRR is the subscription's recurring monthly cents at `at` in
// its own currency, as an exact rational: 0 when it isn't running, is in a
// trial or is 100% off.
func subscriptionMRR(s Subscription, at time.Time) *big.Rat {
	total := new(big.Rat)
	if s.Incomplete || at.Before(s.Start) || (s.End != nil && !at.Before(*s.End)) || isTrialing(s, at) {
		return total
	}
	for _, it := range s.Items {
		total.Add(total, MonthlyEquivalent(it))
	}
	if d := s.Discount; d != nil && !d.Once && !at.Before(d.Start) && (d.End == nil || at.Before(*d.End)) {
		if d.PercentOff > 0 {
			pct := percentRat(math.Min(d.PercentOff, 100))
			keep := new(big.Rat).Sub(big.NewRat(1, 1), pct.Quo(pct, big.NewRat(100, 1)))
			total.Mul(total, keep)
		}
		if d.AmountOff > 0 {
			off := new(big.Rat).SetInt64(d.AmountOff)
			total.Sub(total, off.Quo(off, periodMonths(s.Items)))
		}
	}
	if total.Sign() < 0 {
		return new(big.Rat)
	}
	return total
}

type fxFailures map[string]bool

// convert returns cents in `to`, exactly. A zero result with bad[from] set
// means there was no usable rate.
func convert(fx FX, cents *big.Rat, from, to string, at time.Time, bad fxFailures) *big.Rat {
	from, to = strings.ToUpper(from), strings.ToUpper(to)
	if from == to || from == "" {
		return cents
	}
	if fx != nil {
		if r, ok := fx.Rate(from, to, at); ok && r != nil && r.Sign() > 0 {
			return new(big.Rat).Mul(cents, r)
		}
	}
	bad[from] = true
	return new(big.Rat)
}

// snapshotAt is cents per customer at one instant, in the listing currency,
// plus the billed currencies. Every value is an exact rational.
type snapshotAt struct {
	byCustomer map[string]*big.Rat
	byCurrency map[string]*big.Rat // MRR in the listing currency, by billed currency
	original   map[string]*big.Rat // MRR in the billed currency itself
}

func addTo(m map[string]*big.Rat, k string, v *big.Rat) {
	if cur, ok := m[k]; ok {
		cur.Add(cur, v)
		return
	}
	m[k] = new(big.Rat).Set(v)
}

func mrrAt(subs []Subscription, at time.Time, o Options, bad fxFailures) snapshotAt {
	out := snapshotAt{byCustomer: map[string]*big.Rat{}, byCurrency: map[string]*big.Rat{}, original: map[string]*big.Rat{}}
	for _, s := range subs {
		raw := subscriptionMRR(s, at)
		if raw.Sign() <= 0 {
			continue
		}
		cur := strings.ToUpper(s.Currency)
		v := convert(o.FX, raw, cur, o.Currency, at, bad)
		if v.Sign() <= 0 {
			continue
		}
		addTo(out.byCustomer, s.CustomerID, v)
		addTo(out.byCurrency, cur, v)
		addTo(out.original, cur, raw)
	}
	return out
}

// roundCents is the one place an exact amount becomes whole cents: half away
// from zero (2.5 -> 3, -2.5 -> -3).
func roundCents(r *big.Rat) int64 {
	if r == nil || r.Sign() == 0 {
		return 0
	}
	num, den := r.Num(), r.Denom() // den > 0
	// q = floor(|num| / den) with remainder; round up when 2*rem >= den.
	q, rem := new(big.Int).QuoRem(new(big.Int).Abs(num), den, new(big.Int))
	if rem.Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if num.Sign() < 0 {
		q.Neg(q)
	}
	return q.Int64()
}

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

	revenue := map[time.Time]*big.Rat{}
	for _, p := range in.Payments {
		m := firstOfMonth(p.When)
		if m.Before(first) || m.After(current) {
			continue
		}
		v := new(big.Rat).Set(convert(o.FX, new(big.Rat).SetInt64(p.Cents), p.Currency, o.Currency, p.When, bad))
		if p.Refund {
			v.Neg(v)
		}
		if cur, ok := revenue[m]; ok {
			cur.Add(cur, v)
		} else {
			revenue[m] = v
		}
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
		if r := revenue[period]; r != nil && r.Sign() > 0 {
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
			case now.Cmp(before) > 0:
				m.ExpansionMRRCents += roundCents(new(big.Rat).Sub(now, before))
			case now.Cmp(before) < 0:
				m.ContractionMRRCents += roundCents(new(big.Rat).Sub(before, now))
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
		var best *big.Rat
		for _, c := range sortedKeys(cur.byCurrency) {
			if v := cur.byCurrency[c]; best == nil || v.Cmp(best) > 0 {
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

func sortedKeys(m map[string]*big.Rat) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// concentration returns the top customer's and the top ten's share of MRR in
// basis points, each rounded once (half away from zero).
func concentration(byCustomer map[string]*big.Rat) (top, top10 int) {
	vals := make([]*big.Rat, 0, len(byCustomer))
	total := new(big.Rat)
	for _, v := range byCustomer {
		vals = append(vals, v)
		total.Add(total, v)
	}
	if total.Sign() <= 0 {
		return 0, 0
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i].Cmp(vals[j]) > 0 })
	ten := new(big.Rat)
	for i, v := range vals {
		if i >= 10 {
			break
		}
		ten.Add(ten, v)
	}
	bps := func(x *big.Rat) int {
		r := new(big.Rat).Quo(x, total)
		return int(roundCents(r.Mul(r, big.NewRat(10000, 1))))
	}
	return bps(vals[0]), bps(ten)
}
