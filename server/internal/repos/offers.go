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

// ListingForOffer is the listing state an offer decision depends on.
type ListingForOffer struct {
	ID               uuid.UUID
	ProductID        uuid.UUID
	SellerID         uuid.UUID
	Status           string
	ListingType      string
	ProductName      string
	AskingPriceCents int64 // fixed price, or the auction's starting bid
	Currency         string
	SupportDays      *int
	NonCompeteMonths *int
	// Auction state.
	ReservePriceCents *int64
	EndsAt            *time.Time
	CurrentBidCents   *int64
	BidCount          int
	HighBidderID      *uuid.UUID
	// Buyer requirements, enforced before an offer or a bid.
	RequireVerifiedIdentity bool
	RequireProofOfFunds     bool
	UseLOI                  bool
	// PlanFeeBps replaces the platform success fee when the listing sets one
	// (listingFeeSQL: a waived seller, a managed sale or a paid plan).
	PlanFeeBps *int
	// SaleTypes are the sale types the seller accepts (asset, share).
	SaleTypes []string
	// AssetType is what is being sold (models.AssetTypes).
	AssetType string
}

// listingFeeSQL is the success fee a deal on listing l records, or NULL for
// the platform's success_fee_bps: 0 while an admin has waived the seller's fee
// (users.success_fee_waived) or promotes the listing, else the managed-sale fee, else a paid plan's.
const listingFeeSQL = `(CASE WHEN (SELECT u.success_fee_waived FROM products fp JOIN users u ON u.id = fp.owner_id
	WHERE fp.id = l.product_id) OR ` + activeListingPromotionSQL + ` THEN 0
	ELSE COALESCE(l.managed_fee_bps, CASE WHEN ` + effectivePlanSQL + ` <> 'basic' THEN l.plan_fee_bps END) END)`

// LockListing loads a listing with a row lock (use inside a tx).
func LockListing(ctx context.Context, db DBTX, id uuid.UUID) (ListingForOffer, error) {
	var l ListingForOffer
	err := db.QueryRow(ctx, `
		SELECT l.id, l.product_id, p.name, p.owner_id, l.status, l.listing_type, l.asking_price_cents, l.currency,
		       l.support_days, l.non_compete_months,
		       l.reserve_price_cents, l.ends_at, l.current_bid_cents, l.bid_count, l.high_bidder_id,
		       l.require_verified_identity, l.require_proof_of_funds, l.use_loi,
		       `+listingFeeSQL+`, l.sale_types_accepted, p.asset_type
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1 FOR UPDATE OF l`, id).
		Scan(&l.ID, &l.ProductID, &l.ProductName, &l.SellerID, &l.Status, &l.ListingType, &l.AskingPriceCents, &l.Currency,
			&l.SupportDays, &l.NonCompeteMonths,
			&l.ReservePriceCents, &l.EndsAt, &l.CurrentBidCents, &l.BidCount, &l.HighBidderID,
			&l.RequireVerifiedIdentity, &l.RequireProofOfFunds, &l.UseLOI, &l.PlanFeeBps, &l.SaleTypes, &l.AssetType)
	l.Currency = strings.TrimSpace(l.Currency)
	return l, translate(err)
}

// ChannelOnBrandAccount reports whether a channel is on a Brand Account. A channel
// with no saved details counts as not on one, so its checklist starts there.
func ChannelOnBrandAccount(ctx context.Context, db DBTX, productID uuid.UUID) (onBrandAccount bool, err error) {
	err = translate(db.QueryRow(ctx, `SELECT brand_account FROM channel_details WHERE product_id = $1`, productID).Scan(&onBrandAccount))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return onBrandAccount, err
}

// NewOffer is a proposal to insert. A zero ParentID starts a thread.
type NewOffer struct {
	ListingID, BuyerID uuid.UUID
	ParentID           uuid.UUID
	ThreadID           uuid.UUID // the parent's thread; ignored for the first offer
	ProposedBy         string    // buyer | seller
	AmountCents        int64
	Currency           string
	Message, TermsNote string
	ExpiresAt          time.Time
	InspectionDays     *int
	SupportDays        *int
	SaleType           string // asset | share; empty means asset
}

