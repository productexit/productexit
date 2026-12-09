package service

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// --- Staff review and manual fulfilment (32.B5). Staff read; admins act. ---

func boostTab(b repos.BoostRow) string {
	switch {
	case boostRefundOutstanding(b) > 0:
		return models.BoostTabNeedsRefund
	case b.Status == models.BoostPendingApproval || b.Status == models.BoostChangesRequested,
		b.Status == models.BoostPaused && b.StaffApprovedAt == nil:
		return models.BoostTabToReview
	case b.Status == models.BoostApproved || b.Status == models.BoostScheduled:
		return models.BoostTabToLaunch
	case b.Status == models.BoostRunning || b.Status == models.BoostPaused:
		return models.BoostTabRunning
	}
	return models.BoostTabDone
}

func (s *BoostService) adminView(ctx context.Context, r repos.AdminBoostRow, withDetail bool) (models.AdminBoost, error) {
	v, err := s.boostView(ctx, r.BoostRow, r.PackageName, withDetail, true)
	if err != nil {
		return models.AdminBoost{}, err
	}
	return models.AdminBoost{
		Boost: v, SellerID: r.UserID, SellerName: r.SellerName, ListingName: r.ListingName, ListingStatus: r.ListingStatus,
		ListingPath: r.Creative.Inputs.Path, StaffApprover: r.StaffApprover, Fulfilment: r.Fulfilment, External: r.External,
		BoostAgain: r.BoostAgain, Tab: boostTab(r.BoostRow),
	}, nil
}

// AdminList is one tab of /admin/boosts. The route requires staff.
func (s *BoostService) AdminList(ctx context.Context, tab string) ([]models.AdminBoost, error) {
	if tab == "" {
		tab = models.BoostTabToReview
	}
	if !slices.Contains(models.BoostTabs, tab) {
		return nil, apierr.Validation("Unknown tab.")
	}
	rows, err := repos.AdminBoosts(ctx, s.pool, tab, 200)
	if err != nil {
		return nil, err
	}
	out := make([]models.AdminBoost, 0, len(rows))
	for _, r := range rows {
		v, err := s.adminView(ctx, r, false)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// AdminDetail is one boost's admin page: the creative, the targeting it uses,
// its history and tasks. CanAct is true for admins.
func (s *BoostService) AdminDetail(ctx context.Context, actorID, id uuid.UUID) (models.AdminBoostDetail, error) {
	r, err := repos.AdminBoost(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AdminBoostDetail{}, errBoostNotFound
	}
	if err != nil {
		return models.AdminBoostDetail{}, err
	}
	v, err := s.adminView(ctx, r, true)
	if err != nil {
		return models.AdminBoostDetail{}, err
	}
	out := models.AdminBoostDetail{AdminBoost: v}
	if out.Targeting, err = s.targetingFor(ctx, r.BoostRow); err != nil {
		return out, err
	}
	if out.History, err = repos.BoostEvents(ctx, s.pool, id); err != nil {
		return out, err
	}
	if out.Tasks, err = repos.BoostStaffTasks(ctx, s.pool, id); err != nil {
		return out, err
	}
	u, err := repos.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return out, err
	}
	out.CanAct = u.PlatformRole == models.RoleAdmin
	out.Meta = s.metaView(r.BoostRow)
	hiddenName, err := boostHiddenName(ctx, s.pool, id)
	if err != nil {
		return out, err
	}
	out.CopyWarnings = adCopyWarnings(r.Creative, hiddenName)
	return out, nil
}

// loadBoostTargeting reads platform_settings.boost_targeting and removes every
// sanctioned country, each time (rule 5): a stale setting can't target one.
func loadBoostTargeting(ctx context.Context, db repos.DBTX) (models.BoostTargeting, []string, error) {
	var t models.BoostTargeting
	if err := repos.GetSetting(ctx, db, "boost_targeting", &t); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return t, nil, fmt.Errorf("boost_targeting: %w", err)
	}
	sanctioned, err := loadSanctionedCountries(ctx, db)
	if err != nil {
		return t, nil, err
	}
	keep, removed := []string{}, []string{}
	for _, c := range t.Countries {
		c = strings.ToUpper(strings.TrimSpace(c))
		switch {
		case len(c) != 2 || slices.Contains(keep, c):
		case countryProblem(sanctioned, c) != "":
			removed = append(removed, c)
		default:
			keep = append(keep, c)
		}
	}
	t.Countries = keep
	if t.AgeMin < 18 {
		t.AgeMin = 18
	}
	return t, removed, nil
}

