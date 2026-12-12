package service

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestAmountString(t *testing.T) {
	for _, c := range []struct {
		in   amount
		want string
	}{
		{moneyIn(250_000, "USD"), "$2,500"}, {moneyIn(6_450, "USD"), "$64.50"},
		{moneyIn(250_000, "EUR"), "EUR 2,500"}, {moneyIn(6_450, "CAD"), "CAD 64.50"}, {moneyIn(250_000, "AUD "), "AUD 2,500"},
		{amount{cents: 250_000}, "2,500"}, // a forgotten currency never reads as dollars
	} {
		if got := c.in.String(); got != c.want {
			t.Errorf("%+v = %q, want %q", c.in, got, c.want)
		}
	}
	if usd, eur := moneyWithCents(421_000, "USD"), moneyWithCents(421_005, "EUR"); usd != "$4210.00" || eur != "EUR 4210.05" {
		t.Errorf("with cents: %q %q", usd, eur)
	}
}

// formatUSD and a hard-coded "$" are only for amounts that really are in US
// dollars. A price, offer, bid or deal goes through moneyIn. Before adding a
// file here, check that the figure can't be in a listing's currency.
func TestDollarSignsAreOnlyForDollars(t *testing.T) {
	allowed := map[string]int{
		"auctions.go":        2, // formatUSD itself
		"money.go":           1, // amount with no currency, "$" removed
		"newsletter.go":      1, // formatMoneyIn
		"deal_structures.go": 1, // moneyWithCents
		"buyer.go":           1, // the identity threshold, a USD setting
		"admin_settings.go":  2, // the same setting
		"addons.go":          1, // managed_sale_min_cents, a USD setting
	}
	dollars := regexp.MustCompile(`\bformatUSD\(|"[^"]*\$%[.\d]*[dsf][^"]*"|"\$" ?\+`)
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("source files: %v %v", files, err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for line := range strings.Lines(string(src)) {
			code := strings.TrimSpace(line)
			if !strings.HasPrefix(code, "//") && !strings.HasPrefix(code, "func ") && dollars.MatchString(code) {
				n++
			}
		}
		if n != allowed[f] {
			t.Errorf("%s formats US dollars in %d places, want %d: use moneyIn(cents, currency) for a listing's, offer's, bid's or deal's amount", f, n, allowed[f])
		}
	}
}

func TestUSDLimitsAcrossCurrencies(t *testing.T) {
	rates, err := fx.New(time.Now(), map[string]string{"USD": "1.08", "CAD": "1.5", "AUD": "1.65"})
	if err != nil {
		t.Fatal(err)
	}
	terms := dealTerms{loiThresholdCents: 5_000_000, rates: rates}
	for _, c := range []string{"USD", "EUR", "CAD", "AUD"} {
		l := repos.ListingForOffer{Currency: c}
		at := rates.FromUSDLimit(5_000_000, c)
		if !terms.usesLOI(l, at) || terms.usesLOI(l, at-1) {
			t.Errorf("%s: the letter of intent does not start exactly at %d", c, at)
		}
	}
	if got := rates.FromUSDLimit(5_000_000, "USD"); got != 5_000_000 {
		t.Errorf("USD limit = %d", got)
	}
	// EUR 47,000 is worth $50,760 and opens one; CAD 60,000 is worth $43,200 and doesn't.
	if !terms.usesLOI(repos.ListingForOffer{Currency: "EUR"}, 4_700_000) || terms.usesLOI(repos.ListingForOffer{Currency: "CAD"}, 6_000_000) {
		t.Error("the threshold is compared without converting")
	}
	// With no rate it opens one; US dollars need no rate.
	terms.rates = fx.Rates{}
	if !terms.usesLOI(repos.ListingForOffer{Currency: "EUR"}, 100) || terms.usesLOI(repos.ListingForOffer{Currency: "USD"}, 4_999_999) ||
		!terms.usesLOI(repos.ListingForOffer{Currency: "USD"}, 5_000_000) {
		t.Error("without rates")
	}
	if got := terms.rates.FromUSDLimit(5_000_000, "EUR"); got != 0 {
		t.Errorf("limit without a rate = %d", got)
	}
}

