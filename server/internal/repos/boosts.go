package repos

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// BoostRow is one boost_campaigns row (epic 32 phase B).
type BoostRow struct {
	ID                uuid.UUID
	EntitlementID     uuid.UUID
	ProductID         uuid.UUID
	ListingID         uuid.UUID
	UserID            uuid.UUID
	PackageKey        string
	PriceCents        int64
	MediaBudgetCents  int64
	Currency          string
	DurationDays      int
	MinReach          int64
	Status            string
	PauseReason       string
	PausedAt          *time.Time
	Creative          models.BoostCreative
	ReviewNote        string
	SellerApprovedAt  *time.Time
	StaffApprovedAt   *time.Time
	StaffApprovedBy   *uuid.UUID
	StartsAt          *time.Time
	EndsAt            *time.Time
	PausedSeconds     int64
	EndedAt           *time.Time
	EndReason         string
	ResultsDueAt      *time.Time
	ResultsSentAt     *time.Time
	Fulfilment        string
	External          map[string]any
	SpendCents        int64
	Impressions       int64
	Reach             int64
	Clicks            int64
	LastSyncedAt      *time.Time
	MaskCheckedAt     *time.Time
	RefundFlaggedAt   *time.Time
	RefundReason      string
	RefundCents       int64
	RefundIssuedAt    *time.Time
	RefundIssuedCents int64
	BoostAgain        string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	// Phase C (migration 088): the launcher and syncer's schedule. Only the
	// metaads repo functions write them; SaveBoost leaves them alone.
	MetaLeaseUntil *time.Time
	MetaNextAt     *time.Time
	MetaAttempts   int
	MetaError      string
	MetaGaveUpAt   *time.Time
	StatsFrozenAt  *time.Time
}

const boostColumns = `b.id, b.entitlement_id, b.product_id, b.listing_id, b.user_id, b.package_key, b.price_cents,
	b.media_budget_cents, b.currency, b.duration_days, b.min_reach, b.status, COALESCE(b.pause_reason, ''), b.paused_at,
	b.creative, b.review_note, b.seller_approved_at, b.staff_approved_at, b.staff_approved_by, b.starts_at, b.ends_at,
	b.paused_seconds, b.ended_at, b.end_reason, b.results_due_at, b.results_sent_at, b.fulfilment, b.external,
	b.spend_cents, b.impressions, b.reach, b.clicks, b.last_synced_at, b.mask_checked_at, b.refund_flagged_at,
	COALESCE(b.refund_reason, ''), b.refund_cents, b.refund_issued_at, b.refund_issued_cents, COALESCE(b.boost_again, ''),
	b.created_at, b.updated_at, b.meta_lease_until, b.meta_next_at, b.meta_attempts, b.meta_error, b.meta_gave_up_at,
	b.stats_frozen_at`

func scanBoost(row pgx.Row) (BoostRow, error) {
	var b BoostRow
	var creative, external []byte
	err := row.Scan(&b.ID, &b.EntitlementID, &b.ProductID, &b.ListingID, &b.UserID, &b.PackageKey, &b.PriceCents,
		&b.MediaBudgetCents, &b.Currency, &b.DurationDays, &b.MinReach, &b.Status, &b.PauseReason, &b.PausedAt,
		&creative, &b.ReviewNote, &b.SellerApprovedAt, &b.StaffApprovedAt, &b.StaffApprovedBy, &b.StartsAt, &b.EndsAt,
		&b.PausedSeconds, &b.EndedAt, &b.EndReason, &b.ResultsDueAt, &b.ResultsSentAt, &b.Fulfilment, &external,
		&b.SpendCents, &b.Impressions, &b.Reach, &b.Clicks, &b.LastSyncedAt, &b.MaskCheckedAt, &b.RefundFlaggedAt,
		&b.RefundReason, &b.RefundCents, &b.RefundIssuedAt, &b.RefundIssuedCents, &b.BoostAgain,
		&b.CreatedAt, &b.UpdatedAt, &b.MetaLeaseUntil, &b.MetaNextAt, &b.MetaAttempts, &b.MetaError, &b.MetaGaveUpAt,
		&b.StatsFrozenAt)
	if err != nil {
		return b, translate(err)
	}
	if err := json.Unmarshal(creative, &b.Creative); err != nil {
		return b, err
	}
	if b.Creative.Images == nil {
		b.Creative.Images = map[string]string{}
	}
	if b.Creative.Shown == nil {
		b.Creative.Shown = []string{}
	}
	if err := json.Unmarshal(external, &b.External); err != nil {
		return b, err
	}
	if b.External == nil {
		b.External = map[string]any{}
	}
	return b, nil
}

