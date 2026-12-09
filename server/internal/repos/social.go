package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// socialEligibleSQL is true when listing l (product p) may be auto-posted:
// published, public (early access over), not opted out, and on one of the
// plans in placeholder plans (an empty array means every plan).
func socialEligibleSQL(plans string) string {
	return `(l.status = 'published' AND ` + listingPublicSQL + ` AND NOT l.social_autopost_opt_out
	  AND (cardinality(` + plans + `::text[]) = 0 OR ` + effectivePlanSQL + ` = ANY(` + plans + `::text[])))`
}

// EnqueueSocialPosts adds a pending post per network for every eligible
// listing that went public within fresh and has none yet. only limits it to
// some listings (tests); nil means all. It returns how many rows it added.
func EnqueueSocialPosts(ctx context.Context, db DBTX, networks, plans []string, fresh time.Duration, only []uuid.UUID) (int64, error) {
	if len(networks) == 0 {
		return 0, nil
	}
	tag, err := db.Exec(ctx, `
		INSERT INTO social_posts (listing_id, network)
		SELECT l.id, n.network FROM listings l JOIN products p ON p.id = l.product_id
		CROSS JOIN unnest($1::text[]) AS n(network)
		WHERE `+socialEligibleSQL("$2")+`
		  AND COALESCE(l.public_at, l.published_at) > now() - make_interval(secs => $3)
		  AND ($4::uuid[] IS NULL OR l.id = ANY($4))
		ON CONFLICT (listing_id, network) DO NOTHING`,
		networks, nonNil(plans), fresh.Seconds(), only)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// LiveSocialNetworks lists the networks listing has a post on that is pending
// or still up (not being taken down).
func LiveSocialNetworks(ctx context.Context, db DBTX, listingID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT network FROM social_posts
		WHERE listing_id = $1 AND status IN ('pending', 'posted') AND delete_requested_at IS NULL`, listingID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SocialJob is a claimed row: a post to publish, or (Delete) one to take down.
// LeaseUntil is the lease's token; PublishAttempt is set when an earlier
// publish call never recorded its result.
type SocialJob struct {
	ID             uuid.UUID
	ListingID      *uuid.UUID
	Network        string
	ExternalID     string
	Attempts       int
	Delete         bool
	LeaseUntil     time.Time
	PublishAttempt *uuid.UUID
}

// ClaimSocialJob leases one due row for lease: a pending post on a network in
// post, or a requested deletion on a network in del. The row is locked only
// for this statement; the lease keeps other workers off it while the network
// is called with no transaction open. ErrNotFound when none is due.
func ClaimSocialJob(ctx context.Context, db DBTX, post, del []string, only []uuid.UUID, lease time.Duration) (SocialJob, error) {
	var j SocialJob
	var ext *string
	err := db.QueryRow(ctx, `
		UPDATE social_posts sp SET lease_until = now() + make_interval(secs => $4), updated_at = now()
		WHERE sp.id = (
		    SELECT id FROM social_posts
		    WHERE next_attempt_at <= now() AND (lease_until IS NULL OR lease_until <= now())
		      AND ((status = 'pending' AND network = ANY($1::text[]))
		           OR (status = 'posted' AND delete_requested_at IS NOT NULL AND network = ANY($2::text[])))
		      AND ($3::uuid[] IS NULL OR listing_id = ANY($3))
		    ORDER BY next_attempt_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, listing_id, network, external_id, attempts, status = 'posted', lease_until, publish_attempt_id`,
		nonNil(post), nonNil(del), only, lease.Seconds()).
		Scan(&j.ID, &j.ListingID, &j.Network, &ext, &j.Attempts, &j.Delete, &j.LeaseUntil, &j.PublishAttempt)
	if ext != nil {
		j.ExternalID = *ext
	}
	return j, translate(err)
}

// SocialListingEligible re-checks a pending post's listing.
func SocialListingEligible(ctx context.Context, db DBTX, listingID uuid.UUID, plans []string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT `+socialEligibleSQL("$2")+` FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1`, listingID, nonNil(plans)).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// BeginSocialPublish records attempt on a leased pending row just before the
// publish call, so a lost result is never posted again by itself. false
// means the lease was lost or the row is no longer pending: don't publish.
func BeginSocialPublish(ctx context.Context, db DBTX, id uuid.UUID, lease time.Time, attempt uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE social_posts SET publish_attempt_id = $3, publish_started_at = now(), updated_at = now()
		WHERE id = $1 AND lease_until = $2 AND status = 'pending' AND publish_attempt_id IS NULL`, id, lease, attempt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// MarkSocialPosted records a published post, while attempt is still the
// row's. A row skipped meanwhile (removal, opt-out, staff) becomes a live post
// with its deletion requested, and an in-doubt one is resolved. false means
// the attempt no longer matches (staff retried it): the post is not recorded.
func MarkSocialPosted(ctx context.Context, db DBTX, id, attempt uuid.UUID, externalID, url, contentHash string, shown []string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE social_posts SET external_id = $3, url = $4, content_hash = $5,
		shown_sections = $6, posted_at = now(), checked_at = now(), attempts = 0, last_error = NULL,
		delete_requested_at = CASE WHEN status = 'skipped' THEN now() ELSE NULL END,
		delete_reason = CASE WHEN status = 'skipped' THEN delete_reason ELSE NULL END,
		status = 'posted', next_attempt_at = now(), lease_until = NULL, publish_attempt_id = NULL,
		publish_started_at = NULL, in_doubt_at = NULL, updated_at = now()
		WHERE id = $1 AND publish_attempt_id = $2`, id, attempt, externalID, url, contentHash, nonNil(shown))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// MarkSocialInDoubt flags a publish attempt that may have posted: a pending
// row becomes failed and is never posted again without staff. The attempt id
// stays, so a late result from it can still be saved.
func MarkSocialInDoubt(ctx context.Context, db DBTX, id, attempt uuid.UUID, msg string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET in_doubt_at = now(), last_error = left($3, 500),
		attempts = attempts + 1, lease_until = NULL,
		status = CASE WHEN status = 'pending' THEN 'failed' ELSE status END, updated_at = now()
		WHERE id = $1 AND publish_attempt_id = $2 AND external_id IS NULL`, id, attempt, msg)
	return err
}

// MarkSocialDeleted records that the post is gone from the network, while the
// worker still holds the lease.
func MarkSocialDeleted(ctx context.Context, db DBTX, id uuid.UUID, lease time.Time) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'deleted', deleted_at = now(), last_error = NULL,
		lease_until = NULL, updated_at = now()
		WHERE id = $1 AND lease_until = $2`, id, lease)
	return err
}

// MarkSocialSkipped closes a row that was never posted (staff cancelling it).
func MarkSocialSkipped(ctx context.Context, db DBTX, id uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'skipped', delete_reason = NULLIF($2, ''),
		in_doubt_at = CASE WHEN publish_attempt_id IS NOT NULL THEN COALESCE(in_doubt_at, now()) ELSE in_doubt_at END,
		updated_at = now()
		WHERE id = $1`, id, reason)
	return err
}

// SkipLeasedSocialPost closes a leased pending row the poster won't post.
func SkipLeasedSocialPost(ctx context.Context, db DBTX, id uuid.UUID, lease time.Time, reason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'skipped', delete_reason = NULLIF($3, ''), lease_until = NULL,
		updated_at = now()
		WHERE id = $1 AND lease_until = $2 AND status = 'pending' AND publish_attempt_id IS NULL`, id, lease, reason)
	return err
}

