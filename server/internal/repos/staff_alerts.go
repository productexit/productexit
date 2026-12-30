package repos

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// Kinds of staff alert.
const (
	AlertSignup  = "signup"
	AlertListing = "listing"
	AlertFlag    = "flag"
	AlertRevenue = "revenue"
)

// StaffAlert is a push waiting for one member of staff. Its title is shown on
// a locked screen: never a person's name or email.
type StaffAlert struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      string
	Title     string
	Link      string
	CreatedAt time.Time
}

// StaffAlertSettings are the alerts a member of staff wants.
type StaffAlertSettings struct {
	Signups  bool `json:"signups"`
	Listings bool `json:"listings"`
	Flags    bool `json:"flags"`
	Revenue  bool `json:"revenue"`
}

// staffAlertableSQL is true for an account (table u) that may get staff
// alerts: support or admin, with the two-factor every staff route asks for.
const staffAlertableSQL = `u.platform_role IN ('support', 'admin')
	AND EXISTS (SELECT 1 FROM user_mfa m WHERE m.user_id = u.id AND m.enabled_at IS NOT NULL)`

// staffWantsSQL is true when account u may see and wants alerts of the kind in
// this expression. Money is for admins only, as Revenue is in the portal.
func staffWantsSQL(kind string) string {
	return `(` + kind + ` <> 'revenue' OR u.platform_role = 'admin')
	AND COALESCE((SELECT CASE ` + kind + ` WHEN 'signup' THEN s.signups WHEN 'listing' THEN s.listings
	                                      WHEN 'flag' THEN s.flags WHEN 'revenue' THEN s.revenue END
	              FROM staff_alert_settings s WHERE s.user_id = u.id), true)`
}

// QueueStaffAlert writes the alert for everyone on staff who wants it and has
// the admin app signed in. Call it in the transaction of the event.
func QueueStaffAlert(ctx context.Context, db DBTX, a StaffAlert) error {
	_, err := db.Exec(ctx, `
		INSERT INTO staff_alerts (user_id, kind, title, link)
		SELECT u.id, $1::text, $2, $3 FROM users u
		WHERE `+staffAlertableSQL+` AND `+pushableUserSQL+` AND `+staffWantsSQL("$1::text")+`
		  AND EXISTS (SELECT 1 FROM push_devices d WHERE d.user_id = u.id AND d.app = 'admin' AND d.disabled_at IS NULL)`,
		a.Kind, a.Title, a.Link)
	return err
}

// DropStaffAlerts deletes alerts older than before (only these users' when
// only is set: tests).
func DropStaffAlerts(ctx context.Context, db DBTX, only []uuid.UUID, before time.Time) error {
	_, err := db.Exec(ctx, `DELETE FROM staff_alerts n WHERE `+pushScopeSQL+` AND n.created_at < $2`, nullableIDs(only), before)
	return err
}

// ClaimStaffAlerts takes up to limit alerts, oldest first, deleting them in
// the same statement so no other sender sends them.
func ClaimStaffAlerts(ctx context.Context, db DBTX, only []uuid.UUID, limit int) ([]StaffAlert, error) {
	rows, err := db.Query(ctx, `
		DELETE FROM staff_alerts WHERE id IN (
		    SELECT n.id FROM staff_alerts n WHERE `+pushScopeSQL+`
		    ORDER BY n.created_at, n.id LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id, user_id, kind, title, link, created_at`, nullableIDs(only), limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StaffAlert])
	slices.SortStableFunc(out, func(a, b StaffAlert) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out, err
}

// ReturnStaffAlerts puts claimed alerts back, for a tick that stopped before
// reaching them.
func ReturnStaffAlerts(ctx context.Context, db DBTX, alerts []StaffAlert) error {
	for _, a := range alerts {
		if _, err := db.Exec(ctx, `INSERT INTO staff_alerts (id, user_id, kind, title, link, created_at)
			SELECT $1, u.id, $3, $4, $5, $6 FROM users u WHERE u.id = $2 ON CONFLICT (id) DO NOTHING`,
			a.ID, a.UserID, a.Kind, a.Title, a.Link, a.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

// WantsStaffAlert reports whether the user may still get an alert of this
// kind: checked when it is sent, because a role or a switch can change after
// it was queued.
func WantsStaffAlert(ctx context.Context, db DBTX, userID uuid.UUID, kind string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u WHERE u.id = $1 AND `+staffAlertableSQL+`
		AND `+staffWantsSQL("$2::text")+`)`, userID, kind).Scan(&ok)
	return ok, err
}

// GetStaffAlertSettings loads the user's settings: everything until they choose.
func GetStaffAlertSettings(ctx context.Context, db DBTX, userID uuid.UUID) (StaffAlertSettings, error) {
	s := StaffAlertSettings{Signups: true, Listings: true, Flags: true, Revenue: true}
	err := db.QueryRow(ctx, `SELECT signups, listings, flags, revenue FROM staff_alert_settings WHERE user_id = $1`, userID).
		Scan(&s.Signups, &s.Listings, &s.Flags, &s.Revenue)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return s, err
}

// SetStaffAlertSettings saves the settings that are given; nil leaves one as it was.
func SetStaffAlertSettings(ctx context.Context, db DBTX, userID uuid.UUID, signups, listings, flags, revenue *bool) error {
	_, err := db.Exec(ctx, `
		INSERT INTO staff_alert_settings AS s (user_id, signups, listings, flags, revenue)
		VALUES ($1, COALESCE($2, true), COALESCE($3, true), COALESCE($4, true), COALESCE($5, true))
		ON CONFLICT (user_id) DO UPDATE SET signups = COALESCE($2, s.signups), listings = COALESCE($3, s.listings),
		    flags = COALESCE($4, s.flags), revenue = COALESCE($5, s.revenue)`, userID, signups, listings, flags, revenue)
	return err
}

// Price is an amount and its currency.
type Price struct {
	Cents    int64
	Currency string
}

// PublicListingLabel is a listing's price and its name as an anonymous visitor
// sees it: a description while its NDA hides the identity.
func PublicListingLabel(ctx context.Context, db DBTX, listingID uuid.UUID) (string, Price, error) {
	var name, assetType, category string
	var hidden bool
	var price Price
	err := db.QueryRow(ctx, `SELECT p.name, p.asset_type, p.category, `+ndaHidesSQL(models.NDASectionIdentity)+`, l.asking_price_cents, l.currency
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID).
		Scan(&name, &assetType, &category, &hidden, &price.Cents, &price.Currency)
	if hidden {
		name = models.HiddenListingTitle(assetType, category)
	}
	return name, price, translate(err)
}

// CollectedFee is the success fee Escrow.com collects on a deal.
func CollectedFee(ctx context.Context, db DBTX, dealID uuid.UUID) (int64, string, error) {
	var cents int64
	var currency string
	err := db.QueryRow(ctx, `SELECT `+collectedFeeSQL+`, d.currency FROM deals d WHERE d.id = $1`, dealID).Scan(&cents, &currency)
	return cents, currency, translate(err)
}
