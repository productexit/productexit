package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	viewRetentionDays   = 30
	minBenchmarkListing = 10
)

// AnalyticsRanges are the windows the dashboard offers, in days.
var AnalyticsRanges = []int{7, 30, 90}

// ViewContext is what the HTTP layer knows about a listing request.
type ViewContext struct {
	IP        string
	UserAgent string
	// Ref is the page the visitor came from: a host or URL the SPA read from
	// document.referrer, or "internal" when they navigated inside the app.
	Ref string
	// Src is a campaign tag in the link, e.g. "email" or "alert" from an email.
	Src string
	// Agent marks a request that is an AI agent whatever its user agent says,
	// e.g. a call to the public API with a key.
	Agent bool
}

// AnalyticsService records listing views and reports them to sellers.
type AnalyticsService struct {
	pool      *pgxpool.Pool
	logger    *slog.Logger
	secret    []byte
	ownHost   string
	origin    string
	retention int
}

// NewAnalyticsService creates the service. secret derives the daily salt that
// hashes visitors; webOrigin tells our own pages from outside referrers.
func NewAnalyticsService(pool *pgxpool.Pool, logger *slog.Logger, secret, webOrigin string) *AnalyticsService {
	host := ""
	if u, err := url.Parse(webOrigin); err == nil {
		host = strings.ToLower(u.Hostname())
	}
	return &AnalyticsService{pool: pool, logger: logger, secret: []byte(secret), ownHost: host, origin: strings.TrimSuffix(webOrigin, "/"), retention: viewRetentionDays}
}

// ---- recording ----

// botUA matches the common crawlers, link-preview fetchers and scripts.
var botUA = []string{
	"bot", "crawl", "spider", "slurp", "headless", "lighthouse", "pagespeed", "facebookexternalhit",
	"whatsapp", "telegram", "preview", "curl/", "wget/", "python-requests", "go-http-client", "httpclient",
	"okhttp", "node-fetch", "axios/", "postmanruntime", "monitor", "uptime", "scrapy", "feedfetcher",
}

// aiAgentUA matches AI assistants that fetch a page for a person or to answer
// a search: these count as listing views. Training crawlers (GPTBot, ClaudeBot,
// CCBot, Bytespider, meta-externalagent, ...) are not here and are ignored like
// any other bot.
var aiAgentUA = []string{
	"chatgpt-user", "oai-searchbot", "claude-user", "claude-searchbot", "perplexity-user", "perplexitybot",
	"mistralai-user", "duckassistbot", "meta-externalfetcher", "youbot",
}

// IsAIAgent reports whether a user agent is an AI assistant fetching for a
// person or a search answer.
func IsAIAgent(userAgent string) bool {
	ua := strings.ToLower(userAgent)
	for _, s := range aiAgentUA {
		if strings.Contains(ua, s) {
			return true
		}
	}
	return false
}

// IsBot reports whether a user agent looks automated. A missing one counts.
func IsBot(userAgent string) bool {
	ua := strings.ToLower(strings.TrimSpace(userAgent))
	if ua == "" {
		return true
	}
	for _, s := range botUA {
		if strings.Contains(ua, s) {
			return true
		}
	}
	return false
}

var (
	searchHosts = []string{"google.", "bing.", "duckduckgo.", "yahoo.", "baidu.", "ecosia.", "brave.", "kagi.", "yandex.", "startpage.", "qwant."}
	socialHosts = []string{"twitter.com", "x.com", "t.co", "facebook.com", "fb.com", "linkedin.com", "lnkd.in", "reddit.com",
		"news.ycombinator.com", "youtube.com", "youtu.be", "instagram.com", "threads.net", "bsky.app", "mastodon.", "producthunt.com", "indiehackers.com"}
)

