package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// LOIDraft is a replacement for the editable letter of intent. Saving it
// clears both signatures.
type LOIDraft struct {
	AmountCents     int64
	Assets          string
	DDDays          int
	ExclusivityDays int
	TargetClose     time.Time
	SupportDays     int
	Conditions      string
	GoverningLaw    string
}

// SaveLOIDraft replaces the draft and clears both signatures.
func SaveLOIDraft(ctx context.Context, db DBTX, dealID uuid.UUID, d LOIDraft) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET amount_cents = $2, loi_assets = $3, dd_days = $4, exclusivity_days = $5, target_close = $6,
		    loi_support_days = $7, loi_conditions = $8, governing_law = $9,
		    loi_buyer_signed_at = NULL, loi_seller_signed_at = NULL,
		    loi_buyer_signed_name = '', loi_seller_signed_name = '', updated_at = now()
		WHERE id = $1 AND status = 'loi'`,
		dealID, d.AmountCents, d.Assets, d.DDDays, d.ExclusivityDays, d.TargetClose, d.SupportDays, d.Conditions, d.GoverningLaw)
	return err
}

// ClearLOISignatures removes both signatures from a draft whose terms changed
// other than through SaveLOIDraft.
func ClearLOISignatures(ctx context.Context, db DBTX, dealID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET loi_buyer_signed_at = NULL, loi_seller_signed_at = NULL,
		    loi_buyer_signed_name = '', loi_seller_signed_name = '', updated_at = now()
		WHERE id = $1 AND status = 'loi'`, dealID)
	return err
}

