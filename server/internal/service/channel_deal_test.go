package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// typedListing is a published listing of assetType. A channel gets its details.
func typedListing(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID, assetType string, brandAccount bool) (listingID, productID uuid.UUID) {
	t.Helper()
	listingID = publishedListing(t, pool, seller, models.ListingPublished)
	if err := pool.QueryRow(t.Context(), `UPDATE products SET asset_type = $2
		WHERE id = (SELECT product_id FROM listings WHERE id = $1) RETURNING id`, listingID, assetType).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if assetType == models.AssetSocialChannel {
		exec(t, pool, `INSERT INTO channel_details (product_id, channel_url, niche, subscribers, monthly_views, monetized,
			brand_account, active_strikes, monthly_revenue_cents)
			VALUES ($1, 'https://www.youtube.com/@msgtest', 'History', 50000, 400000, true, $2, 0, 120000)`, productID, brandAccount)
	}
	return listingID, productID
}

func templateFor(t *testing.T, pool *pgxpool.Pool, productID uuid.UUID, assetType string) (items []repos.NewHandoverItem, titles []string) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) (err error) {
		items, err = handoverTemplate(t.Context(), tx, productID, assetType)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		titles = append(titles, it.Title)
		if n := len([]rune(it.Title)); n < 1 || n > 120 {
			t.Errorf("title %q has %d characters", it.Title, n)
		}
		if n := len([]rune(it.Detail)); n > 200 {
			t.Errorf("%s: the detail has %d characters", it.Title, n)
		}
		if len(it.Code) < 1 || len(it.Code) > 4 {
			t.Errorf("%s: code %q", it.Title, it.Code)
		}
	}
	return items, titles
}

func TestHandoverFollowsAssetType(t *testing.T) {
	pool := newTestPool(t)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	common := []string{"Brand assets & docs", "Credentials & secrets", "Customer list & email audience"}
	repo := []string{"GitHub repository"}
	for assetType, want := range map[string][]string{
		models.AssetWebApp:           slices.Concat(repo, common),
		models.AssetAPI:              slices.Concat(repo, common),
		models.AssetOther:            slices.Concat(repo, common),
		models.AssetMobileApp:        slices.Concat(repo, []string{"App Store and Google Play app transfer"}, common),
		models.AssetBrowserExtension: slices.Concat(repo, []string{"Extension store listing transfer"}, common),
		models.AssetCompany:          common,
	} {
		_, product := typedListing(t, pool, seller, assetType, false)
		if _, got := templateFor(t, pool, product, assetType); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", assetType, got, want)
		}
		if assetType == models.AssetCompany {
			exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, 'github', 'acme/app')`, product)
			items, got := templateFor(t, pool, product, assetType)
			if !slices.Equal(got, slices.Concat(repo, common)) || !strings.HasPrefix(items[0].Detail, "acme/app transferred") {
				t.Errorf("company with a repository: %+v", items)
			}
		}
	}

	channel := []string{"Buyer added to the Brand Account", "Primary ownership transferred to the buyer", "Seller and other managers removed",
		"Buyer's own AdSense linked", "Channel content files", "Linked accounts and email"}
	_, ready := typedListing(t, pool, seller, models.AssetSocialChannel, true)
	// What the seller inventoried doesn't add software items.
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, 'github', 'acme/scripts')`, ready)
	items, got := templateFor(t, pool, ready, models.AssetSocialChannel)
	if !slices.Equal(got, channel) || !strings.Contains(items[1].Detail, "wait 7 days") {
		t.Errorf("channel items = %+v", items)
	}
	_, personal := typedListing(t, pool, seller, models.AssetSocialChannel, false)
	if _, got := templateFor(t, pool, personal, models.AssetSocialChannel); !slices.Equal(got, append([]string{"Channel moved to a Brand Account"}, channel...)) {
		t.Errorf("channel without a Brand Account = %q", got)
	}
}