// RecordSocialFailure counts a failed attempt and releases the row. next nil
// marks it failed; a failed deletion keeps its external id and request so
// staff can retry it. A publish failure (attempt set) is the network refusing
// it, so nothing was posted: the attempt and any doubt are cleared; without
// attempt, a recorded attempt is kept (the next worker flags it). The row
// changes only while the worker still holds it (attempt, else lease). retryIn
// is counted on the database clock.
func RecordSocialFailure(ctx context.Context, db DBTX, id uuid.UUID, lease time.Time, attempt *uuid.UUID, msg string, retryIn *time.Duration) error {
	var secs *float64
	if retryIn != nil {
		v := retryIn.Seconds()
		secs = &v
	}
	_, err := db.Exec(ctx, `UPDATE social_posts SET attempts = attempts + 1, last_error = left($2, 500),
		status = CASE WHEN $3::float8 IS NULL AND status IN ('pending', 'posted') THEN 'failed' ELSE status END,
		next_attempt_at = COALESCE(now() + make_interval(secs => $3::float8), next_attempt_at), lease_until = NULL,
		publish_attempt_id = CASE WHEN $5::uuid IS NOT NULL THEN NULL ELSE publish_attempt_id END,
		publish_started_at = CASE WHEN $5::uuid IS NOT NULL THEN NULL ELSE publish_started_at END,
		in_doubt_at = CASE WHEN $5::uuid IS NOT NULL THEN NULL ELSE in_doubt_at END, updated_at = now()
		WHERE id = $1 AND CASE WHEN $5::uuid IS NOT NULL THEN publish_attempt_id = $5 ELSE lease_until = $4 END`,
		id, msg, secs, lease, attempt)
	return err
}

