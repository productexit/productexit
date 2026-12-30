package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	// maxSavedSearches is an abuse cap on members' "unlimited" saved searches.
	maxSavedSearches   = 200
	digestHour         = 9
	digestListingLimit = 10
	watchEmailInterval = time.Hour
)

// Watch event kinds, as stored in watch_events.
const (
	WatchPriceDrop      = "price_drop"
	WatchAuctionStarted = "auction_started"
	WatchAuction24h     = "auction_24h"
	WatchAuction1h      = "auction_1h"
	WatchUnderOffer     = "under_offer"
	WatchSold           = "sold"
	WatchPublished      = "published"
	WatchNewMetrics     = "new_metrics"
)

// WatchService runs the watchlist, saved searches and their alerts.
type WatchService struct {
	pool      *pgxpool.Pool
	logger    *slog.Logger
	webOrigin string
}

// NewWatchService creates a WatchService. webOrigin builds links in emails.
func NewWatchService(pool *pgxpool.Pool, logger *slog.Logger, webOrigin string) *WatchService {
	return &WatchService{pool: pool, logger: logger, webOrigin: strings.TrimRight(webOrigin, "/")}
}

// ---- watching ----

func (s *WatchService) watchable(ctx context.Context, tx repos.DBTX, userID, listingID uuid.UUID) error {
	l, err := repos.LockListingModeration(ctx, tx, listingID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(l.Status)) {
		return errListingNotFound
	}
	if err != nil {
		return err
	}
	if l.SellerID == userID {
		return apierr.Forbidden("You can't watch your own listing.")
	}
	return nil
}

// Watch adds a listing to the user's watchlist. Idempotent.
func (s *WatchService) Watch(ctx context.Context, userID, listingID uuid.UUID) error {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.watchable(ctx, tx, userID, listingID); err != nil {
			return err
		}
		if err := checkWatchlistLimit(ctx, tx, userID, listingID); err != nil {
			return err
		}
		return repos.Watch(ctx, tx, userID, listingID)
	})
}

// checkWatchlistLimit refuses a new watch past the free limit. Watching a
// listing again is fine, and a lapsed member keeps what they have.
func checkWatchlistLimit(ctx context.Context, tx repos.DBTX, userID, listingID uuid.UUID) error {
	if member, err := isMember(ctx, tx, &userID); err != nil || member {
		return err
	}
	// Serialise a person's watches so the limit can't be beaten by two at once.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return err
	}
	if on, err := repos.IsWatching(ctx, tx, userID, listingID); err != nil || on {
		return err
	}
	limit, err := freeLimit(ctx, tx, "free_watchlist_limit", 25)
	if err != nil {
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM watchlist WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return membershipRequired(fmt.Sprintf("The free plan watches up to %d listings. Upgrade to Pro for an unlimited watchlist, or remove one.", limit))
	}
	return nil
}

// Unwatch removes a listing from the watchlist. Idempotent, and open to any signed-in user.
func (s *WatchService) Unwatch(ctx context.Context, userID, listingID uuid.UUID) error {
	return repos.Unwatch(ctx, s.pool, userID, listingID)
}

// Watchlist returns the user's watched listings with their current status.
func (s *WatchService) Watchlist(ctx context.Context, userID uuid.UUID) ([]models.ListingSummary, error) {
	return repos.WatchedListings(ctx, s.pool, userID)
}

// notifyWatchers records an event for everyone watching a listing and puts a
// notification in their bell at once. The email comes later, batched. key makes
// the event once-only per watcher. Call it inside the transaction that caused it.
func notifyWatchers(ctx context.Context, tx repos.DBTX, listingID uuid.UUID, kind, detail, key string) error {
	watchers, err := repos.Watchers(ctx, tx, listingID)
	if err != nil {
		return err
	}
	for _, uid := range watchers {
		detail := detail
		if kind == WatchNewMetrics {
			// Never reveal figures, and say less to a watcher the NDA hides them from.
			hidden, err := repos.FinancialsHiddenFor(ctx, tx, listingID, uid)
			if err != nil {
				return err
			}
			if hidden {
				detail = "generic"
			}
		}
		fresh, err := repos.InsertWatchEvent(ctx, tx, uid, listingID, kind, detail, listingID.String()+":"+key)
		if err != nil {
			return err
		}
		if !fresh {
			continue
		}
		name, err := shownName(ctx, tx, listingID, uid)
		if err != nil {
			return err
		}
		if err := repos.InsertNotification(ctx, tx, repos.NewNotification{
			UserID: uid, Kind: "watchlist_" + kind, Title: watchEventTitle(kind, name, detail), Link: listingPath(listingID),
		}); err != nil {
			return err
		}
	}
	return nil
}

