package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"

	"github.com/productexit/productexit/server/internal/models"
)

func TestSignupEligibilityValidation(t *testing.T) {
	code, err := signupEligibility(SignupInput{Country: " de ", EligibilityAttested: true})
	if err != nil || code != "DE" {
		t.Fatalf("country = %q, err %v", code, err)
	}
	if _, err := signupEligibility(SignupInput{Country: "IR", EligibilityAttested: true}); err != nil {
		t.Fatal("a sanctioned country can still create an account")
	}
	if _, err := signupEligibility(SignupInput{AcceptCurrent: true}); err != nil {
		t.Fatal("tests may omit the country and attestation")
	}
	if _, err := signupEligibility(SignupInput{AcceptCurrent: true, Country: "NOPE"}); err == nil {
		t.Fatal("an unknown country is refused even for tests")
	}

	_, err = signupEligibility(SignupInput{Country: "US"})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = signupEligibility(SignupInput{EligibilityAttested: true})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = signupEligibility(SignupInput{EligibilityAttested: true, Country: "XX"})
	wantCode(t, err, "VALIDATION_FAILED")
}

func TestResidenceProblems(t *testing.T) {
	set, _ := models.NewSanctionedCountries(models.DefaultSanctionedCountries)
	if got := residenceProblems(set, "US", "DE"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems(set, "", "US"); !slices.Equal(got, []string{"buyer_missing_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems(set, "IR", ""); !slices.Equal(got, []string{"buyer_sanctioned_country", "seller_missing_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems(set, "kp", "SY"); !slices.Equal(got, []string{"buyer_sanctioned_country", "seller_sanctioned_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems(set, "RU", "UA"); len(got) != 0 {
		t.Fatalf("RU and UA are not on the default list: %v", got)
	}
	withRU, _ := models.NewSanctionedCountries([]string{"RU"})
	if got := residenceProblems(withRU, "RU", "CU"); !slices.Equal(got, []string{"buyer_sanctioned_country"}) {
		t.Fatalf("the list in force decides, not the defaults: %v", got)
	}
}

// setSanctionedCountries replaces the setting for one test and restores it.
func setSanctionedCountries(t *testing.T, pool *pgxpool.Pool, raw string) {
	t.Helper()
	ctx := context.Background()
	var old []byte
	err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = $1`, sanctionedCountriesKey).Scan(&old)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if old == nil {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform_settings WHERE key = $1`, sanctionedCountriesKey)
			return
		}
		// An upsert: a later call in the same test may have deleted the row.
		_, _ = pool.Exec(context.Background(), `INSERT INTO platform_settings (key, value) VALUES ($1, $2::jsonb)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, sanctionedCountriesKey, string(old))
	})
	if raw == "" {
		exec(t, pool, `DELETE FROM platform_settings WHERE key = $1`, sanctionedCountriesKey)
		return
	}
	exec(t, pool, `INSERT INTO platform_settings (key, value) VALUES ($1, $2::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, sanctionedCountriesKey, raw)
}

func TestSanctionedCountriesSettingFailsClosed(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	var shipped []string
	if err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = $1`, sanctionedCountriesKey).Scan(&shipped); err != nil {
		t.Fatalf("migration 080 should ship the setting: %v", err)
	}
	if !slices.Equal(shipped, models.DefaultSanctionedCountries) {
		t.Fatalf("shipped %v, defaults %v", shipped, models.DefaultSanctionedCountries)
	}

	for _, tc := range []struct {
		raw       string
		want, not []string
	}{
		{raw: `["RU", "by"]`, want: []string{"RU", "BY"}, not: []string{"CU", "SY"}},
		{raw: `["CU", "IR", "KP"]`, want: []string{"CU", "IR", "KP"}, not: []string{"SY"}},
		{raw: `["RU", "Crimea"]`, want: append([]string{"RU"}, models.DefaultSanctionedCountries...)},
		{raw: `[]`, want: models.DefaultSanctionedCountries},
		{raw: `"CU,IR"`, want: models.DefaultSanctionedCountries},
		{raw: ``, want: models.DefaultSanctionedCountries},
	} {
		setSanctionedCountries(t, pool, tc.raw)
		set, err := loadSanctionedCountries(ctx, pool)
		if err != nil {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		for _, c := range tc.want {
			if !set.Has(c) {
				t.Fatalf("%s: %s should be sanctioned (%v)", tc.raw, c, set)
			}
		}
		for _, c := range tc.not {
			if set.Has(c) {
				t.Fatalf("%s: %s should not be sanctioned (%v)", tc.raw, c, set)
			}
		}
	}
}

// TestSanctionsCheckedAtOfferBidAndEscrow covers the steps before a deal opens
// (offer, bid) and the step before money moves (escrow start).
func TestSanctionsCheckedAtOfferBidAndEscrow(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE action IN ('sanctions.refused', 'deal.sanctions_refused')
			AND (data->>'userId' = $1 OR data->>'buyerId' = $1)`, buyer.String())
	})
	refusals := func(action, stage string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1 AND data->>'stage' = $2
			AND (data->>'userId' = $3 OR data->>'buyerId' = $3)`, action, stage, buyer.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Russia is added to the list; the buyer lives there.
	setSanctionedCountries(t, pool, `["CU", "IR", "KP", "SY", "RU"]`)
	exec(t, pool, `UPDATE users SET residence_country = 'RU' WHERE id = $1`, buyer)

	listingID := publishedListing(t, pool, seller, models.ListingPublished)
	endEarlyAccess(t, pool, listingID)
	offers := NewOfferService(pool)
	_, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 900_000})
	wantCode(t, err, CodeSanctionsCheckFailed)
	if n := refusals("sanctions.refused", stageOffer); n != 1 {
		t.Fatalf("offer refusals audited = %d", n)
	}

	auction := publishAuction(t, pool, seller, 100_000, 200_000)
	err = NewAuctionService(pool, nil).PlaceBid(ctx, buyer, auction.Listing.ID, 100_000)
	wantCode(t, err, CodeSanctionsCheckFailed)
	if n := refusals("sanctions.refused", stageBid); n != 1 {
		t.Fatalf("bid refusals audited = %d", n)
	}

	// A deal opened while the buyer was eligible is stopped at escrow once the
	// list grows, before Escrow.com is called.
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	escrow := NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), NewDealService(pool), EscrowOptions{
		WebBase: escrowcom.SandboxWeb, WebhookToken: "escrow-webhook-token-for-tests",
	})
	_, err = escrow.Start(ctx, buyer, dealID)
	wantCode(t, err, CodeSanctionsCheckFailed)
	if n := refusals("deal.sanctions_refused", stageEscrowStart); n != 1 {
		t.Fatalf("escrow refusals audited = %d", n)
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM escrow_transactions WHERE deal_id = $1`, dealID).Scan(&live); err != nil || live != 0 {
		t.Fatalf("escrow transactions = %d, %v", live, err)
	}

	// Back to an eligible country: the offer goes through.
	exec(t, pool, `UPDATE users SET residence_country = 'DE' WHERE id = $1`, buyer)
	if _, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 900_000}); err != nil {
		t.Fatal(err)
	}
}

