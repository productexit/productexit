package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// These tests cover listing types on every public surface: search, wording,
// and that a channel's figures never pass for verified software revenue.

// makeChannel turns a listing's product into a YouTube channel whose revenue
// staff approved. Any metrics and revenue verification the product has stay, so
// the tests prove those never show for a channel.
func makeChannel(t *testing.T, pool *pgxpool.Pool, listing uuid.UUID) {
	t.Helper()
	exec(t, pool, `UPDATE products SET asset_type = 'social_channel', tech_stack = '{}' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, listing)
	exec(t, pool, `INSERT INTO channel_details (product_id, channel_url, niche, subscribers, monthly_views, monetized, brand_account,
			active_strikes, content_notes, monthly_revenue_cents, monthly_profit_cents)
		SELECT product_id, 'https://www.youtube.com/@hushchannel', 'Repair', 48200, 310777, true, true, 0, 'Licensed quietly', 74321, 52123
		FROM listings WHERE id = $1`, listing)
	exec(t, pool, `INSERT INTO channel_revenue_reviews (product_id, status, channel_url, monthly_revenue_cents, period_from, period_to, decided_at)
		SELECT product_id, 'approved', 'https://www.youtube.com/@hushchannel', 74321, '2026-01-01', '2026-06-30', now()
		FROM listings WHERE id = $1`, listing)
}

// channelSecrets never appear on a crawler page, card, post or ad.
var channelSecrets = []string{"hushchannel", "$743", "$521", "743.21", "521.23", "74321", "MRR", "2,140", "erified revenue", "evenue verified", "Post-revenue", "SaaS business in", "saas-business"}

func TestAssetTypeSearchAndSavedSearch(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	w := newWatch(t)
	svc := NewListingService(pool)
	web, name := seoListing(t, pool, "Webby", "published")
	channel, _ := seoListing(t, pool, "Tuber", "published")
	makeChannel(t, pool, channel)
	ids := []uuid.UUID{web, channel}
	found := func(f repos.ListingFilter) []uuid.UUID {
		t.Helper()
		f.IDs = ids
		page, err := svc.Search(ctx, f, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := []uuid.UUID{}
		for _, l := range page.Listings {
			out = append(out, l.ID)
		}
		return out
	}
	if got := found(repos.ListingFilter{AssetTypes: []string{"social_channel"}}); !slices.Equal(got, []uuid.UUID{channel}) {
		t.Errorf("channels: %v", got)
	}
	if got := found(repos.ListingFilter{AssetTypes: []string{"web_app", "social_channel", "web_app"}}); len(got) != 2 {
		t.Errorf("both types: %v", got)
	}
	_, err := svc.Search(ctx, repos.ListingFilter{AssetTypes: []string{"podcast"}}, nil)
	wantCode(t, err, "VALIDATION_FAILED")

	// Filters on SaaS figures never match a channel, even one with stray rows.
	exec(t, pool, `INSERT INTO product_metric_summary (product_id, gross_churn_bps, nrr_bps, growth_bps, margin_bps, annual_profit_cents, verified, computed_at)
		SELECT product_id, 100, 11000, 500, 5000, 999999999, true, now() FROM listings WHERE id = ANY($1)
		ON CONFLICT (product_id) DO UPDATE SET gross_churn_bps = 100`, ids)
	churn := 500
	for label, f := range map[string]repos.ListingFilter{
		"verified revenue": {RevenueVerified: true}, "churn": {MaxChurnBps: &churn}, "billing": {BillingModels: []string{"subscription"}},
	} {
		if got := found(f); !slices.Equal(got, []uuid.UUID{web}) {
			t.Errorf("%s: %v, want only the web app", label, got)
		}
	}
	for _, sort := range []string{repos.SortMRRDesc, repos.SortProfitDesc, repos.SortGrowthDesc} {
		exec(t, pool, `UPDATE product_metrics SET mrr_cents = mrr_cents * 5 WHERE product_id = (SELECT product_id FROM listings WHERE id = $1)`, channel)
		if got := found(repos.ListingFilter{Sort: sort}); !slices.Equal(got, []uuid.UUID{web, channel}) {
			t.Errorf("%s: a channel has no figure and sorts last: %v", sort, got)
		}
	}
	cards, err := repos.ListingSummariesByID(ctx, pool, []uuid.UUID{channel})
	if err != nil || len(cards) != 1 {
		t.Fatal(err, cards)
	}
	if c := cards[0]; c.MRRCents != nil || c.RevenueVerified || c.DomainUnverified || c.Channel == nil {
		t.Errorf("channel card = %+v", c)
	}
	if s := cardSummary(cards[0]); s != "$64,000 · YouTube channel · 48,200 subscribers · 14 months old" {
		t.Errorf("channel summary = %q", s)
	}
	digest := (&NewsletterService{origin: "https://productexit.test"}).digestListing(cards[0])
	if strings.Contains(digest, "verified") || strings.Contains(digest, "$743") || !strings.Contains(digest, "YouTube channel") {
		t.Errorf("digest = %q", digest)
	}

	// A saved search keeps the type, validates it and matches like search.
	buyer := newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, buyer)
	_, err = w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "x", Query: json.RawMessage(`{"assetType":["podcast"]}`)})
	wantCode(t, err, "VALIDATION_FAILED")
	saved, err := w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "Channels", AlertFrequency: "daily", Query: json.RawMessage(`{"assetType":["social_channel"]}`)})
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string][]string
	if err := json.Unmarshal(saved.Query, &stored); err != nil || !slices.Equal(stored["assetType"], []string{"social_channel"}) {
		t.Fatalf("stored query = %s (%v)", saved.Query, err)
	}
	for _, id := range ids {
		if err := matchSavedSearches(ctx, pool, id); err != nil {
			t.Fatal(err)
		}
		var hit bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM saved_search_hits WHERE user_id = $1 AND listing_id = $2)`, buyer, id).Scan(&hit); err != nil {
			t.Fatal(err)
		}
		if hit != (id == channel) {
			t.Errorf("%s: alerted = %v (%s)", id, hit, name)
		}
	}
}