func (s *BoostService) targetingFor(ctx context.Context, b repos.BoostRow) (models.BoostTargetingView, error) {
	t, removed, err := loadBoostTargeting(ctx, s.pool)
	if err != nil {
		return models.BoostTargetingView{}, err
	}
	var category string
	if err := s.pool.QueryRow(ctx, `SELECT category FROM products WHERE id = $1`, b.ProductID).Scan(&category); err != nil {
		return models.BoostTargetingView{}, err
	}
	interests := t.ByCategory[category].Interests
	if len(interests) == 0 {
		interests = t.ByCategory["default"].Interests
	}
	if interests == nil {
		interests = []string{}
	}
	var special *string
	if err := repos.GetSetting(ctx, s.pool, "boost_special_ad_category", &special); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return models.BoostTargetingView{}, err
	}
	return models.BoostTargetingView{
		Countries: t.Countries, AgeMin: t.AgeMin, Interests: interests, RemovedCountries: removed,
		SpecialAdCategory: special, LandingURL: boostLandingURL(s.origin, b.Creative.Inputs.Path, b.ID),
		CampaignName: boostCampaignName(b.ID), LifetimeBudgetText: formatPrice(b.MediaBudgetCents, b.Currency),
	}, nil
}

// StaffApprove is staff's approval of the creative version they reviewed;
// the seller's is the other half.
func (s *BoostService) StaffApprove(ctx context.Context, actorID, id uuid.UUID, creativeVersion int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return s.approve(ctx, tx, id, &actorID, "staff", creativeVersion)
	})
}

// RequestChanges sends the ad back to the seller with a note.
func (s *BoostService) RequestChanges(ctx context.Context, actorID, id uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 1, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, from: []string{models.BoostPendingApproval},
			to: models.BoostChangesRequested, reason: note, apply: func(b *repos.BoostRow) error {
				b.ReviewNote, b.SellerApprovedAt, b.StaffApprovedAt, b.StaffApprovedBy = note, nil, nil, nil
				return nil
			}})
		if err != nil {
			return err
		}
		return notifyBoost(ctx, tx, b, emailtpl.BoostChangesRequested, "changes"+eventSuffix(), "Your ad needs a change", note,
			map[string]string{"Note": note})
	})
}

// StaffEditCopy changes the ad text. The seller must approve it again.
func (s *BoostService) StaffEditCopy(ctx context.Context, actorID, id uuid.UUID, headline, primaryText string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, action: "copy_edited",
			from: []string{models.BoostPendingApproval, models.BoostChangesRequested, models.BoostPaused, models.BoostRejected},
			decide: func(b repos.BoostRow) string {
				if b.Status == models.BoostChangesRequested {
					return models.BoostPendingApproval
				}
				return ""
			},
			apply: func(b *repos.BoostRow) error {
				if b.Status == models.BoostPaused && !awaitingNewCreative(*b) {
					return apierr.Conflict("The ad text can be changed before approval, or while the boost waits for a new ad.")
				}
				if b.Status == models.BoostRejected {
					// Fixing the text Meta refused, before the one Retry: the
					// boost goes straight back to approved (32.C2), so the
					// seller's approval stands; the edit shows in Studio.
					if !metaRetryable(*b) {
						return apierr.Conflict("Only an ad Meta rejected can be edited after rejection, once, before the refund is issued.")
					}
					sellerApproved := b.SellerApprovedAt
					if err := editBoostCopy(b, headline, primaryText, "staff", ""); err != nil {
						return err
					}
					b.SellerApprovedAt = sellerApproved
					return nil
				}
				return editBoostCopy(b, headline, primaryText, "staff", "")
			}})
		if err != nil {
			return err
		}
		if b.SellerApprovedAt != nil || b.Status == models.BoostRejected {
			return nil // nothing changed, or a fix before a Meta retry
		}
		return notifyBoost(ctx, tx, b, emailtpl.BoostReviewReady, fmt.Sprintf("staff-edit%s", eventSuffix()),
			"Your ad text was edited", "Product Exit edited the ad text. Review and approve it in Studio.", nil)
	})
}

