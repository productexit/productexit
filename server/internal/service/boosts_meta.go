package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metaads"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// Epic 32 phase C: boosts run through the Meta Marketing API. Staff still
// approve every creative (phase B's review is unchanged); the launcher
// replaces "Mark launched", the syncer replaces "Enter daily stats" and the
// pause/resume/stop staff tasks.
//
// No request transaction calls Meta: lifecycle hooks record the wanted state
// in external.desired_status, and the launcher (every minute) and syncer
// (every 30 minutes) make Meta match it. A worker leases a boost
// (meta_lease_until, claimed FOR UPDATE SKIP LOCKED), calls Meta with no
// transaction open, and saves each result in its own short statement.
//
// Dates: a boost the launcher activates is `scheduled` with no start date
// (Meta still reviews the ad). The syncer moves it to `running` on the first
// delivery (effective_status ACTIVE or impressions), and only then sets
// starts_at = now and ends_at = starts_at + duration, and moves the ad set's
// end_time to match. A boost approved late, or held by Meta's review, still
// gets its full duration; until it runs, the seller can cancel for a full
// refund.

const (
	// boostMetaLease bounds how long a crashed worker keeps a boost.
	boostMetaLease = 10 * time.Minute
	// boostMetaMaxAttempts failed launches in a row stop the retries and open a staff task.
	boostMetaMaxAttempts = 5
	// boostMetaFinalSync is how long the syncer keeps pulling a finished
	// boost's figures (Meta reports late) before freezing the totals. The
	// results email and the final reach refund wait for it.
	boostMetaFinalSync = 72 * time.Hour
	// boostMetaHold is how long a launch waits when it can't go now (spend
	// guard, listing not public) without counting a failure.
	boostMetaHold = 15 * time.Minute
	// boostInterestTTL is how long a resolved interest id is trusted.
	boostInterestTTL = 30 * 24 * time.Hour
	// boostEndTimeSlack is how far the ad set's end may drift from ends_at
	// before the syncer moves it.
	boostEndTimeSlack = 5 * time.Minute
	// boostStartSlack is how much of its run a boost that hasn't delivered yet
	// may lose before the ad set's end is moved on.
	boostStartSlack = 12 * time.Hour
	// Overspend: spend above the media budget by more than 2% (Meta's lifetime
	// budget should prevent it).
	boostOverspendPct = 102
)

// Keys in boost_campaigns.external. meta_campaign_id is shared with phase B's
// Mark launched.
const (
	extCampaign  = "meta_campaign_id"
	extAdSet     = "meta_adset_id"
	extCreative  = "meta_creative_id"
	extAd        = "meta_ad_id"
	extAdKey     = "meta_ad_key"
	extImages    = "meta_image_hashes"
	extImagesKey = "meta_images_key"
	extApplied   = "meta_applied_status"
	extEndTime   = "meta_end_time"
	extEffective = "meta_effective_status"
	extFeedback  = "meta_review_feedback"
	extRetries   = "meta_retries"
	extOverspend = "meta_overspend_at"
	extReplaced  = "meta_replaced_ad_ids"
	extLaunched  = "meta_launched_at"
	extDesired   = "desired_status"
	// extReserved marks an approved boost whose launcher reserved its budget
	// under the spend guard (counted while the lease is held).
	extReserved = "meta_budget_reserved"
)

// metaAdsKeys are the integration settings phase C needs (META_PAGE_ID and
// META_APP_SECRET are shared with the Page posts of phase A).
var metaAdsKeys = []string{"META_AD_ACCOUNT_ID", "META_SYSTEM_USER_TOKEN", "META_PAGE_ID", "META_APP_SECRET"}

// boostMeta is a configured Marketing API connection.
type boostMeta struct {
	client  *metaads.Client
	account string
	pageID  string
	igActor string
	key     string // identifies the credentials, for the account cache
}

type metaAccountCache struct {
	mu   sync.Mutex
	key  string
	at   time.Time
	acct metaads.Account
	err  error
}

// WithMeta reads the Marketing API credentials live from settings (the
// integration store). Without them every boost stays manual.
func (s *BoostService) WithMeta(settings Settings) *BoostService {
	s.settings = settings
	return s
}

// WithMetaBase points the client at another Graph API server (tests).
func (s *BoostService) WithMetaBase(base string) *BoostService {
	s.metaBase = base
	return s
}

func (s *BoostService) setting(key string) string {
	if s.settings == nil {
		return ""
	}
	return strings.TrimSpace(s.settings.Get(key))
}

// metaMissing lists the required Marketing API settings that aren't set.
func (s *BoostService) metaMissing() []string {
	missing := []string{}
	for _, k := range metaAdsKeys {
		if s.setting(k) == "" {
			missing = append(missing, k)
		}
	}
	return missing
}

// meta returns a client when every credential is set, else nil.
func (s *BoostService) meta() *boostMeta {
	if len(s.metaMissing()) > 0 {
		return nil
	}
	token, secret := s.setting("META_SYSTEM_USER_TOKEN"), s.setting("META_APP_SECRET")
	account := metaads.AccountDigits(s.setting("META_AD_ACCOUNT_ID"))
	sum := sha256.Sum256([]byte(account + "\x00" + token + "\x00" + secret + "\x00" + s.metaBase))
	return &boostMeta{
		client: metaads.New(metaads.Config{Base: s.metaBase, AccountID: account, Token: token, AppSecret: secret,
			Throttle: s.throttle}),
		account: account, pageID: s.setting("META_PAGE_ID"), igActor: s.setting("META_INSTAGRAM_ACTOR_ID"),
		key: hex.EncodeToString(sum[:]),
	}
}