func watchEventTitle(kind, name, detail string) string {
	switch kind {
	case WatchPriceDrop:
		return name + ": price dropped" + withDetail(detail)
	case WatchAuctionStarted:
		return name + ": the auction has started"
	case WatchAuction24h:
		return name + ": the auction ends in 24 hours"
	case WatchAuction1h:
		return name + ": the auction ends in 1 hour"
	case WatchUnderOffer:
		return name + " is now under offer"
	case WatchSold:
		return name + " was sold"
	case WatchPublished:
		return name + " is back on the market"
	case WatchNewMetrics:
		if detail == "generic" {
			return name + " has updated metrics"
		}
		return name + " has new verified metrics"
	}
	return name + " changed"
}

func withDetail(d string) string {
	if d == "" {
		return ""
	}
	return " (" + d + ")"
}

// ---- saved searches ----

// SavedSearch is a saved set of marketplace filters.
type SavedSearch struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	Query          json.RawMessage `json:"query"`
	AlertFrequency string          `json:"alertFrequency"`
	// Paused is true for a search beyond the free limit: kept, but not alerting
	// until the owner is a Pro buyer or deletes older ones.
	Paused        bool       `json:"paused"`
	LastAlertedAt *time.Time `json:"lastAlertedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

func savedFrom(r repos.SavedSearchRow) SavedSearch {
	return SavedSearch{ID: r.ID, Name: r.Name, Query: r.Query, AlertFrequency: r.AlertFrequency, LastAlertedAt: r.LastAlertedAt, CreatedAt: r.CreatedAt}
}

var alertFrequencies = []string{"instant", "daily", "weekly", "off"}

var errInstantAlerts = membershipRequired("Instant alerts are a Pro buyer benefit. Choose daily or weekly.")

// searchQuery is a saved search's filters, named like GET /listings' parameters.
type searchQuery struct {
	Q               string   `json:"q,omitempty"`
	Category        []string `json:"category,omitempty"`
	BillingModel    []string `json:"billingModel,omitempty"`
	AssetType       []string `json:"assetType,omitempty"`
	Stage           string   `json:"stage,omitempty"`
	ListingType     string   `json:"listingType,omitempty"`
	TechStack       []string `json:"techStack,omitempty"`
	MinPriceCents   int64    `json:"minPriceCents,omitempty"`
	MaxPriceCents   int64    `json:"maxPriceCents,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	RevenueVerified bool     `json:"revenueVerified,omitempty"`
	CodeScanPassed  bool     `json:"codeScanPassed,omitempty"`
	MaxChurnBps     *int     `json:"maxChurnBps,omitempty"`
	MinNRRBps       *int     `json:"minNrrBps,omitempty"`
	MinGrowthBps    *int     `json:"minGrowthBps,omitempty"`
	MinMarginBps    *int     `json:"minMarginBps,omitempty"`
}

// parseSearch validates a saved query with the marketplace's own validator and
// returns it in canonical form together with the filter it means.
func parseSearch(raw json.RawMessage) (json.RawMessage, repos.ListingFilter, error) {
	var q searchQuery
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return nil, repos.ListingFilter{}, apierr.Validation("The search has an option the marketplace doesn't know: " + err.Error())
	}
	f, err := NormalizeListingFilter(repos.ListingFilter{
		Query: q.Q, Categories: q.Category, BillingModels: q.BillingModel, AssetTypes: q.AssetType, Stage: q.Stage, ListingType: q.ListingType,
		TechStack: q.TechStack, MinPriceCents: q.MinPriceCents, MaxPriceCents: q.MaxPriceCents, Currency: q.Currency,
		RevenueVerified: q.RevenueVerified, CodeScanPassed: q.CodeScanPassed,
		MaxChurnBps: q.MaxChurnBps, MinNRRBps: q.MinNRRBps, MinGrowthBps: q.MinGrowthBps, MinMarginBps: q.MinMarginBps,
	})
	if err != nil {
		return nil, f, err
	}
	canonical, err := json.Marshal(searchQuery{
		Q: f.Query, Category: f.Categories, BillingModel: f.BillingModels, AssetType: f.AssetTypes, Stage: f.Stage, ListingType: f.ListingType,
		TechStack: f.TechStack, MinPriceCents: f.MinPriceCents, MaxPriceCents: f.MaxPriceCents, Currency: f.Currency,
		RevenueVerified: f.RevenueVerified, CodeScanPassed: f.CodeScanPassed,
		MaxChurnBps: f.MaxChurnBps, MinNRRBps: f.MinNRRBps, MinGrowthBps: f.MinGrowthBps, MinMarginBps: f.MinMarginBps,
	})
	return canonical, f, err
}