// CreateOffer inserts a pending offer. ErrConflict if the buyer already has one.
func CreateOffer(ctx context.Context, db DBTX, o NewOffer) (uuid.UUID, error) {
	id := uuid.New()
	thread := id
	var parent *uuid.UUID
	if o.ParentID != uuid.Nil {
		thread = o.ThreadID
		parent = &o.ParentID
	}
	if o.ProposedBy == "" {
		o.ProposedBy = "buyer"
	}
	_, err := db.Exec(ctx, `
		INSERT INTO offers (id, thread_id, parent_offer_id, listing_id, buyer_id, proposed_by, amount_cents, currency, message,
		                    terms_note, expires_at, inspection_days, support_days, sale_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		id, thread, parent, o.ListingID, o.BuyerID, o.ProposedBy, o.AmountCents, o.Currency, o.Message, o.TermsNote,
		o.ExpiresAt, o.InspectionDays, o.SupportDays, saleTypeOrAsset(o.SaleType))
	return id, translate(err)
}

// OfferRow is an offer with the parties needed to authorize changes.
type OfferRow struct {
	ID             uuid.UUID
	ThreadID       uuid.UUID
	ListingID      uuid.UUID
	BuyerID        uuid.UUID
	AmountCents    int64
	Currency       string
	Status         string
	ProposedBy     string
	ExpiresAt      *time.Time
	InspectionDays *int
	SupportDays    *int
	SaleType       string
	Message        string
	TermsNote      string
	PausedAt       *time.Time // its clock is stopped while another buyer has exclusivity
}

const offerRowCols = `id, thread_id, listing_id, buyer_id, amount_cents, currency, status, proposed_by, expires_at,
		inspection_days, support_days, message, terms_note, sale_type, paused_at`

func scanOfferRow(row interface{ Scan(...any) error }) (OfferRow, error) {
	var o OfferRow
	err := row.Scan(&o.ID, &o.ThreadID, &o.ListingID, &o.BuyerID, &o.AmountCents, &o.Currency, &o.Status, &o.ProposedBy, &o.ExpiresAt,
		&o.InspectionDays, &o.SupportDays, &o.Message, &o.TermsNote, &o.SaleType, &o.PausedAt)
	o.Currency = strings.TrimSpace(o.Currency)
	return o, err
}

// OfferListingID returns the listing an offer is on, without locking anything.
// An offer never moves to another listing, so it can be read before the locks.
func OfferListingID(ctx context.Context, db DBTX, id uuid.UUID) (uuid.UUID, error) {
	var listingID uuid.UUID
	err := db.QueryRow(ctx, `SELECT listing_id FROM offers WHERE id = $1`, id).Scan(&listingID)
	return listingID, translate(err)
}

// LockOffer loads an offer with a row lock (use inside a tx). The caller
// already holds the listing's lock: the order is always listing, then offers.
func LockOffer(ctx context.Context, db DBTX, id uuid.UUID) (OfferRow, error) {
	o, err := scanOfferRow(db.QueryRow(ctx, `SELECT `+offerRowCols+` FROM offers WHERE id = $1 FOR UPDATE`, id))
	return o, translate(err)
}

// ThreadRounds counts the proposals made so far in an offer thread.
func ThreadRounds(ctx context.Context, db DBTX, threadID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM offers WHERE thread_id = $1`, threadID).Scan(&n)
	return n, err
}

// dueOfferSQL is an open offer past its expiry. A paused one is frozen.
const dueOfferSQL = `status = 'pending' AND paused_at IS NULL AND expires_at < now()`

// DueOffer returns one offer past its expiry whose listing nobody else holds,
// with that listing locked; ErrNotFound when there is none. It skips the ids in
// exclude. The offer itself is not locked yet: ExpireOffer re-checks it.
func DueOffer(ctx context.Context, db DBTX, exclude []uuid.UUID) (id, listingID uuid.UUID, err error) {
	if exclude == nil {
		exclude = []uuid.UUID{}
	}
	err = db.QueryRow(ctx, `
		SELECT o.id, l.id FROM listings l
		JOIN (SELECT id, listing_id, expires_at FROM offers WHERE `+dueOfferSQL+` AND id <> ALL($1)) o ON o.listing_id = l.id
		ORDER BY o.expires_at LIMIT 1 FOR UPDATE OF l SKIP LOCKED`, exclude).Scan(&id, &listingID)
	return id, listingID, translate(err)
}

