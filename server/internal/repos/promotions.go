package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// effectivePlanSQL is the plan a listing (aliased l) actually has: the stored
// one while the entitlement behind it stands, otherwise basic.
const effectivePlanSQL = `(CASE WHEN l.plan <> 'basic' AND EXISTS (SELECT 1 FROM entitlements pe
	WHERE pe.id = l.plan_entitlement_id AND pe.revoked_at IS NULL) THEN l.plan ELSE 'basic' END)`

// planRankSQL matches models.PlanRank.
const planRankSQL = `(CASE ` + effectivePlanSQL + ` WHEN 'premium' THEN 2 WHEN 'plus' THEN 1 ELSE 0 END)`

// featuredEntitlementSQL is true when entitlement e buys a featured placement.
var featuredEntitlementSQL = `(e.subject_type = 'listing' AND (e.product_key IN ('` + models.Featured7Days + `', '` +
	models.Featured30Days + `') OR ` + grantsSQL(`'`+models.FeaturedGrant+`'`) + `))`

func scanIDs(rows pgx.Rows) ([]uuid.UUID, error) {
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// FeaturedListingIDs returns every public, published listing with a placement
// in force, in a stable order. With no category (the homepage) it also holds
// premium listings inside their homepage days. An admin's promotion counts on
// every strip.
func FeaturedListingIDs(ctx context.Context, db DBTX, category string) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.status = 'published' AND `+listingPublicSQL+` AND ($1 = '' OR p.category = $1)
		AND (EXISTS (SELECT 1 FROM entitlements e WHERE e.user_id = p.owner_id AND e.subject_id = p.id
		             AND `+featuredEntitlementSQL+` AND `+activeEntitlementSQL+`)
		     OR ($1 = '' AND l.homepage_until > now() AND `+effectivePlanSQL+` <> 'basic')
		     OR `+activeListingPromotionSQL+`)
		ORDER BY l.id`, category)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

// FeaturedWindow returns when the product's last bought placement ends, and
// when its first one still to start begins. Both are nil without one.
func FeaturedWindow(ctx context.Context, db DBTX, productID uuid.UUID) (from, until *time.Time, err error) {
	err = db.QueryRow(ctx, `
		SELECT CASE WHEN min(e.starts_at) > now() THEN min(e.starts_at) END, max(e.ends_at)
		FROM entitlements e JOIN products p ON p.id = e.subject_id AND p.owner_id = e.user_id
		WHERE e.subject_id = $1 AND `+featuredEntitlementSQL+` AND e.revoked_at IS NULL
		  AND (e.ends_at IS NULL OR e.ends_at > now())`, productID).Scan(&from, &until)
	return from, until, err
}

// FeaturedStart is when a new placement for the product should begin: after any
// already bought, and not before the live listing is public.
func FeaturedStart(ctx context.Context, db DBTX, productID uuid.UUID, now time.Time) (time.Time, error) {
	var start time.Time
	err := db.QueryRow(ctx, `
		SELECT GREATEST($2::timestamptz,
			(SELECT max(e.ends_at) FROM entitlements e WHERE e.subject_id = $1 AND `+featuredEntitlementSQL+` AND e.revoked_at IS NULL),
			(SELECT max(COALESCE(l.public_at, l.published_at)) FROM listings l WHERE l.product_id = $1 AND l.status = 'published'))`,
		productID, now).Scan(&start)
	return start, err
}

// EndingFeature is a product whose featured placement runs out soon.
type EndingFeature struct {
	ProductID, SellerID, ListingID, EntitlementID uuid.UUID
	ProductName                                   string
	EndsAt                                        time.Time
}

// FeaturesEnding returns live listings whose last placement ends within the window.
func FeaturesEnding(ctx context.Context, db DBTX, within time.Duration) ([]EndingFeature, error) {
	rows, err := db.Query(ctx, `
		SELECT p.id, p.owner_id, l.id, last.id, p.name, last.ends_at
		FROM (SELECT DISTINCT ON (e.subject_id) e.id, e.user_id, e.subject_id, e.ends_at FROM entitlements e
		      WHERE `+featuredEntitlementSQL+` AND e.revoked_at IS NULL
		      ORDER BY e.subject_id, e.ends_at DESC NULLS FIRST) last
		JOIN products p ON p.id = last.subject_id AND p.owner_id = last.user_id
		JOIN listings l ON l.product_id = p.id AND l.status IN ('published', 'under_offer')
		WHERE last.ends_at > now() AND last.ends_at <= now() + make_interval(secs => $1)`, within.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EndingFeature
	for rows.Next() {
		var f EndingFeature
		if err := rows.Scan(&f.ProductID, &f.SellerID, &f.ListingID, &f.EntitlementID, &f.ProductName, &f.EndsAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListingPlanState is a listing's plan columns.
type ListingPlanState struct {
	Plan          string // effective
	RequestedPlan string
	HomepageUntil *time.Time
}

// GetListingPlan reads a listing's plan.
func GetListingPlan(ctx context.Context, db DBTX, listingID uuid.UUID) (ListingPlanState, error) {
	var s ListingPlanState
	err := db.QueryRow(ctx, `SELECT `+effectivePlanSQL+`, l.requested_plan, l.homepage_until FROM listings l WHERE l.id = $1`, listingID).
		Scan(&s.Plan, &s.RequestedPlan, &s.HomepageUntil)
	return s, translate(err)
}

// UnusedPlanEntitlement finds an entitlement for the plan's catalog key that
// has not already paid for another listing.
func UnusedPlanEntitlement(ctx context.Context, db DBTX, userID, productID uuid.UUID, key string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT e.id FROM entitlements e
		WHERE e.user_id = $1 AND e.subject_type = 'listing' AND e.subject_id = $2 AND `+grantsSQL("$3")+`
		  AND `+activeEntitlementSQL+`
		  AND NOT EXISTS (SELECT 1 FROM listings x WHERE x.plan_entitlement_id = e.id)
		ORDER BY e.created_at LIMIT 1`, userID, productID, key).Scan(&id)
	return id, translate(err)
}

