package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/content"
	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// soldFixture is a published listing bought by a buyer. The deal is still open.
type soldFixture struct {
	pool          *pgxpool.Pool
	seller, buyer uuid.UUID
	productID     uuid.UUID
	dealID        uuid.UUID
	sold          *SoldService
	deals         *DealService
}

func openSoldDeal(t *testing.T, name string) soldFixture {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	f := soldFixture{pool: pool, deals: NewDealService(pool)}
	f.sold = NewSoldService(pool, f.deals)
	f.seller, f.buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, f.seller, f.buyer)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, f.buyer) // offers of $10,000+ need it
	p, err := NewStudioService(pool).Publish(ctx, f.seller, readyDraft(t, pool, f.seller, name).ID)
	if err != nil {
		t.Fatal(err)
	}
	f.productID = p.ID
	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, f.buyer, p.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if f.dealID, err = offers.Accept(ctx, f.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	return f
}

// complete marks the deal completed with an MRR snapshot, as markReleased does.
func (f soldFixture) complete(t *testing.T, mrrCents int64) {
	t.Helper()
	ctx := context.Background()
	exec(t, f.pool, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, f.dealID)
	exec(t, f.pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, source)
		VALUES ($1, date_trunc('month', now())::date, $2, 'self_reported')
		ON CONFLICT (product_id, period, source) DO UPDATE SET mrr_cents = EXCLUDED.mrr_cents`, f.productID, mrrCents)
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := repos.SnapshotSaleMRR(ctx, tx, f.dealID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func apiStatus(err error) int {
	var ae *apierr.Error
	if errors.As(err, &ae) {
		return ae.Status
	}
	return 0
}

func TestSaleVisibilityRules(t *testing.T) {
	f := openSoldDeal(t, "Soldvis")
	ctx := context.Background()

	// Before completion the seller can't choose yet.
	if _, err := f.sold.SetSaleVisibility(ctx, f.seller, f.dealID, models.SaleFull); apiStatus(err) != 409 {
		t.Fatalf("visibility before completion: want 409, got %v", err)
	}
	f.complete(t, 100_000) // $1k MRR: a $40k sale is 3.33x annual revenue

	// Only the seller decides, and non-parties learn nothing.
	if _, err := f.sold.SetSaleVisibility(ctx, f.buyer, f.dealID, models.SaleFull); apiStatus(err) != 403 {
		t.Fatalf("buyer choosing: want 403, got %v", err)
	}
	stranger := newUser(t, f.pool, "Stranger")
	cleanupUsers(t, f.pool, stranger)
	if _, err := f.sold.SetSaleVisibility(ctx, stranger, f.dealID, models.SaleFull); apiStatus(err) != 404 {
		t.Fatalf("stranger choosing: want 404, got %v", err)
	}

	// Anonymous is the default and is not yet answered.
	d, err := f.deals.Get(ctx, f.seller, f.dealID)
	if err != nil {
		t.Fatal(err)
	}
	if d.SaleVisibility != models.SaleAnonymous || d.SaleVisibilityAnswered {
		t.Fatalf("default: got %q answered=%v", d.SaleVisibility, d.SaleVisibilityAnswered)
	}

	// Full shows the name and price on /sold.
	if _, err := f.sold.SetSaleVisibility(ctx, f.seller, f.dealID, models.SaleFull); err != nil {
		t.Fatal(err)
	}
	sale, err := f.sold.Sale(ctx, f.dealID)
	if err != nil {
		t.Fatal(err)
	}
	if sale.Name == nil || sale.PriceCents == nil || *sale.PriceCents != 4_000_000 {
		t.Fatalf("full sale should show name and price: %+v", sale)
	}
	if sale.MultipleX100 == nil || *sale.MultipleX100 != 333 {
		t.Fatalf("multiple: got %v, want 333", sale.MultipleX100)
	}

	// Hidden leaves the public record entirely.
	if _, err := f.sold.SetSaleVisibility(ctx, f.seller, f.dealID, models.SaleHidden); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sold.Sale(ctx, f.dealID); apiStatus(err) != 404 {
		t.Fatalf("hidden sale should be not found, got %v", err)
	}
	all, err := f.sold.Sales(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		if s.ID == f.dealID {
			t.Fatal("hidden sale appeared in /sold")
		}
	}
}

func TestSaleIdentityUnderNDAIsAnonymousOnly(t *testing.T) {
	f := openSoldDeal(t, "Soldnda")
	ctx := context.Background()
	f.complete(t, 500_000)
	exec(t, f.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}' WHERE id = $1`, f.productID)

	if _, err := f.sold.SetSaleVisibility(ctx, f.seller, f.dealID, models.SaleFull); apiStatus(err) != 409 {
		t.Fatalf("full under identity NDA: want 409, got %v", err)
	}
	// Even a sale marked full earlier never shows the name once the NDA hides it.
	exec(t, f.pool, `UPDATE deals SET sale_visibility = 'full' WHERE id = $1`, f.dealID)
	sale, err := f.sold.Sale(ctx, f.dealID)
	if err != nil {
		t.Fatal(err)
	}
	if sale.Name != nil || sale.Visibility != models.SaleAnonymous {
		t.Fatalf("NDA-hidden identity leaked: %+v", sale)
	}
}