func TestSEOChannelRespectsNDAMask(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, fullName := seoListing(t, pool, "Mysteryco", "published")
	makeChannel(t, pool, id)

	for _, hidden := range [][]string{{}, {models.NDASectionIdentity}, {models.NDASectionTraction}, {models.NDASectionFinancials}, {models.NDASectionDescription}, models.NDASections} {
		mode := models.NDABuiltin
		if len(hidden) == 0 {
			mode = models.NDANone
		}
		exec(t, pool, `UPDATE products SET nda_mode = $2, nda_hidden = $3 WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id, mode, hidden)
		identityHidden := slices.Contains(hidden, models.NDASectionIdentity)
		path := models.ListingPathFor(models.AssetSocialChannel, id, fullName, identityHidden)
		page, err := seo.Render(ctx, path)
		if err != nil || page.Status != 200 {
			t.Fatalf("hidden=%v: %v status=%d %s", hidden, err, page.Status, page.Location)
		}
		for _, never := range append([]string{"SoftwareApplication", "Licensed quietly", "310,777"}, channelSecrets...) {
			if strings.Contains(page.HTML, never) {
				t.Errorf("hidden=%v: %q on the page:\n%s", hidden, never, page.HTML)
			}
		}
		if !strings.Contains(page.HTML, ": Finance YouTube channel for sale · $64,000 · Product Exit</title>") {
			t.Errorf("hidden=%v: title:\n%s", hidden, page.HTML)
		}
		if strings.Contains(page.HTML, "48,200 subscribers") == slices.Contains(hidden, models.NDASectionTraction) {
			t.Errorf("hidden=%v: subscribers show only while traction isn't hidden:\n%s", hidden, page.HTML)
		}
		if identityHidden {
			if strings.Contains(strings.ToLower(page.HTML), "mysteryco") || !strings.Contains(path, "/youtube-channel-") {
				t.Errorf("hidden=%v: name leaked or wrong slug %s", hidden, path)
			}
			// The slug from before the type was in it still redirects here.
			old, _ := seo.Render(ctx, models.ListingPath(id, "", true))
			if old.Status != 301 || !strings.HasSuffix(old.Location, path) {
				t.Errorf("old generic slug: %d %s", old.Status, old.Location)
			}
		}
		if sm, err := seo.Sitemap(ctx, "listings"); err != nil || !strings.Contains(sm, path) {
			t.Errorf("hidden=%v: sitemap lacks %s (%v)", hidden, path, err)
		}
	}
	if _, err := seo.OGImage(ctx, id.String()+".png"); err != nil {
		t.Fatal(err)
	}
}

// channelDetail is a masked view of a channel that also carries, wrongly, a
// connector's MRR and a passed revenue check.
func channelDetail(hidden ...string) models.ListingDetail {
	d := boostDetail()
	subs, revenue := int64(48_200), int64(74_321)
	url := "https://www.youtube.com/@hushchannel"
	d.AssetType, d.Category = models.AssetSocialChannel, models.CategoryMedia
	d.Channel = &models.ListingChannel{Platform: models.ChannelYouTube, ChannelURL: &url, Subscribers: &subs, MonthlyRevenueCents: &revenue}
	if len(hidden) > 0 {
		d.NDASettings = models.NDASettings{Mode: models.NDABuiltin, Hidden: hidden}
	}
	d.NDASettings.MaskDetail(&d)
	d.Path = models.ListingPathFor(d.AssetType, d.ID, "Mysteryco", d.NDASettings.Hides(models.NDASectionIdentity))
	return d
}

func TestChannelCardsPostsAndAdsShowNoRevenue(t *testing.T) {
	for _, hidden := range [][]string{nil, {models.NDASectionIdentity}, {models.NDASectionFinancials}, models.NDASections} {
		d := channelDetail(hidden...)
		identityHidden := slices.Contains(hidden, models.NDASectionIdentity)
		text := socialText(d, "https://productexit.test"+d.Path, xTextLimit)
		creative := newBoostCreative(d, 1)
		raw, err := json.Marshal(creative.Inputs)
		if err != nil {
			t.Fatal(err)
		}
		ad := creative.Copy.Headline + "\n" + creative.Copy.PrimaryText + "\n" + creative.Copy.Description + "\n" + string(raw)
		for _, never := range channelSecrets {
			if strings.Contains(text, never) || strings.Contains(ad, never) {
				t.Errorf("hidden=%v: %q in\n%s\n%s", hidden, never, text, ad)
			}
		}
		if identityHidden != strings.Contains(text, "A YouTube channel in Media") || identityHidden != (creative.Copy.Headline == "A YouTube channel in Media") ||
			identityHidden == strings.Contains(text+ad, "Mysteryco") {
			t.Errorf("hidden=%v: name:\n%s\n%s", hidden, text, ad)
		}
		if creative.Inputs.StageLabel != "YouTube channel" || creative.Inputs.VerifiedRevenue {
			t.Errorf("inputs = %+v", creative.Inputs)
		}
		_, shown := socialFingerprint(d)
		if slices.Contains(shown, repos.SocialShownRevenue) || slices.Contains(shown, models.NDASectionFinancials) ||
			slices.Contains(creative.Shown, models.NDASectionFinancials) {
			t.Errorf("hidden=%v: revenue recorded as shown: %v %v", hidden, shown, creative.Shown)
		}

		// The cards draw the same picture with and without the stray figures.
		clean := d
		clean.Metrics, clean.Verifications = models.ListingMetrics{}, nil
		for name, pair := range map[string][2]models.ListingDetail{"public": {d, clean}, "social": {socialCardDetail(d), socialCardDetail(clean)}} {
			a, err := renderOG(pair[0], nil)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := renderOG(pair[1], nil); err != nil || !slices.Equal(a, b) {
				t.Errorf("hidden=%v: the %s card draws a channel's revenue (%v)", hidden, name, err)
			}
		}
		if _, err := renderAdCreative(creative.Inputs, nil, models.BoostFormatSquare); err != nil {
			t.Error(err)
		}
	}
}

// Real social posts of a channel are built from the anonymous masked view.
func TestSocialChannelRespectsNDAMask(t *testing.T) {
	pool := newTestPool(t)
	h := newSocialHarness(t, pool, []string{})
	id, _ := seoListing(t, pool, "Mysteryco", "published")
	makeChannel(t, pool, id)
	cleanupSocial(t, pool, id)
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = $2 WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id, models.NDASections)
	h.tick(t, id)
	if len(h.fb.texts) != 1 || len(h.x.posts) != 1 {
		t.Fatalf("posts fb=%d x=%d", len(h.fb.texts), len(h.x.posts))
	}
	all := h.fb.texts[0] + h.fb.posts[0].Link + h.x.texts[0]
	for _, never := range append([]string{"mysteryco"}, channelSecrets...) {
		if strings.Contains(all, never) || strings.Contains(all, "Mysteryco") {
			t.Errorf("%q posted:\n%s", never, all)
		}
	}
	if !strings.Contains(all, "A YouTube channel in Finance") || !strings.Contains(all, "/youtube-channel-") {
		t.Errorf("post:\n%s", all)
	}
	c := h.fb.posts[0].Detail.Channel
	if c == nil || c.ChannelURL != nil || c.Subscribers != nil || c.MonthlyViews != nil || c.MonthlyRevenueCents != nil ||
		c.MonthlyProfitCents != nil || c.ContentNotes != nil || c.RevenueReviewedAt != nil {
		t.Errorf("the post's input is not masked: %+v", c)
	}
}

func TestOtherAssetTypesAreNamed(t *testing.T) {
	d := socialDetail()
	d.AssetType = models.AssetMobileApp
	if m := listingPageMeta(d, "https://productexit.test"); m.Title != "Mysteryco: Finance mobile app for sale · $64,000 · Product Exit" || !strings.Contains(m.Description, "MRR $2,140.") {
		t.Errorf("meta = %q %q", m.Title, m.Description)
	}
	d.AssetType = models.AssetWebApp
	web := listingPageMeta(d, "https://productexit.test")
	d.AssetType = ""
	if untyped := listingPageMeta(d, "https://productexit.test"); web.Title != untyped.Title || web.Title != "Mysteryco: Finance software for sale · $64,000 · Product Exit" {
		t.Errorf("a web app's title changed: %q", web.Title)
	}

	n := &NewsletterService{origin: "https://productexit.test"}
	id := uuid.MustParse("3f2a1b4c-0000-4000-8000-000000000001")
	for assetType, want := range map[string]string{
		models.AssetWebApp: "Confidential listing · Finance\n$100\nhttps://productexit.test/listings/saas-business-3f2a1b4c?src=email",
		models.AssetAPI:    "Confidential API · Finance\n$100\nhttps://productexit.test/listings/api-3f2a1b4c?src=email",
	} {
		if got := n.digestListing(models.ListingSummary{ID: id, AssetType: assetType, Category: "finance", NDARequired: true, AskingPriceCents: 10_000, Currency: "USD"}); got != want {
			t.Errorf("%s digest = %q", assetType, got)
		}
	}
	for assetType, want := range map[string]string{models.AssetWebApp: "Finance business · ", models.AssetSocialChannel: "Finance YouTube channel · "} {
		if got := n.digestSale(models.SoldSale{ID: id, AssetType: assetType, CategoryLabel: "Finance", PriceBand: "x"}); !strings.HasPrefix(got, want) {
			t.Errorf("%s digest sale = %q", assetType, got)
		}
	}
}

func TestChannelMatching(t *testing.T) {
	price, low := int64(1_000_000), int64(500_000)
	channel := repos.MatchSubject{Currency: "USD", PriceCents: price, Channel: true}
	if !profileFits(repos.ProfileCriteria{BudgetMax: &price, MinMRR: &low}, channel, fx.Rates{}) {
		t.Error("an MRR range must not exclude a channel")
	}
	if profileFits(repos.ProfileCriteria{BudgetMax: &low}, channel, fx.Rates{}) {
		t.Error("the budget still applies")
	}

	pool := newTestPool(t)
	ctx := context.Background()
	id, _ := seoListing(t, pool, "Tuber", "published")
	makeChannel(t, pool, id)
	profile := func(name, columns, values string) uuid.UUID {
		u := newUser(t, pool, name)
		cleanupUsers(t, pool, u)
		exec(t, pool, `INSERT INTO buyer_profiles (user_id, buyer_type, `+columns+`) VALUES ($1, 'individual', `+values+`)`, u)
		return u
	}
	want := map[uuid.UUID]bool{
		profile("Category and model", "categories, business_models, min_mrr_cents", "'{finance}', '{seat_based}', 99999999"): true,
		profile("Budget", "budget_max_cents", "9000000"):                                                                     true,
		profile("Other category", "categories", "'{legal}'"):                                                                 false,
		profile("Model only", "business_models", "'{subscription}'"):                                                         false,
		profile("MRR only", "min_mrr_cents", "1"):                                                                            false,
	}
	if err := computeBuyerMatches(ctx, pool, id); err != nil {
		t.Fatal(err)
	}
	for u, matched := range want {
		var got bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listing_buyer_matches WHERE listing_id = $1 AND buyer_id = $2)`, id, u).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != matched {
			t.Errorf("buyer %s matched = %v, want %v", u, got, matched)
		}
	}
}