// Reject refuses a boost before it runs and flags a full refund (unspent
// media until Meta's final figures show a launched ad spent nothing). A boost
// that has started is ended with End early instead.
func (s *BoostService) Reject(ctx context.Context, actorID, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if err := checkLen("Reason", reason, 1, 2000); err != nil {
		return err
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		hadCampaign := false
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, to: models.BoostRejected, reason: reason,
			from: []string{models.BoostPendingApproval, models.BoostChangesRequested, models.BoostApproved, models.BoostScheduled, models.BoostPaused},
			apply: func(b *repos.BoostRow) error {
				if boostStarted(*b, now) {
					return apierr.Conflict("This boost has started running. Use End early instead.")
				}
				// A campaign exists in Ads Manager once it was marked launched.
				hadCampaign = b.Status == models.BoostScheduled || b.Status == models.BoostPaused
				endBoost(b, boostCauseRejected, now)
				b.ReviewNote = reason
				return nil
			}})
		if err != nil {
			return err
		}
		if err := boostEndedFollowUp(ctx, tx, b, hadCampaign); err != nil {
			return err
		}
		if b.ResultsDueAt != nil {
			return nil // Meta may have spent: sendResults tells the seller once the figures are in
		}
		return notifyBoostNotStarted(ctx, tx, b, "Our review couldn't approve the ad: "+reason)
	})
}

var metaIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// MarkLaunched records that staff built the campaign in Ads Manager: the start
// date and the Meta campaign id. A start in the past or now runs it; a later
// one schedules it.
func (s *BoostService) MarkLaunched(ctx context.Context, actorID, id uuid.UUID, startsAt *time.Time, campaignID string) error {
	now := s.now()
	start := now
	if startsAt != nil {
		start = *startsAt
	}
	campaignID = strings.TrimSpace(campaignID)
	switch {
	case !metaIDRE.MatchString(campaignID):
		return apierr.Validation("Enter the Meta campaign id (digits, as Ads Manager shows it).")
	case start.Before(now.Add(-7 * 24 * time.Hour)):
		return apierr.Validation("The start date can be at most 7 days ago.")
	case start.After(now.Add(30 * 24 * time.Hour)):
		return apierr.Validation("The start date can be at most 30 days ahead.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, cur, err := lockListingThenBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		// With the Marketing API configured the launcher runs approved boosts;
		// staff build one by hand only when it gave up on it.
		switch {
		case cur.Fulfilment == models.BoostMetaAPI && cur.MetaGaveUpAt == nil,
			cur.Fulfilment == models.BoostManual && s.meta() != nil:
			return apierr.Conflict("This boost is launched through the Meta Marketing API, not by hand.")
		}
		if el := listingBoostable(listing); !el.Eligible {
			return boostUnavailable(el.Reason, el.Message)
		}
		to := models.BoostRunning
		if start.After(now) {
			to = models.BoostScheduled
		}
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, from: []string{models.BoostApproved}, to: to,
			data: map[string]any{"metaCampaignId": campaignID, "startsAt": start},
			apply: func(b *repos.BoostRow) error {
				start := start.UTC() // days added in UTC: a DST change doesn't move the end by an hour
				end := start.AddDate(0, 0, b.DurationDays)
				b.StartsAt, b.EndsAt, b.Fulfilment = &start, &end, models.BoostManual
				b.External["meta_campaign_id"] = campaignID
				setDesired(b, boostDesiredActive)
				return nil
			}})
		if err != nil || to != models.BoostRunning {
			return err
		}
		return notifyBoostLive(ctx, tx, b)
	})
}

