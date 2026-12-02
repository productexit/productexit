package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/plausible"
)

// trafficHistoryMonths is how many months of verified traffic a listing shows.
const trafficHistoryMonths = 24

// ClaimDueTrafficSource leases one traffic source (Plausible) whose import is
// due, as ClaimDueSource does for revenue.
func ClaimDueTrafficSource(ctx context.Context, db DBTX, leaseFor time.Duration) (SourceRow, bool, error) {
	s, err := scanSource(db.QueryRow(ctx, `
		UPDATE product_sources SET sync_status = 'syncing', next_sync_at = now() + make_interval(secs => $1)
		WHERE id = (
		    SELECT id FROM product_sources
		    WHERE disconnected_at IS NULL AND kind = 'plausible'
		      AND access_token_enc IS NOT NULL AND (next_sync_at IS NULL OR next_sync_at <= now())
		    ORDER BY next_sync_at NULLS FIRST LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+sourceColumns, leaseFor.Seconds()))
	if errors.Is(err, ErrNotFound) {
		return SourceRow{}, false, nil
	}
	return s, err == nil, err
}

// VerifiedDomain is the domain the product proved with the DNS TXT check, or
// "" when it has none.
func VerifiedDomain(ctx context.Context, db DBTX, productID uuid.UUID) (string, error) {
	var domain string
	err := db.QueryRow(ctx, `
		SELECT s.external_ref FROM product_sources s
		JOIN product_verifications v ON v.product_id = s.product_id AND v.kind = 'domain' AND v.status = 'passed'
		WHERE s.product_id = $1 AND s.kind = 'domain'`, productID).Scan(&domain)
	if errors.Is(translate(err), ErrNotFound) {
		return "", nil
	}
	return domain, err
}

// SaveTraffic upserts imported months and marks traffic verified.
func SaveTraffic(ctx context.Context, db DBTX, productID uuid.UUID, source string, months []plausible.Month) error {
	for _, m := range months {
		if _, err := db.Exec(ctx, `
			INSERT INTO product_traffic (product_id, period, source, visitors, pageviews, source_disconnected_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, NULL, now())
			ON CONFLICT (product_id, period, source) DO UPDATE SET
			    visitors = EXCLUDED.visitors, pageviews = EXCLUDED.pageviews, source_disconnected_at = NULL, updated_at = now()
			WHERE (product_traffic.visitors, product_traffic.pageviews, product_traffic.source_disconnected_at)
			  IS DISTINCT FROM (EXCLUDED.visitors, EXCLUDED.pageviews, NULL::timestamptz)`,
			productID, m.Period, source, m.Visitors, m.Pageviews); err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, `
		INSERT INTO product_verifications (product_id, kind, status, detail, verified_at)
		VALUES ($1, 'traffic', 'passed', 'Plausible Analytics', now())
		ON CONFLICT (product_id, kind) DO UPDATE SET status = 'passed', detail = EXCLUDED.detail, verified_at = now()`,
		productID)
	return err
}

// DisconnectTrafficSource wipes the key, drops the partial current month,
// stamps past months as no longer verified and withdraws the verification.
func DisconnectTrafficSource(ctx context.Context, db DBTX, productID uuid.UUID, kind string) error {
	if _, err := db.Exec(ctx, `
		UPDATE product_sources SET disconnected_at = now(), access_token_enc = NULL, sync_status = 'idle', sync_note = '', next_sync_at = NULL
		WHERE product_id = $1 AND kind = $2 AND disconnected_at IS NULL`, productID, kind); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM product_traffic WHERE product_id = $1 AND source = $2 AND period >= date_trunc('month', now())::date`, productID, kind); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE product_traffic SET source_disconnected_at = now() WHERE product_id = $1 AND source = $2 AND source_disconnected_at IS NULL`, productID, kind); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE product_verifications SET status = 'failed', detail = $2 WHERE product_id = $1 AND kind = 'traffic'`,
		productID, kind+" disconnected")
	return err
}

// ConnectTrafficSource links a Plausible site and schedules the first import.
// ErrConflict means another product has that site connected.
func ConnectTrafficSource(ctx context.Context, db DBTX, productID uuid.UUID, kind, site, tokenEnc string) error {
	if err := ConnectRevenueSource(ctx, db, productID, kind, site, tokenEnc); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE product_traffic SET source_disconnected_at = NULL WHERE product_id = $1 AND source = $2`, productID, kind)
	return err
}

// ListingTraffic is a product's verified traffic for its listing page, or nil
// when it never had any.
func ListingTraffic(ctx context.Context, db DBTX, productID uuid.UUID) (*models.VerifiedTraffic, error) {
	rows, err := db.Query(ctx, `
		SELECT period, visitors, pageviews FROM (
		    SELECT period, visitors, pageviews FROM product_traffic
		    WHERE product_id = $1 AND source = 'plausible' ORDER BY period DESC LIMIT $2
		) t ORDER BY period`, productID, trafficHistoryMonths)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	months := []models.TrafficMonth{}
	for rows.Next() {
		var m models.TrafficMonth
		if err := rows.Scan(&m.Period, &m.Visitors, &m.Pageviews); err != nil {
			return nil, err
		}
		months = append(months, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(months) == 0 {
		return nil, nil
	}
	t := &models.VerifiedTraffic{Source: "plausible", Months: months}
	err = db.QueryRow(ctx, `
		SELECT s.last_synced_at, s.disconnected_at
		FROM product_sources s WHERE s.product_id = $1 AND s.kind = 'plausible'`, productID).Scan(&t.SyncedAt, &t.VerifiedUntil)
	if errors.Is(translate(err), ErrNotFound) {
		// The link row is gone; the months were verified until their last update.
		var until time.Time
		if err := db.QueryRow(ctx, `SELECT max(COALESCE(source_disconnected_at, updated_at)) FROM product_traffic
			WHERE product_id = $1 AND source = 'plausible'`, productID).Scan(&until); err != nil {
			return nil, err
		}
		t.VerifiedUntil = &until
		return t, nil
	}
	return t, err
}
