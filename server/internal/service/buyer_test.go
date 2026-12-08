package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

func TestTierCoversAskingPrice(t *testing.T) {
	if models.TierForPrice(4_999_999) != models.TierUnder50k || models.TierForPrice(5_000_000) != models.Tier50k250k {
		t.Fatal("tier boundaries")
	}
	if models.TierForPrice(25_000_000) != models.Tier50k250k || models.TierForPrice(25_000_001) != models.Tier250k1m {
		t.Fatal("250k boundary")
	}
	if models.TierForPrice(100_000_000) != models.Tier250k1m || models.TierForPrice(100_000_001) != models.Tier1mPlus {
		t.Fatal("1m boundary")
	}
	if !models.TierCovers(models.Tier50k250k, 4_000_000) || models.TierCovers(models.TierUnder50k, 8_000_000) {
		t.Fatal("coverage")
	}
	if models.TierCovers("", 100) || models.TierCovers(models.TierUnder50k, 5_000_000) {
		t.Fatal("empty or exact $50k is not covered by the lowest tier")
	}
}

func TestBuyerProfileCompleteness(t *testing.T) {
	p := models.BuyerProfile{BuyerType: models.BuyerIndividual}
	p.Finish()
	if p.Completeness != 20 { // type, and no company name is required
		t.Fatalf("individual baseline = %d", p.Completeness)
	}
	about := "I buy small SaaS businesses."
	p.About = about
	min, max := int64(100), int64(200)
	p.BudgetMinCents, p.BudgetMaxCents = &min, &max
	p.Categories = []string{models.CategoryFinance}
	p.BusinessModels = []string{models.BillingSubscription}
	p.MinMRRCents = &min
	acq := 1
	p.AcquisitionsCount = &acq
	p.LinkedInURL = "https://www.linkedin.com/in/a"
	p.WebsiteURL = "https://example.com"
	p.Finish()
	if p.Completeness != 100 {
		t.Fatalf("full individual = %d", p.Completeness)
	}
	p.BuyerType = models.BuyerFund
	p.CompanyName = ""
	p.Finish()
	if p.Completeness != 90 {
		t.Fatalf("fund without a name = %d", p.Completeness)
	}
}

