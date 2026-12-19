package repos

import (
	"context"
	"math"
	"time"

	"github.com/productexit/productexit/server/internal/fx"
)

// ReplaceFXRates stores a day's reference rates, overwriting any stored rate for the same currency.
func ReplaceFXRates(ctx context.Context, db DBTX, feed fx.ECBFeed) error {
	for code, rate := range feed.Quotes {
		if _, err := db.Exec(ctx, `
			INSERT INTO fx_rates (base, quote, rate_numeric, as_of, fetched_at)
			VALUES ('EUR', $1, $2::numeric, $3, now())
			ON CONFLICT (base, quote) DO UPDATE
			    SET rate_numeric = EXCLUDED.rate_numeric, as_of = EXCLUDED.as_of, fetched_at = now()`,
			code, rate, feed.AsOf); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO fx_rate_history (quote, as_of, rate_numeric)
			VALUES ($1, $2, $3::numeric)
			ON CONFLICT (quote, as_of) DO UPDATE SET rate_numeric = EXCLUDED.rate_numeric`,
			code, feed.AsOf, rate); err != nil {
			return err
		}
	}
	return nil
}

// LoadFXRates returns the stored snapshot. With no rows it returns a snapshot
// with no rates, so callers show prices unconverted instead of failing.
func LoadFXRates(ctx context.Context, db DBTX) (fx.Rates, error) {
	rows, err := db.Query(ctx, `SELECT quote, rate_numeric::text, as_of FROM fx_rates WHERE base = 'EUR'`)
	if err != nil {
		return fx.Rates{}, err
	}
	defer rows.Close()
	quotes := map[string]string{}
	var asOf time.Time
	for rows.Next() {
		var code, rate string
		var day time.Time
		if err := rows.Scan(&code, &rate, &day); err != nil {
			return fx.Rates{}, err
		}
		quotes[code] = rate
		if day.After(asOf) {
			asOf = day
		}
	}
	if err := rows.Err(); err != nil {
		return fx.Rates{}, err
	}
	if len(quotes) == 0 {
		return fx.Rates{}, nil
	}
	return fx.New(asOf, quotes)
}

// USDCents is what an amount is worth in US cents today, rounded up. ok is
// false when there is no exchange rate for the currency.
func USDCents(ctx context.Context, db DBTX, cents int64, currency string) (usd int64, ok bool, err error) {
	if usd, ok = (fx.Rates{}).USDCents(cents, currency); ok {
		return usd, true, nil // no rates needed
	}
	rates, err := LoadFXRates(ctx, db)
	if err != nil {
		return 0, false, err
	}
	usd, ok = rates.USDCents(cents, currency)
	return usd, ok, nil
}

// ProofPriceCents is the price a buyer's proof of funds has to cover, in US
// cents like the tiers. With no exchange rate only the highest tier covers it.
func ProofPriceCents(ctx context.Context, db DBTX, priceCents int64, currency string) (int64, error) {
	usd, ok, err := USDCents(ctx, db, priceCents, currency)
	if err == nil && !ok {
		usd = math.MaxInt64
	}
	return usd, err
}

// LoadFXHistory returns one snapshot per stored feed day on or after since,
// oldest first. The newest day before since is included too, so a date just
// after it still has a rate.
func LoadFXHistory(ctx context.Context, db DBTX, since time.Time) ([]fx.Rates, error) {
	rows, err := db.Query(ctx, `
		SELECT quote, rate_numeric::text, as_of FROM fx_rate_history
		WHERE as_of >= COALESCE((SELECT max(as_of) FROM fx_rate_history WHERE as_of < $1::date), $1::date)
		ORDER BY as_of`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var days []time.Time
	byDay := map[time.Time]map[string]string{}
	for rows.Next() {
		var code, rate string
		var day time.Time
		if err := rows.Scan(&code, &rate, &day); err != nil {
			return nil, err
		}
		if byDay[day] == nil {
			byDay[day] = map[string]string{}
			days = append(days, day)
		}
		byDay[day][code] = rate
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]fx.Rates, 0, len(days))
	for _, d := range days {
		r, err := fx.New(d, byDay[d])
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
