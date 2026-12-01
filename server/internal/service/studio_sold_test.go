package service

import (
	"context"
	"errors"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

func TestListingContentEditable(t *testing.T) {
	sold := models.ListingSold
	published := models.ListingPublished
	ended := models.ListingEnded
	if listingContentEditable(&sold, true) || listingContentEditable(&sold, false) {
		t.Fatal("a sold listing is editable")
	}
	if listingContentEditable(&published, true) {
		t.Fatal("a newer listing must not hide the sale")
	}
	if !listingContentEditable(&published, false) || !listingContentEditable(nil, false) {
		t.Fatal("an unsold listing should be editable")
	}
	if listingContentEditable(&ended, false) {
		t.Fatal("an ended auction is editable")
	}
}

func TestSoldProductCannotBeEditedOrRelisted(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	other := newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)

	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Sold App", Tagline: "Before", Description: "Old copy", Category: "developer_tools",
		BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, sale_reason, published_at)
		VALUES ($1, 'sold', 500000, 'Moving on', now())`, p.ID); err != nil {
		t.Fatal(err)
	}

	got, err := studio.Product(ctx, seller, p.ID)
	if err != nil || got.ContentEditable || got.Listing == nil || got.Listing.Status != models.ListingSold {
		t.Fatalf("sold product editable=%v listing=%+v err=%v", got.ContentEditable, got.Listing, err)
	}

	name := "Renamed"
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Name: &name}); err == nil {
		t.Fatal("edited content on a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.UpdateStats(ctx, seller, p.ID, UpdateStatsInput{}); err == nil {
		t.Fatal("edited stats on a sold product")
	} else {
		wantSoldProduct(t, err)
	}

	price := int64(250000)
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &price}); err == nil {
		t.Fatal("changed price on a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.ConfirmPrice(ctx, seller, p.ID); err == nil {
		t.Fatal("confirmed a price on a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.Publish(ctx, seller, p.ID); err == nil {
		t.Fatal("published a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.Relist(ctx, seller, p.ID); err == nil {
		t.Fatal("relisted a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.UpdateProduct(ctx, other, p.ID, UpdateProductInput{Name: &name}); err == nil {
		t.Fatal("another seller edited a sold product")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}

	var n int
	var status, productName string
	if err := pool.QueryRow(ctx, `
		SELECT count(*)::int,
		       (SELECT status FROM listings WHERE product_id = $1 ORDER BY created_at DESC LIMIT 1),
		       (SELECT name FROM products WHERE id = $1)
		FROM listings WHERE product_id = $1`, p.ID).Scan(&n, &status, &productName); err != nil {
		t.Fatal(err)
	}
	if n != 1 || status != models.ListingSold || productName != "Sold App" {
		t.Fatalf("after refusal: listings=%d status=%s name=%q", n, status, productName)
	}

	// A newer draft is the current listing. It must not reopen the product.
	if _, err := pool.Exec(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, sale_reason, price_confirmed_at)
		VALUES ($1, 'draft', 100000, 'Moving on', now())`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.Publish(ctx, seller, p.ID); err == nil {
		t.Fatal("published a draft of a product that already sold")
	} else {
		wantSoldProduct(t, err)
	}
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &price}); err == nil {
		t.Fatal("edited the draft of a sold product")
	} else {
		wantSoldProduct(t, err)
	}
	again, err := studio.Product(ctx, seller, p.ID)
	if err != nil || again.ContentEditable {
		t.Fatalf("draft hid the sale: editable=%v err=%v", again.ContentEditable, err)
	}
	var published int
	var draftPrice int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'published')::int,
		       (SELECT asking_price_cents FROM listings WHERE product_id = $1 AND status = 'draft')
		FROM listings WHERE product_id = $1`, p.ID).Scan(&published, &draftPrice); err != nil {
		t.Fatal(err)
	}
	if published != 0 || draftPrice != 100000 {
		t.Fatalf("published=%d draft price=%d", published, draftPrice)
	}
}

func wantSoldProduct(t *testing.T, err error) {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "CONFLICT" || apiErr.Message != "This product was sold, so it can't be edited or relisted." {
		t.Fatalf("err = %v, want sold-product conflict", err)
	}
}