// pausedSearches returns the ids of a person's searches beyond the free limit.
// The oldest keep running; nothing is deleted, and membership resumes them all.
func (s *WatchService) pausedSearches(ctx context.Context, db repos.DBTX, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	if member, err := isMember(ctx, db, &userID); err != nil || member {
		return nil, err
	}
	limit, err := freeLimit(ctx, db, "free_saved_search_limit", 3)
	if err != nil {
		return nil, err
	}
	rows, err := repos.SavedSearchesFor(ctx, db, userID) // newest first
	if err != nil {
		return nil, err
	}
	paused := map[uuid.UUID]bool{}
	for i := 0; i < len(rows)-limit; i++ {
		paused[rows[i].ID] = true
	}
	return paused, nil
}

// SavedSearches lists the user's saved searches.
func (s *WatchService) SavedSearches(ctx context.Context, userID uuid.UUID) ([]SavedSearch, error) {
	rows, err := repos.SavedSearchesFor(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	paused, err := s.pausedSearches(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	out := make([]SavedSearch, 0, len(rows))
	for _, r := range rows {
		search := savedFrom(r)
		search.Paused = paused[r.ID]
		out = append(out, search)
	}
	return out, nil
}

// SaveSearchInput is a new saved search.
type SaveSearchInput struct {
	Name           string          `json:"name"`
	Query          json.RawMessage `json:"query"`
	AlertFrequency string          `json:"alertFrequency"`
}

// SaveSearch stores a search. The free plan keeps free_saved_search_limit (GET
// /settings' freeSavedSearchLimit; 403 MEMBERSHIP_REQUIRED beyond it), and
// members at most maxSavedSearches (200; 409 beyond it).
func (s *WatchService) SaveSearch(ctx context.Context, userID uuid.UUID, in SaveSearchInput) (SavedSearch, error) {
	name := strings.TrimSpace(in.Name)
	if err := checkLen("Name", name, 1, 100); err != nil {
		return SavedSearch{}, err
	}
	if in.AlertFrequency == "" {
		in.AlertFrequency = "daily"
	}
	member, err := isMember(ctx, s.pool, &userID)
	if err != nil {
		return SavedSearch{}, err
	}
	if in.AlertFrequency == "instant" && !member {
		return SavedSearch{}, errInstantAlerts
	}
	if !slices.Contains(alertFrequencies, in.AlertFrequency) {
		return SavedSearch{}, apierr.Validation("Alerts must be instant, daily, weekly, or off.")
	}
	query, _, err := parseSearch(in.Query)
	if err != nil {
		return SavedSearch{}, err
	}
	var out SavedSearch
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialise a person's saves so the cap can't be beaten by two at once.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		n, err := repos.CountSavedSearches(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !member {
			limit, err := freeLimit(ctx, tx, "free_saved_search_limit", 3)
			if err != nil {
				return err
			}
			if n >= limit {
				return membershipRequired(fmt.Sprintf("The free plan keeps %d saved searches. Upgrade to Pro for unlimited ones, or delete one.", limit))
			}
		}
		if n >= maxSavedSearches {
			return apierr.Conflict(fmt.Sprintf("You can keep at most %d saved searches. Delete one to add another.", maxSavedSearches))
		}
		r, err := repos.InsertSavedSearch(ctx, tx, userID, name, query, in.AlertFrequency)
		out = savedFrom(r)
		return err
	})
	return out, err
}

// UpdateSearchInput edits a saved search. Omitted fields stay as they are.
type UpdateSearchInput struct {
	Name           *string         `json:"name"`
	Query          json.RawMessage `json:"query"`
	AlertFrequency *string         `json:"alertFrequency"`
}

// UpdateSearch renames a search, changes its filters or its alert frequency.
func (s *WatchService) UpdateSearch(ctx context.Context, userID, id uuid.UUID, in UpdateSearchInput) (SavedSearch, error) {
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if err := checkLen("Name", trimmed, 1, 100); err != nil {
			return SavedSearch{}, err
		}
		in.Name = &trimmed
	}
	if in.AlertFrequency != nil && !slices.Contains(alertFrequencies, *in.AlertFrequency) {
		return SavedSearch{}, apierr.Validation("Alerts must be instant, daily, weekly, or off.")
	}
	if in.AlertFrequency != nil && *in.AlertFrequency == "instant" {
		member, err := isMember(ctx, s.pool, &userID)
		if err != nil {
			return SavedSearch{}, err
		}
		if !member {
			return SavedSearch{}, errInstantAlerts
		}
	}
	var query json.RawMessage
	if len(in.Query) > 0 {
		var err error
		if query, _, err = parseSearch(in.Query); err != nil {
			return SavedSearch{}, err
		}
	}
	r, err := repos.UpdateSavedSearch(ctx, s.pool, userID, id, in.Name, query, in.AlertFrequency)
	if errors.Is(err, repos.ErrNotFound) {
		return SavedSearch{}, apierr.NotFound("Saved search not found.")
	}
	if err != nil {
		return SavedSearch{}, err
	}
	paused, err := s.pausedSearches(ctx, s.pool, userID)
	out := savedFrom(r)
	out.Paused = paused[r.ID]
	return out, err
}

