package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
	defaultReviewWindowDays  = 60
	defaultReviewPublishDays = 14
	reviewReminderAfter      = 7 * 24 * time.Hour
	profileReviewLimit       = 50
)

var errReviewNotFound = apierr.NotFound("Review not found.")

// ReviewInput is one party's review. Accuracy and Handover are required when
// reviewing a seller and refused when reviewing a buyer.
type ReviewInput struct {
	Rating        int    `json:"rating"`
	Accuracy      *int   `json:"accuracy"`
	Communication int    `json:"communication"`
	Handover      *int   `json:"handover"`
	Body          string `json:"body"`
}

// ReviewService runs reviews after completed deals: the double-blind
// publication, replies and reports, and the reminders.
type ReviewService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewReviewService creates a ReviewService.
func NewReviewService(pool *pgxpool.Pool, logger *slog.Logger) *ReviewService {
	return &ReviewService{pool: pool, logger: logger}
}

// reviewDays reads a day count from platform_settings, falling back to def.
func reviewDays(ctx context.Context, db repos.DBTX, key string, def int) int {
	var n int
	if err := repos.GetSetting(ctx, db, key, &n); err != nil || n < 1 {
		return def
	}
	return n
}

func reviewWindow(ctx context.Context, db repos.DBTX) time.Duration {
	return time.Duration(reviewDays(ctx, db, "review_window_days", defaultReviewWindowDays)) * 24 * time.Hour
}

func reviewPublishAfter(ctx context.Context, db repos.DBTX) time.Duration {
	return time.Duration(reviewDays(ctx, db, "review_publish_after_days", defaultReviewPublishDays)) * 24 * time.Hour
}

// daysLeft is the whole days until end, at least 1.
func daysLeft(end, now time.Time) string {
	d := int(end.Sub(now).Hours()/24 + 0.999)
	if d < 1 {
		d = 1
	}
	return strconv.Itoa(d)
}

// notifyReviewRequest asks both parties for a review. Call it in the
// transaction that completes the deal.
func notifyReviewRequest(ctx context.Context, tx repos.DBTX, dealID uuid.UUID, completedAt time.Time) error {
	end := completedAt.Add(reviewWindow(ctx, tx))
	return notifyDeal(ctx, tx, dealID, dealNote{
		key: emailtpl.DealReviewRequest, to: []string{"buyer", "seller"},
		title: "Review your deal for {Listing}", body: "Tell others how it went. Reviews stay hidden until you have both written one.",
		extra: map[string]string{"Days": daysLeft(end, completedAt)},
	})
}

// roleOf returns the viewer's side of the deal and the other party.
func reviewSides(d repos.ReviewDeal, userID uuid.UUID) (role string, other uuid.UUID, otherName, otherRole string, ok bool) {
	switch userID {
	case d.BuyerID:
		return "buyer", d.SellerID, d.SellerName, "seller", true
	case d.SellerID:
		return "seller", d.BuyerID, d.BuyerName, "buyer", true
	}
	return "", uuid.Nil, "", "", false
}

// State returns the review panel for a party to a deal. Non-parties get 404.
func (s *ReviewService) State(ctx context.Context, userID, dealID uuid.UUID) (models.DealReviewState, error) {
	return s.state(ctx, s.pool, userID, dealID, false)
}

func (s *ReviewService) state(ctx context.Context, db repos.DBTX, userID, dealID uuid.UUID, lock bool) (models.DealReviewState, error) {
	var st models.DealReviewState
	d, err := repos.GetReviewDeal(ctx, db, dealID, lock)
	if errors.Is(err, repos.ErrNotFound) {
		return st, errDealNotFound
	}
	if err != nil {
		return st, err
	}
	_, other, otherName, otherRole, ok := reviewSides(d, userID)
	if !ok {
		return st, errDealNotFound
	}
	st.RevieweeID, st.RevieweeName, st.RevieweeRole = other, otherName, otherRole
	if st.Mine, err = repos.DealReviewBy(ctx, db, dealID, userID); err != nil {
		return st, err
	}
	if d.Status == models.DealCompleted && d.CompletedAt != nil {
		end := d.CompletedAt.Add(reviewWindow(ctx, db))
		st.WindowEndsAt = &end
		st.CanReview = st.Mine == nil && time.Now().Before(end)
	}
	if st.Mine != nil && st.Mine.PublishedAt == nil {
		at := st.Mine.CreatedAt.Add(reviewPublishAfter(ctx, db))
		st.PublishesAt = &at
	}
	// The other side's review stays sealed until publication.
	theirs, err := repos.DealReviewBy(ctx, db, dealID, other)
	if err != nil {
		return st, err
	}
	if theirs != nil && theirs.PublishedAt != nil {
		st.Theirs = theirs
	}
	return st, nil
}

