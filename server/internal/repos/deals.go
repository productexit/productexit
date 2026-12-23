package repos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// NewDeal holds the values for a deal created from an accepted offer.
type NewDeal struct {
	ListingID        uuid.UUID
	OfferID          *uuid.UUID // exactly one of OfferID and BidID
	BidID            *uuid.UUID
	BuyerID          uuid.UUID
	SellerID         uuid.UUID
	AmountCents      int64
	AskingPriceCents int64
	Currency         string
	FeeBps           int
	InspectionDays   int
	SupportDays      int
	NonCompeteMonths int
	// UsesLOI opens the deal on a letter of intent instead of the binding agreements.
	UsesLOI         bool
	LOIAssets       string
	DDDays          int
	ExclusivityDays int
	TargetClose     time.Time // zero leaves it unset
	LOISupportDays  int
	// SaleType is asset or share; empty means asset.
	SaleType string
}

// NewHandoverItem is a checklist entry generated when a deal opens.
type NewHandoverItem struct {
	Kind, Code, Title, Detail string
}

// CreateDeal inserts a deal with its agreements and handover checklist. The
// agreements start without text; they can't be signed until it is written.
func CreateDeal(ctx context.Context, db DBTX, d NewDeal, items []NewHandoverItem) (uuid.UUID, error) {
	var id uuid.UUID
	if d.SaleType == "" {
		d.SaleType = models.SaleAsset
	}
	status := models.DealAwaitingSignatures
	if d.UsesLOI {
		status = models.DealLOI
	}
	if d.DDDays == 0 {
		d.DDDays = 21
	}
	if d.ExclusivityDays == 0 {
		d.ExclusivityDays = d.DDDays
	}
	var target *time.Time
	if !d.TargetClose.IsZero() {
		target = &d.TargetClose
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO deals (listing_id, offer_id, bid_id, buyer_id, seller_id, amount_cents, asking_price_cents, currency,
		                   fee_bps, inspection_days, support_days, non_compete_months, status, uses_loi, loi_assets,
		                   dd_days, exclusivity_days, target_close, loi_support_days, payment_structure, sale_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21) RETURNING id`,
		d.ListingID, d.OfferID, d.BidID, d.BuyerID, d.SellerID, d.AmountCents, d.AskingPriceCents, d.Currency,
		d.FeeBps, d.InspectionDays, d.SupportDays, d.NonCompeteMonths, status, d.UsesLOI, d.LOIAssets,
		d.DDDays, d.ExclusivityDays, target, d.LOISupportDays, models.PaymentCashAtClose, d.SaleType).Scan(&id); err != nil {
		return id, translate(err)
	}
	for _, kind := range models.AgreementKindsFor(d.SaleType) {
		if _, err := db.Exec(ctx,
			`INSERT INTO deal_agreements (deal_id, kind) VALUES ($1, $2)`, id, kind); err != nil {
			return id, err
		}
	}
	for i, it := range items {
		if _, err := db.Exec(ctx, `
			INSERT INTO handover_items (deal_id, kind, code, title, detail, position) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, it.Kind, it.Code, it.Title, it.Detail, i); err != nil {
			return id, err
		}
	}
	return id, nil
}

const dealSelect = `
	SELECT d.id, d.number, d.status, CASE WHEN d.bid_id IS NULL THEN 'offer' ELSE 'auction' END,
	       d.status_before_dispute, d.listing_id, p.name,
	       b.id, b.display_name, s.id, s.display_name,
	       d.amount_cents, d.asking_price_cents, d.currency, d.fee_bps, d.inspection_days, d.support_days,
	       d.non_compete_months,
	       d.created_at, d.agreements_signed_at, d.funded_at, d.inspection_started_at, d.completed_at,
	       d.uses_loi, d.loi_assets, d.dd_days, d.exclusivity_days, d.target_close, d.loi_conditions, d.governing_law,
	       d.loi_support_days, d.payment_structure, d.loi_buyer_signed_at, d.loi_seller_signed_at,
	       d.loi_buyer_signed_name, d.loi_seller_signed_name, d.dd_ends_at, d.exclusivity_ends_at, d.proceed_requested_at,
	       d.sale_type, p.asset_type, d.upfront_cents,
	       d.sale_visibility, d.sale_visibility_answered_at, d.case_study_seller_consent_at,
	       d.case_study_buyer_consent_at, p.nda_mode, p.nda_hidden
	FROM deals d
	JOIN listings l ON l.id = d.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users b ON b.id = d.buyer_id
	JOIN users s ON s.id = d.seller_id`

