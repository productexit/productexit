package repos

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ReadinessInput is everything the listing-readiness checklist is derived from.
type ReadinessInput struct {
	Stage     string
	AssetType string
	// Social channels: the details are filled in, and when staff last approved
	// the revenue exports for the figures as they are now.
	HasChannelDetails bool
	ChannelReviewedAt *time.Time
	RepoRef           *string
	CommitCount       *int
	CodeScanPassed    bool
	CodeScanDetail    string
	RevenueVerified   bool
	RevenueSource     *string
	HasTraction       bool
	PlausibleRef      *string
	DomainVerified    bool
	DomainRef         *string
	// NoDomainKind is set when the seller says the product has no domain to verify.
	NoDomainKind         *string
	HasRunbook           bool
	ServiceCount         int
	NoThirdPartyAccounts bool
	HasDescription       bool
	HasSaleReason        bool
	PriceConfirmed       bool
	HasHandoverTerms     bool
	HandoverSigned       bool
}

// StudioRow is a product with its readiness inputs and listing state.
type StudioRow struct {
	Card  models.StudioProductCard
	Ready ReadinessInput
	// Listing fields (nil when the product has never had a listing).
	ListingID *uuid.UUID
	// Offers and bids ever made on any of the product's listings.
	OfferTotal, BidTotal int
	OnRecord             bool // listingOnRecordSQL for any of its listings
}

// The product's current listing: the live one, else the most recent.
const currentListingJoin = `
	LEFT JOIN LATERAL (
	    SELECT * FROM listings cl WHERE cl.product_id = p.id
	    ORDER BY (cl.status IN ('draft', 'pending_review', 'published', 'under_offer', 'ended', 'removed')) DESC, cl.created_at DESC LIMIT 1
	) l ON true`

// studioSelect takes the viewer as $1: a former owner gets no figures from after the sale.
var studioSelect = `
	SELECT p.id, p.name, p.tagline, p.stage, p.asset_type,
	       EXISTS (SELECT 1 FROM channel_details cd WHERE cd.product_id = p.id), ` + channelReviewedAtSQL + `,
	       gh.external_ref, gh.commit_count,
	       COALESCE(cs.status = 'passed', false), COALESCE(cs.detail, ''),
	       COALESCE(rv.status = 'passed', false),
	       (SELECT source FROM product_metrics pm WHERE pm.product_id = p.id ORDER BY period DESC, (source = 'self_reported') LIMIT 1),
	       EXISTS (SELECT 1 FROM traction_signals t WHERE t.product_id = p.id),
	       pl.external_ref,
	       COALESCE(dv.status = 'passed', false), dn.external_ref, p.no_domain_kind,
	       p.runbook <> '',
	       (SELECT count(*)::int FROM product_services s WHERE s.product_id = p.id),
	       p.no_third_party_accounts,
	       p.description <> '', COALESCE(l.sale_reason <> '', false),
	       l.price_confirmed_at IS NOT NULL,
	       COALESCE(l.support_days IS NOT NULL AND l.non_compete_months IS NOT NULL, false),
	       COALESCE(l.handover_signed_at IS NOT NULL, false),
	       m.mrr_cents, m.paying_customers,
	       (SELECT jsonb_build_object('label', t.label, 'value', t.value) FROM traction_signals t
	         WHERE t.product_id = p.id ORDER BY t.position, t.id LIMIT 1),
	       l.id, l.status, l.listing_type, l.asking_price_cents, l.current_bid_cents, l.currency, COALESCE(l.bid_count, 0), l.ends_at,
	       (SELECT count(*)::int FROM offers o WHERE o.listing_id = l.id AND o.status = 'pending'),
	       (SELECT d.id FROM deals d WHERE d.listing_id = l.id AND d.status NOT IN ('cancelled', 'refunded') LIMIT 1),
	       (SELECT count(*)::int FROM offers o JOIN listings al ON al.id = o.listing_id WHERE al.product_id = p.id),
	       (SELECT count(*)::int FROM bids b JOIN listings al ON al.id = b.listing_id WHERE al.product_id = p.id),
	       EXISTS (SELECT 1 FROM listings l WHERE l.product_id = p.id AND ` + listingOnRecordSQL + `)
	FROM products p` + currentListingJoin + `
	LEFT JOIN product_sources gh ON gh.product_id = p.id AND gh.kind = 'github'
	LEFT JOIN product_sources pl ON pl.product_id = p.id AND pl.kind = 'plausible'
	LEFT JOIN product_sources dn ON dn.product_id = p.id AND dn.kind = 'domain'
	LEFT JOIN product_verifications cs ON cs.product_id = p.id AND cs.kind = 'code_scan'
	LEFT JOIN product_verifications rv ON rv.product_id = p.id AND rv.kind = 'revenue'
	LEFT JOIN product_verifications dv ON dv.product_id = p.id AND dv.kind = 'domain'
	LEFT JOIN LATERAL (
	    SELECT mrr_cents, paying_customers FROM product_metrics pm WHERE pm.product_id = p.id
	      AND (p.owner_id = $1 OR NOT ` + afterSaleMetricSQL("pm") + `)
	    ORDER BY period DESC, (source = 'self_reported') LIMIT 1
	) m ON true`