func validScore(name string, v int) error {
	if v < 1 || v > 5 {
		return apierr.Validation(name + " must be 1 to 5.")
	}
	return nil
}

// Submit stores the viewer's review of the other party. When the other side has
// already reviewed, both go public together.
func (s *ReviewService) Submit(ctx context.Context, userID, dealID uuid.UUID, in ReviewInput) (models.DealReviewState, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.DealReviewState{}, err
	}
	in.Body = strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(in.Body) > models.MaxReviewBody {
		return models.DealReviewState{}, apierr.Validation(fmt.Sprintf("Write at most %d characters.", models.MaxReviewBody))
	}
	if err := requireCleanText(in.Body); err != nil {
		return models.DealReviewState{}, err
	}
	if err := validScore("Rating", in.Rating); err != nil {
		return models.DealReviewState{}, err
	}
	if err := validScore("Communication", in.Communication); err != nil {
		return models.DealReviewState{}, err
	}
	var out models.DealReviewState
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.GetReviewDeal(ctx, tx, dealID, true)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		_, other, _, otherRole, ok := reviewSides(d, userID)
		if !ok {
			return errDealNotFound
		}
		if d.Status != models.DealCompleted || d.CompletedAt == nil {
			return apierr.Conflict("You can review the other party once the deal is complete.")
		}
		if !time.Now().Before(d.CompletedAt.Add(reviewWindow(ctx, tx))) {
			return apierr.Conflict("The review period for this deal has ended.")
		}
		if otherRole == "seller" {
			if in.Accuracy == nil || in.Handover == nil {
				return apierr.Validation("Rate the listing's accuracy and the handover.")
			}
			if err := validScore("Accuracy", *in.Accuracy); err != nil {
				return err
			}
			if err := validScore("Handover", *in.Handover); err != nil {
				return err
			}
		} else if in.Accuracy != nil || in.Handover != nil {
			return apierr.Validation("Accuracy and handover apply only to sellers.")
		}
		_, err = repos.InsertReview(ctx, tx, repos.NewReview{
			DealID: dealID, ReviewerID: userID, RevieweeID: other, Rating: in.Rating, Accuracy: in.Accuracy,
			Communication: in.Communication, Handover: in.Handover, Body: in.Body,
		})
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("You already reviewed this deal. Reviews can't be edited.")
		}
		if err != nil {
			return err
		}
		theirs, err := repos.DealReviewBy(ctx, tx, dealID, other)
		if err != nil {
			return err
		}
		if theirs != nil {
			published, err := repos.PublishDealReviews(ctx, tx, dealID)
			if err != nil {
				return err
			}
			if err := notifyPublished(ctx, tx, published); err != nil {
				return err
			}
		}
		out, err = s.state(ctx, tx, userID, dealID, false)
		return err
	})
	return out, err
}

