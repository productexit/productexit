package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/filetype"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/valuation"
)

const (
	CodeReportNotPurchased = "REPORT_NOT_PURCHASED"
	CodePurchaseRequired   = "PURCHASE_REQUIRED"
	maxDeliverableBytes    = 10 << 20
	managedDefaultMinCents = 25_000_000
	reportCurrency         = "USD" // the report's figures are US dollars
	reportDisclaimer       = "An estimate from Product Exit's valuation model. It is not an appraisal or financial advice. The figures are frozen as of the date shown."
)

var (
	reportGrowthBps = []int{-1000, 0, 1000, 2500, 5000}
	reportChurnBps  = []int{200, 500, 1000, 1500}
)

// AddOnService sells and runs the paid add-ons (epic 23): the valuation
// report, assisted due diligence, and managed sales.
type AddOnService struct {
	pool      *pgxpool.Pool
	valuation *ValuationService
	dataRoom  *DataRoomService
	auth      *AuthService
	now       func() time.Time
}

// NewAddOnService creates the service.
func NewAddOnService(pool *pgxpool.Pool, valuation *ValuationService, dataRoom *DataRoomService, authSvc *AuthService) *AddOnService {
	return &AddOnService{pool: pool, valuation: valuation, dataRoom: dataRoom, auth: authSvc, now: time.Now}
}

// ---- valuation report --------------------------------------------------------

// reportAccess allows the report for the owner when they bought it or the
// listing is on a plan that includes it. Anyone else gets a 404.
func (s *AddOnService) reportAccess(ctx context.Context, db repos.DBTX, ownerID, productID uuid.UUID) error {
	owner, _, err := repos.LockProductOwner(ctx, db, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return errProductNotFound
	}
	if err != nil {
		return err
	}
	if ok, err := hasEntitlement(ctx, db, ownerID, "valuation_report", ListingSubject(productID)); err != nil {
		return err
	} else if ok {
		return nil
	}
	former, err := repos.ProductFormerOwner(ctx, db, productID)
	if err != nil {
		return err
	}
	listing, err := repos.CurrentListing(ctx, db, productID, false)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return err
	}
	// After a sale the listing and its plan are the seller's.
	if err == nil && former == uuid.Nil {
		plan, err := repos.GetListingPlan(ctx, db, listing.ID)
		if err != nil {
			return err
		}
		// Plus and Premium include the report.
		if plan.Plan == "plus" || plan.Plan == "premium" {
			return nil
		}
	}
	return apierr.New(http.StatusForbidden, CodeReportNotPurchased,
		"Buy the valuation report, or list on the Plus or Premium plan, to see it.")
}

// Report returns the product's valuation report. The first request makes it
// from the product's metrics; after that the same snapshot is returned forever.
func (s *AddOnService) Report(ctx context.Context, ownerID, productID uuid.UUID) (models.ValuationReport, error) {
	if err := s.reportAccess(ctx, s.pool, ownerID, productID); err != nil {
		return models.ValuationReport{}, err
	}
	if id, at, raw, found, err := repos.LatestValuationReport(ctx, s.pool, productID, ownerID); err != nil {
		return models.ValuationReport{}, err
	} else if found {
		return decodeReport(id, productID, at, raw)
	}
	payload, err := s.buildReport(ctx, productID)
	if err != nil {
		return models.ValuationReport{}, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return models.ValuationReport{}, err
	}
	var id uuid.UUID
	var at time.Time
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		id, at, err = repos.InsertValuationReport(ctx, tx, productID, ownerID, payload.ModelVersion, raw)
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "valuation_report.created", "product", productID, map[string]any{"reportId": id})
	})
	if err != nil {
		return models.ValuationReport{}, err
	}
	return models.ValuationReport{ID: id.String(), ProductID: productID.String(), CreatedAt: at, Payload: payload}, nil
}

func decodeReport(id, productID uuid.UUID, at time.Time, raw []byte) (models.ValuationReport, error) {
	var p models.ValuationReportPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return models.ValuationReport{}, err
	}
	return models.ValuationReport{ID: id.String(), ProductID: productID.String(), CreatedAt: at, Payload: p}, nil
}

