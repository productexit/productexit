package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/facebookpage"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/xposts"
)

const (
	// socialMaxAttempts failed attempts mark a row failed (shown on /admin/social).
	socialMaxAttempts = 6
	// socialFreshness is how recently a listing must have gone public to be
	// posted, so turning the feature on doesn't post the whole marketplace.
	socialFreshness = 48 * time.Hour
	// socialBatch bounds the rows one tick handles.
	socialBatch = 20
	// socialContentVersion is part of content_hash; bump it when the post's
	// fields change.
	socialContentVersion = "social-2"
	// socialLease is how long a worker keeps a claimed row. A publish call
	// that outlasts it is in doubt: the next worker flags it for staff.
	socialLease = 5 * time.Minute
	// xTextLimit and xURLWeight are X's limits: 280 weighted characters, and
	// every link counts as 23.
	xTextLimit = 280
	xURLWeight = 23
	// SocialSource is the ?src= the post's link carries (analytics source social).
	SocialSource = "social_post"
)

// socialBackoff is how long to wait after the nth failed attempt.
func socialBackoff(attempts int) time.Duration {
	switch attempts {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 30 * time.Minute
	default:
		return time.Hour
	}
}

// errSocialGone means the network no longer has the post.
var errSocialGone = errors.New("post no longer exists")

// errSocialInDoubt wraps a publish error after which the post may be live
// anyway: no answer (a timeout, a dropped connection), a gateway error, or a
// success without an id. Such a row is never posted again by itself.
var errSocialInDoubt = errors.New("the post may have been published")

// socialPublishError classifies a failed create call. status is the network's
// HTTP answer (0 for none): a 4xx, a 500 or a 503 means the network refused it
// and nothing was posted, so it is retried; anything else is in doubt.
func socialPublishError(status int, err error) error {
	if (status >= 400 && status < 500) || status == 500 || status == 503 {
		return err
	}
	return fmt.Errorf("%w: %w", errSocialInDoubt, err)
}

// socialPost is what a network publishes. Everything comes from the anonymous
// masked view of the listing.
type socialPost struct {
	Detail models.ListingDetail
	Link   string // absolute, with ?src=social_post
	// Image draws the post's card (SEOService.SocialCard: MRR only when it
	// may be claimed), uploaded to the network as bytes.
	Image func(context.Context) ([]byte, error)
}

// socialNetwork publishes and deletes posts on one of Product Exit's accounts.
// publish wraps an error after which the post may be live in errSocialInDoubt.
type socialNetwork interface {
	publish(ctx context.Context, p socialPost) (externalID, url string, err error)
	remove(ctx context.Context, externalID string) error
}

type facebookNetwork struct{ c *facebookpage.Client }

func (f facebookNetwork) publish(ctx context.Context, p socialPost) (string, string, error) {
	img, err := p.Image(ctx)
	if err != nil {
		return "", "", fmt.Errorf("listing card: %w", err)
	}
	post, err := f.c.PostPhoto(ctx, img, socialText(p.Detail, p.Link, 0))
	if err != nil {
		return "", "", socialPublishError(facebookpage.StatusOf(err), err)
	}
	return post.ID, post.URL, nil
}

func (f facebookNetwork) remove(ctx context.Context, id string) error {
	err := f.c.Delete(ctx, id)
	if errors.Is(err, facebookpage.ErrGone) {
		return errSocialGone
	}
	return err
}

type xNetwork struct{ c *xposts.Client }

func (x xNetwork) publish(ctx context.Context, p socialPost) (string, string, error) {
	img, err := p.Image(ctx)
	if err != nil {
		return "", "", fmt.Errorf("listing card: %w", err)
	}
	// An uploaded image that is never used posts nothing: a failure here is
	// a plain one.
	media, err := x.c.UploadImage(ctx, img)
	if err != nil {
		return "", "", err
	}
	post, err := x.c.CreatePost(ctx, socialText(p.Detail, p.Link, xTextLimit), []string{media})
	if err != nil {
		return "", "", socialPublishError(xposts.StatusOf(err), err)
	}
	return post.ID, post.URL, nil
}