func TestChannelRiskFlags(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	flags := func(channel bool) []string {
		id, _ := seoListing(t, pool, "Flagged", "published")
		// Priced far above its MRR, with an unverified website.
		exec(t, pool, `UPDATE listings SET asking_price_cents = 900000000000 WHERE id = $1`, id)
		exec(t, pool, `UPDATE products SET website_url = 'https://example.com' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)
		if channel {
			makeChannel(t, pool, id)
		}
		if err := flagRiskyListing(ctx, pool, id); err != nil {
			t.Fatal(err)
		}
		rows, err := pool.Query(ctx, `SELECT reason FROM listing_flags WHERE listing_id = $1 AND reason <> 'new_seller' ORDER BY reason`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				t.Fatal(err)
			}
			out = append(out, r)
		}
		return out
	}
	if got := flags(false); !slices.Equal(got, []string{"domain_unverified", "price_high"}) {
		t.Errorf("software flags = %v", got)
	}
	if got := flags(true); len(got) != 0 {
		t.Errorf("channel flags = %v", got)
	}
}

func TestChannelBenchmarkAndTips(t *testing.T) {
	s := newAnalytics(t)
	pool, ctx := s.pool, context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	listing := func(channel bool) uuid.UUID {
		l := publishedListing(t, pool, seller, "published")
		exec(t, pool, `UPDATE products SET category = 'insurance' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, l)
		if channel {
			makeChannel(t, pool, l)
		}
		return l
	}
	mine := listing(true)
	for range 10 {
		listing(false)
	}
	a, err := s.Analytics(ctx, seller, productOf(t, s, mine), 7)
	if err != nil || a.Benchmark != nil {
		t.Fatalf("ten software listings are no benchmark for a channel: %v %+v", err, a.Benchmark)
	}
	for _, tip := range a.Tips {
		if tip.Key == "no_verified_revenue" || tip.Key == "price_above_valuation" {
			t.Errorf("tip %s makes no sense for a channel", tip.Key)
		}
	}
	for range 10 {
		listing(true)
	}
	if a, err = s.Analytics(ctx, seller, productOf(t, s, mine), 7); err != nil || a.Benchmark == nil || a.Benchmark.Comparable != 10 {
		t.Fatalf("ten channels: %v %+v", err, a.Benchmark)
	}
}

