package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// CodeSanctionsCheckFailed is returned when a deal cannot open because a party
// has no country of residence, or that country is on the sanctioned list
// (platform_settings.sanctioned_residence_countries). A deal refusal does not
// say which party failed, or which country.
const CodeSanctionsCheckFailed = "SANCTIONS_CHECK_FAILED"

// signupEligibility checks the age attestation and country on a new account.
// Tests and seeds pass AcceptCurrent and may omit both; HTTP signup cannot.
// A comprehensively sanctioned country may still sign up. The deal gate refuses it.
func signupEligibility(in SignupInput) (string, error) {
	raw := strings.ToUpper(strings.TrimSpace(in.Country))
	if raw != "" {
		code, ok := models.CanonicalResidenceCountry(raw)
		if !ok {
			return "", apierr.Validation("Choose a valid country of residence.")
		}
		raw = code
	}
	if in.AcceptCurrent {
		return raw, nil
	}
	if !in.EligibilityAttested {
		return "", apierr.Validation("Confirm that you are 18 or older and eligible to use Product Exit.")
	}
	if raw == "" {
		return "", apierr.Validation("Choose your country of residence.")
	}
	return raw, nil
}

// sanctionedCountriesKey is the platform_settings key holding the JSON array of
// ISO codes whose residents can't open a deal, fund escrow, make an offer or
// bid, or receive a referral payout (migration 080).
const sanctionedCountriesKey = "sanctioned_residence_countries"

// Sanctions stages, recorded on every refusal so the audit log shows where the
// check ran.
const (
	stageDealOpen       = "deal_open"
	stageEscrowStart    = "escrow_start"
	stageOffer          = "offer"
	stageCounter        = "counter_offer"
	stageBid            = "bid"
	stageReferralPayout = "referral_payout"
)

// loadSanctionedCountries reads the denylist in force. It fails closed: a
// missing, unreadable or empty setting uses models.DefaultSanctionedCountries,
// and a setting with codes that aren't countries keeps its valid codes and adds
// the defaults, so a typo can never shorten the list. Every such fallback is
// logged as an error. A database error is returned, so the action fails.
func loadSanctionedCountries(ctx context.Context, db repos.DBTX) (models.SanctionedCountries, error) {
	defaults, _ := models.NewSanctionedCountries(models.DefaultSanctionedCountries)
	var codes []string
	err := repos.GetSetting(ctx, db, sanctionedCountriesKey, &codes)
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, repos.ErrNotFound), errors.As(err, &syntaxErr), errors.As(err, &typeErr):
		slog.ErrorContext(ctx, "sanctioned countries setting missing or unreadable, using the defaults",
			"key", sanctionedCountriesKey, "err", err)
		return defaults, nil
	case err != nil:
		return nil, err
	}
	set, invalid := models.NewSanctionedCountries(codes)
	if len(invalid) > 0 || len(set) == 0 {
		slog.ErrorContext(ctx, "sanctioned countries setting has invalid or no codes, adding the defaults",
			"key", sanctionedCountriesKey, "invalid", invalid)
		for code := range defaults {
			set[code] = struct{}{}
		}
	}
	return set, nil
}