// CountOwnedProducts counts the products an account owns, drafts included.
func CountOwnedProducts(ctx context.Context, db DBTX, ownerID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM products WHERE owner_id = $1`, ownerID).Scan(&n)
	return n, err
}

// StudioProducts lists an owner's products (or one product when productID is set).
func StudioProducts(ctx context.Context, db DBTX, ownerID uuid.UUID, productID *uuid.UUID) ([]StudioRow, error) {
	return studioProductRows(ctx, db, "p.owner_id = $1", ownerID, productID)
}

// ArchiveProducts lists products a completed sale transferred away from userID.
func ArchiveProducts(ctx context.Context, db DBTX, userID uuid.UUID, productID *uuid.UUID) ([]StudioRow, error) {
	out, err := studioProductRows(ctx, db, "p.former_owner_id = $1", userID, productID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT DISTINCT ON (l.product_id) l.product_id, d.amount_cents, d.currency
		  FROM deals d JOIN listings l ON l.id = d.listing_id
		 WHERE d.seller_id = $1 AND d.status = 'completed'
		 ORDER BY l.product_id, d.completed_at DESC NULLS LAST`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sales := map[uuid.UUID]models.SaleFigures{}
	for rows.Next() {
		var id uuid.UUID
		var amount int64
		var currency string
		if err := rows.Scan(&id, &amount, &currency); err != nil {
			return nil, err
		}
		sales[id] = models.SaleFigures{SalePriceCents: &amount, SaleCurrency: &currency}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Card.SaleFigures = sales[out[i].Card.ID]
	}
	return out, nil
}

