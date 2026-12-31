package service

import (
	"context"
	"testing"
)

// A free product, or one sold once, is listed as what it is rather than as a subscription.
func TestProductsWithoutRecurringBilling(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	studio := NewStudioService(pool)

	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{Name: "Free app", Category: "productivity", BillingModel: "none", Stage: "pre_revenue"})
	if err != nil {
		t.Fatal(err)
	}
	if p.BillingModel != "none" {
		t.Fatalf("billing model = %q, want none", p.BillingModel)
	}
	once := "one_time"
	p, err = studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{BillingModel: &once})
	if err != nil {
		t.Fatal(err)
	}
	if p.BillingModel != "one_time" {
		t.Fatalf("billing model = %q, want one_time", p.BillingModel)
	}
}
