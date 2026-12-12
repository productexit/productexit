// Package fx converts money between currencies with exact arithmetic. Amounts
// are integer minor units (cents) and rates are big.Rat, so no float ever
// touches a price.
//
// Rates come from the ECB reference feed, which quotes every currency against
// the euro. A cross rate is therefore quote(to) / quote(from).
package fx

import (
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"time"
)

// ECBDailyURL is the ECB's daily reference-rate feed. It is free and needs no key.
const ECBDailyURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

// base is the currency every rate is quoted against.
const base = "EUR"

var codePattern = regexp.MustCompile(`^[A-Z]{3}$`)

// Rates is a snapshot of reference rates. The zero value has no rates.
type Rates struct {
	AsOf time.Time
	// units[c] is how many units of c one euro buys. The euro is always 1.
	units map[string]*big.Rat
}

// New builds a snapshot from decimal strings such as {"USD": "1.0812"}.
// Entries that are not three-letter codes or not positive numbers are an error.
func New(asOf time.Time, quotes map[string]string) (Rates, error) {
	r := Rates{AsOf: asOf, units: map[string]*big.Rat{base: big.NewRat(1, 1)}}
	for code, raw := range quotes {
		code = strings.ToUpper(strings.TrimSpace(code))
		if !codePattern.MatchString(code) || code == base {
			return Rates{}, fmt.Errorf("fx: invalid currency %q", code)
		}
		v, ok := new(big.Rat).SetString(strings.TrimSpace(raw))
		if !ok || v.Sign() <= 0 {
			return Rates{}, fmt.Errorf("fx: invalid rate %q for %s", raw, code)
		}
		r.units[code] = v
	}
	return r, nil
}

// Has reports whether a rate is known for the currency.
func (r Rates) Has(code string) bool {
	_, ok := r.units[code]
	return ok
}

// Rate returns how many units of `to` one unit of `from` buys.
func (r Rates) Rate(from, to string) (*big.Rat, bool) {
	f, okF := r.units[from]
	t, okT := r.units[to]
	if !okF || !okT {
		return nil, false
	}
	return new(big.Rat).Quo(t, f), true
}

// Convert converts a non-negative amount and rounds to the nearest cent, half up.
func (r Rates) Convert(cents int64, from, to string) (int64, bool) {
	return r.scale(cents, from, to, roundHalfUp)
}

// ConvertFloor converts an upper bound: the largest amount in `to` that does not exceed the value in `from`.
func (r Rates) ConvertFloor(cents int64, from, to string) (int64, bool) {
	return r.scale(cents, from, to, roundDown)
}

// ConvertCeil converts a lower bound: the smallest amount in `to` that is not below the value in `from`.
func (r Rates) ConvertCeil(cents int64, from, to string) (int64, bool) {
	return r.scale(cents, from, to, roundUp)
}

// USDCents is what an amount is worth in US cents, rounded up, for comparing
// with a limit written in US dollars. US dollars and zero need no rate.
func (r Rates) USDCents(cents int64, currency string) (int64, bool) {
	if currency == "USD" || cents == 0 {
		return cents, true
	}
	return r.ConvertCeil(cents, currency, "USD")
}

// FromUSDLimit is the smallest amount in currency that USDCents values at
// limitCents or more. With no rate it is 0: every amount may be over the limit.
func (r Rates) FromUSDLimit(limitCents int64, currency string) int64 {
	if currency == "USD" || limitCents <= 0 {
		return max(limitCents, 0)
	}
	below, ok := r.ConvertFloor(limitCents-1, "USD", currency)
	if !ok {
		return 0
	}
	return below + 1
}

type rounding int

const (
	roundHalfUp rounding = iota
	roundDown
	roundUp
)

func (r Rates) scale(cents int64, from, to string, mode rounding) (int64, bool) {
	if cents < 0 {
		return 0, false
	}
	rate, ok := r.Rate(from, to)
	if !ok {
		return 0, false
	}
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(cents), rate)
	num, den := v.Num(), v.Denom() // den is always positive
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	switch mode {
	case roundDown:
	case roundUp:
		if rem.Sign() > 0 {
			q.Add(q, big.NewInt(1))
		}
	case roundHalfUp:
		// q + (rem*2 >= den ? 1 : 0)
		if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
			q.Add(q, big.NewInt(1))
		}
	}
	if !q.IsInt64() {
		return 0, false
	}
	return q.Int64(), true
}

// ECBFeed is what ParseECB reads from the daily feed.
type ECBFeed struct {
	AsOf   time.Time
	Quotes map[string]string
}

type ecbEnvelope struct {
	Days []ecbDay `xml:"Cube>Cube"`
}

type ecbDay struct {
	Time  string    `xml:"time,attr"`
	Rates []ecbRate `xml:"Cube"`
}

type ecbRate struct {
	Currency string `xml:"currency,attr"`
	Rate     string `xml:"rate,attr"`
}

// ParseECB reads the ECB's eurofxref XML. It returns the first day in the feed,
// which for the daily feed is the only day.
func ParseECB(r io.Reader) (ECBFeed, error) {
	var env ecbEnvelope
	if err := xml.NewDecoder(r).Decode(&env); err != nil {
		return ECBFeed{}, fmt.Errorf("fx: parse ECB feed: %w", err)
	}
	if len(env.Days) == 0 {
		return ECBFeed{}, fmt.Errorf("fx: ECB feed has no rates")
	}
	day := env.Days[0]
	asOf, err := time.Parse("2006-01-02", day.Time)
	if err != nil {
		return ECBFeed{}, fmt.Errorf("fx: ECB feed date %q: %w", day.Time, err)
	}
	quotes := make(map[string]string, len(day.Rates))
	for _, rt := range day.Rates {
		code := strings.ToUpper(rt.Currency)
		if !codePattern.MatchString(code) {
			continue
		}
		quotes[code] = rt.Rate
	}
	// Validate now, so a bad feed is rejected before anything is stored.
	if _, err := New(asOf, quotes); err != nil {
		return ECBFeed{}, err
	}
	if len(quotes) == 0 {
		return ECBFeed{}, fmt.Errorf("fx: ECB feed has no currencies")
	}
	return ECBFeed{AsOf: asOf, Quotes: quotes}, nil
}
