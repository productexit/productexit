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

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SocialJob is a claimed row: a post to publish, or (Delete) one to take down.
type SocialJob struct {
	ID         uuid.UUID
	ListingID  *uuid.UUID
	Network    string
	ExternalID string
	Attempts   int
	Delete     bool
}

// ClaimSocialJob locks one due row in tx: a pending post on a network in
// post, or a requested deletion on a network in del. ErrNotFound when none.
func ClaimSocialJob(ctx context.Context, tx pgx.Tx, post, del []string, only []uuid.UUID) (SocialJob, error) {
	var j SocialJob
	var ext *string
	err := tx.QueryRow(ctx, `
		SELECT id, listing_id, network, external_id, attempts, status = 'posted'
		FROM social_posts
		WHERE next_attempt_at <= now()
		  AND ((status = 'pending' AND network = ANY($1::text[]))
		       OR (status = 'posted' AND delete_requested_at IS NOT NULL AND network = ANY($2::text[])))
		  AND ($3::uuid[] IS NULL OR listing_id = ANY($3))
		ORDER BY next_attempt_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`, nonNil(post), nonNil(del), only).
		Scan(&j.ID, &j.ListingID, &j.Network, &ext, &j.Attempts, &j.Delete)
	if ext != nil {
		j.ExternalID = *ext
	}
	return j, translate(err)
}

// SocialListingEligible re-checks a pending post's listing under the lock.
func SocialListingEligible(ctx context.Context, db DBTX, listingID uuid.UUID, plans []string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT `+socialEligibleSQL("$2")+` FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1`, listingID, nonNil(plans)).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// MarkSocialPosted records a published post.
func MarkSocialPosted(ctx context.Context, db DBTX, id uuid.UUID, externalID, url, contentHash string, shown []string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'posted', external_id = $2, url = $3, content_hash = $4,
		shown_sections = $5, posted_at = now(), checked_at = now(), attempts = 0, last_error = NULL, updated_at = now()
		WHERE id = $1`, id, externalID, url, contentHash, nonNil(shown))
	return err
}

// MarkSocialDeleted records that the post is gone from the network.
func MarkSocialDeleted(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'deleted', deleted_at = now(), last_error = NULL, updated_at = now()
		WHERE id = $1`, id)
	return err
}

// MarkSocialSkipped closes a row that was never posted.
func MarkSocialSkipped(ctx context.Context, db DBTX, id uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'skipped', delete_reason = NULLIF($2, ''), updated_at = now()
		WHERE id = $1`, id, reason)
	return err
}

// RecordSocialFailure counts a failed attempt. next nil marks the row failed;
// a failed deletion keeps its external id and request so staff can retry it.
func RecordSocialFailure(ctx context.Context, db DBTX, id uuid.UUID, msg string, next *time.Time) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET attempts = attempts + 1, last_error = $2,
		status = CASE WHEN $3::timestamptz IS NULL THEN 'failed' ELSE status END,
		next_attempt_at = COALESCE($3, next_attempt_at), updated_at = now()
		WHERE id = $1`, id, msg, next)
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
	_, err := db.Exec(ctx, `UPDATE social_posts SET status = 'skipped', delete_reason = $2, updated_at = now()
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

// SocialMaskCandidate is a live post whose listing changed after it was last checked.
type SocialMaskCandidate struct {
	ID          uuid.UUID
	ListingID   uuid.UUID
	ContentHash string
	Shown       []string
}

// SocialMaskCandidates returns live posts whose listing or product changed
// since the post was published or last compared.
func SocialMaskCandidates(ctx context.Context, db DBTX, only []uuid.UUID, limit int) ([]SocialMaskCandidate, error) {
	rows, err := db.Query(ctx, `
		SELECT sp.id, sp.listing_id, COALESCE(sp.content_hash, ''), sp.shown_sections
		FROM social_posts sp JOIN listings l ON l.id = sp.listing_id JOIN products p ON p.id = l.product_id
		WHERE sp.status = 'posted' AND sp.delete_requested_at IS NULL
		  AND GREATEST(p.updated_at, l.updated_at) > COALESCE(sp.checked_at, sp.posted_at)
		  AND ($1::uuid[] IS NULL OR sp.listing_id = ANY($1))
		ORDER BY sp.checked_at NULLS FIRST LIMIT $2`, only, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SocialMaskCandidate
	for rows.Next() {
		var c SocialMaskCandidate
		if err := rows.Scan(&c.ID, &c.ListingID, &c.ContentHash, &c.Shown); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MarkSocialChecked records a comparison. deleteReason non-empty requests the
// post's deletion.
func MarkSocialChecked(ctx context.Context, db DBTX, id uuid.UUID, deleteReason string) error {
	_, err := db.Exec(ctx, `UPDATE social_posts SET checked_at = now(),
		delete_requested_at = CASE WHEN $2 <> '' THEN now() ELSE delete_requested_at END,
		attempts = CASE WHEN $2 <> '' THEN 0 ELSE attempts END,
		next_attempt_at = CASE WHEN $2 <> '' THEN now() ELSE next_attempt_at END,
		delete_reason = CASE WHEN $2 <> '' THEN $2 ELSE delete_reason END,
		updated_at = now()
		WHERE id = $1 AND status = 'posted' AND delete_requested_at IS NULL`, id, deleteReason)
	return err
}

// AdminSocialPosts lists recent posts, newest first. status empty means all.
func AdminSocialPosts(ctx context.Context, db DBTX, status string, limit int) ([]models.AdminSocialPost, error) {
	rows, err := db.Query(ctx, `
		SELECT sp.id, sp.listing_id, COALESCE(p.name, ''), COALESCE(l.status, ''), sp.network, sp.status,
		       COALESCE(sp.url, ''), sp.attempts, COALESCE(sp.last_error, ''), sp.next_attempt_at, sp.posted_at,
		       sp.delete_requested_at, COALESCE(sp.delete_reason, ''), sp.deleted_at, sp.created_at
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
			&p.Attempts, &p.LastError, &p.NextAttemptAt, &p.PostedAt, &p.DeleteRequestedAt, &p.DeleteReason, &p.DeletedAt, &p.CreatedAt); err != nil {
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
		attempts = 0, next_attempt_at = now(), updated_at = now()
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