// ClassifySource sorts a visit into a referrer class. A campaign tag (paid
// boost, email, our own social posts) wins, then our own pages, then the
// referrer's host, so a Facebook referrer with src=boost counts as paid.
func ClassifySource(src, ref, ownHost string) string {
	switch strings.ToLower(strings.TrimSpace(src)) {
	case BoostSource, "paid": // a boost's ad (service/boosts.go)
		return models.ViewSourcePaid
	case "email", "alert", "email_alert":
		return models.ViewSourceEmailAlert
	case SocialSource: // Product Exit's own posts (service/social.go)
		return models.ViewSourceSocial
	}
	ref = strings.ToLower(strings.TrimSpace(ref))
	if ref == "" {
		return models.ViewSourceDirect
	}
	if ref == "internal" {
		return models.ViewSourceInternal
	}
	host := ref
	if u, err := url.Parse(ref); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	host = strings.TrimPrefix(host, "www.")
	if ownHost != "" && strings.TrimPrefix(ownHost, "www.") == host {
		return models.ViewSourceInternal
	}
	for _, s := range searchHosts {
		if strings.Contains(host, s) {
			return models.ViewSourceSearch
		}
	}
	for _, s := range socialHosts {
		if host == s || strings.HasSuffix(host, "."+s) || (strings.HasSuffix(s, ".") && strings.Contains(host, s)) {
			return models.ViewSourceSocial
		}
	}
	return models.ViewSourceOther
}

func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// visitorHash is SHA-256 of a salt that changes every UTC day, the address and
// the user agent. Without the day's salt nobody can recompute or link it, and
// the raw address is never stored.
func (s *AnalyticsService) visitorHash(day time.Time, ip, userAgent string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("productexit/listing-views\n" + day.Format("2006-01-02")))
	salt := mac.Sum(nil)
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte("|" + ip + "|" + userAgent))
	return h.Sum(nil)
}

// RecordView counts one visit to a listing. AI agents (IsAIAgent, or
// v.Agent) count with the ai_agent source; other bots, the seller and staff,
// and listings that aren't live are ignored. Call it after the response is sent.
func (s *AnalyticsService) RecordView(ctx context.Context, listingID uuid.UUID, viewer *uuid.UUID, v ViewContext) error {
	var source string
	switch {
	case v.Agent || IsAIAgent(v.UserAgent):
		source = models.ViewSourceAIAgent
	case IsBot(v.UserAgent):
		return nil
	default:
		source = ClassifySource(v.Src, v.Ref, s.ownHost)
	}
	day := utcDay(time.Now())
	return repos.RecordListingView(ctx, s.pool, listingID, viewer, day, s.visitorHash(day, v.IP, v.UserAgent), source)
}

// ---- the dashboard ----

func rate(n, of int) *float64 {
	if of <= 0 {
		return nil
	}
	r := float64(n) / float64(of)
	return &r
}