func studioProductRows(ctx context.Context, db DBTX, where string, userID uuid.UUID, productID *uuid.UUID) ([]StudioRow, error) {
	sql := studioSelect + ` WHERE ` + where
	args := []any{userID}
	if productID != nil {
		sql += ` AND p.id = $2`
		args = append(args, *productID)
	}
	rows, err := db.Query(ctx, sql+` ORDER BY p.created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StudioRow
	for rows.Next() {
		var r StudioRow
		c, in := &r.Card, &r.Ready
		if err := rows.Scan(&c.ID, &c.Name, &c.Tagline, &c.Stage, &c.AssetType, &in.HasChannelDetails, &in.ChannelReviewedAt,
			&in.RepoRef, &in.CommitCount, &in.CodeScanPassed, &in.CodeScanDetail,
			&in.RevenueVerified, &in.RevenueSource, &in.HasTraction, &in.PlausibleRef,
			&in.DomainVerified, &in.DomainRef, &in.NoDomainKind, &in.HasRunbook, &in.ServiceCount, &in.NoThirdPartyAccounts,
			&in.HasDescription, &in.HasSaleReason, &in.PriceConfirmed, &in.HasHandoverTerms, &in.HandoverSigned,
			&c.MRRCents, &c.PayingCustomers, &c.Traction,
			&r.ListingID, &c.ListingStatus, &c.ListingType, &c.AskingPriceCents, &c.CurrentBidCents, &c.Currency, &c.BidCount, &c.EndsAt,
			&c.PendingOffers, &c.ActiveDealID, &r.OfferTotal, &r.BidTotal, &r.OnRecord); err != nil {
			return nil, err
		}
		in.Stage, in.AssetType = c.Stage, c.AssetType
		c.CommitCount = in.CommitCount
		out = append(out, r)
	}
	return out, rows.Err()
}

// StudioProductFields are the editable product fields shown in the Studio.
type StudioProductFields struct {
	OwnerID      uuid.UUID
	Name         string
	Tagline      string
	Description  string
	Runbook      string
	Category     string
	BillingModel string
	AssetType    string
	TechStack    []string
	WebsiteURL   *string
	LogoFile     string
	UpdatedAt    time.Time
}

// GetStudioProductFields loads the product fields for the Studio detail panel.
func GetStudioProductFields(ctx context.Context, db DBTX, productID uuid.UUID) (StudioProductFields, error) {
	var f StudioProductFields
	err := db.QueryRow(ctx, `
		SELECT owner_id, name, tagline, description, runbook, category, billing_model, asset_type, tech_stack, website_url, logo_file, updated_at
		FROM products WHERE id = $1`, productID).
		Scan(&f.OwnerID, &f.Name, &f.Tagline, &f.Description, &f.Runbook, &f.Category, &f.BillingModel, &f.AssetType, &f.TechStack, &f.WebsiteURL,
			&f.LogoFile, &f.UpdatedAt)
	if f.TechStack == nil {
		f.TechStack = []string{}
	}
	return f, translate(err)
}

// LockProductOwner locks a product row and returns its owner and stage.
func LockProductOwner(ctx context.Context, db DBTX, productID uuid.UUID) (owner uuid.UUID, stage string, err error) {
	err = db.QueryRow(ctx, `SELECT owner_id, stage FROM products WHERE id = $1 FOR UPDATE`, productID).Scan(&owner, &stage)
	return owner, stage, translate(err)
}

// NewProduct holds the fields for a new product.
type NewProduct struct {
	OwnerID      uuid.UUID
	Name         string
	Tagline      string
	Description  string
	Category     string
	BillingModel string
	Stage        string
	AssetType    string
	NoDomainKind *string
	TechStack    []string
	WebsiteURL   *string
}

// CreateProduct inserts a product started today.
func CreateProduct(ctx context.Context, db DBTX, p NewProduct) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO products (owner_id, name, tagline, description, category, billing_model, stage, tech_stack, website_url, asset_type, no_domain_kind, started_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, current_date) RETURNING id`,
		p.OwnerID, p.Name, p.Tagline, p.Description, p.Category, p.BillingModel, p.Stage, p.TechStack, p.WebsiteURL, p.AssetType, p.NoDomainKind).Scan(&id)
	return id, translate(err)
}

// ProductPatch updates the given product fields (nil = unchanged).
type ProductPatch struct {
	Name, Tagline, Description, Runbook, Stage *string
	Category, BillingModel, AssetType          *string
	TechStack                                  []string // nil = unchanged
	WebsiteURL                                 *string  // empty clears it
}

// UpdateProduct applies a patch.
func UpdateProduct(ctx context.Context, db DBTX, productID uuid.UUID, p ProductPatch) error {
	_, err := db.Exec(ctx, `
		UPDATE products SET
		    name = COALESCE($2, name), tagline = COALESCE($3, tagline), description = COALESCE($4, description),
		    runbook = COALESCE($5, runbook), stage = COALESCE($6, stage),
		    category = COALESCE($7, category), billing_model = COALESCE($8, billing_model),
		    tech_stack = COALESCE($9, tech_stack),
		    asset_type = COALESCE($11, asset_type),
		    website_url = CASE WHEN $10::text IS NULL THEN website_url ELSE NULLIF($10, '') END,
		    updated_at = now()
		WHERE id = $1`, productID, p.Name, p.Tagline, p.Description, p.Runbook, p.Stage,
		p.Category, p.BillingModel, p.TechStack, p.WebsiteURL, p.AssetType)
	return err
}