func scanDeal(row interface{ Scan(...any) error }) (models.Deal, error) {
	var d models.Deal
	var number int64
	var answeredAt *time.Time
	var ndaMode string
	var ndaHidden []string
	err := row.Scan(&d.ID, &number, &d.Status, &d.Source, &d.StatusBeforeDispute, &d.ListingID, &d.ProductName,
		&d.Buyer.ID, &d.Buyer.DisplayName, &d.Seller.ID, &d.Seller.DisplayName,
		&d.AmountCents, &d.AskingPriceCents, &d.Currency, &d.FeeBps, &d.InspectionDays, &d.SupportDays,
		&d.NonCompeteMonths,
		&d.CreatedAt, &d.AgreementsSignedAt, &d.FundedAt, &d.InspectionStartedAt, &d.CompletedAt,
		&d.UsesLOI, &d.LOIAssets, &d.DDDays, &d.ExclusivityDays, &d.TargetClose, &d.LOIConditions, &d.GoverningLaw,
		&d.LOISupportDays, &d.PaymentStructure, &d.LOIBuyerSignedAt, &d.LOISellerSignedAt,
		&d.LOIBuyerSignedName, &d.LOISellerSignedName, &d.DDEndsAt, &d.ExclusivityEndsAt, &d.ProceedRequestedAt,
		&d.SaleType, &d.AssetType, &d.UpfrontCents,
		&d.SaleVisibility, &answeredAt, &d.SellerConsentAt, &d.BuyerConsentAt, &ndaMode, &ndaHidden)
	d.SaleVisibilityAnswered = answeredAt != nil
	d.SaleIdentityConfidential = models.NDASettings{Mode: ndaMode, Hidden: ndaHidden}.Hides(models.NDASectionIdentity)
	d.Reference = DealReference(number)
	d.Currency = strings.TrimSpace(d.Currency)
	d.BuyerID, d.SellerID = d.Buyer.ID, d.Seller.ID
	return d, translate(err)
}

// DealReference formats a deal number for people: SLB-2041.
func DealReference(number int64) string { return fmt.Sprintf("SLB-%d", number) }

// GetDeal loads a deal's core row. Use LockDeal inside transactions.
func GetDeal(ctx context.Context, db DBTX, id uuid.UUID) (models.Deal, error) {
	return scanDeal(db.QueryRow(ctx, dealSelect+` WHERE d.id = $1`, id))
}

// LockDeal loads a deal with a row lock on the deal (use inside a tx).
func LockDeal(ctx context.Context, db DBTX, id uuid.UUID) (models.Deal, error) {
	return scanDeal(db.QueryRow(ctx, dealSelect+` WHERE d.id = $1 FOR UPDATE OF d`, id))
}

