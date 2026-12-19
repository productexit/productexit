package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/valuation"
)

func newTestAddOns(t *testing.T) (*AddOnService, *AccountService, *AuthService) {
	t.Helper()
	acc, authSvc := newTestAccount(t)
	val := NewValuationService(acc.pool, nil, "https://productexit.test")
	data := NewDataRoomService(acc.pool, nil)
	return NewAddOnService(acc.pool, val, data, authSvc), acc, authSvc
}

// markVerified confirms the email of accounts that take market actions.
func markVerified(t *testing.T, acc *AccountService, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		if _, err := acc.pool.Exec(context.Background(), `UPDATE users SET email_verified_at = now() WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportRecommendationsFollowTheInputs(t *testing.T) {
	base := valuation.Inputs{RevenueVerified: true, MRRCents: 100000, MonthlyChurnBps: 200, GrowthBps: 1000}
	if got := reportRecommendations(base); len(got) != 1 {
		t.Fatalf("healthy metrics: want one encouraging line, got %v", got)
	}
	bad := valuation.Inputs{RevenueVerified: false, MRRCents: 0, MonthlyChurnBps: 900, GrowthBps: -200, TopCustomerBps: 3000}
	if got := reportRecommendations(bad); len(got) != 5 {
		t.Fatalf("weak metrics: want five lines, got %d: %v", len(got), got)
	}
}

func TestReportNeedsPurchaseOrPlan(t *testing.T) {
	svc, acc, authSvc := newTestAddOns(t)
	ctx := context.Background()
	seller, err := authSvc.Signup(ctx, "rep-"+uuid.NewString()+"@example.com", "a-long-password", "Reporter")
	if err != nil {
		t.Fatal(err)
	}
	_, productID := insertPublishedListing(t, acc, seller.User.ID)
	_, err = svc.Report(ctx, seller.User.ID, productID)
	if !containsCode(err, CodeReportNotPurchased) {
		t.Fatalf("report without purchase or plan: err = %v", err)
	}
	// Another seller can't see it at all.
	other, _ := authSvc.Signup(ctx, "rep-other-"+uuid.NewString()+"@example.com", "a-long-password", "Other")
	if _, err := svc.Report(ctx, other.User.ID, productID); err == nil || !containsCode(err, "NOT_FOUND") {
		t.Fatalf("other seller: err = %v, want 404", err)
	}
}

func TestDDReviewLifecycle(t *testing.T) {
	svc, acc, authSvc := newTestAddOns(t)
	ctx := context.Background()
	const pw = "a-long-password"
	seller, _ := authSvc.Signup(ctx, "dd-s-"+uuid.NewString()+"@example.com", pw, "Seller")
	buyer, _ := authSvc.Signup(ctx, "dd-b-"+uuid.NewString()+"@example.com", pw, "Buyer")
	staff, _ := authSvc.Signup(ctx, "dd-staff-"+uuid.NewString()+"@example.com", pw, "Reviewer")
	outsider, _ := authSvc.Signup(ctx, "dd-o-"+uuid.NewString()+"@example.com", pw, "Outsider")
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET platform_role = 'support' WHERE id = $1`, staff.User.ID); err != nil {
		t.Fatal(err)
	}
	markVerified(t, acc, seller.User.ID, buyer.User.ID)
	dealID, cleanup := insertTestDeal(t, acc, seller.User.ID, buyer.User.ID, 100_000, 1000)
	t.Cleanup(cleanup)
	// Put the deal into due diligence.
	if _, err := acc.pool.Exec(ctx, `UPDATE deals SET status = 'due_diligence' WHERE id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = acc.pool.Exec(context.Background(), `DELETE FROM service_deliverables WHERE request_id IN (SELECT id FROM service_requests WHERE deal_id = $1)`, dealID)
	})
	t.Cleanup(func() {
		_, _ = acc.pool.Exec(context.Background(), `DELETE FROM service_requests WHERE deal_id = $1`, dealID)
	})
	t.Cleanup(func() {
		_, _ = acc.pool.Exec(context.Background(), `DELETE FROM entitlements WHERE user_id = $1`, buyer.User.ID)
	})

	// No purchase, no review.
	if _, err := svc.RequestDDReview(ctx, buyer.User.ID, dealID, ""); !containsCode(err, CodePurchaseRequired) {
		t.Fatalf("request without purchase: err = %v", err)
	}
	// Buy one (the entitlement a paid checkout would create).
	if _, err := acc.pool.Exec(ctx, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, 'dd_review', 'user', $1, 'admin')`, buyer.User.ID); err != nil {
		t.Fatal(err)
	}
	rev, err := svc.RequestDDReview(ctx, buyer.User.ID, dealID, "Check the billing code")
	if err != nil {
		t.Fatal(err)
	}
	if rev.Status != "requested" {
		t.Fatalf("status = %s", rev.Status)
	}
	// The purchase is used up.
	if _, err := svc.RequestDDReview(ctx, buyer.User.ID, dealID, ""); err == nil {
		t.Fatal("a second review opened on the same deal")
	}
	reqID := uuid.MustParse(rev.ID)

	// Assignment is an admin action, enforced by the route. Nothing reaches the room before the seller agrees.
	if err := svc.AssignDDReview(ctx, staff.User.ID, reqID, staff.User.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := svc.ReviewerRoom(ctx, staff.User.ID, reqID); err == nil {
		t.Fatal("reviewer got the room before the seller consented")
	}
	if _, err := svc.ConsentDDReview(ctx, seller.User.ID, dealID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReviewerRoom(ctx, outsider.User.ID, reqID); err == nil {
		t.Fatal("outsider reached the reviewer room")
	}
	if _, err := svc.ReviewerRoom(ctx, staff.User.ID, reqID); err != nil {
		t.Fatalf("assigned reviewer, consented: %v", err)
	}

	// Delivery: a PNG stands in for the report.
	if err := svc.UploadDeliverable(ctx, outsider.User.ID, reqID, "report.png", pngBytes); err == nil {
		t.Fatal("outsider uploaded a deliverable")
	}
	if err := svc.UploadDeliverable(ctx, staff.User.ID, reqID, "../report.png", pngBytes); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	name, ct, data, err := svc.Deliverable(ctx, buyer.User.ID, reqID)
	if err != nil || ct != "image/png" || name != "report.png" || len(data) != len(pngBytes) {
		t.Fatalf("buyer download: name=%q ct=%q err=%v", name, ct, err)
	}
	if _, _, _, err := svc.Deliverable(ctx, outsider.User.ID, reqID); err == nil {
		t.Fatal("outsider downloaded the report")
	}
	// Once delivered, the reviewer's access ends.
	if _, err := svc.ReviewerRoom(ctx, staff.User.ID, reqID); err == nil {
		t.Fatal("reviewer keeps access after delivery")
	}
}

func TestManagedSaleThresholdAndBroker(t *testing.T) {
	svc, acc, authSvc := newTestAddOns(t)
	ctx := context.Background()
	const pw = "a-long-password"
	seller, _ := authSvc.Signup(ctx, "ms-"+uuid.NewString()+"@example.com", pw, "Managed")
	admin, _ := authSvc.Signup(ctx, "ms-admin-"+uuid.NewString()+"@example.com", pw, "Admin")
	broker, _ := authSvc.Signup(ctx, "ms-broker-"+uuid.NewString()+"@example.com", pw, "Broker")
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET platform_role = 'support' WHERE id = $1`, broker.User.ID); err != nil {
		t.Fatal(err)
	}
	listingID, productID := insertPublishedListing(t, acc, seller.User.ID)
	markVerified(t, acc, seller.User.ID)

	// Below $250,000 the form is refused.
	if err := svc.CreateManagedLead(ctx, seller.User.ID, productID, "Interested"); !containsCode(err, "CONFLICT") {
		t.Fatalf("below threshold: err = %v", err)
	}
	if _, err := acc.pool.Exec(ctx, `UPDATE listings SET asking_price_cents = 30000000 WHERE id = $1`, listingID); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateManagedLead(ctx, seller.User.ID, productID, "Interested"); err != nil {
		t.Fatalf("above threshold: %v", err)
	}

	// The admin sets the fee and broker; the broker must be staff.
	fee := 700
	if err := svc.SetManagedTerms(ctx, admin.User.ID, listingID, &fee, &seller.User.ID); err == nil {
		t.Fatal("a non-staff broker was accepted")
	}
	if err := svc.SetManagedTerms(ctx, admin.User.ID, listingID, &fee, &broker.User.ID); err != nil {
		t.Fatal(err)
	}
	var got int
	if err := acc.pool.QueryRow(ctx, `SELECT managed_fee_bps FROM listings WHERE id = $1`, listingID).Scan(&got); err != nil || got != 700 {
		t.Fatalf("managed fee = %d, %v", got, err)
	}
	// The studio listing and the seller's offers report the same effective rate.
	if cur, err := repos.CurrentListing(ctx, acc.pool, productID, false); err != nil || cur.FeeBps != 700 {
		t.Fatalf("current listing feeBps = %d, %v; want the managed 700", cur.FeeBps, err)
	}
	// The broker reads the inquiries; the seller can't.
	view, err := svc.BrokerView(ctx, broker.User.ID, listingID)
	if err != nil {
		t.Fatalf("broker view: %v", err)
	}
	// The broker gets the seller's Studio, never the auction reserve.
	studio, ok := view["studio"].(models.StudioProduct)
	if !ok || studio.ID != productID {
		t.Fatalf("broker view has no studio for the product: %T", view["studio"])
	}
	if studio.Listing != nil && studio.Listing.ReservePriceCents != nil {
		t.Fatal("the reserve reached the broker")
	}
	if _, err := svc.BrokerView(ctx, seller.User.ID, listingID); err == nil {
		t.Fatal("seller reached the broker view")
	}
}

// containsCode reports whether err is an apierr with the given code.
func containsCode(err error, code string) bool {
	var e *apierr.Error
	return errors.As(err, &e) && e.Code == code
}

func TestReviewerActivityIsOwnerOnlyAndBrokerSeesSummary(t *testing.T) {
	svc, acc, authSvc := newTestAddOns(t)
	ctx := context.Background()
	const pw = "a-long-password"
	seller, _ := authSvc.Signup(ctx, "ra-s-"+uuid.NewString()+"@example.com", pw, "Seller")
	other, _ := authSvc.Signup(ctx, "ra-o-"+uuid.NewString()+"@example.com", pw, "Other")
	broker, _ := authSvc.Signup(ctx, "ra-b-"+uuid.NewString()+"@example.com", pw, "Broker")
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET platform_role = 'support' WHERE id = $1`, broker.User.ID); err != nil {
		t.Fatal(err)
	}
	listingID, productID := insertPublishedListing(t, acc, seller.User.ID)

	activity, err := svc.ReviewerActivity(ctx, seller.User.ID, productID)
	if err != nil || len(activity) != 0 {
		t.Fatalf("owner activity = %v, %v", activity, err)
	}
	if _, err := svc.ReviewerActivity(ctx, other.User.ID, productID); !containsCode(err, "NOT_FOUND") {
		t.Fatalf("other seller read activity: %v", err)
	}

	fee := 500
	if err := svc.SetManagedTerms(ctx, broker.User.ID, listingID, &fee, &broker.User.ID); err != nil {
		t.Fatal(err)
	}
	view, err := svc.BrokerView(ctx, broker.User.ID, listingID)
	if err != nil {
		t.Fatal(err)
	}
	summary, ok := view["listing"].(repos.BrokerListingSummary)
	if !ok || summary.ProductName != "Test Product" || summary.SellerName != "Seller" {
		t.Fatalf("broker summary = %#v", view["listing"])
	}
	// The page reads a list, also when nobody has written yet.
	if raw, err := json.Marshal(view["inquiries"]); err != nil || string(raw) != "[]" {
		t.Fatalf("no inquiries = %s, %v; want []", raw, err)
	}
}
