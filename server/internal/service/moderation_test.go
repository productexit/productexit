package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
)

// readyDraft creates a product with a complete readiness checklist and a
// confirmed-price draft listing, ready for Studio.Publish.
func readyDraft(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID, name string) models.StudioProduct {
	t.Helper()
	ctx := context.Background()
	studio := NewStudioService(pool)
	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: name, Tagline: "A product.", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref, commit_count) VALUES
		($1, 'github', 'flow/app', 10), ($1, 'domain', $2, NULL), ($1, 'stripe', 'acct_1', NULL)`, p.ID, "d"+strings.ReplaceAll(uuid.NewString(), "-", "")[:12]+".dev")
	exec(t, pool, `INSERT INTO product_verifications (product_id, kind, status) VALUES
		($1, 'code_scan', 'passed'), ($1, 'revenue', 'passed'), ($1, 'domain', 'passed')`, p.ID)
	desc, runbook := "What it does.", "Deploy with make."
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc, Runbook: &runbook}); err != nil {
		t.Fatal(err)
	}
	cost := int64(2000)
	if _, err := studio.ReplaceServices(ctx, seller, p.ID, []models.ProductService{
		{Layer: "Database", Service: "Neon Postgres", TransfersAs: "Org ownership change", MonthlyCostCents: &cost},
	}, false); err != nil {
		t.Fatal(err)
	}
	reason, price, support, nonCompete := "Moving on.", int64(5_000_000), 30, 12
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{
		AskingPriceCents: &price, SaleReason: &reason, SupportDays: &support, NonCompeteMonths: &nonCompete, Signing: esigned("Seller"),
	}); err != nil {
		t.Fatal(err)
	}
	if p, err = studio.ConfirmPrice(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	return p
}

// setSetting overrides a platform setting for one test.
func setSetting(t *testing.T, pool *pgxpool.Pool, key, jsonValue string) {
	t.Helper()
	ctx := context.Background()
	var old *string
	_ = pool.QueryRow(ctx, `SELECT value::text FROM platform_settings WHERE key = $1`, key).Scan(&old)
	exec(t, pool, `INSERT INTO platform_settings (key, value) VALUES ($1, $2::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, jsonValue)
	t.Cleanup(func() {
		if old == nil {
			_, _ = pool.Exec(ctx, `DELETE FROM platform_settings WHERE key = $1`, key)
			return
		}
		_, _ = pool.Exec(ctx, `UPDATE platform_settings SET value = $2::jsonb WHERE key = $1`, key, *old)
	})
}

