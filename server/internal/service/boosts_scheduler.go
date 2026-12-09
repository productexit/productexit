package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// RunScheduler moves manual boosts along until ctx is cancelled: scheduled
// ones start, running ones end at ends_at, results emails go out once late
// stats had time to arrive, creatives are drawn, and a creative that shows a
// section the NDA now hides pauses its boost. Every instance runs it; each
// boost is changed under its row lock and the steps are idempotent.
func (s *BoostService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("boost_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "boost scheduler", func() {
				if err := s.tick(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "boost scheduler", "err", err)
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

// tick does one round. only limits the mask check to some listings (tests).
func (s *BoostService) tick(ctx context.Context, only []uuid.UUID) error {
	start, end, results, err := repos.DueBoostIDs(ctx, s.pool, boostBatch)
	if err != nil {
		return err
	}
	var errs []error
	each := func(ids []uuid.UUID, what string, fn func(context.Context, uuid.UUID) error) {
		for _, id := range ids {
			// One bad row is recorded and skipped; the rows behind it still run.
			if err := safego.Call(ctx, what+" "+id.String(), func() error { return fn(ctx, id) }); err != nil {
				metrics.Fail(ctx, err)
				s.logger.ErrorContext(ctx, what, "boost", id, "err", err)
				errs = append(errs, err)
			}
		}
	}
	each(start, "boost start", s.startDue)
	each(end, "boost end", s.endDue)
	each(results, "boost results", s.sendResults)
	masks, err := repos.BoostMaskCandidates(ctx, s.pool, only, boostBatch)
	if err != nil {
		return err
	}
	each(masks, "boost mask check", s.checkMask)
	missing, err := repos.BoostsMissingImages(ctx, s.pool, 10)
	if err != nil {
		return err
	}
	each(missing, "boost creative", func(ctx context.Context, id uuid.UUID) error {
		b, err := repos.GetBoost(ctx, s.pool, id)
		if err != nil || b.Creative.ContentHash == "" || s.images == nil {
			return err
		}
		_, err = s.drawCreative(ctx, b)
		return err
	})
	return errors.Join(errs...)
}

func (s *BoostService) startDue(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := repos.LockBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != models.BoostScheduled || cur.StartsAt == nil || cur.StartsAt.After(s.now()) {
			return nil // another instance got here first
		}
		b, err := transitionBoost(ctx, tx, id, boostChange{to: models.BoostRunning, reason: "start date reached"})
		if err != nil {
			return err
		}
		return notifyBoostLive(ctx, tx, b)
	})
}

func (s *BoostService) endDue(ctx context.Context, id uuid.UUID) error {
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := repos.LockBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != models.BoostRunning || cur.EndsAt == nil || cur.EndsAt.After(now) {
			return nil
		}
		b, err := transitionBoost(ctx, tx, id, boostChange{to: models.BoostCompleted, reason: boostCauseCompleted,
			apply: func(b *repos.BoostRow) error { endBoost(b, boostCauseCompleted, now); return nil }})
		if err != nil {
			return err
		}
		return boostRefundTask(ctx, tx, b)
	})
}

// sendResults queues boost_ended with the figures as they stand, recomputing
// the refund from the final stats (unless it was already issued).
func (s *BoostService) sendResults(ctx context.Context, id uuid.UUID) error {
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		b, err := transitionBoost(ctx, tx, id, boostChange{action: "results_sent", apply: func(b *repos.BoostRow) error {
			if b.ResultsSentAt != nil {
				return errBoostSkip
			}
			if b.RefundIssuedAt == nil && b.EndReason != "" {
				flagRefund(b, b.EndReason, now)
			}
			b.ResultsSentAt = &now
			return nil
		}})
		if errors.Is(err, errBoostSkip) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := boostRefundTask(ctx, tx, b); err != nil {
			return err
		}
		var during models.BoostWindowCounts
		if b.StartsAt != nil {
			if during, err = repos.BoostWindowCounts(ctx, tx, b.ListingID, *b.StartsAt, b.EndedAt); err != nil {
				return err
			}
		}
		refund := ""
		if b.RefundCents > 0 && b.RefundIssuedAt == nil {
			refund = boostRefundLine(b)
		}
		count := func(n int64) string { return formatCount(n) }
		data := map[string]string{
			"Reason": boostCauseText(b.EndReason), "Reach": count(b.Reach), "Impressions": count(b.Impressions),
			"Clicks": count(b.Clicks), "Spend": formatPrice(b.SpendCents, b.Currency) + " of " + formatPrice(b.MediaBudgetCents, b.Currency),
			"PaidViews": count(int64(during.PaidViews)), "NDARequests": count(int64(during.NDARequests)),
			"Messages": count(int64(during.Messages)), "Offers": count(int64(during.Offers)), "Refund": refund,
			"YesURL": s.SurveyURL(b.ID, "yes"), "NoURL": s.SurveyURL(b.ID, "no"),
		}
		return notifyBoost(ctx, tx, b, emailtpl.BoostEnded, "ended", "Your boost has ended",
			fmt.Sprintf("Reached %s people with %s clicks.", data["Reach"], data["Clicks"]), data)
	})
}

var errBoostSkip = errors.New("boost: nothing to do")

func boostRefundLine(b repos.BoostRow) string {
	amount := formatPrice(b.RefundCents, b.Currency)
	switch b.RefundReason {
	case boostCauseCompleted:
		return "The ad reached fewer people than the " + formatCount(b.MinReach) + " promised, so we're refunding " + amount + " of the ad budget."
	case boostCauseSold, boostCauseListingEnded, boostCauseStaffEnded:
		return "The boost ended early, so we're refunding the unspent ad budget: " + amount + "."
	}
	return "We're refunding " + amount + "."
}

