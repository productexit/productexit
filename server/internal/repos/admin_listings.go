package repos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// AdminListingFilter narrows the staff listing table.
type AdminListingFilter struct {
	Status   string
	Query    string
	SellerID *uuid.UUID
	Flagged  bool
	Cursor   string
	Limit    int
	Sort     AdminSort // zero = newest first
}

func encodeCursor(t time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(c string) (time.Time, uuid.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	ts, idStr, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, false
	}
	t, err1 := time.Parse(time.RFC3339Nano, ts)
	id, err2 := uuid.Parse(idStr)
	return t, id, err1 == nil && err2 == nil
}

const adminListingSelect = `
	SELECT l.id, p.id, p.name, u.id, u.display_name, l.status, l.listing_type, l.asking_price_cents, l.currency,
	       l.published_at, l.submitted_at, l.created_at,
	       (SELECT count(*)::int FROM offers o WHERE o.listing_id = l.id),
	       (SELECT count(*)::int FROM listing_flags f WHERE f.listing_id = l.id AND f.status = 'open'),
	       COALESCE((SELECT array_agg(v.kind ORDER BY v.kind) FROM product_verifications v
	                 WHERE v.product_id = p.id AND v.status = 'passed'), '{}')
	FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id`

func scanAdminListing(row interface{ Scan(...any) error }, l *models.AdminListingRow) error {
	err := row.Scan(&l.ID, &l.ProductID, &l.Name, &l.SellerID, &l.SellerName, &l.Status, &l.ListingType,
		&l.AskingPriceCents, &l.Currency, &l.PublishedAt, &l.SubmittedAt, &l.CreatedAt,
		&l.OfferCount, &l.OpenFlags, &l.Verifications)
	l.Currency = strings.TrimSpace(l.Currency)
	return err
}

