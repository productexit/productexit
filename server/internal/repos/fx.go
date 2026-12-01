package repos

import (
	"context"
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