func scanBoosts(rows pgx.Rows, err error) ([]BoostRow, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BoostRow{}
	for rows.Next() {
		b, err := scanBoost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// InsertBoost creates a boost. ErrConflict when the entitlement already made
// one or the listing already has an active boost.
func InsertBoost(ctx context.Context, db DBTX, b BoostRow) (uuid.UUID, error) {
	creative, err := json.Marshal(b.Creative)
	if err != nil {
		return uuid.Nil, err
	}
	var reason *string
	if b.RefundReason != "" {
		reason = &b.RefundReason
	}
	var id uuid.UUID
	err = db.QueryRow(ctx, `INSERT INTO boost_campaigns (id, entitlement_id, product_id, listing_id, user_id, package_key,
		price_cents, media_budget_cents, currency, duration_days, min_reach, status, creative, refund_flagged_at,
		refund_reason, refund_cents, ended_at, end_reason, review_note)
		VALUES (COALESCE($1, gen_random_uuid()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id`,
		nilUUID(b.ID), b.EntitlementID, b.ProductID, b.ListingID, b.UserID, b.PackageKey, b.PriceCents, b.MediaBudgetCents,
		b.Currency, b.DurationDays, b.MinReach, b.Status, creative, b.RefundFlaggedAt, reason, b.RefundCents,
		b.EndedAt, b.EndReason, b.ReviewNote).Scan(&id)
	return id, translate(err)
}

// SaveBoost writes every column the service changes. The caller holds the row lock.
func SaveBoost(ctx context.Context, db DBTX, b BoostRow) error {
	creative, err := json.Marshal(b.Creative)
	if err != nil {
		return err
	}
	external, err := json.Marshal(b.External)
	if err != nil {
		return err
	}
	str := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	_, err = db.Exec(ctx, `UPDATE boost_campaigns SET status = $2, pause_reason = $3, paused_at = $4, creative = $5,
		review_note = $6, seller_approved_at = $7, staff_approved_at = $8, staff_approved_by = $9, starts_at = $10,
		ends_at = $11, paused_seconds = $12, ended_at = $13, end_reason = $14, results_due_at = $15, results_sent_at = $16,
		fulfilment = $17, external = $18, mask_checked_at = $19, refund_flagged_at = $20, refund_reason = $21,
		refund_cents = $22, boost_again = $23, boost_again_at = CASE WHEN $23::text IS NOT NULL AND boost_again IS DISTINCT FROM $23 THEN now() ELSE boost_again_at END,
		updated_at = now()
		WHERE id = $1`,
		b.ID, b.Status, str(b.PauseReason), b.PausedAt, creative, b.ReviewNote, b.SellerApprovedAt, b.StaffApprovedAt,
		b.StaffApprovedBy, b.StartsAt, b.EndsAt, b.PausedSeconds, b.EndedAt, b.EndReason, b.ResultsDueAt, b.ResultsSentAt,
		b.Fulfilment, external, b.MaskCheckedAt, b.RefundFlaggedAt, str(b.RefundReason), b.RefundCents, str(b.BoostAgain))
	return err
}

// LockBoost reads a boost for update.
func LockBoost(ctx context.Context, tx DBTX, id uuid.UUID) (BoostRow, error) {
	return scanBoost(tx.QueryRow(ctx, `SELECT `+boostColumns+` FROM boost_campaigns b WHERE b.id = $1 FOR UPDATE`, id))
}

// GetBoost reads a boost.
func GetBoost(ctx context.Context, db DBTX, id uuid.UUID) (BoostRow, error) {
	return scanBoost(db.QueryRow(ctx, `SELECT `+boostColumns+` FROM boost_campaigns b WHERE b.id = $1`, id))
}

// BoostsForProduct lists a product's boosts, newest first.
func BoostsForProduct(ctx context.Context, db DBTX, productID uuid.UUID) ([]BoostRow, error) {
	return scanBoosts(db.Query(ctx, `SELECT `+boostColumns+` FROM boost_campaigns b WHERE b.product_id = $1
		ORDER BY b.created_at DESC, b.id LIMIT 50`, productID))
}

// ActiveBoostIDs returns the listing's boosts in the given statuses, locked.
func ActiveBoostIDs(ctx context.Context, tx DBTX, listingID uuid.UUID, statuses []string) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM boost_campaigns WHERE listing_id = $1 AND status = ANY($2)
		ORDER BY created_at FOR UPDATE`, listingID, statuses)
	if err != nil {
		return nil, err
	}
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

// HasActiveBoost reports whether a listing's boost slot is taken.
func HasActiveBoost(ctx context.Context, db DBTX, listingID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM boost_campaigns WHERE listing_id = $1 AND status = ANY($2))`,
		listingID, models.BoostActiveStatuses).Scan(&ok)
	return ok, err
}