func (x xNetwork) remove(ctx context.Context, id string) error {
	err := x.c.Delete(ctx, id)
	if errors.Is(err, xposts.ErrGone) {
		return errSocialGone
	}
	return err
}

// SocialService posts new public listings to Product Exit's own Facebook Page
// and X account, and takes posts down when a listing is removed or its NDA
// mask tightens (epic 32 phase A).
type SocialService struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	settings Settings
	listings *ListingService
	seo      *SEOService
	origin   string
	fbBase   string
	xBase    string
	// override replaces the networks built from settings, and config the
	// stored setting (tests).
	override map[string]socialNetwork
	config   *models.SocialAutopost
	// detail replaces listings.Detail (tests).
	detail func(ctx context.Context, id uuid.UUID) (models.ListingDetail, error)
}

// listingDetail is the anonymous masked view of a listing.
func (s *SocialService) listingDetail(ctx context.Context, id uuid.UUID) (models.ListingDetail, error) {
	if s.detail != nil {
		return s.detail(ctx, id)
	}
	return s.listings.Detail(ctx, id, nil)
}

// NewSocialService builds the service. settings holds the networks' credentials.
func NewSocialService(pool *pgxpool.Pool, logger *slog.Logger, settings Settings, listings *ListingService, seo *SEOService, origin string) *SocialService {
	if logger == nil {
		logger = slog.Default()
	}
	return &SocialService{pool: pool, logger: logger, settings: settings, listings: listings, seo: seo,
		origin: strings.TrimRight(origin, "/")}
}

// WithNetworkBases points the clients at other servers (tests).
func (s *SocialService) WithNetworkBases(facebook, x string) *SocialService {
	s.fbBase, s.xBase = facebook, x
	return s
}

func (s *SocialService) get(key string) string {
	if s.settings == nil {
		return ""
	}
	return strings.TrimSpace(s.settings.Get(key))
}

// network returns a client for a network whose credentials are all set, else nil.
func (s *SocialService) network(name string) socialNetwork {
	if s.override != nil {
		return s.override[name]
	}
	switch name {
	case models.SocialFacebookPage:
		page, token := s.get("META_PAGE_ID"), s.get("META_PAGE_ACCESS_TOKEN")
		if page == "" || token == "" {
			return nil
		}
		return facebookNetwork{facebookpage.New(s.fbBase, page, token, s.get("META_APP_SECRET"))}
	case models.SocialX:
		creds := xposts.Credentials{APIKey: s.get("X_API_KEY"), APISecret: s.get("X_API_SECRET"),
			AccessToken: s.get("X_ACCESS_TOKEN"), AccessSecret: s.get("X_ACCESS_SECRET")}
		if creds.APIKey == "" || creds.APISecret == "" || creds.AccessToken == "" || creds.AccessSecret == "" {
			return nil
		}
		return xNetwork{xposts.New(s.xBase, creds)}
	}
	return nil
}

// loadSocialConfig reads platform_settings.social_autopost. Missing means off;
// unknown networks and plans are dropped.
func loadSocialConfig(ctx context.Context, db repos.DBTX) (models.SocialAutopost, error) {
	var cfg models.SocialAutopost
	err := repos.GetSetting(ctx, db, "social_autopost", &cfg)
	if errors.Is(err, repos.ErrNotFound) {
		return models.SocialAutopost{Networks: []string{}, Plans: []string{}}, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("social_autopost: %w", err)
	}
	networks, plans := []string{}, []string{}
	for _, n := range cfg.Networks {
		if slices.Contains(models.SocialNetworks, n) && !slices.Contains(networks, n) {
			networks = append(networks, n)
		}
	}
	for _, p := range cfg.Plans {
		if slices.Contains([]string{models.PlanBasic, models.PlanPlus, models.PlanPremium}, p) && !slices.Contains(plans, p) {
			plans = append(plans, p)
		}
	}
	cfg.Networks, cfg.Plans = networks, plans
	return cfg, nil
}

