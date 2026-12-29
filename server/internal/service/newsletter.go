package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	newsletterConfirmTTL = 48 * time.Hour
	unconfirmedKeepFor   = 30 * 24 * time.Hour
	weeklyDigestListings = 10
	weeklyDigestSales    = 5
	defaultDigestPerMin  = 100
)

// CodeNewsletterTokenInvalid is returned for an unknown, expired or used confirmation link.
const CodeNewsletterTokenInvalid = "NEWSLETTER_TOKEN_INVALID" //nolint:gosec // an error code, not a credential

var newsletterSourcePattern = regexp.MustCompile(`^[a-z0-9_-]{0,40}$`)

// NewsletterService runs the weekly digest and the signups of people without an account.
type NewsletterService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	mailer *mailer.Mailer
	origin string
	guides []guides.Guide
	mailWG sync.WaitGroup // in-flight confirmation emails (tests wait on it)
}

// NewNewsletterService creates a NewsletterService. m may be nil: nothing is then emailed.
func NewNewsletterService(pool *pgxpool.Pool, logger *slog.Logger, m *mailer.Mailer, publicOrigin string, shipped []guides.Guide) *NewsletterService {
	if logger == nil {
		logger = slog.Default()
	}
	// Help articles (deleting an account, disputes) aren't something to recommend.
	articles := slices.DeleteFunc(slices.Clone(shipped), func(g guides.Guide) bool { return slices.Contains(g.Tags, "help") })
	return &NewsletterService{pool: pool, logger: logger, mailer: m, origin: strings.TrimRight(publicOrigin, "/"), guides: articles}
}

// Overview is the digest's signups and reach. Admin only: the handler checks.
func (s *NewsletterService) Overview(ctx context.Context) (models.NewsletterOverview, error) {
	return repos.NewsletterOverview(ctx, s.pool)
}

// NormalizeNewsletterEmail validates an address and returns it lowercased.
func NormalizeNewsletterEmail(raw string) (string, error) {
	email := normalizeEmail(raw)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", apierr.Validation("Enter a valid email address.")
	}
	return email, nil
}

// Subscribe emails a confirmation link (double opt-in). It behaves the same
// whether or not the address is already subscribed, so it reveals nothing.
func (s *NewsletterService) Subscribe(ctx context.Context, rawEmail, source string) error {
	email, err := NormalizeNewsletterEmail(rawEmail)
	if err != nil {
		return err
	}
	if !newsletterSourcePattern.MatchString(source) {
		return apierr.Validation("That signup source isn't valid.")
	}
	if source == "" {
		source = "newsletter_page"
	}
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return err
	}
	pending, err := repos.SubscribeRequest(ctx, s.pool, email, source, hash, time.Now().Add(newsletterConfirmTTL))
	if err != nil || !pending {
		return err
	}
	s.sendConfirmation(ctx, email, s.origin+"/newsletter/confirm?token="+url.QueryEscape(raw))
	return nil
}

// sendConfirmation emails the link in the background: it holds a secret, so it
// doesn't wait in the outbox, and the response takes as long either way.
func (s *NewsletterService) sendConfirmation(ctx context.Context, email, link string) {
	if s.mailer == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.mailWG.Add(1)
	safego.Go(ctx, "newsletter confirmation email", func() {
		defer s.mailWG.Done()
		if skip, err := skipSuppressed(ctx, s.pool, email, emailtpl.NewsletterConfirm); err != nil {
			metrics.Fail(ctx, fmt.Errorf("newsletter confirmation email: %w", err))
			s.logger.ErrorContext(ctx, "newsletter confirmation email failed", "err", err)
			return
		} else if skip {
			logSkippedSuppressed(ctx, emailtpl.NewsletterConfirm, uuid.Nil)
			return
		}
		subject, body, err := renderEmail(ctx, s.pool, emailtpl.NewsletterConfirm, map[string]string{
			"URL": link, "Hours": strconv.Itoa(int(newsletterConfirmTTL / time.Hour)),
		})
		if err == nil {
			err = s.mailer.Send(ctx, email, subject, body)
		}
		if err != nil {
			metrics.Fail(ctx, fmt.Errorf("newsletter confirmation email: %w", err))
			s.logger.ErrorContext(ctx, "newsletter confirmation email failed", "err", err)
		}
	})
}

