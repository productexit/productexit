package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// ---- valuation reports -------------------------------------------------------

// InsertValuationReport stores a frozen snapshot.
func InsertValuationReport(ctx context.Context, db DBTX, productID, ownerID uuid.UUID, version string, payload []byte) (uuid.UUID, time.Time, error) {
	var id uuid.UUID
	var at time.Time
	err := db.QueryRow(ctx,
		`INSERT INTO valuation_reports (product_id, owner_id, model_version, payload) VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`, productID, ownerID, version, payload).Scan(&id, &at)
	return id, at, err
}

// LatestValuationReport returns the newest snapshot an owner had made of a product.
func LatestValuationReport(ctx context.Context, db DBTX, productID, ownerID uuid.UUID) (uuid.UUID, time.Time, []byte, bool, error) {
	var id uuid.UUID
	var at time.Time
	var payload []byte
	err := db.QueryRow(ctx,
		`SELECT id, created_at, payload FROM valuation_reports WHERE product_id = $1 AND owner_id = $2 ORDER BY created_at DESC LIMIT 1`,
		productID, ownerID).Scan(&id, &at, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, time.Time{}, nil, false, nil
	}
	return id, at, payload, err == nil, err
}

// ComparableSales lists public sales (the /sold record, epic 29) in a category
// whose price falls in [low, high] of one currency. Hidden sales and channels are left out. It returns no
// names: a sale is shown as a price and a date.
func ComparableSales(ctx context.Context, db DBTX, category, currency string, low, high int64, limit int) ([]models.ComparableSale, error) {
	rows, err := db.Query(ctx, `
		SELECT p.category, p.stage, d.amount_cents, d.currency, d.completed_at
		  FROM deals d
		  JOIN listings l ON l.id = d.listing_id
		  JOIN products p ON p.id = l.product_id
		 WHERE d.status = 'completed' AND d.completed_at IS NOT NULL AND d.sale_visibility <> 'hidden'
		   AND p.category = $1 AND `+notChannelSQL+` AND d.currency = $5 AND d.amount_cents BETWEEN $2 AND $3
		 ORDER BY d.completed_at DESC
		 LIMIT $4`, category, low, high, limit, currency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ComparableSale{}
	for rows.Next() {
		var c models.ComparableSale
		if err := rows.Scan(&c.Category, &c.Stage, &c.PriceCents, &c.Currency, &c.CompletedOn); err != nil {
			return nil, err
		}
		c.Currency = trimCurrency(c.Currency)
		out = append(out, c)
	}
	return out, rows.Err()
}

func trimCurrency(s string) string {
	if len(s) > 3 {
		return s[:3]
	}
	return s
}

// ---- assisted due diligence --------------------------------------------------

// ServiceRequestRow is one assisted review.
type ServiceRequestRow struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"userId"`
	DealID            uuid.UUID  `json:"dealId"`
	Status            string     `json:"status"`
	AssigneeID        *uuid.UUID `json:"assigneeId"`
	SellerConsentedAt *time.Time `json:"sellerConsentedAt"`
	DeliveredAt       *time.Time `json:"deliveredAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	Notes             string     `json:"notes"`
}

const serviceRequestColumns = `id, user_id, deal_id, status, assignee_id, seller_consented_at, delivered_at, created_at, notes`

func scanServiceRequest(row interface{ Scan(...any) error }) (ServiceRequestRow, error) {
	var r ServiceRequestRow
	err := row.Scan(&r.ID, &r.UserID, &r.DealID, &r.Status, &r.AssigneeID, &r.SellerConsentedAt, &r.DeliveredAt, &r.CreatedAt, &r.Notes)
	return r, translate(err)
}

// ConsumeDDReviewEntitlement uses one unused assisted-review purchase. It
// returns the entitlement id, or false when the user has none left.
func ConsumeDDReviewEntitlement(ctx context.Context, db DBTX, userID uuid.UUID) (uuid.UUID, bool, error) {
	return ConsumeUnusedEntitlement(ctx, db, userID, "dd_review")
}

