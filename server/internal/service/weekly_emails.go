package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	// scheduleAhead is how far in the future a send can be queued.
	scheduleAhead = 90 * 24 * time.Hour
	// scheduleGrace is how late a send may still go out. After an outage longer
	// than this nobody expects it any more, so it is marked missed.
	scheduleGrace       = 24 * time.Hour
	finishedSendsListed = 10
)

// weeklySchedule is when a weekly email goes out by itself, stored in
// platform_settings under <template key>_schedule. The digest's hour is in UTC,
// a report's in its seller's time zone.
type weeklySchedule struct {
	Enabled bool         `json:"enabled"`
	Weekday time.Weekday `json:"weekday"` // 0 is Sunday
	Hour    int          `json:"hour"`
	// ChangedAt keeps a new time from applying to a moment already past: moving
	// the email to today at 09:00 when it is 15:00 waits for next week.
	ChangedAt time.Time `json:"changedAt"`
}

func (w weeklySchedule) valid() bool {
	return w.Weekday >= time.Sunday && w.Weekday <= time.Saturday && w.Hour >= 0 && w.Hour <= 23
}

// due reports whether today's time has come. now carries the time zone.
func (w weeklySchedule) due(now time.Time) bool {
	if !w.Enabled || now.Weekday() != w.Weekday {
		return false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), w.Hour, 0, 0, 0, now.Location())
	return !now.Before(at) && !at.Before(w.ChangedAt)
}

// loadWeeklySchedule reads a schedule. A missing one is Mondays at 09:00.
func loadWeeklySchedule(ctx context.Context, db repos.DBTX, kind string) (weeklySchedule, error) {
	var w weeklySchedule
	err := repos.GetSetting(ctx, db, kind+"_schedule", &w)
	if errors.Is(err, repos.ErrNotFound) {
		return weeklySchedule{Enabled: true, Weekday: time.Monday, Hour: 9}, nil
	}
	if err == nil && !w.valid() {
		err = errors.New("the day or hour is out of range")
	}
	if err != nil {
		return weeklySchedule{}, fmt.Errorf("read %s_schedule: %w", kind, err)
	}
	return w, nil
}

// WeeklyEmailService lets admins choose when the digest and the seller reports
// go out, queue one for a set time, and send themselves a test. Admin only: the
// routes check.
type WeeklyEmailService struct {
	pool      *pgxpool.Pool
	logger    *slog.Logger
	news      *NewsletterService
	analytics *AnalyticsService
	notes     *NotificationService
}

// NewWeeklyEmailService creates a WeeklyEmailService.
func NewWeeklyEmailService(pool *pgxpool.Pool, logger *slog.Logger, news *NewsletterService, analytics *AnalyticsService, notes *NotificationService) *WeeklyEmailService {
	if logger == nil {
		logger = slog.Default()
	}
	return &WeeklyEmailService{pool: pool, logger: logger, news: news, analytics: analytics, notes: notes}
}

func checkWeeklyKind(kind string) error {
	if kind != emailtpl.WeeklyDigest && kind != emailtpl.ListingWeeklyReport {
		return apierr.NotFound("That isn't a weekly email.")
	}
	return nil
}

// Overview is each email's weekly time and reach, and the queued sends.
func (s *WeeklyEmailService) Overview(ctx context.Context) (models.WeeklyEmails, error) {
	out := models.WeeklyEmails{}
	for _, k := range []struct {
		kind  string
		reach func(context.Context, repos.DBTX) (int, error)
	}{{emailtpl.WeeklyDigest, repos.DigestReach}, {emailtpl.ListingWeeklyReport, repos.ReportReach}} {
		w, err := loadWeeklySchedule(ctx, s.pool, k.kind)
		if err != nil {
			return out, err
		}
		n, err := k.reach(ctx, s.pool)
		if err != nil {
			return out, err
		}
		out.Emails = append(out.Emails, models.WeeklyEmail{
			Kind: k.kind, Enabled: w.Enabled, Weekday: int(w.Weekday), Hour: w.Hour, Recipients: n,
		})
	}
	var err error
	out.Sends, err = repos.ScheduledEmails(ctx, s.pool, finishedSendsListed)
	return out, err
}

// SetSchedule changes an email's weekly time, or switches it off.
func (s *WeeklyEmailService) SetSchedule(ctx context.Context, actorID uuid.UUID, kind string, enabled bool, weekday, hour int) (models.WeeklyEmails, error) {
	if err := checkWeeklyKind(kind); err != nil {
		return models.WeeklyEmails{}, err
	}
	w := weeklySchedule{Enabled: enabled, Weekday: time.Weekday(weekday), Hour: hour, ChangedAt: time.Now()}
	if !w.valid() {
		return models.WeeklyEmails{}, apierr.Validation("Choose a day of the week and an hour from 0 to 23.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.SetSetting(ctx, tx, kind+"_schedule", w); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "weekly_email.schedule_set", "weekly_email", actorID, map[string]any{
			"kind": kind, "enabled": enabled, "weekday": w.Weekday.String(), "hour": hour,
		})
	})
	if err != nil {
		return models.WeeklyEmails{}, err
	}
	return s.Overview(ctx)
}