// Analytics returns the funnel, traffic, benchmarks and tips for a product's
// current listing. Anyone but the owner gets a 404.
func (s *AnalyticsService) Analytics(ctx context.Context, ownerID, productID uuid.UUID, days int) (models.ListingAnalytics, error) {
	if !slices.Contains(AnalyticsRanges, days) {
		return models.ListingAnalytics{}, apierr.Validation("range must be 7, 30 or 90.")
	}
	out := models.ListingAnalytics{
		Range: days, Series: []models.AnalyticsDay{}, Sources: []models.AnalyticsSource{},
		Steps: []models.FunnelStep{}, Tips: []models.AnalyticsTip{},
	}
	listingID, status, currency, publishedAt, err := repos.ProductCurrentListing(ctx, s.pool, ownerID, productID)
	if errors.Is(err, repos.ErrNotFound) {
		if ok, oerr := repos.ProductOwnedBy(ctx, s.pool, ownerID, productID); oerr != nil || !ok {
			return out, orInternal(oerr, errProductNotFound)
		}
		return s.emptySeries(out, days), nil // never listed
	}
	if err != nil {
		return out, err
	}
	out.ListingID, out.ListingStatus = &listingID, &status

	today := utcDay(time.Now())
	since := today.AddDate(0, 0, -(days - 1))
	series, err := repos.ListingViewSeries(ctx, s.pool, listingID, since)
	if err != nil {
		return out, err
	}
	byDay := map[string]repos.DayViews{}
	for _, d := range series {
		byDay[d.Day.Format("2006-01-02")] = d
	}
	var views, agentViews, visitors int
	for i := 0; i < days; i++ {
		key := since.AddDate(0, 0, i).Format("2006-01-02")
		d := byDay[key]
		views += d.Views
		agentViews += d.AgentViews
		visitors += d.UniqueVisitors
		out.Series = append(out.Series, models.AnalyticsDay{Day: key, Views: d.Views, AgentViews: d.AgentViews, UniqueVisitors: d.UniqueVisitors})
	}

	sources, err := repos.ListingViewSources(ctx, s.pool, listingID, since)
	if err != nil {
		return out, err
	}
	for _, src := range sources {
		share := 0.0
		if views > 0 {
			share = float64(src.Views) / float64(views)
		}
		out.Sources = append(out.Sources, models.AnalyticsSource{Source: src.Source, Views: src.Views, Share: share})
	}

	c, err := repos.ListingFunnelCounts(ctx, s.pool, listingID, productID, since)
	if err != nil {
		return out, err
	}
	out.Funnel = models.AnalyticsFunnel{
		Views: views, AgentViews: agentViews, UniqueVisitors: visitors, Watchers: c.Watchers, WatchersNew: c.WatchersNew,
		NDARequests: c.NDARequests, NDAApproved: c.NDAApproved, NDADeclined: c.NDADeclined,
		Conversations: c.Conversations, DataRoomVisitors: c.DataRoomVisitors,
		Offers: c.Offers, Bids: c.Bids, Buyers: c.Buyers, Currency: currency,
		HighestOfferCents: c.HighestOfferCents, MedianOfferCents: c.MedianOfferCents, HighestBidCents: c.HighestBidCents,
	}
	for _, st := range []struct {
		key, label string
		n          int
	}{
		{"visitors", "Unique visitors", visitors},
		{"watchers", "New watchers", c.WatchersNew},
		{"nda", "NDA requests", c.NDARequests},
		{"data_room", "Data room visitors", c.DataRoomVisitors},
		{"conversations", "Conversations started", c.Conversations},
		{"buyers", "Made an offer or bid", c.Buyers},
	} {
		out.Steps = append(out.Steps, models.FunnelStep{Key: st.key, Label: st.label, Count: st.n, RateOfVisitors: rate(st.n, visitors)})
	}

	facts, err := repos.ListingTipFacts(ctx, s.pool, listingID, productID)
	if err != nil {
		return out, err
	}
	if status == "published" || status == "under_offer" {
		out.Benchmark, err = s.benchmark(ctx, listingID, facts, publishedAt, days, since, views-agentViews, visitors)
		if err != nil {
			return out, err
		}
	}
	out.Tips, err = s.tips(ctx, productID, facts)
	return out, err
}

func orInternal(err error, notFound error) error {
	if err != nil {
		return err
	}
	return notFound
}

func (s *AnalyticsService) emptySeries(out models.ListingAnalytics, days int) models.ListingAnalytics {
	since := utcDay(time.Now()).AddDate(0, 0, -(days - 1))
	for i := 0; i < days; i++ {
		out.Series = append(out.Series, models.AnalyticsDay{Day: since.AddDate(0, 0, i).Format("2006-01-02")})
	}
	out.Funnel.Currency = "USD"
	return out
}