// AdminListings pages through every listing in any state, newest first
// unless f.Sort names a column.
func AdminListings(ctx context.Context, db DBTX, f AdminListingFilter) (models.AdminListingPage, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Status != "" {
		add("l.status = ?", f.Status)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+escapeLike(q)+"%", q)
		n := len(args)
		conds = append(conds, fmt.Sprintf("(p.name ILIKE $%d OR u.display_name ILIKE $%d OR u.email ILIKE $%d OR l.id::text = $%d)", n-1, n-1, n-1, n))
	}
	if f.SellerID != nil {
		add("u.id = ?", *f.SellerID)
	}
	if f.Flagged {
		conds = append(conds, "EXISTS (SELECT 1 FROM listing_flags f WHERE f.listing_id = l.id AND f.status = 'open')")
	}
	sorted, offset := f.Sort.Column != "", 0
	if sorted {
		offset = decodeOffsetCursor(f.Cursor)
	} else if t, id, ok := decodeCursor(f.Cursor); ok {
		args = append(args, t, id)
		conds = append(conds, fmt.Sprintf("(l.created_at, l.id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	sql := adminListingSelect
	if len(conds) > 0 {
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, f.Limit+1, offset)
	sql += fmt.Sprintf(" ORDER BY %s LIMIT $%d OFFSET $%d",
		f.Sort.orderBy(adminListingSorts, "l.created_at DESC, l.id DESC"), len(args)-1, len(args))
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return models.AdminListingPage{}, err
	}
	defer rows.Close()
	page := models.AdminListingPage{Listings: []models.AdminListingRow{}}
	for rows.Next() {
		var l models.AdminListingRow
		if err := scanAdminListing(rows, &l); err != nil {
			return page, err
		}
		page.Listings = append(page.Listings, l)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Listings) > f.Limit {
		page.Listings = page.Listings[:f.Limit]
		if sorted {
			page.NextCursor = encodeOffsetCursor(offset + f.Limit)
		} else {
			last := page.Listings[f.Limit-1]
			page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
		}
	}
	return page, nil
}

// AdminListingDetail loads one listing with its related records.
func AdminListingDetail(ctx context.Context, db DBTX, id uuid.UUID) (models.AdminListingDetail, error) {
	var d models.AdminListingDetail
	row := db.QueryRow(ctx, adminListingSelect+` WHERE l.id = $1`, id)
	if err := scanAdminListing(row, &d.AdminListingRow); err != nil {
		return d, translate(err)
	}
	err := db.QueryRow(ctx, `
		SELECT p.tagline, p.description, p.category, COALESCE(p.website_url, ''), l.sale_reason,
		       l.removed_at, l.removal_reason, l.review_note, u.created_at, l.public_at,
		       (SELECT mrr_cents FROM product_metrics pm WHERE pm.product_id = p.id ORDER BY period DESC, (source = 'self_reported') LIMIT 1)
		FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id
		WHERE l.id = $1`, id).Scan(&d.Tagline, &d.Description, &d.Category, &d.WebsiteURL, &d.SaleReason,
		&d.RemovedAt, &d.RemovalReason, &d.ReviewNote, &d.SellerCreatedAt, &d.PublicAt, &d.MRRCents)
	if err != nil {
		return d, err
	}
	if d.Flags, err = ListingFlags(ctx, db, id); err != nil {
		return d, err
	}

	d.Offers = []models.AdminListingOffer{}
	rows, err := db.Query(ctx, `SELECT o.id, b.display_name, o.amount_cents, o.status, o.created_at
		FROM offers o JOIN users b ON b.id = o.buyer_id WHERE o.listing_id = $1 ORDER BY o.created_at DESC LIMIT 100`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var o models.AdminListingOffer
		if err := rows.Scan(&o.ID, &o.BuyerName, &o.AmountCents, &o.Status, &o.CreatedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.Offers = append(d.Offers, o)
	}
	rows.Close()

	d.Deals = []models.AdminListingDeal{}
	rows, err = db.Query(ctx, `SELECT d.id, d.number, d.status, d.amount_cents, b.display_name, d.created_at
		FROM deals d JOIN users b ON b.id = d.buyer_id WHERE d.listing_id = $1 ORDER BY d.created_at DESC`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var x models.AdminListingDeal
		var number int64
		if err := rows.Scan(&x.ID, &number, &x.Status, &x.AmountCents, &x.BuyerName, &x.CreatedAt); err != nil {
			rows.Close()
			return d, err
		}
		x.Reference = DealReference(number)
		d.Deals = append(d.Deals, x)
	}
	rows.Close()

	d.Signatures = []models.AdminListingSignature{}
	rows, err = db.Query(ctx, `SELECT s.id, u.display_name, s.status, s.signed_at
		FROM nda_signatures s JOIN users u ON u.id = s.signer_id WHERE s.listing_id = $1 ORDER BY s.signed_at DESC`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var x models.AdminListingSignature
		if err := rows.Scan(&x.ID, &x.SignerName, &x.Status, &x.SignedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.Signatures = append(d.Signatures, x)
	}
	rows.Close()

	d.History = []models.AuditEntry{}
	rows, err = db.Query(ctx, `SELECT a.action, COALESCE(u.display_name, 'System'), a.data, a.created_at
		FROM audit_log a LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.entity = 'listing' AND a.entity_id = $1 ORDER BY a.created_at DESC, a.id DESC LIMIT 100`, id.String())
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var e models.AuditEntry
		var raw []byte
		if err := rows.Scan(&e.Action, &e.ActorName, &raw, &e.CreatedAt); err != nil {
			return d, err
		}
		_ = json.Unmarshal(raw, &e.Data)
		d.History = append(d.History, e)
	}
	return d, rows.Err()
}

// ListingFlags lists a listing's flags, open ones first.
func ListingFlags(ctx context.Context, db DBTX, listingID uuid.UUID) ([]models.ListingFlag, error) {
	rows, err := db.Query(ctx, `
		SELECT f.id, f.listing_id, f.source, f.reason, f.detail, f.status, COALESCE(u.display_name, ''),
		       f.created_at, f.resolved_at, f.resolution_note
		FROM listing_flags f LEFT JOIN users u ON u.id = f.created_by
		WHERE f.listing_id = $1 ORDER BY (f.status = 'open') DESC, f.created_at DESC`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ListingFlag{}
	for rows.Next() {
		var f models.ListingFlag
		if err := rows.Scan(&f.ID, &f.ListingID, &f.Source, &f.Reason, &f.Detail, &f.Status, &f.ReporterName,
			&f.CreatedAt, &f.ResolvedAt, &f.ResolutionNote); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// InsertListingFlag adds a flag. It returns false when an equal one exists
// (the same user reporting again, or the same open automated signal).
func InsertListingFlag(ctx context.Context, db DBTX, listingID uuid.UUID, source, reason, detail string, by *uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO listing_flags (listing_id, source, reason, detail, created_by)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, listingID, source, reason, detail, by)
	return tag.RowsAffected() == 1, err
}

// ResolveListingFlag closes an open flag. It returns the flag's listing id, or
// ErrNotFound if the flag is missing or already closed.
func ResolveListingFlag(ctx context.Context, db DBTX, flagID, staffID uuid.UUID, status, note string) (uuid.UUID, error) {
	var listingID uuid.UUID
	err := db.QueryRow(ctx, `UPDATE listing_flags SET status = $3, resolved_by = $2, resolved_at = now(), resolution_note = $4
		WHERE id = $1 AND status = 'open' RETURNING listing_id`, flagID, staffID, status, note).Scan(&listingID)
	return listingID, translate(err)
}

// ListingModeration is the state moderation reads and changes.
type ListingModeration struct {
	ID          uuid.UUID
	ProductID   uuid.UUID
	ProductName string
	SellerID    uuid.UUID
	Status      string
	ListingType string
	AskingCents int64
	Currency    string // of AskingCents, and of the bids
}

// LockListingModeration loads a listing with a row lock.
func LockListingModeration(ctx context.Context, db DBTX, id uuid.UUID) (ListingModeration, error) {
	var l ListingModeration
	err := db.QueryRow(ctx, `
		SELECT l.id, l.product_id, p.name, p.owner_id, l.status, l.listing_type, l.asking_price_cents, l.currency
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1 FOR UPDATE OF l`, id).
		Scan(&l.ID, &l.ProductID, &l.ProductName, &l.SellerID, &l.Status, &l.ListingType, &l.AskingCents, &l.Currency)
	return l, translate(err)
}

// ListingInEarlyAccess reports whether a listing's public date is still ahead.
func ListingInEarlyAccess(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	var early bool
	err := db.QueryRow(ctx, `SELECT COALESCE(public_at > now(), false) FROM listings WHERE id = $1`, id).Scan(&early)
	return early, translate(err)
}

// SellerStanding is whether a listing's owner can have it on the market.
type SellerStanding struct {
	Deleted, DeletionScheduled, Suspended bool
}

// ListingSellerStanding loads the owner's state for a listing.
func ListingSellerStanding(ctx context.Context, db DBTX, id uuid.UUID) (SellerStanding, error) {
	var s SellerStanding
	err := db.QueryRow(ctx, `SELECT u.deleted_at IS NOT NULL, u.deletion_scheduled_for IS NOT NULL, u.suspended_at IS NOT NULL
		FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id WHERE l.id = $1`, id).
		Scan(&s.Deleted, &s.DeletionScheduled, &s.Suspended)
	return s, translate(err)
}

// MarkListingRemoved takes a listing off the marketplace. A zero staffID means
// the platform did it by itself.
func MarkListingRemoved(ctx context.Context, db DBTX, id, staffID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'removed', removed_at = now(), removal_reason = $3,
		    removed_by = NULLIF($2, '00000000-0000-0000-0000-000000000000'::uuid), updated_at = now()
		WHERE id = $1`, id, staffID, reason)
	return err
}

// MarkListingRestored returns a removed listing to draft.
func MarkListingRestored(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'draft', removed_at = NULL, removal_reason = '', removed_by = NULL,
		    suspension_removed_at = NULL, updated_at = now()
		WHERE id = $1`, id)
	return err
}

// SubmitListingForReview moves a draft to the review queue.
func SubmitListingForReview(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'pending_review', submitted_at = now(), review_note = '', updated_at = now()
		WHERE id = $1 AND status = 'draft'`, id)
	return err
}

// ApproveListing publishes a listing in review. An auction's clock starts now.
func ApproveListing(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'published', published_at = now(), updated_at = now(), review_note = '',
		    public_at = `+publicAtSQL+`, public_matched_at = NULL,
		    homepage_until = CASE WHEN plan_homepage_days > 0 THEN COALESCE(homepage_until,
		        (`+publicAtSQL+`) + make_interval(days => plan_homepage_days)) END,
		    requested_plan = '',
		    ends_at = CASE WHEN listing_type = 'auction' THEN now() + make_interval(days => auction_days) END
		WHERE id = $1 AND status = 'pending_review'`, id)
	return err
}

// TouchListingReview records an edit to a listing waiting for review, so an
// approval of the version before it is refused (ReviewedSubmission).
func TouchListingReview(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET submitted_at = clock_timestamp(), updated_at = now()
		WHERE id = $1 AND status = 'pending_review'`, id)
	return err
}

// ReviewedSubmission reports whether a listing in review is still as it was
// submitted (or last edited) at the given time.
func ReviewedSubmission(ctx context.Context, db DBTX, id uuid.UUID, submittedAt time.Time) (bool, error) {
	var same bool
	err := db.QueryRow(ctx, `SELECT submitted_at = $2 FROM listings WHERE id = $1 AND submitted_at IS NOT NULL`, id, submittedAt).Scan(&same)
	return same, translate(err)
}

// WithdrawListingFromReview returns a listing in review to draft at its
// seller's request.
func WithdrawListingFromReview(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'draft', updated_at = now()
		WHERE id = $1 AND status = 'pending_review'`, id)
	return err
}

// RequestListingChanges sends a listing in review back to draft with a note.
func RequestListingChanges(ctx context.Context, db DBTX, id uuid.UUID, note string) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'draft', review_note = $2, updated_at = now()
		WHERE id = $1 AND status = 'pending_review'`, id, note)
	return err
}

// DeclinePendingOffers declines every pending offer on a listing, paused ones
// included, and returns them.
func DeclinePendingOffers(ctx context.Context, db DBTX, listingID uuid.UUID) ([]OfferRow, error) {
	rows, err := db.Query(ctx, `UPDATE offers SET status = 'declined', decided_at = now(), paused_at = NULL
		WHERE listing_id = $1 AND status = 'pending' RETURNING id, listing_id, buyer_id, amount_cents, currency, status`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OfferRow
	for rows.Next() {
		var o OfferRow
		if err := rows.Scan(&o.ID, &o.ListingID, &o.BuyerID, &o.AmountCents, &o.Currency, &o.Status); err != nil {
			return nil, err
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	return out, rows.Err()
}

// ActiveDealOnListing returns the listing's deal that isn't cancelled or refunded.
func ActiveDealOnListing(ctx context.Context, db DBTX, listingID uuid.UUID) (id uuid.UUID, status string, err error) {
	err = db.QueryRow(ctx, `SELECT id, status FROM deals WHERE listing_id = $1 AND status NOT IN ('cancelled', 'refunded')
		FOR UPDATE`, listingID).Scan(&id, &status)
	return id, status, translate(err)
}

// CancelDeal marks a deal cancelled.
func CancelDeal(ctx context.Context, db DBTX, dealID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE deals SET status = 'cancelled', updated_at = now() WHERE id = $1`, dealID)
	return err
}