// errNoChannelReport: the model prices software from recurring revenue.
var errNoChannelReport = apierr.Conflict("The valuation report is for software businesses. It can't value a channel.")

// buildReport runs the model over the product's metrics and assembles the
// sensitivity table, comparables and recommendations.
func (s *AddOnService) buildReport(ctx context.Context, productID uuid.UUID) (models.ValuationReportPayload, error) {
	if channel, err := repos.IsChannel(ctx, s.pool, productID); err != nil {
		return models.ValuationReportPayload{}, err
	} else if channel {
		return models.ValuationReportPayload{}, errNoChannelReport
	}
	series, err := repos.MetricSeries(ctx, s.pool, productID, time.Time{})
	if err != nil {
		return models.ValuationReportPayload{}, err
	}
	category, age, err := repos.ProductValuationFacts(ctx, s.pool, productID)
	if err != nil {
		return models.ValuationReportPayload{}, err
	}
	in, ok := InputsFromMetrics(series, category, age)
	if !ok {
		return models.ValuationReportPayload{}, apierr.Conflict("Add revenue or cost figures to the product's metrics before the valuation report can be made.")
	}
	coeffs := s.valuation.coefficientsFor(ctx, in.Category)
	res := valuation.ModelV1(coeffs, in)

	sens := models.ValuationSensitivity{GrowthBps: reportGrowthBps, ChurnBps: reportChurnBps}
	for _, g := range reportGrowthBps {
		row := make([]int64, 0, len(reportChurnBps))
		for _, c := range reportChurnBps {
			v := in
			v.GrowthBps, v.MonthlyChurnBps = g, c
			row = append(row, valuation.ModelV1(coeffs, v).MidCents)
		}
		sens.MidCents = append(sens.MidCents, row)
	}

	comps, err := repos.ComparableSales(ctx, s.pool, category, reportCurrency, res.MidCents/2, res.MidCents*2, 10)
	if err != nil {
		return models.ValuationReportPayload{}, err
	}
	factors := make([]models.ValuationFactor, 0, len(res.Factors))
	for _, f := range res.Factors {
		factors = append(factors, models.ValuationFactor{Label: f.Label, Delta: f.Delta})
	}
	return models.ValuationReportPayload{
		ModelVersion: res.Version, RevenueVerified: in.RevenueVerified,
		LowCents: res.LowCents, MidCents: res.MidCents, HighCents: res.HighCents,
		MultipleRevenue: res.MultipleRevenue, Factors: factors,
		Sensitivity: sens, Comparables: comps,
		Recommendations: reportRecommendations(in),
		Disclaimer:      reportDisclaimer,
	}, nil
}

// reportRecommendations turns the inputs into advice a seller can act on.
func reportRecommendations(in valuation.Inputs) []string {
	var out []string
	if !in.RevenueVerified {
		out = append(out, "Connect a revenue source (Stripe, Paddle, Lemon Squeezy or Dodo Payments). Verified revenue is the biggest single lever on the range.")
	}
	if in.MonthlyChurnBps > 500 {
		out = append(out, "Monthly churn is above 5%. A retention plan, backed by cohort data, is the cheapest way to lift the multiple.")
	}
	if in.GrowthBps < 0 {
		out = append(out, "Revenue is shrinking. Buyers price the decline in, so explain the cause and the fix in the listing.")
	}
	if in.TopCustomerBps > 2000 {
		out = append(out, "One customer is more than 20% of revenue. Buyers discount concentration, so diversify or show the contract terms.")
	}
	if in.MRRCents == 0 {
		out = append(out, "There is no revenue yet, so the range rests on comparable sales and the build. Expect offers toward the low end.")
	}
	if len(out) == 0 {
		out = append(out, "The metrics support the range. Test the middle value against two or three offers before you settle on a price.")
	}
	return out
}

// ---- assisted due diligence --------------------------------------------------

// dealForParty loads a deal under lock and returns the caller's role in it.
// Non-parties get the same 404 as a missing deal.
func dealForParty(ctx context.Context, tx pgx.Tx, dealID, userID uuid.UUID) (models.Deal, string, error) {
	d, err := repos.LockDeal(ctx, tx, dealID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.Deal{}, "", errDealNotFound
	}
	if err != nil {
		return models.Deal{}, "", err
	}
	role, ok := partyRole(d, userID)
	if !ok {
		return models.Deal{}, "", errDealNotFound
	}
	return d, role, nil
}