func TestCaseStudyNeedsBothConsentsAndSurvivesNoWithdrawal(t *testing.T) {
	f := openSoldDeal(t, "Soldstory")
	ctx := context.Background()
	f.complete(t, 100_000)
	admin := newUser(t, f.pool, "Admin")
	cleanupUsers(t, f.pool, admin)
	in := CaseStudyInput{DealID: f.dealID, Headline: "A clean handover", Summary: "Done in 9 days.",
		Quotes: []models.CaseStudyQuote{{Text: "Smooth.", Author: "Seller", Role: "Founder"}}}

	if _, err := f.sold.CreateCaseStudy(ctx, admin, in); apiStatus(err) != 409 {
		t.Fatalf("no consent: want 409, got %v", err)
	}
	if _, err := f.sold.SetCaseStudyConsent(ctx, f.seller, f.dealID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sold.CreateCaseStudy(ctx, admin, in); apiStatus(err) != 409 {
		t.Fatalf("one consent: want 409, got %v", err)
	}
	d, err := f.sold.SetCaseStudyConsent(ctx, f.buyer, f.dealID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !d.CaseStudyConsent.Mine || !d.CaseStudyConsent.Theirs {
		t.Fatalf("buyer view of consent: %+v", d.CaseStudyConsent)
	}

	cs, err := f.sold.CreateCaseStudy(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Timeline) == 0 {
		t.Fatal("timeline should be copied from the deal's events")
	}
	if _, err := f.sold.SetCaseStudyPublished(ctx, admin, cs.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sold.CaseStudy(ctx, cs.ID); err != nil {
		t.Fatalf("published story should be public: %v", err)
	}

	// Withdrawing consent takes the published story off the public site at once.
	if _, err := f.sold.SetCaseStudyConsent(ctx, f.buyer, f.dealID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sold.CaseStudy(ctx, cs.ID); apiStatus(err) != 404 {
		t.Fatalf("withdrawn consent should hide the story, got %v", err)
	}
}

// emptyCategory returns a category with no public sales, so the test's sample
// is exactly what it inserts, whatever the shared database holds.
func emptyCategory(t *testing.T, sold *SoldService) string {
	t.Helper()
	stats, err := sold.Aggregates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range stats {
		if st.SampleSize == 0 {
			return st.Category
		}
	}
	t.Skip("every category already has public sales")
	return ""
}

func TestSoldAggregatesNeedFiveSalesAndFeedValuation(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	acc, _ := newTestAccount(t)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	sold := NewSoldService(pool, NewDealService(pool))
	category := emptyCategory(t, sold)

	var dealIDs []uuid.UUID
	for i := 0; i < 5; i++ {
		dealID, cleanup := insertTestDeal(t, acc, seller, buyer, 3_000_000, 500)
		t.Cleanup(cleanup)
		dealIDs = append(dealIDs, dealID)
		// Each sale: $30k price on $1k MRR, a 2.50x multiple, in the test category.
		exec(t, pool, `UPDATE products p SET category = $2 FROM listings l, deals d
			WHERE d.id = $1 AND l.id = d.listing_id AND p.id = l.product_id`, dealID, category)
		exec(t, pool, `UPDATE deals SET sale_mrr_cents = 100000, sale_visibility = 'anonymous' WHERE id = $1`, dealID)
	}

	stats, err := sold.Aggregates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := statsFor(stats, category)
	if got.SampleSize != 5 || got.MedianMultipleX100 == nil || *got.MedianMultipleX100 != 250 {
		t.Fatalf("aggregates for %s: %+v", category, got)
	}
	if m, ok, err := soldMarketMultiple(ctx, pool, category); err != nil || !ok || m != 2.5 {
		t.Fatalf("market multiple: %v %v %v", m, ok, err)
	}
	// Valuation uses the market median for the category, unless the platform
	// owner set a base multiple for that category in platform_settings.
	var old []byte
	_ = pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'valuation_model'`).Scan(&old)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE platform_settings SET value = $1::jsonb WHERE key = 'valuation_model'`, string(old))
	})
	exec(t, pool, `UPDATE platform_settings SET value = '{}' WHERE key = 'valuation_model'`)
	if got := NewValuationService(pool, nil, "").coefficientsFor(ctx, category).CategoryBase[category]; got != 2.5 {
		t.Fatalf("valuation should use the market median, got %v", got)
	}
	// The model only accepts its own category keys, so the override uses one of them.
	override, _ := json.Marshal(map[string]any{"categoryBase": map[string]float64{"developer_tools": 6}})
	exec(t, pool, `UPDATE platform_settings SET value = $1::jsonb WHERE key = 'valuation_model'`, string(override))
	if got := NewValuationService(pool, nil, "").coefficientsFor(ctx, "developer_tools").CategoryBase["developer_tools"]; got != 6 {
		t.Fatalf("an admin override should win over the market median, got %v", got)
	}

	// With four public sales the medians are withheld and valuation is unchanged.
	exec(t, pool, `UPDATE deals SET sale_visibility = 'hidden' WHERE id = $1`, dealIDs[0])
	stats, err = sold.Aggregates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got = statsFor(stats, category)
	if got.SampleSize != 4 || got.MedianMultipleX100 != nil || got.MedianDaysToSell != nil {
		t.Fatalf("four sales should withhold medians: %+v", got)
	}
	if _, ok, _ := soldMarketMultiple(ctx, pool, category); ok {
		t.Fatal("four sales must not feed valuation")
	}
}

func statsFor(stats []models.SoldCategoryStats, category string) models.SoldCategoryStats {
	for _, st := range stats {
		if st.Category == category {
			return st
		}
	}
	return models.SoldCategoryStats{}
}

// The sold and guide pages get their own meta tags; a hidden sale is noindex.
func TestSoldAndGuidePagesRenderMeta(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	shipped, err := guides.Load(content.Guides, "guides")
	if err != nil {
		t.Fatal(err)
	}
	deals := NewDealService(pool)
	seo := NewSEOService(pool, NewListingService(pool), NewProfileService(pool, nil, ProfileOptions{AvatarDir: t.TempDir()}),
		NewCategoryService(pool), NewSoldService(pool, deals), NewGuideService(shipped),
		SEOOptions{Origin: "https://productexit.test", MediaDir: t.TempDir()})
	seo.fetchHook = func(context.Context) (string, error) { return testShell, nil }

	page, err := seo.Render(ctx, "/guides/how-to-value-a-saas")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<title>How to value a SaaS business · Product Exit</title>",
		`<link rel="canonical" href="https://productexit.test/guides/how-to-value-a-saas" />`,
		`"@type":"Article"`,
	} {
		if page.Status != http.StatusOK || !strings.Contains(page.HTML, want) {
			t.Fatalf("guide page missing %q (status %d)", want, page.Status)
		}
	}
	if missing, _ := seo.Render(ctx, "/guides/no-such-guide"); missing.Status != http.StatusNotFound || !strings.Contains(missing.HTML, "noindex") {
		t.Fatalf("unknown guide should be a noindex 404, got %d", missing.Status)
	}
	if index, _ := seo.Render(ctx, "/sold"); index.Status != http.StatusOK || !strings.Contains(index.HTML, "Recently sold software and SaaS businesses") {
		t.Fatalf("sold index: %d", index.Status)
	}

	f := openSoldDeal(t, "Seometa")
	f.complete(t, 100_000)
	anon, err := seo.Render(ctx, "/sold/"+f.dealID.String())
	if err != nil {
		t.Fatal(err)
	}
	if anon.Status != http.StatusOK || strings.Contains(anon.HTML, "noindex") || strings.Contains(anon.HTML, "Seometa") {
		t.Fatalf("anonymous sale should be indexable and not name the business: %d", anon.Status)
	}
	if _, err := f.sold.SetSaleVisibility(ctx, f.seller, f.dealID, models.SaleHidden); err != nil {
		t.Fatal(err)
	}
	hidden, err := seo.Render(ctx, "/sold/"+f.dealID.String())
	if err != nil {
		t.Fatal(err)
	}
	if hidden.Status != http.StatusNotFound || !strings.Contains(hidden.HTML, "noindex") {
		t.Fatalf("hidden sale should be a noindex 404, got %d", hidden.Status)
	}
}