func TestBuyerRequirementsAndProof(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer := insertUser(t, pool, "seller"), insertUser(t, pool, "buyer")
	productID, listingID := insertPricedListing(t, pool, seller, 4_000_000, true, true)
	_, highID := insertPricedListing(t, pool, seller, 8_000_000, false, true)

	offers := NewOfferService(pool)
	_, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_000_000})
	wantMissing(t, err, models.MissingIdentity, models.MissingProofOfFunds)

	if _, err := pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer); err != nil {
		t.Fatal(err)
	}
	_, err = offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_000_000})
	wantMissing(t, err, models.MissingProofOfFunds)

	buyers := NewBuyerService(pool, nil)
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF")
	if _, err := buyers.UploadProof(ctx, buyer, "statement.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	queue, err := buyers.ListProofs(ctx, models.ProofPending)
	if err != nil || len(queue) == 0 {
		t.Fatalf("queue: %v len %d", err, len(queue))
	}
	var proofID uuid.UUID
	for _, p := range queue {
		if p.UserID == buyer {
			proofID = p.ID
			if p.Email == "" || !p.HasDocument {
				t.Fatalf("admin row: %+v", p)
			}
		}
	}
	if _, err := buyers.ReviewProof(ctx, seller, proofID, models.ProofVerified, models.TierUnder50k, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := offers.MakeOffer(ctx, buyer, listingID, MakeOfferInput{AmountCents: 4_000_000}); err != nil {
		t.Fatal(err)
	}
	_, err = offers.MakeOffer(ctx, buyer, highID, MakeOfferInput{AmountCents: 8_000_000})
	wantMissing(t, err, models.MissingProofOfFunds)

	if _, err := buyers.UploadProof(ctx, buyer, "statement.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	queue, err = buyers.ListProofs(ctx, models.ProofPending)
	if err != nil {
		t.Fatal(err)
	}
	proofID = uuid.Nil
	for _, p := range queue {
		if p.UserID == buyer {
			proofID = p.ID
		}
	}
	if _, err := buyers.ReviewProof(ctx, seller, proofID, models.ProofVerified, models.Tier50k250k, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := offers.MakeOffer(ctx, buyer, highID, MakeOfferInput{AmountCents: 8_000_000}); err != nil {
		t.Fatal(err)
	}

	// A live listing keeps its buyer requirements.
	yes := true
	if _, err := NewStudioService(pool).UpdateListing(ctx, seller, productID, UpdateListingInput{RequireProofOfFunds: &yes}); err == nil {
		t.Fatal("expected live listing to refuse buyer requirements")
	}

	profile, err := buyers.Save(ctx, buyer, BuyerProfileInput{
		BuyerType: models.BuyerIndividual, About: "I buy small tools.",
		LinkedInURL: "linkedin.com/in/buyer", WebsiteURL: "https://buyer.example",
		Categories: []string{models.CategoryDeveloperTools}, BusinessModels: []string{models.BillingSubscription},
	})
	if err != nil {
		t.Fatal(err)
	}
	if profile.Completeness < 50 || profile.OfferCount != 2 || profile.Proof.Tier != models.Tier50k250k {
		t.Fatalf("profile: %+v", profile)
	}
	if _, err := buyers.Save(ctx, buyer, BuyerProfileInput{BuyerType: models.BuyerIndividual, LinkedInURL: "https://evil.example"}); err == nil {
		t.Fatal("expected linkedin host to be rejected")
	}
	pub, err := NewProfileService(pool, nil, ProfileOptions{}).Public(ctx, buyer)
	if err != nil || pub.Buyer == nil || pub.Buyer.LinkedInURL == "" || !pub.Buyer.ProofOfFunds {
		t.Fatalf("public: %+v err %v", pub, err)
	}

	// The warning goes out inside 7 days, then the tier expires, then the file is deleted.
	if _, err := pool.Exec(ctx, `
		UPDATE proof_of_funds SET expires_at = now() + interval '3 days', expiry_notice_at = NULL
		WHERE id = $1`, proofID); err != nil {
		t.Fatal(err)
	}
	if err := buyers.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	var notices int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = 'proof_of_funds_expiring'`, buyer).Scan(&notices); err != nil || notices != 1 {
		t.Fatalf("notices = %d err %v", notices, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE proof_of_funds SET expires_at = now() - interval '1 hour' WHERE user_id = $1 AND status = 'verified'`, buyer); err != nil {
		t.Fatal(err)
	}
	if err := buyers.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM proof_of_funds WHERE user_id = $1 AND status = 'verified'`, buyer).Scan(&live); err != nil || live != 0 {
		t.Fatalf("live verified = %d err %v", live, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE proof_of_funds SET reviewed_at = now() - interval '31 days' WHERE user_id = $1`, buyer); err != nil {
		t.Fatal(err)
	}
	if err := buyers.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	var docs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM proof_documents WHERE user_id = $1`, buyer).Scan(&docs); err != nil || docs != 0 {
		t.Fatalf("documents left = %d err %v", docs, err)
	}
}

func wantMissing(t *testing.T, err error, codes ...string) {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "BUYER_REQUIREMENTS_NOT_MET" {
		t.Fatalf("err = %v, want BUYER_REQUIREMENTS_NOT_MET", err)
	}
	if len(apiErr.Missing) != len(codes) {
		t.Fatalf("missing = %v, want %v", apiErr.Missing, codes)
	}
	for i := range codes {
		if apiErr.Missing[i] != codes[i] {
			t.Fatalf("missing = %v, want %v", apiErr.Missing, codes)
		}
	}
}

func insertUser(t *testing.T, pool *pgxpool.Pool, prefix string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (email, password_hash, display_name, email_verified_at, residence_country, eligibility_attested_at)
		VALUES ($1, 'x', $2, now(), 'US', now()) RETURNING id`,
		prefix+"-"+uuid.NewString()+"@example.com", prefix).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM email_outbox WHERE user_id = $1`,
			`DELETE FROM notifications WHERE user_id = $1`,
			`DELETE FROM audit_log WHERE actor_id = $1 OR entity_id = $1::text`,
			`DELETE FROM offers WHERE buyer_id = $1 OR listing_id IN (SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE p.owner_id = $1)`,
			`DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = $1)`,
			`DELETE FROM products WHERE owner_id = $1`,
			`DELETE FROM proof_of_funds WHERE user_id = $1 OR reviewed_by = $1`,
			`DELETE FROM proof_documents WHERE user_id = $1`,
			`DELETE FROM buyer_profiles WHERE user_id = $1`,
			`DELETE FROM users WHERE id = $1`,
		} {
			if _, err := pool.Exec(ctx, q, id); err != nil {
				t.Errorf("cleanup %s: %v", q, err)
			}
		}
	})
	return id
}

func insertPricedListing(t *testing.T, pool *pgxpool.Pool, owner uuid.UUID, price int64, identity, proof bool) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var productID, listingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (owner_id, name, tagline, category, billing_model, stage, tech_stack, started_on)
		VALUES ($1, $2, 'A product.', 'developer_tools', 'subscription', 'post_revenue', '{}', current_date) RETURNING id`,
		owner, "Proof "+uuid.NewString()).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, currency, published_at,
		                      require_verified_identity, require_proof_of_funds)
		VALUES ($1, 'published', $2, 'USD', now(), $3, $4) RETURNING id`,
		productID, price, identity, proof).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	return productID, listingID
}