// RequestDDReview opens an assisted review for a deal in due diligence. It uses
// one purchased review. The buyer must have bought one first.
func (s *AddOnService) RequestDDReview(ctx context.Context, buyerID, dealID uuid.UUID, notes string) (models.DDReview, error) {
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return models.DDReview{}, err
	}
	notes = strings.TrimSpace(notes)
	if err := checkLen("Notes", notes, 0, 4000); err != nil {
		return models.DDReview{}, err
	}
	var reqID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := dealForParty(ctx, tx, dealID, buyerID)
		if err != nil {
			return err
		}
		if role != "buyer" {
			return errDealNotFound
		}
		if d.Status != models.DealDueDiligence {
			return apierr.Conflict("An assisted review is available while the deal is in due diligence.")
		}
		if _, open, err := repos.OpenServiceRequestForDeal(ctx, tx, dealID); err != nil {
			return err
		} else if open {
			return apierr.Conflict("This deal already has an assisted review in progress.")
		}
		entID, ok, err := repos.ConsumeDDReviewEntitlement(ctx, tx, buyerID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.New(http.StatusPaymentRequired, CodePurchaseRequired,
				"Buy an assisted due diligence review first, then come back to this deal.")
		}
		reqID, err = repos.InsertServiceRequest(ctx, tx, buyerID, dealID, entID, notes)
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, buyerID, "dd_review.requested", "service_request", reqID, map[string]any{"dealId": dealID})
	})
	if err != nil {
		return models.DDReview{}, err
	}
	return s.ddReviewView(ctx, s.pool, reqID)
}

// ConsentDDReview is the seller agreeing to let a reviewer into the data room.
func (s *AddOnService) ConsentDDReview(ctx context.Context, sellerID, dealID uuid.UUID) (models.DDReview, error) {
	var reqID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, role, err := dealForParty(ctx, tx, dealID, sellerID)
		if err != nil {
			return err
		}
		if role != "seller" {
			return errDealNotFound
		}
		req, ok, err := repos.OpenServiceRequestForDeal(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.NotFound("There is no assisted review on this deal.")
		}
		reqID = req.ID
		if err := repos.SetSellerConsent(ctx, tx, req.ID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "dd_review.consented", "service_request", req.ID, map[string]any{})
	})
	if err != nil {
		return models.DDReview{}, err
	}
	return s.ddReviewView(ctx, s.pool, reqID)
}

// DDReviewForDeal shows the open review on a deal to its parties, or nil.
func (s *AddOnService) DDReviewForDeal(ctx context.Context, userID, dealID uuid.UUID) (*models.DDReview, error) {
	if _, _, _, _, _, err := repos.DealProduct(ctx, s.pool, dealID, userID); err != nil {
		return nil, errDealNotFound
	}
	req, ok, err := repos.OpenServiceRequestForDeal(ctx, s.pool, dealID)
	if err != nil || !ok {
		return nil, err
	}
	v, err := s.ddReviewView(ctx, s.pool, req.ID)
	return &v, err
}

func (s *AddOnService) ddReviewView(ctx context.Context, db repos.DBTX, id uuid.UUID) (models.DDReview, error) {
	req, err := repos.GetServiceRequest(ctx, db, id)
	if err != nil {
		return models.DDReview{}, err
	}
	v := models.DDReview{
		ID: req.ID.String(), DealID: req.DealID.String(), Status: req.Status,
		SellerConsentedAt: req.SellerConsentedAt, DeliveredAt: req.DeliveredAt, CreatedAt: req.CreatedAt,
	}
	if req.AssigneeID != nil {
		if u, err := repos.GetUserByID(ctx, db, *req.AssigneeID); err == nil {
			v.AssigneeName = u.DisplayName
		}
	}
	if _, _, _, err := repos.GetDeliverable(ctx, db, id); err == nil {
		v.HasDeliverable = true
	}
	return v, nil
}