// Confirm completes a signup. Opening the link proves the address, so an
// account with the same email also turns the digest on.
func (s *NewsletterService) Confirm(ctx context.Context, token string) error {
	invalid := apierr.New(http.StatusBadRequest, CodeNewsletterTokenInvalid,
		"This confirmation link is invalid or has expired. Sign up again.")
	if token == "" {
		return invalid
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		email, err := repos.ConfirmSubscriber(ctx, tx, auth.HashRefreshToken(token))
		if errors.Is(err, repos.ErrNotFound) {
			return invalid
		}
		if err != nil {
			return err
		}
		return repos.OptInAccountByEmail(ctx, tx, email)
	})
}

// RunScheduler queues the digest at its weekly time. Every instance runs it; the
// issue row makes each digest happen once.
func (s *NewsletterService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("newsletter_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "weekly digest", func() {
				if n, err := s.QueueWeeklyDigest(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "weekly digest", "err", err)
				} else if n > 0 {
					s.logger.InfoContext(ctx, "queued the weekly digest", "recipients", n)
				}
			})
			safego.Run(ctx, "newsletter signup pruning", func() {
				if err := repos.PruneUnconfirmedSubscribers(ctx, s.pool, time.Now().Add(-unconfirmedKeepFor)); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "prune newsletter signups", "err", err)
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

func intSetting(ctx context.Context, db repos.DBTX, key string, fallback, lo, hi int) (int, error) {
	var v int
	err := repos.GetSetting(ctx, db, key, &v)
	if errors.Is(err, repos.ErrNotFound) {
		return fallback, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", key, err)
	}
	if v < lo || v > hi {
		return fallback, nil
	}
	return v, nil
}

// QueueWeeklyDigest queues the digest once its weekly time (UTC) has come, if
// it is switched on and none went out that day, and returns how many emails it
// queued. A week with no new listings and no new sales sends nothing.
func (s *NewsletterService) QueueWeeklyDigest(ctx context.Context, now time.Time) (int, error) {
	schedule, err := loadWeeklySchedule(ctx, s.pool, emailtpl.WeeklyDigest)
	if err != nil || !schedule.due(now.UTC()) {
		return 0, err
	}
	queued := 0
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		queued, _, err = s.queueIssue(ctx, tx, now)
		return err
	})
	return queued, err
}

// queueIssue queues an issue as of now. An issue is keyed by its UTC date, so
// at most one goes out a day. note says why when nothing was queued.
func (s *NewsletterService) queueIssue(ctx context.Context, tx pgx.Tx, now time.Time) (queued int, note string, err error) {
	date := now.UTC().Format(time.DateOnly)
	fresh, err := repos.ClaimDigestIssue(ctx, tx, date, now)
	if err != nil {
		return 0, "", err
	}
	if !fresh {
		return 0, "A digest had already gone out that day.", nil
	}
	data, empty, err := s.issueData(ctx, tx, now)
	if err != nil {
		return 0, "", err
	}
	if empty {
		return 0, "There were no new listings or sales to send.", nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return 0, "", err
	}
	perMinute, err := intSetting(ctx, tx, "digest_batch_per_minute", defaultDigestPerMin, 1, 10000)
	if err != nil {
		return 0, "", err
	}
	queued, err = repos.QueueDigest(ctx, tx, repos.DigestQueue{
		TemplateKey: emailtpl.WeeklyDigest, Week: date, Data: raw, Start: now, PerMinute: perMinute,
	})
	if err != nil {
		return 0, "", err
	}
	return queued, "", repos.SetDigestRecipients(ctx, tx, date, queued)
}

// issueData is what an issue sent now would hold: what happened since the last
// issue, but never more than two weeks. empty means there is nothing to send.
func (s *NewsletterService) issueData(ctx context.Context, db repos.DBTX, now time.Time) (data map[string]string, empty bool, err error) {
	utc := now.UTC()
	since := now.AddDate(0, 0, -7)
	prev, err := repos.PreviousDigestCutoff(ctx, db, utc.Format(time.DateOnly))
	if err != nil {
		return nil, false, err
	}
	if prev != nil && prev.After(now.AddDate(0, 0, -14)) {
		since = *prev
	}
	return s.digestData(ctx, db, utc, since, now)
}