// SetListingPlan applies a paid plan. A listing already live and public starts
// its homepage days now; a draft starts them when it is published.
func SetListingPlan(ctx context.Context, db DBTX, listingID uuid.UUID, plan string, entitlementID uuid.UUID, feeBps *int, homepageDays int) error {
	_, err := db.Exec(ctx, `
		UPDATE listings SET plan = $2, plan_entitlement_id = $3, plan_fee_bps = $4, plan_homepage_days = $5,
			requested_plan = '', plan_refund_due_at = NULL, updated_at = now(),
			homepage_until = CASE WHEN $5::int > 0 AND status IN ('published', 'under_offer')
				THEN GREATEST(now(), COALESCE(public_at, published_at)) + make_interval(days => $5::int) END
		WHERE id = $1`, listingID, plan, entitlementID, feeBps, homepageDays)
	return err
}

// SetRequestedPlan records the plan a draft is being paid for.
func SetRequestedPlan(ctx context.Context, db DBTX, listingID uuid.UUID, plan string) error {
	_, err := db.Exec(ctx, `UPDATE listings SET requested_plan = $2, updated_at = now() WHERE id = $1`, listingID, plan)
	return err
}

// MarkPlanRefundDue flags a paid plan for refund. It reports false when the
// listing has no plan that was paid for.
func MarkPlanRefundDue(ctx context.Context, db DBTX, listingID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE listings SET plan_refund_due_at = now() WHERE id = $1 AND EXISTS (
			SELECT 1 FROM billing_purchases bp WHERE bp.entitlement_id = listings.plan_entitlement_id AND bp.status = 'paid')`, listingID)
	return tag.RowsAffected() == 1, err
}

// RefundsDue lists plan payments flagged for refund and not yet refunded.
func RefundsDue(ctx context.Context, db DBTX) ([]models.RefundDue, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, p.name, l.plan, bp.amount_cents, bp.currency, bp.stripe_payment_intent, l.plan_refund_due_at
		FROM listings l JOIN products p ON p.id = l.product_id
		JOIN billing_purchases bp ON bp.entitlement_id = l.plan_entitlement_id AND bp.status = 'paid'
		WHERE l.plan_refund_due_at IS NOT NULL ORDER BY l.plan_refund_due_at LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.RefundDue{}
	for rows.Next() {
		var r models.RefundDue
		if err := rows.Scan(&r.ListingID, &r.ListingName, &r.Plan, &r.AmountCents, &r.Currency, &r.PaymentIntent, &r.DueSince); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RevenueByProduct totals what each catalog entry has earned, per currency.
func RevenueByProduct(ctx context.Context, db DBTX) ([]models.ProductRevenue, error) {
	rows, err := db.Query(ctx, `
		WITH paid AS (
			SELECT product_key, currency, count(*)::int AS payments,
				COALESCE(sum(amount_cents), 0)::bigint AS gross,
				COALESCE(sum(amount_cents) FILTER (WHERE status = 'refunded'), 0)::bigint AS refunded,
				COALESCE(sum(amount_cents) FILTER (WHERE status = 'paid' AND paid_at > now() - interval '30 days'), 0)::bigint AS recent
			FROM billing_purchases WHERE status IN ('paid', 'refunded') GROUP BY product_key, currency
		), grants AS (
			SELECT e.product_key, count(*)::int AS n FROM entitlements e
			WHERE e.source = 'admin' AND `+activeEntitlementSQL+` GROUP BY e.product_key
		)
		SELECT bp.key, bp.name, COALESCE(paid.currency, bp.currency), COALESCE(paid.payments, 0), COALESCE(paid.gross, 0),
			COALESCE(paid.refunded, 0), COALESCE(paid.gross - paid.refunded, 0), COALESCE(paid.recent, 0), COALESCE(grants.n, 0)
		FROM billing_products bp
		LEFT JOIN paid ON paid.product_key = bp.key
		LEFT JOIN grants ON grants.product_key = bp.key
		ORDER BY 7 DESC, bp.key, 3`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ProductRevenue{}
	for rows.Next() {
		var r models.ProductRevenue
		if err := rows.Scan(&r.ProductKey, &r.ProductName, &r.Currency, &r.Payments, &r.GrossCents, &r.RefundedCents,
			&r.NetCents, &r.Last30DaysCents, &r.ActiveGrants); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// InsertStaffTask opens a task once per kind and listing.
func InsertStaffTask(ctx context.Context, db DBTX, kind string, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, listing_id) VALUES ($1, $2)
		ON CONFLICT (kind, listing_id) WHERE boost_id IS NULL DO NOTHING`, kind, listingID)
	return err
}