func newStaff(t *testing.T, pool *pgxpool.Pool, role string) uuid.UUID {
	t.Helper()
	id := newUser(t, pool, "Staff "+role)
	exec(t, pool, `UPDATE users SET platform_role = $2 WHERE id = $1`, id, role)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func TestRemoveAndRestoreListing(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, offers, listings := NewStudioService(pool), NewOfferService(pool), NewListingService(pool)
	admin := NewAdminService(pool)

	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	adminID, support := newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it

	p := readyDraft(t, pool, seller, "Removable")
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil || p.Listing.Status != models.ListingPublished {
		t.Fatalf("publish: %v", err)
	}
	listingID := p.Listing.ID
	ref, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}

	// Support can read but not act; ordinary users can't even read.
	if _, err := admin.Listings(ctx, support, AdminListingQuery{Query: "Removable"}); err != nil {
		t.Fatalf("support read: %v", err)
	}
	wantCode(t, admin.RemoveListing(ctx, support, listingID, RemoveListingInput{Reason: "x"}), "FORBIDDEN")
	_, err = admin.Listings(ctx, buyer, AdminListingQuery{})
	wantCode(t, err, "FORBIDDEN")
	wantCode(t, admin.RemoveListing(ctx, adminID, listingID, RemoveListingInput{Reason: "  "}), "VALIDATION_FAILED")

	if err := admin.RemoveListing(ctx, adminID, listingID, RemoveListingInput{Reason: "Misrepresented revenue", NotifySeller: true}); err != nil {
		t.Fatal(err)
	}
	// Public routes no longer know it; the pending offer was declined and both sides told.
	if _, err := listings.Detail(ctx, listingID, nil); err == nil {
		t.Fatal("a removed listing must 404 publicly")
	}
	var offerStatus string
	_ = pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, ref.ID).Scan(&offerStatus)
	if offerStatus != models.OfferDeclined {
		t.Fatalf("offer status = %s", offerStatus)
	}
	if rows := outboxRows(t, pool, seller, "listing_removed"); len(rows) != 1 {
		t.Fatalf("seller emails = %v", rows)
	}
	if rows := outboxRows(t, pool, buyer, "offer_declined"); len(rows) != 1 {
		t.Fatalf("buyer emails = %v", rows)
	}
	// Studio shows the reason and refuses edits.
	got, err := studio.Product(ctx, seller, p.ID)
	if err != nil || got.Listing.Status != models.ListingRemoved || got.Listing.RemovalReason != "Misrepresented revenue" || got.ContentEditable {
		t.Fatalf("studio view: %v %+v", err, got.Listing)
	}
	desc := "new"
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc}); err == nil {
		t.Fatal("a removed listing must not be editable")
	}
	if _, err := studio.Publish(ctx, seller, p.ID); err == nil {
		t.Fatal("a removed listing must not be publishable")
	}
	wantCode(t, admin.RemoveListing(ctx, adminID, listingID, RemoveListingInput{Reason: "again"}), "CONFLICT")

	// Restore returns it to draft; the seller publishes again.
	if err := admin.RestoreListing(ctx, adminID, listingID); err != nil {
		t.Fatal(err)
	}
	if got, _ = studio.Product(ctx, seller, p.ID); got.Listing.Status != models.ListingDraft || got.Listing.RemovalReason != "" {
		t.Fatalf("after restore: %+v", got.Listing)
	}
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingPublished {
		t.Fatalf("republish: %v", err)
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE entity = 'listing' AND entity_id = $1
		AND action IN ('listing.removed', 'listing.restored')`, listingID.String()).Scan(&audits)
	if audits != 2 {
		t.Fatalf("audit rows = %d", audits)
	}
	d, err := admin.ListingDetail(ctx, support, listingID)
	if err != nil || d.CanAct || len(d.History) < 3 || d.Name != "Removable" {
		t.Fatalf("detail: %v canAct=%v history=%d", err, d.CanAct, len(d.History))
	}
}

func TestRemoveUnderOfferNeedsForce(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, offers, admin := NewStudioService(pool), NewOfferService(pool), NewAdminService(pool)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	adminID := newStaff(t, pool, models.RoleAdmin)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it

	p := readyDraft(t, pool, seller, "Underoffer")
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := offers.MakeOffer(ctx, buyer, p.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatal(err)
	}

	wantCode(t, admin.RemoveListing(ctx, adminID, p.Listing.ID, RemoveListingInput{Reason: "scam"}), "CONFLICT")
	// A deal past signing is dispute territory, even when forced.
	exec(t, pool, `UPDATE deals SET status = 'awaiting_funding' WHERE id = $1`, dealID)
	wantCode(t, admin.RemoveListing(ctx, adminID, p.Listing.ID, RemoveListingInput{Reason: "scam", Force: true}), "CONFLICT")
	exec(t, pool, `UPDATE deals SET status = 'awaiting_signatures' WHERE id = $1`, dealID)
	if err := admin.RemoveListing(ctx, adminID, p.Listing.ID, RemoveListingInput{Reason: "scam", Force: true}); err != nil {
		t.Fatal(err)
	}
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM deals WHERE id = $1`, dealID).Scan(&status)
	if status != models.DealCancelled {
		t.Fatalf("deal status = %s", status)
	}
	if rows := outboxRows(t, pool, buyer, "deal_cancelled"); len(rows) != 1 {
		t.Fatalf("buyer deal_cancelled emails = %v", rows)
	}
}