// notifyPublished tells each reviewee their review is public.
func notifyPublished(ctx context.Context, tx repos.DBTX, published []repos.PublishedReview) error {
	for _, p := range published {
		name, err := reviewListingFor(ctx, tx, p.DealID, p.RevieweeID)
		if err != nil {
			return err
		}
		err = enqueue(ctx, tx, notice{
			userID: p.RevieweeID, key: emailtpl.ReviewPublished, dedupe: p.ID.String(), path: dealPath(p.DealID),
			title: "A review about you is now public", body: "You can post one public reply.",
			data: map[string]string{"Listing": name},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func reviewListingFor(ctx context.Context, db repos.DBTX, dealID, userID uuid.UUID) (string, error) {
	p, err := repos.GetDealParties(ctx, db, dealID)
	if err != nil {
		return "", err
	}
	return shownName(ctx, db, p.ListingID, userID)
}

// Reply posts the reviewee's one public answer to a published review.
func (s *ReviewService) Reply(ctx context.Context, userID, reviewID uuid.UUID, body string) (models.Review, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Review{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > models.MaxReviewReply {
		return models.Review{}, apierr.Validation(fmt.Sprintf("Write a reply of 1 to %d characters.", models.MaxReviewReply))
	}
	if err := requireCleanText(body); err != nil {
		return models.Review{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, reviewee, published, err := repos.LockReview(ctx, tx, reviewID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && reviewee != userID) {
			return errReviewNotFound
		}
		if err != nil {
			return err
		}
		if !published {
			return apierr.Conflict("You can reply once the review is published.")
		}
		set, err := repos.SetReviewReply(ctx, tx, reviewID, body)
		if err != nil {
			return err
		}
		if !set {
			return apierr.Conflict("You already replied to this review.")
		}
		return nil
	})
	if err != nil {
		return models.Review{}, err
	}
	return repos.GetReview(ctx, s.pool, reviewID)
}

// Report lets the reviewee flag a published review for staff.
func (s *ReviewService) Report(ctx context.Context, userID, reviewID uuid.UUID, reason string) error {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > models.MaxReportReason {
		return apierr.Validation(fmt.Sprintf("Explain the problem in 1 to %d characters.", models.MaxReportReason))
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, reviewee, published, err := repos.LockReview(ctx, tx, reviewID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && reviewee != userID) {
			return errReviewNotFound
		}
		if err != nil {
			return err
		}
		if !published {
			return errReviewNotFound
		}
		err = repos.InsertReviewReport(ctx, tx, reviewID, userID, reason)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("You already reported this review.")
		}
		return err
	})
}

// RunScheduler publishes reviews whose waiting period is over and sends
// reminders, until ctx is cancelled. Every instance runs it; both steps are
// idempotent.
func (s *ReviewService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("review_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "review scheduler", func() {
				if err := s.Tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "review scheduler", "err", err)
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

// Tick does one round of scheduled work. A review or reminder that fails is
// reported and the rest still go.
func (s *ReviewService) Tick(ctx context.Context, now time.Time) error {
	return errors.Join(s.publishDue(ctx, now), s.sendReminders(ctx, now))
}

func (s *ReviewService) publishDue(ctx context.Context, now time.Time) error {
	due, err := repos.ReviewsDueToPublish(ctx, s.pool, now.Add(-reviewPublishAfter(ctx, s.pool)))
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	return safego.Each(ctx, "publish review", due, func(id uuid.UUID) error {
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			published, err := repos.PublishReview(ctx, tx, id)
			if err != nil {
				return err
			}
			return notifyPublished(ctx, tx, published)
		})
	})
}

func (s *ReviewService) sendReminders(ctx context.Context, now time.Time) error {
	window := reviewWindow(ctx, s.pool)
	targets, err := repos.ReviewReminderTargets(ctx, s.pool, reviewReminderAfter, window, 200)
	if err != nil {
		return fmt.Errorf("reminders: %w", err)
	}
	return safego.Each(ctx, "review reminder", targets, func(t repos.ReviewReminderTarget) error {
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return notifyDeal(ctx, tx, t.DealID, dealNote{
				key: emailtpl.DealReviewReminder, to: []string{t.Role},
				title: "Reminder: review your deal for {Listing}", body: "Your review period is closing.",
				extra: map[string]string{"Days": daysLeft(t.CompletedAt.Add(window), now)},
			})
		})
	})
}

// AttachTrackRecord fills a public profile's track record and reviews.
func AttachTrackRecord(ctx context.Context, db repos.DBTX, p *models.PublicProfile) error {
	var err error
	if p.Track, err = repos.UserTrackRecord(ctx, db, p.ID); err != nil {
		return err
	}
	p.Reviews, err = repos.ProfileReviews(ctx, db, p.ID, profileReviewLimit)
	return err
}