// DeleteSearch removes a saved search.
func (s *WatchService) DeleteSearch(ctx context.Context, userID, id uuid.UUID) error {
	err := repos.DeleteSavedSearch(ctx, s.pool, userID, id)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.NotFound("Saved search not found.")
	}
	return err
}

// ---- matching ----

// matchSavedSearches checks a listing that just became visible against every
// saved search with alerts on. While the listing is in early access only
// members are matched; the scheduler calls this again when it turns public.
// Instant searches (members only) email at once; daily and weekly ones collect
// the listing for their digest. A listing alerts a person only once, and never
// its own seller. Searches paused by the free limit are skipped. Run it in the
// transaction that published the listing.
func matchSavedSearches(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) error {
	_, public, sellerID, err := repos.ListingVisibility(ctx, tx, listingID)
	if err != nil {
		return err
	}
	limit, err := freeLimit(ctx, tx, "free_saved_search_limit", 3)
	if err != nil {
		return err
	}
	searches, err := repos.AlertingSearches(ctx, tx, limit, models.BuyerPro)
	if err != nil {
		return err
	}
	for _, ss := range searches {
		if ss.UserID == sellerID || (!public && !ss.Member) {
			continue
		}
		_, filter, err := parseSearch(ss.Query)
		if err != nil {
			slog.WarnContext(ctx, "saved search no longer parses", "search", ss.ID, "err", err)
			continue
		}
		filter.EarlyAccess = true // visibility was decided above
		// Alerts use the same currency conversion as the marketplace, so they agree with it.
		filter, _, err = resolveDisplayFilter(ctx, tx, filter)
		if err != nil {
			slog.WarnContext(ctx, "saved search currency no longer resolves", "search", ss.ID, "err", err)
			continue
		}
		ok, err := repos.ListingMatches(ctx, tx, listingID, filter)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		// Free accounts get daily alerts: an instant search left over from a
		// membership joins the daily digest.
		instant := ss.AlertFrequency == "instant" && ss.Member
		fresh, err := repos.InsertSearchHit(ctx, tx, ss.ID, ss.UserID, listingID, instant)
		if err != nil {
			return err
		}
		if !fresh || !instant {
			continue
		}
		cards, err := repos.ListingSummariesByID(ctx, tx, []uuid.UUID{listingID})
		if err != nil {
			return err
		}
		if len(cards) == 0 {
			continue
		}
		c := cards[0]
		if err := enqueue(ctx, tx, notice{
			userID: ss.UserID, key: emailtpl.SavedSearchMatch, dedupe: ss.ID.String() + ":" + listingID.String(), path: c.Path + "?src=email", // counts as email-alert traffic
			title: "New match for “" + ss.Name + "”: " + c.Name, body: cardSummary(c),
			data: map[string]string{"Listing": c.Name, "Search": ss.Name, "Tagline": c.Tagline, "Price": moneyIn(c.AskingPriceCents, c.Currency).String(), "Summary": cardSummary(c)},
		}); err != nil {
			return err
		}
	}
	if public {
		return repos.MarkPublicMatched(ctx, tx, listingID)
	}
	return nil
}

