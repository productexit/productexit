package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// MatchSubject is what buyers are matched against.
type MatchSubject struct {
	SellerID         uuid.UUID
	Status           string
	Category         string
	BillingModel     string
	Channel          bool // a social channel: no MRR, and BillingModel is a placeholder
	Currency         string
	PriceCents       int64
	MRRCents         *int64 // latest month, post-revenue products only
	FinancialsHidden bool
	ComputedAt       *time.Time
}

// GetMatchSubject reads and locks a listing for matching.
func GetMatchSubject(ctx context.Context, db DBTX, listingID uuid.UUID) (MatchSubject, error) {
	var m MatchSubject
	err := db.QueryRow(ctx, `
		SELECT p.owner_id, l.status, p.category, p.billing_model, NOT (`+notChannelSQL+`), trim(l.currency), `+priceSQL+`,
		       (SELECT pm.mrr_cents FROM product_metrics pm WHERE pm.product_id = p.id AND p.stage = 'post_revenue'
		        ORDER BY pm.period DESC, (pm.source = 'self_reported'), pm.id DESC LIMIT 1),
		       `+ndaHidesSQL(models.NDASectionFinancials)+`, l.matches_computed_at
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1 FOR NO KEY UPDATE OF l`, listingID).
		Scan(&m.SellerID, &m.Status, &m.Category, &m.BillingModel, &m.Channel, &m.Currency, &m.PriceCents, &m.MRRCents, &m.FinancialsHidden, &m.ComputedAt)
	return m, translate(err)
}

// ProfileCriteria is what a buyer profile asks for. Budgets and MRR are US dollars.
type ProfileCriteria struct {
	UserID                     uuid.UUID
	BudgetMin, BudgetMax       *int64
	Categories, BusinessModels []string
	MinMRR, MaxMRR             *int64
}