// RequestSocialDeletion asks the poster to take down every live post of a
// listing, and closes the ones not posted yet. Call it in the transaction that
// removes the listing (or opts it out).
func RequestSocialDeletion(ctx context.Context, db DBTX, listingID uuid.UUID, reason string) error {
	if _, err := db.Exec(ctx, `UPDATE social_posts SET delete_requested_at = now(), delete_reason = $2, attempts = 0,
		next_attempt_at = now(), last_error = NULL, updated_at = now()
		WHERE listing_id = $1 AND status = 'posted' AND delete_requested_at IS NULL`, listingID, reason); err != nil {
		return err
	}
	// A row being published right now is skipped too: the poster's save turns
	// it into a live post with its deletion requested. If that save never
	// comes, in_doubt_at tells staff the post may be live.
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'skipped', delete_reason = $2,
		in_doubt_at = CASE WHEN publish_attempt_id IS NOT NULL THEN COALESCE(in_doubt_at, now()) ELSE in_doubt_at END,
		updated_at = now()
		WHERE listing_id = $1 AND (status = 'pending' OR (status = 'failed' AND external_id IS NULL))`, listingID, reason)
	return err
}

// detachProductSocialPosts runs before a product's listings are deleted: live
// posts are kept (their listing_id becomes NULL) with a deletion requested.
func detachProductSocialPosts(ctx context.Context, db DBTX, productID uuid.UUID) error {
	rows, err := db.Query(ctx, `SELECT id FROM listings WHERE product_id = $1`, productID)
	if err != nil {
		return err
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := RequestSocialDeletion(ctx, db, id, "listing deleted"); err != nil {
			return err
		}
	}
	return nil
}

// SocialMaskCandidate is a live post whose listing changed after it was last
// checked, or whose revenue claim needs a fresh look.
type SocialMaskCandidate struct {
	ID          uuid.UUID
	ListingID   uuid.UUID
	ContentHash string
	Shown       []string
	Attempts    int
}

// SocialShownRevenue is the shown_sections entry of a post that claimed
// verified revenue (the "Revenue verified" badge, or MRR on its card). It is
// not an NDA section.
const SocialShownRevenue = "verified_revenue"

// SocialMaskCandidates returns live posts due a comparison: their listing or
// product changed since the post was published or last compared, a revenue
// claim lost its verification, or a post with a revenue claim or figure was
// last compared over an hour ago (connector imports and disconnects don't
// touch updated_at). A comparison that failed waits for next_attempt_at.
func SocialMaskCandidates(ctx context.Context, db DBTX, only []uuid.UUID, limit int) ([]SocialMaskCandidate, error) {
	rows, err := db.Query(ctx, `
		SELECT sp.id, sp.listing_id, COALESCE(sp.content_hash, ''), sp.shown_sections, sp.attempts
		FROM social_posts sp JOIN listings l ON l.id = sp.listing_id JOIN products p ON p.id = l.product_id
		WHERE sp.status = 'posted' AND sp.delete_requested_at IS NULL AND sp.next_attempt_at <= now()
		  AND (GREATEST(p.updated_at, l.updated_at) > COALESCE(sp.checked_at, sp.posted_at)
		       OR ($3 = ANY(sp.shown_sections) AND NOT EXISTS (SELECT 1 FROM product_verifications v
		           WHERE v.product_id = p.id AND v.kind = 'revenue' AND v.status = 'passed'))
		       OR (sp.shown_sections && ARRAY[$3, 'financials']
		           AND COALESCE(sp.checked_at, sp.posted_at) < now() - interval '1 hour'))
		  AND ($1::uuid[] IS NULL OR sp.listing_id = ANY($1))
		ORDER BY sp.checked_at NULLS FIRST, sp.id LIMIT $2`, only, limit, SocialShownRevenue)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SocialMaskCandidate
	for rows.Next() {
		var c SocialMaskCandidate
		if err := rows.Scan(&c.ID, &c.ListingID, &c.ContentHash, &c.Shown, &c.Attempts); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MarkSocialChecked records a comparison. deleteReason non-empty requests the
// post's deletion.
func MarkSocialChecked(ctx context.Context, db DBTX, id uuid.UUID, deleteReason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET checked_at = now(), attempts = 0, last_error = NULL,
		delete_requested_at = CASE WHEN $2 <> '' THEN now() ELSE delete_requested_at END,
		next_attempt_at = now(),
		delete_reason = CASE WHEN $2 <> '' THEN $2 ELSE delete_reason END,
		updated_at = now()
		WHERE id = $1 AND status = 'posted' AND delete_requested_at IS NULL`, id, deleteReason)
	return err
}

