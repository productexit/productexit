package service

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestIsBot(t *testing.T) {
	for ua, want := range map[string]bool{
		"": true,
		"Googlebot/2.1 (+http://google.com/bot.html)": true,
		"curl/8.4.0":                            true,
		"Mozilla/5.0 (compatible; bingbot/2.0)": true,
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Safari/605.1.15": false,
		"Mozilla/5.0 (X11; Linux x86_64; rv:120.0) Gecko/20100101 Firefox/120.0":                                                false,
	} {
		if got := IsBot(ua); got != want {
			t.Errorf("IsBot(%q) = %v, want %v", ua, got, want)
		}
	}
}

func TestIsAIAgent(t *testing.T) {
	for ua, want := range map[string]bool{
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko); compatible; ChatGPT-User/1.0; +https://openai.com/bot": true,
		"Mozilla/5.0 (compatible; OAI-SearchBot/1.0; +https://openai.com/searchbot)":                                true,
		"Mozilla/5.0 (compatible; Claude-User/1.0; +Claude-User@anthropic.com)":                                     true,
		"Mozilla/5.0 (compatible; PerplexityBot/1.0; +https://perplexity.ai/perplexitybot)":                         true,
		"Mozilla/5.0 (compatible; Perplexity-User/1.0; +https://perplexity.ai/perplexity-user)":                     true,
		// Training crawlers are not agents fetching for someone.
		"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)":  false,
		"Mozilla/5.0 (compatible; ClaudeBot/1.0; +claudebot@anthropic.com)": false,
		"CCBot/2.0 (https://commoncrawl.org/faq/)":                          false,
		browser: false,
		"":      false,
	} {
		if got := IsAIAgent(ua); got != want {
			t.Errorf("IsAIAgent(%q) = %v, want %v", ua, got, want)
		}
	}
}

func TestClassifySource(t *testing.T) {
	own := "productexit.test"
	for _, c := range []struct{ src, ref, want string }{
		{"", "", models.ViewSourceDirect},
		{"", "internal", models.ViewSourceInternal},
		{"", "https://productexit.test/marketplace", models.ViewSourceInternal},
		{"", "https://www.google.com/", models.ViewSourceSearch},
		{"", "duckduckgo.com", models.ViewSourceSearch},
		{"", "https://t.co/abc", models.ViewSourceSocial},
		{"", "https://news.ycombinator.com/item?id=1", models.ViewSourceSocial},
		{"", "https://random-blog.example/post", models.ViewSourceOther},
		{"email", "", models.ViewSourceEmailAlert},
		{"alert", "https://www.google.com/", models.ViewSourceEmailAlert},
		{"social_post", "", models.ViewSourceSocial},
		{"social_post", "https://www.google.com/", models.ViewSourceSocial},
		// A boost's ad: paid wins over the Facebook referrer it arrives with.
		{"boost", "", models.ViewSourcePaid},
		{"boost", "https://l.facebook.com/", models.ViewSourcePaid},
		{"BOOST", "https://www.instagram.com/", models.ViewSourcePaid},
		{"paid", "https://www.google.com/", models.ViewSourcePaid},
		{"", "https://l.facebook.com/", models.ViewSourceSocial},
	} {
		if got := ClassifySource(c.src, c.ref, own); got != c.want {
			t.Errorf("ClassifySource(%q, %q) = %s, want %s", c.src, c.ref, got, c.want)
		}
	}
}

func TestPriceBandAndMedian(t *testing.T) {
	low, high, label := PriceBand(25_000_00, "USD")
	if low != 10_000_00 || high != 50_000_00 || label != "$10k to $50k" {
		t.Fatalf("band = %d %d %s", low, high, label)
	}
	if low, _, label = PriceBand(5_000_000_00, "USD"); low != 1_000_000_00 || label != "over $1M" {
		t.Fatalf("top band = %d %s", low, label)
	}
	if _, _, label = PriceBand(25_000_00, "AUD"); label != "AUD 10k to AUD 50k" {
		t.Fatalf("Australian band = %s", label)
	}
	if median([]float64{3, 1, 2}) != 2 || median([]float64{1, 2, 3, 4}) != 2.5 || median(nil) != 0 {
		t.Fatal("median")
	}
}

