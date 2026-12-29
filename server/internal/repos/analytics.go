package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// RecordListingView counts one view of a live listing. It records nothing for
// the listing's own seller or for staff, and nothing for a listing that isn't
// live. A repeat visit the same day raises that visitor's view count.
func RecordListingView(ctx context.Context, db DBTX, listingID uuid.UUID, viewer *uuid.UUID, day time.Time, hash []byte, source string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO listing_views (listing_id, day, visitor_hash, source)
		SELECT l.id, $3::date, $4, $5
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1 AND l.status IN ('published', 'under_offer')
		  AND ($2::uuid IS NULL OR (
		        p.owner_id <> $2
		        AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = $2 AND u.platform_role IN ('support', 'admin'))))
		ON CONFLICT (listing_id, day, visitor_hash) DO UPDATE SET views = listing_views.views + 1`,
		listingID, viewer, day, hash, source)
	return err
}

// RollupListingViews writes daily totals for every day from since on, and for
// any older raw day that has none yet, so a stopped server catches up.
func RollupListingViews(ctx context.Context, db DBTX, since time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO listing_view_daily (listing_id, day, views, unique_visitors, by_source)
		SELECT t.listing_id, t.day, t.views, t.uniq, s.by_source
		FROM (
		    SELECT listing_id, day, sum(views)::int AS views,
		           count(*) FILTER (WHERE source <> 'ai_agent')::int AS uniq
		    FROM listing_views GROUP BY listing_id, day
		) t
		JOIN (
		    SELECT listing_id, day, jsonb_object_agg(source, views) AS by_source
		    FROM (SELECT listing_id, day, source, sum(views)::int AS views FROM listing_views GROUP BY listing_id, day, source) x
		    GROUP BY listing_id, day
		) s USING (listing_id, day)
		WHERE t.day >= ($1::timestamptz AT TIME ZONE 'UTC')::date
		   OR NOT EXISTS (SELECT 1 FROM listing_view_daily d WHERE d.listing_id = t.listing_id AND d.day = t.day)
		ON CONFLICT (listing_id, day) DO UPDATE
		    SET views = EXCLUDED.views, unique_visitors = EXCLUDED.unique_visitors, by_source = EXCLUDED.by_source`, since)
	return err
}

// PruneListingViews deletes raw rows from before the day, if they were rolled up.
func PruneListingViews(ctx context.Context, db DBTX, before time.Time) (int64, error) {
	tag, err := db.Exec(ctx, `
		DELETE FROM listing_views v
		WHERE v.day < ($1::timestamptz AT TIME ZONE 'UTC')::date
		  AND EXISTS (SELECT 1 FROM listing_view_daily d WHERE d.listing_id = v.listing_id AND d.day = v.day)`, before)
	return tag.RowsAffected(), err
}

// Views of one listing (or every listing when listingID is nil) from $1 on:
// raw rows when they exist for a day, else the rolled-up totals. $2 is the
// listing. views includes agent_views (AI agents); uniq is people only.
const viewsPerDaySQL = `
	SELECT listing_id, day, sum(views)::int AS views,
	       COALESCE(sum(views) FILTER (WHERE source = 'ai_agent'), 0)::int AS agent_views,
	       count(*) FILTER (WHERE source <> 'ai_agent')::int AS uniq
	FROM listing_views WHERE day >= ($1::timestamptz AT TIME ZONE 'UTC')::date AND ($2::uuid IS NULL OR listing_id = $2)
	GROUP BY listing_id, day
	UNION ALL
	SELECT d.listing_id, d.day, d.views, COALESCE((d.by_source->>'ai_agent')::int, 0), d.unique_visitors
	FROM listing_view_daily d
	WHERE d.day >= ($1::timestamptz AT TIME ZONE 'UTC')::date AND ($2::uuid IS NULL OR d.listing_id = $2)
	  AND NOT EXISTS (SELECT 1 FROM listing_views v WHERE v.listing_id = d.listing_id AND v.day = d.day)`

// DayViews is one day's totals.
type DayViews struct {
	Day            time.Time
	Views          int // including AgentViews
	AgentViews     int
	UniqueVisitors int // people only
}