// DeferSocialCheck backs off a live post whose comparison failed for wait
// (on the database clock); the other posts are compared as usual.
func DeferSocialCheck(ctx context.Context, db DBTX, id uuid.UUID, msg string, wait time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET attempts = attempts + 1, last_error = left($2, 500),
		next_attempt_at = now() + make_interval(secs => $3), updated_at = now()
		WHERE id = $1 AND status = 'posted' AND delete_requested_at IS NULL`, id, msg, wait.Seconds())
	return err
}

// AdminSocialPosts lists recent posts, newest first. status empty means all.
func AdminSocialPosts(ctx context.Context, db DBTX, status string, limit int) ([]models.AdminSocialPost, error) {
	rows, err := db.Query(ctx, `
		SELECT sp.id, sp.listing_id, COALESCE(p.name, ''), COALESCE(l.status, ''), sp.network, sp.status,
		       COALESCE(sp.url, ''), sp.attempts, COALESCE(sp.last_error, ''), sp.next_attempt_at, sp.posted_at,
		       sp.delete_requested_at, COALESCE(sp.delete_reason, ''), sp.deleted_at, sp.created_at, sp.in_doubt_at
		FROM social_posts sp LEFT JOIN listings l ON l.id = sp.listing_id LEFT JOIN products p ON p.id = l.product_id
		WHERE ($1 = '' OR sp.status = $1)
		ORDER BY sp.created_at DESC, sp.id LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.AdminSocialPost{}
	for rows.Next() {
		var p models.AdminSocialPost
		if err := rows.Scan(&p.ID, &p.ListingID, &p.ListingName, &p.ListingStatus, &p.Network, &p.Status, &p.URL,
			&p.Attempts, &p.LastError, &p.NextAttemptAt, &p.PostedAt, &p.DeleteRequestedAt, &p.DeleteReason, &p.DeletedAt, &p.CreatedAt, &p.InDoubtAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LockedSocialPost is a row locked for a staff action.
type LockedSocialPost struct {
	ID              uuid.UUID
	ListingID       *uuid.UUID
	Status          string
	ExternalID      *string
	DeleteRequested bool
}

// LockSocialPost locks one row. ErrNotFound when it doesn't exist.
func LockSocialPost(ctx context.Context, tx pgx.Tx, id uuid.UUID) (LockedSocialPost, error) {
	var p LockedSocialPost
	err := tx.QueryRow(ctx, `SELECT id, listing_id, status, external_id, delete_requested_at IS NOT NULL
		FROM social_posts WHERE id = $1 FOR UPDATE`, id).
		Scan(&p.ID, &p.ListingID, &p.Status, &p.ExternalID, &p.DeleteRequested)
	return p, translate(err)
}

// RetrySocialPost makes a failed row due now with fresh attempts: a post goes
// back to pending, a failed deletion back to posted with its request.
func RetrySocialPost(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET
		status = CASE WHEN external_id IS NULL THEN 'pending' ELSE 'posted' END,
		attempts = 0, next_attempt_at = now(), lease_until = NULL, publish_attempt_id = NULL,
		publish_started_at = NULL, in_doubt_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'failed'`, id)
	return err
}

// RequestSocialPostDeletion asks the poster to take one live post down.
func RequestSocialPostDeletion(ctx context.Context, db DBTX, id uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET delete_requested_at = now(), delete_reason = $2, attempts = 0,
		next_attempt_at = now(), last_error = NULL, updated_at = now()
		WHERE id = $1 AND status = 'posted' AND delete_requested_at IS NULL`, id, reason)
	return err
}