func TestVisitorHashRotatesDaily(t *testing.T) {
	s := NewAnalyticsService(nil, slog.New(slog.DiscardHandler), "secret", "https://productexit.test")
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a, b := s.visitorHash(d1, "1.2.3.4", "UA"), s.visitorHash(d1, "1.2.3.4", "UA")
	if string(a) != string(b) || len(a) != 32 {
		t.Fatal("the same visitor on the same day must hash the same")
	}
	if string(a) == string(s.visitorHash(d1.AddDate(0, 0, 1), "1.2.3.4", "UA")) {
		t.Fatal("the hash must change the next day")
	}
	if string(a) == string(s.visitorHash(d1, "1.2.3.5", "UA")) {
		t.Fatal("different addresses must differ")
	}
}

func newAnalytics(t *testing.T) *AnalyticsService {
	t.Helper()
	return NewAnalyticsService(newTestPool(t), slog.New(slog.DiscardHandler), "secret", "https://productexit.test")
}

func productOf(t *testing.T, s *AnalyticsService, listing uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := s.pool.QueryRow(context.Background(), `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

const browser = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15"

func TestRecordViewsAndDashboard(t *testing.T) {
	s := newAnalytics(t)
	pool, ctx := s.pool, context.Background()
	seller, buyer, staff, stranger := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Staff"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, buyer, staff, stranger)
	exec(t, pool, `UPDATE users SET platform_role = 'support' WHERE id = $1`, staff)
	listing := publishedListing(t, pool, seller, "published")
	draft := publishedListing(t, pool, seller, "draft")
	product := productOf(t, s, listing)

	view := func(l uuid.UUID, viewer *uuid.UUID, ip, ua, ref string) {
		t.Helper()
		if err := s.RecordView(ctx, l, viewer, ViewContext{IP: ip, UserAgent: ua, Ref: ref}); err != nil {
			t.Fatal(err)
		}
	}
	view(listing, nil, "1.1.1.1", browser, "https://www.google.com/")
	view(listing, nil, "1.1.1.1", browser, "https://www.google.com/") // same visitor again
	view(listing, &buyer, "2.2.2.2", browser, "")
	view(listing, nil, "3.3.3.3", "Googlebot/2.1", "") // bot
	view(listing, &seller, "4.4.4.4", browser, "")     // the seller's own
	view(listing, &staff, "5.5.5.5", browser, "")      // staff
	view(draft, nil, "6.6.6.6", browser, "")           // not live
	const chatgpt = "Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko); compatible; ChatGPT-User/1.0; +https://openai.com/bot"
	view(listing, nil, "7.7.7.7", chatgpt, "")                                // an AI agent
	view(listing, nil, "8.8.8.8", "Mozilla/5.0 (compatible; GPTBot/1.2)", "") // a training crawler
	if err := s.RecordView(ctx, listing, nil, ViewContext{IP: "9.9.9.9", UserAgent: "python-requests/2.31", Agent: true}); err != nil {
		t.Fatal(err) // a public API read
	}

	a, err := s.Analytics(ctx, seller, product, 7)
	if err != nil {
		t.Fatal(err)
	}
	// Agents count as views, never as unique visitors.
	if a.Funnel.Views != 5 || a.Funnel.AgentViews != 2 || a.Funnel.UniqueVisitors != 2 || len(a.Series) != 7 {
		t.Fatalf("funnel = %+v series %d", a.Funnel, len(a.Series))
	}
	if today := a.Series[6]; today.Views != 5 || today.AgentViews != 2 || today.UniqueVisitors != 2 {
		t.Fatalf("today = %+v", today)
	}
	if a.Steps[0].Key != "visitors" || a.Steps[0].Count != 2 {
		t.Fatalf("the funnel starts from people: %+v", a.Steps[0])
	}
	if len(a.Sources) != 3 || a.Sources[0].Views != 2 {
		t.Fatalf("sources = %+v", a.Sources)
	}
	agentSource := false
	for _, src := range a.Sources {
		agentSource = agentSource || (src.Source == models.ViewSourceAIAgent && src.Views == 2)
	}
	if !agentSource {
		t.Fatalf("no ai_agent source: %+v", a.Sources)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT visitor_hash FROM listing_views WHERE listing_id = $1 LIMIT 1`, listing).Scan(&raw); err != nil || strings.Contains(string(raw), "1.1.1.1") {
		t.Fatalf("hash: %v", err)
	}
	if a.Benchmark != nil {
		t.Fatalf("benchmark needs 10 comparable listings: %+v", a.Benchmark)
	}
	if len(a.Tips) == 0 {
		t.Fatal("a bare listing should get tips")
	}

	// Engagement shows up in the funnel.
	exec(t, pool, `INSERT INTO watchlist (user_id, listing_id) VALUES ($1, $2)`, buyer, listing)
	exec(t, pool, `INSERT INTO conversations (listing_id, buyer_id, seller_id) VALUES ($1, $2, $3)`, listing, buyer, seller)
	exec(t, pool, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, thread_id) VALUES ($1, $2, 500000, 'USD', gen_random_uuid())`, listing, buyer)
	a, _ = s.Analytics(ctx, seller, product, 30)
	f := a.Funnel
	if f.Watchers != 1 || f.Conversations != 1 || f.Offers != 1 || f.Buyers != 1 || f.HighestOfferCents == nil || *f.HighestOfferCents != 500000 {
		t.Fatalf("funnel = %+v", f)
	}
	if a.Steps[len(a.Steps)-1].RateOfVisitors == nil {
		t.Fatal("conversion rate missing")
	}

	// Only the owner sees it; the range is checked.
	if _, err := s.Analytics(ctx, stranger, product, 7); err == nil {
		t.Fatal("a stranger must not see analytics")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	_, err = s.Analytics(ctx, seller, product, 14)
	wantCode(t, err, "VALIDATION_FAILED")

	// The studio card carries last week's numbers.
	cards, err := NewStudioService(pool).Products(ctx, seller)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cards {
		if c.ID == product && c.Traffic != nil && c.Traffic.Views7d == 5 && c.Traffic.Watchers == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("cards = %+v", cards)
	}

	// Rolling up keeps the totals after the raw rows are pruned.
	old := utcDay(time.Now()).AddDate(0, 0, -40)
	exec(t, pool, `INSERT INTO listing_views (listing_id, day, visitor_hash, source, views) VALUES ($1, $2, '\x01', 'direct', 4), ($1, $2, '\x02', 'search', 1), ($1, $2, '\x03', 'ai_agent', 3)`, listing, old)
	if err := s.Tick(ctx, time.Now().Add(-48*time.Hour)); err != nil { // not a Monday report hour for sure? gating is checked below
		t.Fatal(err)
	}
	var raws, views, uniq int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM listing_views WHERE listing_id = $1 AND day = $2`, listing, old).Scan(&raws)
	_ = pool.QueryRow(ctx, `SELECT views, unique_visitors FROM listing_view_daily WHERE listing_id = $1 AND day = $2`, listing, old).Scan(&views, &uniq)
	if raws != 0 || views != 8 || uniq != 2 {
		t.Fatalf("after pruning: raw %d, daily views %d uniq %d", raws, views, uniq)
	}
	series, err := repos.ListingViewSeries(ctx, pool, listing, old)
	if err != nil || series[0].Views != 8 || series[0].AgentViews != 3 || series[0].UniqueVisitors != 2 {
		t.Fatalf("old days must come from the rollup: %v %+v", err, series)
	}
}

