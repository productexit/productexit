package service

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestLinkedAccounts(t *testing.T) {
	seller := repos.SignupFingerprint{Email: "a@acme-corp.example", IPHash: "ip1", DeviceHash: "dev1"}
	if got := linkedAccounts(seller, repos.SignupFingerprint{Email: "b@gmail.com", IPHash: "other", DeviceHash: "other"}); len(got) != 0 {
		t.Fatalf("unrelated accounts flagged: %v", got)
	}
	if got := linkedAccounts(seller, repos.SignupFingerprint{Email: "b@gmail.com", IPHash: "ip1", DeviceHash: "other"}); len(got) != 1 || got[0] != "same_ip" {
		t.Fatalf("shared signup ip: %v", got)
	}
	if got := linkedAccounts(seller, repos.SignupFingerprint{Email: "b@gmail.com", IPHash: "other", DeviceHash: "dev1"}); len(got) != 1 || got[0] != "same_device" {
		t.Fatalf("shared device: %v", got)
	}
	if got := linkedAccounts(seller, repos.SignupFingerprint{Email: "b@acme-corp.example", IPHash: "other", DeviceHash: "other"}); len(got) != 1 || got[0] != "same_email_domain" {
		t.Fatalf("shared company domain: %v", got)
	}
	// A public mail provider is not a company.
	seller.Email = "a@gmail.com"
	if got := linkedAccounts(seller, repos.SignupFingerprint{Email: "b@gmail.com", IPHash: "other", DeviceHash: "other"}); len(got) != 0 {
		t.Fatalf("shared public provider flagged: %v", got)
	}
	// Blank hashes never match each other.
	blank := repos.SignupFingerprint{Email: "a@gmail.com"}
	if got := linkedAccounts(blank, repos.SignupFingerprint{Email: "b@outlook.com"}); len(got) != 0 {
		t.Fatalf("blank signals matched: %v", got)
	}
}

func TestShillBidAndOffer(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, linked, stranger := newUser(t, pool, "Seller"), newUser(t, pool, "Linked"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, linked, stranger)
	setFingerprint(t, pool, seller, "seller-"+uuid.NewString()+"@shillco.example", "ip-shared", "dev-shared")
	setFingerprint(t, pool, linked, "linked-"+uuid.NewString()+"@gmail.com", "ip-shared", "dev-linked")
	setFingerprint(t, pool, stranger, "stranger-"+uuid.NewString()+"@gmail.com", "ip-other", "dev-other")

	auctions := NewAuctionService(pool, slog.New(slog.DiscardHandler))
	auction := publishAuction(t, pool, seller, 100_000, 500_000)
	auctionID := auction.Listing.ID

	wantAPICode(t, auctions.PlaceBid(ctx, seller, auctionID, 100_000), "FORBIDDEN")
	if n := len(shillFlags(t, pool, auctionID)); n != 0 {
		t.Fatalf("seller's own bid created %d shill flags", n)
	}

	if err := auctions.PlaceBid(ctx, linked, auctionID, 100_000); err != nil {
		t.Fatal(err)
	}
	flags := shillFlags(t, pool, auctionID)
	if len(flags) != 1 || flags[0].Source != "system" || flags[0].Status != "open" || !strings.Contains(flags[0].Detail, "same_ip") {
		t.Fatalf("shill flag = %+v", flags)
	}
	audits := shillAuditData(t, pool, auctionID, "bid.possible_shill")
	if len(audits) != 1 || !strings.Contains(audits[0], "same_ip") || !strings.Contains(audits[0], seller.String()) || !strings.Contains(audits[0], linked.String()) {
		t.Fatalf("bid audit = %v", audits)
	}

	if err := auctions.PlaceBid(ctx, stranger, auctionID, 110_000); err != nil {
		t.Fatal(err)
	}
	if n := len(shillFlags(t, pool, auctionID)); n != 1 {
		t.Fatalf("unrelated bid changed flag count to %d", n)
	}
	if n := len(shillAuditData(t, pool, auctionID, "bid.possible_shill")); n != 1 {
		t.Fatalf("unrelated bid wrote %d shill audits", n)
	}

	offers := NewOfferService(pool)
	fixed := publishFixed(t, pool, seller)
	fixedID := fixed.Listing.ID
	// Same device and company domain, different address.
	setFingerprint(t, pool, linked, "buyer-"+uuid.NewString()+"@shillco.example", "ip-buyer", "dev-shared")

	if _, err := offers.MakeOffer(ctx, seller, fixedID, MakeOfferInput{AmountCents: 100_000}); err == nil {
		t.Fatal("seller offer should be refused")
	} else {
		wantAPICode(t, err, "FORBIDDEN")
	}
	if n := len(shillFlags(t, pool, fixedID)); n != 0 {
		t.Fatalf("seller's own offer created %d shill flags", n)
	}
	if _, err := offers.MakeOffer(ctx, stranger, fixedID, MakeOfferInput{AmountCents: 100_000}); err != nil {
		t.Fatal(err)
	}
	if n := len(shillFlags(t, pool, fixedID)); n != 0 {
		t.Fatalf("unrelated offer created %d shill flags", n)
	}
	if _, err := offers.MakeOffer(ctx, linked, fixedID, MakeOfferInput{AmountCents: 120_000}); err != nil {
		t.Fatal(err)
	}
	flags = shillFlags(t, pool, fixedID)
	if len(flags) != 1 || !strings.Contains(flags[0].Detail, "same_email_domain") || !strings.Contains(flags[0].Detail, "same_device") {
		t.Fatalf("offer shill flag = %+v", flags)
	}
	audits = shillAuditData(t, pool, fixedID, "offer.possible_shill")
	if len(audits) != 1 || !strings.Contains(audits[0], "same_email_domain") || !strings.Contains(audits[0], "same_device") ||
		!strings.Contains(audits[0], seller.String()) || !strings.Contains(audits[0], linked.String()) || !strings.Contains(audits[0], fixedID.String()) {
		t.Fatalf("offer audit = %v", audits)
	}
}