// Schedule queues one send for a set time. Each kind goes out at most once a
// day, so a day that already has one is refused rather than sending nothing.
func (s *WeeklyEmailService) Schedule(ctx context.Context, actorID uuid.UUID, kind string, sendAt time.Time) (models.ScheduledEmail, error) {
	if err := checkWeeklyKind(kind); err != nil {
		return models.ScheduledEmail{}, err
	}
	now := time.Now()
	// The form works in whole minutes, so the current one still counts.
	if sendAt.Before(now.Add(-time.Minute)) {
		return models.ScheduledEmail{}, apierr.Validation("Choose a time in the future.")
	}
	if sendAt.After(now.Add(scheduleAhead)) {
		return models.ScheduledEmail{}, apierr.Validation("Choose a time in the next 90 days.")
	}
	utc := sendAt.UTC()
	weekly, err := loadWeeklySchedule(ctx, s.pool, kind)
	if err != nil {
		return models.ScheduledEmail{}, err
	}
	if weekly.Enabled && weekly.Weekday == utc.Weekday() {
		return models.ScheduledEmail{}, apierr.Conflict(fmt.Sprintf(
			"This email already goes out by itself on %ss (UTC). Choose another day, or change its weekly time.", utc.Weekday()))
	}
	if kind == emailtpl.WeeklyDigest {
		if done, err := repos.DigestIssuedOn(ctx, s.pool, utc.Format(time.DateOnly)); err != nil {
			return models.ScheduledEmail{}, err
		} else if done {
			return models.ScheduledEmail{}, apierr.Conflict("A digest already went out that day (UTC). Choose another day.")
		}
	}
	var out models.ScheduledEmail
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		out, err = repos.InsertScheduledEmail(ctx, tx, actorID, kind, sendAt)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Conflict("This email is already queued for that day (UTC). Cancel that one first.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "weekly_email.scheduled", "scheduled_email", out.ID, map[string]any{
			"kind": kind, "sendAt": utc.Format(time.RFC3339),
		})
	})
	return out, err
}

// Cancel stops a queued send.
func (s *WeeklyEmailService) Cancel(ctx context.Context, actorID, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := repos.CancelScheduledEmail(ctx, tx, id)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Conflict("This send already went out or was cancelled.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "weekly_email.cancelled", "scheduled_email", id, map[string]any{"kind": e.Kind})
	})
}

// RunScheduler sends what is due until ctx is cancelled. Every instance may run
// it: the row lock makes each send happen once.
func (s *WeeklyEmailService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("scheduled_emails", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "scheduled emails", func() {
				if err := s.SendScheduled(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "scheduled emails", "err", err)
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

// SendScheduled puts every send that is due in the outbox. One that fails stays
// queued for the next round and doesn't hold up the others.
func (s *WeeklyEmailService) SendScheduled(ctx context.Context, now time.Time) error {
	due, err := repos.DueScheduledEmails(ctx, s.pool, now)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "scheduled email", due, func(id uuid.UUID) error {
		var failed error
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var err error
			failed, err = s.sendOne(ctx, tx, id, now)
			return err
		})
		return errors.Join(err, failed)
	})
}

// sendOne queues one send's emails and records the outcome in the same
// transaction. failed holds reports that were left out of a send that went on.
func (s *WeeklyEmailService) sendOne(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) (failed, err error) {
	e, err := repos.LockScheduledEmail(ctx, tx, id)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if now.Sub(e.SendAt) > scheduleGrace {
		return nil, repos.FinishScheduledEmail(ctx, tx, id, "missed", 0, "The server couldn't send it within a day of its time.")
	}
	var queued int
	var note string
	switch e.Kind {
	case emailtpl.WeeklyDigest:
		queued, note, err = s.news.queueIssue(ctx, tx, now)
	case emailtpl.ListingWeeklyReport:
		queued, failed, err = s.analytics.queueReports(ctx, tx, now)
		switch {
		case failed != nil:
			note = "Some reports couldn't be built and were left out."
		case queued == 0:
			note = "No seller had a report to get."
		}
	default:
		err = fmt.Errorf("unknown scheduled email %q", e.Kind)
	}
	if err != nil {
		return nil, err
	}
	return failed, repos.FinishScheduledEmail(ctx, tx, id, "sent", queued, note)
}

// SendTest emails the admin what would go out now: the digest, or the report of
// a published listing (their own if they have one). With nothing to show it
// uses the template's sample data.
func (s *WeeklyEmailService) SendTest(ctx context.Context, actorID uuid.UUID, kind string) (models.WeeklyEmailTest, error) {
	if err := checkWeeklyKind(kind); err != nil {
		return models.WeeklyEmailTest{}, err
	}
	data, err := s.testData(ctx, actorID, kind, time.Now())
	if err != nil {
		return models.WeeklyEmailTest{}, err
	}
	sample := data == nil
	if sample {
		def, _ := emailtpl.Lookup(kind)
		data = def.Samples()
	}
	to, err := s.notes.sendTest(ctx, actorID, kind, data)
	return models.WeeklyEmailTest{SentTo: to, Sample: sample}, err
}

// testData is the email's real content, or nil when there is none.
func (s *WeeklyEmailService) testData(ctx context.Context, actorID uuid.UUID, kind string, now time.Time) (map[string]string, error) {
	if kind == emailtpl.WeeklyDigest {
		data, empty, err := s.news.issueData(ctx, s.pool, now)
		if err != nil || empty {
			return nil, err
		}
		return data, nil
	}
	listings, err := repos.PublishedListingsForReport(ctx, s.pool)
	if err != nil || len(listings) == 0 {
		return nil, err
	}
	pick := listings[0]
	for _, l := range listings {
		if l.SellerID == actorID {
			pick = l
			break
		}
	}
	n, err := s.analytics.report(ctx, s.pool, pick, now)
	if err != nil {
		return nil, err
	}
	n.data["Path"] = n.path
	return n.data, nil
}