// ConsumeUnusedEntitlement uses the oldest unused one-time purchase of key. It
// returns the entitlement id, or false when the user has none left.
func ConsumeUnusedEntitlement(ctx context.Context, db DBTX, userID uuid.UUID, key string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		UPDATE entitlements SET consumed_at = now()
		 WHERE id = (SELECT id FROM entitlements
		              WHERE user_id = $1 AND product_key = $2 AND revoked_at IS NULL AND consumed_at IS NULL
		              ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id`, userID, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// HasUnusedEntitlement reports whether the user holds an unused, unrevoked one-time purchase of key.
func HasUnusedEntitlement(ctx context.Context, db DBTX, userID uuid.UUID, key string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM entitlements
		WHERE user_id = $1 AND product_key = $2 AND revoked_at IS NULL AND consumed_at IS NULL)`, userID, key).Scan(&ok)
	return ok, err
}

// BackgroundCheckPurchaseStands reports whether the purchase that paid for the
// user's current Checkr invitation is still in force (not refunded).
func BackgroundCheckPurchaseStands(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN entitlements e ON e.id = u.background_check_entitlement_id
		WHERE u.id = $1 AND e.revoked_at IS NULL)`, userID).Scan(&ok)
	return ok, err
}

// SetBackgroundCheckPurchase records the purchase that paid for the user's new Checkr invitation.
func SetBackgroundCheckPurchase(ctx context.Context, db DBTX, userID, entitlementID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE users SET background_check_entitlement_id = $2 WHERE id = $1`, userID, entitlementID)
	return err
}

// InsertServiceRequest opens a review for a deal.
func InsertServiceRequest(ctx context.Context, db DBTX, userID, dealID, entitlementID uuid.UUID, notes string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx,
		`INSERT INTO service_requests (kind, user_id, deal_id, entitlement_id, notes) VALUES ('dd_review', $1, $2, $3, $4) RETURNING id`,
		userID, dealID, entitlementID, notes).Scan(&id)
	return id, translate(err)
}

// OpenServiceRequestForDeal returns the open review for a deal, if there is one.
func OpenServiceRequestForDeal(ctx context.Context, db DBTX, dealID uuid.UUID) (ServiceRequestRow, bool, error) {
	r, err := scanServiceRequest(db.QueryRow(ctx,
		`SELECT `+serviceRequestColumns+` FROM service_requests
		  WHERE deal_id = $1 AND kind = 'dd_review' AND status IN ('requested', 'in_progress')`, dealID))
	if errors.Is(err, ErrNotFound) {
		return ServiceRequestRow{}, false, nil
	}
	return r, err == nil, err
}

// LockServiceRequest loads one review for update.
func LockServiceRequest(ctx context.Context, db DBTX, id uuid.UUID) (ServiceRequestRow, error) {
	return scanServiceRequest(db.QueryRow(ctx,
		`SELECT `+serviceRequestColumns+` FROM service_requests WHERE id = $1 FOR UPDATE`, id))
}

// GetServiceRequest loads one review.
func GetServiceRequest(ctx context.Context, db DBTX, id uuid.UUID) (ServiceRequestRow, error) {
	return scanServiceRequest(db.QueryRow(ctx,
		`SELECT `+serviceRequestColumns+` FROM service_requests WHERE id = $1`, id))
}

// SetSellerConsent records the seller's agreement to let the reviewer in.
func SetSellerConsent(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx,
		`UPDATE service_requests SET seller_consented_at = COALESCE(seller_consented_at, now()), updated_at = now() WHERE id = $1`, id)
	return err
}

// AssignServiceRequest hands a requested review to a staff member.
func AssignServiceRequest(ctx context.Context, db DBTX, id, assignee uuid.UUID) error {
	_, err := db.Exec(ctx,
		`UPDATE service_requests SET assignee_id = $2, status = 'in_progress', updated_at = now() WHERE id = $1`,
		id, assignee)
	return err
}