// matchNewlyPublic alerts free accounts about listings whose early access ended.
func (s *WatchService) matchNewlyPublic(ctx context.Context) error {
	var failed error
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ids, err := repos.NewlyPublicListings(ctx, tx, 100)
		if err != nil {
			return err
		}
		// A listing that fails is rolled back alone and tried again next time.
		failed = safego.Each(ctx, "match newly public listing", ids, func(id uuid.UUID) error {
			return pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error { return matchSavedSearches(ctx, tx, id) })
		})
		return nil
	})
	return errors.Join(err, failed)
}

// channelFacts are what an email says about a channel in place of MRR, from the
// masked card. Its revenue is left out: it is only the seller's word.
func channelFacts(c models.ListingSummary) []string {
	if c.AssetType != models.AssetSocialChannel {
		return nil
	}
	facts := []string{models.AssetNoun(c.AssetType)}
	if c.Channel != nil && c.Channel.Subscribers != nil {
		facts = append(facts, countText(*c.Channel.Subscribers, "subscriber"))
	}
	return facts
}

// countText is "1 subscriber" or "48,200 subscribers".
func countText(n int64, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return groupThousands(n) + " " + noun
}

func cardSummary(c models.ListingSummary) string {
	parts := append([]string{moneyIn(c.AskingPriceCents, c.Currency).String()}, channelFacts(c)...)
	if c.MRRCents != nil && *c.MRRCents > 0 {
		parts = append(parts, "MRR "+moneyIn(*c.MRRCents, c.Currency).String())
	}
	if c.AgeMonths > 0 {
		parts = append(parts, fmt.Sprintf("%d months old", c.AgeMonths))
	}
	return strings.Join(parts, " · ")
}

// ---- scheduled work ----

// RunScheduler runs the periodic jobs until ctx is cancelled: auction
// reminders, batched watchlist emails and the saved-search digests. Every
// instance runs it; the work is idempotent, so they don't conflict.
func (s *WatchService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("watch_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "watch scheduler", func() {
				if err := s.Tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "watch scheduler", "err", err)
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
func (s *WatchService) Tick(ctx context.Context, now time.Time) error {
	// Each job runs even when an earlier one failed.
	var errs []error
	if err := s.matchNewlyPublic(ctx); err != nil {
		errs = append(errs, fmt.Errorf("newly public listings: %w", err))
	}
	if err := s.auctionReminders(ctx); err != nil {
		errs = append(errs, fmt.Errorf("auction reminders: %w", err))
	}
	if err := s.flushWatchEmails(ctx, now); err != nil {
		errs = append(errs, fmt.Errorf("watchlist emails: %w", err))
	}
	if err := s.sendDigests(ctx, now); err != nil {
		errs = append(errs, fmt.Errorf("digests: %w", err))
	}
	return errors.Join(errs...)
}

// auctionReminders tells watchers an auction has 24 hours, then 1 hour, left.
// The event key makes each reminder go out once.
func (s *WatchService) auctionReminders(ctx context.Context) error {
	var errs []error
	for _, w := range []struct {
		within time.Duration
		kind   string
	}{{24 * time.Hour, WatchAuction24h}, {time.Hour, WatchAuction1h}} {
		ids, err := repos.AuctionsEndingWithin(ctx, s.pool, w.within)
		if err != nil {
			return err
		}
		errs = append(errs, safego.Each(ctx, "auction reminder", ids, func(id uuid.UUID) error {
			return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
				return notifyWatchers(ctx, tx, id, w.kind, "", w.kind)
			})
		}))
	}
	return errors.Join(errs...)
}

// flushWatchEmails turns each user's pending watch events into one email, and
// never sends a user more than one watchlist email an hour: extra events wait
// and join the next.
func (s *WatchService) flushWatchEmails(ctx context.Context, now time.Time) error {
	users, err := repos.UsersWithUnsentWatchEvents(ctx, s.pool)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "watchlist email", users, func(uid uuid.UUID) error {
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			recent, err := repos.WatchEmailSince(ctx, tx, uid, now.Add(-watchEmailInterval))
			if err != nil || recent {
				return err
			}
			events, err := repos.UnsentWatchEvents(ctx, tx, uid, 25)
			if err != nil || len(events) == 0 {
				return err
			}
			lines := make([]string, 0, len(events))
			ids := make([]int64, 0, len(events))
			for _, e := range events {
				name, err := shownName(ctx, tx, e.ListingID, uid)
				if err != nil {
					return err
				}
				lines = append(lines, "• "+watchEventTitle(e.Kind, name, e.Detail)+"\n  "+s.webOrigin+listingPath(e.ListingID)+"?src=email")
				ids = append(ids, e.ID)
			}
			if err := enqueueEmailOnly(ctx, tx, emailOnly{
				userID: uid, key: emailtpl.WatchlistUpdate, dedupe: uid.String() + ":" + strconv.FormatInt(ids[0], 10), path: "/watchlist",
				data: map[string]string{"Changes": strings.Join(lines, "\n"), "Count": strconv.Itoa(len(lines))},
			}); err != nil {
				return err
			}
			return repos.MarkWatchEventsEmailed(ctx, tx, ids)
		})
	})
}