func TestStepUpConvertsTheDealPrice(t *testing.T) {
	pool := useTestRates(t)
	ctx := context.Background()
	user := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, user)
	setSetting(t, pool, "mfa_required_above_cents", "1000000") // $10,000

	for _, ok := range []amount{noAmount, moneyIn(999_999, "USD"), moneyIn(900_000, "EUR"), moneyIn(1_300_000, "CAD")} {
		if err := requireStepUp(ctx, pool, user, ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, above := range []amount{moneyIn(1_000_000, "USD"), moneyIn(950_000, "EUR"), moneyIn(1_400_000, "CAD")} {
		wantCode(t, requireStepUp(ctx, pool, user, above), CodeMFARequired)
	}
	exec(t, pool, `DELETE FROM fx_rates`)
	wantCode(t, requireStepUp(ctx, pool, user, moneyIn(100, "EUR")), CodeMFARequired)
	for _, ok := range []amount{noAmount, moneyIn(999_999, "USD")} {
		if err := requireStepUp(ctx, pool, user, ok); err != nil {
			t.Errorf("without rates, %s: %v", ok, err)
		}
	}
}

func TestProofOfFundsConvertsThePrice(t *testing.T) {
	pool := useTestRates(t)
	ctx := context.Background()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	tier := func(tier string) {
		t.Helper()
		exec(t, pool, `DELETE FROM proof_of_funds WHERE user_id = $1`, buyer)
		exec(t, pool, `INSERT INTO proof_of_funds (user_id, method, status, tier, expires_at)
			VALUES ($1, 'document', 'verified', $2, now() + interval '30 days')`, buyer, tier)
	}
	check := func(price amount) error { return enforceBuyerRequirements(ctx, pool, buyer, price, false, true) }

	tier(models.TierUnder50k)
	for _, ok := range []amount{moneyIn(4_999_900, "USD"), moneyIn(4_600_000, "EUR"), moneyIn(6_000_000, "CAD")} {
		if err := check(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, above := range []amount{moneyIn(5_000_000, "USD"), moneyIn(4_700_000, "EUR"), moneyIn(7_000_000, "CAD")} {
		if err := check(above); err == nil {
			t.Errorf("%s was covered by an under-$50k statement", above)
		}
	}

	// The tier buyers and the seller are shown is the one that is enforced.
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET currency = 'EUR', asking_price_cents = 4700000, require_proof_of_funds = true, public_at = now() WHERE id = $1`, listing)
	shown := func() (string, string) {
		t.Helper()
		d, err := NewListingService(pool).Detail(ctx, listing, nil)
		if err != nil {
			t.Fatal(err)
		}
		var product uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
			t.Fatal(err)
		}
		p, err := NewStudioService(pool).Product(ctx, seller, product)
		if err != nil {
			t.Fatal(err)
		}
		return d.BuyerRequirements.ProofTier, p.Listing.ProofTier
	}
	if public, studio := shown(); public != models.Tier50k250k || studio != models.Tier50k250k {
		t.Errorf("shown tiers = %q %q", public, studio)
	}

	// With no rate only the highest tier is enough.
	exec(t, pool, `DELETE FROM fx_rates`)
	if err := check(moneyIn(100, "EUR")); err == nil {
		t.Error("an unconvertible price was covered")
	}
	if public, studio := shown(); public != models.Tier1mPlus || studio != models.Tier1mPlus {
		t.Errorf("shown tiers without a rate = %q %q", public, studio)
	}
	tier(models.Tier1mPlus)
	if err := check(moneyIn(100, "EUR")); err != nil {
		t.Errorf("the highest tier: %v", err)
	}
}

// The seller's page is told the limit the server applies, per currency.
func TestSettingsLOIThresholdPerCurrency(t *testing.T) {
	pool := useTestRates(t)
	setSetting(t, pool, "loi_threshold_cents", "5000000")
	out, err := NewSettingsService(pool).Public(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.LOIThresholds["USD"] != 5_000_000 || out.LOIThresholds["EUR"] != 4_629_629 || out.LOIThresholds["CAD"] != 6_944_444 || out.LOIThresholds["GBP"] != 0 {
		t.Fatalf("thresholds = %v", out.LOIThresholds)
	}
}

// The managed-sale minimum is in US dollars.
func TestManagedSaleMinimumConvertsThePrice(t *testing.T) {
	pool := useTestRates(t)
	ctx := context.Background()
	setSetting(t, pool, "managed_sale_min_cents", "1000000") // $10,000
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	listing := publishedListing(t, pool, seller, "published")
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(t, pool, `DELETE FROM managed_sale_leads WHERE seller_id = $1`, seller) })
	ask := func(cents int64, currency string) error {
		exec(t, pool, `UPDATE listings SET asking_price_cents = $2, currency = $3 WHERE id = $1`, listing, cents, currency)
		return NewAddOnService(pool, nil, nil, nil).CreateManagedLead(ctx, seller, product, "Hello")
	}
	wantCode(t, ask(1_300_000, "CAD"), "CONFLICT") // $9,360
	if err := ask(950_000, "EUR"); err != nil {    // $10,260
		t.Fatal(err)
	}
	leads, err := NewAddOnService(pool, nil, nil, nil).ManagedLeads(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(leads, func(l models.ManagedLead) bool { return l.ListingID == listing.String() }); i < 0 || leads[i].Currency != "EUR" {
		t.Fatalf("leads = %+v", leads)
	}
}