// PriceBand returns the half-open price range (cents) a price falls in, and its
// label, in the price's own currency.
func PriceBand(cents int64, currency string) (low, high int64, label string) {
	bands := []struct {
		high  int64
		label string
	}{
		{10_000_00, "under $10k"}, {50_000_00, "$10k to $50k"}, {250_000_00, "$50k to $250k"},
		{1_000_000_00, "$250k to $1M"}, {math.MaxInt64, "over $1M"},
	}
	inCurrency := func(label string) string {
		if currency == "USD" {
			return label
		}
		return strings.ReplaceAll(label, "$", currency+" ")
	}
	low = 0
	for _, b := range bands {
		if cents < b.high {
			return low, b.high, inCurrency(b.label)
		}
		low = b.high
	}
	return low, math.MaxInt64, inCurrency(bands[len(bands)-1].label)
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// daysLive is how many of the range's days the listing has been up (at least one).
func daysLive(publishedAt *time.Time, days int, now time.Time) float64 {
	if publishedAt == nil {
		return float64(days)
	}
	live := math.Ceil(now.Sub(*publishedAt).Hours() / 24)
	return math.Max(1, math.Min(float64(days), live))
}

// benchmark compares the listing with the median of the other live listings
// in its category and price band, or returns nil with fewer than ten. Views
// are people only on both sides.
func (s *AnalyticsService) benchmark(ctx context.Context, listingID uuid.UUID, f repos.TipFacts, publishedAt *time.Time, days int, since time.Time, views, visitors int) (*models.AnalyticsBenchmark, error) {
	low, high, label := PriceBand(f.AskingPriceCents, f.Currency)
	peers, err := repos.ComparableListings(ctx, s.pool, listingID, f.AssetType, f.Category, f.Currency, low, high, since)
	if err != nil {
		return nil, err
	}
	if len(peers) < minBenchmarkListing {
		return nil, nil
	}
	now := time.Now()
	var perDay, rates []float64
	for _, p := range peers {
		pp := p.PublishedAt
		perDay = append(perDay, float64(p.Views)/daysLive(&pp, days, now))
		if p.Visitors > 0 {
			rates = append(rates, float64(p.Engaged)/float64(p.Visitors))
		} else {
			rates = append(rates, 0)
		}
	}
	engaged, err := repos.ListingEngagedBuyers(ctx, s.pool, listingID, since)
	if err != nil {
		return nil, err
	}
	mine := 0.0
	if visitors > 0 {
		mine = float64(engaged) / float64(visitors)
	}
	return &models.AnalyticsBenchmark{
		Category: models.CategoryLabel(f.Category), PriceBand: label, Comparable: len(peers),
		ViewsPerDay: float64(views) / daysLive(publishedAt, days, now), MedianViewsPerDay: median(perDay),
		EngagementRate: mine, MedianEngagementRate: median(rates),
	}, nil
}

// tips are the rule-based suggestions for a listing, most useful first. Each
// links to the page where it is fixed.
func (s *AnalyticsService) tips(ctx context.Context, productID uuid.UUID, f repos.TipFacts) ([]models.AnalyticsTip, error) {
	edit := "/studio/listings/" + productID.String()
	tips := []models.AnalyticsTip{}
	if f.Unanswered > 0 {
		tips = append(tips, models.AnalyticsTip{Key: "slow_replies", Title: "Reply to your inquiries",
			Detail: fmt.Sprintf("%d inquiry(ies) have waited more than 48 hours for a reply. Buyers move on quickly.", f.Unanswered),
			Href:   "/studio/messages"})
	} else if f.AvgReplyHours != nil && *f.AvgReplyHours > 24 {
		tips = append(tips, models.AnalyticsTip{Key: "slow_replies", Title: "Answer inquiries faster",
			Detail: fmt.Sprintf("Your first replies take about %.0f hours. Aim for under a day.", *f.AvgReplyHours),
			Href:   "/studio/messages"})
	}
	channel := f.AssetType == models.AssetSocialChannel // nothing to connect, and no MRR to price from
	if !channel && !f.RevenueVerified && f.Stage != "pre_revenue" {
		tips = append(tips, models.AnalyticsTip{Key: "no_verified_revenue", Title: "Verify your revenue",
			Detail: "Buyers trust numbers that come straight from Stripe or Paddle. Connect a revenue source.", Href: edit})
	}
	if !channel && f.ListingType == "fixed_price" {
		mrr, err := s.mrr(ctx, productID)
		if err != nil {
			return nil, err
		}
		if mrr > 0 {
			suggested := suggestedPrice(&mrr)
			if high := suggested / 10 * 13; f.AskingPriceCents > high {
				tips = append(tips, models.AnalyticsTip{Key: "price_above_valuation", Title: "Your price is above the usual range",
					Detail: fmt.Sprintf("Listings with your revenue usually ask up to about %s. Consider a lower price or an auction.", moneyText(high, f.Currency)),
					Href:   edit})
			}
		}
	}
	if f.ImageCount < 3 {
		tips = append(tips, models.AnalyticsTip{Key: "few_photos", Title: "Add screenshots",
			Detail: fmt.Sprintf("You have %d screenshot(s). Listings with at least three get more inquiries.", f.ImageCount), Href: edit})
	}
	if !f.HasVideo {
		tips = append(tips, models.AnalyticsTip{Key: "no_video", Title: "Add a demo video",
			Detail: "A two-minute YouTube, Vimeo or Loom walkthrough shows buyers the product fast.", Href: edit})
	}
	return tips, nil
}

func (s *AnalyticsService) mrr(ctx context.Context, productID uuid.UUID) (int64, error) {
	st, err := repos.ProductStats(ctx, s.pool, productID, false)
	if err != nil || st.MRRCents == nil {
		return 0, err
	}
	return *st.MRRCents, nil
}

// ownerTraffic returns the last-7-days views and watchers for each of the
// owner's listings, by product id.
func ownerTraffic(ctx context.Context, db repos.DBTX, ownerID uuid.UUID) (map[uuid.UUID]models.ListingTraffic, error) {
	rows, err := repos.OwnerListingTraffic(ctx, db, ownerID, utcDay(time.Now()).AddDate(0, 0, -6))
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]models.ListingTraffic, len(rows))
	for _, r := range rows {
		out[r.ProductID] = models.ListingTraffic{Views7d: r.Views7d, Watchers: r.Watchers, NewWatchers7d: r.NewWatchers7d}
	}
	return out, nil
}