// SetServiceRequestStatus moves a review to a new status.
func SetServiceRequestStatus(ctx context.Context, db DBTX, id uuid.UUID, status string) error {
	_, err := db.Exec(ctx, `UPDATE service_requests SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	return err
}

// ReturnServicePurchase makes the purchase behind a review unused again.
func ReturnServicePurchase(ctx context.Context, db DBTX, requestID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET consumed_at = NULL
		WHERE id = (SELECT entitlement_id FROM service_requests WHERE id = $1)`, requestID)
	return err
}

// MarkServiceDelivered stores a deliverable's row and closes the review.
func MarkServiceDelivered(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx,
		`UPDATE service_requests SET status = 'delivered', delivered_at = now(), updated_at = now() WHERE id = $1`, id)
	return err
}

// InsertDeliverable stores the reviewer's file.
func InsertDeliverable(ctx context.Context, db DBTX, requestID uuid.UUID, filename, contentType string, data []byte) error {
	_, err := db.Exec(ctx,
		`INSERT INTO service_deliverables (request_id, filename, content_type, data) VALUES ($1, $2, $3, $4)`,
		requestID, filename, contentType, data)
	return err
}

// GetDeliverable returns the file a review delivered, newest first.
func GetDeliverable(ctx context.Context, db DBTX, requestID uuid.UUID) (filename, contentType string, data []byte, err error) {
	err = db.QueryRow(ctx,
		`SELECT filename, content_type, data FROM service_deliverables WHERE request_id = $1 ORDER BY created_at DESC LIMIT 1`,
		requestID).Scan(&filename, &contentType, &data)
	return filename, contentType, data, translate(err)
}