func TestInspectionDaysFor(t *testing.T) {
	for _, c := range []struct {
		assetType string
		min, want int
	}{
		{models.AssetWebApp, 7, 7}, {models.AssetCompany, 20, 20}, {"", 7, 7},
		{models.AssetSocialChannel, 7, 14}, {models.AssetSocialChannel, 20, 20},
	} {
		if got := inspectionDaysFor(c.assetType, c.min); got != c.want {
			t.Errorf("%q with a minimum of %d = %d, want %d", c.assetType, c.min, got, c.want)
		}
	}
}

// A channel sale from its page to the signed agreements' text.
func TestChannelDeal(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	offers, deals, structures := NewOfferService(pool), NewDealService(pool), NewDealStructuresService(pool, nil)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing, product := typedListing(t, pool, seller, models.AssetSocialChannel, true)

	page, err := NewListingService(pool).Detail(ctx, listing, nil)
	if err != nil || page.InspectionDays != 14 {
		t.Fatalf("the page says %d days: %v", page.InspectionDays, err)
	}

	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 400_000})
	if err != nil {
		t.Fatal(err)
	}
	short, long := 10, 21
	_, err = offers.Counter(ctx, seller, ref.ID, CounterInput{AmountCents: 450_000, InspectionDays: &short})
	wantCode(t, err, "VALIDATION_FAILED")
	if !strings.Contains(err.Error(), "7 days") {
		t.Errorf("the refusal doesn't say why: %v", err)
	}
	counter, err := offers.Counter(ctx, seller, ref.ID, CounterInput{AmountCents: 450_000, InspectionDays: &long})
	if err != nil {
		t.Fatal(err)
	}
	if err := offers.Decline(ctx, buyer, counter.ID); err != nil {
		t.Fatal(err)
	}

	// The letter of intent and the agreements written from it both know it is a channel.
	exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listing)
	if ref, err = offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 400_000}); err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	room, err := deals.Get(ctx, buyer, dealID)
	if err != nil || room.InspectionDays != 14 || len(room.Items) != 6 {
		t.Fatalf("deal = %d days, %d items: %v", room.InspectionDays, len(room.Items), err)
	}
	if room.LOI == nil || !strings.Contains(room.LOI.Text, "a YouTube channel") {
		t.Errorf("letter = %+v", room.LOI)
	}
	purchase := func() string {
		t.Helper()
		var body string
		if err := pool.QueryRow(ctx, `SELECT body FROM deal_agreements WHERE deal_id = $1 AND kind = 'asset_purchase'`, dealID).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	opened := purchase()
	if !strings.Contains(opened, "Channel terms\n") || !strings.Contains(opened, "Primary ownership transferred to the buyer") {
		t.Errorf("purchase agreement:\n%s", opened)
	}
	// Repairing and reissuing give the same text again.
	exec(t, pool, `UPDATE deal_agreements SET body = '' WHERE deal_id = $1 AND kind = 'asset_purchase'`, dealID)
	if _, err := deals.Get(ctx, seller, dealID); err != nil {
		t.Fatal(err)
	}
	if purchase() != opened {
		t.Error("the repair wrote a different agreement")
	}
	exec(t, pool, `UPDATE deal_agreements SET body = 'old wording' WHERE deal_id = $1 AND kind = 'asset_purchase'`, dealID)
	if _, err := deals.ReissueAgreements(ctx, seller, &dealID); err != nil {
		t.Fatal(err)
	}
	if purchase() != opened {
		t.Error("the reissue wrote a different agreement")
	}

	share := 1000
	err = structures.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &share, Months: 6, IntervalMonths: 3})
	wantCode(t, err, "CONFLICT")

	// A channel is never a share sale.
	other, draft := typedListing(t, pool, seller, models.AssetSocialChannel, true)
	exec(t, pool, `UPDATE listings SET status = 'draft' WHERE id = $1`, other)
	wantCode(t, structures.SetSaleTypes(ctx, seller, draft, []string{"asset", "share"}), "CONFLICT")
	if err := structures.SetSaleTypes(ctx, seller, draft, []string{"asset"}); err != nil {
		t.Fatal(err)
	}

	// The seller's revenue exports go with the account even though the product stays.
	exec(t, pool, `WITH r AS (INSERT INTO channel_revenue_reviews (product_id, channel_url, monthly_revenue_cents, period_from, period_to)
			VALUES ($1, 'https://www.youtube.com/@msgtest', 120000, '2026-01-01', '2026-06-30') RETURNING id)
		INSERT INTO channel_revenue_files (review_id, file_name, content_type, size_bytes, body) SELECT id, 'a.csv', 'text/csv', 1, 'a' FROM r`, product)
	files := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM channel_revenue_files f JOIN channel_revenue_reviews r ON r.id = f.review_id
			WHERE r.product_id = $1`, product).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := repos.ClearPersonalRecords(ctx, pool, buyer); err != nil || files() != 1 {
		t.Fatalf("another account's deletion removed the exports: %v", err)
	}
	if err := repos.ClearPersonalRecords(ctx, pool, seller); err != nil || files() != 0 {
		t.Fatalf("exports left = %d: %v", files(), err)
	}
}

// Nobody chooses a sale type in an auction: a listing that takes only shares
// opens as a share sale, on a letter of intent, however the bid is accepted.
func TestShareOnlyAuctionOpensShareSale(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, bidder := newUser(t, pool, "Seller"), newUser(t, pool, "Bidder")
	cleanupUsers(t, pool, seller, bidder)

	auction := func(reserve int64, types string) models.StudioProduct {
		t.Helper()
		p := publishAuction(t, pool, seller, 100_000, reserve)
		exec(t, pool, `UPDATE products SET asset_type = 'company' WHERE id = $1`, p.ID)
		exec(t, pool, `DELETE FROM product_sources WHERE product_id = $1 AND kind = 'domain'`, p.ID) // the next auction uses the same one
		exec(t, pool, `UPDATE listings SET sale_types_accepted = $2::text[] WHERE id = $1`, p.Listing.ID, types)
		if err := NewAuctionService(pool, slog.New(slog.DiscardHandler)).PlaceBid(ctx, bidder, p.Listing.ID, 200_000); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `UPDATE listings SET ends_at = $2 WHERE id = $1`, p.Listing.ID, time.Now().Add(-time.Second))
		if n := closeOwnAuction(t, pool, p.Listing.ID); n != 1 {
			t.Fatalf("closed %d auctions", n)
		}
		return p
	}
	check := func(name string, p models.StudioProduct, saleType, status string) {
		t.Helper()
		var dealID uuid.UUID
		if err := pool.QueryRow(context.Background(), `SELECT id FROM deals WHERE listing_id = $1`, p.Listing.ID).Scan(&dealID); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d, err := NewDealService(pool).Get(ctx, bidder, dealID)
		if err != nil || d.SaleType != saleType || d.Status != status {
			t.Fatalf("%s: %s %s, want %s %s: %v", name, d.SaleType, d.Status, saleType, status, err)
		}
		hasShares := slices.ContainsFunc(d.Items, func(it models.HandoverItem) bool { return it.Kind == "share_transfer" })
		if hasShares != (saleType == models.SaleShare) {
			t.Errorf("%s: items = %+v", name, d.Items)
		}
	}

	check("reserve met", auction(150_000, "{share}"), models.SaleShare, models.DealLOI)
	check("both types", auction(150_000, "{asset,share}"), models.SaleAsset, models.DealAwaitingSignatures)

	// The seller takes the high bid: nothing to sign yet, as for any letter of intent.
	p := auction(900_000, "{share}")
	if _, err := NewStudioService(pool).AcceptHighBid(ctx, seller, p.ID, Signing{}); err != nil {
		t.Fatal(err)
	}
	check("high bid", p, models.SaleShare, models.DealLOI)

	p = auction(900_000, "{share}")
	offers := NewOfferService(pool)
	ref, err := offers.CounterHighBid(ctx, seller, p.ID, CounterInput{AmountCents: 300_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offers.Accept(ctx, bidder, ref.ID, AcceptOfferInput{}); err != nil {
		t.Fatal(err)
	}
	check("countered high bid", p, models.SaleShare, models.DealLOI)
}
