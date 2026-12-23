package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// A review counts toward a rating only once published and not hidden by staff.
const visibleReviewSQL = `published_at IS NOT NULL AND hidden_at IS NULL`

// ratingAvgSQL and ratingCountSQL are scalar subqueries over the visible
// reviews of the user in expression user.
func ratingAvgSQL(user string) string {
	return `(SELECT round(avg(rating)::numeric, 1)::float8 FROM deal_reviews WHERE reviewee_id = ` + user + ` AND ` + visibleReviewSQL + `)`
}

func ratingCountSQL(user string) string {
	return `(SELECT count(*)::int FROM deal_reviews WHERE reviewee_id = ` + user + ` AND ` + visibleReviewSQL + `)`
}

// ReviewDeal is the part of a deal a review needs.
type ReviewDeal struct {
	ID          uuid.UUID
	BuyerID     uuid.UUID
	SellerID    uuid.UUID
	BuyerName   string
	SellerName  string
	Status      string
	CompletedAt *time.Time
}

// GetReviewDeal loads a deal. lock takes a row lock, so two parties submitting
// at once see each other's review.
func GetReviewDeal(ctx context.Context, db DBTX, dealID uuid.UUID, lock bool) (ReviewDeal, error) {
	q := `SELECT d.id, d.buyer_id, d.seller_id, b.display_name, s.display_name, d.status, d.completed_at
		FROM deals d JOIN users b ON b.id = d.buyer_id JOIN users s ON s.id = d.seller_id WHERE d.id = $1`
	if lock {
		q += ` FOR UPDATE OF d`
	}
	var d ReviewDeal
	err := db.QueryRow(ctx, q, dealID).Scan(&d.ID, &d.BuyerID, &d.SellerID, &d.BuyerName, &d.SellerName, &d.Status, &d.CompletedAt)
	return d, translate(err)
}

// NewReview is a review to store.
type NewReview struct {
	DealID, ReviewerID, RevieweeID uuid.UUID
	Rating                         int
	Accuracy, Handover             *int
	Communication                  int
	Body                           string
}

// InsertReview stores a review, unpublished. ErrConflict means this reviewer already reviewed the deal.
func InsertReview(ctx context.Context, db DBTX, r NewReview) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO deal_reviews (deal_id, reviewer_id, reviewee_id, rating, accuracy, communication, handover, body)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		r.DealID, r.ReviewerID, r.RevieweeID, r.Rating, r.Accuracy, r.Communication, r.Handover, r.Body).Scan(&id)
	return id, translate(err)
}

// PublishedReview is a review that just went public.
type PublishedReview struct {
	ID         uuid.UUID
	DealID     uuid.UUID
	RevieweeID uuid.UUID
}

