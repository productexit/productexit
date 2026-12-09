package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Checkr bills Product Exit for every report, so the person taking a check pays
// for it first: a one-time `background_check` purchase, used up when a new
// Checkr invitation is created (in the same transaction, so a Checkr failure
// gives it back). An invitation that ends without a report (expired or
// cancelled) can be reopened on the same purchase, because Checkr charges for
// reports, not invitations. platform_settings.background_check_requires_payment
// = false makes checks free (the platform pays); a missing value means paid.

// errBackgroundCheckPayment is returned when a check needs a purchase first.
var errBackgroundCheckPayment = apierr.New(http.StatusPaymentRequired, CodePurchaseRequired,
	"Pay for the background check before starting it.")

func backgroundCheckRequiresPayment(ctx context.Context, db repos.DBTX) (bool, error) {
	required := true
	if err := repos.GetSetting(ctx, db, "background_check_requires_payment", &required); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return true, fmt.Errorf("read background_check_requires_payment: %w", err)
	}
	return required, nil
}

// BackgroundCheckOffer is what the profile page needs to show the check's price.
type BackgroundCheckOffer struct {
	// Available is false when Checkr is not configured.
	Available bool `json:"available"`
	// PaymentRequired is false when the platform pays for checks.
	PaymentRequired bool `json:"paymentRequired"`
	// Paid means the next check is already paid for (an unused purchase, or
	// an unfinished invitation that can be reopened).
	Paid bool `json:"paid"`
	// ForSale is true when the check can be bought now (active and synced to Stripe).
	ForSale     bool   `json:"forSale"`
	ProductKey  string `json:"productKey"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
}

// BackgroundChecksOffered reports whether anyone can get a background check
// now: Checkr is configured and, when checks are paid, the catalog item is on
// sale (active and synced to Stripe). The SPA hides background checks until it is.
func (s *ProfileService) BackgroundChecksOffered(ctx context.Context) (bool, error) {
	if client, _, _, _ := s.checkrConfig(); client == nil {
		return false, nil
	}
	required, err := backgroundCheckRequiresPayment(ctx, s.pool)
	if err != nil || !required {
		return err == nil, err
	}
	product, err := repos.GetBillingProduct(ctx, s.pool, backgroundKey)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return product.Active && product.StripePriceID != "", nil
}

// BackgroundCheckOffer reports whether the caller has to pay for their next check, and how much.
func (s *ProfileService) BackgroundCheckOffer(ctx context.Context, userID uuid.UUID) (BackgroundCheckOffer, error) {
	client, _, _, _ := s.checkrConfig()
	out := BackgroundCheckOffer{Available: client != nil, ProductKey: backgroundKey}
	required, err := backgroundCheckRequiresPayment(ctx, s.pool)
	if err != nil {
		return out, err
	}
	out.PaymentRequired = required
	if !required {
		return out, nil
	}
	product, err := repos.GetBillingProduct(ctx, s.pool, backgroundKey)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, err
	}
	if err == nil {
		out.ForSale = product.Active && product.StripePriceID != ""
		out.AmountCents, out.Currency = product.AmountCents, product.Currency
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return out, err
	}
	out.Paid, err = backgroundCheckPaid(ctx, s.pool, user)
	return out, err
}

// backgroundCheckPaid reports whether the user's next check needs no new purchase.
func backgroundCheckPaid(ctx context.Context, db repos.DBTX, u models.User) (bool, error) {
	if reusable, err := reusableBackgroundPurchase(ctx, db, u); err != nil || reusable {
		return reusable, err
	}
	return repos.HasUnusedEntitlement(ctx, db, u.ID, backgroundKey)
}

// reusableBackgroundPurchase reports whether the current invitation was paid
// for and ended without a report, so a new invitation can use the same purchase.
func reusableBackgroundPurchase(ctx context.Context, db repos.DBTX, u models.User) (bool, error) {
	switch u.BackgroundCheckStatus {
	case models.BackgroundPending, models.BackgroundExpired, models.BackgroundCanceled:
	default:
		return false, nil
	}
	if u.CheckrReportID != "" {
		return false, nil
	}
	return repos.BackgroundCheckPurchaseStands(ctx, db, u.ID)
}

// payForBackgroundCheck runs inside StartBackgroundCheck's transaction, after
// the user row is locked and before Checkr is asked for a new invitation.
func payForBackgroundCheck(ctx context.Context, db repos.DBTX, u models.User) error {
	required, err := backgroundCheckRequiresPayment(ctx, db)
	if err != nil || !required {
		return err
	}
	if reusable, err := reusableBackgroundPurchase(ctx, db, u); err != nil || reusable {
		return err
	}
	id, ok, err := repos.ConsumeUnusedEntitlement(ctx, db, u.ID, backgroundKey)
	if err != nil {
		return err
	}
	if !ok {
		return errBackgroundCheckPayment
	}
	return repos.SetBackgroundCheckPurchase(ctx, db, u.ID, id)
}

// checkBackgroundCheckPurchase refuses a checkout the user can't use: Checkr
// isn't configured, the check is free, they have nothing to start, or the
// next check is already paid for.
func (s *BillingService) checkBackgroundCheckPurchase(ctx context.Context, userID uuid.UUID) error {
	if s.settings != nil && s.settings.Get("CHECKR_API_KEY") == "" {
		return apierr.Unavailable("Background checks are not available at the moment.")
	}
	required, err := backgroundCheckRequiresPayment(ctx, s.pool)
	if err != nil {
		return err
	}
	if !required {
		return apierr.Conflict("Background checks are free. Start one from your profile.")
	}
	u, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	if u.FirstName == "" || u.LastName == "" {
		return apierr.Validation("Save your first and last name before paying for a background check.")
	}
	switch u.BackgroundCheckStatus {
	case models.BackgroundClear:
		return apierr.Conflict("Your background check is already clear.")
	case models.BackgroundSuspended:
		return apierr.Conflict("Checkr is waiting on more information for your current background check.")
	case models.BackgroundPending:
		if u.CheckrReportID != "" {
			return apierr.Conflict("Checkr is running your background check.")
		}
		if u.CheckrInvitationURL != "" && u.CheckrInvitationExpiresAt != nil && time.Now().Before(*u.CheckrInvitationExpiresAt) {
			return apierr.Conflict("Your background check is already in progress.")
		}
	}
	paid, err := backgroundCheckPaid(ctx, s.pool, u)
	if err != nil {
		return err
	}
	if paid {
		return apierr.Conflict("Your next background check is already paid for. Start it from your profile.")
	}
	return nil
}