func formatCount(n int64) string {
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 && digits[0] != '-' {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// checkMask compares an active boost's creative with the listing's masked
// view now. If a section the creative showed is hidden now (or verified
// revenue it claimed no longer is), a new creative replaces it, both
// approvals reset, and a scheduled or running boost pauses (mask_changed)
// until the seller and staff approve the new one. Plain edits keep the
// approved snapshot.
func (s *BoostService) checkMask(ctx context.Context, id uuid.UUID) error {
	now := s.now()
	b, err := repos.GetBoost(ctx, s.pool, id)
	if err != nil {
		return err
	}
	tightened := false
	var fresh models.BoostCreative
	d, err := s.listings.Detail(ctx, b.ListingID, nil)
	var ae *apierr.Error
	switch {
	case errors.As(err, &ae) && ae.Status == http.StatusNotFound:
		// Not public any more: the lifecycle hooks handle the listing's state.
	case err != nil:
		return err
	case b.Creative.ContentHash != "":
		fresh = newBoostCreative(d, b.Creative.Version+1)
		if fresh.ContentHash != b.Creative.ContentHash {
			for _, section := range b.Creative.Shown {
				if d.NDASettings.Hides(section) || (section == models.NDASectionFinancials && !fresh.Inputs.VerifiedRevenue) {
					tightened = true
				}
			}
		}
	}
	if !tightened {
		return repos.MarkBoostMaskChecked(ctx, s.pool, id, now)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		paused := false
		b, err := transitionBoost(ctx, tx, id, boostChange{action: "creative_replaced", reason: models.BoostPauseMaskChanged,
			decide: func(b repos.BoostRow) string {
				if !tightened || !isActiveBoost(b.Status) {
					return ""
				}
				switch b.Status {
				case models.BoostApproved, models.BoostChangesRequested:
					return models.BoostPendingApproval
				case models.BoostScheduled, models.BoostRunning:
					paused = true
					return models.BoostPaused
				}
				return ""
			},
			apply: func(b *repos.BoostRow) error {
				b.MaskCheckedAt = &now
				if !tightened || !isActiveBoost(b.Status) {
					return nil
				}
				b.Creative = fresh
				b.SellerApprovedAt, b.StaffApprovedAt, b.StaffApprovedBy = nil, nil, nil
				if paused || b.Status == models.BoostPaused {
					pauseAt := now
					if b.Status == models.BoostPaused && b.PausedAt != nil {
						pauseAt = *b.PausedAt
					}
					pauseBoost(b, models.BoostPauseMaskChanged, pauseAt)
				}
				return nil
			}})
		if err != nil || !isActiveBoost(b.Status) {
			return err
		}
		if paused {
			return boostPausedFollowUp(ctx, tx, b,
				"The ad showed something your NDA now hides. Review and approve the new ad in Studio to resume.")
		}
		return notifyBoost(ctx, tx, b, emailtpl.BoostReviewReady, "v"+strconv.Itoa(b.Creative.Version),
			"Your ad was remade", "Your NDA now hides something the ad showed. Review the new ad in Studio.", nil)
	})
}

func isActiveBoost(status string) bool {
	for _, s := range models.BoostActiveStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// --- "Would you boost again?" (32.B8) ---

func (s *BoostService) surveySign(payload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("productexit/boost-survey\n" + payload))
	return mac.Sum(nil)
}

// SurveyToken signs one answer for one boost. It never expires.
func (s *BoostService) SurveyToken(boostID uuid.UUID, answer string) string {
	payload := boostID.String() + "|" + answer
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(s.surveySign(payload))
}

// SurveyURL is the link in boost_ended. Opening it only shows a confirmation;
// the POST from that page records the answer (scanners prefetch GET).
func (s *BoostService) SurveyURL(boostID uuid.UUID, answer string) string {
	return s.origin + "/api/v1/boosts/survey?token=" + s.SurveyToken(boostID, answer)
}

var errBadSurvey = apierr.Validation("This link isn't valid.")

// ParseSurvey checks a signed answer without recording it.
func (s *BoostService) ParseSurvey(token string) (uuid.UUID, string, error) {
	if len(s.secret) == 0 {
		return uuid.Nil, "", errBadSurvey
	}
	p, sig, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return uuid.Nil, "", errBadSurvey
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return uuid.Nil, "", errBadSurvey
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.surveySign(string(raw))) {
		return uuid.Nil, "", errBadSurvey
	}
	id, answer, ok := strings.Cut(string(raw), "|")
	boostID, perr := uuid.Parse(id)
	if !ok || perr != nil || (answer != "yes" && answer != "no") {
		return uuid.Nil, "", errBadSurvey
	}
	return boostID, answer, nil
}

// AnswerSurvey stores the answer on the boost (a later answer replaces it).
func (s *BoostService) AnswerSurvey(ctx context.Context, token string) (string, error) {
	id, answer, err := s.ParseSurvey(token)
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := transitionBoost(ctx, tx, id, boostChange{action: "survey_answered", data: map[string]any{"answer": answer},
			apply: func(b *repos.BoostRow) error { b.BoostAgain = answer; return nil }})
		return err
	})
	if errors.Is(err, errBoostNotFound) {
		return "", errBadSurvey
	}
	return answer, err
}
