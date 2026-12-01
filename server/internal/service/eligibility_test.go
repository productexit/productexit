package service

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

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
	if got := residenceProblems("US", "DE"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems("", "US"); !slices.Equal(got, []string{"buyer_missing_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems("IR", ""); !slices.Equal(got, []string{"buyer_sanctioned_country", "seller_missing_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems("kp", "SY"); !slices.Equal(got, []string{"buyer_sanctioned_country", "seller_sanctioned_country"}) {
		t.Fatalf("%v", got)
	}
	if got := residenceProblems("RU", "UA"); len(got) != 0 {
		t.Fatalf("RU and UA are not on the comprehensive denylist: %v", got)
	}
	if !models.SanctionedResidence("CU") {
		t.Fatal("Cuba is comprehensively sanctioned")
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
	err := screenDealParties(ctx, pool, pool, listingID, buyer, seller, &seller)
	wantCode(t, err, CodeSanctionsCheckFailed)
	var raw string
	if err := pool.QueryRow(ctx, `SELECT data::text FROM audit_log WHERE action = 'deal.sanctions_refused' AND entity_id = $1`, listingID.String()).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "buyer_missing_country") || !strings.Contains(raw, seller.String()) {
		t.Fatalf("audit = %s", raw)
	}

	exec(t, pool, `UPDATE users SET residence_country = 'IR' WHERE id = $1`, buyer)
	if err := screenDealParties(ctx, pool, pool, listingID, buyer, seller, &seller); err == nil {
		t.Fatal("a sanctioned country must be refused")
	}
	exec(t, pool, `UPDATE users SET residence_country = 'DE' WHERE id = $1`, buyer)
	if err := screenDealParties(ctx, pool, pool, listingID, buyer, seller, nil); err != nil {
		t.Fatal(err)
	}
}