func TestSignupStoresCountryAndAttestation(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	terms := currentVersion(t, svc, models.LegalTerms)
	privacy := currentVersion(t, svc, models.LegalPrivacy)
	email := "elig-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity_id IN (SELECT id::text FROM users WHERE email = $1)`, email)
		_, _ = svc.pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})

	base := SignupInput{Email: email, Password: "a-long-password", DisplayName: "Ada", AcceptedTerms: terms, AcceptedPrivacy: privacy}
	_, err := svc.SignupWith(ctx, base)
	wantCode(t, err, "VALIDATION_FAILED")

	sess, err := svc.SignupWith(ctx, SignupInput{
		Email: email, Password: base.Password, DisplayName: base.DisplayName,
		AcceptedTerms: terms, AcceptedPrivacy: privacy, Country: "ir", EligibilityAttested: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sess.User.ResidenceCountry != "IR" || sess.User.EligibilityAttestedAt == nil {
		t.Fatalf("stored %+v", sess.User)
	}
	var n int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'user.eligibility_attested' AND entity_id = $1`, sess.User.ID.String()).Scan(&n); err != nil || n != 1 {
		t.Fatalf("attestation audit = %d, %v", n, err)
	}
}

func TestScreenDealPartiesRefusesAndAudits(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listingID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE action = 'deal.sanctions_refused' AND entity_id = $1`, listingID.String())
	})

	exec(t, pool, `UPDATE users SET residence_country = NULL WHERE id = $1`, buyer)
	err := screenDealParties(ctx, pool, pool, stageDealOpen, listingID, buyer, seller, &seller)
	wantCode(t, err, CodeSanctionsCheckFailed)
	var raw string
	if err := pool.QueryRow(ctx, `SELECT data::text FROM audit_log WHERE action = 'deal.sanctions_refused' AND entity_id = $1`, listingID.String()).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "buyer_missing_country") || !strings.Contains(raw, seller.String()) {
		t.Fatalf("audit = %s", raw)
	}

	exec(t, pool, `UPDATE users SET residence_country = 'IR' WHERE id = $1`, buyer)
	if err := screenDealParties(ctx, pool, pool, stageDealOpen, listingID, buyer, seller, &seller); err == nil {
		t.Fatal("a sanctioned country must be refused")
	}
	exec(t, pool, `UPDATE users SET residence_country = 'DE' WHERE id = $1`, buyer)
	if err := screenDealParties(ctx, pool, pool, stageDealOpen, listingID, buyer, seller, nil); err != nil {
		t.Fatal(err)
	}
}
