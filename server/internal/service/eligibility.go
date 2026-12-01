package service

import (
	"context"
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
// has no country of residence, or that country is on the comprehensive-sanctions
// denylist. The message does not say which party failed, or which country.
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

// screenDealParties refuses to open a deal when either party has no country of
// residence, or when that country is comprehensively sanctioned.
//
// read is the deal transaction, so the countries match the rows that transaction
// sees. audit is a different connection: the deal transaction rolls back on
// refusal, and the audit row has to remain. A nil audit still refuses the deal
// and logs the refusal.
//
// Stripe Identity and Escrow.com screen the parties more deeply than this list.
// Counsel still has to review the denylist in models/country.go before launch.
func screenDealParties(ctx context.Context, read repos.DBTX, audit *pgxpool.Pool, listingID, buyerID, sellerID uuid.UUID, actor *uuid.UUID) error {
	buyerCountry, err := repos.UserResidenceCountry(ctx, read, buyerID)
	if err != nil {
		return err
	}
	sellerCountry, err := repos.UserResidenceCountry(ctx, read, sellerID)
	if err != nil {
		return err
	}
	reasons := residenceProblems(buyerCountry, sellerCountry)
	if len(reasons) == 0 {
		return nil
	}
	data := map[string]any{
		"buyerId":       buyerID.String(),
		"sellerId":      sellerID.String(),
		"buyerCountry":  buyerCountry,
		"sellerCountry": sellerCountry,
		"reasons":       reasons,
	}
	slog.WarnContext(ctx, "deal sanctions check refused",
		"listing_id", listingID, "buyer_id", buyerID, "seller_id", sellerID, "reasons", reasons)
	if audit != nil {
		var auditErr error
		if actor != nil {
			auditErr = repos.AddAudit(ctx, audit, *actor, "deal.sanctions_refused", "listing", listingID, data)
		} else {
			auditErr = repos.AddSystemAudit(ctx, audit, "deal.sanctions_refused", "listing", listingID, data)
		}
		if auditErr != nil {
			slog.ErrorContext(ctx, "deal sanctions refusal audit failed", "err", auditErr, "listing_id", listingID)
		}
	}
	return apierr.New(http.StatusForbidden, CodeSanctionsCheckFailed,
		"A deal can't be opened until both parties have an eligible country of residence on file.")
}

func residenceProblems(buyerCountry, sellerCountry string) []string {
	var out []string
	for _, side := range []struct{ role, country string }{
		{"buyer", buyerCountry},
		{"seller", sellerCountry},
	} {
		switch {
		case side.country == "":
			out = append(out, side.role+"_missing_country")
		case models.SanctionedResidence(side.country):
			out = append(out, side.role+"_sanctioned_country")
		}
	}
	return out
}

// sanctionsRefusal reports a deal-open refusal from screenDealParties.
func sanctionsRefusal(err error) bool {
	var apiErr *apierr.Error
	return errors.As(err, &apiErr) && apiErr.Code == CodeSanctionsCheckFailed
}