// CandidateProfiles returns the buyer profiles that state at least one criterion
// and whose category and business model criteria allow the listing. A channel has
// no business model or MRR, so those criteria neither exclude it nor, on their
// own, make a match.
func CandidateProfiles(ctx context.Context, db DBTX, subject MatchSubject) ([]ProfileCriteria, error) {
	rows, err := db.Query(ctx, `
		SELECT bp.user_id, bp.budget_min_cents, bp.budget_max_cents, bp.categories, bp.business_models,
		       bp.min_mrr_cents, bp.max_mrr_cents
		FROM buyer_profiles bp JOIN users u ON u.id = bp.user_id
		WHERE bp.user_id <> $1 AND `+matchableUserSQL+`
		  AND (cardinality(bp.categories) = 0 OR $2 = ANY(bp.categories))
		  AND ($4 OR cardinality(bp.business_models) = 0 OR $3 = ANY(bp.business_models))
		  AND (cardinality(bp.categories) > 0 OR COALESCE(bp.budget_min_cents, bp.budget_max_cents) IS NOT NULL
		       OR (NOT $4 AND (cardinality(bp.business_models) > 0
		                       OR COALESCE(bp.min_mrr_cents, bp.max_mrr_cents) IS NOT NULL)))`,
		subject.SellerID, subject.Category, subject.BillingModel, subject.Channel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProfileCriteria
	for rows.Next() {
		var c ProfileCriteria
		if err := rows.Scan(&c.UserID, &c.BudgetMin, &c.BudgetMax, &c.Categories, &c.BusinessModels, &c.MinMRR, &c.MaxMRR); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// matchableUserSQL is true for an account (aliased u) that can be a match.
const matchableUserSQL = `u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL`

// SearchToMatch is a saved search considered for matching.
type SearchToMatch struct {
	UserID uuid.UUID
	ID     uuid.UUID
	Query  []byte
}

// SearchesToMatch returns every saved search of an account that can be a match.
func SearchesToMatch(ctx context.Context, db DBTX, sellerID uuid.UUID) ([]SearchToMatch, error) {
	rows, err := db.Query(ctx, `
		SELECT s.user_id, s.id, s.query FROM saved_searches s JOIN users u ON u.id = s.user_id
		WHERE s.user_id <> $1 AND `+matchableUserSQL+` ORDER BY s.user_id, s.id`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchToMatch
	for rows.Next() {
		var s SearchToMatch
		if err := rows.Scan(&s.UserID, &s.ID, &s.Query); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// BuyerMatch is how a buyer matched.
type BuyerMatch struct {
	FromProfile, FromSearch bool
}

// ReplaceMatches stores a listing's matches.
func ReplaceMatches(ctx context.Context, db DBTX, listingID uuid.UUID, matches map[uuid.UUID]BuyerMatch) error {
	if _, err := db.Exec(ctx, `DELETE FROM listing_buyer_matches WHERE listing_id = $1`, listingID); err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(matches))
	profile := make([]bool, 0, len(matches))
	search := make([]bool, 0, len(matches))
	for id, m := range matches {
		ids = append(ids, id)
		profile = append(profile, m.FromProfile)
		search = append(search, m.FromSearch)
	}
	if _, err := db.Exec(ctx, `INSERT INTO listing_buyer_matches (listing_id, buyer_id, from_profile, from_search)
		SELECT $1, * FROM unnest($2::uuid[], $3::boolean[], $4::boolean[])`, listingID, ids, profile, search); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE listings SET matches_computed_at = now() WHERE id = $1`, listingID)
	return err
}

// invitableSQL is true when match m can be invited now: they have a buyer
// profile open to invitations, haven't been invited to or acted on this
// listing, are under the weekly cap ($2), and neither they nor the seller has
// blocked the other. It expects the listing id as $1.
// $3 limits it to Pro buyers (true while the listing is in early access) and $4
// is the Pro plan's grant name.
var invitableSQL = `m.listing_id = $1
	AND EXISTS (SELECT 1 FROM users u WHERE u.id = m.buyer_id AND ` + matchableUserSQL + `)
	AND EXISTS (SELECT 1 FROM buyer_profiles bp WHERE bp.user_id = m.buyer_id AND bp.open_to_invitations)
	AND NOT EXISTS (SELECT 1 FROM listing_invitations i WHERE i.listing_id = $1 AND i.buyer_id = m.buyer_id)
	AND NOT EXISTS (SELECT 1 FROM offers o WHERE o.listing_id = $1 AND o.buyer_id = m.buyer_id)
	AND NOT EXISTS (SELECT 1 FROM bids b WHERE b.listing_id = $1 AND b.bidder_id = m.buyer_id)
	AND NOT EXISTS (SELECT 1 FROM listings sl JOIN products sp ON sp.id = sl.product_id
	                WHERE sl.id = $1 AND ` + blockedSQL("sp.owner_id", "m.buyer_id") + `)
	AND (SELECT count(*) FROM listing_invitations i
	     WHERE i.buyer_id = m.buyer_id AND i.created_at > now() - interval '7 days') < $2
	AND (NOT $3::boolean OR ` + userRightSQL("m.buyer_id", "$4::text") + `)`

// MatchCounts returns how many buyers match a listing and how many can be invited now.
func MatchCounts(ctx context.Context, db DBTX, listingID uuid.UUID, weeklyCap int, membersOnly bool) (matched, invitable int, err error) {
	err = db.QueryRow(ctx, `
		SELECT (SELECT count(*)::int FROM listing_buyer_matches m WHERE m.listing_id = $1),
		       (SELECT count(*)::int FROM listing_buyer_matches m WHERE `+invitableSQL+`)`,
		listingID, weeklyCap, membersOnly, models.BuyerPro).Scan(&matched, &invitable)
	return matched, invitable, err
}

// InvitableBuyers returns the strongest invitable matches: matched both ways
// first, then profile matches, then verified funds and identity.
func InvitableBuyers(ctx context.Context, db DBTX, listingID uuid.UUID, weeklyCap int, membersOnly bool, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT m.buyer_id FROM listing_buyer_matches m
		WHERE `+invitableSQL+`
		ORDER BY (m.from_profile AND m.from_search) DESC, m.from_profile DESC,
		         EXISTS (SELECT 1 FROM proof_of_funds pf WHERE pf.user_id = m.buyer_id AND pf.status = 'verified' AND pf.expires_at > now()) DESC,
		         (SELECT u.kyc_status = 'verified' FROM users u WHERE u.id = m.buyer_id) DESC,
		         (SELECT count(*) FROM listing_invitations i WHERE i.buyer_id = m.buyer_id AND i.created_at > now() - interval '7 days'),
		         md5(m.buyer_id::text || $1::text)
		LIMIT $5`, listingID, weeklyCap, membersOnly, models.BuyerPro, limit)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

// InsertInvitation records an invitation and returns its id.
func InsertInvitation(ctx context.Context, db DBTX, listingID, buyerID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO listing_invitations (listing_id, buyer_id) VALUES ($1, $2) RETURNING id`,
		listingID, buyerID).Scan(&id)
	return id, translate(err)
}

// InvitationCounts returns a listing's invitations: sent, declined and the reasons.
func InvitationCounts(ctx context.Context, db DBTX, listingID uuid.UUID) (sent, declined int, reasons map[string]int, err error) {
	rows, err := db.Query(ctx, `SELECT COALESCE(decline_reason, ''), count(*)::int FROM listing_invitations
		WHERE listing_id = $1 GROUP BY 1`, listingID)
	if err != nil {
		return 0, 0, nil, err
	}
	defer rows.Close()
	reasons = map[string]int{}
	for rows.Next() {
		var reason string
		var n int
		if err := rows.Scan(&reason, &n); err != nil {
			return 0, 0, nil, err
		}
		sent += n
		if reason != "" {
			declined += n
			reasons[reason] = n
		}
	}
	return sent, declined, reasons, rows.Err()
}

// InvitationRow is a buyer's invitation before its listing card is attached.
type InvitationRow struct {
	ID            uuid.UUID
	ListingID     uuid.UUID
	CreatedAt     time.Time
	DeclinedAt    *time.Time
	DeclineReason *string
}

// InvitationsFor lists a buyer's invitations to listings that can still be seen, newest first.
func InvitationsFor(ctx context.Context, db DBTX, buyerID uuid.UUID, limit int) ([]InvitationRow, error) {
	rows, err := db.Query(ctx, `
		SELECT i.id, i.listing_id, i.created_at, i.declined_at, i.decline_reason
		FROM listing_invitations i JOIN listings l ON l.id = i.listing_id
		WHERE i.buyer_id = $1 AND l.status IN ('published', 'under_offer', 'ended', 'sold')
		ORDER BY i.created_at DESC, i.id LIMIT $2`, buyerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InvitationRow
	for rows.Next() {
		var r InvitationRow
		if err := rows.Scan(&r.ID, &r.ListingID, &r.CreatedAt, &r.DeclinedAt, &r.DeclineReason); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeclineInvitation records "not interested" on the buyer's own invitation. A
// second answer replaces the reason. ErrNotFound when it isn't theirs.
func DeclineInvitation(ctx context.Context, db DBTX, buyerID, invitationID uuid.UUID, reason string) error {
	tag, err := db.Exec(ctx, `UPDATE listing_invitations SET declined_at = COALESCE(declined_at, now()), decline_reason = $3
		WHERE id = $2 AND buyer_id = $1`, buyerID, invitationID, reason)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// OwnedPublishedListing locks the published listing of a product the user owns
// and returns when its matches were last rebuilt.
func OwnedPublishedListing(ctx context.Context, db DBTX, ownerID, productID uuid.UUID) (uuid.UUID, *time.Time, error) {
	var id uuid.UUID
	var computed *time.Time
	err := db.QueryRow(ctx, `SELECT l.id, l.matches_computed_at FROM listings l JOIN products p ON p.id = l.product_id
		WHERE p.id = $1 AND p.owner_id = $2 AND l.status = 'published'
		ORDER BY l.created_at DESC LIMIT 1 FOR NO KEY UPDATE OF l`, productID, ownerID).Scan(&id, &computed)
	return id, computed, translate(err)
}

// LockInvitations serialises invitation sending until the transaction ends.
func LockInvitations(ctx context.Context, db DBTX) error {
	_, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('productexit:listing_invitations'))`)
	return err
}