// metaAccount reads the ad account (status, currency, spend), cached five
// minutes per set of credentials; fresh skips the cache.
func (s *BoostService) metaAccount(ctx context.Context, m *boostMeta, fresh bool) (metaads.Account, time.Time, error) {
	c := s.accountCache
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.now()
	if !fresh && c.key == m.key && now.Sub(c.at) < 5*time.Minute {
		return c.acct, c.at, c.err
	}
	acct, err := m.client.GetAccount(ctx)
	if _, throttled := metaads.IsThrottle(err); throttled && c.key == m.key && !c.at.IsZero() {
		return c.acct, c.at, c.err // keep showing the last reading
	}
	c.key, c.at, c.acct, c.err = m.key, now, acct, err
	return acct, now, err
}

// boostMetaName is the name of every Meta object for a boost: the full id,
// so a lookup by name can't find another boost's object.
func boostMetaName(id uuid.UUID) string { return "PE-boost-" + id.String() }

func extString(b repos.BoostRow, key string) string {
	v, _ := b.External[key].(string)
	return v
}

func extInt(b repos.BoostRow, key string) int {
	switch v := b.External[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// metaAdKey identifies the creative the ad must show: the snapshot (its
// version and content hash, which fix the images), the copy, the landing URL
// and the retry number. When it changes, the syncer makes a new creative and
// ad (named with the key) and pauses the old ad.
func (s *BoostService) metaAdKey(b repos.BoostRow) string {
	h := sha256.New()
	for _, part := range []string{strconv.Itoa(b.Creative.Version), b.Creative.ContentHash, b.Creative.Copy.Headline,
		b.Creative.Copy.PrimaryText, b.Creative.Copy.Description, boostLandingURL(s.origin, b.Creative.Inputs.Path, b.ID),
		strconv.Itoa(extInt(b, extRetries))} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// saveExternal stores values on the row at once and on b. A worker holding
// the boost's lease (b.MetaLeaseUntil, its token) saves only while it still
// holds it, and renews it: a worker whose lease expired mid-launch stops
// (repos.ErrLeaseLost) instead of writing over the one that took it over.
func (s *BoostService) saveExternal(ctx context.Context, b *repos.BoostRow, values map[string]any) error {
	if b.MetaLeaseUntil != nil {
		next, err := repos.MergeBoostExternalLeased(ctx, s.pool, b.ID, *b.MetaLeaseUntil, boostMetaLease, values)
		if err != nil {
			return err
		}
		b.MetaLeaseUntil = &next
	} else if err := repos.MergeBoostExternal(ctx, s.pool, b.ID, values); err != nil {
		return err
	}
	for k, v := range values {
		b.External[k] = v
	}
	return nil
}

// renewLease checks the worker still holds b's lease and extends it.
func (s *BoostService) renewLease(ctx context.Context, b *repos.BoostRow) error {
	return s.saveExternal(ctx, b, map[string]any{})
}

// --- Launcher (32.C2) ---

// RunLauncher launches approved boosts through the Marketing API and applies
// wanted pauses, resumes and stops, until ctx is cancelled. With the
// credentials unset it does nothing, and boosts stay manual.
func (s *BoostService) RunLauncher(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("boost_launcher", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "boost launcher", func() {
				if err := s.launchTick(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "boost launcher", "err", err)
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

// launchTick does one round. only limits it to one boost (tests).
func (s *BoostService) launchTick(ctx context.Context, only *uuid.UUID) error {
	m := s.meta()
	if m == nil {
		return nil
	}
	var errs []error
	for range boostBatch {
		b, ok, err := repos.ClaimBoostForLaunch(ctx, s.pool, only, boostMetaLease)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		if !ok {
			break
		}
		// One bad row is recorded and skipped; the rows behind it still run.
		if err := safego.Call(ctx, "boost launch "+b.ID.String(), func() error { return s.launchOne(ctx, m, b) }); err != nil {
			if errors.Is(err, repos.ErrLeaseLost) {
				s.logger.WarnContext(ctx, "boost launch lost its lease; another worker carries on", "boost", b.ID)
				continue
			}
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "boost launch", "boost", b.ID, "err", err)
			errs = append(errs, err)
		}
	}
	// Pauses, resumes and stops recorded since the last tick reach Meta within
	// a minute, not at the next 30-minute sync.
	ids, err := repos.ClaimBoostsForSync(ctx, s.pool, only, true, boostMetaLease, boostBatch)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, id := range ids {
		if err := safego.Call(ctx, "boost reconcile "+id.String(), func() error { return s.syncOne(ctx, m, id, false) }); err != nil {
			if _, throttled := metaads.IsThrottle(err); throttled || errors.Is(err, repos.ErrLeaseLost) {
				continue // left for the next tick
			}
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "boost reconcile", "boost", id, "err", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// launchBackoff is the wait after the nth failed launch attempt.
func launchBackoff(attempts int) time.Duration {
	switch attempts {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	default:
		return time.Hour
	}
}

// launchOne builds a leased boost's campaign, ad set, creative and ad (each
// id saved before the next call), activates them and moves the boost to
// scheduled. Any step can be retried: ids already saved are reused, and an
// object made by an attempt whose response was lost is found by name.
func (s *BoostService) launchOne(ctx context.Context, m *boostMeta, b repos.BoostRow) (err error) {
	defer func() {
		if r := repos.ReleaseBoostLease(context.WithoutCancel(ctx), s.pool, b.ID, b.MetaLeaseUntil); r != nil && err == nil {
			err = r
		}
	}()
	now := s.now()
	hold := func(d time.Duration, note string) error {
		return repos.HoldBoostLaunch(ctx, s.pool, b.ID, now.Add(d), note)
	}
	listing, err := repos.ListingBoostState(ctx, s.pool, b.ListingID)
	if err != nil {
		return err
	}
	if el := listingBoostable(listing); !el.Eligible {
		// The lifecycle hooks end the boost if the listing is gone; under
		// offer, it waits.
		return hold(boostMetaHold, "Waiting: "+el.Message)
	}
	acct, _, err := s.metaAccount(ctx, m, false)
	if err != nil {
		return s.launchFailed(ctx, b, err)
	}
	switch {
	case !acct.Active():
		return s.launchFailed(ctx, b, fmt.Errorf("the Meta ad account is %s", acct.StatusText()))
	case acct.Currency != strings.ToUpper(b.Currency):
		// The lifetime budget is sent in the account's currency: never send a
		// number in the wrong one.
		return s.launchFailed(ctx, b, fmt.Errorf("the Meta ad account is in %s but the boost's budget is in %s", acct.Currency, b.Currency))
	}
	if ok, note, err := s.spendGuard(ctx, &b); err != nil {
		return err
	} else if !ok {
		metrics.BoostSpendGuardHeld()
		s.logger.WarnContext(ctx, "boost launch held by the spend guard", "boost", b.ID, "detail", note)
		return hold(boostMetaHold, note)
	}
	if err := s.ensureMetaObjects(ctx, m, &b); err != nil {
		if errors.Is(err, repos.ErrLeaseLost) {
			return err
		}
		return s.launchFailed(ctx, b, err)
	}
	// From here Meta may spend: a cancel now refunds unspent media until the
	// final figures show none was (boostSpendUnknown).
	if err := s.saveExternal(ctx, &b, map[string]any{extLaunched: now.UTC().Format(time.RFC3339)}); err != nil {
		return err
	}
	for _, id := range []string{extString(b, extAd), extString(b, extAdSet), extString(b, extCampaign)} {
		if err := m.client.SetStatus(ctx, id, metaads.StatusActive); err != nil {
			return s.launchFailed(ctx, b, err)
		}
		if err := s.renewLease(ctx, &b); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The listing first, FOR SHARE (the hooks' order): it can't go under
		// offer between this check and the boost being scheduled.
		listing, err := repos.LockListingForBoost(ctx, tx, b.ListingID)
		if err != nil {
			return err
		}
		cur, err := repos.LockBoost(ctx, tx, b.ID)
		if err != nil {
			return err
		}
		if cur.MetaLeaseUntil == nil || b.MetaLeaseUntil == nil || !cur.MetaLeaseUntil.Equal(*b.MetaLeaseUntil) {
			return repos.ErrLeaseLost
		}
		if cur.Status != models.BoostApproved {
			// Changed while we launched (cancelled, ended, or back in review
			// after a mask change): Meta has it running, so record that and
			// what it should be, and the reconcile pauses or stops it.
			return repos.MergeBoostExternal(ctx, tx, b.ID, map[string]any{extApplied: boostDesiredActive, extDesired: metaWanted(cur)})
		}
		pause := ""
		if el := listingBoostable(listing); !el.Eligible {
			// Under offer since the launch began: it waits, paused, like any
			// boost under offer (a staff pause for anything stranger).
			pause = models.BoostPauseStaff
			if listing.Status == models.ListingUnderOffer {
				pause = models.BoostPauseUnderOffer
			}
		}
		to := models.BoostScheduled
		if pause != "" {
			to = models.BoostPaused
		}
		b2, err := transitionBoost(ctx, tx, b.ID, boostChange{to: to, reason: "launched through the Meta Marketing API",
			data: map[string]any{"metaCampaignId": extString(b, extCampaign), "metaAdSetId": extString(b, extAdSet), "metaAdId": extString(b, extAd)},
			apply: func(r *repos.BoostRow) error {
				// Starts and ends are set at the first delivery (see the file comment).
				r.StartsAt, r.EndsAt, r.Fulfilment = nil, nil, models.BoostMetaAPI
				setDesired(r, boostDesiredActive)
				r.External[extApplied] = boostDesiredActive
				r.External[extLaunched] = now.UTC().Format(time.RFC3339)
				delete(r.External, extReserved)
				if pause != "" {
					pauseBoost(r, pause, now) // the reconcile pauses the campaign
				}
				return nil
			}})
		if err != nil {
			return err
		}
		if err := repos.ResetBoostLaunch(ctx, tx, b.ID); err != nil {
			return err
		}
		if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostLaunchFailed}, "launched"); err != nil {
			return err
		}
		if pause != "" {
			return boostPausedFollowUp(ctx, tx, b2, "Paused while the listing is under offer.")
		}
		return nil
	})
}

// launchFailed records a failed attempt. A rate limit is not a failure: the
// launch is just put off. After boostMetaMaxAttempts failures the launcher
// stops retrying, opens a staff task and counts it.
func (s *BoostService) launchFailed(ctx context.Context, b repos.BoostRow, cause error) error {
	now := s.now()
	if wait, ok := metaads.IsThrottle(cause); ok {
		return repos.HoldBoostLaunch(ctx, s.pool, b.ID, now.Add(max(wait, time.Minute)), "Rate limited by Meta; will retry.")
	}
	attempts := b.MetaAttempts + 1
	gaveUp := attempts >= boostMetaMaxAttempts
	msg := cause.Error()
	if err := repos.RecordBoostLaunchFailure(ctx, s.pool, b.ID, attempts, msg, now.Add(launchBackoff(attempts)), gaveUp); err != nil {
		return errors.Join(cause, err)
	}
	if gaveUp {
		metrics.BoostLaunchGaveUp()
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostLaunchFailed, b.ID, b.ListingID,
				fmt.Sprintf("The Meta launch failed %d times (%s). Fix the cause, then Retry on the boost page.", attempts, msg)); err != nil {
				return err
			}
			return repos.AddSystemAudit(ctx, tx, "boost.launch_failed", "boost", b.ID, map[string]any{"attempts": attempts, "error": msg})
		}); err != nil {
			return errors.Join(cause, err)
		}
	}
	return fmt.Errorf("launch attempt %d: %w", attempts, cause)
}

// spendGuard checks that the media budgets that can still spend, plus this
// boost's, stay within platform_settings.boost_max_open_budget_cents, and
// reserves this boost's budget. The check and the reservation run under one
// advisory lock, so two instances launching at once can't both pass on the
// same headroom; the reservation lasts while the launcher holds the lease.
func (s *BoostService) spendGuard(ctx context.Context, b *repos.BoostRow) (bool, string, error) {
	ok, note := false, ""
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.LockBoostSpendGuard(ctx, tx); err != nil {
			return err
		}
		var limit int64
		if err := repos.GetSetting(ctx, tx, "boost_max_open_budget_cents", &limit); err != nil {
			if errors.Is(err, repos.ErrNotFound) {
				note = "boost_max_open_budget_cents is not set, so no boost is launched."
				return nil
			}
			return fmt.Errorf("boost_max_open_budget_cents: %w", err)
		}
		open, err := repos.OpenBoostMediaCents(ctx, tx, b.Currency, b.ID)
		if err != nil {
			return err
		}
		if open+b.MediaBudgetCents > limit {
			note = fmt.Sprintf("Held by the spend guard: open media budgets %s plus this boost's %s would pass the limit of %s.",
				formatPrice(open, b.Currency), formatPrice(b.MediaBudgetCents, b.Currency), formatPrice(limit, b.Currency))
			return nil
		}
		if b.MetaLeaseUntil == nil {
			return repos.ErrLeaseLost
		}
		next, err := repos.MergeBoostExternalLeased(ctx, tx, b.ID, *b.MetaLeaseUntil, boostMetaLease, map[string]any{extReserved: true})
		if err != nil {
			return err
		}
		b.MetaLeaseUntil, b.External[extReserved], ok = &next, true, true
		return nil
	})
	return ok, note, err
}

// ensureMetaObjects makes sure the boost's images, campaign, ad set, creative
// and ad exist in Meta, creating what is missing (paused) and saving each id
// before the next call. A creative that no longer matches the snapshot
// (metaAdKey) gets a new creative and ad; the old ad is paused.
func (s *BoostService) ensureMetaObjects(ctx context.Context, m *boostMeta, b *repos.BoostRow) error {
	name := boostMetaName(b.ID)
	key := s.metaAdKey(*b)
	find := func(edge metaads.Edge, objName string) (string, error) {
		return m.client.FindByName(ctx, edge, objName)
	}

	// Images: the hash depends only on the bytes, so a re-upload is harmless.
	hashes, _ := b.External[extImages].(map[string]any)
	if extString(*b, extImagesKey) != key || hashes == nil || hashes[models.BoostFormatSquare] == nil || hashes[models.BoostFormatVertical] == nil {
		hashes = map[string]any{}
		for _, f := range []string{models.BoostFormatSquare, models.BoostFormatVertical} {
			png, err := s.creativeImage(ctx, *b, f)
			if err != nil {
				return fmt.Errorf("draw the %s image: %w", f, err)
			}
			hash, err := m.client.UploadImage(ctx, png)
			if err != nil {
				return err
			}
			hashes[f] = hash
		}
		if err := s.saveExternal(ctx, b, map[string]any{extImages: hashes, extImagesKey: key}); err != nil {
			return err
		}
	}

	targeting, special, err := s.metaTargeting(ctx, m, *b)
	if err != nil {
		return err
	}

	if extString(*b, extCampaign) == "" {
		id, err := find(metaads.Campaigns, name)
		if err == nil && id == "" {
			id, err = m.client.CreateCampaign(ctx, metaads.CampaignSpec{Name: name, SpecialAdCategory: special, Countries: targeting.Countries})
		}
		if err != nil {
			return err
		}
		if err := s.saveExternal(ctx, b, map[string]any{extCampaign: id}); err != nil {
			return err
		}
	}

	if extString(*b, extAdSet) == "" {
		adSetName := name + " ad set"
		id, err := find(metaads.AdSets, adSetName)
		start := s.now().UTC()
		end := start.AddDate(0, 0, b.DurationDays)
		if err == nil && id == "" {
			id, err = m.client.CreateAdSet(ctx, metaads.AdSetSpec{Name: adSetName, CampaignID: extString(*b, extCampaign),
				LifetimeBudgetCents: b.MediaBudgetCents, Start: start, End: end, Targeting: targeting})
		}
		if err != nil {
			return err
		}
		if err := s.saveExternal(ctx, b, map[string]any{extAdSet: id, extEndTime: end.UTC().Format(time.RFC3339)}); err != nil {
			return err
		}
	}

	if extString(*b, extAdKey) == key && extString(*b, extAd) != "" {
		return nil
	}
	oldAd := extString(*b, extAd)
	if extString(*b, extAdKey) != key && extString(*b, extCreative) != "" {
		// A new creative is needed: forget the old one (its ad is paused below).
		if err := s.saveExternal(ctx, b, map[string]any{extCreative: ""}); err != nil {
			return err
		}
	}
	if extString(*b, extCreative) == "" {
		creativeName := name + " creative " + key
		id, err := find(metaads.Creatives, creativeName)
		if err == nil && id == "" {
			c := b.Creative.Copy
			id, err = m.client.CreateCreative(ctx, metaads.CreativeSpec{Name: creativeName, PageID: m.pageID, InstagramActor: m.igActor,
				LinkURL: boostLandingURL(s.origin, b.Creative.Inputs.Path, b.ID), Headline: c.Headline, PrimaryText: c.PrimaryText,
				Description: c.Description, SquareHash: fmt.Sprint(hashes[models.BoostFormatSquare]),
				VerticalHash: fmt.Sprint(hashes[models.BoostFormatVertical])})
		}
		if err != nil {
			return err
		}
		if err := s.saveExternal(ctx, b, map[string]any{extCreative: id}); err != nil {
			return err
		}
	}
	adName := name + " ad " + key
	id, err := find(metaads.Ads, adName)
	if err == nil && id == "" {
		id, err = m.client.CreateAd(ctx, metaads.AdSpec{Name: adName, AdSetID: extString(*b, extAdSet), CreativeID: extString(*b, extCreative)})
	}
	if err != nil {
		return err
	}
	values := map[string]any{extAd: id, extAdKey: key}
	if oldAd != "" && oldAd != id {
		replaced, _ := b.External[extReplaced].([]any)
		values[extReplaced] = append(replaced, oldAd)
	}
	if err := s.saveExternal(ctx, b, values); err != nil {
		return err
	}
	if oldAd != "" && oldAd != id {
		if err := m.client.SetStatus(ctx, oldAd, metaads.StatusPaused); err != nil && !errors.Is(err, metaads.ErrNotFound) {
			return err
		}
	}
	return nil
}

// metaTargeting is the ad set's audience, read at launch: the countries in
// boost_targeting minus sanctioned ones (loadBoostTargeting, rule 5), the
// minimum age and the category's interests resolved to Meta ids. With a
// special ad category Meta refuses age and detailed targeting, so only the
// countries are sent.
func (s *BoostService) metaTargeting(ctx context.Context, m *boostMeta, b repos.BoostRow) (metaads.Targeting, string, error) {
	t, _, err := loadBoostTargeting(ctx, s.pool)
	if err != nil {
		return metaads.Targeting{}, "", err
	}
	if len(t.Countries) == 0 {
		return metaads.Targeting{}, "", errors.New("boost_targeting has no country left to target")
	}
	var special *string
	if err := repos.GetSetting(ctx, s.pool, "boost_special_ad_category", &special); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return metaads.Targeting{}, "", fmt.Errorf("boost_special_ad_category: %w", err)
	}
	out := metaads.Targeting{Countries: t.Countries}
	if special != nil && strings.TrimSpace(*special) != "" {
		return out, strings.TrimSpace(*special), nil
	}
	out.AgeMin = t.AgeMin
	var category string
	if err := s.pool.QueryRow(ctx, `SELECT category FROM products WHERE id = $1`, b.ProductID).Scan(&category); err != nil {
		return out, "", err
	}
	if out.Interests, err = s.resolveInterests(ctx, m, boostInterestsFor(t, category)); err != nil {
		return out, "", err
	}
	return out, "", nil
}