func setFingerprint(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, email, ipHash, deviceHash string) {
	t.Helper()
	exec(t, pool, `UPDATE users SET email = $2, signup_ip_hash = $3, signup_device_hash = $4 WHERE id = $1`,
		id, email, ipHash, deviceHash)
}

func shillFlags(t *testing.T, pool *pgxpool.Pool, listingID uuid.UUID) []models.ListingFlag {
	t.Helper()
	flags, err := repos.ListingFlags(context.Background(), pool, listingID)
	if err != nil {
		t.Fatal(err)
	}
	var out []models.ListingFlag
	for _, f := range flags {
		if f.Reason == shillFlagReason {
			out = append(out, f)
		}
	}
	return out
}

func shillAuditData(t *testing.T, pool *pgxpool.Pool, listingID uuid.UUID, action string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT data::text FROM audit_log
		WHERE entity = 'listing' AND entity_id = $1 AND action = $2`, listingID.String(), action)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			t.Fatal(err)
		}
		out = append(out, data)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func publishFixed(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID) models.StudioProduct {
	t.Helper()
	ctx := context.Background()
	studio := NewStudioService(pool)
	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Shillfixed", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	ref := uuid.NewString()
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, 'github', $2), ($1, 'domain', $3)`,
		p.ID, "shill/"+ref, ref+".example")
	exec(t, pool, `INSERT INTO product_verifications (product_id, kind, status) VALUES
		($1, 'code_scan', 'passed'), ($1, 'revenue', 'passed'), ($1, 'domain', 'passed')`, p.ID)
	desc, runbook := "What it does.", "Deploy."
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc, Runbook: &runbook}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.ReplaceServices(ctx, seller, p.ID, []models.ProductService{{Layer: "App", Service: "Fly.io"}}, false); err != nil {
		t.Fatal(err)
	}
	price, reason, support, nonCompete := int64(500_000), "Moving on.", 30, 12
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{
		AskingPriceCents: &price, SaleReason: &reason, SupportDays: &support, NonCompeteMonths: &nonCompete, Signing: esigned("Seller"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.ConfirmPrice(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	p, err = studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