// ProductHasBoosts reports whether any boost (a money record) refers to the product.
func ProductHasBoosts(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM boost_campaigns WHERE product_id = $1)`, productID).Scan(&ok)
	return ok, err
}

// BoostListingState is what eligibility needs about a listing.
type BoostListingState struct {
	ListingID uuid.UUID
	Status    string
	Public    bool
	Name      string // the real product name (staff and the owner only)
}

// ListingForBoost reads the product's current listing and whether it is public.
func ListingForBoost(ctx context.Context, db DBTX, productID uuid.UUID) (BoostListingState, error) {
	var s BoostListingState
	err := db.QueryRow(ctx, `SELECT l.id, l.status, COALESCE(`+listingPublicSQL+`, false), p.name
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.product_id = $1 AND l.status <> 'withdrawn'
		ORDER BY l.created_at DESC LIMIT 1`, productID).Scan(&s.ListingID, &s.Status, &s.Public, &s.Name)
	return s, translate(err)
}

// ListingBoostState reads one listing's status and whether it is public.
func ListingBoostState(ctx context.Context, db DBTX, listingID uuid.UUID) (BoostListingState, error) {
	var s BoostListingState
	err := db.QueryRow(ctx, `SELECT l.id, l.status, COALESCE(`+listingPublicSQL+`, false), p.name
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID).
		Scan(&s.ListingID, &s.Status, &s.Public, &s.Name)
	return s, translate(err)
}

// LockListingForBoost reads a listing's state and holds it FOR SHARE until
// the transaction ends, so its status can't change while a boost is moved to
// running or scheduled. Take it before the boost row (the lifecycle hooks
// change the listing, then lock its boosts).
func LockListingForBoost(ctx context.Context, tx DBTX, listingID uuid.UUID) (BoostListingState, error) {
	var s BoostListingState
	err := tx.QueryRow(ctx, `SELECT l.id, l.status, COALESCE(`+listingPublicSQL+`, false), p.name
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1 FOR SHARE OF l`, listingID).
		Scan(&s.ListingID, &s.Status, &s.Public, &s.Name)
	return s, translate(err)
}

// BoostListingID is the listing a boost belongs to (it never changes).
func BoostListingID(ctx context.Context, db DBTX, id uuid.UUID) (uuid.UUID, error) {
	var l uuid.UUID
	err := db.QueryRow(ctx, `SELECT listing_id FROM boost_campaigns WHERE id = $1`, id).Scan(&l)
	return l, translate(err)
}