// ---- scheduled work ----

// RunScheduler rolls views up, prunes old rows and queues weekly reports and
// draft reminders until ctx is cancelled. Every instance runs it; the work is idempotent.
func (s *AnalyticsService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("analytics_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "analytics scheduler", func() {
				if err := s.Tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "analytics scheduler", "err", err)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick does one round of scheduled work as of now.
func (s *AnalyticsService) Tick(ctx context.Context, now time.Time) error {
	today := utcDay(now)
	if err := repos.RollupListingViews(ctx, s.pool, today.AddDate(0, 0, -2)); err != nil {
		return fmt.Errorf("roll up views: %w", err)
	}
	if _, err := repos.PruneListingViews(ctx, s.pool, today.AddDate(0, 0, -s.retention)); err != nil {
		return fmt.Errorf("prune views: %w", err)
	}
	var errs []error
	if err := s.queueWeeklyReports(ctx, now); err != nil {
		errs = append(errs, fmt.Errorf("weekly reports: %w", err))
	}
	if err := s.queueDraftReminders(ctx, now); err != nil {
		errs = append(errs, fmt.Errorf("draft reminders: %w", err))
	}
	return errors.Join(errs...)
}

// queueWeeklyReports queues each published listing's report once per week, at
// the weekly time in the seller's time zone.
func (s *AnalyticsService) queueWeeklyReports(ctx context.Context, now time.Time) error {
	schedule, err := loadWeeklySchedule(ctx, s.pool, emailtpl.ListingWeeklyReport)
	if err != nil || !schedule.Enabled {
		return err
	}
	listings, err := repos.PublishedListingsForReport(ctx, s.pool)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "weekly report", listings, func(l repos.ReportListing) error {
		if !schedule.due(now.In(l.Location())) {
			return nil
		}
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.queueReportOnce(ctx, tx, l, now) })
	})
}