// AssignDDReview hands a requested review to a staff member. Admins only.
func (s *AddOnService) AssignDDReview(ctx context.Context, actorID, requestID, assigneeID uuid.UUID) error {
	assignee, err := repos.GetUserByID(ctx, s.pool, assigneeID)
	if err != nil {
		return apierr.Validation("Choose a staff member to assign.")
	}
	if assignee.PlatformRole != "support" && assignee.PlatformRole != "admin" {
		return apierr.Validation("Only Product Exit staff can review a deal.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		req, err := repos.LockServiceRequest(ctx, tx, requestID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Review not found.")
		}
		if err != nil {
			return err
		}
		if req.Status != "requested" {
			return apierr.Conflict("Only a requested review can be assigned.")
		}
		if err := repos.AssignServiceRequest(ctx, tx, requestID, assigneeID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "dd_review.assigned", "service_request", requestID, map[string]any{"assigneeId": assigneeID})
	})
}

// CancelDDReview ends a review that hasn't been delivered. The buyer or an admin
// may do it. Before a reviewer has started, the purchase can be used again.
func (s *AddOnService) CancelDDReview(ctx context.Context, actorID, requestID uuid.UUID, isAdmin bool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		req, err := repos.LockServiceRequest(ctx, tx, requestID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Review not found.")
		}
		if err != nil {
			return err
		}
		if !isAdmin && req.UserID != actorID {
			return apierr.NotFound("Review not found.")
		}
		if req.Status != "requested" && req.Status != "in_progress" {
			return apierr.Conflict("This review has already been delivered or cancelled.")
		}
		if err := repos.SetServiceRequestStatus(ctx, tx, requestID, "cancelled"); err != nil {
			return err
		}
		returned := req.Status == "requested"
		if returned {
			if err := repos.ReturnServicePurchase(ctx, tx, requestID); err != nil {
				return err
			}
		}
		return repos.AddAudit(ctx, tx, actorID, "dd_review.cancelled", "service_request", requestID, map[string]any{"purchaseReturned": returned})
	})
}

// ReviewerRoom is the data room as a reviewer sees it: the buyer's view of a
// deal they are reviewing. It needs an assignment, a seller's consent, and an
// open review. Everything else is a 404.
func (s *AddOnService) ReviewerRoom(ctx context.Context, reviewerID, requestID uuid.UUID) (models.DataRoom, error) {
	req, err := repos.GetServiceRequest(ctx, s.pool, requestID)
	if err != nil || req.AssigneeID == nil || *req.AssigneeID != reviewerID ||
		req.Status != "in_progress" || req.SellerConsentedAt == nil {
		return models.DataRoom{}, errRoomNotFound
	}
	productID, owner, buyer, _, mode, err := repos.DealProduct(ctx, s.pool, req.DealID, req.UserID)
	if err != nil {
		return models.DataRoom{}, errRoomNotFound
	}
	a, err := s.dataRoom.viewer(ctx, s.pool, productID, reviewerID, owner, mode, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	a.ndaUnlocked, a.ddBuyer = true, true
	return s.dataRoom.assemble(ctx, productID, a, buyer, false)
}

// UploadDeliverable stores the reviewer's report and tells the buyer. The
// assignee or an admin may upload, and only while the review is in progress.
func (s *AddOnService) UploadDeliverable(ctx context.Context, actorID, requestID uuid.UUID, filename string, data []byte) error {
	if len(data) == 0 || len(data) > maxDeliverableBytes {
		return apierr.Validation("Upload a PDF, PNG or JPEG under 10 MB.")
	}
	mime, ok := filetype.Sniff(data)
	if !ok || (mime != "application/pdf" && mime != filetype.PNG && mime != filetype.JPEG) {
		return apierr.Validation("Upload a PDF, PNG or JPEG.")
	}
	actor, err := repos.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return apierr.Unauthorized("Account not found.")
	}
	var buyerID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		req, err := repos.LockServiceRequest(ctx, tx, requestID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Review not found.")
		}
		if err != nil {
			return err
		}
		isAssignee := req.AssigneeID != nil && *req.AssigneeID == actorID
		if !isAssignee && actor.PlatformRole != "admin" {
			return apierr.NotFound("Review not found.")
		}
		if req.Status != "in_progress" {
			return apierr.Conflict("Only a review in progress can be delivered.")
		}
		if err := repos.InsertDeliverable(ctx, tx, requestID, safeFilename(filename), mime, data); err != nil {
			return err
		}
		if err := repos.MarkServiceDelivered(ctx, tx, requestID); err != nil {
			return err
		}
		buyerID = req.UserID
		return repos.AddAudit(ctx, tx, actorID, "dd_review.delivered", "service_request", requestID, map[string]any{})
	})
	if err != nil {
		return err
	}
	if buyer, err := repos.GetUserByID(ctx, s.pool, buyerID); err == nil {
		s.auth.sendAsync(ctx, buyer, emailtpl.DDReviewDelivered, nil)
	}
	return nil
}