func TestChannelSalesStayOutOfSoftwareFigures(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	acc, _ := newTestAccount(t)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	sold := NewSoldService(pool, NewDealService(pool))
	category := emptyCategory(t, sold)
	var deal uuid.UUID
	for range 5 {
		id, cleanup := insertTestDeal(t, acc, seller, buyer, 3_000_000, 500)
		t.Cleanup(cleanup)
		deal = id
		exec(t, pool, `UPDATE products p SET category = $2, asset_type = 'social_channel' FROM listings l, deals d
			WHERE d.id = $1 AND l.id = d.listing_id AND p.id = l.product_id`, id, category)
		exec(t, pool, `UPDATE deals SET sale_mrr_cents = 100000, sale_visibility = 'anonymous' WHERE id = $1`, id)
	}
	stats, err := sold.Aggregates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := statsFor(stats, category); got.SampleSize != 0 || got.MedianMultipleX100 != nil || got.MedianDaysToSell != nil {
		t.Errorf("channel sales counted: %+v", got)
	}
	if _, ok, err := soldMarketMultiple(ctx, pool, category); err != nil || ok {
		t.Errorf("channel sales feed the valuation: %v %v", ok, err)
	}
	if comps, err := repos.ComparableSales(ctx, pool, category, "USD", 0, 1<<40, 10); err != nil || len(comps) != 0 {
		t.Errorf("comparables: %v %+v", err, comps)
	}
	// They are still on the public list, described as what they are.
	list, err := sold.Sales(ctx, category)
	if err != nil || len(list) != 5 {
		t.Fatalf("sales: %v %d", err, len(list))
	}
	if s := list[0]; s.BusinessModel != "YouTube channel" || s.MRRBand != models.MRRBandNotShown || s.MultipleX100 != nil {
		t.Errorf("sale = %+v", s)
	}
	page, err := newSEO(t, pool).Render(ctx, "/sold/"+deal.String())
	if err != nil || !strings.Contains(page.HTML, " YouTube channel sold · ") {
		t.Errorf("sale page: %v\n%s", err, page.HTML)
	}
	// A profile names a hidden one the same way.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}' WHERE id IN (
		SELECT l.product_id FROM listings l JOIN deals d ON d.listing_id = l.id WHERE d.seller_id = $1)`, seller)
	p, err := NewProfileService(pool, nil, ProfileOptions{AvatarDir: t.TempDir()}).Public(ctx, seller)
	if err != nil || len(p.Track.RecentDeals) == 0 || p.Track.RecentDeals[0].ListingName != "a YouTube channel in "+models.CategoryLabel(category) {
		t.Errorf("track record: %v %+v", err, p.Track.RecentDeals)
	}
}

func TestPublicAPIAssetType(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	id, _ := seoListing(t, pool, "Tuber", "published")
	makeChannel(t, pool, id)
	got, err := NewPublicAPIService(pool, NewAdminService(pool), NewListingService(pool), "https://productexit.test").Listing(ctx, id.String())
	if err != nil || got.AssetType != models.AssetSocialChannel || got.MRRCents != nil || got.RevenueVerified || got.DomainUnverified {
		t.Fatalf("%v %+v", err, got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "hushchannel") || strings.Contains(string(raw), "74321") {
		t.Errorf("the partner API has no channel details: %s", raw)
	}
}

func TestNoValuationReportForChannels(t *testing.T) {
	pool := newTestPool(t)
	id, _ := seoListing(t, pool, "Tuber", "published")
	makeChannel(t, pool, id)
	var product uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT product_id FROM listings WHERE id = $1`, id).Scan(&product); err != nil {
		t.Fatal(err)
	}
	_, err := (&AddOnService{pool: pool}).buildReport(context.Background(), product)
	wantCode(t, err, "CONFLICT")
}