// ActiveBoostForEntitlement returns the active boost an entitlement made, locked.
func ActiveBoostForEntitlement(ctx context.Context, tx DBTX, entitlementID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM boost_campaigns WHERE entitlement_id = $1 AND status = ANY($2) FOR UPDATE`,
		entitlementID, models.BoostActiveStatuses).Scan(&id)
	return id, translate(err)
}

// UpsertBoostDay stores one day's delivery and recomputes the boost's totals.
// Impressions, clicks and spend add up across days; reach doesn't (one person
// can be reached on several days), so the total reach is lifetimeReach when
// staff give Ads Manager's lifetime figure, else the larger of the stored total
// and the best single day.
func UpsertBoostDay(ctx context.Context, db DBTX, boostID uuid.UUID, d models.BoostDay, lifetimeReach *int64) error {
	if _, err := db.Exec(ctx, `INSERT INTO boost_daily_stats (boost_id, day, impressions, reach, clicks, spend_cents, source)
		VALUES ($1, $2::date, $3, $4, $5, $6, $7)
		ON CONFLICT (boost_id, day) DO UPDATE SET impressions = EXCLUDED.impressions, reach = EXCLUDED.reach,
		  clicks = EXCLUDED.clicks, spend_cents = EXCLUDED.spend_cents, source = EXCLUDED.source, updated_at = now()`,
		boostID, d.Day, d.Impressions, d.Reach, d.Clicks, d.SpendCents, d.Source); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE boost_campaigns b SET
		impressions = s.impressions, clicks = s.clicks, spend_cents = s.spend,
		reach = COALESCE($2, GREATEST(b.reach, s.max_reach)),
		last_synced_at = now(), updated_at = now()
		FROM (SELECT COALESCE(sum(impressions), 0)::bigint AS impressions, COALESCE(sum(clicks), 0)::bigint AS clicks,
		             COALESCE(sum(spend_cents), 0)::bigint AS spend, COALESCE(max(reach), 0)::bigint AS max_reach
		      FROM boost_daily_stats WHERE boost_id = $1) s
		WHERE b.id = $1`, boostID, lifetimeReach)
	return err
}