// SignLOI records one party's signature on the draft. False if they already signed.
func SignLOI(ctx context.Context, db DBTX, dealID uuid.UUID, asBuyer bool, signedName string) (bool, error) {
	at, name := "loi_seller_signed_at", "loi_seller_signed_name"
	if asBuyer {
		at, name = "loi_buyer_signed_at", "loi_buyer_signed_name"
	}
	tag, err := db.Exec(ctx, `UPDATE deals SET `+at+` = now(), `+name+` = $2, updated_at = now()
		WHERE id = $1 AND status = 'loi' AND `+at+` IS NULL`, dealID, signedName)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// LOISignatures are the names and times on the draft, read back after a signature.
type LOISignatures struct {
	BuyerAt, SellerAt     *time.Time
	BuyerName, SellerName string
}

// ReadLOISignatures loads the draft signatures inside the caller's transaction.
func ReadLOISignatures(ctx context.Context, db DBTX, dealID uuid.UUID) (LOISignatures, error) {
	var s LOISignatures
	err := db.QueryRow(ctx, `SELECT loi_buyer_signed_at, loi_seller_signed_at, loi_buyer_signed_name, loi_seller_signed_name
		FROM deals WHERE id = $1`, dealID).Scan(&s.BuyerAt, &s.SellerAt, &s.BuyerName, &s.SellerName)
	return s, err
}

// StartDueDiligence moves a signed LOI into due diligence and stores the frozen text.
func StartDueDiligence(ctx context.Context, db DBTX, dealID uuid.UUID, body string, buyerAt, sellerAt time.Time, buyerName, sellerName string, ddEnds, exclusivityEnds time.Time) error {
	if _, err := db.Exec(ctx, `
		INSERT INTO deal_agreements (deal_id, kind, body, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name)
		VALUES ($1, 'loi', $2, $3, $4, $5, $6)`,
		dealID, body, buyerAt, sellerAt, buyerName, sellerName); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE deals SET status = 'due_diligence', dd_ends_at = $2, exclusivity_ends_at = $3, updated_at = now()
		WHERE id = $1 AND status = 'loi'`, dealID, ddEnds, exclusivityEnds)
	return err
}

// PausedOffer is a pending offer frozen for exclusivity.
type PausedOffer struct {
	ID          uuid.UUID
	BuyerID     uuid.UUID
	AmountCents int64
	Currency    string
}

// lockListingForOffers takes the listing's row lock before a change to its
// offers, so every path locks the listing first and then the offers. It is a
// no-op for a caller that already holds it.
func lockListingForOffers(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `SELECT 1 FROM listings WHERE id = $1 FOR UPDATE`, listingID)
	return err
}

// PauseOtherOffers freezes every pending offer on the listing. The accepted
// offer is no longer pending, so it is left alone.
func PauseOtherOffers(ctx context.Context, db DBTX, listingID uuid.UUID) ([]PausedOffer, error) {
	if err := lockListingForOffers(ctx, db, listingID); err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		UPDATE offers SET paused_at = now()
		WHERE listing_id = $1 AND status = 'pending' AND paused_at IS NULL
		RETURNING id, buyer_id, amount_cents, currency`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PausedOffer
	for rows.Next() {
		var o PausedOffer
		if err := rows.Scan(&o.ID, &o.BuyerID, &o.AmountCents, &o.Currency); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ResumePausedOffers puts frozen offers back and extends each expiry by the
// time it spent paused.
func ResumePausedOffers(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	if err := lockListingForOffers(ctx, db, listingID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE offers SET
		    expires_at = CASE WHEN expires_at IS NOT NULL THEN expires_at + (now() - paused_at) ELSE expires_at END,
		    paused_at = NULL
		WHERE listing_id = $1 AND status = 'pending' AND paused_at IS NOT NULL`, listingID)
	return err
}

// DeclinePausedOffers ends offers that were waiting out exclusivity. Competing
// offers are not emailed when a deal becomes binding.
func DeclinePausedOffers(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	if err := lockListingForOffers(ctx, db, listingID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE offers SET status = 'declined', decided_at = now(), paused_at = NULL
		WHERE listing_id = $1 AND status = 'pending' AND paused_at IS NOT NULL`, listingID)
	return err
}

// RequestProceed marks that the buyer wants the purchase agreements.
func RequestProceed(ctx context.Context, db DBTX, dealID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE deals SET proceed_requested_at = now(), updated_at = now()
		WHERE id = $1 AND status = 'due_diligence' AND proceed_requested_at IS NULL`, dealID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ConfirmProceed moves the deal to the binding agreements and applies the LOI's support term.
func ConfirmProceed(ctx context.Context, db DBTX, dealID uuid.UUID, supportDays int) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET status = 'awaiting_signatures', support_days = $2, updated_at = now()
		WHERE id = $1 AND status = 'due_diligence'`, dealID, supportDays)
	return err
}

// SetAgreementBody sets the text of an agreement nobody has signed. Signed
// text never changes.
func SetAgreementBody(ctx context.Context, db DBTX, dealID uuid.UUID, kind, body string) error {
	_, err := db.Exec(ctx, `UPDATE deal_agreements SET body = $3
		WHERE deal_id = $1 AND kind = $2 AND buyer_signed_at IS NULL AND seller_signed_at IS NULL`, dealID, kind, body)
	return err
}

// ExclusiveBuyer is the buyer whose signed LOI still has exclusivity left.
// uuid.Nil when exclusivity is not active.
func ExclusiveBuyer(ctx context.Context, db DBTX, listingID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT buyer_id FROM deals
		WHERE listing_id = $1 AND status = 'due_diligence' AND exclusivity_ends_at > now()
		LIMIT 1`, listingID).Scan(&id)
	if err != nil {
		if errors.Is(translate(err), ErrNotFound) {
			return uuid.Nil, nil
		}
		return uuid.Nil, err
	}
	return id, nil
}

// ListingUnderLOI reports whether the public page should say "Under LOI".
func ListingUnderLOI(ctx context.Context, db DBTX, listingID uuid.UUID) (bool, error) {
	var under bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM deals
			WHERE listing_id = $1 AND status = 'due_diligence' AND exclusivity_ends_at > now()
		)`, listingID).Scan(&under)
	return under, err
}

// OpenAmendment returns the unsigned exclusivity amendment, if there is one.
func OpenAmendment(ctx context.Context, db DBTX, dealID uuid.UUID) (models.LOIAmendment, error) {
	var a models.LOIAmendment
	err := db.QueryRow(ctx, `
		SELECT id, exclusivity_ends_at, body, proposed_by, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name
		FROM loi_amendments WHERE deal_id = $1 AND applied_at IS NULL`, dealID).
		Scan(&a.ID, &a.ExclusivityEndsAt, &a.Body, &a.ProposedBy, &a.BuyerSignedAt, &a.SellerSignedAt, &a.BuyerSignedName, &a.SellerSignedName)
	return a, translate(err)
}

// ReplaceAmendment deletes any unsigned amendment and inserts a new one already
// signed by the proposer.
func ReplaceAmendment(ctx context.Context, db DBTX, dealID uuid.UUID, a models.LOIAmendment) (uuid.UUID, error) {
	// The audit record of a signature on the replaced proposal is kept, marked as superseded.
	if _, err := db.Exec(ctx, `UPDATE signature_records SET voided_at = now(), void_reason = 'replaced by a new proposal'
		WHERE deal_id = $1 AND subject = 'loi_amendment' AND voided_at IS NULL
		  AND amendment_id IN (SELECT id FROM loi_amendments WHERE deal_id = $1 AND applied_at IS NULL)`, dealID); err != nil {
		return uuid.Nil, err
	}
	if _, err := db.Exec(ctx, `DELETE FROM loi_amendments WHERE deal_id = $1 AND applied_at IS NULL`, dealID); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO loi_amendments (deal_id, proposed_by, exclusivity_ends_at, body,
		    buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		dealID, a.ProposedBy, a.ExclusivityEndsAt, a.Body, a.BuyerSignedAt, a.SellerSignedAt, a.BuyerSignedName, a.SellerSignedName).Scan(&id)
	return id, err
}

// SignAmendment records the other party's signature. False if they already signed or none is open.
func SignAmendment(ctx context.Context, db DBTX, dealID uuid.UUID, asBuyer bool, signedName string) (bool, error) {
	at, name := "seller_signed_at", "seller_signed_name"
	if asBuyer {
		at, name = "buyer_signed_at", "buyer_signed_name"
	}
	tag, err := db.Exec(ctx, `UPDATE loi_amendments SET `+at+` = now(), `+name+` = $2
		WHERE deal_id = $1 AND applied_at IS NULL AND `+at+` IS NULL`, dealID, signedName)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ApplyAmendment freezes a fully signed amendment onto the deal and clears the
// reminder marks so the new end date is reminded afresh.
func ApplyAmendment(ctx context.Context, db DBTX, dealID uuid.UUID, body string, ends time.Time) error {
	tag, err := db.Exec(ctx, `
		UPDATE loi_amendments SET applied_at = now(), body = $2
		WHERE deal_id = $1 AND applied_at IS NULL AND buyer_signed_at IS NOT NULL AND seller_signed_at IS NOT NULL`, dealID, body)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	_, err = db.Exec(ctx, `
		UPDATE deals SET exclusivity_ends_at = $2, exclusivity_reminded_3d_at = NULL, exclusivity_reminded_at = NULL, updated_at = now()
		WHERE id = $1`, dealID, ends)
	return err
}

// ExclusivityReminder is a due-diligence deal that needs a reminder.
type ExclusivityReminder struct {
	DealID uuid.UUID
	EndsAt time.Time
	Due    bool // exclusivity has ended; otherwise the 3-day warning is due
}

// ClaimExclusivityReminders locks deals whose reminder is due.
func ClaimExclusivityReminders(ctx context.Context, db DBTX, limit int) ([]ExclusivityReminder, error) {
	rows, err := db.Query(ctx, `
		SELECT id, exclusivity_ends_at, exclusivity_ends_at <= now()
		FROM deals
		WHERE status = 'due_diligence' AND exclusivity_ends_at IS NOT NULL
		  AND (
		    (exclusivity_reminded_at IS NULL AND exclusivity_ends_at <= now())
		    OR (exclusivity_reminded_3d_at IS NULL AND exclusivity_ends_at > now() AND exclusivity_ends_at <= now() + interval '3 days')
		  )
		ORDER BY exclusivity_ends_at
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExclusivityReminder
	for rows.Next() {
		var r ExclusivityReminder
		if err := rows.Scan(&r.DealID, &r.EndsAt, &r.Due); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkExclusivityReminded stamps the reminder that was just sent. A deal that
// has already ended also stamps the 3-day mark so it is not sent late.
func MarkExclusivityReminded(ctx context.Context, db DBTX, dealID uuid.UUID, due bool) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET
		    exclusivity_reminded_at = CASE WHEN $2 THEN now() ELSE exclusivity_reminded_at END,
		    exclusivity_reminded_3d_at = CASE WHEN $2 THEN now() ELSE now() END
		WHERE id = $1`, dealID, due)
	return err
}