func scanPublished(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]PublishedReview, error) {
	defer rows.Close()
	var out []PublishedReview
	for rows.Next() {
		var p PublishedReview
		if err := rows.Scan(&p.ID, &p.DealID, &p.RevieweeID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PublishDealReviews publishes every unpublished review of a deal at once.
func PublishDealReviews(ctx context.Context, db DBTX, dealID uuid.UUID) ([]PublishedReview, error) {
	rows, err := db.Query(ctx, `
		UPDATE deal_reviews SET published_at = now() WHERE deal_id = $1 AND published_at IS NULL
		RETURNING id, deal_id, reviewee_id`, dealID)
	if err != nil {
		return nil, err
	}
	return scanPublished(rows)
}

// ReviewsDueToPublish lists the sealed reviews submitted at or before cutoff.
func ReviewsDueToPublish(ctx context.Context, db DBTX, cutoff time.Time) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT id FROM deal_reviews WHERE published_at IS NULL AND created_at <= $1 ORDER BY created_at, id`, cutoff)
	if err != nil {
		return nil, err
	}
	return collectUUIDs(rows)
}

// PublishReview publishes one sealed review. It returns nothing when the
// review is already public.
func PublishReview(ctx context.Context, db DBTX, id uuid.UUID) ([]PublishedReview, error) {
	rows, err := db.Query(ctx, `
		UPDATE deal_reviews SET published_at = now() WHERE id = $1 AND published_at IS NULL
		RETURNING id, deal_id, reviewee_id`, id)
	if err != nil {
		return nil, err
	}
	return scanPublished(rows)
}

const reviewSelect = `
	SELECT r.id, r.deal_id, r.reviewer_id, rv.display_name, rv.avatar_file, rv.updated_at,
	       CASE WHEN r.reviewer_id = d.buyer_id THEN 'buyer' ELSE 'seller' END,
	       r.reviewee_id, r.rating, r.accuracy, r.communication, r.handover, r.body,
	       r.created_at, r.published_at, r.reply_body, r.replied_at, r.hidden_at IS NOT NULL,
	       p.name, p.asset_type, p.category, ` + `(p.nda_mode <> 'none' AND 'identity' = ANY(p.nda_hidden))` + `
	FROM deal_reviews r
	JOIN deals d ON d.id = r.deal_id
	JOIN listings l ON l.id = d.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users rv ON rv.id = r.reviewer_id`

type rowScanner interface{ Scan(...any) error }

func scanReview(row rowScanner) (models.Review, error) {
	var r models.Review
	var avatar, replyBody, name, assetType, category string
	var avatarUpdated time.Time
	var repliedAt *time.Time
	var hides bool
	err := row.Scan(&r.ID, &r.DealID, &r.ReviewerID, &r.ReviewerName, &avatar, &avatarUpdated, &r.ReviewerRole,
		&r.RevieweeID, &r.Rating, &r.Accuracy, &r.Communication, &r.Handover, &r.Body,
		&r.CreatedAt, &r.PublishedAt, &replyBody, &repliedAt, &r.Hidden, &name, &assetType, &category, &hides)
	if err != nil {
		return r, translate(err)
	}
	r.ReviewerAvatarURL = models.AvatarURL(r.ReviewerID, avatar, avatarUpdated)
	if replyBody != "" && repliedAt != nil {
		r.Reply = &models.ReviewReply{Body: replyBody, CreatedAt: *repliedAt}
	}
	r.ListingName = name
	if hides {
		r.ListingName = models.HiddenListingName(assetType, category)
	}
	return r, nil
}

// GetReview loads one review by id.
func GetReview(ctx context.Context, db DBTX, id uuid.UUID) (models.Review, error) {
	return scanReview(db.QueryRow(ctx, reviewSelect+` WHERE r.id = $1`, id))
}

// LockReview loads a review's participants under a row lock.
func LockReview(ctx context.Context, db DBTX, id uuid.UUID) (reviewerID, revieweeID uuid.UUID, published bool, err error) {
	var at *time.Time
	err = db.QueryRow(ctx, `SELECT reviewer_id, reviewee_id, published_at FROM deal_reviews WHERE id = $1 FOR UPDATE`, id).
		Scan(&reviewerID, &revieweeID, &at)
	return reviewerID, revieweeID, at != nil, translate(err)
}

// DealReviewsBy returns the review one reviewer wrote on a deal, nil if none.
func DealReviewBy(ctx context.Context, db DBTX, dealID, reviewerID uuid.UUID) (*models.Review, error) {
	r, err := scanReview(db.QueryRow(ctx, reviewSelect+` WHERE r.deal_id = $1 AND r.reviewer_id = $2`, dealID, reviewerID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// SetReviewReply stores the reviewee's reply. It reports false when one exists.
func SetReviewReply(ctx context.Context, db DBTX, id uuid.UUID, body string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE deal_reviews SET reply_body = $2, replied_at = now() WHERE id = $1 AND replied_at IS NULL`, id, body)
	return tag.RowsAffected() == 1, err
}

// InsertReviewReport records a report. ErrConflict means this person already reported it.
func InsertReviewReport(ctx context.Context, db DBTX, reviewID, reporterID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `INSERT INTO deal_review_reports (review_id, reporter_id, reason) VALUES ($1, $2, $3)`,
		reviewID, reporterID, reason)
	return translate(err)
}