// SellerPublishedCount counts the seller's other listings that were ever published.
func SellerPublishedCount(ctx context.Context, db DBTX, sellerID, exceptListing uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM listings l JOIN products p ON p.id = l.product_id
		WHERE p.owner_id = $1 AND l.id <> $2 AND l.published_at IS NOT NULL`, sellerID, exceptListing).Scan(&n)
	return n, err
}

// ModerationSignals are the facts the automated flag rules compare.
type ModerationSignals struct {
	AssetType       string
	AskingCents     int64
	MRRCents        *int64 // latest, connector rows preferred
	SelfReportedMRR *int64
	ConnectorMRR    *int64
	WebsiteURL      string
	DomainVerified  bool
	SellerCreatedAt time.Time
}

// LoadModerationSignals gathers the inputs for the automated flag rules.
func LoadModerationSignals(ctx context.Context, db DBTX, listingID uuid.UUID) (ModerationSignals, error) {
	var s ModerationSignals
	err := db.QueryRow(ctx, `
		SELECT p.asset_type, l.asking_price_cents, COALESCE(p.website_url, ''), u.created_at,
		       COALESCE((SELECT v.status = 'passed' FROM product_verifications v WHERE v.product_id = p.id AND v.kind = 'domain'), false),
		       (SELECT mrr_cents FROM product_metrics pm WHERE pm.product_id = p.id ORDER BY period DESC, (source = 'self_reported') LIMIT 1),
		       (SELECT mrr_cents FROM product_metrics pm WHERE pm.product_id = p.id AND source = 'self_reported' ORDER BY period DESC LIMIT 1),
		       (SELECT mrr_cents FROM product_metrics pm WHERE pm.product_id = p.id AND source <> 'self_reported' ORDER BY period DESC LIMIT 1)
		FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id
		WHERE l.id = $1`, listingID).Scan(&s.AssetType, &s.AskingCents, &s.WebsiteURL, &s.SellerCreatedAt, &s.DomainVerified,
		&s.MRRCents, &s.SelfReportedMRR, &s.ConnectorMRR)
	return s, translate(err)
}

// StaffQueueCounts are the numbers shown on the admin navigation.
func OpenListingFlagCount(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM listing_flags WHERE status = 'open'`).Scan(&n)
	return n, err
}

// PendingReviewCount counts listings waiting for review.
func PendingReviewCount(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM listings WHERE status = 'pending_review'`).Scan(&n)
	return n, err
}

// OpenDisputeCount counts deal disputes nobody has resolved.
func OpenDisputeCount(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM disputes WHERE status = 'open'`).Scan(&n)
	return n, err
}

// OpenMessageReportCount counts reported messages nobody has reviewed.
func OpenMessageReportCount(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(DISTINCT message_id)::int FROM message_reports WHERE status = 'open'`).Scan(&n)
	return n, err
}