// queueReports queues every published listing's report now and returns how many
// emails that made. A report that fails is left out and the rest still go; the
// failures come back joined in failed.
func (s *AnalyticsService) queueReports(ctx context.Context, tx pgx.Tx, now time.Time) (queued int, failed, err error) {
	listings, err := repos.PublishedListingsForReport(ctx, tx)
	if err != nil {
		return 0, nil, err
	}
	failed = safego.Each(ctx, "listing report", listings, func(l repos.ReportListing) error {
		return pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error { return s.queueReportOnce(ctx, sp, l, now) })
	})
	queued, err = repos.EmailsQueuedInTx(ctx, tx, emailtpl.ListingWeeklyReport)
	return queued, failed, err
}

// queueReportOnce queues a listing's report unless it had one that day, in the
// seller's time zone.
func (s *AnalyticsService) queueReportOnce(ctx context.Context, tx pgx.Tx, l repos.ReportListing, now time.Time) error {
	dedupe := l.ListingID.String() + ":" + now.In(l.Location()).Format(time.DateOnly)
	if done, err := repos.DigestSentOn(ctx, tx, emailtpl.ListingWeeklyReport+":"+dedupe); err != nil || done {
		return err
	}
	return s.queueReport(ctx, tx, l, dedupe, now)
}

func (s *AnalyticsService) queueReport(ctx context.Context, tx pgx.Tx, l repos.ReportListing, dedupe string, now time.Time) error {
	n, err := s.report(ctx, tx, l, now)
	if err != nil {
		return err
	}
	n.dedupe = dedupe
	return enqueue(ctx, tx, n)
}

// report builds a listing's report for the last seven days.
func (s *AnalyticsService) report(ctx context.Context, db repos.DBTX, l repos.ReportListing, now time.Time) (notice, error) {
	since := utcDay(now).AddDate(0, 0, -6)
	series, err := repos.ListingViewSeries(ctx, db, l.ListingID, since)
	if err != nil {
		return notice{}, err
	}
	var views, agentViews, visitors int
	for _, d := range series {
		views += d.Views
		agentViews += d.AgentViews
		visitors += d.UniqueVisitors
	}
	c, err := repos.ListingFunnelCounts(ctx, db, l.ListingID, l.ProductID, since)
	if err != nil {
		return notice{}, err
	}
	facts, err := repos.ListingTipFacts(ctx, db, l.ListingID, l.ProductID)
	if err != nil {
		return notice{}, err
	}
	tips, err := s.tips(ctx, l.ProductID, facts)
	if err != nil {
		return notice{}, err
	}
	tip := "Keep your listing up to date and reply to buyers quickly: both help it sell."
	if len(tips) > 0 {
		tip = tips[0].Title + ". " + tips[0].Detail
	}
	n := strconv.Itoa
	offer, err := featureOffer(ctx, db, l.ProductID, l.ListingID, now)
	if err != nil {
		return notice{}, err
	}
	var price, days, featureURL string
	if offer != nil {
		price, days = moneyIn(offer.AmountCents, strings.ToUpper(offer.Currency)).String(), n(offer.Days)
		featureURL = s.origin + "/studio/listings/" + l.ProductID.String() + "#feature"
	}
	return notice{
		userID: l.SellerID, key: emailtpl.ListingWeeklyReport,
		path:  "/studio/listings/" + l.ProductID.String() + "?tab=analytics",
		title: l.Name + ": weekly report",
		body:  fmt.Sprintf("%d views, %d new watchers, %d inquiries, %d offers and bids.", views, c.WatchersNew, c.Conversations, c.Offers+c.Bids),
		data: map[string]string{
			"Listing": l.Name, "Views": n(views), "AgentViews": n(agentViews), "Visitors": n(visitors), "Watchers": n(c.Watchers),
			"NewWatchers": n(c.WatchersNew), "Inquiries": n(c.Conversations), "Offers": n(c.Offers + c.Bids), "Tip": tip,
			"FeaturePrice": price, "FeatureDays": days, "FeatureURL": featureURL,
		},
	}, nil
}
