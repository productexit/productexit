package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// GetChannelDetails loads a social channel's saved details.
func GetChannelDetails(ctx context.Context, db DBTX, productID uuid.UUID) (models.ChannelDetails, error) {
	var d models.ChannelDetails
	err := db.QueryRow(ctx, `
		SELECT platform, channel_url, niche, subscribers, monthly_views, monetized, brand_account, active_strikes,
		       content_notes, monthly_revenue_cents, monthly_profit_cents
		  FROM channel_details WHERE product_id = $1`, productID).
		Scan(&d.Platform, &d.ChannelURL, &d.Niche, &d.Subscribers, &d.MonthlyViews, &d.Monetized, &d.BrandAccount, &d.ActiveStrikes,
			&d.ContentNotes, &d.MonthlyRevenueCents, &d.MonthlyProfitCents)
	return d, translate(err)
}

// SaveChannelDetails creates or replaces a social channel's details.
func SaveChannelDetails(ctx context.Context, db DBTX, productID uuid.UUID, d models.ChannelDetails) error {
	_, err := db.Exec(ctx, `
		INSERT INTO channel_details (product_id, platform, channel_url, niche, subscribers, monthly_views, monetized,
		    brand_account, active_strikes, content_notes, monthly_revenue_cents, monthly_profit_cents)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (product_id) DO UPDATE SET platform = EXCLUDED.platform, channel_url = EXCLUDED.channel_url,
		    niche = EXCLUDED.niche, subscribers = EXCLUDED.subscribers, monthly_views = EXCLUDED.monthly_views,
		    monetized = EXCLUDED.monetized, brand_account = EXCLUDED.brand_account, active_strikes = EXCLUDED.active_strikes,
		    content_notes = EXCLUDED.content_notes, monthly_revenue_cents = EXCLUDED.monthly_revenue_cents,
		    monthly_profit_cents = EXCLUDED.monthly_profit_cents, updated_at = now()`,
		productID, d.Platform, d.ChannelURL, d.Niche, d.Subscribers, d.MonthlyViews, d.Monetized,
		d.BrandAccount, d.ActiveStrikes, d.ContentNotes, d.MonthlyRevenueCents, d.MonthlyProfitCents)
	return err
}

// ProductAssetType is what a product is (models.AssetTypes).
func ProductAssetType(ctx context.Context, db DBTX, productID uuid.UUID) (string, error) {
	var t string
	err := db.QueryRow(ctx, `SELECT asset_type FROM products WHERE id = $1`, productID).Scan(&t)
	return t, translate(err)
}

// channelReviewSellerSQL is who sent the revenue review rr of product p. A sale
// moves the product to the buyer, but the earlier reviews and their exports stay
// the seller's private data.
const channelReviewSellerSQL = `(CASE WHEN p.former_owner_id IS NOT NULL AND rr.submitted_at <= COALESCE(p.ownership_transferred_at, 'infinity')
	THEN p.former_owner_id ELSE p.owner_id END)`

// channelReviewColumns are a models.ChannelReview, for scanChannelReview.
const channelReviewColumns = `rr.id, rr.status, rr.monthly_revenue_cents, to_char(rr.period_from, 'YYYY-MM-DD'), to_char(rr.period_to, 'YYYY-MM-DD'),
	rr.submitted_at, rr.decided_at, rr.reason,
	COALESCE((SELECT jsonb_agg(jsonb_build_object('id', rf.id, 'fileName', rf.file_name, 'contentType', rf.content_type, 'sizeBytes', rf.size_bytes)
	                           ORDER BY rf.created_at, rf.file_name, rf.id)
	            FROM channel_revenue_files rf WHERE rf.review_id = rr.id), '[]'::jsonb)`

func channelReviewDest(r *models.ChannelReview) []any {
	return []any{&r.ID, &r.Status, &r.MonthlyRevenueCents, &r.PeriodFrom, &r.PeriodTo, &r.SubmittedAt, &r.DecidedAt, &r.Reason, &r.Files}
}

// LatestChannelReview is the newest revenue review sellerID sent for the
// product. ErrNotFound when they sent none, so a buyer never gets the seller's.
func LatestChannelReview(ctx context.Context, db DBTX, productID, sellerID uuid.UUID) (models.ChannelReview, error) {
	var r models.ChannelReview
	err := db.QueryRow(ctx, `SELECT `+channelReviewColumns+`
		  FROM channel_revenue_reviews rr JOIN products p ON p.id = rr.product_id
		 WHERE rr.product_id = $1 AND `+channelReviewSellerSQL+` = $2
		 ORDER BY rr.submitted_at DESC, rr.id LIMIT 1`, productID, sellerID).Scan(channelReviewDest(&r)...)
	return r, translate(err)
}

// NewChannelReview is a revenue review the seller sends. The link and revenue
// are copied from the saved details, so staff decide on fixed figures.
type NewChannelReview struct {
	ProductID  uuid.UUID
	Details    models.ChannelDetails
	PeriodFrom time.Time
	PeriodTo   time.Time
	Files      []NewAttachment
}

// CreateChannelReview stores a pending review and its files. ErrConflict when
// one is already pending.
func CreateChannelReview(ctx context.Context, db DBTX, n NewChannelReview) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO channel_revenue_reviews (product_id, channel_url, monthly_revenue_cents, period_from, period_to)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (product_id) WHERE status = 'pending' DO NOTHING RETURNING id`,
		n.ProductID, n.Details.ChannelURL, n.Details.MonthlyRevenueCents, n.PeriodFrom, n.PeriodTo).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, ErrConflict
	}
	if err != nil {
		return id, translate(err)
	}
	for _, f := range n.Files {
		if _, err := db.Exec(ctx, `
			INSERT INTO channel_revenue_files (review_id, file_name, content_type, size_bytes, body) VALUES ($1, $2, $3, $4, $5)`,
			id, f.Filename, f.ContentType, len(f.Data), f.Data); err != nil {
			return id, err
		}
	}
	return id, nil
}

// WithdrawChannelReview ends the product's pending review. It reports false when none is pending.
func WithdrawChannelReview(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE channel_revenue_reviews SET status = 'withdrawn' WHERE product_id = $1 AND status = 'pending'`, productID)
	return tag.RowsAffected() > 0, err
}