// Deliverable returns the reviewer's file to the buyer, the assignee, or an
// admin. Anyone else gets a 404.
func (s *AddOnService) Deliverable(ctx context.Context, userID, requestID uuid.UUID) (string, string, []byte, error) {
	req, err := repos.GetServiceRequest(ctx, s.pool, requestID)
	if err != nil {
		return "", "", nil, apierr.NotFound("Review not found.")
	}
	actor, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return "", "", nil, apierr.Unauthorized("Account not found.")
	}
	isAssignee := req.AssigneeID != nil && *req.AssigneeID == userID
	if req.UserID != userID && !isAssignee && actor.PlatformRole != "admin" {
		return "", "", nil, apierr.NotFound("Review not found.")
	}
	name, ct, data, err := repos.GetDeliverable(ctx, s.pool, requestID)
	if errors.Is(err, repos.ErrNotFound) {
		return "", "", nil, apierr.NotFound("No report has been delivered yet.")
	}
	return name, ct, data, err
}

// ServiceRequests lists reviews for staff, by status ("" for all).
func (s *AddOnService) ServiceRequests(ctx context.Context, status string) ([]repos.ServiceRequestAdmin, error) {
	switch status {
	case "", "requested", "in_progress", "delivered", "cancelled":
	default:
		return nil, apierr.Validation("Unknown status.")
	}
	rows, err := repos.ServiceRequestsAdmin(ctx, s.pool, status, 200)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []repos.ServiceRequestAdmin{}
	}
	return rows, nil
}

// ---- managed sales -----------------------------------------------------------

// ManagedSaleMinCents is the listing price from which the managed-sale form appears.
func (s *AddOnService) ManagedSaleMinCents(ctx context.Context) (int64, error) {
	var v int64
	err := repos.GetSetting(ctx, s.pool, "managed_sale_min_cents", &v)
	if errors.Is(err, repos.ErrNotFound) {
		return managedDefaultMinCents, nil
	}
	return v, err
}

// ManagedSaleMinimums is ManagedSaleMinCents in each listing currency.
func (s *AddOnService) ManagedSaleMinimums(ctx context.Context, minCents int64) (map[string]int64, error) {
	rates, err := repos.LoadFXRates(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	return limitByCurrency(rates, minCents), nil
}

// CreateManagedLead records a seller's managed-sale enquiry on their listing.
func (s *AddOnService) CreateManagedLead(ctx context.Context, sellerID, productID uuid.UUID, message string) error {
	if err := requireVerifiedEmail(ctx, s.pool, sellerID); err != nil {
		return err
	}
	message = strings.TrimSpace(message)
	if err := checkLen("Message", message, 0, 4000); err != nil {
		return err
	}
	min, err := s.ManagedSaleMinCents(ctx)
	if err != nil {
		return err
	}
	owner, _, err := repos.LockProductOwner(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != sellerID) {
		return errProductNotFound
	}
	if err != nil {
		return err
	}
	listing, err := repos.CurrentListing(ctx, s.pool, productID, false)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.Conflict("Create a listing before asking about a managed sale.")
	}
	if err != nil {
		return err
	}
	// The minimum is in US dollars. With no exchange rate the enquiry goes
	// through: staff read it before anything happens.
	if ok, err := reachesUSD(ctx, s.pool, moneyIn(listing.AskingPriceCents, listing.Currency), min); err != nil {
		return err
	} else if !ok {
		return apierr.Conflict(fmt.Sprintf("Managed sales are for listings from $%d.", min/100))
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.InsertManagedLead(ctx, tx, listing.ID, sellerID, listing.AskingPriceCents, message); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "managed_sale.requested", "listing", listing.ID, map[string]any{})
	})
}