// screenDealParties refuses a deal step when either party has no country of
// residence, or when that country is on the sanctioned list in
// platform_settings. It runs when a deal opens and again when the buyer starts
// escrow, the step before money moves, so a country added to the list after a
// deal opened still stops it.
//
// read is the deal transaction, so the countries match the rows that transaction
// sees. audit is a different connection: the deal transaction rolls back on
// refusal, and the audit row has to remain. A nil audit still refuses the deal
// and logs the refusal.
//
// Stripe Identity and Escrow.com screen the parties more deeply than this list.
func screenDealParties(ctx context.Context, read repos.DBTX, audit *pgxpool.Pool, stage string, listingID, buyerID, sellerID uuid.UUID, actor *uuid.UUID) error {
	sanctioned, err := loadSanctionedCountries(ctx, read)
	if err != nil {
		return err
	}
	buyerCountry, err := repos.UserResidenceCountry(ctx, read, buyerID)
	if err != nil {
		return err
	}
	sellerCountry, err := repos.UserResidenceCountry(ctx, read, sellerID)
	if err != nil {
		return err
	}
	reasons := residenceProblems(sanctioned, buyerCountry, sellerCountry)
	if len(reasons) == 0 {
		return nil
	}
	data := map[string]any{
		"stage":         stage,
		"buyerId":       buyerID.String(),
		"sellerId":      sellerID.String(),
		"buyerCountry":  buyerCountry,
		"sellerCountry": sellerCountry,
		"reasons":       reasons,
	}
	slog.WarnContext(ctx, "deal sanctions check refused",
		"stage", stage, "listing_id", listingID, "buyer_id", buyerID, "seller_id", sellerID, "reasons", reasons)
	auditRefusal(ctx, audit, actor, "deal.sanctions_refused", "listing", listingID, data)
	return apierr.New(http.StatusForbidden, CodeSanctionsCheckFailed,
		"This deal can't go ahead until both parties have an eligible country of residence on file.")
}

// partyScreen says where a one-person sanctions check runs and what to record.
type partyScreen struct {
	stage      string
	entityType string
	entityID   uuid.UUID
	actor      *uuid.UUID // who acted; nil records a system audit row
	message    string     // shown to the caller on refusal
}

// screenParty refuses a step for one person (the bidder, the person making or
// countering an offer, a referrer being paid) when their country of residence
// is missing or sanctioned. Like screenDealParties it reads through read and
// audits through audit, so a refusal inside a rolled-back transaction is kept.
func screenParty(ctx context.Context, read repos.DBTX, audit *pgxpool.Pool, userID uuid.UUID, p partyScreen) error {
	sanctioned, err := loadSanctionedCountries(ctx, read)
	if err != nil {
		return err
	}
	country, err := repos.UserResidenceCountry(ctx, read, userID)
	if err != nil {
		return err
	}
	reason := countryProblem(sanctioned, country)
	if reason == "" {
		return nil
	}
	slog.WarnContext(ctx, "sanctions check refused", "stage", p.stage, "user_id", userID, "reason", reason)
	auditRefusal(ctx, audit, p.actor, "sanctions.refused", p.entityType, p.entityID, map[string]any{
		"stage": p.stage, "userId": userID.String(), "country": country, "reason": reason,
	})
	message := p.message
	if message == "" {
		message = "This can't go ahead because of the country of residence on your account. Contact support if it is wrong."
	}
	return apierr.New(http.StatusForbidden, CodeSanctionsCheckFailed, message)
}

func auditRefusal(ctx context.Context, audit *pgxpool.Pool, actor *uuid.UUID, action, entityType string, entityID uuid.UUID, data map[string]any) {
	if audit == nil {
		return
	}
	var err error
	if actor != nil {
		err = repos.AddAudit(ctx, audit, *actor, action, entityType, entityID, data)
	} else {
		err = repos.AddSystemAudit(ctx, audit, action, entityType, entityID, data)
	}
	if err != nil {
		slog.ErrorContext(ctx, "sanctions refusal audit failed", "err", err, "action", action, "entity_id", entityID)
	}
}

// countryProblem is "missing_country", "sanctioned_country" or "" when the
// country is eligible.
func countryProblem(sanctioned models.SanctionedCountries, country string) string {
	switch {
	case country == "":
		return "missing_country"
	case sanctioned.Has(country):
		return "sanctioned_country"
	}
	return ""
}

func residenceProblems(sanctioned models.SanctionedCountries, buyerCountry, sellerCountry string) []string {
	var out []string
	for _, side := range []struct{ role, country string }{
		{"buyer", buyerCountry},
		{"seller", sellerCountry},
	} {
		if p := countryProblem(sanctioned, side.country); p != "" {
			out = append(out, side.role+"_"+p)
		}
	}
	return out
}

// sanctionsRefusal reports a refusal from screenDealParties or screenParty.
func sanctionsRefusal(err error) bool {
	var apiErr *apierr.Error
	return errors.As(err, &apiErr) && apiErr.Code == CodeSanctionsCheckFailed
}
