package repos

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DisputedPurchase is a payment whose cardholder asked their bank for the money back.
type DisputedPurchase struct {
	UserID        uuid.UUID
	ProductKey    string
	EntitlementID *uuid.UUID
}

// PurchasesOfPayment lists the purchases a payment paid for.
func PurchasesOfPayment(ctx context.Context, db DBTX, paymentIntent string) ([]DisputedPurchase, error) {
	if paymentIntent == "" {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT user_id, product_key, entitlement_id FROM billing_purchases
		WHERE stripe_payment_intent = $1 ORDER BY created_at, id FOR UPDATE`, paymentIntent)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DisputedPurchase])
}

// MarkPurchasesDisputed notes the dispute on a payment's purchases. It reports
// false when this dispute was already noted, so it is acted on once.
func MarkPurchasesDisputed(ctx context.Context, db DBTX, paymentIntent, disputeID string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE billing_purchases SET dispute_id = $2
		WHERE stripe_payment_intent = $1 AND dispute_id <> $2`, paymentIntent, disputeID)
	return tag.RowsAffected() > 0, err
}

// SuspendForDispute revokes what a payment bought until its dispute is decided.
// A right that had already ended is left alone.
func SuspendForDispute(ctx context.Context, db DBTX, paymentIntent, disputeID string) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET revoked_at = now(), dispute_id = $2
		WHERE revoked_at IS NULL AND id IN (SELECT entitlement_id FROM billing_purchases
			WHERE stripe_payment_intent = $1 AND entitlement_id IS NOT NULL)`, paymentIntent, disputeID)
	return err
}

// RestoreAfterDispute gives back what only this dispute had revoked. A one-time
// purchase also gets back the time it lost; Stripe sets a subscription's end.
func RestoreAfterDispute(ctx context.Context, db DBTX, disputeID string) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET revoked_at = NULL, dispute_id = '',
		ends_at = CASE WHEN source <> 'subscription' AND ends_at > revoked_at
			THEN ends_at + GREATEST(now() - GREATEST(starts_at, revoked_at), interval '0') ELSE ends_at END
		WHERE dispute_id = $1`, disputeID)
	return err
}

// CancelPaymentSubscriptions asks for the subscriptions a payment belongs to to
// be cancelled at Stripe (AccountService.cancelDeadSubscriptions does it).
func CancelPaymentSubscriptions(ctx context.Context, db DBTX, paymentIntent string) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET cancel_subscription = true
		WHERE source = 'subscription' AND stripe_ref <> '' AND id IN (SELECT entitlement_id FROM billing_purchases
			WHERE stripe_payment_intent = $1 AND entitlement_id IS NOT NULL)`, paymentIntent)
	return err
}

// PaymentKnown reports whether a purchase carries this payment.
func PaymentKnown(ctx context.Context, db DBTX, paymentIntent string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM billing_purchases WHERE stripe_payment_intent = $1)`, paymentIntent).Scan(&ok)
	return ok, err
}

// SetInvoicePayment notes the payment that settled an invoice.
func SetInvoicePayment(ctx context.Context, db DBTX, invoiceID, paymentIntent string) error {
	_, err := db.Exec(ctx, `UPDATE billing_purchases SET stripe_payment_intent = $2
		WHERE stripe_invoice_id = $1 AND stripe_payment_intent = ''`, invoiceID, paymentIntent)
	return err
}

// SubscriptionDisputed reports whether a subscription that gives this right is
// suspended by a dispute the bank hasn't decided.
func SubscriptionDisputed(ctx context.Context, db DBTX, userID uuid.UUID, grants, subjectType string, subjectID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM entitlements e JOIN billing_products bp ON bp.key = e.product_key
		WHERE e.user_id = $1 AND e.source = 'subscription' AND e.dispute_id <> '' AND (e.ends_at IS NULL OR e.ends_at > now())
		  AND COALESCE(NULLIF(bp.metadata->>'grants', ''), e.product_key) = $2
		  AND e.subject_type = $3 AND e.subject_id = $4)`, userID, grants, subjectType, subjectID).Scan(&ok)
	return ok, err
}

// InsertAdminTaskOnce opens a staff task about nobody in particular, once. Every
// task belongs to a person, so it is filed under the longest-standing admin.
func InsertAdminTaskOnce(ctx context.Context, db DBTX, kind, detail string) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, user_id, detail)
		SELECT $1, u.id, left($2, 500) FROM users u
		WHERE u.platform_role = 'admin' AND u.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM staff_tasks WHERE kind = $1 AND detail = left($2, 500))
		ORDER BY u.created_at, u.id LIMIT 1`, kind, detail)
	return err
}

// CloseDisputeTasks completes the open staff tasks about a dispute.
func CloseDisputeTasks(ctx context.Context, db DBTX, kind, disputeID, note string) error {
	_, err := db.Exec(ctx, `UPDATE staff_tasks SET status = 'done', note = $3, completed_at = now()
		WHERE kind = $1 AND status = 'open' AND position($2 IN detail) > 0`, kind, disputeID, note)
	return err
}
