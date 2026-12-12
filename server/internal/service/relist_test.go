package service

import (
	"context"
	"reflect"
	"testing"
)

// Relisting keeps every choice the seller made on the auction.
func TestRelistKeepsSellerSettings(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	p := publishAuction(t, pool, seller, 100_000, 500_000)
	studio := NewStudioService(pool)
	inclusions := []string{"Source code", "Domain"}
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{Inclusions: &inclusions}); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET currency = 'EUR', social_autopost_opt_out = true, early_access_opt_out = true, use_loi = true,
		require_verified_identity = true, require_proof_of_funds = true,
		sale_types_accepted = '{asset,share}', ends_at = now() - interval '1 minute' WHERE id = $1`, p.Listing.ID)
	if closeOwnAuction(t, pool, p.Listing.ID) != 1 {
		t.Fatal("the auction didn't close")
	}
	old, err := studio.Product(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := studio.Relist(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	was, now := old.Listing, got.Listing
	if now.ID == was.ID || now.Status != "draft" {
		t.Fatalf("relisted: id=%s status=%s", now.ID, now.Status)
	}
	for name, pair := range map[string][2]any{
		"currency":              {was.Currency, now.Currency},
		"format":                {was.ListingType, now.ListingType},
		"starting bid":          {was.AskingPriceCents, now.AskingPriceCents},
		"reserve":               {was.ReservePriceCents, now.ReservePriceCents},
		"duration":              {was.AuctionDays, now.AuctionDays},
		"sale reason":           {was.SaleReason, now.SaleReason},
		"inclusions":            {was.Inclusions, now.Inclusions},
		"support":               {was.SupportDays, now.SupportDays},
		"non-compete":           {was.NonCompeteMonths, now.NonCompeteMonths},
		"identity requirement":  {was.RequireVerifiedIdentity, now.RequireVerifiedIdentity},
		"funds requirement":     {was.RequireProofOfFunds, now.RequireProofOfFunds},
		"letter of intent":      {was.UseLOI, now.UseLOI},
		"sale types":            {was.SaleTypesAccepted, now.SaleTypesAccepted},
		"early access opt-out":  {was.EarlyAccessOptOut, now.EarlyAccessOptOut},
		"social posts opt-out":  {was.SocialAutopostOptOut, now.SocialAutopostOptOut},
		"the test set EUR":      {"EUR", now.Currency},
		"the test set LOI":      {true, now.UseLOI},
		"the test opted out":    {true, now.EarlyAccessOptOut && now.SocialAutopostOptOut},
		"the test took shares":  {[]string{"asset", "share"}, now.SaleTypesAccepted},
		"bidding starts afresh": {0, now.BidCount},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s: was %v, relisted as %v", name, pair[0], pair[1])
		}
	}
	// The price is confirmed and the contract signed again for the new listing.
	if now.PriceConfirmedAt != nil || now.HandoverSignedAt != nil || now.EndsAt != nil {
		t.Errorf("state carried over: confirmed=%v signed=%v ends=%v", now.PriceConfirmedAt, now.HandoverSignedAt, now.EndsAt)
	}
}