// ManagedLeads lists enquiries for staff.
func (s *AddOnService) ManagedLeads(ctx context.Context, status string) ([]models.ManagedLead, error) {
	return repos.ManagedLeads(ctx, s.pool, status, 200)
}

// SetLeadStatus moves an enquiry along. Admins only.
func (s *AddOnService) SetLeadStatus(ctx context.Context, actorID, leadID uuid.UUID, status string) error {
	switch status {
	case "new", "contacted", "won", "closed":
	default:
		return apierr.Validation("Choose a status: new, contacted, won or closed.")
	}
	ok, err := repos.SetLeadStatus(ctx, s.pool, leadID, actorID, status)
	if err != nil {
		return err
	}
	if !ok {
		return apierr.NotFound("Lead not found.")
	}
	return nil
}

// SetManagedTerms sets a listing's success-fee override and its broker. Admins only.
// feeBps nil clears the override. brokerID nil clears the broker.
func (s *AddOnService) SetManagedTerms(ctx context.Context, actorID, listingID uuid.UUID, feeBps *int, brokerID *uuid.UUID) error {
	if feeBps != nil && (*feeBps < 0 || *feeBps > 1000) {
		return apierr.Validation("The success fee must be between 0% and 10%.")
	}
	if brokerID != nil {
		b, err := repos.GetUserByID(ctx, s.pool, *brokerID)
		if err != nil {
			return apierr.Validation("Choose a broker who is a staff member.")
		}
		if b.PlatformRole != "support" && b.PlatformRole != "admin" {
			return apierr.Validation("A broker must be Product Exit staff.")
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ok, err := repos.SetManagedTerms(ctx, tx, listingID, feeBps, brokerID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.NotFound("Listing not found.")
		}
		return repos.AddAudit(ctx, tx, actorID, "managed_sale.terms_set", "listing", listingID,
			map[string]any{"feeBps": feeBps, "brokerId": brokerID})
	})
}

// BrokerView is the managed listing as the assigned broker sees it: the seller's
// Studio (without the reserve) and the buyer inquiries. Only the broker and
// admins get it, and every view is audited.
func (s *AddOnService) BrokerView(ctx context.Context, actorID, listingID uuid.UUID) (map[string]any, error) {
	broker, err := repos.BrokerForListing(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, apierr.NotFound("Listing not found.")
	}
	if err != nil {
		return nil, err
	}
	actor, err := repos.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return nil, apierr.Unauthorized("Account not found.")
	}
	if actor.PlatformRole != "admin" && (broker == nil || *broker != actorID) {
		return nil, apierr.NotFound("Listing not found.")
	}
	inquiries, err := repos.BrokerInquiries(ctx, s.pool, listingID)
	if err != nil {
		return nil, err
	}
	productID, ownerID, err := repos.ListingProductOwner(ctx, s.pool, listingID)
	if err != nil {
		return nil, err
	}
	// The broker reads the seller's Studio as the seller would see it, except
	// the auction reserve, which only the seller's own endpoints may return.
	studio, err := NewStudioService(s.pool).Product(ctx, ownerID, productID)
	if err != nil {
		return nil, err
	}
	if studio.Listing != nil {
		studio.Listing.ReservePriceCents = nil
	}
	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return repos.AddAudit(ctx, tx, actorID, "managed_sale.broker_viewed", "listing", listingID, map[string]any{"inquiries": len(inquiries)})
	}); err != nil {
		return nil, err
	}
	summary, err := repos.BrokerSummary(ctx, s.pool, listingID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"listingId": listingID, "listing": summary, "studio": studio, "inquiries": inquiries}, nil
}

// ReviewerActivity shows the seller what assigned reviewers opened on their data room (epic 23.2).
// Only the product's owner can read it; anyone else gets a 404.
func (s *AddOnService) ReviewerActivity(ctx context.Context, ownerID, productID uuid.UUID) ([]repos.ReviewerActivityRow, error) {
	owner, _, err := repos.LockProductOwner(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return nil, errProductNotFound
	}
	if err != nil {
		return nil, err
	}
	return repos.ReviewerActivity(ctx, s.pool, productID)
}