func notifyBoostLive(ctx context.Context, tx pgx.Tx, b repos.BoostRow) error {
	ends := ""
	if b.EndsAt != nil {
		ends = b.EndsAt.UTC().Format("January 2, 2006")
	}
	return notifyBoost(ctx, tx, b, emailtpl.BoostLive, "live", "Your boost is live", "It runs until "+ends+".",
		map[string]string{"Ends": ends})
}

// BoostDayInput is one day of stats typed or pasted by staff.
type BoostDayInput struct {
	Day         string `json:"day"`
	Impressions int64  `json:"impressions"`
	Reach       int64  `json:"reach"`
	Clicks      int64  `json:"clicks"`
	SpendCents  int64  `json:"spendCents"`
}

// EnterStats stores daily delivery figures from Ads Manager and updates the
// totals. lifetimeReach is Ads Manager's lifetime reach, when staff have it.
// A finished boost's flagged refund is recomputed until it is issued.
func (s *BoostService) EnterStats(ctx context.Context, actorID, id uuid.UUID, days []BoostDayInput, lifetimeReach *int64) error {
	if len(days) == 0 || len(days) > 120 {
		return apierr.Validation("Enter between 1 and 120 days.")
	}
	if lifetimeReach != nil && *lifetimeReach < 0 {
		return apierr.Validation("Reach can't be negative.")
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		b, err := repos.LockBoost(ctx, tx, id)
		if errors.Is(err, repos.ErrNotFound) {
			return errBoostNotFound
		}
		if err != nil {
			return err
		}
		if b.Fulfilment == models.BoostMetaAPI {
			return apierr.Conflict("This boost's stats come from the Meta Marketing API. Use Force sync instead.")
		}
		if b.StartsAt == nil {
			return apierr.Conflict("Mark the boost launched before entering its stats.")
		}
		first := b.StartsAt.UTC().AddDate(0, 0, -1).Format("2006-01-02")
		last := now.UTC().Format("2006-01-02")
		for _, d := range days {
			day, err := time.Parse("2006-01-02", strings.TrimSpace(d.Day))
			if err != nil {
				return apierr.Validation("Each day must be a date (YYYY-MM-DD).")
			}
			ds := day.Format("2006-01-02")
			if ds < first || ds > last {
				return apierr.Validation("Stats can only be entered for days the boost ran (" + ds + " is outside it).")
			}
			if d.Impressions < 0 || d.Reach < 0 || d.Clicks < 0 || d.SpendCents < 0 || d.Reach > d.Impressions && d.Impressions > 0 {
				return apierr.Validation("Stats must be zero or more, and reach can't exceed impressions.")
			}
			if err := repos.UpsertBoostDay(ctx, tx, id, models.BoostDay{Day: ds, Impressions: d.Impressions, Reach: d.Reach,
				Clicks: d.Clicks, SpendCents: d.SpendCents, Source: models.BoostManual}, lifetimeReach); err != nil {
				return err
			}
		}
		recompute := false
		b, err = transitionBoost(ctx, tx, id, boostChange{actor: &actorID, action: "stats_entered",
			data: map[string]any{"days": len(days), "lifetimeReach": lifetimeReach},
			apply: func(b *repos.BoostRow) error {
				// An ended boost's refund follows the figures; a reach shortfall
				// only once the results went out (sendResults flags it first).
				ended := b.EndReason != "" && (b.Status == models.BoostCompleted || b.Status == models.BoostCancelled || b.Status == models.BoostRejected)
				if ended && (b.EndReason != boostCauseCompleted || b.ResultsSentAt != nil) {
					recompute = true
					flagRefund(b, b.EndReason, now)
				}
				return nil
			}})
		if err != nil || !recompute {
			return err
		}
		return boostRefundTask(ctx, tx, b)
	})
}