// BoostDays lists a boost's daily delivery, oldest first.
func BoostDays(ctx context.Context, db DBTX, boostID uuid.UUID) ([]models.BoostDay, error) {
	rows, err := db.Query(ctx, `SELECT to_char(day, 'YYYY-MM-DD'), impressions, reach, clicks, spend_cents, source
		FROM boost_daily_stats WHERE boost_id = $1 ORDER BY day`, boostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BoostDay{}
	for rows.Next() {
		var d models.BoostDay
		if err := rows.Scan(&d.Day, &d.Impressions, &d.Reach, &d.Clicks, &d.SpendCents, &d.Source); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// BoostWindowCounts counts what happened on a listing between from and to
// (to nil: now): paid views (by UTC day), NDA requests, new conversations,
// new watches and buyer-started negotiations.
func BoostWindowCounts(ctx context.Context, db DBTX, listingID uuid.UUID, from time.Time, to *time.Time) (models.BoostWindowCounts, error) {
	var c models.BoostWindowCounts
	// Both bounds are taken on the database's clock, the one created_at uses:
	// an open window ends at now(), never at the API host's time.
	err := db.QueryRow(ctx, `
		WITH w AS (SELECT $2::timestamptz AS f, LEAST(COALESCE($3::timestamptz, now()), now()) AS t)
		SELECT
		  (SELECT COALESCE(sum(v), 0)::int FROM (
		      SELECT sum(views) AS v FROM listing_views
		      WHERE listing_id = $1 AND source = 'paid'
		        AND day BETWEEN ((SELECT f FROM w) AT TIME ZONE 'UTC')::date AND ((SELECT t FROM w) AT TIME ZONE 'UTC')::date
		      UNION ALL
		      SELECT sum((d.by_source->>'paid')::int) FROM listing_view_daily d
		      WHERE d.listing_id = $1
		        AND d.day BETWEEN ((SELECT f FROM w) AT TIME ZONE 'UTC')::date AND ((SELECT t FROM w) AT TIME ZONE 'UTC')::date
		        AND NOT EXISTS (SELECT 1 FROM listing_views v WHERE v.listing_id = d.listing_id AND v.day = d.day)) x),
		  (SELECT count(*)::int FROM nda_signatures, w WHERE listing_id = $1 AND signed_at BETWEEN w.f AND w.t),
		  (SELECT count(*)::int FROM conversations, w WHERE listing_id = $1 AND created_at BETWEEN w.f AND w.t),
		  (SELECT count(*)::int FROM watchlist, w WHERE listing_id = $1 AND created_at BETWEEN w.f AND w.t),
		  (SELECT count(DISTINCT thread_id)::int FROM offers, w WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at BETWEEN w.f AND w.t)`,
		listingID, from, to).Scan(&c.PaidViews, &c.NDARequests, &c.Messages, &c.Watches, &c.Offers)
	return c, err
}

// BoostRefundOutstandingSQL: a refund is flagged and more is due than Stripe
// reports refunded (refund_cents is the total due; a partial refund leaves
// the rest outstanding).
const BoostRefundOutstandingSQL = `(b.refund_flagged_at IS NOT NULL AND b.refund_cents > b.refund_issued_cents)`

// BoostTabSQL is the condition for each admin tab.
func boostTabSQL(tab string) (string, error) {
	switch tab {
	case models.BoostTabToReview:
		// A paused boost without staff's approval waits for a new ad (the NDA mask changed).
		return `(b.status IN ('pending_approval', 'changes_requested') OR (b.status = 'paused' AND b.staff_approved_at IS NULL))`, nil
	case models.BoostTabToLaunch:
		return `b.status IN ('approved', 'scheduled')`, nil
	case models.BoostTabRunning:
		return `(b.status = 'running' OR (b.status = 'paused' AND b.staff_approved_at IS NOT NULL))`, nil
	case models.BoostTabNeedsRefund:
		return BoostRefundOutstandingSQL, nil
	case models.BoostTabDone:
		return `b.status IN ('completed', 'cancelled', 'rejected', 'needs_refund')`, nil
	}
	return "", errors.New("unknown boost tab")
}

// AdminBoostRow is a boost with the names staff see.
type AdminBoostRow struct {
	BoostRow
	SellerName    string
	ListingName   string
	ListingStatus string
	PackageName   string
	StaffApprover string
}

const adminBoostSelect = `SELECT ` + boostColumns + `, u.display_name, p.name, l.status, COALESCE(bp.name, b.package_key),
	COALESCE(sa.display_name, '')
	FROM boost_campaigns b JOIN users u ON u.id = b.user_id JOIN products p ON p.id = b.product_id
	JOIN listings l ON l.id = b.listing_id LEFT JOIN billing_products bp ON bp.key = b.package_key
	LEFT JOIN users sa ON sa.id = b.staff_approved_by`

func scanAdminBoost(row pgx.Row) (AdminBoostRow, error) {
	var b AdminBoostRow
	var creative, external []byte
	err := row.Scan(&b.ID, &b.EntitlementID, &b.ProductID, &b.ListingID, &b.UserID, &b.PackageKey, &b.PriceCents,
		&b.MediaBudgetCents, &b.Currency, &b.DurationDays, &b.MinReach, &b.Status, &b.PauseReason, &b.PausedAt,
		&creative, &b.ReviewNote, &b.SellerApprovedAt, &b.StaffApprovedAt, &b.StaffApprovedBy, &b.StartsAt, &b.EndsAt,
		&b.PausedSeconds, &b.EndedAt, &b.EndReason, &b.ResultsDueAt, &b.ResultsSentAt, &b.Fulfilment, &external,
		&b.SpendCents, &b.Impressions, &b.Reach, &b.Clicks, &b.LastSyncedAt, &b.MaskCheckedAt, &b.RefundFlaggedAt,
		&b.RefundReason, &b.RefundCents, &b.RefundIssuedAt, &b.RefundIssuedCents, &b.BoostAgain,
		&b.CreatedAt, &b.UpdatedAt, &b.MetaLeaseUntil, &b.MetaNextAt, &b.MetaAttempts, &b.MetaError, &b.MetaGaveUpAt,
		&b.StatsFrozenAt, &b.SellerName, &b.ListingName, &b.ListingStatus, &b.PackageName, &b.StaffApprover)
	if err != nil {
		return b, translate(err)
	}
	if err := json.Unmarshal(creative, &b.Creative); err != nil {
		return b, err
	}
	if b.Creative.Images == nil {
		b.Creative.Images = map[string]string{}
	}
	if b.Creative.Shown == nil {
		b.Creative.Shown = []string{}
	}
	if err := json.Unmarshal(external, &b.External); err != nil {
		return b, err
	}
	if b.External == nil {
		b.External = map[string]any{}
	}
	return b, nil
}

// AdminBoosts lists one admin tab, oldest first while open, newest first when done.
func AdminBoosts(ctx context.Context, db DBTX, tab string, limit int) ([]AdminBoostRow, error) {
	cond, err := boostTabSQL(tab)
	if err != nil {
		return nil, err
	}
	order := `b.created_at`
	if tab == models.BoostTabDone {
		order = `COALESCE(b.ended_at, b.updated_at) DESC`
	}
	rows, err := db.Query(ctx, adminBoostSelect+` WHERE `+cond+` ORDER BY `+order+`, b.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminBoostRow{}
	for rows.Next() {
		b, err := scanAdminBoost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// AdminBoost reads one boost with its names.
func AdminBoost(ctx context.Context, db DBTX, id uuid.UUID) (AdminBoostRow, error) {
	return scanAdminBoost(db.QueryRow(ctx, adminBoostSelect+` WHERE b.id = $1`, id))
}

// BoostQueueCounts are the boosts waiting for staff: a review (seller's
// approval aside) and a refund to issue.
func BoostQueueCounts(ctx context.Context, db DBTX) (toReview, needsRefund int, err error) {
	refund, _ := boostTabSQL(models.BoostTabNeedsRefund)
	err = db.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE b.status IN ('pending_approval', 'paused') AND b.staff_approved_at IS NULL)::int,
		count(*) FILTER (WHERE `+refund+`)::int
		FROM boost_campaigns b`).Scan(&toReview, &needsRefund)
	return toReview, needsRefund, err
}

// BoostEvents lists a boost's audit trail, oldest first.
func BoostEvents(ctx context.Context, db DBTX, id uuid.UUID) ([]models.BoostEvent, error) {
	rows, err := db.Query(ctx, `SELECT a.action, COALESCE(u.display_name, 'Product Exit'), a.data, a.created_at
		FROM audit_log a LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.entity = 'boost' AND a.entity_id = $1 ORDER BY a.created_at, a.id LIMIT 500`, id.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BoostEvent{}
	for rows.Next() {
		var e models.BoostEvent
		var raw []byte
		if err := rows.Scan(&e.Action, &e.ActorName, &raw, &e.At); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &e.Data)
		out = append(out, e)
	}
	return out, rows.Err()
}

// DueBoostIDs returns boosts whose next step is due: scheduled manual ones past
// their start, running ones past their end, and results emails due. The syncer
// ends a meta_api boost; one still running a day after its end (credentials
// removed, Meta refusing us) is ended here.
func DueBoostIDs(ctx context.Context, db DBTX, limit int) (start, end, results []uuid.UUID, err error) {
	collect := func(sql string) ([]uuid.UUID, error) {
		rows, err := db.Query(ctx, sql, limit)
		if err != nil {
			return nil, err
		}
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
	if start, err = collect(`SELECT id FROM boost_campaigns WHERE status = 'scheduled' AND fulfilment = 'manual'
		AND starts_at <= now() ORDER BY starts_at LIMIT $1`); err != nil {
		return
	}
	if end, err = collect(`SELECT id FROM boost_campaigns WHERE status = 'running'
		AND ends_at <= now() - CASE WHEN fulfilment = 'manual' THEN interval '0' ELSE interval '1 day' END ORDER BY ends_at LIMIT $1`); err != nil {
		return
	}
	// A meta_api boost's results wait for the syncer's final pull
	// (stats_frozen_at), or four more days if it never comes (credentials
	// removed), so the email is never stuck. One never sent to Meta has none.
	results, err = collect(`SELECT id FROM boost_campaigns WHERE results_due_at <= now() AND results_sent_at IS NULL
		AND (fulfilment = 'manual' OR stats_frozen_at IS NOT NULL OR COALESCE(external->>'meta_campaign_id', '') = ''
		     OR results_due_at <= now() - interval '4 days')
		ORDER BY results_due_at LIMIT $1`)
	return
}

// BoostMaskCandidates returns active boosts whose listing or product changed
// since the creative was made or last compared, and every active boost whose
// creative claims revenue: a verification withdrawn (a disconnected source)
// or a newer seller-typed month doesn't touch the product's updated_at.
func BoostMaskCandidates(ctx context.Context, db DBTX, only []uuid.UUID, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT b.id FROM boost_campaigns b
		JOIN listings l ON l.id = b.listing_id JOIN products p ON p.id = l.product_id
		WHERE b.status = ANY($1)
		  AND (GREATEST(p.updated_at, l.updated_at) > COALESCE(b.mask_checked_at, b.created_at)
		       OR b.creative->'shown' ? 'financials' OR COALESCE(b.creative->'inputs'->>'mrrText', '') <> '')
		  AND ($2::uuid[] IS NULL OR b.listing_id = ANY($2))
		ORDER BY b.mask_checked_at NULLS FIRST LIMIT $3`, models.BoostActiveStatuses, only, limit)
	if err != nil {
		return nil, err
	}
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

// StaleUnderOfferBoostIDs returns boosts paused under offer for longer than
// maxPause whose listing is still not published (a deal that stalled, or
// ended without putting the listing back).
func StaleUnderOfferBoostIDs(ctx context.Context, db DBTX, maxPause time.Duration, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT b.id FROM boost_campaigns b JOIN listings l ON l.id = b.listing_id
		WHERE b.status = 'paused' AND b.pause_reason = 'under_offer' AND l.status <> 'published'
		  AND b.paused_at <= now() - make_interval(secs => $1)
		ORDER BY b.paused_at LIMIT $2`, maxPause.Seconds(), limit)
	if err != nil {
		return nil, err
	}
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

// BoostsMissingImages returns boosts whose current creative has not been drawn yet.
func BoostsMissingImages(ctx context.Context, db DBTX, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT id FROM boost_campaigns WHERE status = ANY($1)
		AND (creative->'images' IS NULL OR creative->'images' = '{}'::jsonb) ORDER BY created_at LIMIT $2`,
		models.BoostActiveStatuses, limit)
	if err != nil {
		return nil, err
	}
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

// SetBoostImages stores the drawn images' keys when the creative is still the given version.
func SetBoostImages(ctx context.Context, db DBTX, id uuid.UUID, version int, images map[string]string) error {
	raw, err := json.Marshal(images)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE boost_campaigns SET creative = jsonb_set(creative, '{images}', $3::jsonb)
		WHERE id = $1 AND (creative->>'version')::int = $2`, id, version, raw)
	return err
}

// RecordBoostRefund notes a refund Stripe reports on a boost's payment (full
// or partial): refundedCents is the charge's total refunded so far, and
// refund_issued_at the last time it changed. It returns the boosts it touched.
func RecordBoostRefund(ctx context.Context, db DBTX, paymentIntent string, refundedCents int64) ([]uuid.UUID, error) {
	if paymentIntent == "" {
		return nil, nil
	}
	rows, err := db.Query(ctx, `UPDATE boost_campaigns b SET refund_issued_at = now(),
		refund_issued_cents = $2, updated_at = now()
		FROM billing_purchases bp
		WHERE bp.entitlement_id = b.entitlement_id AND bp.stripe_payment_intent = $1
		RETURNING b.id`, paymentIntent, refundedCents)
	if err != nil {
		return nil, err
	}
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

// BoostPaymentIntent returns the Stripe payment of a boost, or "" for a grant.
func BoostPaymentIntent(ctx context.Context, db DBTX, entitlementID uuid.UUID) (string, error) {
	var pi string
	err := db.QueryRow(ctx, `SELECT COALESCE(max(stripe_payment_intent), '') FROM billing_purchases
		WHERE entitlement_id = $1 AND status IN ('paid', 'refunded')`, entitlementID).Scan(&pi)
	return pi, err
}

// BoostReport computes the go/no-go numbers for boosts created since a time.
func BoostReport(ctx context.Context, db DBTX, since time.Time) (models.BoostReport, error) {
	r := models.BoostReport{ByStatus: map[string]int{}, Currency: "USD"}
	rows, err := db.Query(ctx, `SELECT status, count(*)::int FROM boost_campaigns WHERE created_at >= $1 GROUP BY status`, since)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			rows.Close()
			return r, err
		}
		r.ByStatus[s] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return r, err
	}
	err = db.QueryRow(ctx, `
		WITH b AS (SELECT * FROM boost_campaigns WHERE created_at >= $1)
		SELECT count(*) FILTER (WHERE price_cents > 0)::int,
		       COALESCE(sum(price_cents), 0)::bigint,
		       COALESCE(sum(GREATEST(price_cents - media_budget_cents, 0)) FILTER (WHERE price_cents > 0), 0)::bigint,
		       COALESCE(sum(media_budget_cents) FILTER (WHERE price_cents > 0), 0)::bigint,
		       COALESCE(sum(spend_cents), 0)::bigint,
		       count(*) FILTER (WHERE refund_flagged_at IS NOT NULL AND refund_cents > 0)::int,
		       COALESCE(sum(refund_cents) FILTER (WHERE refund_flagged_at IS NOT NULL), 0)::bigint,
		       count(*) FILTER (WHERE refund_issued_at IS NOT NULL)::int,
		       COALESCE(sum(refund_issued_cents), 0)::bigint,
		       COALESCE(sum(clicks), 0)::bigint,
		       count(DISTINCT user_id)::int,
		       count(*) FILTER (WHERE boost_again = 'yes')::int,
		       count(*) FILTER (WHERE boost_again = 'no')::int
		FROM b`, since).Scan(&r.Sold, &r.GrossCents, &r.FeeRevenueCents, &r.MediaBudgetCents, &r.MediaSpendCents,
		&r.RefundsFlagged, &r.RefundFlaggedCents, &r.RefundsIssued, &r.RefundIssuedCents, &r.Clicks, &r.Sellers,
		&r.AgainYes, &r.AgainNo)
	if err != nil {
		return r, err
	}
	// A repeat seller bought more than one boost, ever, and one of them in the period.
	if err := db.QueryRow(ctx, `SELECT count(*)::int FROM (
		SELECT user_id FROM boost_campaigns WHERE price_cents > 0 GROUP BY user_id
		HAVING count(*) > 1 AND max(created_at) >= $1) x`, since).Scan(&r.RepeatSellers); err != nil {
		return r, err
	}
	// Paid views during each boost's window, by UTC day.
	err = db.QueryRow(ctx, `
		SELECT COALESCE(sum(v.views), 0)::int FROM boost_campaigns b
		JOIN LATERAL (
		    SELECT sum(views) AS views FROM listing_views lv
		    WHERE lv.listing_id = b.listing_id AND lv.source = 'paid'
		      AND lv.day BETWEEN (b.starts_at AT TIME ZONE 'UTC')::date AND (COALESCE(b.ended_at, b.ends_at, now()) AT TIME ZONE 'UTC')::date
		    UNION ALL
		    SELECT sum((d.by_source->>'paid')::int) FROM listing_view_daily d
		    WHERE d.listing_id = b.listing_id
		      AND d.day BETWEEN (b.starts_at AT TIME ZONE 'UTC')::date AND (COALESCE(b.ended_at, b.ends_at, now()) AT TIME ZONE 'UTC')::date
		      AND NOT EXISTS (SELECT 1 FROM listing_views x WHERE x.listing_id = d.listing_id AND x.day = d.day)
		) v ON true
		WHERE b.created_at >= $1 AND b.starts_at IS NOT NULL`, since).Scan(&r.PaidViews)
	if err != nil {
		return r, err
	}
	if r.Clicks > 0 {
		c := r.MediaSpendCents / r.Clicks
		r.CostPerClickCents = &c
	}
	if r.PaidViews > 0 {
		c := r.MediaSpendCents / int64(r.PaidViews)
		r.CostPerPaidViewCents = &c
	}
	return r, nil
}

// MarkBoostMaskChecked records a comparison that found nothing to change.
func MarkBoostMaskChecked(ctx context.Context, db DBTX, id uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET mask_checked_at = $2 WHERE id = $1`, id, at)
	return err
}
