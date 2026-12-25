package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func newUser(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash, display_name, email_verified_at, residence_country, eligibility_attested_at)
		 VALUES ($1, 'x', $2, now(), 'US', now()) RETURNING id`,
		"u-"+uuid.NewString()+"@example.com", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// cleanupUsers deletes everything the test users touched (deals first: they RESTRICT).
func cleanupUsers(t *testing.T, pool *pgxpool.Pool, users ...uuid.UUID) {
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM escrow_transactions WHERE deal_id IN (SELECT id FROM deals WHERE buyer_id = ANY($1) OR seller_id = ANY($1))`,
			`DELETE FROM case_studies WHERE deal_id IN (SELECT id FROM deals WHERE buyer_id = ANY($1) OR seller_id = ANY($1))`,
			`DELETE FROM deals WHERE buyer_id = ANY($1) OR seller_id = ANY($1)`,
			`DELETE FROM offers WHERE buyer_id = ANY($1)`,
			`DELETE FROM bids WHERE bidder_id = ANY($1)`,
			`DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = ANY($1))`,
			`DELETE FROM products WHERE owner_id = ANY($1)`,
			`DELETE FROM users WHERE id = ANY($1)`,
		} {
			if _, err := pool.Exec(ctx, q, users); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestStudioToDealFlow(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, offers, deals := NewStudioService(pool), NewOfferService(pool), NewDealService(pool)

	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Stranger")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = ANY($1)`, []uuid.UUID{buyer, other}) // offers of $10,000+ need it
	cleanupUsers(t, pool, seller, buyer, other)

	// --- Studio: create and prepare a product.
	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Flowtest", Tagline: "A product.", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Column != models.ColumnPostRevenue || readyCount(p.Readiness) != 0 {
		t.Fatalf("new product = %+v", p)
	}
	if _, err := studio.Product(ctx, other, p.ID); err == nil {
		t.Fatal("other users must not see the product")
	}
	if _, err := studio.Publish(ctx, seller, p.ID); err == nil {
		t.Fatal("publish without a listing should fail")
	}

	// Integrations aren't built yet: connect sources and verifications directly.
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref, commit_count) VALUES
		($1, 'github', 'flow/app', 10), ($1, 'domain', 'flow.dev', NULL), ($1, 'stripe', 'acct_1', NULL)`, p.ID)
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
	inclusions := []string{"Source code", "  ", "Domain"}
	p, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{
		AskingPriceCents: &price, SaleReason: &reason, Inclusions: &inclusions, SupportDays: &support, NonCompeteMonths: &nonCompete,
		Signing: esigned("Seller"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Listing.Inclusions) != 2 || readyCount(p.Readiness) != 4 {
		t.Fatalf("after edits: inclusions %v, ready %d", p.Listing.Inclusions, readyCount(p.Readiness))
	}
	if _, err := studio.Publish(ctx, seller, p.ID); err == nil {
		t.Fatal("publish with an unconfirmed price should fail")
	}
	if p, err = studio.ConfirmPrice(ctx, seller, p.ID); err != nil || p.Listing.PriceConfirmedAt == nil {
		t.Fatalf("confirm: %v", err)
	}
	// Changing the price clears the confirmation.
	newPrice := int64(4_800_000)
	if p, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &newPrice}); err != nil || p.Listing.PriceConfirmedAt != nil {
		t.Fatalf("price change should clear confirmation: %v", err)
	}
	if _, err := studio.ConfirmPrice(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingPublished || p.Column != models.ColumnListed {
		t.Fatalf("publish: %v %+v", err, p.Listing)
	}
	// A live listing's copy can be fixed, but its stage and price are locked.
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc}); err != nil {
		t.Fatalf("copy edits are allowed while listed: %v", err)
	}
	liveStage := models.StagePreRevenue
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Stage: &liveStage}); err == nil {
		t.Fatal("stage changed while listed")
	}
	listingID := p.Listing.ID

	// --- Offers.
	if _, err := offers.MakeOffer(ctx, seller, listingID, MakeOfferInput{AmountCents: 100_000}); err == nil {
		t.Fatal("sellers cannot offer on their own listing")
	}
	ref, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_500_000, Message: "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_600_000}); err == nil {
		t.Fatal("one open offer per buyer")
	}
	otherRef, err := offers.MakeOffer(ctx, other, listingID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := NewListingService(pool).Detail(ctx, listingID, &buyer)
	if err != nil || detail.Viewer == nil || detail.Viewer.PendingOffer == nil || detail.Viewer.PendingOffer.ID != ref.ID {
		t.Fatalf("viewer state: %v %+v", err, detail.Viewer)
	}
	if detail.Metrics.MonthlyCostsCents == nil || *detail.Metrics.MonthlyCostsCents != 2000 || len(detail.Inclusions) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if _, err := offers.Accept(ctx, buyer, ref.ID, AcceptOfferInput{Signing: esigned("Buyer")}); err == nil {
		t.Fatal("only the seller can accept")
	}
	if _, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{}); err == nil {
		t.Fatal("accepting requires a signature on the handover contract")
	}

	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offers.Accept(ctx, seller, otherRef.ID, AcceptOfferInput{Signing: esigned("Seller Name")}); err == nil {
		t.Fatal("the other offer should have been declined")
	}
	if rows := outboxRows(t, pool, other, "offer_declined"); len(rows) != 1 || rows[0].Status != "pending" || rows[0].Dedupe != "offer_declined:"+otherRef.ID.String() {
		t.Fatalf("competing offer declined email: %+v", rows)
	}
	if rows := outboxRows(t, pool, buyer, "offer_declined"); len(rows) != 0 {
		t.Fatalf("the accepted buyer was emailed a decline: %+v", rows)
	}

	// --- Studio Listings and Offers pages.
	received, err := offers.ReceivedOffers(ctx, seller)
	if err != nil || len(received) != 2 {
		t.Fatalf("received offers: %v %+v", err, received)
	}
	var baseFeeBps int
	if err := repos.GetSetting(ctx, pool, "success_fee_bps", &baseFeeBps); err != nil {
		t.Fatal(err)
	}
	for _, o := range received {
		if o.FeeBps != baseFeeBps {
			t.Fatalf("received offer feeBps = %d, want the platform rate %d (no plan fee set)", o.FeeBps, baseFeeBps)
		}
		if o.ProductID != p.ID || o.AskingPriceCents != newPrice || o.ListingStatus != models.ListingUnderOffer {
			t.Fatalf("received offer = %+v", o)
		}
		if o.ID == ref.ID && (o.Status != models.OfferAccepted || o.DealID == nil || *o.DealID != dealID) {
			t.Fatalf("accepted offer = %+v", o)
		}
		if o.ID == otherRef.ID && o.Status != models.OfferDeclined {
			t.Fatalf("other offer = %+v", o)
		}
	}
	if theirs, err := offers.ReceivedOffers(ctx, buyer); err != nil || len(theirs) != 0 {
		t.Fatalf("buyers must not see offers on others' listings: %v %+v", err, theirs)
	}
	sellerListings, err := studio.Listings(ctx, seller)
	if err != nil || len(sellerListings) != 1 {
		t.Fatalf("listings: %v %+v", err, sellerListings)
	}
	if l := sellerListings[0]; l.ID != listingID || l.Status != models.ListingUnderOffer || l.OfferCount != 2 ||
		l.PendingOffers != 0 || l.DealID == nil || *l.DealID != dealID || l.PublishedAt == nil {
		t.Fatalf("listing row = %+v", l)
	}
	if theirs, err := studio.Listings(ctx, other); err != nil || len(theirs) != 0 {
		t.Fatalf("others must not see the seller's listings: %v %+v", err, theirs)
	}

	// --- Deal room.
	if _, err := deals.Get(ctx, other, dealID); err == nil {
		t.Fatal("non-parties must not see the deal")
	}
	d, err := deals.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != models.DealAwaitingSignatures || d.ViewerRole != "buyer" || d.FeeBps != baseFeeBps ||
		d.FeeCents != d.AmountCents*int64(baseFeeBps)/10_000 || d.EscrowHeldCents != 0 {
		t.Fatalf("deal = %+v", d)
	}
	if len(d.Items) < 5 || d.Items[0].Title != "GitHub repository" {
		t.Fatalf("items = %+v", d.Items)
	}
	if d.SupportDays != 30 || d.NonCompeteMonths != 12 {
		t.Fatalf("handover terms = %d days, %d months", d.SupportDays, d.NonCompeteMonths)
	}
	var handover models.Agreement
	for _, a := range d.Agreements {
		if a.Kind == models.AgreementNonCompeteSupport {
			handover = a
		}
	}
	if handover.SellerSignedAt == nil || handover.SellerSignedName != "Seller Name" || handover.BuyerSignedAt != nil ||
		!strings.Contains(handover.Body, "Flowtest") || !strings.Contains(handover.Body, "12 months") {
		t.Fatalf("handover contract = %+v", handover)
	}
	for _, a := range d.Agreements {
		if !strings.Contains(a.Body, "Flowtest") {
			t.Fatalf("%s has no text when the deal opens: %q", a.Kind, a.Body)
		}
	}
	if _, err := deals.SignAgreement(ctx, buyer, dealID, models.AgreementNonCompeteSupport, shownAgreement(t, pool, dealID, models.AgreementNonCompeteSupport, esigned(" "))); err == nil {
		t.Fatal("the handover contract needs a typed name")
	}

	for _, kind := range models.AgreementKinds {
		for _, u := range []uuid.UUID{buyer, seller} {
			if kind == models.AgreementNonCompeteSupport && u == seller {
				continue // signed when the offer was accepted
			}
			if _, err := deals.SignAgreement(ctx, u, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned(""))); err == nil {
				t.Fatalf("%s needs a typed name", kind)
			}
			name := "Buyer Name"
			if u == seller {
				name = "Seller Name"
			}
			if d, err = deals.SignAgreement(ctx, u, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if d.Status != models.DealAwaitingFunding {
		t.Fatalf("after signing: %s", d.Status)
	}
	// Each side heard that the other had signed, once, and both that funding is next.
	for _, want := range []struct {
		user uuid.UUID
		key  string
		n    int
	}{
		{seller, "deal_agreements_ready", 1}, {buyer, "deal_agreements_ready", 1},
		{seller, "deal_awaiting_funding", 1}, {buyer, "deal_awaiting_funding", 1},
	} {
		if got := len(outboxRows(t, pool, want.user, want.key)); got != want.n {
			t.Errorf("%s emails for %s = %d, want %d", want.key, want.user, got, want.n)
		}
	}
	if _, err := deals.SignAgreement(ctx, buyer, dealID, models.AgreementKinds[0], shownAgreement(t, pool, dealID, models.AgreementKinds[0], esigned("Buyer Name"))); err == nil {
		t.Fatal("double signing should fail")
	}
	item := d.Items[0].ID
	if _, err := deals.MarkSent(ctx, seller, dealID, item, ""); err == nil {
		t.Fatal("no handover before funding")
	}

	// Payments aren't built yet: fund escrow directly.
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, dealID)

	if _, err := deals.Confirm(ctx, buyer, dealID, item); err == nil {
		t.Fatal("cannot confirm an unsent item")
	}
	if _, err := deals.MarkSent(ctx, buyer, dealID, item, ""); err == nil {
		t.Fatal("buyers cannot mark items sent")
	}
	for _, it := range d.Items {
		if _, err := deals.MarkSent(ctx, seller, dealID, it.ID, "done"); err != nil {
			t.Fatal(err)
		}
	}
	for _, it := range d.Items {
		if d, err = deals.Confirm(ctx, buyer, dealID, it.ID); err != nil {
			t.Fatal(err)
		}
	}
	if d.Status != models.DealInspection || d.InspectionEndsAt == nil || d.EscrowHeldCents != 4_500_000 {
		t.Fatalf("after confirming all: %s %v", d.Status, d.InspectionEndsAt)
	}
	if got := len(outboxRows(t, pool, buyer, "deal_handover_item_sent")); got != len(d.Items) {
		t.Errorf("buyer got %d item-sent emails, want %d", got, len(d.Items))
	}
	if got := len(outboxRows(t, pool, seller, "deal_handover_item_confirmed")); got != len(d.Items) {
		t.Errorf("seller got %d item-confirmed emails, want %d", got, len(d.Items))
	}
	if len(outboxRows(t, pool, buyer, "deal_inspection_started")) != 1 || len(outboxRows(t, pool, seller, "deal_inspection_started")) != 1 {
		t.Error("both sides should hear the inspection started")
	}
	if d, err = deals.Unconfirm(ctx, buyer, dealID, item); err != nil || d.Status != models.DealHandover || d.InspectionStartedAt != nil {
		t.Fatalf("undo should reopen handover: %v %s", err, d.Status)
	}

	if d, err = deals.PostMessage(ctx, seller, dealID, "  Sent the repo.  "); err != nil {
		t.Fatal(err)
	}
	if d.Activity[0].Type != "message" || d.Activity[0].Body != "Sent the repo." {
		t.Fatalf("activity[0] = %+v", d.Activity[0])
	}
	if d, err = deals.RaiseIssue(ctx, buyer, dealID, "Repo is missing history."); err != nil || d.Status != models.DealDisputed || d.OpenIssue == nil {
		t.Fatalf("raise issue: %v %s", err, d.Status)
	}
	if _, err := deals.Confirm(ctx, buyer, dealID, item); err == nil {
		t.Fatal("deal should be paused during a dispute")
	}
	if rows := outboxRows(t, pool, seller, "deal_dispute_opened"); len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("the seller should be told about the dispute: %+v", rows)
	}
	if len(outboxRows(t, pool, buyer, "deal_dispute_opened")) != 0 {
		t.Fatal("the person who opened the issue shouldn't be emailed about it")
	}

	list, err := deals.List(ctx, seller)
	if err != nil || len(list) != 1 || list[0].Role != "seller" || list[0].Counterpart.DisplayName != "Buyer" {
		t.Fatalf("list = %v %+v", err, list)
	}
}