// ParseAdsManagerCSV reads rows exported from Ads Manager (with a header row:
// a day or "Reporting starts" column, Impressions, Reach, Link clicks or
// Clicks, and Amount spent), or bare rows of day,impressions,reach,clicks,spend.
func ParseAdsManagerCSV(raw string) ([]BoostDayInput, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(raw)))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil || len(records) == 0 {
		return nil, apierr.Validation("Paste rows exported from Ads Manager as CSV.")
	}
	col := map[string]int{"day": 0, "impressions": 1, "reach": 2, "clicks": 3, "spend": 4}
	start := 0
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(records[0][0])); err != nil {
		col = map[string]int{}
		linkClicks := false
		for i, h := range records[0] {
			h = strings.ToLower(strings.TrimSpace(h))
			switch {
			case h == "day" || h == "date" || h == "reporting starts":
				col["day"] = i
			case h == "impressions":
				col["impressions"] = i
			case h == "reach":
				col["reach"] = i
			case h == "link clicks":
				col["clicks"], linkClicks = i, true
			case (h == "clicks" || h == "clicks (all)") && !linkClicks:
				col["clicks"] = i
			case strings.HasPrefix(h, "amount spent"):
				col["spend"] = i
			}
		}
		for _, k := range []string{"day", "impressions", "reach", "clicks", "spend"} {
			if _, ok := col[k]; !ok {
				return nil, apierr.Validation("The CSV header needs a day, Impressions, Reach, Link clicks and Amount spent.")
			}
		}
		start = 1
	}
	var out []BoostDayInput
	for _, rec := range records[start:] {
		get := func(k string) string {
			if i := col[k]; i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		if get("day") == "" {
			continue
		}
		num := func(k string) (int64, error) {
			v := strings.ReplaceAll(get(k), ",", "")
			if v == "" {
				return 0, nil
			}
			return strconv.ParseInt(v, 10, 64)
		}
		d := BoostDayInput{Day: get("day")}
		var errs [3]error
		d.Impressions, errs[0] = num("impressions")
		d.Reach, errs[1] = num("reach")
		d.Clicks, errs[2] = num("clicks")
		spend, err := decimalCents(get("spend"))
		if errors.Join(errs[:]...) != nil || err != nil {
			return nil, apierr.Validation("Row for " + d.Day + " has a number that can't be read.")
		}
		d.SpendCents = spend
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, apierr.Validation("No rows to import.")
	}
	return out, nil
}

// decimalCents parses "198.4", "$1,234.56" or "200" into cents without floats.
// Fractions of a cent are dropped.
func decimalCents(v string) (int64, error) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(v, ",", ""), "$"))
	if v == "" {
		return 0, nil
	}
	whole, frac, _ := strings.Cut(v, ".")
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, errors.New("bad amount")
	}
	frac = (frac + "00")[:2]
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, errors.New("bad amount")
	}
	return w*100 + f, nil
}

// Pause stops a running or scheduled boost (reason staff or platform_rejected).
func (s *BoostService) Pause(ctx context.Context, actorID, id uuid.UUID, reason, note string) error {
	if reason == "" {
		reason = models.BoostPauseStaff
	}
	if reason != models.BoostPauseStaff && reason != models.BoostPausePlatformRejected {
		return apierr.Validation("reason must be staff or platform_rejected.")
	}
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 1, 500); err != nil {
		return err
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, from: []string{models.BoostRunning, models.BoostScheduled},
			to: models.BoostPaused, reason: reason, data: map[string]any{"note": note},
			apply: func(b *repos.BoostRow) error { pauseBoost(b, reason, now); return nil }})
		if err != nil {
			return err
		}
		why := "Product Exit paused it: " + note
		if reason == models.BoostPausePlatformRejected {
			why = "The ad platform stopped the ad, and we're looking into it."
		}
		return notifyBoost(ctx, tx, b, emailtpl.BoostPaused, fmt.Sprintf("%d", now.UnixNano()), "Your boost is paused", why,
			map[string]string{"Reason": why})
	})
}