// boostInterestsFor is the category's interest names, or the default set.
func boostInterestsFor(t models.BoostTargeting, category string) []string {
	interests := t.ByCategory[category].Interests
	if len(interests) == 0 {
		interests = t.ByCategory["default"].Interests
	}
	if interests == nil {
		interests = []string{}
	}
	return interests
}

// resolveInterests turns interest names into Meta ids, caching them in
// platform_settings.boost_interest_ids for boostInterestTTL. A name Meta
// doesn't know is left out (and logged); an exact match wins over the first
// suggestion.
func (s *BoostService) resolveInterests(ctx context.Context, m *boostMeta, names []string) ([]metaads.Interest, error) {
	cache, err := repos.BoostInterestIDs(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := []metaads.Interest{}
	fresh := map[string]models.BoostInterestID{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if c, ok := cache[name]; ok && now.Sub(c.ResolvedAt) < boostInterestTTL {
			if c.ID != "" && !slices.ContainsFunc(out, func(i metaads.Interest) bool { return i.ID == c.ID }) {
				out = append(out, metaads.Interest{ID: c.ID, Name: c.Name})
			}
			continue
		}
		found, err := m.client.SearchInterests(ctx, name)
		if err != nil {
			return nil, err
		}
		pick := metaads.Interest{}
		for _, f := range found {
			if strings.EqualFold(f.Name, name) {
				pick = f
				break
			}
		}
		if pick.ID == "" && len(found) > 0 {
			pick = found[0]
		}
		if pick.ID == "" {
			s.logger.WarnContext(ctx, "boost interest not found in Meta; left out", "interest", name)
		}
		fresh[name] = models.BoostInterestID{ID: pick.ID, Name: pick.Name, ResolvedAt: now}
		if pick.ID != "" && !slices.ContainsFunc(out, func(i metaads.Interest) bool { return i.ID == pick.ID }) {
			out = append(out, pick)
		}
	}
	if len(fresh) > 0 {
		if err := repos.MergeBoostInterestIDs(ctx, s.pool, fresh); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// --- Syncer (32.C3) ---

// RunSyncer pulls delivery and review status for boosts run through the
// Marketing API, moves them along, and makes Meta match the wanted status,
// until ctx is cancelled.
func (s *BoostService) RunSyncer(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("boost_syncer", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "boost syncer", func() {
				if err := s.syncTick(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "boost syncer", "err", err)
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

// syncTick does one round. only limits it to one boost (tests).
func (s *BoostService) syncTick(ctx context.Context, only *uuid.UUID) error {
	m := s.meta()
	if m == nil {
		return nil
	}
	ids, err := repos.ClaimBoostsForSync(ctx, s.pool, only, false, boostMetaLease, boostBatch)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := safego.Call(ctx, "boost sync "+id.String(), func() error { return s.syncOne(ctx, m, id, true) }); err != nil {
			if _, throttled := metaads.IsThrottle(err); throttled {
				continue // the row is left for the next tick
			}
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "boost sync", "boost", id, "err", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// metaSnapshot is what one sync read from Meta.
type metaSnapshot struct {
	ad       metaads.AdStatus
	days     []metaads.InsightDay
	lifetime metaads.InsightDay
}

// syncOne syncs one leased boost. full pulls insights and review status;
// otherwise only the wanted status is applied.
func (s *BoostService) syncOne(ctx context.Context, m *boostMeta, id uuid.UUID, full bool) (err error) {
	var b repos.BoostRow
	defer func() {
		// b.MetaLeaseUntil is the lease's token, renewed by saveExternal.
		if r := repos.ReleaseBoostLease(context.WithoutCancel(ctx), s.pool, id, b.MetaLeaseUntil); r != nil && err == nil {
			err = r
		}
	}()
	b, err = repos.GetBoost(ctx, s.pool, id)
	if err != nil {
		return err
	}
	syncErr := ""
	if full && extString(b, extCampaign) != "" {
		snap, err := s.readMeta(ctx, m, b)
		if err != nil {
			if _, throttled := metaads.IsThrottle(err); !throttled {
				_ = repos.MarkBoostSynced(ctx, s.pool, id, s.now(), err.Error())
			}
			return err
		}
		if err := s.applySync(ctx, id, snap); err != nil {
			return err
		}
		if b, err = repos.GetBoost(ctx, s.pool, id); err != nil {
			return err
		}
	}
	if err := s.reconcile(ctx, m, &b); err != nil {
		if _, throttled := metaads.IsThrottle(err); !throttled {
			syncErr = err.Error()
			_ = repos.MarkBoostSynced(ctx, s.pool, id, s.now(), syncErr)
		}
		return err
	}
	if full {
		return repos.MarkBoostSynced(ctx, s.pool, id, s.now(), "")
	}
	return nil
}

// readMeta reads the ad's review state and the campaign's daily and lifetime figures.
func (s *BoostService) readMeta(ctx context.Context, m *boostMeta, b repos.BoostRow) (metaSnapshot, error) {
	var snap metaSnapshot
	var err error
	if ad := extString(b, extAd); ad != "" {
		if snap.ad, err = m.client.Ad(ctx, ad); err != nil {
			return snap, err
		}
	}
	campaign := extString(b, extCampaign)
	since := b.CreatedAt
	if b.StartsAt != nil && b.StartsAt.Before(since) {
		since = *b.StartsAt
	}
	now := s.now()
	until := now
	if b.EndedAt != nil && b.EndedAt.AddDate(0, 0, 1).Before(until) {
		until = b.EndedAt.AddDate(0, 0, 1)
	}
	if snap.days, err = m.client.Insights(ctx, campaign, since.AddDate(0, 0, -1), until); err != nil {
		return snap, err
	}
	if snap.lifetime, err = m.client.Lifetime(ctx, campaign); err != nil {
		return snap, err
	}
	return snap, nil
}

// applySync stores the figures and moves the boost along, under its row lock:
// a disapproved ad rejects it; the first delivery makes it running; its end
// completes it; three days after the end the totals freeze.
func (s *BoostService) applySync(ctx context.Context, id uuid.UUID, snap metaSnapshot) error {
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := repos.LockBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		var impressions, spend int64
		// Reach doesn't add up across days: the total is Meta's lifetime reach
		// (or, without one, the best day).
		var lifetimeReach *int64
		if snap.lifetime.Reach > 0 {
			lifetimeReach = &snap.lifetime.Reach
		}
		for _, d := range snap.days {
			if err := repos.UpsertBoostDay(ctx, tx, id, models.BoostDay{Day: d.Day, Impressions: d.Impressions, Reach: d.Reach,
				Clicks: d.Clicks, SpendCents: d.SpendCents, Source: models.BoostMetaAPI}, lifetimeReach); err != nil {
				return err
			}
			impressions += d.Impressions
			spend += d.SpendCents
		}
		if len(snap.days) == 0 && snap.lifetime.Reach > 0 {
			if err := repos.SetBoostReach(ctx, tx, id, snap.lifetime.Reach); err != nil {
				return err
			}
		}
		spend = max(spend, snap.lifetime.SpendCents)
		ext := map[string]any{}
		if snap.ad.EffectiveStatus != "" {
			ext[extEffective] = snap.ad.EffectiveStatus
		}
		if snap.ad.Feedback != "" {
			ext[extFeedback] = snap.ad.Feedback
		}
		if spend*100 > cur.MediaBudgetCents*boostOverspendPct && extString(cur, extOverspend) == "" {
			metrics.BoostOverspent()
			s.logger.ErrorContext(ctx, "boost spend is over its media budget", "boost", id,
				"spendCents", spend, "mediaBudgetCents", cur.MediaBudgetCents)
			ext[extOverspend] = now.UTC().Format(time.RFC3339)
		}
		if len(ext) > 0 {
			if err := repos.MergeBoostExternal(ctx, tx, id, ext); err != nil {
				return err
			}
		}
		live := cur.Status == models.BoostScheduled || cur.Status == models.BoostRunning || cur.Status == models.BoostPaused
		switch {
		case snap.ad.EffectiveStatus == "DISAPPROVED" && live:
			// Delivered in this pull, or before it: the ad ran.
			delivered := impressions > 0 || spend > 0 || cur.Impressions > 0 || cur.SpendCents > 0
			return s.metaRejected(ctx, tx, cur, snap.ad.Feedback, delivered, now)
		case cur.Status == models.BoostScheduled && (snap.ad.EffectiveStatus == "ACTIVE" || impressions > 0):
			b, err := transitionBoost(ctx, tx, id, boostChange{to: models.BoostRunning, reason: "first delivery in Meta",
				apply: func(b *repos.BoostRow) error {
					// The full duration counts from the first delivery
					// (days added in UTC, so a DST change doesn't move the end).
					start := now.UTC()
					end := start.AddDate(0, 0, b.DurationDays)
					b.StartsAt, b.EndsAt = &start, &end
					return nil
				}})
			if err != nil {
				return err
			}
			return notifyBoostLive(ctx, tx, b)
		case cur.Status == models.BoostRunning && cur.EndsAt != nil && !cur.EndsAt.After(now):
			b, err := transitionBoost(ctx, tx, id, boostChange{to: models.BoostCompleted, reason: boostCauseCompleted,
				apply: func(b *repos.BoostRow) error { endBoost(b, boostCauseCompleted, now); return nil }})
			if err != nil {
				return err
			}
			return boostRefundTask(ctx, tx, b)
		case !live && cur.EndedAt != nil && (cur.StartsAt != nil || extString(cur, extLaunched) != "") && cur.StatsFrozenAt == nil &&
			!now.Before(cur.EndedAt.Add(boostMetaFinalSync)):
			// This sync's figures are the last: the results email and the final
			// reach refund (sendResults) go out from them.
			return repos.FreezeBoostStats(ctx, tx, id, now)
		}
		return nil
	})
}

// metaRejected handles Meta disapproving the ad. Before it delivered, the
// boost is rejected with Meta's feedback, a full refund is flagged (nothing
// was spent), staff get a task and the seller an email; staff may edit the
// copy and Retry once. After it delivered, the ad ran: the boost ends with
// its unspent media refunded (platform_rejected) and the results email once
// the final figures are in, like any boost that ended early.
func (s *BoostService) metaRejected(ctx context.Context, tx pgx.Tx, cur repos.BoostRow, feedback string, delivered bool, now time.Time) error {
	if feedback == "" {
		feedback = "Meta gave no reason."
	}
	ran := delivered || boostStarted(cur, now)
	b, err := transitionBoost(ctx, tx, cur.ID, boostChange{to: models.BoostRejected, reason: "meta_disapproved",
		data: map[string]any{"feedback": feedback, "afterDelivery": ran},
		apply: func(b *repos.BoostRow) error {
			b.ReviewNote = truncateRunes("Meta did not approve the ad: "+feedback, 2000)
			b.External[extFeedback] = feedback
			if ran {
				b.EndedAt, b.EndReason = &now, boostCausePlatformRejected
				setDesired(b, boostDesiredStopped)
				due := now.Add(boostMetaFinalSync)
				b.ResultsDueAt = &due
				flagRefund(b, boostCausePlatformRejected, now)
				return nil
			}
			b.EndedAt, b.EndReason = &now, boostCauseRejected
			setDesired(b, boostDesiredStopped)
			flagRefundWith(b, boostCauseRejected, now, false) // never delivered: nothing spent
			return nil
		}})
	if err != nil {
		return err
	}
	if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostPause, models.TaskBoostResume, models.TaskBoostReview},
		"superseded: Meta rejected the ad"); err != nil {
		return err
	}
	if err := boostRefundTask(ctx, tx, b); err != nil {
		return err
	}
	if ran {
		return nil // the results email (sendResults) tells the seller, with the refund
	}
	if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostMetaRejected, b.ID, b.ListingID,
		"Meta disapproved the ad: "+truncateRunes(feedback, 300)+" Edit the copy and Retry once, or refund it."); err != nil {
		return err
	}
	reason := "Meta's ad review didn't approve the ad."
	return notifyBoost(ctx, tx, b, emailtpl.BoostNotStarted, "meta_rejected:"+strconv.Itoa(extInt(b, extRetries)),
		"Your boost didn't start", reason, map[string]string{"Reason": reason})
}

// reconcile makes Meta match the boost: a new creative and ad when the
// approved one changed, the campaign's status (active, or paused for paused
// and stopped), and the ad set's end at ends_at.
func (s *BoostService) reconcile(ctx context.Context, m *boostMeta, b *repos.BoostRow) error {
	campaign := extString(*b, extCampaign)
	if campaign == "" || b.Fulfilment != models.BoostMetaAPI {
		return nil
	}
	// What Meta should have follows the boost's status, whatever was last
	// recorded: a change that landed while a launch was in flight left the
	// campaign active with no wish recorded.
	desired := metaWanted(*b)
	live := b.Status == models.BoostScheduled || b.Status == models.BoostRunning
	if desired == boostDesiredActive && live && extString(*b, extAdKey) != s.metaAdKey(*b) {
		if err := s.ensureMetaObjects(ctx, m, b); err != nil {
			return err
		}
		if err := m.client.SetStatus(ctx, extString(*b, extAd), metaads.StatusActive); err != nil {
			return err
		}
	}
	if desired != "" && desired != extString(*b, extApplied) {
		status := metaads.StatusPaused
		if desired == boostDesiredActive {
			status = metaads.StatusActive
		}
		if err := m.client.SetStatus(ctx, campaign, status); err != nil {
			return err
		}
		if err := s.saveExternal(ctx, b, map[string]any{extApplied: desired, extDesired: desired}); err != nil {
			return err
		}
	}
	if adSet := extString(*b, extAdSet); adSet != "" && desired == boostDesiredActive {
		applied, _ := time.Parse(time.RFC3339, extString(*b, extEndTime))
		var end time.Time
		if b.EndsAt != nil {
			if gap := applied.Sub(*b.EndsAt); gap > boostEndTimeSlack || gap < -boostEndTimeSlack {
				end = *b.EndsAt
			}
		} else if full := s.now().UTC().AddDate(0, 0, b.DurationDays); live && full.Sub(applied) > boostStartSlack {
			// Not delivered yet (a long review, a pause, a retry): without this
			// the ad set would end before the seller got their days, or before it began.
			end = full
		}
		if !end.IsZero() {
			if err := m.client.SetEndTime(ctx, adSet, end); err != nil {
				return err
			}
			return s.saveExternal(ctx, b, map[string]any{extEndTime: end.UTC().Format(time.RFC3339)})
		}
	}
	return nil
}

// --- Admin (32.C4) ---

// metaRetryable reports whether staff may Retry a boost Meta rejected before
// it ran: once, before any of the refund is issued.
func metaRetryable(b repos.BoostRow) bool {
	return b.Status == models.BoostRejected && b.Fulfilment == models.BoostMetaAPI && b.EndReason == boostCauseRejected &&
		extString(b, extFeedback) != "" && extInt(b, extRetries) == 0 && b.RefundIssuedCents == 0
}

// metaView is the admin page's Meta section, or nil for a hand-run boost.
func (s *BoostService) metaView(b repos.BoostRow) *models.BoostMetaView {
	configured := len(s.metaMissing()) == 0
	if b.Fulfilment != models.BoostMetaAPI && (!configured || b.Status != models.BoostApproved) {
		return nil
	}
	account := metaads.AccountDigits(s.setting("META_AD_ACCOUNT_ID"))
	v := &models.BoostMetaView{
		Configured: configured, AccountID: account,
		CampaignID: extString(b, extCampaign), AdSetID: extString(b, extAdSet), CreativeID: extString(b, extCreative), AdID: extString(b, extAd),
		DesiredStatus: extString(b, extDesired), AppliedStatus: extString(b, extApplied), EffectiveStatus: extString(b, extEffective),
		ReviewFeedback: extString(b, extFeedback), LastError: b.MetaError, Attempts: b.MetaAttempts, NextAttemptAt: b.MetaNextAt,
		GaveUpAt: b.MetaGaveUpAt, StatsFrozenAt: b.StatsFrozenAt, Retries: extInt(b, extRetries),
	}
	if account != "" {
		v.CampaignURL = metaads.AdsManagerURL(account, "campaigns", v.CampaignID)
		v.AdSetURL = metaads.AdsManagerURL(account, "adsets", v.AdSetID)
		v.AdURL = metaads.AdsManagerURL(account, "ads", v.AdID)
	}
	v.CanRetry = metaRetryable(b) || (b.Status == models.BoostApproved && b.MetaGaveUpAt != nil)
	v.CanForceSync = configured && b.Fulfilment == models.BoostMetaAPI && v.CampaignID != "" && b.Status != models.BoostApproved
	return v
}

// ForceSync syncs one boost now (admin), audited as boost.force_sync.
func (s *BoostService) ForceSync(ctx context.Context, actorID, id uuid.UUID) error {
	m := s.meta()
	if m == nil {
		return apierr.Unavailable("The Meta Marketing API isn't configured.")
	}
	b, err := repos.GetBoost(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return errBoostNotFound
	}
	if err != nil {
		return err
	}
	if b.Fulfilment != models.BoostMetaAPI || extString(b, extCampaign) == "" || b.Status == models.BoostApproved {
		return apierr.Conflict("Only a boost launched through the Marketing API can be synced.")
	}
	ids, err := repos.ClaimBoostsForSync(ctx, s.pool, &id, false, boostMetaLease, 1)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		if b.StatsFrozenAt != nil {
			return apierr.Conflict("This boost's figures are final; there is nothing left to sync.")
		}
		return apierr.Conflict("This boost is being synced right now. Try again in a minute.")
	}
	if err := repos.AddAudit(ctx, s.pool, actorID, "boost.force_sync", "boost", id, map[string]any{}); err != nil {
		_ = repos.ReleaseBoostLease(context.WithoutCancel(ctx), s.pool, id, nil)
		return err
	}
	err = s.syncOne(ctx, m, id, true)
	if wait, throttled := metaads.IsThrottle(err); throttled {
		return apierr.RateLimited(wait)
	}
	return err
}

// RetryMeta gives a boost another go through the Marketing API (admin): a
// launch the launcher gave up on, or, once, an ad Meta rejected (after staff
// edited the copy). The rejected one goes back to approved with its refund
// flag cleared, and the launcher makes a new creative and ad.
func (s *BoostService) RetryMeta(ctx context.Context, actorID, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, cur, err := lockListingThenBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case cur.Status == models.BoostApproved && cur.MetaGaveUpAt != nil:
			if err := repos.ResetBoostLaunch(ctx, tx, id); err != nil {
				return err
			}
			if err := repos.CloseBoostTasks(ctx, tx, id, []string{models.TaskBoostLaunchFailed}, "retried"); err != nil {
				return err
			}
			return repos.AddAudit(ctx, tx, actorID, "boost.launch_retried", "boost", id, map[string]any{"attempts": cur.MetaAttempts})
		case metaRetryable(cur):
		default:
			return apierr.Conflict("This boost can't be retried: only a launch that failed, or an ad Meta rejected (once, before the refund is issued).")
		}
		if el := listingBoostable(listing); !el.Eligible {
			return boostUnavailable(el.Reason, el.Message)
		}
		// The seller may have bought another boost since; one runs at a time.
		if active, err := repos.HasActiveBoost(ctx, tx, listing.ListingID); err != nil {
			return err
		} else if active {
			return boostUnavailable(models.BoostReasonAlreadyBoosted, "This listing has another boost now. One boost runs at a time, so retry this one after it ends.")
		}
		if _, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, from: []string{models.BoostRejected}, to: models.BoostApproved,
			reason: "retry after Meta's rejection",
			apply: func(b *repos.BoostRow) error {
				b.External[extRetries] = extInt(*b, extRetries) + 1
				delete(b.External, extDesired)
				b.EndedAt, b.EndReason, b.ReviewNote = nil, "", ""
				b.StartsAt, b.EndsAt, b.ResultsDueAt, b.ResultsSentAt = nil, nil, nil, nil
				b.RefundFlaggedAt, b.RefundReason, b.RefundCents = nil, "", 0
				return nil
			}}); err != nil {
			return err
		}
		if err := repos.ResetBoostLaunch(ctx, tx, id); err != nil {
			return err
		}
		return repos.CloseBoostTasks(ctx, tx, id, []string{models.TaskBoostMetaRejected, models.TaskBoostRefund}, "retried after editing")
	})
}