// Posting says where a seller's listing is or would be posted, for the Studio
// opt-out: the networks switched on in the setting whose credentials are all
// set, kept only when the listing's plan qualifies (a draft hasn't chosen one
// yet, so it keeps them and the plans list says which qualify), plus networks
// the listing already has a live post on, since opting out takes those down.
// Nil means nothing will be posted, so there is nothing to opt out of.
func (s *SocialService) Posting(ctx context.Context, l models.StudioListing) (*models.SocialPosting, error) {
	cfg, err := loadSocialConfig(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if s.config != nil {
		cfg = *s.config
	}
	networks := []string{}
	planOK := l.Status == models.ListingDraft || len(cfg.Plans) == 0 || slices.Contains(cfg.Plans, l.Plan)
	if cfg.Enabled && planOK {
		for _, n := range models.SocialNetworks {
			if slices.Contains(cfg.Networks, n) && s.network(n) != nil {
				networks = append(networks, n)
			}
		}
	}
	live, err := repos.LiveSocialNetworks(ctx, s.pool, l.ID)
	if err != nil {
		return nil, err
	}
	for _, n := range models.SocialNetworks {
		if slices.Contains(live, n) && !slices.Contains(networks, n) {
			networks = append(networks, n)
		}
	}
	if len(networks) == 0 {
		return nil, nil
	}
	slices.SortFunc(networks, func(a, b string) int {
		return slices.Index(models.SocialNetworks, a) - slices.Index(models.SocialNetworks, b)
	})
	return &models.SocialPosting{Networks: networks, Plans: nonNilStrings(cfg.Plans)}, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// RunPoster posts and deletes until ctx is cancelled. Every instance runs it;
// rows are claimed with SKIP LOCKED and enqueued with ON CONFLICT DO NOTHING.
func (s *SocialService) RunPoster(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("social_poster", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "social poster", func() {
				if err := s.tick(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "social poster", "err", err)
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

// tick does one round: queue new listings, compare live posts with tightened
// masks, then post and delete what is due. only limits it to some listings
// (tests); nil means all.
func (s *SocialService) tick(ctx context.Context, only []uuid.UUID) error {
	cfg, err := loadSocialConfig(ctx, s.pool)
	if err != nil {
		return err
	}
	if s.config != nil {
		cfg = *s.config
	}
	var post, del []string
	for _, n := range models.SocialNetworks {
		if s.network(n) == nil {
			continue
		}
		del = append(del, n)
		if cfg.Enabled && slices.Contains(cfg.Networks, n) {
			post = append(post, n)
		}
	}
	if _, err := repos.EnqueueSocialPosts(ctx, s.pool, post, cfg.Plans, socialFreshness, only); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	if err := s.checkMasks(ctx, only); err != nil {
		return fmt.Errorf("mask check: %w", err)
	}
	for range socialBatch {
		found, err := s.processOne(ctx, cfg, post, del, only)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
	}
	return nil
}

// checkMasks requests deletion of live posts that showed something the
// listing no longer allows: a section the NDA now hides, or a revenue claim
// that is no longer verified. Plain edits keep the post. Each post is
// compared on its own: one that fails (or panics) is logged, counted and
// backed off, and the rest are still compared.
func (s *SocialService) checkMasks(ctx context.Context, only []uuid.UUID) error {
	candidates, err := repos.SocialMaskCandidates(ctx, s.pool, only, 100)
	if err != nil {
		return err
	}
	for _, c := range candidates {
		err := safego.Call(ctx, "social mask check "+c.ID.String(), func() error { return s.checkMask(ctx, c) })
		if err == nil || ctx.Err() != nil {
			continue
		}
		metrics.Fail(ctx, err)
		s.logger.WarnContext(ctx, "social mask check failed", "post", c.ID, "listing", c.ListingID, "err", err)
		if derr := repos.DeferSocialCheck(ctx, s.pool, c.ID, truncateRunes(err.Error(), 500), socialBackoff(c.Attempts+1)); derr != nil {
			return derr
		}
	}
	return nil
}

func (s *SocialService) checkMask(ctx context.Context, c repos.SocialMaskCandidate) error {
	reason := ""
	d, err := s.listingDetail(ctx, c.ListingID)
	var ae *apierr.Error
	switch {
	case errors.As(err, &ae) && ae.Status == 404:
		// Not visible any more: removal already asked for the deletion.
	case err != nil:
		return err
	default:
		if hash, _ := socialFingerprint(d); hash != c.ContentHash {
			reason = socialTightened(c.Shown, d)
		}
	}
	return repos.MarkSocialChecked(ctx, s.pool, c.ID, reason)
}

// socialTightened says why a post that showed shown must come down now, or
// "" when it may stay.
func socialTightened(shown []string, d models.ListingDetail) string {
	for _, section := range shown {
		switch {
		case section == repos.SocialShownRevenue:
			if !revenueVerified(d) {
				return "the listing's revenue is no longer verified"
			}
		case d.NDASettings.Hides(section):
			return "the listing's " + section + " became confidential"
		case section == models.NDASectionFinancials && socialCardMRR(d) == nil:
			// The card showed a verified MRR figure the listing no longer
			// supports (as for ads).
			return "the listing's revenue figure is no longer verified"
		}
	}
	return ""
}

// processOne leases one due row and handles it with no transaction open
// across a network call. found is false when none is due.
func (s *SocialService) processOne(ctx context.Context, cfg models.SocialAutopost, post, del []string, only []uuid.UUID) (found bool, err error) {
	if len(post) == 0 && len(del) == 0 {
		return false, nil
	}
	job, err := repos.ClaimSocialJob(ctx, s.pool, post, del, only, socialLease)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var attempt *uuid.UUID
	if err := safego.Call(ctx, "social post "+job.ID.String(), func() error { return s.handle(ctx, cfg, job, &attempt) }); err != nil {
		save := context.WithoutCancel(ctx)
		if attempt != nil {
			// A panic or a database error once the publish attempt began:
			// the post may be live, so it is never retried by itself.
			metrics.Fail(ctx, err)
			s.logger.WarnContext(ctx, "social post in doubt", "post", job.ID, "network", job.Network, "err", err)
			return true, repos.MarkSocialInDoubt(save, s.pool, job.ID, *attempt,
				truncateRunes(errSocialInDoubt.Error()+": "+err.Error(), 500))
		}
		// A panic or a database error before any post: count the attempt so
		// the row backs off instead of blocking the queue.
		if ferr := s.recordFailure(save, job, nil, err); ferr != nil {
			return true, ferr
		}
	}
	return true, nil
}

// handle works on a leased job. *attempt is set once a publish attempt is
// recorded, so an error returned after that (a panic, a failed write) leaves
// the row in doubt rather than retried.
func (s *SocialService) handle(ctx context.Context, cfg models.SocialAutopost, job repos.SocialJob, attempt **uuid.UUID) error {
	if job.PublishAttempt != nil {
		// An earlier attempt never saved its result (a crash, a lost save, a
		// call that outlived its lease): the post may be live. Posting is at
		// most once, so staff decide.
		err := fmt.Errorf("%w: the attempt started but its result was never saved; check the %s page before retrying",
			errSocialInDoubt, job.Network)
		metrics.Fail(ctx, err)
		s.logger.WarnContext(ctx, "social post in doubt", "post", job.ID, "network", job.Network)
		return repos.MarkSocialInDoubt(ctx, s.pool, job.ID, *job.PublishAttempt, err.Error())
	}
	net := s.network(job.Network)
	if net == nil {
		return errors.New(job.Network + " is not configured")
	}
	if job.Delete {
		err := net.remove(ctx, job.ExternalID)
		if err == nil || errors.Is(err, errSocialGone) {
			return repos.MarkSocialDeleted(context.WithoutCancel(ctx), s.pool, job.ID, job.LeaseUntil)
		}
		return s.recordFailure(context.WithoutCancel(ctx), job, nil, err)
	}

	if job.ListingID == nil {
		return repos.SkipLeasedSocialPost(ctx, s.pool, job.ID, job.LeaseUntil, "listing deleted")
	}
	ok, err := repos.SocialListingEligible(ctx, s.pool, *job.ListingID, cfg.Plans)
	if err != nil {
		return err
	}
	if !ok {
		return repos.SkipLeasedSocialPost(ctx, s.pool, job.ID, job.LeaseUntil, "no longer eligible")
	}
	// The masked anonymous view, as SEO and the OG card use: never raw rows.
	d, err := s.listingDetail(ctx, *job.ListingID)
	var ae *apierr.Error
	if errors.As(err, &ae) && ae.Status == 404 {
		return repos.SkipLeasedSocialPost(ctx, s.pool, job.ID, job.LeaseUntil, "not public")
	}
	if err != nil {
		return err
	}
	if d.Status != models.ListingPublished || d.EarlyAccessUntil != nil {
		return repos.SkipLeasedSocialPost(ctx, s.pool, job.ID, job.LeaseUntil, "not public")
	}
	p := s.postFor(d)
	// Draw the card first: a failure here posted nothing, so it is retried.
	img, err := p.Image(ctx)
	if err != nil {
		return fmt.Errorf("listing card: %w", err)
	}
	p.Image = func(context.Context) ([]byte, error) { return img, nil }
	id := uuid.New()
	started, err := repos.BeginSocialPublish(ctx, s.pool, job.ID, job.LeaseUntil, id)
	if err != nil || !started {
		return err // !started: the lease was lost or the row was cancelled
	}
	*attempt = &id
	externalID, url, err := net.publish(ctx, p)
	save := context.WithoutCancel(ctx)
	if errors.Is(err, errSocialInDoubt) {
		metrics.Fail(ctx, err)
		s.logger.WarnContext(ctx, "social post in doubt", "post", job.ID, "network", job.Network, "err", err)
		return repos.MarkSocialInDoubt(save, s.pool, job.ID, id, truncateRunes(err.Error(), 500))
	}
	if err != nil {
		return s.recordFailure(save, job, &id, err)
	}
	hash, shown := socialFingerprint(d)
	var saved bool
	for try := range 3 {
		if saved, err = repos.MarkSocialPosted(save, s.pool, job.ID, id, externalID, url, hash, shown); err == nil {
			break
		}
		if try < 2 {
			time.Sleep(time.Duration(try+1) * 500 * time.Millisecond)
		}
	}
	if err != nil || !saved {
		// Live on the network but not recorded. The row keeps its attempt,
		// so the next worker flags it in doubt rather than posting again.
		if err == nil {
			err = errors.New("the attempt was replaced (staff retried it)")
		}
		err = fmt.Errorf("posted %s (%s) but could not record it: %w", externalID, url, err)
		metrics.Fail(ctx, err)
		s.logger.ErrorContext(ctx, "social post not recorded", "post", job.ID, "network", job.Network,
			"externalId", externalID, "url", url, "err", err)
	}
	return nil
}

func (s *SocialService) postFor(d models.ListingDetail) socialPost {
	return socialPost{
		Detail: d,
		Link:   s.origin + d.Path + "?src=" + SocialSource,
		Image: func(ctx context.Context) ([]byte, error) {
			if s.seo == nil {
				return nil, errors.New("no card renderer")
			}
			return s.seo.SocialCard(ctx, d)
		},
	}
}

// recordFailure counts a failed attempt and schedules the next, or marks the
// row failed after socialMaxAttempts. attempt is the publish attempt that
// failed, if one started.
func (s *SocialService) recordFailure(ctx context.Context, job repos.SocialJob, attempt *uuid.UUID, cause error) error {
	metrics.Fail(ctx, cause)
	s.logger.WarnContext(ctx, "social post attempt failed", "post", job.ID, "network", job.Network, "delete", job.Delete, "err", cause)
	attempts := job.Attempts + 1
	var retryIn *time.Duration
	if attempts < socialMaxAttempts {
		wait := socialBackoff(attempts)
		retryIn = &wait
	}
	return repos.RecordSocialFailure(ctx, s.pool, job.ID, job.LeaseUntil, attempt, truncateRunes(cause.Error(), 500), retryIn)
}

// socialCardMRR is the MRR a social card may show: as in ads, only when
// revenue may be claimed (verified, financials not masked) and the newest
// month came from a connector. nil otherwise.
func socialCardMRR(d models.ListingDetail) *int64 {
	m := d.Metrics.MRRCents
	if m == nil || *m <= 0 || !revenueClaimAllowed(d) || !connectorRevenueSource(d.Metrics.RevenueSource) {
		return nil
	}
	return m
}

// socialCardDetail is d as the social card draws it: without an MRR figure
// that may not be claimed.
func socialCardDetail(d models.ListingDetail) models.ListingDetail {
	d.Metrics.MRRCents = socialCardMRR(d)
	return d
}

// revenueVerified reports whether the listing's revenue verification passed
// (the "Revenue verified" badge in a post's text).
func revenueVerified(d models.ListingDetail) bool {
	for _, v := range d.Verifications {
		if v.Kind == models.VerificationRevenue && v.Status == "passed" {
			return true
		}
	}
	return false
}

// socialFingerprint hashes the masked fields a post (text and card) uses, and
// lists what it showed: the NDA sections identity (name, logo, slug) and
// financials (an MRR figure on the card, only when it may be claimed), and
// repos.SocialShownRevenue for a revenue claim (the "Revenue verified" badge
// or that figure), so a withdrawn verification takes the post down.
func socialFingerprint(d models.ListingDetail) (string, []string) {
	sum := sha256.New()
	mrr := int64(-1)
	if m := socialCardMRR(d); m != nil {
		mrr = *m
	}
	_, _ = fmt.Fprint(sum, socialContentVersion, "|", d.Name, "|", d.Tagline, "|", d.Category, "|", d.Stage, "|",
		d.ListingType, "|", d.AskingPriceCents, "|", d.Currency, "|", d.Path, "|", d.LogoURL != "", "|", mrr)
	for _, v := range d.Verifications {
		if v.Status == "passed" {
			_, _ = fmt.Fprint(sum, "|", v.Kind)
		}
	}
	shown := []string{}
	if !d.NDASettings.Hides(models.NDASectionIdentity) {
		shown = append(shown, models.NDASectionIdentity)
	}
	if mrr > 0 {
		shown = append(shown, models.NDASectionFinancials)
	}
	if revenueVerified(d) || mrr > 0 {
		shown = append(shown, repos.SocialShownRevenue)
	}
	return hex.EncodeToString(sum.Sum(nil)), shown
}

// socialName is the listing's name, or the generic phrase while its identity is hidden.
func socialName(d models.ListingDetail) string {
	if d.Name == "" || d.Name == models.ConfidentialName || d.NDASettings.Hides(models.NDASectionIdentity) {
		return "A SaaS business in " + models.CategoryLabel(d.Category)
	}
	return d.Name
}

// socialText is the post text: name (or the generic phrase), tagline,
// category and price, passed verifications, and the link. limit > 0 is X's
// weighted limit: the tagline is cut first, then the badges, then the name;
// the link never is.
func socialText(d models.ListingDetail, link string, limit int) string {
	name := socialName(d)
	tagline := strings.TrimSpace(d.Tagline)
	askLabel := "Asking"
	if d.ListingType == models.ListingTypeAuction {
		askLabel = "Starting bid"
	}
	priceLine := models.CategoryLabel(d.Category) + " · " + askLabel + " " + moneyText(d.AskingPriceCents, d.Currency)
	var badges []string
	for _, v := range d.Verifications {
		if v.Status == "passed" {
			badges = append(badges, verificationText(v.Kind))
		}
	}
	badgeLine := strings.Join(badges, " · ")

	build := func() string {
		lines := []string{"For sale on Product Exit: " + name}
		if tagline != "" {
			lines = append(lines, tagline)
		}
		lines = append(lines, priceLine)
		if badgeLine != "" {
			lines = append(lines, badgeLine)
		}
		return strings.Join(lines, "\n") + "\n\n" + link
	}
	text := build()
	if limit <= 0 {
		return text
	}
	fits := func() bool { return xWeight(build()) <= limit }
	shorten := func(s *string) bool {
		for !fits() && *s != "" {
			r := []rune(strings.TrimSuffix(*s, "…"))
			r = r[:len(r)-1]
			cut := strings.TrimSpace(string(r))
			if cut == "" {
				*s = ""
			} else {
				*s = cut + "…"
			}
		}
		return fits()
	}
	if shorten(&tagline) {
		return build()
	}
	badgeLine = ""
	if fits() {
		return build()
	}
	shorten(&name)
	return build()
}

// linkLike matches what X turns into a link: URLs and bare domains. Matching
// a little too much only makes the text shorter, never too long.
var linkLike = regexp.MustCompile(`(?i)(?:https?://\S+|\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}(?:/\S*)?)`)

// xWeight counts text as X does: each link is 23, most Latin and punctuation
// is 1, everything else (CJK, emoji) is 2.
func xWeight(s string) int {
	n, prev := 0, 0
	for _, loc := range linkLike.FindAllStringIndex(s, -1) {
		n += xWeight0(s[prev:loc[0]]) + xURLWeight
		prev = loc[1]
	}
	return n + xWeight0(s[prev:])
}

func xWeight0(s string) int {
	n := 0
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		switch {
		case r <= 4351, r >= 8192 && r <= 8205, r >= 8208 && r <= 8223, r >= 8242 && r <= 8247:
			n++
		default:
			n += 2
		}
	}
	return n
}

// SocialAdminView is /admin/social: the setting, each network's state and the
// most recent posts.
type SocialAdminView struct {
	Settings models.SocialAutopost       `json:"settings"`
	Networks []models.SocialNetworkState `json:"networks"`
	Posts    []models.AdminSocialPost    `json:"posts"`
}

// AdminView lists recent posts. status filters them (empty: all). The route
// requires staff.
func (s *SocialService) AdminView(ctx context.Context, status string) (SocialAdminView, error) {
	if status != "" && !slices.Contains([]string{models.SocialPending, models.SocialPosted, models.SocialFailed,
		models.SocialDeleted, models.SocialSkipped}, status) {
		return SocialAdminView{}, apierr.Validation("Unknown status.")
	}
	cfg, err := loadSocialConfig(ctx, s.pool)
	if err != nil {
		return SocialAdminView{}, err
	}
	view := SocialAdminView{Settings: cfg}
	for _, n := range models.SocialNetworks {
		view.Networks = append(view.Networks, models.SocialNetworkState{
			Network: n, Enabled: cfg.Enabled && slices.Contains(cfg.Networks, n), Configured: s.network(n) != nil,
		})
	}
	view.Posts, err = repos.AdminSocialPosts(ctx, s.pool, status, 200)
	return view, err
}

var errSocialPostNotFound = apierr.NotFound("Post not found.")

// Retry makes a failed post or deletion due now. The route requires an admin.
func (s *SocialService) Retry(ctx context.Context, actorID, postID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := repos.LockSocialPost(ctx, tx, postID)
		if errors.Is(err, repos.ErrNotFound) {
			return errSocialPostNotFound
		}
		if err != nil {
			return err
		}
		if p.Status != models.SocialFailed {
			return apierr.Conflict("Only a failed post can be retried.")
		}
		if err := repos.RetrySocialPost(ctx, tx, postID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "social.retry", "social_post", postID,
			map[string]any{"listingId": p.ListingID, "deletion": p.ExternalID != nil})
	})
}

// Delete takes a live post down, or cancels one not posted yet. The route
// requires an admin.
func (s *SocialService) Delete(ctx context.Context, actorID, postID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := repos.LockSocialPost(ctx, tx, postID)
		if errors.Is(err, repos.ErrNotFound) {
			return errSocialPostNotFound
		}
		if err != nil {
			return err
		}
		switch {
		case p.Status == models.SocialPosted && !p.DeleteRequested:
			err = repos.RequestSocialPostDeletion(ctx, tx, postID, "deleted by staff")
		case p.Status == models.SocialPending || (p.Status == models.SocialFailed && p.ExternalID == nil):
			err = repos.MarkSocialSkipped(ctx, tx, postID, "cancelled by staff")
		default:
			return apierr.Conflict("This post is already deleted or being deleted.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "social.delete", "social_post", postID,
			map[string]any{"listingId": p.ListingID, "status": p.Status})
	})
}