// ListingViewSeries returns a listing's daily totals from since on, oldest first.
// Days without views are absent.
func ListingViewSeries(ctx context.Context, db DBTX, listingID uuid.UUID, since time.Time) ([]DayViews, error) {
	rows, err := db.Query(ctx, `SELECT day, views, agent_views, uniq FROM (`+viewsPerDaySQL+`) v ORDER BY day`, since, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DayViews
	for rows.Next() {
		var d DayViews
		if err := rows.Scan(&d.Day, &d.Views, &d.AgentViews, &d.UniqueVisitors); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SourceViews is the views from one referrer class.
type SourceViews struct {
	Source string
	Views  int
}

// ListingViewSources returns views per referrer class from since on, largest first.
func ListingViewSources(ctx context.Context, db DBTX, listingID uuid.UUID, since time.Time) ([]SourceViews, error) {
	rows, err := db.Query(ctx, `
		SELECT source, sum(views)::int AS views FROM (
		    SELECT source, sum(views)::int AS views FROM listing_views
		    WHERE day >= ($1::timestamptz AT TIME ZONE 'UTC')::date AND listing_id = $2 GROUP BY source
		    UNION ALL
		    SELECT s.key, sum(s.value::int)::int
		    FROM listing_view_daily d, jsonb_each_text(d.by_source) s
		    WHERE d.day >= ($1::timestamptz AT TIME ZONE 'UTC')::date AND d.listing_id = $2
		      AND NOT EXISTS (SELECT 1 FROM listing_views v WHERE v.listing_id = d.listing_id AND v.day = d.day)
		    GROUP BY s.key
		) x GROUP BY source ORDER BY views DESC, source`, since, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceViews
	for rows.Next() {
		var s SourceViews
		if err := rows.Scan(&s.Source, &s.Views); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// FunnelCounts are the engagement numbers for a listing since a time.
type FunnelCounts struct {
	Watchers, WatchersNew                 int
	NDARequests, NDAApproved, NDADeclined int
	Conversations, DataRoomVisitors       int
	Offers, Bids, Buyers                  int
	HighestOfferCents, MedianOfferCents   *int64
	HighestBidCents                       *int64
}

// ListingFunnelCounts counts engagement with a listing since a time. Watchers
// is the current total. Offers are negotiations the buyer started (a thread
// counts once, however many rounds); the highest and median are of each
// buyer's best proposal.
func ListingFunnelCounts(ctx context.Context, db DBTX, listingID, productID uuid.UUID, since time.Time) (FunnelCounts, error) {
	var f FunnelCounts
	err := db.QueryRow(ctx, `
		SELECT
		  (SELECT count(*)::int FROM watchlist WHERE listing_id = $1),
		  (SELECT count(*)::int FROM watchlist WHERE listing_id = $1 AND created_at >= $3),
		  (SELECT count(*)::int FROM nda_signatures WHERE listing_id = $1 AND signed_at >= $3),
		  (SELECT count(*)::int FROM nda_signatures WHERE listing_id = $1 AND signed_at >= $3 AND status = 'approved'),
		  (SELECT count(*)::int FROM nda_signatures WHERE listing_id = $1 AND signed_at >= $3 AND status = 'declined'),
		  (SELECT count(*)::int FROM conversations WHERE listing_id = $1 AND created_at >= $3),
		  (SELECT count(DISTINCT e.user_id)::int FROM data_room_events e JOIN data_room_files f ON f.id = e.file_id
		    WHERE f.product_id = $2 AND e.created_at >= $3),
		  (SELECT count(DISTINCT thread_id)::int FROM offers WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at >= $3),
		  (SELECT count(*)::int FROM bids WHERE listing_id = $1 AND created_at >= $3),
		  (SELECT count(*)::int FROM (
		      SELECT buyer_id FROM offers WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at >= $3
		      UNION SELECT bidder_id FROM bids WHERE listing_id = $1 AND created_at >= $3) b),
		  (SELECT max(amount_cents) FROM offers WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at >= $3),
		  (SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY amt)::bigint FROM (
		      SELECT max(amount_cents) AS amt FROM offers
		      WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at >= $3 GROUP BY thread_id) t),
		  (SELECT max(amount_cents) FROM bids WHERE listing_id = $1 AND created_at >= $3)`,
		listingID, productID, since).
		Scan(&f.Watchers, &f.WatchersNew, &f.NDARequests, &f.NDAApproved, &f.NDADeclined, &f.Conversations,
			&f.DataRoomVisitors, &f.Offers, &f.Bids, &f.Buyers, &f.HighestOfferCents, &f.MedianOfferCents, &f.HighestBidCents)
	return f, err
}

// ListingTrafficRow is the last-7-days numbers for one product's current listing.
type ListingTrafficRow struct {
	ProductID     uuid.UUID
	Views7d       int
	Watchers      int
	NewWatchers7d int
}

// OwnerListingTraffic returns views and watchers for each of an owner's live listings.
func OwnerListingTraffic(ctx context.Context, db DBTX, ownerID uuid.UUID, since time.Time) ([]ListingTrafficRow, error) {
	rows, err := db.Query(ctx, `
		SELECT l.product_id, COALESCE(v.views, 0), 
		       (SELECT count(*)::int FROM watchlist w WHERE w.listing_id = l.id),
		       (SELECT count(*)::int FROM watchlist w WHERE w.listing_id = l.id AND w.created_at >= $1)
		FROM listings l JOIN products p ON p.id = l.product_id
		LEFT JOIN (
		    SELECT listing_id, sum(views)::int AS views FROM (`+viewsPerDaySQL+`) x GROUP BY listing_id
		) v ON v.listing_id = l.id
		WHERE p.owner_id = $3 AND l.status IN ('published', 'under_offer', 'ended')`, since, nil, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ListingTrafficRow
	for rows.Next() {
		var r ListingTrafficRow
		if err := rows.Scan(&r.ProductID, &r.Views7d, &r.Watchers, &r.NewWatchers7d); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ComparableListing is a live listing's traffic and engagement for benchmarks.
type ComparableListing struct {
	ListingID   uuid.UUID
	PublishedAt time.Time
	Views       int
	Visitors    int
	Engaged     int
}

// ComparableListings returns the other live listings in a category and price
// band (low <= price < high, in the same currency) with their views by people (not AI agents) and
// engaged buyers since a time.
// Engaged buyers are distinct people who signed an NDA, wrote, offered or bid.
// Channels are compared only with channels, and software only with software.
func ComparableListings(ctx context.Context, db DBTX, listingID uuid.UUID, assetType, category, currency string, low, high int64, since time.Time) ([]ComparableListing, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, COALESCE(l.published_at, l.created_at),
		       COALESCE(v.views, 0), COALESCE(v.uniq, 0),
		       (SELECT count(DISTINCT e.u)::int FROM (
		            SELECT signer_id AS u FROM nda_signatures WHERE listing_id = l.id AND signed_at >= $1
		            UNION ALL SELECT buyer_id FROM conversations WHERE listing_id = l.id AND created_at >= $1
		            UNION ALL SELECT buyer_id FROM offers WHERE listing_id = l.id AND proposed_by = 'buyer' AND created_at >= $1
		            UNION ALL SELECT bidder_id FROM bids WHERE listing_id = l.id AND created_at >= $1) e)
		FROM listings l JOIN products p ON p.id = l.product_id
		LEFT JOIN (
		    SELECT listing_id, sum(views - agent_views)::int AS views, sum(uniq)::int AS uniq FROM (`+viewsPerDaySQL+`) x GROUP BY listing_id
		) v ON v.listing_id = l.id
		WHERE l.status IN ('published', 'under_offer') AND p.category = $3
		  AND l.asking_price_cents >= $4 AND l.asking_price_cents < $5 AND l.id <> $6 AND l.currency = $7
		  AND (`+notChannelSQL+`) = $8`,
		since, nil, category, low, high, listingID, currency, assetType != models.AssetSocialChannel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ComparableListing
	for rows.Next() {
		var c ComparableListing
		if err := rows.Scan(&c.ListingID, &c.PublishedAt, &c.Views, &c.Visitors, &c.Engaged); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListingEngagedBuyers counts the distinct people who signed an NDA, wrote,
// offered or bid on the listing since a time.
func ListingEngagedBuyers(ctx context.Context, db DBTX, listingID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT count(DISTINCT e.u)::int FROM (
		    SELECT signer_id AS u FROM nda_signatures WHERE listing_id = $1 AND signed_at >= $2
		    UNION ALL SELECT buyer_id FROM conversations WHERE listing_id = $1 AND created_at >= $2
		    UNION ALL SELECT buyer_id FROM offers WHERE listing_id = $1 AND proposed_by = 'buyer' AND created_at >= $2
		    UNION ALL SELECT bidder_id FROM bids WHERE listing_id = $1 AND created_at >= $2) e`, listingID, since).Scan(&n)
	return n, err
}

// TipFacts are the listing facts the tips rules read.
type TipFacts struct {
	AssetType        string
	Category         string
	Stage            string
	ListingType      string
	AskingPriceCents int64
	Currency         string // the listing's
	ImageCount       int
	HasVideo         bool
	RevenueVerified  bool
	Unanswered       int      // inquiries older than 48 hours with no reply
	AvgReplyHours    *float64 // mean time to a first reply
}

// ListingTipFacts loads the facts for the tips rules.
func ListingTipFacts(ctx context.Context, db DBTX, listingID, productID uuid.UUID) (TipFacts, error) {
	var f TipFacts
	err := db.QueryRow(ctx, `
		SELECT p.asset_type, p.category, p.stage, l.listing_type, l.asking_price_cents, l.currency,
		       (SELECT count(*)::int FROM product_images i WHERE i.product_id = p.id),
		       p.video_url <> '',
		       EXISTS (SELECT 1 FROM product_verifications rv WHERE rv.product_id = p.id AND rv.kind = 'revenue' AND rv.status = 'passed'),
		       COALESCE(r.unanswered, 0), r.avg_hours
		FROM listings l JOIN products p ON p.id = l.product_id
		LEFT JOIN LATERAL (
		    SELECT count(*) FILTER (WHERE x.first_reply IS NULL AND x.first_buyer < now() - interval '48 hours')::int AS unanswered,
		           avg(extract(epoch FROM x.first_reply - x.first_buyer) / 3600.0) FILTER (WHERE x.first_reply IS NOT NULL) AS avg_hours
		    FROM (
		        SELECT (SELECT min(m.created_at) FROM conversation_messages m WHERE m.conversation_id = c.id AND m.sender_id = c.buyer_id) AS first_buyer,
		               (SELECT min(m.created_at) FROM conversation_messages m WHERE m.conversation_id = c.id AND m.sender_id = c.seller_id) AS first_reply
		        FROM conversations c WHERE c.listing_id = l.id
		    ) x
		) r ON true
		WHERE l.id = $1 AND p.id = $2`, listingID, productID).
		Scan(&f.AssetType, &f.Category, &f.Stage, &f.ListingType, &f.AskingPriceCents, &f.Currency, &f.ImageCount, &f.HasVideo,
			&f.RevenueVerified, &f.Unanswered, &f.AvgReplyHours)
	return f, translate(err)
}

// ProductCurrentListing returns the product's current listing id and status, as
// Studio shows it: the live one, else the most recent. ErrNotFound when the
// product has none or isn't the owner's.
func ProductCurrentListing(ctx context.Context, db DBTX, ownerID, productID uuid.UUID) (id uuid.UUID, status string, currency string, publishedAt *time.Time, err error) {
	err = db.QueryRow(ctx, `
		SELECT l.id, l.status, l.currency, l.published_at
		FROM products p JOIN LATERAL (
		    SELECT * FROM listings cl WHERE cl.product_id = p.id
		    ORDER BY (cl.status IN ('draft', 'pending_review', 'published', 'under_offer', 'ended', 'removed')) DESC, cl.created_at DESC LIMIT 1
		) l ON true
		WHERE p.id = $1 AND p.owner_id = $2`, productID, ownerID).Scan(&id, &status, &currency, &publishedAt)
	return id, status, currency, publishedAt, translate(err)
}

// ProductOwnedBy reports whether the user owns the product.
func ProductOwnedBy(ctx context.Context, db DBTX, ownerID, productID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND owner_id = $2)`, productID, ownerID).Scan(&ok)
	return ok, err
}

// ReportListing is a published listing due a weekly report.
type ReportListing struct {
	ListingID, ProductID, SellerID uuid.UUID
	Name, Timezone                 string
}

// Location is the seller's time zone, or UTC when it isn't a known one.
func (l ReportListing) Location() *time.Location {
	loc, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// PublishedListingsForReport lists every published listing with its seller's time zone.
func PublishedListingsForReport(ctx context.Context, db DBTX) ([]ReportListing, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, p.id, p.owner_id, p.name, u.timezone
		FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id
		WHERE l.status = 'published' AND u.suspended_at IS NULL ORDER BY l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportListing
	for rows.Next() {
		var r ReportListing
		if err := rows.Scan(&r.ListingID, &r.ProductID, &r.SellerID, &r.Name, &r.Timezone); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