// sendDigests emails the daily and weekly saved-search matches once it is past
// 09:00 where the person lives: every day for daily digests, Mondays for weekly
// ones. Waiting for "past 09:00" rather than the exact minute means a restart
// never skips a day.
func (s *WatchService) sendDigests(ctx context.Context, now time.Time) error {
	users, err := repos.UsersWithPendingHits(ctx, s.pool)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "saved-search digest", users, func(uid uuid.UUID) error {
		tz, err := repos.UserTimezone(ctx, s.pool, uid)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.UTC
		}
		local := now.In(loc)
		if local.Hour() < digestHour {
			return nil
		}
		// Members' instant searches never wait; a pending instant hit belongs to a
		// free account, which gets it daily.
		freqs := []string{"daily", "instant"}
		if local.Weekday() == time.Monday {
			freqs = append(freqs, "weekly")
		}
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			key := "saved_search_digest:" + uid.String() + ":" + local.Format("2006-01-02")
			if done, err := repos.DigestSentOn(ctx, tx, key); err != nil || done {
				return err
			}
			hits, err := repos.PendingHitsFor(ctx, tx, uid, freqs)
			if err != nil || len(hits) == 0 {
				return err
			}
			return s.queueDigest(ctx, tx, uid, hits, freqs, key)
		})
	})
}

func (s *WatchService) queueDigest(ctx context.Context, tx pgx.Tx, uid uuid.UUID, hits []repos.PendingDigestHit, freqs []string, key string) error {
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, h := range hits {
		if !seen[h.ListingID] {
			seen[h.ListingID] = true
			ids = append(ids, h.ListingID)
		}
	}
	cards, err := repos.ListingSummariesByID(ctx, tx, ids)
	if err != nil {
		return err
	}
	shown := cards
	if len(shown) > digestListingLimit {
		shown = shown[:digestListingLimit]
	}
	lines := make([]string, 0, len(shown))
	for _, c := range shown {
		lines = append(lines, c.Name+": "+c.Tagline+"\n"+cardSummary(c)+"\n"+s.webOrigin+c.Path+"?src=email")
	}
	more := ""
	if extra := len(cards) - len(shown); extra > 0 {
		more = fmt.Sprintf("…and %d more on the marketplace.", extra)
	}
	if len(cards) > 0 {
		if err := enqueue(ctx, tx, notice{
			userID: uid, key: emailtpl.SavedSearchDigest, dedupe: strings.TrimPrefix(key, "saved_search_digest:"), path: "/account/saved-searches",
			title: fmt.Sprintf("%d new listing(s) match your saved searches", len(cards)), body: shown[0].Name,
			data: map[string]string{"Listings": strings.Join(lines, "\n\n"), "Count": strconv.Itoa(len(cards)), "More": more},
		}); err != nil {
			return err
		}
	}
	// Matches whose listing has since gone are dropped with the rest.
	return repos.MarkHitsAlerted(ctx, tx, uid, freqs)
}

// listingWentLive runs when a listing becomes visible: it checks saved searches
// and tells anyone already watching an auction that it has started. It refuses,
// undoing the caller's transaction, when the owner can't have a listing live.
func listingWentLive(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) error {
	if err := requireSellerCanList(ctx, tx, listingID); err != nil {
		return err
	}
	if err := grantReferralPerk(ctx, tx, listingID, time.Now()); err != nil {
		return err
	}
	var listingType string
	if err := tx.QueryRow(ctx, `SELECT listing_type FROM listings WHERE id = $1`, listingID).Scan(&listingType); err != nil {
		return err
	}
	if listingType == models.ListingTypeAuction {
		if err := notifyWatchers(ctx, tx, listingID, WatchAuctionStarted, "", "auction_started"); err != nil {
			return err
		}
	}
	if err := matchSavedSearches(ctx, tx, listingID); err != nil {
		return err
	}
	if err := computeBuyerMatches(ctx, tx, listingID); err != nil {
		return err
	}
	return alertListingLive(ctx, tx, listingID)
}
