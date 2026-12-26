package repos

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/videolink"
)

// GetPublicListing loads a published or under-offer listing with everything
// the listing page shows. Draft, sold and withdrawn listings are ErrNotFound.
func GetPublicListing(ctx context.Context, db DBTX, id uuid.UUID) (models.ListingDetail, uuid.UUID, error) {
	var d models.ListingDetail
	var productID uuid.UUID
	var currency, kyc, background, avatarFile string
	var sellerUpdated, productUpdated time.Time
	var logoFile string
	var costsOverride *int64
	var auction models.AuctionDetail
	err := db.QueryRow(ctx, `
		SELECT l.id, l.status, p.id, p.name, p.logo_file, p.updated_at, p.monthly_costs_cents, p.tagline, p.description, l.sale_reason, p.category, p.billing_model, p.asset_type, `+listingChannelSQL+`,
		       p.stage, p.tech_stack, l.listing_type, l.asking_price_cents, l.sale_types_accepted,
		       l.reserve_price_cents, l.current_bid_cents, l.bid_count, l.ends_at, l.high_bidder_id,
		       l.currency, l.published_at,
		       CASE WHEN NOT `+listingPublicSQL+` THEN COALESCE(l.public_at, l.published_at) END,
		       (EXTRACT(YEAR FROM age(current_date, p.started_on)) * 12
		        + EXTRACT(MONTH FROM age(current_date, p.started_on)))::int,
		       l.support_days, l.non_compete_months, p.nda_mode, p.nda_hidden,
		       l.require_verified_identity, l.require_proof_of_funds,
		       u.id, u.display_name, u.headline, u.created_at, u.kyc_status, u.background_check_status,
		       u.avatar_file, u.updated_at,
		       (SELECT count(*)::int FROM listings sl JOIN products sp ON sp.id = sl.product_id
		         WHERE sl.status = 'sold'
		           AND ((sp.former_owner_id IS NULL AND sp.owner_id = u.id) OR sp.former_owner_id = u.id)),
		       `+ratingAvgSQL("u.id")+`, `+ratingCountSQL("u.id")+`,
		       `+effectivePlanSQL+`, `+domainUnverifiedSQL+`
		FROM listings l
		JOIN products p ON p.id = l.product_id
		JOIN users u ON u.id = p.owner_id
		WHERE l.id = $1 AND l.status IN ('published', 'under_offer', 'ended')`, id).Scan(
		&d.ID, &d.Status, &productID, &d.Name, &logoFile, &productUpdated, &costsOverride, &d.Tagline, &d.Description, &d.SaleReason, &d.Category, &d.BillingModel, &d.AssetType, &d.Channel,
		&d.Stage, &d.TechStack, &d.ListingType, &d.AskingPriceCents, &d.SaleTypesAccepted,
		&d.ReservePriceCents, &auction.CurrentBidCents, &auction.BidCount, &auction.EndsAt, &d.HighBidderID,
		&currency, &d.PublishedAt, &d.EarlyAccessUntil, &d.AgeMonths, &d.SupportDays, &d.NonCompeteMonths,
		&d.NDASettings.Mode, &d.NDASettings.Hidden,
		&d.BuyerRequirements.RequireIdentity, &d.BuyerRequirements.RequireProofOfFunds,
		&d.Seller.ID, &d.Seller.DisplayName, &d.Seller.Headline, &d.Seller.MemberSince, &kyc, &background,
		&avatarFile, &sellerUpdated, &d.Seller.ProductsSold, &d.Seller.RatingAverage, &d.Seller.RatingCount, &d.Plan, &d.DomainUnverified)
	if err != nil {
		return d, d.Seller.ID, translate(err)
	}
	d.Currency = strings.TrimSpace(currency)
	if d.BuyerRequirements.RequireProofOfFunds {
		usd, err := ProofPriceCents(ctx, db, d.AskingPriceCents, d.Currency)
		if err != nil {
			return d, d.Seller.ID, err
		}
		d.BuyerRequirements.ProofTier = models.TierForPrice(usd)
	}
	d.Path = models.ListingPathFor(d.AssetType, d.ID, d.Name, d.NDASettings.Hides(models.NDASectionIdentity))
	if d.ListingType == models.ListingTypeAuction {
		auction.StartingBidCents = d.AskingPriceCents
		auction.ReserveMet = auction.CurrentBidCents != nil && d.ReservePriceCents != nil &&
			*auction.CurrentBidCents >= *d.ReservePriceCents
		d.Auction = &auction
	}
	d.Seller.IdentityVerified = kyc == models.KYCVerified
	d.Seller.BackgroundClear = background == models.BackgroundClear
	d.Seller.AvatarURL = models.AvatarURL(d.Seller.ID, avatarFile, sellerUpdated)
	if d.TechStack == nil {
		d.TechStack = []string{}
	}

	if d.MRRHistory, err = MRRHistory(ctx, db, productID, defaultHistoryMonths); err != nil {
		return d, d.Seller.ID, err
	}
	if d.MRRCaveats, err = MRRCaveatsFor(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Metrics, err = listingMetrics(ctx, db, productID, false); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Traction, err = TractionSignals(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Traffic, err = ListingTraffic(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Verifications, err = verifications(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Inclusions, err = ListingInclusions(ctx, db, d.ID); err != nil {
		return d, d.Seller.ID, err
	}
	if d.Tech, err = listingTech(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	for _, v := range d.Verifications {
		if v.Kind == models.VerificationCodeScan && v.Status == "passed" {
			d.Tech.CodeScanPassed = true
		}
	}
	d.Metrics.MonthlyCostsCents = costsOverride
	if costsOverride == nil {
		d.Metrics.MonthlyCostsCents = SumServiceCosts(d.Tech.Services)
	}
	if d.SaaSMetrics, err = SaaSMetricsFor(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	var videoLink string
	if d.Images, videoLink, err = MediaFor(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	d.Video = videoFromLink(videoLink)
	if d.Socials, d.Links, err = LinksFor(ctx, db, productID); err != nil {
		return d, d.Seller.ID, err
	}
	dropSoftwareFigures(&d)
	d.ProductID = productID
	d.LogoURL = models.LogoURL(productID, logoFile, productUpdated)
	return d, d.Seller.ID, nil
}

// mrrHistory returns the last 12 months, preferring connector data over
// self-reported rows for the same month.
// defaultHistoryMonths is how much MRR history everyone sees on a listing.
const defaultHistoryMonths = 12

// MRRHistory returns a product's latest months of MRR, oldest first. A limit of
// 0 returns every month.
func MRRHistory(ctx context.Context, db DBTX, productID uuid.UUID, limit int) ([]models.MRRPoint, error) {
	rows, err := db.Query(ctx, `
		SELECT period::text, mrr_cents, source <> 'self_reported', revenue_cents,
		       new_mrr_cents, expansion_mrr_cents, contraction_mrr_cents, churned_mrr_cents FROM (
		    SELECT DISTINCT ON (period) *
		    FROM product_metrics WHERE product_id = $1
		    ORDER BY period DESC, (source = 'self_reported'), id DESC
		) m ORDER BY period DESC LIMIT NULLIF($2::int, 0)`, productID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MRRPoint{}
	for rows.Next() {
		var p models.MRRPoint
		if err := rows.Scan(&p.Period, &p.MRRCents, &p.Verified, &p.RevenueCents,
			&p.NewMRRCents, &p.ExpansionMRRCents, &p.ContractionMRRCents, &p.ChurnedMRRCents); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	// Oldest first for charting.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// listingMetrics leaves out what came after a sale when it is for the former owner.
func listingMetrics(ctx context.Context, db DBTX, productID uuid.UUID, formerOwner bool) (models.ListingMetrics, error) {
	var m models.ListingMetrics
	var source *string
	err := db.QueryRow(ctx, `
		WITH monthly AS (
		    SELECT DISTINCT ON (period) period, mrr_cents, revenue_cents, trailing_revenue_cents, paying_customers, churn_bps, nrr_bps, source
		    FROM product_metrics WHERE product_id = $1 AND NOT ($2 AND `+afterSaleMetricSQL("product_metrics")+`)
		    ORDER BY period DESC, (source = 'self_reported'), id DESC
		), latest AS (SELECT * FROM monthly ORDER BY period DESC LIMIT 1)
		SELECT (SELECT mrr_cents FROM latest),
		       COALESCE((SELECT trailing_revenue_cents FROM latest),
		                (SELECT sum(revenue_cents)::bigint FROM (SELECT revenue_cents FROM monthly ORDER BY period DESC LIMIT 12) t)),
		       (SELECT paying_customers FROM latest),
		       (SELECT churn_bps FROM latest),
		       (SELECT nrr_bps FROM latest),
		       (SELECT source FROM latest),
		       (SELECT COALESCE(s.last_synced_at, v.verified_at) FROM product_verifications v
		         LEFT JOIN product_sources s ON s.product_id = v.product_id AND s.kind = v.detail
		         WHERE v.product_id = $1 AND v.kind = 'revenue' AND v.status = 'passed'),
		       (SELECT max(source_disconnected_at) FROM product_metrics
		         WHERE product_id = $1 AND source <> 'self_reported')`, productID, formerOwner).Scan(
		&m.MRRCents, &m.TrailingRevenueCents, &m.PayingCustomers, &m.ChurnBps, &m.NRRBps, &source, &m.RevenueSyncedAt,
		&m.RevenueVerifiedUntil)
	if source != nil {
		m.RevenueSource = *source
	}
	return m, err
}

// TractionSignals returns a product's traction numbers in display order.
func TractionSignals(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.TractionSignal, error) {
	rows, err := db.Query(ctx,
		`SELECT label, value FROM traction_signals WHERE product_id = $1 ORDER BY position, id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TractionSignal{}
	for rows.Next() {
		var t models.TractionSignal
		if err := rows.Scan(&t.Label, &t.Value); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func verifications(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.Verification, error) {
	rows, err := db.Query(ctx, `
		SELECT kind, status, detail, verified_at FROM product_verifications WHERE product_id = $1
		ORDER BY array_position(ARRAY['revenue', 'traffic', 'code_scan', 'domain'], kind)`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Verification{}
	for rows.Next() {
		var v models.Verification
		if err := rows.Scan(&v.Kind, &v.Status, &v.Detail, &v.VerifiedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ListingInclusions returns "what's included" labels in order.
func ListingInclusions(ctx context.Context, db DBTX, listingID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx,
		`SELECT label FROM listing_inclusions WHERE listing_id = $1 ORDER BY position, id`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func listingTech(ctx context.Context, db DBTX, productID uuid.UUID) (models.ListingTech, error) {
	t := models.ListingTech{Languages: []models.Language{}}
	err := db.QueryRow(ctx,
		`SELECT commit_count, test_coverage_bps FROM product_sources WHERE product_id = $1 AND kind = 'github'`,
		productID).Scan(&t.CommitCount, &t.TestCoverageBps)
	if err := translate(err); err != nil && !errors.Is(err, ErrNotFound) {
		return t, err
	}

	rows, err := db.Query(ctx,
		`SELECT name, share_bps FROM product_languages WHERE product_id = $1 ORDER BY share_bps DESC, name`, productID)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var l models.Language
		if err := rows.Scan(&l.Name, &l.ShareBps); err != nil {
			return t, err
		}
		t.Languages = append(t.Languages, l)
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	if t.Services, err = ProductServices(ctx, db, productID); err != nil {
		return t, err
	}
	t.Code, err = ListingCode(ctx, db, productID, time.Now())
	return t, err
}

// ProductServices returns the third-party account inventory in order.
func ProductServices(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.ProductService, error) {
	rows, err := db.Query(ctx, `
		SELECT layer, service, transfers_as, monthly_cost_cents, cost_note
		FROM product_services WHERE product_id = $1 ORDER BY position, id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ProductService{}
	for rows.Next() {
		var s models.ProductService
		if err := rows.Scan(&s.Layer, &s.Service, &s.TransfersAs, &s.MonthlyCostCents, &s.CostNote); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SumServiceCosts totals the known monthly costs, or nil when none is known.
func SumServiceCosts(services []models.ProductService) *int64 {
	var total int64
	known := false
	for _, s := range services {
		if s.MonthlyCostCents != nil {
			total += *s.MonthlyCostCents
			known = true
		}
	}
	if !known {
		return nil
	}
	return &total
}

// ViewerRelation returns the signed-in viewer's pending offer and active deal on a listing.
func ViewerRelation(ctx context.Context, db DBTX, listingID, userID uuid.UUID) (*models.OfferRef, *uuid.UUID, error) {
	var ref models.OfferRef
	var offer *models.OfferRef
	err := db.QueryRow(ctx, `
		SELECT id, amount_cents, created_at, proposed_by, message, expires_at, inspection_days, support_days, terms_note,
		       (SELECT count(*)::int FROM offers t WHERE t.thread_id = offers.thread_id)
		FROM offers
		WHERE listing_id = $1 AND buyer_id = $2 AND status = 'pending'`, listingID, userID).
		Scan(&ref.ID, &ref.AmountCents, &ref.CreatedAt, &ref.ProposedBy, &ref.Message, &ref.ExpiresAt, &ref.InspectionDays,
			&ref.SupportDays, &ref.TermsNote, &ref.Round)
	if err := translate(err); err == nil {
		ref.Awaiting = awaiting(models.OfferPending, ref.ProposedBy)
		offer = &ref
	} else if !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}

	var dealID uuid.UUID
	err = db.QueryRow(ctx, `
		SELECT id FROM deals WHERE listing_id = $1 AND (buyer_id = $2 OR seller_id = $2)
		AND status NOT IN ('cancelled', 'refunded')`, listingID, userID).Scan(&dealID)
	if err := translate(err); err != nil {
		if errors.Is(err, ErrNotFound) {
			return offer, nil, nil
		}
		return nil, nil, err
	}
	return offer, &dealID, nil
}

// videoFromLink rebuilds the embed from a stored link; one that no longer
// parses is treated as no video.
func videoFromLink(link string) *models.MediaVideo {
	v, err := videolink.Parse(link)
	if err != nil {
		return nil
	}
	return v
}

// ListingIDByShortID finds the listing whose id starts with the eight hex
// characters in a URL. ErrNotFound if none does.
func ListingIDByShortID(ctx context.Context, db DBTX, short string) (uuid.UUID, error) {
	lo, err1 := uuid.Parse(short + "-0000-0000-0000-000000000000")
	hi, err2 := uuid.Parse(short + "-ffff-ffff-ffff-ffffffffffff")
	if err1 != nil || err2 != nil {
		return uuid.Nil, ErrNotFound
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM listings WHERE id >= $1 AND id <= $2 ORDER BY created_at LIMIT 1`, lo, hi).Scan(&id)
	return id, translate(err)
}

// SitemapListing is a listing the sitemap announces.
type SitemapListing struct {
	ID        uuid.UUID
	Name      string
	AssetType string
	NDA       models.NDASettings
	UpdatedAt time.Time
}

// SitemapListings returns published and under-offer listings, newest first.
func SitemapListings(ctx context.Context, db DBTX, limit int) ([]SitemapListing, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, p.name, p.asset_type, p.nda_mode, p.nda_hidden, GREATEST(l.updated_at, p.updated_at)
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.status IN ('published', 'under_offer') AND `+listingPublicSQL+`
		ORDER BY l.published_at DESC, l.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapListing
	for rows.Next() {
		var s SitemapListing
		if err := rows.Scan(&s.ID, &s.Name, &s.AssetType, &s.NDA.Mode, &s.NDA.Hidden, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SearchHiddenListings are the listings platform_settings.search_hidden_listings
// keeps out of search engines. They stay on the marketplace. Entries that aren't
// ids, or a value that isn't an array, are ignored: a typo must not break a page.
func SearchHiddenListings(ctx context.Context, db DBTX) (map[uuid.UUID]bool, error) {
	rows, err := db.Query(ctx, `
		SELECT jsonb_array_elements_text(CASE WHEN jsonb_typeof(value) = 'array' THEN value ELSE '[]'::jsonb END)
		FROM platform_settings WHERE key = 'search_hidden_listings'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var raw *string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if raw == nil {
			continue
		}
		if id, err := uuid.Parse(*raw); err == nil {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// StockedCategories are the categories with a listing anyone can see on the
// marketplace now, leaving out the listings in except.
func StockedCategories(ctx context.Context, db DBTX, except []uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT p.category FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.status = 'published' AND `+listingPublicSQL+` AND NOT (l.id = ANY(COALESCE($1::uuid[], '{}')))
		ORDER BY p.category`, except)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// MRRCaveatsFor returns the caveats of every connector that supplied months of
// this product's history (a disconnected one still counts: its months stay).
// Self-reported data and unconnected sources give none.
func MRRCaveatsFor(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.MRRCaveat, error) {
	rows, err := db.Query(ctx, `
		SELECT m.source, COALESCE(s.sync_note, '')
		FROM (SELECT DISTINCT source FROM product_metrics WHERE product_id = $1
		       AND source IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments')) m
		LEFT JOIN product_sources s ON s.product_id = $1 AND s.kind = m.source AND s.disconnected_at IS NULL
		ORDER BY array_position(ARRAY['stripe', 'paddle', 'lemon_squeezy', 'dodo_payments'], m.source)`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MRRCaveat{}
	for rows.Next() {
		var c models.MRRCaveat
		if err := rows.Scan(&c.Source, &c.Note); err != nil {
			return nil, err
		}
		c.Codes = models.MRRCaveatCodes(c.Source)
		out = append(out, c)
	}
	return out, rows.Err()
}
