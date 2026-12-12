package service

import (
	"context"
	"strings"

	"github.com/productexit/productexit/server/internal/repos"
)

// amount is money together with the currency it is in. Anything that tells
// someone about a listing's, offer's, bid's or deal's price takes one, so the
// currency can't be left behind. Build it with moneyIn.
type amount struct {
	cents    int64
	currency string
}

func moneyIn(cents int64, currency string) amount { return amount{cents, strings.TrimSpace(currency)} }

// noAmount is for a check that also runs on actions with no price.
var noAmount = amount{}

// String is how notices, emails and messages show the amount: "$2,500" in US
// dollars, "EUR 2,500" or "CAD 2,500" in anything else. The code is spelled out
// because "$" alone would not tell US, Canadian and Australian dollars apart.
// An amount with no currency shows the bare number: never a guess at dollars.
func (a amount) String() string {
	if a.currency == "" {
		return strings.TrimPrefix(formatUSD(a.cents), "$")
	}
	return formatMoneyIn(a.cents, a.currency)
}

// reachesUSD reports whether an amount is worth thresholdCents (US cents) or
// more, for the platform settings that are written in US dollars. With no
// exchange rate it says yes, so use it where "yes" is the safe answer (ask for
// identity, a second factor or a letter of intent).
func reachesUSD(ctx context.Context, db repos.DBTX, a amount, thresholdCents int64) (bool, error) {
	usd, ok, err := repos.USDCents(ctx, db, a.cents, a.currency)
	if err != nil {
		return false, err
	}
	return !ok || usd >= thresholdCents, nil
}
