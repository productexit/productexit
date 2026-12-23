package service

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// moderationRules are platform_settings.moderation_rules: the thresholds for
// automated listing flags.
type moderationRules struct {
	MaxPriceToAnnualRevenue float64 `json:"maxPriceToAnnualRevenue"`
	MRRMismatchPercent      float64 `json:"mrrMismatchPercent"`
	NewSellerDays           int     `json:"newSellerDays"`
}

func loadModerationRules(ctx context.Context, db repos.DBTX) (moderationRules, error) {
	r := moderationRules{MaxPriceToAnnualRevenue: 10, MRRMismatchPercent: 20, NewSellerDays: 7}
	err := repos.GetSetting(ctx, db, "moderation_rules", &r)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return r, err
	}
	return r, nil
}

// reviewRequired reports whether publishing must wait for staff, per
// platform_settings.listing_review_mode.
func reviewRequired(ctx context.Context, db repos.DBTX, sellerID, listingID uuid.UUID) (bool, error) {
	var mode string
	if err := repos.GetSetting(ctx, db, "listing_review_mode", &mode); err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	switch mode {
	case models.ReviewAll:
		return true, nil
	case models.ReviewFirstListing:
		n, err := repos.SellerPublishedCount(ctx, db, sellerID, listingID)
		return n == 0, err
	}
	return false, nil
}

// flagRiskyListing adds automated flags for a listing that is going live or
// into review. Flags never block publishing: they put it in front of staff.
func flagRiskyListing(ctx context.Context, db repos.DBTX, listingID uuid.UUID) error {
	rules, err := loadModerationRules(ctx, db)
	if err != nil {
		return err
	}
	sig, err := repos.LoadModerationSignals(ctx, db, listingID)
	if err != nil {
		return err
	}
	add := func(reason, detail string) error {
		_, err := repos.InsertListingFlag(ctx, db, listingID, "system", reason, detail, nil)
		return err
	}
	// A channel has no MRR and no domain step, so those rules don't apply to it.
	software := sig.AssetType != models.AssetSocialChannel
	if software && sig.MRRCents != nil && *sig.MRRCents > 0 && rules.MaxPriceToAnnualRevenue > 0 {
		annual := float64(*sig.MRRCents) * 12
		if float64(sig.AskingCents) > rules.MaxPriceToAnnualRevenue*annual {
			if err := add("price_high", "Asking price is more than "+trimFloat(rules.MaxPriceToAnnualRevenue)+"x annualised revenue."); err != nil {
				return err
			}
		}
	}
	if software && sig.SelfReportedMRR != nil && sig.ConnectorMRR != nil && *sig.ConnectorMRR > 0 && rules.MRRMismatchPercent > 0 {
		limit := float64(*sig.ConnectorMRR) * (1 + rules.MRRMismatchPercent/100)
		if float64(*sig.SelfReportedMRR) >= limit {
			if err := add("mrr_mismatch", "Self-reported MRR is "+trimFloat(rules.MRRMismatchPercent)+"% or more above the connected figure."); err != nil {
				return err
			}
		}
	}
	if software && sig.WebsiteURL != "" && !sig.DomainVerified {
		if err := add("domain_unverified", "A website is listed but its domain isn't verified."); err != nil {
			return err
		}
	}
	if rules.NewSellerDays > 0 && time.Since(sig.SellerCreatedAt) < time.Duration(rules.NewSellerDays)*24*time.Hour {
		if err := add("new_seller", "The seller's account is under "+trimFloat(float64(rules.NewSellerDays))+" days old."); err != nil {
			return err
		}
	}
	return nil
}

func trimFloat(f float64) string {
	return strconvFloat(f)
}

func strconvFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