func TestReviewQueue(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, admin := NewStudioService(pool), NewAdminService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	adminID := newStaff(t, pool, models.RoleAdmin)
	setSetting(t, pool, "listing_review_mode", `"first_listing"`)

	p := readyDraft(t, pool, seller, "Reviewed")
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil || p.Listing.Status != models.ListingPendingReview || p.Listing.SubmittedAt == nil {
		t.Fatalf("first listing should wait for review: %v %+v", err, p.Listing)
	}
	// Content stays editable while in review.
	desc := "Edited while in review."
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc}); err != nil {
		t.Fatalf("edit during review: %v", err)
	}
	if _, err := NewListingService(pool).Detail(ctx, p.Listing.ID, nil); err == nil {
		t.Fatal("a listing in review must not be public")
	}
	// Reviewer asks for changes, then approves the resubmission.
	wantCode(t, admin.RequestListingChanges(ctx, adminID, p.Listing.ID, " "), "VALIDATION_FAILED")
	if err := admin.RequestListingChanges(ctx, adminID, p.Listing.ID, "Add real screenshots."); err != nil {
		t.Fatal(err)
	}
	got, _ := studio.Product(ctx, seller, p.ID)
	if got.Listing.Status != models.ListingDraft || got.Listing.ReviewNote != "Add real screenshots." {
		t.Fatalf("after request changes: %+v", got.Listing)
	}
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingPendingReview {
		t.Fatalf("resubmit: %v", err)
	}
	if err := admin.ApproveListing(ctx, adminID, p.Listing.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = studio.Product(ctx, seller, p.ID)
	if got.Listing.Status != models.ListingPublished {
		t.Fatalf("after approve: %+v", got.Listing)
	}
	wantCode(t, admin.ApproveListing(ctx, adminID, p.Listing.ID), "CONFLICT")
	endEarlyAccess(t, pool, p.Listing.ID)
	if _, err := NewListingService(pool).Detail(ctx, p.Listing.ID, nil); err != nil {
		t.Fatalf("approved listing should be public: %v", err)
	}

	// mode "all" reviews the next listing too, even for this experienced seller.
	setSetting(t, pool, "listing_review_mode", `"all"`)
	p2 := readyDraft(t, pool, seller, "Reviewed Two")
	if p2, err = studio.Publish(ctx, seller, p2.ID); err != nil || p2.Listing.Status != models.ListingPendingReview {
		t.Fatalf("mode all: %v %+v", err, p2.Listing)
	}
	// "first_listing" would not.
	setSetting(t, pool, "listing_review_mode", `"first_listing"`)
	p3 := readyDraft(t, pool, seller, "Reviewed Three")
	if p3, err = studio.Publish(ctx, seller, p3.ID); err != nil || p3.Listing.Status != models.ListingPublished {
		t.Fatalf("second listing skips review: %v %+v", err, p3.Listing)
	}
}

func TestListingFlags(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, admin, listings := NewStudioService(pool), NewAdminService(pool), NewListingService(pool)
	seller, reporter := newUser(t, pool, "Seller"), newUser(t, pool, "Reporter")
	cleanupUsers(t, pool, seller, reporter)
	adminID := newStaff(t, pool, models.RoleAdmin)

	p := readyDraft(t, pool, seller, "Flagged")
	// A brand-new seller account trips the new_seller rule on publish.
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	d, err := admin.ListingDetail(ctx, adminID, p.Listing.ID)
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]bool{}
	for _, f := range d.Flags {
		reasons[f.Reason] = f.Status == "open" && f.Source == "system"
	}
	if !reasons["new_seller"] {
		t.Fatalf("flags = %+v", d.Flags)
	}

	wantCode(t, listings.ReportListing(ctx, reporter, p.Listing.ID, "nonsense", ""), "VALIDATION_FAILED")
	wantCode(t, listings.ReportListing(ctx, seller, p.Listing.ID, "scam", ""), "FORBIDDEN")
	if err := listings.ReportListing(ctx, reporter, p.Listing.ID, "scam", "Numbers look made up."); err != nil {
		t.Fatal(err)
	}
	wantCode(t, listings.ReportListing(ctx, reporter, p.Listing.ID, "scam", "again"), "CONFLICT")

	page, err := admin.Listings(ctx, adminID, AdminListingQuery{Flagged: true, Query: "Flagged"})
	if err != nil || len(page.Listings) != 1 || page.Listings[0].OpenFlags < 2 {
		t.Fatalf("flagged filter: %v %+v", err, page.Listings)
	}
	d, _ = admin.ListingDetail(ctx, adminID, p.Listing.ID)
	for _, f := range d.Flags {
		if err := admin.ResolveListingFlag(ctx, adminID, f.ID, "dismissed", "checked"); err != nil {
			t.Fatal(err)
		}
		wantCode(t, admin.ResolveListingFlag(ctx, adminID, f.ID, "dismissed", ""), "NOT_FOUND")
	}
	page, _ = admin.Listings(ctx, adminID, AdminListingQuery{Flagged: true, Query: "Flagged"})
	if len(page.Listings) != 0 {
		t.Fatalf("all flags are closed: %+v", page.Listings)
	}
	exec(t, pool, `DELETE FROM listing_flags WHERE listing_id = $1`, p.Listing.ID)
}