// ExpireOffer marks an offer expired if it is still due. ErrNotFound when it
// was decided meanwhile or someone else has it. The caller holds the listing's lock.
func ExpireOffer(ctx context.Context, db DBTX, id uuid.UUID) (OfferRow, error) {
	o, err := scanOfferRow(db.QueryRow(ctx, `
		UPDATE offers SET status = 'expired', decided_at = now()
		WHERE id = (SELECT id FROM offers WHERE id = $1 AND `+dueOfferSQL+` FOR UPDATE SKIP LOCKED)
		RETURNING `+offerRowCols, id))
	return o, translate(err)
}

// SetOfferStatus records a decision on a pending offer.
func SetOfferStatus(ctx context.Context, db DBTX, id uuid.UUID, status string) error {
	_, err := db.Exec(ctx,
		`UPDATE offers SET status = $2, decided_at = now() WHERE id = $1 AND status = 'pending'`, id, status)
	return err
}

// DeclineOtherOffers declines every other pending offer on a listing and returns them.
func DeclineOtherOffers(ctx context.Context, db DBTX, listingID, keep uuid.UUID) ([]OfferRow, error) {
	rows, err := db.Query(ctx, `
		UPDATE offers SET status = 'declined', decided_at = now()
		WHERE listing_id = $1 AND id <> $2 AND status = 'pending'
		RETURNING id, listing_id, buyer_id, amount_cents, currency, status`, listingID, keep)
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

// latestInThread keeps one row per negotiation: the newest proposal.
const latestInThread = `NOT EXISTS (SELECT 1 FROM offers c WHERE c.parent_offer_id = o.id)`

const offerSelect = `
	SELECT o.id, o.listing_id, p.asset_type, p.name, b.display_name, o.amount_cents, o.currency, o.message, o.status,
	       o.created_at, o.decided_at, d.id, o.thread_id, o.proposed_by, o.expires_at, o.inspection_days, o.support_days, o.terms_note,
	       o.paused_at
	FROM offers o
	JOIN listings l ON l.id = o.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users b ON b.id = o.buyer_id
	LEFT JOIN deals d ON d.offer_id = o.id`

func scanOffers(ctx context.Context, db DBTX, sql string, args ...any) ([]models.Offer, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Offer{}
	for rows.Next() {
		var o models.Offer
		if err := rows.Scan(&o.ID, &o.ListingID, &o.AssetType, &o.ProductName, &o.BuyerName, &o.AmountCents, &o.Currency,
			&o.Message, &o.Status, &o.CreatedAt, &o.DecidedAt, &o.DealID,
			&o.ThreadID, &o.ProposedBy, &o.ExpiresAt, &o.InspectionDays, &o.SupportDays, &o.TermsNote, &o.PausedAt); err != nil {
			return nil, err
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, attachHistory(ctx, db, out)
}

// awaiting says who must answer an offer: the other side from whoever proposed it.
func awaiting(status, proposedBy string) string {
	if status != models.OfferPending {
		return ""
	}
	if proposedBy == "seller" {
		return "buyer"
	}
	return "seller"
}

// attachHistory fills Round, History and Awaiting on a set of offers.
func attachHistory(ctx context.Context, db DBTX, offers []models.Offer) error {
	if len(offers) == 0 {
		return nil
	}
	threads := make([]uuid.UUID, len(offers))
	for i, o := range offers {
		threads[i] = o.ThreadID
	}
	steps, err := threadSteps(ctx, db, threads)
	if err != nil {
		return err
	}
	for i := range offers {
		offers[i].History = steps[offers[i].ThreadID]
		if offers[i].History == nil {
			offers[i].History = []models.OfferStep{}
		}
		offers[i].Round = len(offers[i].History)
		offers[i].Awaiting = awaiting(offers[i].Status, offers[i].ProposedBy)
	}
	return nil
}

func threadSteps(ctx context.Context, db DBTX, threads []uuid.UUID) (map[uuid.UUID][]models.OfferStep, error) {
	rows, err := db.Query(ctx, `SELECT thread_id, id, proposed_by, amount_cents, message, inspection_days, support_days, terms_note, status, created_at
		FROM offers WHERE thread_id = ANY($1) ORDER BY created_at, id`, threads)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]models.OfferStep{}
	for rows.Next() {
		var thread uuid.UUID
		var s models.OfferStep
		if err := rows.Scan(&thread, &s.ID, &s.ProposedBy, &s.AmountCents, &s.Message, &s.InspectionDays, &s.SupportDays, &s.TermsNote, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		out[thread] = append(out[thread], s)
	}
	return out, rows.Err()
}

// OffersByBuyer lists a buyer's offers, newest first.
func OffersByBuyer(ctx context.Context, db DBTX, buyerID uuid.UUID) ([]models.Offer, error) {
	// The buyer sees the listing's name only once its NDA lets them.
	sql := strings.Replace(offerSelect, "p.name", listingNameSQL("$1"), 1)
	return scanOffers(ctx, db, sql+` WHERE o.buyer_id = $1 AND `+latestInThread+` ORDER BY o.created_at DESC LIMIT 100`, buyerID)
}

// OffersForSeller lists offers on the listings the seller made, also after a sale
// moved the product to its buyer: open ones first,
// then newest first.
func OffersForSeller(ctx context.Context, db DBTX, sellerID uuid.UUID) ([]models.ReceivedOffer, error) {
	rows, err := db.Query(ctx, `
		SELECT o.id, o.listing_id, p.asset_type, p.name, b.display_name, o.amount_cents, o.currency, o.message, o.status,
		       o.created_at, o.decided_at, d.id, p.id, l.asking_price_cents, l.status,
		       COALESCE(l.support_days, 0), COALESCE(l.non_compete_months, 0), o.buyer_id,
		       o.thread_id, o.proposed_by, o.expires_at, o.inspection_days, o.support_days, o.terms_note, o.paused_at, l.use_loi, o.sale_type,
		       `+listingFeeSQL+`
		FROM offers o
		JOIN listings l ON l.id = o.listing_id
		JOIN products p ON p.id = l.product_id
		JOIN users b ON b.id = o.buyer_id
		LEFT JOIN deals d ON d.offer_id = o.id
		WHERE `+listedBySQL+` = $1 AND `+latestInThread+`
		ORDER BY (o.status = 'pending') DESC, o.created_at DESC
		LIMIT 200`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var baseFee int
	if err := GetSetting(ctx, db, "success_fee_bps", &baseFee); err != nil {
		return nil, fmt.Errorf("success_fee_bps: %w", err)
	}
	out := []models.ReceivedOffer{}
	for rows.Next() {
		var o models.ReceivedOffer
		var listingFee *int
		if err := rows.Scan(&o.ID, &o.ListingID, &o.AssetType, &o.ProductName, &o.BuyerName, &o.AmountCents, &o.Currency,
			&o.Message, &o.Status, &o.CreatedAt, &o.DecidedAt, &o.DealID, &o.ProductID, &o.AskingPriceCents,
			&o.ListingStatus, &o.SupportDays, &o.NonCompeteMonths, &o.BuyerID,
			// SupportDays on the embedded offer is shadowed by ReceivedOffer.SupportDays
			// (the listing's own days), so the offer's proposed days stay qualified.
			&o.ThreadID, &o.ProposedBy, &o.ExpiresAt, &o.InspectionDays, &o.Offer.SupportDays, &o.TermsNote,
			&o.PausedAt, &o.UseLOI, &o.SaleType, &listingFee); err != nil {
			return nil, err
		}
		o.FeeBps = baseFee
		if listingFee != nil {
			o.FeeBps = *listingFee
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	flat := make([]models.Offer, len(out))
	for i := range out {
		flat[i] = out[i].Offer
	}
	if err := attachHistory(ctx, db, flat); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Offer = flat[i]
	}
	return out, nil
}

// PendingOffersForListing lists open offers on a listing, highest first.
func PendingOffersForListing(ctx context.Context, db DBTX, listingID uuid.UUID) ([]models.Offer, error) {
	return scanOffers(ctx, db,
		offerSelect+` WHERE o.listing_id = $1 AND o.status = 'pending' ORDER BY o.amount_cents DESC, o.created_at`,
		listingID)
}

// saleTypeOrAsset fills the default when a caller doesn't set a sale type.
func saleTypeOrAsset(t string) string {
	if t == "" {
		return "asset"
	}
	return t
}