// MetaConnection is the Marketing API state for /admin/integrations: whether
// it is configured and, from a cached account read, whether the token works,
// the account status and the spending limit left.
func (s *BoostService) MetaConnection(ctx context.Context) models.MetaAdsConnection {
	out := models.MetaAdsConnection{Missing: s.metaMissing()}
	out.AccountID = metaads.AccountDigits(s.setting("META_AD_ACCOUNT_ID"))
	if until := s.throttle.Until(); until.After(s.now()) {
		out.ThrottledUntil = &until
	}
	m := s.meta()
	if m == nil {
		return out
	}
	out.Configured = true
	acct, at, err := s.metaAccount(ctx, m, false)
	out.CheckedAt = &at
	if err != nil {
		out.Error = err.Error()
		if metaads.IsAuth(err) {
			out.Error = "The system user token was refused: " + err.Error()
		}
		return out
	}
	out.OK, out.AccountStatus, out.Active, out.Currency = true, acct.StatusText(), acct.Active(), acct.Currency
	out.AmountSpentCents, out.SpendCapCents = acct.AmountSpentCents, acct.SpendCapCents
	if acct.SpendCapCents != nil {
		left := max(*acct.SpendCapCents-acct.AmountSpentCents, 0)
		out.RemainingCents = &left
	}
	return out
}