// digestData builds the issue everyone receives, from the anonymous view only.
func (s *NewsletterService) digestData(ctx context.Context, db repos.DBTX, utc, since, until time.Time) (map[string]string, bool, error) {
	ids, err := repos.DigestListingIDs(ctx, db, since, until, weeklyDigestListings)
	if err != nil {
		return nil, false, err
	}
	cards, err := repos.ListingSummariesByID(ctx, db, ids)
	if err != nil {
		return nil, false, err
	}
	byID := map[string]models.ListingSummary{}
	for _, c := range cards {
		byID[c.ID.String()] = c
	}
	listings := []string{}
	for _, id := range ids { // keep the ranking
		if c, ok := byID[id.String()]; ok {
			listings = append(listings, s.digestListing(c))
		}
	}

	sales, err := repos.SoldSales(ctx, db, "", 50)
	if err != nil {
		return nil, false, err
	}
	sold := []string{}
	for _, sale := range sales {
		if len(sold) < weeklyDigestSales && sale.CompletedOn.After(since) && !sale.CompletedOn.After(until) {
			sold = append(sold, s.digestSale(sale))
		}
	}
	if len(listings) == 0 && len(sold) == 0 {
		return nil, true, nil
	}

	data := map[string]string{
		"Listings": strings.Join(listings, "\n\n"),
		"Sold":     strings.Join(sold, "\n\n"),
		"Guide":    "Read our guides:\n" + s.origin + "/guides",
		"Path":     "/?src=email",
	}
	if len(listings) == 0 {
		data["Listings"] = "No new listings this week."
	}
	if len(sold) == 0 {
		data["Sold"] = "No sales to report this week."
	}
	if n := len(s.guides); n > 0 {
		// A different guide each week, cycling through them all.
		g := s.guides[int(utc.Unix()/int64((7*24*time.Hour)/time.Second))%n]
		data["Guide"] = g.Title + "\n" + g.Description + "\n" + s.origin + "/guides/" + g.Slug
	}
	return data, false, nil
}

// digestListing is one listing's block. A listing behind an NDA appears by
// category and figures only: no name, tagline or name-bearing address.
func (s *NewsletterService) digestListing(c models.ListingSummary) string {
	title, path := c.Name+": "+c.Tagline, c.Path
	if c.NDARequired {
		title = "Confidential " + models.AssetNounOr(c.AssetType, "listing") + " · " + models.CategoryLabel(c.Category)
		path = models.ListingPathFor(c.AssetType, c.ID, "", true)
	}
	parts := append([]string{formatMoneyIn(c.PriceNow(), c.Currency)}, channelFacts(c)...)
	if c.MRRCents != nil && *c.MRRCents > 0 {
		parts = append(parts, "MRR "+formatMoneyIn(*c.MRRCents, c.Currency))
	}
	if c.AgeMonths > 0 {
		parts = append(parts, fmt.Sprintf("%d months old", c.AgeMonths))
	}
	if c.RevenueVerified {
		parts = append(parts, "verified revenue")
	}
	return title + "\n" + strings.Join(parts, " · ") + "\n" + s.origin + path + "?src=email"
}

func (s *NewsletterService) digestSale(sale models.SoldSale) string {
	title := sale.CategoryLabel + " " + models.AssetNounOr(sale.AssetType, "business")
	if sale.Name != nil {
		title = *sale.Name
	}
	parts := []string{title}
	if sale.PriceCents != nil {
		parts = append(parts, formatMoneyIn(*sale.PriceCents, sale.Currency))
	} else if sale.PriceBand != "" {
		parts = append(parts, sale.PriceBand)
	}
	if sale.MultipleX100 != nil {
		parts = append(parts, fmt.Sprintf("%d.%d× ARR", *sale.MultipleX100/100, (*sale.MultipleX100%100)/10))
	}
	return strings.Join(parts, " · ") + "\n" + s.origin + "/sold/" + sale.ID.String()
}

// formatMoneyIn renders cents in a listing's currency: "$12,500" or "EUR 12,500".
func formatMoneyIn(cents int64, currency string) string {
	amount := formatUSD(cents)
	if currency == "" || slices.Contains([]string{"USD", "usd"}, currency) {
		return amount
	}
	return strings.ToUpper(currency) + " " + strings.TrimPrefix(amount, "$")
}
