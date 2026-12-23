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

// Phase C of epic 32: the Marketing API launcher and syncer. A worker claims a
// boost by setting meta_lease_until in a short statement (FOR UPDATE SKIP
// LOCKED), talks to Meta with no transaction open, saves each result in its
// own small statement, and releases the lease.

// ClaimBoostForLaunch takes the next approved boost that is due a launch
// attempt, marks it fulfilment = meta_api and leases it. ok is false when
// none. only limits it to one boost (tests).
func ClaimBoostForLaunch(ctx context.Context, db DBTX, only *uuid.UUID, lease time.Duration) (BoostRow, bool, error) {
	b, err := scanBoost(db.QueryRow(ctx, `
		UPDATE boost_campaigns b SET meta_lease_until = now() + make_interval(secs => $1), fulfilment = 'meta_api',
		    -- At most one attempt a minute, whatever the attempt leaves behind.
		    meta_next_at = now() + interval '1 minute'
		WHERE b.id = (
		    SELECT id FROM boost_campaigns
		    WHERE status = 'approved' AND meta_gave_up_at IS NULL
		      AND (meta_next_at IS NULL OR meta_next_at <= now())
		      AND (meta_lease_until IS NULL OR meta_lease_until <= now())
		      AND ($2::uuid IS NULL OR id = $2)
		    ORDER BY meta_next_at NULLS FIRST, staff_approved_at, id
		    LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+boostColumns, lease.Seconds(), only))
	if errors.Is(err, ErrNotFound) {
		return BoostRow{}, false, nil
	}
	return b, err == nil, err
}

// boostSyncDueSQL is a meta_api boost the syncer looks after: launched, and
// still active, or ended but not yet frozen, or with a Meta status that
// doesn't match the one wanted. Approved boosts belong to the launcher.
const boostSyncDueSQL = `fulfilment = 'meta_api' AND status <> 'approved'
	AND COALESCE(external->>'meta_campaign_id', '') <> ''
	AND (status IN ('scheduled', 'running', 'paused')
	     OR ((starts_at IS NOT NULL OR external ? 'meta_launched_at') AND ended_at IS NOT NULL AND stats_frozen_at IS NULL)
	     OR ` + boostStatusMismatchSQL + `)`

// boostStatusMismatchSQL: the status the lifecycle wants isn't the one Meta
// has, or Meta has the campaign active while the boost is neither scheduled
// nor running (a change that landed while a launch was in flight).
const boostStatusMismatchSQL = `((COALESCE(external->>'desired_status', '') <> ''
	  AND COALESCE(external->>'desired_status', '') <> COALESCE(external->>'meta_applied_status', ''))
	 OR (COALESCE(external->>'meta_applied_status', '') = 'active' AND status NOT IN ('scheduled', 'running')))`

// ClaimBoostsForSync leases up to limit boosts due a sync (mismatchOnly:
// only those whose Meta status must change), or the one boost id. It returns
// the ids it leased.
func ClaimBoostsForSync(ctx context.Context, db DBTX, id *uuid.UUID, mismatchOnly bool, lease time.Duration, limit int) ([]uuid.UUID, error) {
	cond := boostSyncDueSQL
	if mismatchOnly {
		cond = `fulfilment = 'meta_api' AND status <> 'approved' AND COALESCE(external->>'meta_campaign_id', '') <> '' AND ` + boostStatusMismatchSQL
	}
	rows, err := db.Query(ctx, `
		UPDATE boost_campaigns SET meta_lease_until = now() + make_interval(secs => $1)
		WHERE id IN (
		    SELECT id FROM boost_campaigns
		    WHERE `+cond+`
		      AND (meta_lease_until IS NULL OR meta_lease_until <= now())
		      AND ($2::uuid IS NULL OR id = $2)
		    ORDER BY last_synced_at NULLS FIRST, id
		    LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING id`, lease.Seconds(), id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var got uuid.UUID
		if err := rows.Scan(&got); err != nil {
			return nil, err
		}
		out = append(out, got)
	}
	return out, rows.Err()
}

// ReleaseBoostLease ends a worker's hold on a boost. With a token (the
// lease's meta_lease_until as the worker last set it) it releases only that
// lease, never one another worker took after it expired.
func ReleaseBoostLease(ctx context.Context, db DBTX, id uuid.UUID, token *time.Time) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET meta_lease_until = NULL
		WHERE id = $1 AND ($2::timestamptz IS NULL OR meta_lease_until = $2)`, id, token)
	return err
}

// ErrLeaseLost is returned when a worker's lease on a boost expired and
// another worker may hold it now.
var ErrLeaseLost = errors.New("repos: boost lease lost")

// MergeBoostExternalLeased adds keys to external and renews the lease, only
// while the worker still holds it (token). It returns the new token.
func MergeBoostExternalLeased(ctx context.Context, db DBTX, id uuid.UUID, token time.Time, lease time.Duration, values map[string]any) (time.Time, error) {
	raw, err := json.Marshal(values)
	if err != nil {
		return token, err
	}
	var next time.Time
	err = db.QueryRow(ctx, `UPDATE boost_campaigns SET external = external || $2::jsonb, updated_at = now(),
		    meta_lease_until = now() + make_interval(secs => $4)
		WHERE id = $1 AND meta_lease_until = $3 RETURNING meta_lease_until`, id, raw, token, lease.Seconds()).Scan(&next)
	if errors.Is(err, pgx.ErrNoRows) {
		return token, ErrLeaseLost
	}
	return next, err
}

// MergeBoostExternal adds keys to boost_campaigns.external (a JSON merge):
// each Meta id is saved the moment it exists, before the next call.
func MergeBoostExternal(ctx context.Context, db DBTX, id uuid.UUID, values map[string]any) error {
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE boost_campaigns SET external = external || $2::jsonb, updated_at = now() WHERE id = $1`, id, raw)
	return err
}

// HoldBoostLaunch puts a launch off until next without counting a failure
// (rate limit, spend guard, listing not public right now).
func HoldBoostLaunch(ctx context.Context, db DBTX, id uuid.UUID, next time.Time, note string) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET meta_next_at = $2, meta_error = left($3, 500), meta_lease_until = NULL
		WHERE id = $1`, id, next, note)
	return err
}

// RecordBoostLaunchFailure counts a failed launch attempt; gaveUp stops the
// launcher retrying it until staff do.
func RecordBoostLaunchFailure(ctx context.Context, db DBTX, id uuid.UUID, attempts int, msg string, next time.Time, gaveUp bool) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET meta_attempts = $2, meta_error = left($3, 500), meta_next_at = $4,
		meta_gave_up_at = CASE WHEN $5 THEN now() ELSE NULL END, meta_lease_until = NULL
		WHERE id = $1`, id, attempts, msg, next, gaveUp)
	return err
}

// ResetBoostLaunch clears the launcher's schedule (after a launch, or a retry).
func ResetBoostLaunch(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET meta_attempts = 0, meta_error = '', meta_next_at = NULL,
		meta_gave_up_at = NULL, stats_frozen_at = NULL WHERE id = $1`, id)
	return err
}

