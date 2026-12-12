package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

// inReview submits a ready draft to the review queue.
func inReview(t *testing.T, studio *StudioService, seller uuid.UUID, name string) models.StudioProduct {
	t.Helper()
	setSetting(t, studio.pool, "listing_review_mode", `"all"`)
	p := readyDraft(t, studio.pool, seller, name)
	p, err := studio.Publish(context.Background(), seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing.Status != models.ListingPendingReview || !p.ContentEditable {
		t.Fatalf("status=%s contentEditable=%v", p.Listing.Status, p.ContentEditable)
	}
	return p
}

// A listing in review takes copy edits on the same row; its price and terms are
// what the reviewer decides on, so they need it back as a draft first.
func TestEditListingInReview(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	p := inReview(t, studio, seller, "Reviewedit")
	listingID, price := p.Listing.ID, p.Listing.AskingPriceCents

	reason, inclusions, yes := "New reason.", []string{"Source code", "Domain"}, true
	p, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{SaleReason: &reason, Inclusions: &inclusions, UseLOI: &yes, SocialAutopostOptOut: &yes})
	if err != nil {
		t.Fatalf("copy edit in review: %v", err)
	}
	if l := p.Listing; l.ID != listingID || l.Status != models.ListingPendingReview || l.SaleReason != reason ||
		len(l.Inclusions) != 2 || !l.UseLOI || !l.SocialAutopostOptOut {
		t.Fatalf("after the copy edit: %+v", l)
	}

	empty, newPrice, reserve, days, auction, eur := "", price+100_000, price+200_000, 7, models.ListingTypeAuction, "EUR"
	support, months := 10, 6
	building := models.StageBuilding
	for name, try := range map[string]func() error{
		"price": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &newPrice})
			return err
		},
		"format": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ListingType: &auction})
			return err
		},
		"reserve": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{ReservePriceCents: &reserve})
			return err
		},
		"days": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AuctionDays: &days})
			return err
		},
		"currency": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{Currency: &eur})
			return err
		},
		"terms": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{SupportDays: &support, NonCompeteMonths: &months, Signing: esigned("Seller")})
			return err
		},
		"identity": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{RequireVerifiedIdentity: &yes})
			return err
		},
		"funds": func() error {
			_, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{RequireProofOfFunds: &yes})
			return err
		},
		"confirm": func() error { _, err := studio.ConfirmPrice(ctx, seller, p.ID); return err },
	} {
		var ae *apierr.Error
		if err := try(); !errors.As(err, &ae) || ae.Code != "CONFLICT" || !strings.Contains(ae.Message, "Withdraw it from review") {
			t.Errorf("%s in review: %v", name, err)
		}
	}
	// Nothing readiness required can be emptied behind the reviewer's back.
	_, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{SaleReason: &empty})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &empty})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Stage: &building})
	wantCode(t, err, "CONFLICT")
	_, err = studio.Publish(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")

	// Withdrawn from review it is the same listing as a draft, and everything can change.
	stranger := newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, stranger)
	_, err = studio.WithdrawFromReview(ctx, stranger, p.ID)
	wantCode(t, err, "NOT_FOUND")
	if p, err = studio.WithdrawFromReview(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	if p.Listing.ID != listingID || p.Listing.Status != models.ListingDraft || p.Listing.SaleReason != reason {
		t.Fatalf("after withdrawing: %+v", p.Listing)
	}
	_, err = studio.WithdrawFromReview(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	if p, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &newPrice}); err != nil || p.Listing.AskingPriceCents != newPrice {
		t.Fatalf("price on the draft: %v", err)
	}
	if _, err = studio.ConfirmPrice(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingPendingReview {
		t.Fatalf("resubmit: %v", err)
	}
}

// A reviewer approves the version they read, not one that replaced it meanwhile.
func TestApproveRefusesAChangedListing(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, admin := NewStudioService(pool), NewAdminService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	adminID := newStaff(t, pool, models.RoleAdmin)
	p := inReview(t, studio, seller, "Reviewrace")
	listingID := p.Listing.ID

	read := func() models.AdminListingDetail {
		d, err := admin.ListingDetail(ctx, adminID, listingID)
		if err != nil || d.SubmittedAt == nil {
			t.Fatalf("detail: %v %v", err, d.SubmittedAt)
		}
		return d
	}
	seen := read()
	desc := "Something the reviewer never saw."
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &desc}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, admin.ApproveReviewedListing(ctx, adminID, listingID, seen.SubmittedAt), "CONFLICT")

	// Withdrawing, changing the price and resubmitting is a new version too.
	seen = read()
	if _, err := studio.WithdrawFromReview(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, admin.ApproveReviewedListing(ctx, adminID, listingID, seen.SubmittedAt), "CONFLICT")
	if _, err := studio.Publish(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, admin.ApproveReviewedListing(ctx, adminID, listingID, seen.SubmittedAt), "CONFLICT")

	if err := admin.ApproveReviewedListing(ctx, adminID, listingID, read().SubmittedAt); err != nil {
		t.Fatal(err)
	}
	got, err := studio.Product(ctx, seller, p.ID)
	if err != nil || got.Listing.Status != models.ListingPublished {
		t.Fatalf("after approving the current version: %v %s", err, got.Listing.Status)
	}
}