// ReviewerForProduct reports whether the user is a reviewer the seller has let
// into this product's data room: assigned, in progress, and consented.
func ReviewerForProduct(ctx context.Context, db DBTX, productID, userID uuid.UUID) (bool, error) {
	var on bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM service_requests sr
		                 JOIN deals d ON d.id = sr.deal_id
		                 JOIN listings l ON l.id = d.listing_id
		                WHERE l.product_id = $1 AND sr.assignee_id = $2
		                  AND sr.status = 'in_progress' AND sr.seller_consented_at IS NOT NULL)`,
		productID, userID).Scan(&on)
	return on, err
}

// ServiceRequestAdmin is a review as the admin queue shows it.
type ServiceRequestAdmin struct {
	ServiceRequestRow
	BuyerName    string `json:"buyerName"`
	AssigneeName string `json:"assigneeName"`
	DealNumber   int64  `json:"dealNumber"`
}

// ServiceRequestsAdmin lists reviews by status, oldest first.
func ServiceRequestsAdmin(ctx context.Context, db DBTX, status string, limit int) ([]ServiceRequestAdmin, error) {
	rows, err := db.Query(ctx, `
		SELECT sr.id, sr.user_id, sr.deal_id, sr.status, sr.assignee_id, sr.seller_consented_at, sr.delivered_at,
		       sr.created_at, sr.notes, u.display_name, COALESCE(a.display_name, ''), d.number
		  FROM service_requests sr
		  JOIN users u ON u.id = sr.user_id
		  JOIN deals d ON d.id = sr.deal_id
		  LEFT JOIN users a ON a.id = sr.assignee_id
		 WHERE ($1 = '' OR sr.status = $1)
		 ORDER BY sr.created_at
		 LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ServiceRequestAdmin
	for rows.Next() {
		var a ServiceRequestAdmin
		if err := rows.Scan(&a.ID, &a.UserID, &a.DealID, &a.Status, &a.AssigneeID, &a.SellerConsentedAt, &a.DeliveredAt,
			&a.CreatedAt, &a.Notes, &a.BuyerName, &a.AssigneeName, &a.DealNumber); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---- managed sales -----------------------------------------------------------

// InsertManagedLead records a managed-sale enquiry.
func InsertManagedLead(ctx context.Context, db DBTX, listingID, sellerID uuid.UUID, askingCents int64, message string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO managed_sale_leads (listing_id, seller_id, asking_price_cents, message) VALUES ($1, $2, $3, $4)`,
		listingID, sellerID, askingCents, message)
	return err
}

// ManagedLeads lists enquiries, optionally filtered by status, newest first.
func ManagedLeads(ctx context.Context, db DBTX, status string, limit int) ([]models.ManagedLead, error) {
	rows, err := db.Query(ctx, `
		SELECT m.id, COALESCE(m.listing_id::text, ''), COALESCE(p.name, ''), u.display_name, u.email::text,
		       m.asking_price_cents, COALESCE(l.currency, ''), m.message, m.status, m.created_at
		  FROM managed_sale_leads m
		  JOIN users u ON u.id = m.seller_id
		  LEFT JOIN listings l ON l.id = m.listing_id
		  LEFT JOIN products p ON p.id = l.product_id
		 WHERE ($1 = '' OR m.status = $1)
		 ORDER BY m.created_at DESC
		 LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ManagedLead{}
	for rows.Next() {
		var l models.ManagedLead
		if err := rows.Scan(&l.ID, &l.ListingID, &l.ProductName, &l.SellerName, &l.SellerEmail,
			&l.AskingPriceCents, &l.Currency, &l.Message, &l.Status, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// SetLeadStatus moves an enquiry along.
func SetLeadStatus(ctx context.Context, db DBTX, id, actor uuid.UUID, status string) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE managed_sale_leads SET status = $2, handled_by = $3, handled_at = now() WHERE id = $1`,
		id, status, actor)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// SetManagedTerms stores the admin's fee and broker for a listing.
func SetManagedTerms(ctx context.Context, db DBTX, listingID uuid.UUID, feeBps *int, brokerID *uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE listings SET managed_fee_bps = $2, broker_id = $3,
		       broker_set_at = CASE WHEN $3::uuid IS NULL THEN NULL ELSE now() END, updated_at = now()
		 WHERE id = $1`, listingID, feeBps, brokerID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// BrokerForListing returns the broker assigned to a listing, if any.
func BrokerForListing(ctx context.Context, db DBTX, listingID uuid.UUID) (*uuid.UUID, error) {
	var id *uuid.UUID
	err := db.QueryRow(ctx, `SELECT broker_id FROM listings WHERE id = $1`, listingID).Scan(&id)
	return id, translate(err)
}

// BrokerInquiry is one buyer conversation on a managed listing.
type BrokerInquiry struct {
	ConversationID string          `json:"conversationId"`
	BuyerName      string          `json:"buyerName"`
	LastMessageAt  time.Time       `json:"lastMessageAt"`
	Messages       []BrokerMessage `json:"messages"`
}

// BrokerMessage is one message in a managed-listing inquiry.
type BrokerMessage struct {
	SenderName string    `json:"senderName"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

// BrokerInquiries returns the listing's conversations with their messages.
// Used only by the assigned broker and admins.
func BrokerInquiries(ctx context.Context, db DBTX, listingID uuid.UUID) ([]BrokerInquiry, error) {
	rows, err := db.Query(ctx, `
		SELECT c.id, b.display_name, c.last_message_at FROM conversations c
		  JOIN users b ON b.id = c.buyer_id
		 WHERE c.listing_id = $1 ORDER BY c.last_message_at DESC LIMIT 50`, listingID)
	if err != nil {
		return nil, err
	}
	convs := []BrokerInquiry{}
	for rows.Next() {
		var c BrokerInquiry
		var id uuid.UUID
		if err := rows.Scan(&id, &c.BuyerName, &c.LastMessageAt); err != nil {
			rows.Close()
			return nil, err
		}
		c.ConversationID = id.String()
		c.Messages = []BrokerMessage{}
		convs = append(convs, c)
	}
	rows.Close()
	for i := range convs {
		msgs, err := db.Query(ctx, `
			SELECT u.display_name, m.body, m.created_at FROM conversation_messages m
			  JOIN users u ON u.id = m.sender_id
			 WHERE m.conversation_id = $1 ORDER BY m.created_at LIMIT 200`, convs[i].ConversationID)
		if err != nil {
			return nil, err
		}
		for msgs.Next() {
			var m BrokerMessage
			if err := msgs.Scan(&m.SenderName, &m.Body, &m.CreatedAt); err != nil {
				msgs.Close()
				return nil, err
			}
			convs[i].Messages = append(convs[i].Messages, m)
		}
		msgs.Close()
	}
	return convs, nil
}

// BuyerInDueDiligence reports whether the user is buying in a deal now in due diligence.
func BuyerInDueDiligence(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var on bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deals WHERE buyer_id = $1 AND status = 'due_diligence')`, userID).Scan(&on)
	return on, err
}

// BrokerListingSummary is the seller's listing as the assigned broker sees it.
type BrokerListingSummary struct {
	ProductName      string `json:"productName"`
	Category         string `json:"category"`
	Stage            string `json:"stage"`
	Status           string `json:"status"`
	AskingPriceCents int64  `json:"askingPriceCents"`
	Currency         string `json:"currency"`
	SellerName       string `json:"sellerName"`
	Tagline          string `json:"tagline"`
}

// BrokerSummary reads the listing's product, status and seller name for a broker.
func BrokerSummary(ctx context.Context, db DBTX, listingID uuid.UUID) (BrokerListingSummary, error) {
	var b BrokerListingSummary
	err := db.QueryRow(ctx, `
		SELECT p.name, p.category, p.stage, l.status, l.asking_price_cents, l.currency, u.display_name, p.tagline
		  FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id
		 WHERE l.id = $1`, listingID).
		Scan(&b.ProductName, &b.Category, &b.Stage, &b.Status, &b.AskingPriceCents, &b.Currency, &b.SellerName, &b.Tagline)
	return b, translate(err)
}

// ListingProductOwner returns the product behind a listing and that product's owner.
func ListingProductOwner(ctx context.Context, db DBTX, listingID uuid.UUID) (productID, ownerID uuid.UUID, err error) {
	err = db.QueryRow(ctx, `
		SELECT p.id, p.owner_id FROM listings l JOIN products p ON p.id = l.product_id
		 WHERE l.id = $1`, listingID).Scan(&productID, &ownerID)
	return productID, ownerID, translate(err)
}

// ReviewerActivityRow is one file view or download by an assigned reviewer.
type ReviewerActivityRow struct {
	Reviewer  string    `json:"reviewer"`
	File      string    `json:"file"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReviewerActivity lists what assigned reviewers opened on a product's data room, newest first.
func ReviewerActivity(ctx context.Context, db DBTX, productID uuid.UUID) ([]ReviewerActivityRow, error) {
	rows, err := db.Query(ctx, `
		SELECT u.display_name, f.name, e.action, e.created_at
		  FROM data_room_events e
		  JOIN data_room_files f ON f.id = e.file_id
		  JOIN users u ON u.id = e.user_id
		 WHERE f.product_id = $1
		   AND EXISTS (SELECT 1 FROM service_requests sr JOIN deals d ON d.id = sr.deal_id
		                 JOIN listings l ON l.id = d.listing_id
		                WHERE l.product_id = $1 AND sr.assignee_id = e.user_id)
		 ORDER BY e.created_at DESC LIMIT 200`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReviewerActivityRow{}
	for rows.Next() {
		var r ReviewerActivityRow
		if err := rows.Scan(&r.Reviewer, &r.File, &r.Action, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