// SupersedeChannelReviews ends every review of figures the seller has just
// changed: a pending one is withdrawn, an approved one no longer counts.
func SupersedeChannelReviews(ctx context.Context, db DBTX, productID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE channel_revenue_reviews SET status = CASE status WHEN 'pending' THEN 'withdrawn' ELSE 'superseded' END
		 WHERE product_id = $1 AND status IN ('pending', 'approved')`, productID)
	return err
}

// ChannelReviewForDecision is a locked review and who hears about the decision.
type ChannelReviewForDecision struct {
	ID          uuid.UUID
	Status      string
	ProductID   uuid.UUID
	ProductName string
	SellerID    uuid.UUID
}

// LockChannelReview locks a revenue review for a decision.
func LockChannelReview(ctx context.Context, db DBTX, id uuid.UUID) (ChannelReviewForDecision, error) {
	var r ChannelReviewForDecision
	err := db.QueryRow(ctx, `
		SELECT rr.id, rr.status, p.id, p.name, `+channelReviewSellerSQL+`
		  FROM channel_revenue_reviews rr JOIN products p ON p.id = rr.product_id
		 WHERE rr.id = $1 FOR UPDATE OF rr`, id).Scan(&r.ID, &r.Status, &r.ProductID, &r.ProductName, &r.SellerID)
	return r, translate(err)
}

// DecideChannelReview records an admin's decision on a locked, pending review.
// Declining newer exports also ends an earlier approval of the product, so a
// listing never keeps "reviewed by staff" for revenue staff now doubt.
func DecideChannelReview(ctx context.Context, db DBTX, id, adminID uuid.UUID, status, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE channel_revenue_reviews SET status = $2, decided_at = now(), decided_by = $3, reason = $4 WHERE id = $1`,
		id, status, adminID, reason)
	if err != nil || status != models.ChannelReviewDeclined {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE channel_revenue_reviews SET status = 'superseded'
		 WHERE status = 'approved' AND product_id = (SELECT product_id FROM channel_revenue_reviews WHERE id = $1)`, id)
	return err
}

const adminChannelReviewSelect = `
	SELECT ` + channelReviewColumns + `, p.id, p.name, rr.channel_url,
	       COALESCE((SELECT l.currency FROM listings l WHERE l.product_id = p.id ORDER BY l.created_at DESC LIMIT 1), 'USD'),
	       u.id, u.display_name, u.email,
	       (SELECT count(*)::int FROM channel_details o WHERE o.product_id <> p.id AND lower(o.channel_url) = lower(rr.channel_url))
	  FROM channel_revenue_reviews rr
	  JOIN products p ON p.id = rr.product_id
	  JOIN users u ON u.id = ` + channelReviewSellerSQL

func adminChannelReviewDest(r *models.AdminChannelReview) []any {
	return append(channelReviewDest(&r.ChannelReview), &r.ProductID, &r.ProductName, &r.ChannelURL, &r.Currency,
		&r.SellerID, &r.SellerName, &r.SellerEmail, &r.OtherProducts)
}

// AdminChannelReviews lists reviews with one status: the longest waiting first
// while pending, else the latest decision first.
func AdminChannelReviews(ctx context.Context, db DBTX, status string) ([]models.AdminChannelReview, error) {
	rows, err := db.Query(ctx, adminChannelReviewSelect+`
		 WHERE rr.status = $1 ORDER BY rr.decided_at DESC NULLS LAST, rr.submitted_at, rr.id LIMIT 200`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.AdminChannelReview{}
	for rows.Next() {
		var r models.AdminChannelReview
		if err := rows.Scan(adminChannelReviewDest(&r)...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminChannelReview loads one review for staff.
func AdminChannelReview(ctx context.Context, db DBTX, id uuid.UUID) (models.AdminChannelReview, error) {
	var r models.AdminChannelReview
	err := db.QueryRow(ctx, adminChannelReviewSelect+` WHERE rr.id = $1`, id).Scan(adminChannelReviewDest(&r)...)
	return r, translate(err)
}

// ChannelReviewFile loads one uploaded export. Only staff may be served it.
func ChannelReviewFile(ctx context.Context, db DBTX, reviewID, fileID uuid.UUID) (NewAttachment, error) {
	var f NewAttachment
	err := db.QueryRow(ctx, `SELECT file_name, content_type, body FROM channel_revenue_files WHERE id = $1 AND review_id = $2`, fileID, reviewID).
		Scan(&f.Filename, &f.ContentType, &f.Data)
	return f, translate(err)
}

// ChannelFilesForExport returns the revenue exports the owner uploaded,
// including for a channel they have since sold.
func ChannelFilesForExport(ctx context.Context, db DBTX, userID uuid.UUID) ([]ExportAttachment, error) {
	return queryAttachments(ctx, db, `
		SELECT f.id, f.file_name, f.content_type, f.body FROM channel_revenue_files f
		  JOIN channel_revenue_reviews rr ON rr.id = f.review_id
		  JOIN products p ON p.id = rr.product_id
		 WHERE `+channelReviewSellerSQL+` = $1 ORDER BY f.created_at, f.id`, userID)
}