// UpsertBoostTask opens a boost follow-up, or rewrites the open one of the
// same kind (a refund whose amount changed).
func UpsertBoostTask(ctx context.Context, db DBTX, kind string, boostID, listingID uuid.UUID, detail string) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, listing_id, boost_id, detail) VALUES ($1, $2, $3, left($4, 500))
		ON CONFLICT (kind, boost_id) WHERE boost_id IS NOT NULL AND status = 'open'
		DO UPDATE SET detail = EXCLUDED.detail`, kind, listingID, boostID, detail)
	return err
}

// InsertUserTask opens a task about a person with no listing: a boost paid
// for a product deleted before the payment arrived.
func InsertUserTask(ctx context.Context, db DBTX, kind string, userID uuid.UUID, detail string) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, user_id, detail) VALUES ($1, $2, left($3, 500))`, kind, userID, detail)
	return err
}

// InsertUserTaskOnce is InsertUserTask, unless a task with the same text was
// opened before, whether or not staff have closed it.
func InsertUserTaskOnce(ctx context.Context, db DBTX, kind string, userID uuid.UUID, detail string) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, user_id, detail) SELECT $1, $2, left($3, 500)
		WHERE NOT EXISTS (SELECT 1 FROM staff_tasks WHERE kind = $1 AND user_id = $2 AND detail = left($3, 500))`, kind, userID, detail)
	return err
}

// InsertBoostTask opens a boost follow-up, unless one of the same kind is
// still open for that boost.
func InsertBoostTask(ctx context.Context, db DBTX, kind string, boostID, listingID uuid.UUID, detail string) error {
	_, err := db.Exec(ctx, `INSERT INTO staff_tasks (kind, listing_id, boost_id, detail) VALUES ($1, $2, $3, left($4, 500))
		ON CONFLICT (kind, boost_id) WHERE boost_id IS NOT NULL AND status = 'open' DO NOTHING`, kind, listingID, boostID, detail)
	return err
}

// CloseBoostTasks marks a boost's open tasks of the given kinds done (they no
// longer apply, e.g. a pause that a resume overtook).
func CloseBoostTasks(ctx context.Context, db DBTX, boostID uuid.UUID, kinds []string, note string) error {
	_, err := db.Exec(ctx, `UPDATE staff_tasks SET status = 'done', note = $3, completed_at = now()
		WHERE boost_id = $1 AND kind = ANY($2) AND status = 'open'`, boostID, kinds, note)
	return err
}

// StaffTasks lists open tasks first (oldest first), then recently finished ones.
func StaffTasks(ctx context.Context, db DBTX) ([]models.StaffTask, error) {
	return staffTasks(ctx, db, nil)
}

// BoostStaffTasks lists one boost's tasks.
func BoostStaffTasks(ctx context.Context, db DBTX, boostID uuid.UUID) ([]models.StaffTask, error) {
	return staffTasks(ctx, db, &boostID)
}

func staffTasks(ctx context.Context, db DBTX, boostID *uuid.UUID) ([]models.StaffTask, error) {
	rows, err := db.Query(ctx, `
		SELECT t.id, t.kind, t.boost_id, t.detail, t.listing_id, COALESCE(p.name, ''), u.id, u.display_name, u.email,
		       t.status, t.note, t.created_at, t.completed_at
		FROM staff_tasks t LEFT JOIN listings l ON l.id = t.listing_id LEFT JOIN products p ON p.id = l.product_id
		JOIN users u ON u.id = COALESCE(p.owner_id, t.user_id)
		WHERE ($1::uuid IS NULL OR t.boost_id = $1)
		ORDER BY (t.status = 'open') DESC, t.completed_at DESC NULLS FIRST, t.created_at LIMIT 200`, boostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.StaffTask{}
	for rows.Next() {
		var t models.StaffTask
		if err := rows.Scan(&t.ID, &t.Kind, &t.BoostID, &t.Detail, &t.ListingID, &t.ListingName, &t.SellerID, &t.SellerName, &t.SellerEmail,
			&t.Status, &t.Note, &t.CreatedAt, &t.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CompleteStaffTask closes an open task.
func CompleteStaffTask(ctx context.Context, db DBTX, id, staffID uuid.UUID, note string) error {
	tag, err := db.Exec(ctx, `UPDATE staff_tasks SET status = 'done', note = $3, completed_at = now(), completed_by = $2
		WHERE id = $1 AND status = 'open'`, id, staffID, note)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
