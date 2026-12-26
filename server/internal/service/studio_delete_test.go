package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestDeleteProduct(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool).WithLogoDir(t.TempDir())

	var seller, other, buyer uuid.UUID
	for _, dst := range []*uuid.UUID{&seller, &other, &buyer} {
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'U', now()) RETURNING id`,
			"del-"+uuid.NewString()+"@example.com").Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		ids := []uuid.UUID{seller, other, buyer}
		_, _ = pool.Exec(ctx, `DELETE FROM offers WHERE buyer_id = ANY($1)`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = ANY($1))`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = ANY($1)`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, ids)
	})

	mk := func(name string) uuid.UUID {
		p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
			Name: name, Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
		})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}

	// A clean draft deletes, listing and all, and only for its owner.
	clean := mk("Clean")
	if _, err := pool.Exec(ctx, `INSERT INTO listings (product_id, status, asking_price_cents) VALUES ($1, 'draft', 100000)`, clean); err != nil {
		t.Fatal(err)
	}
	if p, err := studio.Product(ctx, seller, clean); err != nil || p.DeleteBlockedReason != "" {
		t.Fatalf("clean product blocked: %v %q", err, p.DeleteBlockedReason)
	}
	wantAPICode(t, studio.DeleteProduct(ctx, other, clean), "NOT_FOUND")
	if err := studio.DeleteProduct(ctx, seller, clean); err != nil {
		t.Fatalf("delete clean: %v", err)
	}
	if _, err := studio.Product(ctx, seller, clean); err == nil {
		t.Fatal("product still exists")
	}

	// Any offer, even a withdrawn one, blocks deletion.
	offered := mk("Offered")
	var listingID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO listings (product_id, status, asking_price_cents, published_at)
		VALUES ($1, 'published', 100000, now()) RETURNING id`, offered).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, 90000, 'USD', 'withdrawn')`, listingID, buyer); err != nil {
		t.Fatal(err)
	}
	p, err := studio.Product(ctx, seller, offered)
	if err != nil || p.DeleteBlockedReason == "" {
		t.Fatalf("offered product not blocked: %v %q", err, p.DeleteBlockedReason)
	}
	wantAPICode(t, studio.DeleteProduct(ctx, seller, offered), "CONFLICT")
	if _, err := studio.Product(ctx, seller, offered); err != nil {
		t.Fatalf("blocked delete removed the product: %v", err)
	}

	// Bids block it too.
	bid := mk("Bid")
	if err := pool.QueryRow(ctx, `INSERT INTO listings (product_id, status, asking_price_cents, published_at)
		VALUES ($1, 'published', 100000, now()) RETURNING id`, bid).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO bids (listing_id, bidder_id, amount_cents) VALUES ($1, $2, 90000)`, listingID, buyer); err != nil {
		t.Fatal(err)
	}
	wantAPICode(t, studio.DeleteProduct(ctx, seller, bid), "CONFLICT")
	_, _ = pool.Exec(ctx, `DELETE FROM bids WHERE bidder_id = $1`, buyer)

	// So does what other people or staff have on record.
	listed := func(status string) (uuid.UUID, uuid.UUID) {
		t.Helper()
		id := mk("Recorded")
		var l uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO listings (product_id, status, asking_price_cents) VALUES ($1, $2, 100000) RETURNING id`, id, status).Scan(&l); err != nil {
			t.Fatal(err)
		}
		return id, l
	}
	blocked := func(what string, product uuid.UUID) {
		t.Helper()
		if p, err := studio.Product(ctx, seller, product); err != nil || p.DeleteBlockedReason == "" {
			t.Errorf("%s: no reason shown: %v", what, err)
		}
		wantAPICode(t, studio.DeleteProduct(ctx, seller, product), "CONFLICT")
	}
	messaged, l := listed("draft")
	exec(t, pool, `INSERT INTO conversations (listing_id, buyer_id, seller_id) VALUES ($1, $2, $3)`, l, buyer, seller)
	blocked("messages", messaged)
	signed, l := listed("draft")
	signedNDA(t, pool, signed, l, buyer, "approved")
	blocked("a signed NDA", signed)
	reported, l := listed("draft")
	exec(t, pool, `INSERT INTO listing_flags (listing_id, source, reason, created_by) VALUES ($1, 'user', 'scam', $2)`, l, buyer)
	blocked("a report", reported)
	removed, _ := listed("removed")
	blocked("a removal", removed)

	// A routine check by the system isn't somebody else's record.
	flagged, l := listed("draft")
	exec(t, pool, `INSERT INTO listing_flags (listing_id, source, reason) VALUES ($1, 'system', 'new_seller')`, l)
	if err := studio.DeleteProduct(ctx, seller, flagged); err != nil {
		t.Errorf("a system flag blocked deletion: %v", err)
	}
}