// Resume restarts a paused boost once the listing is public again and the ad
// is approved by both sides, adding the paused time to its end.
func (s *BoostService) Resume(ctx context.Context, actorID, id uuid.UUID) error {
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, cur, err := lockListingThenBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status == models.BoostPaused && (cur.SellerApprovedAt == nil || cur.StaffApprovedAt == nil) {
			return apierr.Conflict("Both the seller and Product Exit must approve the current ad first.")
		}
		if el := listingBoostable(listing); !el.Eligible {
			return boostUnavailable(el.Reason, el.Message)
		}
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, from: []string{models.BoostPaused},
			decide: func(b repos.BoostRow) string { return resumeBoost(&b, now) },
			apply:  func(b *repos.BoostRow) error { resumeBoost(b, now); return nil }})
		if err != nil {
			return err
		}
		if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostPause, models.TaskBoostResume}, "resumed by staff"); err != nil {
			return err
		}
		return boostResumedFollowUpEmail(ctx, tx, b)
	})
}

// EndEarly stops a boost: one that ran is completed with its unspent media
// refunded; one that never ran is cancelled with a full refund.
func (s *BoostService) EndEarly(ctx context.Context, actorID, id uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 1, 500); err != nil {
		return err
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		hadCampaign := false
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &actorID, reason: boostCauseStaffEnded, data: map[string]any{"note": note},
			from: []string{models.BoostApproved, models.BoostScheduled, models.BoostRunning, models.BoostPaused},
			decide: func(b repos.BoostRow) string {
				hadCampaign = b.Status != models.BoostApproved
				return endBoost(&b, boostCauseStaffEnded, now)
			},
			apply: func(b *repos.BoostRow) error { endBoost(b, boostCauseStaffEnded, now); return nil }})
		if err != nil {
			return err
		}
		return boostEndedFollowUp(ctx, tx, b, hadCampaign)
	})
}

// Report is the Boosts section of /admin/billing for the last days.
func (s *BoostService) Report(ctx context.Context, days int) (models.BoostReport, error) {
	if days <= 0 {
		days = 30
	}
	days = min(days, 3650)
	r, err := repos.BoostReport(ctx, s.pool, s.now().AddDate(0, 0, -days))
	r.PeriodDays = days
	return r, err
}

// QueueCounts are the boosts staff have waiting: to review and refunds to issue.
func (s *BoostService) QueueCounts(ctx context.Context) (toReview, needsRefund int, err error) {
	return repos.BoostQueueCounts(ctx, s.pool)
}

// lockListingThenBoost locks a boost's listing FOR SHARE and then the boost
// (the lifecycle hooks' order), for a change that starts or resumes it: the
// listing can't go under offer between the check and the change.
func lockListingThenBoost(ctx context.Context, tx pgx.Tx, id uuid.UUID) (repos.BoostListingState, repos.BoostRow, error) {
	listingID, err := repos.BoostListingID(ctx, tx, id)
	if errors.Is(err, repos.ErrNotFound) {
		return repos.BoostListingState{}, repos.BoostRow{}, errBoostNotFound
	}
	if err != nil {
		return repos.BoostListingState{}, repos.BoostRow{}, err
	}
	listing, err := repos.LockListingForBoost(ctx, tx, listingID)
	if err != nil {
		return listing, repos.BoostRow{}, err
	}
	b, err := repos.LockBoost(ctx, tx, id)
	return listing, b, err
}