// ReplaceServices replaces a product's third-party account inventory.
func ReplaceServices(ctx context.Context, db DBTX, productID uuid.UUID, services []models.ProductService, none bool) error {
	if _, err := db.Exec(ctx, `DELETE FROM product_services WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, s := range services {
		if _, err := db.Exec(ctx, `
			INSERT INTO product_services (product_id, layer, service, transfers_as, monthly_cost_cents, cost_note, position)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			productID, s.Layer, s.Service, s.TransfersAs, s.MonthlyCostCents, s.CostNote, i); err != nil {
			return err
		}
	}
	// A filled inventory clears the "none" choice. An empty save keeps it only
	// when the seller explicitly said there are no third-party accounts.
	_, err := db.Exec(ctx, `UPDATE products SET no_third_party_accounts = $2, updated_at = now() WHERE id = $1`, productID, none && len(services) == 0)
	return err
}

// ProductSources returns connected sources in display order.
func ProductSources(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.Source, error) {
	rows, err := db.Query(ctx, `
		SELECT kind, external_ref, connected_at, last_synced_at, sync_status, sync_note, disconnected_at,
		       disconnected_at IS NULL AND kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments')
		         AND EXISTS (SELECT 1 FROM listings l WHERE l.product_id = product_sources.product_id AND l.status = 'sold')
		         -- An earnout is measured from this connector until its last measurement (epic 28.3).
		         AND NOT EXISTS (SELECT 1 FROM earnout_measurements m
		               JOIN deals d ON d.id = m.deal_id JOIN listings l2 ON l2.id = d.listing_id
		              WHERE l2.product_id = product_sources.product_id AND m.status = 'due')
		         -- The new owner's own link is never theirs to hand back (F-19).
		         AND NOT `+linkedAfterSaleSQL("product_sources")+`,
		       `+sellerHeldSQL("product_sources")+`,
		       disconnected_at IS NULL AND `+sellerHeldSQL("product_sources")+` AND `+earnoutPendingSQL("product_sources.product_id")+`,
		       retired_at
		FROM product_sources WHERE product_id = $1
		ORDER BY array_position(ARRAY['github', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments', 'plausible', 'domain'], kind)`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Source{}
	for rows.Next() {
		var s models.Source
		if err := rows.Scan(&s.Kind, &s.ExternalRef, &s.ConnectedAt, &s.LastSyncedAt, &s.SyncStatus, &s.SyncNote, &s.DisconnectedAt, &s.PromptDisconnect,
			&s.SellerHeld, &s.HeldForEarnout, &s.RetiredAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CurrentListing returns the product's live listing (draft, published or
// under offer), or its most recent one. ErrNotFound if it never had one.
func CurrentListing(ctx context.Context, db DBTX, productID uuid.UUID, lock bool) (models.StudioListing, error) {
	sql := `SELECT id, status, listing_type, asking_price_cents, currency, price_confirmed_at, sale_reason, support_days,
		    non_compete_months, handover_signed_at, handover_signed_name,
		    reserve_price_cents, auction_days, ends_at, current_bid_cents, bid_count,
		    removed_at, removal_reason, review_note, submitted_at,
		    require_verified_identity, require_proof_of_funds, use_loi, public_at, early_access_opt_out, social_autopost_opt_out,
		    EXISTS (SELECT 1 FROM deals d WHERE d.listing_id = l.id AND d.status = 'due_diligence' AND d.exclusivity_ends_at > now()),
		    ` + effectivePlanSQL + `, CASE WHEN ` + effectivePlanSQL + ` <> 'basic' THEN l.plan_fee_bps END, l.sale_types_accepted,
		    ` + listingFeeSQL + `
		FROM listings l WHERE product_id = $1
		ORDER BY (status IN ('draft', 'pending_review', 'published', 'under_offer', 'ended', 'removed')) DESC, created_at DESC LIMIT 1`
	if lock {
		sql += ` FOR UPDATE`
	}
	var l models.StudioListing
	var effectiveFee *int
	err := db.QueryRow(ctx, sql, productID).Scan(&l.ID, &l.Status, &l.ListingType, &l.AskingPriceCents, &l.Currency,
		&l.PriceConfirmedAt, &l.SaleReason, &l.SupportDays, &l.NonCompeteMonths, &l.HandoverSignedAt, &l.HandoverSignedName,
		&l.ReservePriceCents, &l.AuctionDays, &l.EndsAt, &l.CurrentBidCents, &l.BidCount,
		&l.RemovedAt, &l.RemovalReason, &l.ReviewNote, &l.SubmittedAt,
		&l.RequireVerifiedIdentity, &l.RequireProofOfFunds, &l.UseLOI, &l.PublicAt, &l.EarlyAccessOptOut, &l.SocialAutopostOptOut, &l.UnderLOI, &l.Plan, &l.PlanFeeBps, &l.SaleTypesAccepted, &effectiveFee)
	if err != nil {
		return l, translate(err)
	}
	if effectiveFee != nil {
		l.FeeBps = *effectiveFee
	} else if err := GetSetting(ctx, db, "success_fee_bps", &l.FeeBps); err != nil {
		return l, fmt.Errorf("success_fee_bps: %w", err)
	}
	l.Currency = strings.TrimSpace(l.Currency)
	l.Inclusions, err = ListingInclusions(ctx, db, l.ID)
	return l, err
}

// SellerListings lists every listing the seller made (listedBySQL): live ones
// (draft, published, under offer, ended) first, then newest first.
func SellerListings(ctx context.Context, db DBTX, ownerID uuid.UUID) ([]models.StudioListingRow, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, p.id, p.name, l.status, l.listing_type, l.asking_price_cents, l.currency, l.reserve_price_cents,
		       l.current_bid_cents, l.bid_count, l.ends_at, l.published_at, l.created_at,
		       (SELECT count(*)::int FROM offers o WHERE o.listing_id = l.id AND o.status = 'pending'),
		       (SELECT count(*)::int FROM offers o WHERE o.listing_id = l.id),
		       (SELECT d.id FROM deals d WHERE d.listing_id = l.id ORDER BY d.created_at DESC LIMIT 1)
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE `+listedBySQL+` = $1
		ORDER BY (l.status IN ('draft', 'pending_review', 'published', 'under_offer', 'ended', 'removed')) DESC, l.created_at DESC
		LIMIT 200`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.StudioListingRow{}
	for rows.Next() {
		var l models.StudioListingRow
		if err := rows.Scan(&l.ID, &l.ProductID, &l.ProductName, &l.Status, &l.ListingType, &l.AskingPriceCents, &l.Currency,
			&l.ReservePriceCents, &l.CurrentBidCents, &l.BidCount, &l.EndsAt, &l.PublishedAt, &l.CreatedAt,
			&l.PendingOffers, &l.OfferCount, &l.DealID); err != nil {
			return nil, err
		}
		l.Currency = strings.TrimSpace(l.Currency)
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateDraftListing starts a draft listing for a product. A whole company is
// sold as shares unless the seller chooses otherwise.
func CreateDraftListing(ctx context.Context, db DBTX, productID uuid.UUID, priceCents int64) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx,
		`INSERT INTO listings (product_id, status, asking_price_cents, sale_types_accepted)
		 SELECT id, 'draft', $2, CASE WHEN asset_type = 'company' THEN ARRAY['share'] ELSE ARRAY['asset'] END
		   FROM products WHERE id = $1 RETURNING id`,
		productID, priceCents).Scan(&id)
	return id, translate(err)
}

// relistCarriedColumns are the seller's choices on a listing, copied to the new
// draft when they relist an ended auction. relistResetColumns is every other
// column: state, staff decisions, purchases and consents that belong to the old
// listing. A new listings column must be added to one of them
// (TestRelistCoversEveryListingColumn).
var (
	relistCarriedColumns = []string{
		"product_id", "asking_price_cents", "currency", "listing_type", "reserve_price_cents", "auction_days",
		"sale_reason", "support_days", "non_compete_months",
		"require_verified_identity", "require_proof_of_funds", "use_loi", "sale_types_accepted",
		"early_access_opt_out", "social_autopost_opt_out",
	}
	relistResetColumns = []string{
		"id", "status", "created_at", "updated_at", "published_at",
		// The seller confirms the price and signs the handover contract again for the new listing.
		"price_confirmed_at", "handover_signed_at", "handover_signed_name",
		"ends_at", "current_bid_cents", "bid_count", "high_bidder_id",
		"removed_at", "removal_reason", "removed_by", "suspension_removed_at", "review_note", "submitted_at",
		"public_at", "public_matched_at", "matches_computed_at", "draft_reminded_at",
		// One plan entitlement pays for one listing.
		"plan", "plan_entitlement_id", "plan_fee_bps", "plan_homepage_days", "homepage_until", "requested_plan", "plan_refund_due_at",
		// Staff agree managed-sale terms per listing.
		"managed_fee_bps", "broker_id", "broker_set_at",
	}
)

// CreateRelistedDraft starts a draft with the same seller choices as an earlier
// listing. The inclusions are separate rows: copy them with ReplaceInclusions.
func CreateRelistedDraft(ctx context.Context, db DBTX, fromID uuid.UUID) (uuid.UUID, error) {
	cols := strings.Join(relistCarriedColumns, ", ")
	var id uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO listings (status, `+cols+`)
		SELECT 'draft', `+cols+` FROM listings WHERE id = $1 RETURNING id`, fromID).Scan(&id)
	return id, translate(err)
}

// ListingPatch updates draft listing fields (nil = unchanged).
type ListingPatch struct {
	ListingType        *string
	ReservePriceCents  *int64
	AuctionDays        *int
	AskingPriceCents   *int64
	SaleReason         *string
	SupportDays        *int
	NonCompeteMonths   *int
	HandoverSignedName *string
	// ConfirmPrice stamps price_confirmed_at; ClearPriceConfirmation resets it.
	ConfirmPrice           bool
	ClearPriceConfirmation bool
	// ClearAuction removes the reserve and duration (switching to fixed price).
	ClearAuction bool
	// Buyer requirements. Nil leaves the stored value.
	RequireVerifiedIdentity *bool
	RequireProofOfFunds     *bool
	UseLOI                  *bool
	// Currency is the listing currency. Nil leaves it.
	Currency *string
	// SocialAutopostOptOut keeps the listing off Product Exit's social pages.
	SocialAutopostOptOut *bool
}

// UpdateListing applies a patch to a listing.
func UpdateListing(ctx context.Context, db DBTX, listingID uuid.UUID, p ListingPatch) error {
	_, err := db.Exec(ctx, `
		UPDATE listings SET
		    asking_price_cents = COALESCE($2, asking_price_cents),
		    sale_reason = COALESCE($3, sale_reason),
		    support_days = COALESCE($4, support_days),
		    non_compete_months = COALESCE($5, non_compete_months),
		    price_confirmed_at = CASE WHEN $6 THEN now() WHEN $7 THEN NULL ELSE price_confirmed_at END,
		    listing_type = COALESCE($8, listing_type),
		    reserve_price_cents = CASE WHEN $11 THEN NULL ELSE COALESCE($9, reserve_price_cents) END,
		    auction_days = CASE WHEN $11 THEN NULL ELSE COALESCE($10, auction_days) END,
		    handover_signed_name = COALESCE($12, handover_signed_name),
		    handover_signed_at = CASE WHEN $12::text IS NOT NULL THEN now() ELSE handover_signed_at END,
		    require_verified_identity = COALESCE($13, require_verified_identity),
		    require_proof_of_funds = COALESCE($14, require_proof_of_funds),
		    use_loi = COALESCE($15, use_loi),
		    currency = COALESCE($16, currency),
		    social_autopost_opt_out = COALESCE($17, social_autopost_opt_out),
		    updated_at = now()
		WHERE id = $1`, listingID, p.AskingPriceCents, p.SaleReason, p.SupportDays, p.NonCompeteMonths,
		p.ConfirmPrice, p.ClearPriceConfirmation, p.ListingType, p.ReservePriceCents, p.AuctionDays, p.ClearAuction,
		p.HandoverSignedName, p.RequireVerifiedIdentity, p.RequireProofOfFunds, p.UseLOI, p.Currency, p.SocialAutopostOptOut)
	return err
}

// ReplaceInclusions replaces a listing's "what's included" list.
func ReplaceInclusions(ctx context.Context, db DBTX, listingID uuid.UUID, labels []string) error {
	if _, err := db.Exec(ctx, `DELETE FROM listing_inclusions WHERE listing_id = $1`, listingID); err != nil {
		return err
	}
	for i, label := range labels {
		if _, err := db.Exec(ctx,
			`INSERT INTO listing_inclusions (listing_id, label, position) VALUES ($1, $2, $3)`,
			listingID, label, i); err != nil {
			return err
		}
	}
	return nil
}

// PublishListing moves a draft listing to published. Auctions start now and
// end after their duration.
func PublishListing(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = 'published', published_at = now(), updated_at = now(),
		    public_at = `+publicAtSQL+`, public_matched_at = NULL,
		    homepage_until = CASE WHEN plan_homepage_days > 0 THEN COALESCE(homepage_until,
		        (`+publicAtSQL+`) + make_interval(days => plan_homepage_days)) END,
		    requested_plan = '',
		    ends_at = CASE WHEN listing_type = 'auction' THEN now() + make_interval(days => auction_days) END
		WHERE id = $1 AND status = 'draft'`, listingID)
	return err
}

// LatestMRR returns the most recent month's MRR, or nil without metrics.
func LatestMRR(ctx context.Context, db DBTX, productID uuid.UUID) (*int64, error) {
	var mrr int64
	err := db.QueryRow(ctx, `SELECT mrr_cents FROM product_metrics WHERE product_id = $1
		ORDER BY period DESC, (source = 'self_reported') LIMIT 1`, productID).Scan(&mrr)
	if err := translate(err); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &mrr, nil
}

// GetUserKYC returns a user's KYC status.
func GetUserKYC(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var s string
	err := db.QueryRow(ctx, `SELECT kyc_status FROM users WHERE id = $1`, userID).Scan(&s)
	return s, translate(err)
}

// listingOnRecordSQL is true for a listing l that buyers or staff have a record
// of which deleting it would erase: messages, NDA signatures, a user's report or
// a check on the people involved, or its removal by staff.
const listingOnRecordSQL = `(l.status = 'removed'
	OR EXISTS (SELECT 1 FROM conversations rc WHERE rc.listing_id = l.id)
	OR EXISTS (SELECT 1 FROM nda_signatures rs WHERE rs.listing_id = l.id)
	OR EXISTS (SELECT 1 FROM listing_flags rf WHERE rf.listing_id = l.id
	            AND (rf.source = 'user' OR rf.reason IN ('possible_shill', 'party_suspended'))))`

// ProductActivity counts the offers and bids ever made on a product's listings,
// and says whether any of them is on record otherwise (listingOnRecordSQL).
func ProductActivity(ctx context.Context, db DBTX, productID uuid.UUID) (offers, bids int, onRecord bool, err error) {
	err = db.QueryRow(ctx, `
		SELECT (SELECT count(*)::int FROM offers o JOIN listings l ON l.id = o.listing_id WHERE l.product_id = $1),
		       (SELECT count(*)::int FROM bids b JOIN listings l ON l.id = b.listing_id WHERE l.product_id = $1),
		       EXISTS (SELECT 1 FROM listings l WHERE l.product_id = $1 AND `+listingOnRecordSQL+`)`,
		productID).Scan(&offers, &bids, &onRecord)
	return offers, bids, onRecord, err
}

// DeleteProduct removes a product and its listings. Rows that hang off them
// (inclusions, conversations, sources, metrics) cascade; offers, bids and deals
// are RESTRICT, so the caller must have confirmed there are none.
func DeleteProduct(ctx context.Context, db DBTX, productID uuid.UUID) error {
	// Posts on Product Exit's social pages outlive the listing row until taken down.
	if err := detachProductSocialPosts(ctx, db, productID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM listings WHERE product_id = $1`, productID); err != nil {
		return err
	}
	// The report describes only this product. What was paid for it stays in billing_purchases.
	if _, err := db.Exec(ctx, `DELETE FROM valuation_reports WHERE product_id = $1`, productID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
	return err
}

// ProductName returns the name of a listing's product.
func ProductName(ctx context.Context, db DBTX, listingID uuid.UUID) (string, error) {
	var name string
	err := db.QueryRow(ctx, `SELECT p.name FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID).Scan(&name)
	return name, translate(err)
}

// SetAskingPrice sets a listing's asking price. The caller has locked the
// listing and checked the rules.
func SetAskingPrice(ctx context.Context, db DBTX, listingID uuid.UUID, cents int64) error {
	_, err := db.Exec(ctx, `UPDATE listings SET asking_price_cents = $2 WHERE id = $1`, listingID, cents)
	return err
}