// DealsForUser lists deals where the user is buyer or seller.
func DealsForUser(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.DealSummary, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, d.number, p.name, CASE WHEN d.buyer_id = $1 THEN 'buyer' ELSE 'seller' END, d.status,
		       d.amount_cents, d.currency, c.id, c.display_name, d.created_at
		FROM deals d
		JOIN listings l ON l.id = d.listing_id
		JOIN products p ON p.id = l.product_id
		JOIN users c ON c.id = CASE WHEN d.buyer_id = $1 THEN d.seller_id ELSE d.buyer_id END
		WHERE d.buyer_id = $1 OR d.seller_id = $1
		ORDER BY d.created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.DealSummary{}
	for rows.Next() {
		var s models.DealSummary
		var number int64
		if err := rows.Scan(&s.ID, &number, &s.ProductName, &s.Role, &s.Status, &s.AmountCents, &s.Currency,
			&s.Counterpart.ID, &s.Counterpart.DisplayName, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.Reference = DealReference(number)
		s.Currency = strings.TrimSpace(s.Currency)
		out = append(out, s)
	}
	return out, rows.Err()
}

// HandoverItems returns a deal's checklist in order.
func HandoverItems(ctx context.Context, db DBTX, dealID uuid.UUID) ([]models.HandoverItem, error) {
	rows, err := db.Query(ctx, `
		SELECT id, kind, code, title, detail, seller_sent_at, seller_note, buyer_confirmed_at
		FROM handover_items WHERE deal_id = $1 ORDER BY position, created_at`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.HandoverItem{}
	for rows.Next() {
		var it models.HandoverItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Code, &it.Title, &it.Detail, &it.SentAt, &it.SellerNote,
			&it.ConfirmedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LockHandoverItem loads one item of a deal with a row lock.
func LockHandoverItem(ctx context.Context, db DBTX, dealID, itemID uuid.UUID) (models.HandoverItem, error) {
	var it models.HandoverItem
	err := db.QueryRow(ctx, `
		SELECT id, kind, code, title, detail, seller_sent_at, seller_note, buyer_confirmed_at
		FROM handover_items WHERE id = $1 AND deal_id = $2 FOR UPDATE`, itemID, dealID).
		Scan(&it.ID, &it.Kind, &it.Code, &it.Title, &it.Detail, &it.SentAt, &it.SellerNote, &it.ConfirmedAt)
	return it, translate(err)
}

// SetItemSent marks an item sent (note) or clears it (sent=false).
func SetItemSent(ctx context.Context, db DBTX, itemID uuid.UUID, sent bool, note string) error {
	var err error
	if sent {
		_, err = db.Exec(ctx, `UPDATE handover_items SET seller_sent_at = now(), seller_note = $2 WHERE id = $1`, itemID, note)
	} else {
		_, err = db.Exec(ctx, `UPDATE handover_items SET seller_sent_at = NULL, seller_note = '' WHERE id = $1`, itemID)
	}
	return err
}

// SetItemConfirmed records or clears the buyer's confirmation.
func SetItemConfirmed(ctx context.Context, db DBTX, itemID uuid.UUID, confirmed bool) error {
	_, err := db.Exec(ctx,
		`UPDATE handover_items SET buyer_confirmed_at = CASE WHEN $2 THEN now() END WHERE id = $1`, itemID, confirmed)
	return err
}

// UnconfirmedItemCount counts items the buyer has not confirmed.
func UnconfirmedItemCount(ctx context.Context, db DBTX, dealID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx,
		`SELECT count(*)::int FROM handover_items WHERE deal_id = $1 AND buyer_confirmed_at IS NULL`, dealID).Scan(&n)
	return n, err
}

// Agreements returns a deal's agreements in a fixed order.
func Agreements(ctx context.Context, db DBTX, dealID uuid.UUID) ([]models.Agreement, error) {
	rows, err := db.Query(ctx, `
		SELECT kind, body, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name
		FROM deal_agreements WHERE deal_id = $1
		ORDER BY array_position($2::text[], kind)`, dealID, models.AgreementOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Agreement{}
	for rows.Next() {
		a := models.Agreement{Blanks: []models.AgreementBlank{}}
		if err := rows.Scan(&a.Kind, &a.Body, &a.BuyerSignedAt, &a.SellerSignedAt, &a.BuyerSignedName, &a.SellerSignedName); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SignAgreement records a party's signature and the name they typed.
// Returns false if that party already signed or the agreement has no text.
func SignAgreement(ctx context.Context, db DBTX, dealID uuid.UUID, kind string, asBuyer bool, signedName string) (bool, error) {
	at, nameCol := "seller_signed_at", "seller_signed_name"
	if asBuyer {
		at, nameCol = "buyer_signed_at", "buyer_signed_name"
	}
	tag, err := db.Exec(ctx, `UPDATE deal_agreements SET `+at+` = now(), `+nameCol+` = $3
		WHERE deal_id = $1 AND kind = $2 AND body <> '' AND `+at+` IS NULL`, dealID, kind, signedName)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// AllAgreementsSigned reports whether both parties signed every agreement. A
// signature on an agreement with no text doesn't count.
func AllAgreementsSigned(ctx context.Context, db DBTX, dealID uuid.UUID) (bool, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM deal_agreements
		WHERE deal_id = $1 AND (body = '' OR buyer_signed_at IS NULL OR seller_signed_at IS NULL)`, dealID).Scan(&n)
	return n == 0, err
}

// EmptyAgreementCount counts the deal's agreements that have no text.
func EmptyAgreementCount(ctx context.Context, db DBTX, dealID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM deal_agreements WHERE deal_id = $1 AND body = ''`, dealID).Scan(&n)
	return n, err
}

// VoidEmptyAgreementSignatures removes signatures made on agreements that have
// no text. The caller records them first.
func VoidEmptyAgreementSignatures(ctx context.Context, db DBTX, dealID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE deal_agreements SET buyer_signed_at = NULL, seller_signed_at = NULL,
		    buyer_signed_name = '', seller_signed_name = ''
		WHERE deal_id = $1 AND body = ''`, dealID)
	return err
}

// ReopenSignatures moves a deal that has not been funded back to signing.
func ReopenSignatures(ctx context.Context, db DBTX, dealID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET status = 'awaiting_signatures', agreements_signed_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'awaiting_funding'`, dealID)
	return err
}

// DealUpdate sets deal columns. Nil fields are left unchanged; Clear* fields set NULL.
type DealUpdate struct {
	Status                 string
	StatusBeforeDispute    *string
	AgreementsSignedAt     *time.Time
	InspectionStartedAt    *time.Time
	ClearInspectionStarted bool
	FundedAt               *time.Time
	CompletedAt            *time.Time
}

// UpdateDeal applies a status transition.
func UpdateDeal(ctx context.Context, db DBTX, id uuid.UUID, u DealUpdate) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET
		    status = $2,
		    status_before_dispute = COALESCE($3, status_before_dispute),
		    agreements_signed_at = COALESCE($4, agreements_signed_at),
		    inspection_started_at = CASE WHEN $6 THEN NULL ELSE COALESCE($5, inspection_started_at) END,
		    funded_at = COALESCE($7, funded_at),
		    completed_at = COALESCE($8, completed_at),
		    updated_at = now()
		WHERE id = $1`, id, u.Status, u.StatusBeforeDispute, u.AgreementsSignedAt, u.InspectionStartedAt,
		u.ClearInspectionStarted, u.FundedAt, u.CompletedAt)
	return err
}

// AddDealEvent appends to the deal's event log.
func AddDealEvent(ctx context.Context, db DBTX, dealID uuid.UUID, actorID *uuid.UUID, kind string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO deal_events (deal_id, actor_id, kind, data) VALUES ($1, $2, $3, $4)`,
		dealID, actorID, kind, raw)
	return err
}

// AddAudit appends to the platform audit log.
func AddAudit(ctx context.Context, db DBTX, actorID uuid.UUID, action, entity string, entityID uuid.UUID, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_log (actor_id, action, entity, entity_id, data) VALUES ($1, $2, $3, $4, $5)`,
		actorID, action, entity, entityID.String(), raw)
	return err
}

// AddSystemAudit appends an audit entry with no acting user, for changes that
// come from a provider (webhooks and syncs).
func AddSystemAudit(ctx context.Context, db DBTX, action, entity string, entityID uuid.UUID, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_log (actor_id, action, entity, entity_id, data) VALUES (NULL, $1, $2, $3, $4)`,
		action, entity, entityID.String(), raw)
	return err
}

// AddMessage stores a deal message.
func AddMessage(ctx context.Context, db DBTX, dealID, senderID uuid.UUID, body string) error {
	_, err := db.Exec(ctx, `INSERT INTO messages (deal_id, sender_id, body) VALUES ($1, $2, $3)`, dealID, senderID, body)
	return err
}

// DealActivity merges messages and events, newest first.
func DealActivity(ctx context.Context, db DBTX, dealID uuid.UUID, limit int) ([]models.Activity, error) {
	rows, err := db.Query(ctx, `
		SELECT * FROM (
		    SELECT 'm-' || m.id, 'message', 'message', u.display_name, m.body, '{}'::jsonb, m.created_at
		    FROM messages m JOIN users u ON u.id = m.sender_id WHERE m.deal_id = $1
		    UNION ALL
		    SELECT 'e-' || e.id, 'event', e.kind, u.display_name, '', e.data, e.created_at
		    FROM deal_events e LEFT JOIN users u ON u.id = e.actor_id WHERE e.deal_id = $1
		    UNION ALL
		    SELECT 'n-' || n.id, 'message', 'support', 'Product Exit support', n.body, '{}'::jsonb, n.created_at
		    FROM dispute_notes n WHERE n.deal_id = $1 AND n.visibility = 'parties'
		) a ORDER BY 7 DESC, 1 DESC LIMIT $2`, dealID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Activity{}
	for rows.Next() {
		var a models.Activity
		var data []byte
		if err := rows.Scan(&a.ID, &a.Type, &a.Kind, &a.ActorName, &a.Body, &data, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Data = data
		out = append(out, a)
	}
	return out, rows.Err()
}

// OpenDispute records an issue. ErrConflict if one is already open.
func OpenDispute(ctx context.Context, db DBTX, dealID, userID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `INSERT INTO disputes (deal_id, opened_by, reason) VALUES ($1, $2, $3)`, dealID, userID, reason)
	return translate(err)
}

// OpenIssue returns the deal's open dispute, if any.
func OpenIssue(ctx context.Context, db DBTX, dealID uuid.UUID) (*models.Issue, error) {
	var i models.Issue
	err := db.QueryRow(ctx, `
		SELECT d.reason, u.display_name, d.created_at FROM disputes d JOIN users u ON u.id = d.opened_by
		WHERE d.deal_id = $1 AND d.status = 'open'`, dealID).Scan(&i.Reason, &i.OpenedByName, &i.OpenedAt)
	if err := translate(err); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &i, nil
}

// SetListingStatus changes a listing's status.
func SetListingStatus(ctx context.Context, db DBTX, listingID uuid.UUID, status string) error {
	_, err := db.Exec(ctx, `UPDATE listings SET status = $2, updated_at = now() WHERE id = $1`, listingID, status)
	return err
}