// LockBoostSpendGuard serialises the spend guard across instances for the
// rest of the transaction: the check and the reservation it makes are one step.
func LockBoostSpendGuard(ctx context.Context, tx DBTX) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('productexit.boost_spend_guard', 0))`)
	return err
}

// OpenBoostMediaCents sums the media budgets that can still spend: scheduled,
// running and paused boosts (any fulfilment, since they share the ad
// account), and approved ones a launcher reserved budget for and still
// holds, in one currency, leaving out one boost.
func OpenBoostMediaCents(ctx context.Context, db DBTX, currency string, except uuid.UUID) (int64, error) {
	var sum int64
	err := db.QueryRow(ctx, `SELECT COALESCE(sum(media_budget_cents), 0)::bigint FROM boost_campaigns
		WHERE (status IN ('scheduled', 'running', 'paused')
		       OR (status = 'approved' AND external ? 'meta_budget_reserved' AND meta_lease_until > now()))
		  AND currency = $1 AND id <> $2`, currency, except).Scan(&sum)
	return sum, err
}

// MarkBoostSynced records a sync: when, and the error (or "" on success).
func MarkBoostSynced(ctx context.Context, db DBTX, id uuid.UUID, at time.Time, syncErr string) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET last_synced_at = $2, meta_error = left($3, 500) WHERE id = $1`, id, at, syncErr)
	return err
}

// SetBoostReach stores the lifetime reach Meta reports.
func SetBoostReach(ctx context.Context, db DBTX, id uuid.UUID, reach int64) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET reach = $2 WHERE id = $1`, id, reach)
	return err
}

// FreezeBoostStats marks a boost's totals final.
func FreezeBoostStats(ctx context.Context, db DBTX, id uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx, `UPDATE boost_campaigns SET stats_frozen_at = $2 WHERE id = $1 AND stats_frozen_at IS NULL`, id, at)
	return err
}

// BoostInterestIDs reads the cached Meta ids of interest names.
func BoostInterestIDs(ctx context.Context, db DBTX) (map[string]models.BoostInterestID, error) {
	out := map[string]models.BoostInterestID{}
	if err := GetSetting(ctx, db, "boost_interest_ids", &out); err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if out == nil {
		out = map[string]models.BoostInterestID{}
	}
	return out, nil
}

// MergeBoostInterestIDs adds resolved interests to the cache.
func MergeBoostInterestIDs(ctx context.Context, db DBTX, add map[string]models.BoostInterestID) error {
	raw, err := json.Marshal(add)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ('boost_interest_ids', $1::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = CASE WHEN jsonb_typeof(platform_settings.value) = 'object'
		    THEN platform_settings.value ELSE '{}'::jsonb END || EXCLUDED.value, updated_at = now()`, raw)
	return err
}