func TestBenchmarkNeedsTenComparableListings(t *testing.T) {
	s := newAnalytics(t)
	pool, ctx := s.pool, context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	mine := publishedListing(t, pool, seller, "published")
	// A category nobody else uses keeps other data in the shared dev database out of it.
	exec(t, pool, `UPDATE products SET category = 'legal' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, mine)
	for i := 0; i < 9; i++ {
		l := publishedListing(t, pool, seller, "published")
		exec(t, pool, `UPDATE products SET category = 'legal' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, l)
	}
	product := productOf(t, s, mine)
	if a, err := s.Analytics(ctx, seller, product, 7); err != nil || a.Benchmark != nil {
		t.Fatalf("9 peers: %v %+v", err, a.Benchmark)
	}
	l := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE products SET category = 'legal' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, l)
	a, err := s.Analytics(ctx, seller, product, 7)
	if err != nil || a.Benchmark == nil || a.Benchmark.Comparable != 10 {
		t.Fatalf("10 peers: %v %+v", err, a.Benchmark)
	}
}

func TestWeeklyReportIsQueuedOnce(t *testing.T) {
	s := newAnalytics(t)
	pool, ctx := s.pool, context.Background()
	seller, quiet := newUser(t, pool, "Seller"), newUser(t, pool, "Quiet")
	cleanupUsers(t, pool, seller, quiet)
	exec(t, pool, `UPDATE users SET notify_reports = false WHERE id = $1`, quiet)
	for _, u := range []uuid.UUID{seller, quiet} {
		l := publishedListing(t, pool, u, "published")
		rl := repos.ReportListing{ListingID: l, ProductID: productOf(t, s, l), SellerID: u, Name: "Msgtest"}
		for i := 0; i < 2; i++ {
			if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if done, err := repos.DigestSentOn(ctx, tx, emailtpl.ListingWeeklyReport+":"+l.String()+":2026-01-05"); err != nil || done {
					return err
				}
				return s.queueReport(ctx, tx, rl, l.String()+":2026-01-05", time.Now())
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows := outboxRows(t, pool, seller, emailtpl.ListingWeeklyReport)
	if len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("seller outbox = %+v", rows)
	}
	if rows = outboxRows(t, pool, quiet, emailtpl.ListingWeeklyReport); len(rows) != 1 || rows[0].Status != "skipped" {
		t.Fatalf("a seller who opted out gets a skipped row: %+v", rows)
	}
}

func TestReportOffersFeaturing(t *testing.T) {
	s := newAnalytics(t)
	pool, ctx := s.pool, context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	listing := publishedListing(t, pool, seller, "published")
	product := productOf(t, s, listing)
	report := func() map[string]string {
		t.Helper()
		n, err := s.report(ctx, pool, repos.ReportListing{ListingID: listing, ProductID: product, SellerID: seller, Name: "Msgtest"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return n.data
	}
	hidden := func(why string) {
		t.Helper()
		if d := report(); d["FeaturePrice"] != "" || d["FeatureDays"] != "" || d["FeatureURL"] != "" {
			t.Fatalf("%s: the report must not offer featuring: %v", why, d)
		}
	}
	hidden("nothing on sale")
	key := "tst_" + uuid.NewString()[:8]
	addCatalog(t, pool, key+"_none", "Unsynced", "one_time", "usd", "", "", `{"subject": "listing", "grants": "featured", "duration_days": 3}`, 100, true)
	hidden("not synced to Stripe")
	addCatalog(t, pool, key+"_30", "Month", "one_time", "usd", "", "price_x30", `{"subject": "listing", "grants": "featured", "duration_days": 30}`, 2999, true)
	addCatalog(t, pool, key, "Week", "one_time", "usd", "", "price_x7", `{"subject": "listing", "grants": "featured", "duration_days": 7}`, 999, true)
	d := report()
	if d["FeaturePrice"] != "$9.99" || d["FeatureDays"] != "7" || d["FeatureURL"] != "https://productexit.test/studio/listings/"+product.String()+"#feature" {
		t.Fatalf("offer = %q %q %q", d["FeaturePrice"], d["FeatureDays"], d["FeatureURL"])
	}

	for why, starts := range map[string]string{"featured now": "now() - interval '1 day'", "featured soon": "now() + interval '1 day'"} {
		exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source, starts_at, ends_at)
			VALUES ($1, $2, 'listing', $3, 'admin', `+starts+`, now() + interval '8 days')`, seller, key, product)
		hidden(why)
		exec(t, pool, `DELETE FROM entitlements WHERE product_key = $1`, key)
	}
	exec(t, pool, `INSERT INTO listing_promotions (listing_id, created_by, end_rule) VALUES ($1, $2, 'until_sold')`, listing, seller)
	hidden("promoted by an admin")
	exec(t, pool, `DELETE FROM listing_promotions WHERE listing_id = $1`, listing)
	addCatalog(t, pool, key+"_plan", "Premium", "one_time", "usd", "", "price_xp", `{"subject": "listing"}`, 100, true)
	var ent uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, $3, 'listing', $2, 'admin') RETURNING id`, seller, product, key+"_plan").Scan(&ent); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET plan = 'premium', plan_entitlement_id = $2, homepage_until = now() + interval '3 days' WHERE id = $1`, listing, ent)
	hidden("a plan's homepage days")
	exec(t, pool, `UPDATE listings SET plan = 'basic', plan_entitlement_id = NULL, homepage_until = NULL WHERE id = $1`, listing)
	exec(t, pool, `DELETE FROM entitlements WHERE id = $1`, ent)
}
