package repos

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

const billingProductColumns = `key, name, description, kind, amount_cents, currency, interval, active,
	stripe_product_id, stripe_price_id, metadata`

type billingRow interface{ Scan(dest ...any) error }

func scanBillingProduct(row billingRow) (models.BillingProduct, error) {
	var p models.BillingProduct
	var meta []byte
	if err := row.Scan(&p.Key, &p.Name, &p.Description, &p.Kind, &p.AmountCents, &p.Currency, &p.Interval,
		&p.Active, &p.StripeProductID, &p.StripePriceID, &meta); err != nil {
		return p, translate(err)
	}
	p.Metadata = map[string]any{}
	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &p.Metadata); err != nil {
			return p, err
		}
	}
	p.Synced = p.StripePriceID != ""
	return p, nil
}

// GetBillingProduct loads a catalog entry by key.
func GetBillingProduct(ctx context.Context, db DBTX, key string) (models.BillingProduct, error) {
	return scanBillingProduct(db.QueryRow(ctx, `SELECT `+billingProductColumns+` FROM billing_products WHERE key = $1`, key))
}

// ListBillingProducts returns the catalog, sorted by key.
func ListBillingProducts(ctx context.Context, db DBTX, activeOnly bool) ([]models.BillingProduct, error) {
	rows, err := db.Query(ctx, `SELECT `+billingProductColumns+` FROM billing_products WHERE ($1 = false OR active) ORDER BY key`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BillingProduct{}
	for rows.Next() {
		p, err := scanBillingProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveBillingProduct inserts or updates a catalog entry, Stripe ids included.
func SaveBillingProduct(ctx context.Context, db DBTX, p models.BillingProduct) (models.BillingProduct, error) {
	meta, err := json.Marshal(p.Metadata)
	if err != nil {
		return p, err
	}
	return scanBillingProduct(db.QueryRow(ctx, `
		INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, interval, active,
			stripe_product_id, stripe_price_id, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (key) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description,
			kind = EXCLUDED.kind, amount_cents = EXCLUDED.amount_cents, currency = EXCLUDED.currency,
			interval = EXCLUDED.interval, active = EXCLUDED.active,
			stripe_product_id = EXCLUDED.stripe_product_id, stripe_price_id = EXCLUDED.stripe_price_id,
			metadata = EXCLUDED.metadata, updated_at = now()
		RETURNING `+billingProductColumns,
		p.Key, p.Name, p.Description, p.Kind, p.AmountCents, p.Currency, p.Interval, p.Active,
		p.StripeProductID, p.StripePriceID, meta))
}

// BillingCustomerID returns the user's Stripe customer id, or ErrNotFound.
func BillingCustomerID(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var id string
	err := db.QueryRow(ctx, `SELECT stripe_customer_id FROM billing_customers WHERE user_id = $1`, userID).Scan(&id)
	return id, translate(err)
}

// SaveBillingCustomer records the customer. A second writer loses quietly.
func SaveBillingCustomer(ctx context.Context, db DBTX, userID uuid.UUID, customerID string) error {
	_, err := db.Exec(ctx, `INSERT INTO billing_customers (user_id, stripe_customer_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, customerID)
	return err
}

// OwnsProduct reports whether the user owns the Studio product.
func OwnsProduct(ctx context.Context, db DBTX, userID, productID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND owner_id = $2)`, productID, userID).Scan(&ok)
	return ok, err
}

const purchaseColumns = `p.id, p.user_id, p.product_key, bp.name, p.subject_type, p.subject_id, p.status,
	p.amount_cents, p.currency, p.created_at, p.paid_at`

func scanPurchase(row billingRow) (models.Purchase, error) {
	var p models.Purchase
	err := row.Scan(&p.ID, &p.UserID, &p.ProductKey, &p.ProductName, &p.SubjectType, &p.SubjectID, &p.Status,
		&p.AmountCents, &p.Currency, &p.CreatedAt, &p.PaidAt)
	return p, translate(err)
}

// InsertPendingPurchase records a Checkout Session before the redirect. A
// session already recorded (the webhook beat us to it) is left alone.
func InsertPendingPurchase(ctx context.Context, db DBTX, userID uuid.UUID, key, subjectType string, subjectID uuid.UUID, amountCents int64, currency, sessionID string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO billing_purchases (user_id, product_key, subject_type, subject_id, amount_cents, currency, stripe_checkout_session_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (stripe_checkout_session_id) DO NOTHING`,
		userID, key, subjectType, subjectID, amountCents, currency, sessionID)
	return err
}

// LockPurchaseBySession loads a purchase for update, optionally for one user.
func LockPurchaseBySession(ctx context.Context, db DBTX, sessionID string, userID *uuid.UUID) (models.Purchase, error) {
	return scanPurchase(db.QueryRow(ctx, `SELECT `+purchaseColumns+`
		FROM billing_purchases p JOIN billing_products bp ON bp.key = p.product_key
		WHERE p.stripe_checkout_session_id = $1 AND ($2::uuid IS NULL OR p.user_id = $2)
		FOR UPDATE OF p`, sessionID, userID))
}

// GetPurchaseBySession loads a purchase owned by the user.
func GetPurchaseBySession(ctx context.Context, db DBTX, userID uuid.UUID, sessionID string) (models.Purchase, error) {
	return scanPurchase(db.QueryRow(ctx, `SELECT `+purchaseColumns+`
		FROM billing_purchases p JOIN billing_products bp ON bp.key = p.product_key
		WHERE p.stripe_checkout_session_id = $1 AND p.user_id = $2`, sessionID, userID))
}

// MarkPurchasePaid settles a purchase and links its entitlement.
func MarkPurchasePaid(ctx context.Context, db DBTX, id uuid.UUID, amountCents int64, currency, paymentIntent string, entitlementID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE billing_purchases SET status = 'paid', paid_at = now(), entitlement_id = $2,
			amount_cents = CASE WHEN $3 > 0 THEN $3 ELSE amount_cents END,
			currency = CASE WHEN $4 <> '' THEN $4 ELSE currency END, stripe_payment_intent = $5
		WHERE id = $1`, id, entitlementID, amountCents, currency, paymentIntent)
	return err
}

// ExpirePurchase marks an abandoned Checkout Session.
func ExpirePurchase(ctx context.Context, db DBTX, sessionID string) error {
	_, err := db.Exec(ctx, `UPDATE billing_purchases SET status = 'expired' WHERE stripe_checkout_session_id = $1 AND status = 'pending'`, sessionID)
	return err
}

// ListPurchases returns a user's purchases, newest first, leaving out checkouts never paid.
func ListPurchases(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.Purchase, error) {
	rows, err := db.Query(ctx, `SELECT `+purchaseColumns+`
		FROM billing_purchases p JOIN billing_products bp ON bp.key = p.product_key
		WHERE p.user_id = $1 AND p.status IN ('paid', 'refunded') ORDER BY p.created_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Purchase{}
	for rows.Next() {
		p, err := scanPurchase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RefundPurchases marks the purchases of a payment refunded and revokes what they granted.
func RefundPurchases(ctx context.Context, db DBTX, paymentIntent string) (int64, error) {
	if paymentIntent == "" {
		return 0, nil
	}
	if _, err := db.Exec(ctx, `
		UPDATE entitlements SET revoked_at = COALESCE(revoked_at, now()), dispute_id = ''
		WHERE (revoked_at IS NULL OR dispute_id <> '') AND id IN (SELECT entitlement_id FROM billing_purchases
			WHERE stripe_payment_intent = $1 AND entitlement_id IS NOT NULL)`, paymentIntent); err != nil {
		return 0, err
	}
	tag, err := db.Exec(ctx, `UPDATE billing_purchases SET status = 'refunded' WHERE stripe_payment_intent = $1 AND status = 'paid'`, paymentIntent)
	return tag.RowsAffected(), err
}

// RecordStripeEvent returns false when the event was already applied.
func RecordStripeEvent(ctx context.Context, db DBTX, id, typ string) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO stripe_events_processed (event_id, type) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, typ)
	return tag.RowsAffected() == 1, err
}

const entitlementColumns = `e.id, e.user_id, e.product_key, bp.name, e.subject_type, e.subject_id, e.starts_at, e.ends_at,
	e.source, e.revoked_at, (` + activeEntitlementSQL + `), e.grace_until`

// activeEntitlementSQL is true for a right in force: not revoked, started, and
// before its end or still inside a failed-payment grace period. It expects the
// entitlements table aliased as e.
const activeEntitlementSQL = `e.revoked_at IS NULL AND e.starts_at <= now() AND (e.ends_at IS NULL OR GREATEST(e.ends_at, e.grace_until) > now())`

// grantsSQL is true when entitlement e confers the right named by the
// placeholder: its own product key, or a catalog entry whose metadata.grants
// names it (so a monthly and an annual plan confer the same membership).
func grantsSQL(param string) string {
	return `(e.product_key = ` + param + ` OR e.product_key IN (SELECT key FROM billing_products WHERE metadata->>'grants' = ` + param + `))`
}

func scanEntitlement(row billingRow) (models.Entitlement, error) {
	var e models.Entitlement
	err := row.Scan(&e.ID, &e.UserID, &e.ProductKey, &e.ProductName, &e.SubjectType, &e.SubjectID, &e.StartsAt, &e.EndsAt,
		&e.Source, &e.RevokedAt, &e.Active, &e.GraceUntil)
	return e, translate(err)
}

// HasEntitlement reports whether the user holds an active entitlement.
func HasEntitlement(ctx context.Context, db DBTX, userID uuid.UUID, key, subjectType string, subjectID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM entitlements e
			WHERE e.user_id = $1 AND `+grantsSQL("$2")+` AND e.subject_type = $3 AND e.subject_id = $4
			AND `+activeEntitlementSQL+`)`,
		userID, key, subjectType, subjectID).Scan(&ok)
	return ok, err
}

// ListEntitlements returns a user's entitlements, active first.
func ListEntitlements(ctx context.Context, db DBTX, userID uuid.UUID, activeOnly bool) ([]models.Entitlement, error) {
	rows, err := db.Query(ctx, `SELECT `+entitlementColumns+`
		FROM entitlements e JOIN billing_products bp ON bp.key = e.product_key
		WHERE e.user_id = $1 AND (NOT $2 OR (`+activeEntitlementSQL+`))
		ORDER BY 11 DESC, e.created_at DESC LIMIT 200`, userID, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Entitlement{}
	for rows.Next() {
		e, err := scanEntitlement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// startsAtSQL stores an immediate start ($5) as the transaction's now(). The
// caller reads the app clock after the transaction began, so the raw value is
// later than now() and the new right would not count as active
// (activeEntitlementSQL) in the transaction that grants it. A minute of slack
// covers an app clock that runs ahead of the database; later starts are kept.
const startsAtSQL = `CASE WHEN $5::timestamptz <= clock_timestamp() + interval '1 minute'
	THEN LEAST($5::timestamptz, now()) ELSE $5::timestamptz END`

// InsertEntitlement grants a right. For a subscription, or a checkout payment,
// a repeat of the same stripe_ref returns the row already there.
func InsertEntitlement(ctx context.Context, db DBTX, e models.Entitlement, stripeRef string) (uuid.UUID, error) {
	var id uuid.UUID
	var err error
	switch {
	case stripeRef != "" && e.Source == models.EntitlementSubscription:
		err = db.QueryRow(ctx, `
			INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source, stripe_ref)
			VALUES ($1, $2, $3, $4, `+startsAtSQL+`, $6, $7, $8)
			ON CONFLICT (stripe_ref) WHERE source = 'subscription' AND stripe_ref <> ''
			DO UPDATE SET ends_at = EXCLUDED.ends_at, grace_until = NULL RETURNING id`,
			e.UserID, e.ProductKey, e.SubjectType, e.SubjectID, e.StartsAt, e.EndsAt, e.Source, stripeRef).Scan(&id)
	case stripeRef != "" && e.Source == models.EntitlementCheckout:
		err = db.QueryRow(ctx, `
			INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source, stripe_ref)
			VALUES ($1, $2, $3, $4, `+startsAtSQL+`, $6, $7, $8)
			ON CONFLICT (stripe_ref, product_key) WHERE source = 'checkout' AND stripe_ref <> ''
			DO UPDATE SET stripe_ref = entitlements.stripe_ref RETURNING id`,
			e.UserID, e.ProductKey, e.SubjectType, e.SubjectID, e.StartsAt, e.EndsAt, e.Source, stripeRef).Scan(&id)
	default:
		err = db.QueryRow(ctx, `
			INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source, stripe_ref)
			VALUES ($1, $2, $3, $4, `+startsAtSQL+`, $6, $7, $8) RETURNING id`,
			e.UserID, e.ProductKey, e.SubjectType, e.SubjectID, e.StartsAt, e.EndsAt, e.Source, stripeRef).Scan(&id)
	}
	return id, err
}

// SubscriptionEntitlement finds the entitlement a Stripe subscription feeds.
func SubscriptionEntitlement(ctx context.Context, db DBTX, subscriptionID string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM entitlements WHERE source = 'subscription' AND stripe_ref = $1 FOR UPDATE`, subscriptionID).Scan(&id)
	return id, translate(err)
}

// SetEntitlementEnd moves the end of an entitlement that has not been revoked.
// One suspended by a dispute moves too, for when the dispute is won.
func SetEntitlementEnd(ctx context.Context, db DBTX, id uuid.UUID, endsAt time.Time) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET ends_at = $2, grace_until = NULL
		WHERE id = $1 AND (revoked_at IS NULL OR dispute_id <> '')`, id, endsAt)
	return err
}

// RevokeEntitlement ends an entitlement now. It reports false when it was
// already revoked. One only suspended by a dispute is revoked for good.
func RevokeEntitlement(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE entitlements SET revoked_at = COALESCE(revoked_at, now()), dispute_id = ''
		WHERE id = $1 AND (revoked_at IS NULL OR dispute_id <> '')`, id)
	return tag.RowsAffected() == 1, err
}

// EntitlementExists reports whether an entitlement id is real.
func EntitlementExists(ctx context.Context, db DBTX, id uuid.UUID) (uuid.UUID, error) {
	var owner uuid.UUID
	err := db.QueryRow(ctx, `SELECT user_id FROM entitlements WHERE id = $1`, id).Scan(&owner)
	return owner, translate(err)
}

// InsertRenewalPurchase records a later subscription invoice. A replay is ignored.
func InsertRenewalPurchase(ctx context.Context, db DBTX, e models.Entitlement, invoiceID string, amountCents int64, currency, paymentIntent string) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO billing_purchases (user_id, product_key, subject_type, subject_id, status, amount_cents, currency,
			stripe_invoice_id, stripe_payment_intent, entitlement_id, paid_at)
		VALUES ($1, $2, $3, $4, 'paid', $5, $6, $7, $8, $9, now()) ON CONFLICT (stripe_invoice_id) DO NOTHING`,
		e.UserID, e.ProductKey, e.SubjectType, e.SubjectID, amountCents, currency, invoiceID, paymentIntent, e.ID)
	return tag.RowsAffected() == 1, err
}

// LinkFirstInvoice attaches the first invoice's payment to the purchase made by Checkout,
// so a refund of that payment finds it.
func LinkFirstInvoice(ctx context.Context, db DBTX, entitlementID uuid.UUID, invoiceID, paymentIntent string) error {
	_, err := db.Exec(ctx, `
		UPDATE billing_purchases SET stripe_invoice_id = $2, stripe_payment_intent = $3
		WHERE entitlement_id = $1 AND stripe_invoice_id IS NULL AND stripe_checkout_session_id IS NOT NULL`,
		entitlementID, invoiceID, paymentIntent)
	return err
}

// GetEntitlement loads one entitlement.
func GetEntitlement(ctx context.Context, db DBTX, id uuid.UUID) (models.Entitlement, error) {
	return scanEntitlement(db.QueryRow(ctx, `SELECT `+entitlementColumns+`
		FROM entitlements e JOIN billing_products bp ON bp.key = e.product_key WHERE e.id = $1`, id))
}

// SubscriptionsToCancel lists the Stripe subscriptions that nobody should be
// charged for any more: a deleted account's, and one ended by a lost dispute.
func SubscriptionsToCancel(ctx context.Context, db DBTX) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT e.stripe_ref FROM entitlements e JOIN users u ON u.id = e.user_id
		WHERE e.source = 'subscription' AND e.stripe_ref <> ''
		  AND (e.cancel_subscription OR (u.deleted_at IS NOT NULL AND (e.revoked_at IS NULL OR e.dispute_id <> '')))
		ORDER BY e.created_at LIMIT 100`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// RevokeSubscriptionEntitlements ends what a subscription paid for.
func RevokeSubscriptionEntitlements(ctx context.Context, db DBTX, subscriptionID string) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET revoked_at = COALESCE(revoked_at, now()), dispute_id = '', cancel_subscription = false
		WHERE source = 'subscription' AND stripe_ref = $1`, subscriptionID)
	return err
}