// ProfileReviews lists a user's visible reviews, newest first.
func ProfileReviews(ctx context.Context, db DBTX, userID uuid.UUID, limit int) ([]models.Review, error) {
	rows, err := db.Query(ctx, reviewSelect+` WHERE r.reviewee_id = $1 AND r.published_at IS NOT NULL AND r.hidden_at IS NULL
		ORDER BY r.published_at DESC, r.id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Review{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ProfileReviewsAfter lists a user's visible reviews, newest first, starting
// after the keyset (publishedAt, id) when after is set. It uses the same
// visibility rule and listing-name mask as ProfileReviews.
func ProfileReviewsAfter(ctx context.Context, db DBTX, userID uuid.UUID, limit int, afterAt time.Time, afterID uuid.UUID, after bool) ([]models.Review, error) {
	q := reviewSelect + ` WHERE r.reviewee_id = $1 AND r.` + visibleReviewSQL
	args := []any{userID, limit}
	if after {
		q += ` AND (r.published_at, r.id) < ($3, $4)`
		args = append(args, afterAt, afterID)
	}
	rows, err := db.Query(ctx, q+` ORDER BY r.published_at DESC, r.id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Review{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UserTrackRecord computes a profile's deal history, ratings and response time.
func UserTrackRecord(ctx context.Context, db DBTX, userID uuid.UUID) (models.TrackRecord, error) {
	t := models.TrackRecord{RecentDeals: []models.DealRef{}}
	var volumes map[string]int64 // cents per currency
	err := db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE buyer_id = $1)::int, count(*) FILTER (WHERE seller_id = $1)::int,
		       (SELECT COALESCE(jsonb_object_agg(v.currency, v.cents), '{}') FROM (
		           SELECT currency, sum(amount_cents)::bigint AS cents FROM deals
		           WHERE status = 'completed' AND (buyer_id = $1 OR seller_id = $1) GROUP BY currency) v)
		FROM deals WHERE status = 'completed' AND (buyer_id = $1 OR seller_id = $1)`, userID).
		Scan(&t.DealsAsBuyer, &t.DealsAsSeller, &volumes)
	if err != nil {
		return t, err
	}
	// The bands are in US dollars. A currency with no exchange rate is left out,
	// so the band can understate the volume but never overstate it.
	var volume int64
	for currency, cents := range volumes {
		usd, ok, err := USDCents(ctx, db, cents, currency)
		if err != nil {
			return t, err
		}
		if ok {
			volume += usd
		}
	}
	t.VolumeBand = models.VolumeBand(volume)

	err = db.QueryRow(ctx, `
		SELECT count(*)::int,
		       round(avg(rating)::numeric, 1)::float8, round(avg(accuracy)::numeric, 1)::float8,
		       round(avg(communication)::numeric, 1)::float8, round(avg(handover)::numeric, 1)::float8
		FROM deal_reviews WHERE reviewee_id = $1 AND `+visibleReviewSQL, userID).
		Scan(&t.RatingCount, &t.RatingAverage, &t.AccuracyAverage, &t.CommunicationAverage, &t.HandoverAverage)
	if err != nil {
		return t, err
	}

	// Median time from a buyer's first message to the seller's first reply, over inquiries from the last 90 days.
	var median *float64
	err = db.QueryRow(ctx, `
		WITH asked AS (
		  SELECT c.id, c.seller_id, min(m.created_at) AS asked_at
		  FROM conversations c
		  JOIN conversation_messages m ON m.conversation_id = c.id AND m.sender_id = c.buyer_id AND m.removed_at IS NULL
		  WHERE c.seller_id = $1
		  GROUP BY c.id, c.seller_id
		  HAVING min(m.created_at) >= now() - interval '90 days'
		), answered AS (
		  SELECT a.asked_at, min(m.created_at) AS replied_at
		  FROM asked a
		  JOIN conversation_messages m ON m.conversation_id = a.id AND m.sender_id = a.seller_id
		       AND m.removed_at IS NULL AND m.created_at > a.asked_at
		  GROUP BY a.id, a.asked_at
		)
		SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM replied_at - asked_at))::float8 FROM answered`, userID).
		Scan(&median)
	if err != nil {
		return t, err
	}
	if median != nil {
		s := int(*median + 0.5)
		t.MedianResponseSeconds = &s
	}

	rows, err := db.Query(ctx, `
		SELECT p.name, p.asset_type, p.category, (p.nda_mode <> 'none' AND 'identity' = ANY(p.nda_hidden)),
		       CASE WHEN d.buyer_id = $1 THEN 'buyer' ELSE 'seller' END, d.completed_at
		FROM deals d JOIN listings l ON l.id = d.listing_id JOIN products p ON p.id = l.product_id
		WHERE d.status = 'completed' AND d.completed_at IS NOT NULL AND (d.buyer_id = $1 OR d.seller_id = $1)
		ORDER BY d.completed_at DESC LIMIT 10`, userID)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref models.DealRef
		var assetType, category string
		var hides bool
		if err := rows.Scan(&ref.ListingName, &assetType, &category, &hides, &ref.Role, &ref.CompletedAt); err != nil {
			return t, err
		}
		if hides {
			ref.ListingName = models.HiddenListingName(assetType, category)
		}
		t.RecentDeals = append(t.RecentDeals, ref)
	}
	return t, rows.Err()
}

// ReviewReminderTarget is a party who hasn't reviewed a deal completed a week ago.
type ReviewReminderTarget struct {
	DealID      uuid.UUID
	Role        string
	CompletedAt time.Time
}

// ReviewReminderTargets lists parties to remind: deals completed at least
// `after` ago whose review window (`window`) is still open, and who haven't
// been reminded yet (the reminder's outbox row, written once per deal and role).
func ReviewReminderTargets(ctx context.Context, db DBTX, after, window time.Duration, limit int) ([]ReviewReminderTarget, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, p.role, d.completed_at
		FROM deals d
		CROSS JOIN LATERAL (VALUES ('buyer', d.buyer_id), ('seller', d.seller_id)) AS p(role, uid)
		WHERE d.status = 'completed' AND d.completed_at <= now() - make_interval(secs => $1)
		  AND d.completed_at > now() - make_interval(secs => $2)
		  AND NOT EXISTS (SELECT 1 FROM deal_reviews r WHERE r.deal_id = d.id AND r.reviewer_id = p.uid)
		  AND NOT EXISTS (SELECT 1 FROM email_outbox o WHERE o.dedupe_key = 'deal_review_reminder:' || d.id || ':' || p.role)
		ORDER BY d.completed_at LIMIT $3`, after.Seconds(), window.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReviewReminderTarget
	for rows.Next() {
		var t ReviewReminderTarget
		if err := rows.Scan(&t.DealID, &t.Role, &t.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OpenReviewReportCount counts reported reviews nobody has decided on.
func OpenReviewReportCount(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(DISTINCT review_id)::int FROM deal_review_reports WHERE status = 'open'`).Scan(&n)
	return n, err
}

// ReportedReviewIDs lists reviews with reports in the given status, oldest report first.
func ReportedReviewIDs(ctx context.Context, db DBTX, status string, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT review_id FROM deal_review_reports WHERE status = $1
		GROUP BY review_id ORDER BY min(created_at) LIMIT $2`, status, limit)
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

// ReviewReports loads the reports on one review in a status.
func ReviewReports(ctx context.Context, db DBTX, reviewID uuid.UUID, status string) ([]models.ReviewReportEntry, error) {
	rows, err := db.Query(ctx, `
		SELECT u.display_name, r.reason, r.created_at FROM deal_review_reports r
		JOIN users u ON u.id = r.reporter_id WHERE r.review_id = $1 AND r.status = $2 ORDER BY r.created_at`, reviewID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ReviewReportEntry{}
	for rows.Next() {
		var e models.ReviewReportEntry
		if err := rows.Scan(&e.ReporterName, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ReviewModeration is a review's hidden state and who it is about.
func ReviewHiddenReason(ctx context.Context, db DBTX, id uuid.UUID) (reason, revieweeName string, err error) {
	err = db.QueryRow(ctx, `SELECT r.hidden_reason, u.display_name FROM deal_reviews r JOIN users u ON u.id = r.reviewee_id WHERE r.id = $1`, id).
		Scan(&reason, &revieweeName)
	return reason, revieweeName, translate(err)
}

// SetReviewHidden hides a review (with a reason) or shows it again.
func SetReviewHidden(ctx context.Context, db DBTX, id, staffID uuid.UUID, hidden bool, reason string) error {
	var err error
	if hidden {
		_, err = db.Exec(ctx, `UPDATE deal_reviews SET hidden_at = now(), hidden_by = $2, hidden_reason = $3 WHERE id = $1`, id, staffID, reason)
	} else {
		_, err = db.Exec(ctx, `UPDATE deal_reviews SET hidden_at = NULL, hidden_by = NULL, hidden_reason = '' WHERE id = $1`, id)
	}
	return err
}

// CloseReviewReports closes every open report on a review and returns the reporters.
func CloseReviewReports(ctx context.Context, db DBTX, reviewID, staffID uuid.UUID, action string) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		UPDATE deal_review_reports SET status = 'closed', action = $3, resolved_by = $2, resolved_at = now()
		WHERE review_id = $1 AND status = 'open' RETURNING reporter_id`, reviewID, staffID, action)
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
